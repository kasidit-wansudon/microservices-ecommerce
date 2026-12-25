package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/saga"
)

const (
	defaultTaxRate      = 0.08 // 8 %
	defaultShippingCost = 5.99

	// sagaTimeout bounds creating an order; it stays below the gateway's timeout.
	sagaTimeout = 25 * time.Second
	// abandonedAfter is the age at which a pending order can no longer have a
	// running saga, because the process that ran it is gone.
	abandonedAfter = time.Minute
)

// ErrTryAgain asks for the same payment event to be delivered again later.
var ErrTryAgain = errors.New("order is still being created")

// errStockKept: a request that cancelled the order a moment ago may still be
// running. If its refund is refused, the order goes on and needs its items.
var errStockKept = errors.New("kept, the refund is not certain")

// OrderService contains the business logic for order management.
type OrderService struct {
	repo          repository.OrderRepository
	productClient saga.ProductServiceClient
	paymentClient saga.PaymentServiceClient
	publisher     saga.EventPublisher
}

// NewOrderService creates a new OrderService.
func NewOrderService(
	repo repository.OrderRepository,
	productClient saga.ProductServiceClient,
	paymentClient saga.PaymentServiceClient,
	publisher saga.EventPublisher,
) *OrderService {
	return &OrderService{
		repo:          repo,
		productClient: productClient,
		paymentClient: paymentClient,
		publisher:     publisher,
	}
}

func cents(amount float64) float64 { return math.Round(amount*100) / 100 }

// CreateOrder prices the items, stores the order and runs the create-order saga.
// If the saga fails, it returns the cancelled order together with the error.
func (s *OrderService) CreateOrder(ctx context.Context, req *model.CreateOrderRequest) (*model.Order, error) {
	if req.UserID == "" || len(req.Items) == 0 {
		return nil, fmt.Errorf("%w: user and at least one item are required", model.ErrInvalid)
	}
	for _, it := range req.Items {
		if it.ProductID == "" || it.Quantity <= 0 {
			return nil, fmt.Errorf("%w: every item needs a product and a positive quantity", model.ErrInvalid)
		}
	}

	// A customer who closes the browser must not stop the saga half way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sagaTimeout)
	defer cancel()

	items, err := s.productClient.Quote(ctx, req.Items)
	if err != nil {
		return nil, fmt.Errorf("price order: %w", err)
	}

	var subtotal float64
	for i := range items {
		items[i].TotalPrice = cents(float64(items[i].Quantity) * items[i].UnitPrice)
		subtotal += items[i].TotalPrice
	}
	tax := cents(subtotal * defaultTaxRate)

	customerName := req.CustomerName
	if customerName == "" {
		customerName = "customer"
	}

	now := time.Now()
	order := &model.Order{
		ID:              uuid.New().String(),
		UserID:          req.UserID,
		CustomerName:    customerName,
		CustomerEmail:   req.CustomerEmail,
		Items:           items,
		TotalAmount:     cents(subtotal + tax + defaultShippingCost),
		ShippingCost:    defaultShippingCost,
		Tax:             tax,
		Status:          model.OrderStatusPending,
		ShippingAddress: req.ShippingAddress,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.repo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("create order record: %w", err)
	}

	result := saga.NewCreateOrderSaga(saga.CreateOrderSagaParams{
		Order:           order,
		PaymentMethodID: req.PaymentMethodID,
		ProductClient:   s.productClient,
		PaymentClient:   s.paymentClient,
		Repo:            s.repo,
	}).Execute(ctx)

	if result.Status != saga.SagaStatusCompleted {
		order.Status = model.OrderStatusCancelled
		order.PaymentClientSecret = ""
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.repo.Update(dbCtx, order); err != nil {
			log.Printf("order %s: failed to store the cancellation: %v", order.ID, err)
		}
		return order, fmt.Errorf("order could not be completed: %w", result.Error)
	}

	if order.Status == model.OrderStatusConfirmed {
		s.publish(ctx, "order.confirmed", order, model.OrderStatusPending, "")
	}
	return order, nil
}

// GetOrder retrieves a single order by ID.
func (s *OrderService) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	return s.repo.GetByID(ctx, id)
}

// ListOrders returns all orders belonging to a user.
func (s *OrderService) ListOrders(ctx context.Context, userID string) ([]*model.Order, error) {
	return s.repo.ListByUserID(ctx, userID)
}

// UpdateOrderStatus moves a paid order along: confirmed, shipping, delivered.
// Cancelling is not a plain status change, see CancelOrder.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id, status string) error {
	from, ok := map[string]string{
		model.OrderStatusShipping:  model.OrderStatusConfirmed,
		model.OrderStatusDelivered: model.OrderStatusShipping,
	}[status]
	if !ok {
		return fmt.Errorf("%w: status can only be set to shipping or delivered", model.ErrInvalid)
	}

	order, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	changed, err := s.repo.Transition(ctx, id, status, "", from)
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("%w: order is %s, not %s", model.ErrConflict, order.Status, from)
	}
	order.Status = status
	s.publish(ctx, "order.updated", order, from, "")
	return nil
}

