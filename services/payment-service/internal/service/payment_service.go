package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/gateway"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
)

const announceTimeout = 2 * time.Second

// EventPublisher announces results to the other services.
type EventPublisher interface {
	Publish(ctx context.Context, routingKey string, payload any) error
}

// PaymentEvent is the message on the payment_events exchange. The order and the
// notification service read it, so the field names are a contract.
type PaymentEvent struct {
	PaymentID     string  `json:"paymentId"`
	OrderID       string  `json:"orderId"`
	UserID        string  `json:"userId"`
	CustomerName  string  `json:"customerName"`
	CustomerEmail string  `json:"customerEmail"`
	Amount        float64 `json:"amount"` // in major units, e.g. 12.50
	Currency      string  `json:"currency"`
	Status        string  `json:"status"`
	FailureReason string  `json:"failureReason,omitempty"`
	Timestamp     string  `json:"timestamp"`
}

// PaymentService handles payment business logic.
type PaymentService struct {
	repo      repository.PaymentRepository
	gateway   gateway.Gateway
	publisher EventPublisher
}

// NewPaymentService creates a new PaymentService.
func NewPaymentService(repo repository.PaymentRepository, gw gateway.Gateway, publisher EventPublisher) *PaymentService {
	return &PaymentService{repo: repo, gateway: gw, publisher: publisher}
}

// ProcessPayment charges the customer once per idempotency key. The payment is
// recorded before the provider is asked, so that a crash in between leaves a
// trace and a repeated call continues where the first one stopped.
func (s *PaymentService) ProcessPayment(ctx context.Context, req *model.ProcessPaymentRequest) (*model.ProcessPaymentResponse, error) {
	if req.OrderID == "" || req.UserID == "" || req.IdempotencyKey == "" || req.Amount <= 0 || len(req.Currency) != 3 {
		return nil, fmt.Errorf("%w: order, user, positive amount, currency and idempotency key are required", model.ErrInvalid)
	}

	payment, err := s.repo.CreateOrGet(ctx, &model.Payment{
		ID:             uuid.New().String(),
		OrderID:        req.OrderID,
		UserID:         req.UserID,
		Amount:         req.Amount,
		Currency:       strings.ToLower(req.Currency),
		Status:         model.PaymentStatusPending,
		IdempotencyKey: req.IdempotencyKey,
		CustomerEmail:  req.CustomerEmail,
		CustomerName:   req.CustomerName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to store payment: %w", err)
	}
	if payment.OrderID != req.OrderID || payment.UserID != req.UserID || payment.Amount != req.Amount {
		return nil, fmt.Errorf("%w: idempotency key was already used for another payment", model.ErrInvalid)
	}

	resp := &model.ProcessPaymentResponse{PaymentID: payment.ID, Status: payment.Status}
	switch payment.Status {
	case model.PaymentStatusPending:
		// New, or an earlier call never got an answer. Go on.
	case model.PaymentStatusProcessing:
		// The customer still has to pay and needs the client secret again.
		intent, err := s.gateway.Get(ctx, payment.StripePaymentIntentID)
		if err != nil {
			return nil, err
		}
		resp.ClientSecret = intent.ClientSecret
		return resp, nil
	default:
		return resp, nil
	}

	intent, err := s.gateway.Create(ctx, payment, req.PaymentMethodID)
	if errors.Is(err, model.ErrDeclined) {
		if _, dbErr := s.repo.Transition(ctx, payment.ID, model.PaymentStatusFailed, "", model.PaymentStatusPending); dbErr != nil {
			log.Printf("failed to store declined payment %s: %v", payment.ID, dbErr)
		}
		return nil, err
	}
	if err != nil {
		return nil, err // outcome unknown: stays pending, a retry or the webhook settles it
	}

	if _, err := s.repo.Transition(ctx, payment.ID, intent.Status, intent.ID, model.PaymentStatusPending); err != nil {
		return nil, fmt.Errorf("failed to store payment result: %w", err)
	}
	if intent.Status == model.PaymentStatusSucceeded {
		if err := s.announce(ctx, payment.ID, intent.Status, ""); err != nil {
			log.Printf("payment %s succeeded but the event was not sent: %v", payment.ID, err)
		}
	}

	resp.Status = intent.Status
	resp.ClientSecret = intent.ClientSecret
	return resp, nil
}

// GetPayment retrieves a payment by ID.
func (s *PaymentService) GetPayment(ctx context.Context, id string) (*model.Payment, error) {
	return s.repo.GetByID(ctx, id)
}

// GetPaymentByOrderID retrieves the latest payment of an order.
func (s *PaymentService) GetPaymentByOrderID(ctx context.Context, orderID string) (*model.Payment, error) {
	return s.repo.GetByOrderID(ctx, orderID)
}

// RefundPayment gives money back. Amount 0 means everything that is left, and
// then it is safe to repeat. A payment that was not completed is cancelled.
//
// model.ErrRefused means that the money stays where it is. After any other error
// of the provider nobody knows; the refund stays open, and the next request for
// the same amount (or for everything) continues it.
func (s *PaymentService) RefundPayment(ctx context.Context, paymentID string, req *model.RefundRequest) (*model.Refund, error) {
	var done *model.Refund
	for {
		payment, err := s.repo.GetByID(ctx, paymentID)
		if err != nil {
			return nil, err
		}
		refund := &model.Refund{
			ID:        uuid.New().String(),
			PaymentID: paymentID,
			Amount:    req.Amount,
			Reason:    req.Reason,
			Status:    model.PaymentStatusPending,
		}

		switch payment.Status {
		case model.PaymentStatusPending, model.PaymentStatusProcessing:
			outcome := model.PaymentStatusCancelled
			if payment.StripePaymentIntentID != "" {
				if err := s.gateway.Cancel(ctx, payment.StripePaymentIntentID); err != nil {
					// Perhaps it is cancelled already, or was paid a moment ago.
					intent, getErr := s.gateway.Get(ctx, payment.StripePaymentIntentID)
					if getErr != nil || intent.Status == model.PaymentStatusProcessing {
						return nil, err
					}
					outcome = intent.Status
				}
			}
			if _, err := s.repo.Transition(ctx, paymentID, outcome, "",
				model.PaymentStatusPending, model.PaymentStatusProcessing); err != nil {
				return nil, err
			}
			if outcome == model.PaymentStatusSucceeded {
				continue // give it back
			}
			refund.Amount, refund.Status = 0, model.PaymentStatusCancelled
			return refund, nil

		case model.PaymentStatusSucceeded, model.PaymentStatusPartiallyRefunded:
			// handled below

		default: // cancelled, failed or refunded
			if req.Amount != 0 {
				return nil, fmt.Errorf("%w: nothing left to refund", model.ErrInvalid)
			}
			if done != nil {
				return done, nil
			}
			refund.Status = payment.Status
			return refund, nil
		}

		// Record the refund first: this checks the amount under a lock, so two
		// refunds at the same time cannot give back more than was paid.
		if err := s.repo.StartRefund(ctx, refund); err != nil {
			return nil, err
		}
		if refund.Status == model.PaymentStatusRefunded {
			return refund, nil // another request was faster
		}
		if err := s.payOut(ctx, payment.StripePaymentIntentID, refund); err != nil {
			return nil, err
		}
		if req.Amount != 0 {
			return refund, nil
		}
		done = refund // it may have been an older, partial one: look again
	}
}

// payOut asks the provider for a recorded refund and stores the outcome.
func (s *PaymentService) payOut(ctx context.Context, intentID string, refund *model.Refund) error {
	refundID, gwErr := s.gateway.Refund(ctx, intentID, refund)
	if gwErr != nil && !errors.Is(gwErr, model.ErrRefused) {
		return fmt.Errorf("refund %s has no known outcome yet: %w", refund.ID, gwErr)
	}
	refund.StripeRefundID = refundID
	refund.Status = model.PaymentStatusSucceeded
	if gwErr != nil {
		refund.Status = model.PaymentStatusFailed
	}

	// The provider may have used up the caller's time.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.FinishRefund(ctx, refund); err != nil {
		return fmt.Errorf("failed to store refund %s: %w", refund.ID, err)
	}
	return gwErr
}

