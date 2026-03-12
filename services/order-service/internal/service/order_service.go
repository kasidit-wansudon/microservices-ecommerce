package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/saga"
)

const (
	defaultTaxRate      = 0.08  // 8 %
	defaultShippingCost = 5.99
)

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

// CreateOrder validates the request, calculates totals, persists the order,
// and executes the create-order saga.
func (s *OrderService) CreateOrder(ctx context.Context, req *model.CreateOrderRequest) (*model.Order, error) {
	if len(req.Items) == 0 {
		return nil, fmt.Errorf("order must contain at least one item")
	}

	// Calculate line totals.
	var subtotal float64
	for i := range req.Items {
		req.Items[i].TotalPrice = float64(req.Items[i].Quantity) * req.Items[i].UnitPrice
		subtotal += req.Items[i].TotalPrice
	}

	tax := subtotal * defaultTaxRate
	totalAmount := subtotal + tax + defaultShippingCost

	now := time.Now()
	order := &model.Order{
		ID:              uuid.New().String(),
		UserID:          req.UserID,
		Items:           req.Items,
		TotalAmount:     totalAmount,
		ShippingCost:    defaultShippingCost,
		Tax:             tax,
		Status:          model.OrderStatusPending,
		ShippingAddress: req.ShippingAddress,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	// Persist the initial order record.
	if err := s.repo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("create order record: %w", err)
	}

	// Publish order.created event.
	if s.publisher != nil {
		if err := s.publisher.Publish(ctx, "order.created", order); err != nil {
			log.Printf("failed to publish order.created: %v", err)
		}
	}

	// Run the saga.
	sagaOrch := saga.NewCreateOrderSaga(saga.CreateOrderSagaParams{
		Order:         order,
		ProductClient: s.productClient,
		PaymentClient: s.paymentClient,
		Repo:          s.repo,
		Publisher:     s.publisher,
	})

	result := sagaOrch.Execute(ctx)
	if result.Status != saga.SagaStatusCompleted {
		// Saga failed -- mark the persisted order as cancelled.
		_ = s.repo.UpdateStatus(ctx, order.ID, model.OrderStatusCancelled)
		order.Status = model.OrderStatusCancelled

		if s.publisher != nil {
			_ = s.publisher.Publish(ctx, "order.cancelled", order)
		}

		return order, fmt.Errorf("order saga failed: %w", result.Error)
	}

	return order, nil
}

// GetOrder retrieves a single order by ID.
func (s *OrderService) GetOrder(ctx context.Context, id string) (*model.Order, error) {
	order, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get order: %w", err)
	}
	return order, nil
}

// ListOrders returns all orders belonging to a user.
func (s *OrderService) ListOrders(ctx context.Context, userID string) ([]*model.Order, error) {
	orders, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

// UpdateOrderStatus changes an order's status after validation.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	if !model.ValidStatus(status) {
		return fmt.Errorf("invalid order status: %s", status)
	}

	if err := s.repo.UpdateStatus(ctx, id, status); err != nil {
		return fmt.Errorf("update order status: %w", err)
	}

	if s.publisher != nil {
		_ = s.publisher.Publish(ctx, "order.updated", map[string]string{
			"order_id": id,
			"status":   status,
		})
	}

	return nil
}

// CancelOrder cancels an order that is still in a cancellable state.
func (s *OrderService) CancelOrder(ctx context.Context, id string) error {
	order, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}

	switch order.Status {
	case model.OrderStatusDelivered, model.OrderStatusCancelled, model.OrderStatusRefunded:
		return fmt.Errorf("order %s cannot be cancelled in status %s", id, order.Status)
	}

	if err := s.repo.UpdateStatus(ctx, id, model.OrderStatusCancelled); err != nil {
		return fmt.Errorf("cancel order: %w", err)
	}

	if s.publisher != nil {
		_ = s.publisher.Publish(ctx, "order.cancelled", map[string]string{
			"order_id": id,
		})
	}

	return nil
}
