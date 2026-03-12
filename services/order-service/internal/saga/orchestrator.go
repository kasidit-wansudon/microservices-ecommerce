package saga

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
)

// ---------- Saga framework types ----------

// SagaStatus represents the final outcome of a saga execution.
type SagaStatus string

const (
	SagaStatusCompleted    SagaStatus = "completed"
	SagaStatusFailed       SagaStatus = "failed"
	SagaStatusCompensated  SagaStatus = "compensated"
	SagaStatusCompenseFail SagaStatus = "compensate_failed"
)

// SagaResult captures the result of running a saga.
type SagaResult struct {
	Status         SagaStatus
	Error          error
	CompletedSteps []string
	FailedStep     string
}

// SagaStep defines a single forward + compensating action.
type SagaStep interface {
	// Name returns a human-readable identifier for the step.
	Name() string
	// Execute runs the forward action.
	Execute(ctx context.Context) error
	// Compensate runs the compensating (rollback) action.
	Compensate(ctx context.Context) error
}

// SagaOrchestrator executes an ordered list of SagaSteps with automatic
// compensation on failure.
type SagaOrchestrator struct {
	name  string
	steps []SagaStep
}

// NewSagaOrchestrator creates a new orchestrator with the given name and steps.
func NewSagaOrchestrator(name string, steps []SagaStep) *SagaOrchestrator {
	return &SagaOrchestrator{
		name:  name,
		steps: steps,
	}
}

// Execute runs every step in order. If a step fails, it runs compensations
// for all previously completed steps in reverse order.
func (o *SagaOrchestrator) Execute(ctx context.Context) *SagaResult {
	result := &SagaResult{
		CompletedSteps: make([]string, 0, len(o.steps)),
	}

	log.Printf("[saga:%s] starting saga with %d steps", o.name, len(o.steps))

	for i, step := range o.steps {
		log.Printf("[saga:%s] step %d/%d: executing %q", o.name, i+1, len(o.steps), step.Name())

		if err := step.Execute(ctx); err != nil {
			log.Printf("[saga:%s] step %q failed: %v", o.name, step.Name(), err)
			result.Status = SagaStatusFailed
			result.Error = fmt.Errorf("step %q failed: %w", step.Name(), err)
			result.FailedStep = step.Name()

			// Compensate completed steps in reverse order.
			o.compensate(ctx, result)
			return result
		}

		log.Printf("[saga:%s] step %q completed successfully", o.name, step.Name())
		result.CompletedSteps = append(result.CompletedSteps, step.Name())
	}

	log.Printf("[saga:%s] all steps completed successfully", o.name)
	result.Status = SagaStatusCompleted
	return result
}

// compensate runs compensating actions for every completed step in reverse order.
func (o *SagaOrchestrator) compensate(ctx context.Context, result *SagaResult) {
	log.Printf("[saga:%s] starting compensation for %d completed steps", o.name, len(result.CompletedSteps))

	for i := len(result.CompletedSteps) - 1; i >= 0; i-- {
		stepName := result.CompletedSteps[i]
		step := o.steps[i]

		log.Printf("[saga:%s] compensating step %q", o.name, stepName)
		if err := step.Compensate(ctx); err != nil {
			log.Printf("[saga:%s] compensation for step %q failed: %v", o.name, stepName, err)
			result.Status = SagaStatusCompenseFail
			result.Error = fmt.Errorf("compensation failed for %q: %w (original: %v)", stepName, err, result.Error)
			return
		}
		log.Printf("[saga:%s] compensation for step %q succeeded", o.name, stepName)
	}

	if result.Status == SagaStatusFailed {
		result.Status = SagaStatusCompensated
	}
}

// ---------- Product service client interface ----------

// ProductServiceClient abstracts calls to the product service.
type ProductServiceClient interface {
	// ValidateInventory checks whether all items have sufficient stock.
	ValidateInventory(ctx context.Context, items []model.OrderItem) error
	// ReserveInventory reserves stock for the given items.
	ReserveInventory(ctx context.Context, orderID string, items []model.OrderItem) error
	// ReleaseInventory releases previously reserved stock.
	ReleaseInventory(ctx context.Context, orderID string, items []model.OrderItem) error
}

// ---------- Payment service client interface ----------

// PaymentServiceClient abstracts calls to the payment service.
type PaymentServiceClient interface {
	// ProcessPayment charges the customer for the order.
	ProcessPayment(ctx context.Context, orderID string, userID string, amount float64) (paymentID string, err error)
	// RefundPayment refunds a previously processed payment.
	RefundPayment(ctx context.Context, paymentID string) error
}

// ---------- Event publisher interface ----------

// EventPublisher abstracts event publishing (e.g. RabbitMQ).
type EventPublisher interface {
	Publish(ctx context.Context, event string, payload interface{}) error
}