// MarkSucceeded handles the provider's message that a payment went through. An
// error means the message has to be delivered again.
func (s *PaymentService) MarkSucceeded(ctx context.Context, paymentID, intentID string) error {
	// The customer may try again after a failure, and may have paid in the very
	// moment the payment was cancelled; the order service then sends it back.
	return s.settle(ctx, paymentID, intentID, model.PaymentStatusSucceeded, "",
		model.PaymentStatusPending, model.PaymentStatusProcessing, model.PaymentStatusFailed, model.PaymentStatusCancelled)
}

// MarkFailed handles the provider's message that a payment was refused.
func (s *PaymentService) MarkFailed(ctx context.Context, paymentID, intentID, reason string) error {
	return s.settle(ctx, paymentID, intentID, model.PaymentStatusFailed, reason,
		model.PaymentStatusPending, model.PaymentStatusProcessing)
}

func (s *PaymentService) settle(ctx context.Context, paymentID, intentID, status, reason string, from ...string) error {
	if _, err := s.repo.Transition(ctx, paymentID, status, intentID, from...); err != nil {
		return err
	}
	// Also if nothing changed: this may be the second delivery because
	// announcing it failed the first time.
	err := s.announce(ctx, paymentID, status, reason)
	if errors.Is(err, model.ErrNotFound) {
		log.Printf("ignoring event for unknown payment %s", paymentID)
		return nil
	}
	return err
}

// MarkRefunded records what the provider has refunded so far in total. Part of
// it may have been made by hand in the Stripe dashboard.
func (s *PaymentService) MarkRefunded(ctx context.Context, intentID string, total int64) error {
	payment, err := s.repo.GetByIntentID(ctx, intentID)
	if errors.Is(err, model.ErrNotFound) {
		log.Printf("ignoring refund of unknown intent %s", intentID)
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.SyncRefunds(ctx, payment.ID, total)
}

// announce tells the other services that the payment has reached the status, once.
// It has its own short limit: a broker that does not answer must not use up the
// time of a caller who only wants to know whether the payment went through.
func (s *PaymentService) announce(ctx context.Context, paymentID, status, reason string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), announceTimeout)
	defer cancel()
	return s.repo.Announce(ctx, paymentID, status, func(p *model.Payment) error {
		return s.publisher.Publish(ctx, "payment."+p.Status, PaymentEvent{
			PaymentID:     p.ID,
			OrderID:       p.OrderID,
			UserID:        p.UserID,
			CustomerName:  p.CustomerName,
			CustomerEmail: p.CustomerEmail,
			Amount:        float64(p.Amount) / 100,
			Currency:      strings.ToUpper(p.Currency),
			Status:        p.Status,
			FailureReason: reason,
			Timestamp:     time.Now().UTC().Format(time.RFC3339),
		})
	})
}