// CancelOrder cancels an order that was not shipped yet, gives the money back
// and returns the items to the stock. Both are safe to repeat, so cancelling a
// cancelled order finishes what an earlier attempt could not.
func (s *OrderService) CancelOrder(ctx context.Context, id string) error {
	order, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	previous := order.Status
	switch {
	case previous == model.OrderStatusConfirmed, previous == model.OrderStatusPaymentProcessing:
	case previous == model.OrderStatusPending && time.Since(order.CreatedAt) >= abandonedAfter:
		// If it was charged after all, the payment event brings the money back.
	case previous == model.OrderStatusCancelled:
	default:
		return fmt.Errorf("%w: order is %s", model.ErrConflict, previous)
	}
	ctx = context.WithoutCancel(ctx)

	if previous != model.OrderStatusCancelled {
		// Changing the status first makes sure that only one request gets past
		// here and that the order is not shipped in the meantime.
		changed, err := s.repo.Transition(ctx, id, model.OrderStatusCancelled, "", previous)
		if err != nil {
			return err
		}
		if !changed {
			return fmt.Errorf("%w: order has just changed", model.ErrConflict)
		}
	}

	var refundErr error
	if order.PaymentID != "" {
		refundErr = s.paymentClient.RefundPayment(ctx, order.PaymentID, "order cancelled")
	}
	refused := errors.Is(refundErr, model.ErrRejected)
	if refused && previous != model.OrderStatusCancelled {
		// The money certainly stays where it is, so the order goes on. After any
		// other error it may be on its way back, and nothing may be shipped.
		if _, undoErr := s.repo.Transition(ctx, id, previous, "", model.OrderStatusCancelled); undoErr != nil {
			log.Printf("order %s: cancelled but NOT refunded: %v", id, undoErr)
		}
		return fmt.Errorf("refund order: %w", refundErr)
	}
	releaseErr := errStockKept
	if refundErr == nil || previous != model.OrderStatusCancelled || time.Since(order.UpdatedAt) >= abandonedAfter {
		releaseErr = s.productClient.ReleaseInventory(ctx, id)
	}

	if previous != model.OrderStatusCancelled {
		order.Status = model.OrderStatusCancelled
		s.publish(ctx, "order.cancelled", order, previous, "cancelled on request")
	}
	if refused {
		return fmt.Errorf("refund order: %w", refundErr)
	}
	if refundErr != nil || releaseErr != nil {
		return fmt.Errorf("%w: refund: %v, stock: %v", model.ErrUnfinished, refundErr, releaseErr)
	}
	return nil
}

// HandlePayment applies the outcome of a payment that was finished after the
// order was created. Every event may arrive more than once. An error means that
// it has to be delivered again.
func (s *OrderService) HandlePayment(ctx context.Context, orderID, paymentID string, succeeded bool, reason string) error {
	order, err := s.repo.GetByID(ctx, orderID)
	if errors.Is(err, model.ErrNotFound) {
		log.Printf("ignoring payment %s for unknown order %s", paymentID, orderID)
		return nil
	}
	if err != nil {
		return err
	}
	if order.PaymentID != "" && order.PaymentID != paymentID {
		log.Printf("ignoring payment %s, order %s is paid with %s", paymentID, orderID, order.PaymentID)
		return nil
	}

	previous := order.Status
	switch {
	case previous == model.OrderStatusPending && time.Since(order.CreatedAt) < abandonedAfter:
		return ErrTryAgain

	case previous == model.OrderStatusPending, previous == model.OrderStatusPaymentProcessing:
		givenBack := false
		if succeeded && previous == model.OrderStatusPending {
			// Either the process died after charging, or the saga undid everything and
			// could not store that. Asking for the same payment again charges nothing
			// and tells whether the money is still here.
			_, err := s.paymentClient.ProcessPayment(ctx, order, "")
			if givenBack = errors.Is(err, model.ErrRejected); givenBack {
				succeeded, reason = false, "the order could not be completed"
			} else if err != nil {
				return err
			}
		}
		order.PaymentID = paymentID
		order.Status = model.OrderStatusConfirmed
		if !succeeded {
			order.Status = model.OrderStatusCancelled
		}
		changed, err := s.repo.Transition(ctx, orderID, order.Status, paymentID, previous)
		if err != nil {
			return err
		}
		if !changed {
			return ErrTryAgain // somebody else was faster, look again
		}
		if succeeded {
			s.publish(ctx, "order.confirmed", order, previous, "")
			return nil
		}
		if reason == "" {
			reason = "the payment failed"
		}
		s.publish(ctx, "order.cancelled", order, previous, reason)
		if givenBack {
			return s.giveBack(ctx, orderID, paymentID, reason) // what is left, if anything
		}
		return s.productClient.ReleaseInventory(ctx, orderID)

	case previous == model.OrderStatusCancelled && succeeded:
		// Paid in the moment the order was cancelled, or after we gave up.
		return s.giveBack(ctx, orderID, paymentID, "order was already cancelled")

	case previous == model.OrderStatusCancelled:
		// The first delivery of this event may have failed to return the stock.
		return s.productClient.ReleaseInventory(ctx, orderID)
	}
	return nil
}

// giveBack returns the money and then the items of a cancelled order. Both are
// safe to repeat.
func (s *OrderService) giveBack(ctx context.Context, orderID, paymentID, reason string) error {
	if err := s.paymentClient.RefundPayment(ctx, paymentID, reason); err != nil {
		return err
	}
	return s.productClient.ReleaseInventory(ctx, orderID)
}