// ---------- Concrete saga steps ----------

// ValidateInventoryStep checks product availability.
type ValidateInventoryStep struct {
	productClient ProductServiceClient
	items         []model.OrderItem
}

func (s *ValidateInventoryStep) Name() string { return "validate_inventory" }

func (s *ValidateInventoryStep) Execute(ctx context.Context) error {
	return s.productClient.ValidateInventory(ctx, s.items)
}

func (s *ValidateInventoryStep) Compensate(_ context.Context) error {
	// Validation is read-only; nothing to compensate.
	return nil
}

// ReserveInventoryStep reserves stock and can release it on compensation.
type ReserveInventoryStep struct {
	productClient ProductServiceClient
	orderID       string
	items         []model.OrderItem
}

func (s *ReserveInventoryStep) Name() string { return "reserve_inventory" }

func (s *ReserveInventoryStep) Execute(ctx context.Context) error {
	return s.productClient.ReserveInventory(ctx, s.orderID, s.items)
}

func (s *ReserveInventoryStep) Compensate(ctx context.Context) error {
	log.Printf("[compensate] releasing inventory for order %s", s.orderID)
	return s.productClient.ReleaseInventory(ctx, s.orderID, s.items)
}

// ProcessPaymentStep charges the customer and stores the payment ID on the order.
type ProcessPaymentStep struct {
	paymentClient PaymentServiceClient
	order         *model.Order
}

func (s *ProcessPaymentStep) Name() string { return "process_payment" }

func (s *ProcessPaymentStep) Execute(ctx context.Context) error {
	paymentID, err := s.paymentClient.ProcessPayment(ctx, s.order.ID, s.order.UserID, s.order.TotalAmount)
	if err != nil {
		return fmt.Errorf("payment processing failed: %w", err)
	}
	s.order.PaymentID = paymentID
	s.order.Status = model.OrderStatusPaid
	return nil
}

func (s *ProcessPaymentStep) Compensate(ctx context.Context) error {
	if s.order.PaymentID == "" {
		return nil
	}
	log.Printf("[compensate] refunding payment %s for order %s", s.order.PaymentID, s.order.ID)
	return s.paymentClient.RefundPayment(ctx, s.order.PaymentID)
}

// ConfirmOrderStep persists the final order state and publishes an event.
type ConfirmOrderStep struct {
	repo      repository.OrderRepository
	publisher EventPublisher
	order     *model.Order
}

func (s *ConfirmOrderStep) Name() string { return "confirm_order" }

func (s *ConfirmOrderStep) Execute(ctx context.Context) error {
	s.order.Status = model.OrderStatusConfirmed
	s.order.UpdatedAt = time.Now()

	if err := s.repo.Update(ctx, s.order); err != nil {
		return fmt.Errorf("confirm order in database: %w", err)
	}

	if s.publisher != nil {
		if err := s.publisher.Publish(ctx, "order.confirmed", s.order); err != nil {
			log.Printf("[confirm_order] failed to publish event: %v", err)
			// Non-fatal: order is already confirmed in DB.
		}
	}
	return nil
}

func (s *ConfirmOrderStep) Compensate(ctx context.Context) error {
	log.Printf("[compensate] reverting order %s to cancelled", s.order.ID)
	s.order.Status = model.OrderStatusCancelled
	s.order.UpdatedAt = time.Now()
	return s.repo.Update(ctx, s.order)
}

// ---------- CreateOrderSaga builder ----------

// CreateOrderSagaParams groups everything needed to build the saga.
type CreateOrderSagaParams struct {
	Order         *model.Order
	ProductClient ProductServiceClient
	PaymentClient PaymentServiceClient
	Repo          repository.OrderRepository
	Publisher     EventPublisher
}

// NewCreateOrderSaga constructs a SagaOrchestrator configured with the four
// standard steps for creating an order:
//
//  1. Validate inventory (read-only check)
//  2. Reserve inventory  (compensate: release)
//  3. Process payment    (compensate: refund)
//  4. Confirm order      (compensate: cancel)
func NewCreateOrderSaga(p CreateOrderSagaParams) *SagaOrchestrator {
	steps := []SagaStep{
		&ValidateInventoryStep{
			productClient: p.ProductClient,
			items:         p.Order.Items,
		},
		&ReserveInventoryStep{
			productClient: p.ProductClient,
			orderID:       p.Order.ID,
			items:         p.Order.Items,
		},
		&ProcessPaymentStep{
			paymentClient: p.PaymentClient,
			order:         p.Order,
		},
		&ConfirmOrderStep{
			repo:      p.Repo,
			publisher: p.Publisher,
			order:     p.Order,
		},
	}

	return NewSagaOrchestrator("create_order", steps)
}
