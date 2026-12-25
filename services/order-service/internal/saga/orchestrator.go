package saga

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
)

const compensationTimeout = 30 * time.Second

// ---------- Saga framework types ----------

// SagaStatus represents the final outcome of a saga execution.
type SagaStatus string

const (
	SagaStatusCompleted    SagaStatus = "completed"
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

	// Undoing has to work even if the saga failed because its time ran out.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), compensationTimeout)
	defer cancel()

	result.Status = SagaStatusCompensated

	for i := len(result.CompletedSteps) - 1; i >= 0; i-- {
		stepName := result.CompletedSteps[i]
		step := o.steps[i]

		log.Printf("[saga:%s] compensating step %q", o.name, stepName)
		if err := step.Compensate(ctx); err != nil {
			log.Printf("[saga:%s] compensation for step %q failed: %v", o.name, stepName, err)
			result.Status = SagaStatusCompenseFail
			result.Error = errors.Join(result.Error, fmt.Errorf("compensation failed for %q: %w", stepName, err))
			continue // the other steps still have to be undone
		}
		log.Printf("[saga:%s] compensation for step %q succeeded", o.name, stepName)
	}
}

// ---------- Product service client interface ----------

// ProductServiceClient abstracts calls to the product service.
type ProductServiceClient interface {
	// Quote fills in name and price from the catalogue.
	Quote(ctx context.Context, items []model.CreateOrderItem) ([]model.OrderItem, error)
	// ValidateInventory checks whether all items have sufficient stock.
	ValidateInventory(ctx context.Context, items []model.OrderItem) error
	// ReserveInventory reserves stock for the given items.
	ReserveInventory(ctx context.Context, orderID string, items []model.OrderItem) error
	// ReleaseInventory puts back whatever the order reserved. It has to be safe to
	// repeat and safe to call if nothing was reserved.
	ReleaseInventory(ctx context.Context, orderID string) error
}

// ---------- Payment service client interface ----------

// PaymentResult is the outcome of a charge that was not refused.
type PaymentResult struct {
	PaymentID string
	// Completed is false while the customer still has to finish the payment, for
	// which the browser needs ClientSecret.
	Completed    bool
	ClientSecret string
}

// PaymentServiceClient abstracts calls to the payment service.
type PaymentServiceClient interface {
	// ProcessPayment charges the customer for the order.
	ProcessPayment(ctx context.Context, order *model.Order, paymentMethodID string) (*PaymentResult, error)
	// RefundPayment refunds or cancels a payment. It has to be safe to repeat.
	RefundPayment(ctx context.Context, paymentID, reason string) error
}

// ---------- Event publisher interface ----------

// EventPublisher abstracts event publishing (e.g. RabbitMQ).
type EventPublisher interface {
	Publish(ctx context.Context, routingKey string, payload any) error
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
	err := s.productClient.ReserveInventory(ctx, s.orderID, s.items)
	if err != nil {
		// The answer may have been lost after the stock was taken.
		if relErr := s.Compensate(context.WithoutCancel(ctx)); relErr != nil {
			log.Printf("releasing after a failed reservation of order %s: %v", s.orderID, relErr)
		}
	}
	return err
}

func (s *ReserveInventoryStep) Compensate(ctx context.Context) error {
	log.Printf("[compensate] releasing inventory for order %s", s.orderID)
	return s.productClient.ReleaseInventory(ctx, s.orderID)
}

// ProcessPaymentStep charges the customer and stores the payment ID on the order.
type ProcessPaymentStep struct {
	paymentClient   PaymentServiceClient
	order           *model.Order
	paymentMethodID string
}

func (s *ProcessPaymentStep) Name() string { return "process_payment" }

func (s *ProcessPaymentStep) Execute(ctx context.Context) error {
	result, err := s.paymentClient.ProcessPayment(ctx, s.order, s.paymentMethodID)
	if err != nil {
		return fmt.Errorf("payment failed: %w", err)
	}
	s.order.PaymentID = result.PaymentID
	s.order.PaymentClientSecret = result.ClientSecret
	s.order.Status = model.OrderStatusPaymentProcessing
	if result.Completed {
		s.order.Status = model.OrderStatusConfirmed
	}
	return nil
}

func (s *ProcessPaymentStep) Compensate(ctx context.Context) error {
	log.Printf("[compensate] refunding payment %s for order %s", s.order.PaymentID, s.order.ID)
	return s.paymentClient.RefundPayment(ctx, s.order.PaymentID, "order could not be completed")
}

// ConfirmOrderStep persists the result: confirmed, or waiting for the payment.
type ConfirmOrderStep struct {
	repo  repository.OrderRepository
	order *model.Order
}

func (s *ConfirmOrderStep) Name() string { return "confirm_order" }

func (s *ConfirmOrderStep) Execute(ctx context.Context) error {
	if err := s.repo.Update(ctx, s.order); err != nil {
		return fmt.Errorf("confirm order in database: %w", err)
	}
	return nil
}

// Compensate does nothing: this is the last step, and the caller marks a failed
// order as cancelled.
func (s *ConfirmOrderStep) Compensate(context.Context) error { return nil }

// ---------- CreateOrderSaga builder ----------

// CreateOrderSagaParams groups everything needed to build the saga.
type CreateOrderSagaParams struct {
	Order           *model.Order
	PaymentMethodID string
	ProductClient   ProductServiceClient
	PaymentClient   PaymentServiceClient
	Repo            repository.OrderRepository
}

// NewCreateOrderSaga constructs a SagaOrchestrator configured with the four
// standard steps for creating an order:
//
//  1. Validate inventory (read-only check)
//  2. Reserve inventory  (compensate: release)
//  3. Process payment    (compensate: refund)
//  4. Confirm order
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
			paymentClient:   p.PaymentClient,
			order:           p.Order,
			paymentMethodID: p.PaymentMethodID,
		},
		&ConfirmOrderStep{
			repo:  p.Repo,
			order: p.Order,
		},
	}

	return NewSagaOrchestrator("create_order", steps)
}
