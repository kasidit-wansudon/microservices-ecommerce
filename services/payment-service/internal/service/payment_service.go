package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/paymentintent"
	"github.com/stripe/stripe-go/v76/refund"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
)

// PaymentService handles payment business logic with Stripe integration.
type PaymentService struct {
	repo        repository.PaymentRepository
	redisClient *redis.Client
	stripeReady bool
}

// NewPaymentService creates a new PaymentService.
func NewPaymentService(repo repository.PaymentRepository, redisClient *redis.Client, stripeSecretKey string) *PaymentService {
	stripeReady := false
	if stripeSecretKey != "" {
		stripe.Key = stripeSecretKey
		stripeReady = true
		log.Println("Stripe API key configured")
	} else {
		log.Println("WARNING: Stripe API key not set - running in fallback mode")
	}

	return &PaymentService{
		repo:        repo,
		redisClient: redisClient,
		stripeReady: stripeReady,
	}
}

// ProcessPayment creates a Stripe PaymentIntent and stores the payment record.
// It uses idempotency keys to prevent duplicate charges.
func (s *PaymentService) ProcessPayment(ctx context.Context, req *model.ProcessPaymentRequest) (*model.ProcessPaymentResponse, error) {
	// Check idempotency key in Redis first for fast lookup.
	cachedPaymentID, err := s.redisClient.Get(ctx, idempotencyRedisKey(req.IdempotencyKey)).Result()
	if err == nil && cachedPaymentID != "" {
		existing, err := s.repo.GetByID(cachedPaymentID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch cached payment: %w", err)
		}
		if existing != nil {
			return &model.ProcessPaymentResponse{
				PaymentID:    existing.ID,
				ClientSecret: "",
				Status:       existing.Status,
			}, nil
		}
	}

	// Check idempotency key in database as fallback.
	existing, err := s.repo.GetByIdempotencyKey(req.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check idempotency key: %w", err)
	}
	if existing != nil {
		// Cache in Redis for future fast lookups.
		s.cacheIdempotencyKey(ctx, req.IdempotencyKey, existing.ID)
		return &model.ProcessPaymentResponse{
			PaymentID:    existing.ID,
			ClientSecret: "",
			Status:       existing.Status,
		}, nil
	}

	// Create the payment record.
	payment := &model.Payment{
		ID:             uuid.New().String(),
		OrderID:        req.OrderID,
		UserID:         req.UserID,
		Amount:         req.Amount,
		Currency:       req.Currency,
		Status:         model.PaymentStatusPending,
		IdempotencyKey: req.IdempotencyKey,
	}

	var clientSecret string

	if s.stripeReady {
		// Create Stripe PaymentIntent.
		params := &stripe.PaymentIntentParams{
			Amount:   stripe.Int64(req.Amount),
			Currency: stripe.String(req.Currency),
			AutomaticPaymentMethods: &stripe.PaymentIntentAutomaticPaymentMethodsParams{
				Enabled: stripe.Bool(true),
			},
			Metadata: map[string]string{
				"payment_id": payment.ID,
				"order_id":   req.OrderID,
				"user_id":    req.UserID,
			},
		}
		params.IdempotencyKey = stripe.String(req.IdempotencyKey)

		pi, err := paymentintent.New(params)
		if err != nil {
			payment.Status = model.PaymentStatusFailed
			if createErr := s.repo.Create(payment); createErr != nil {
				log.Printf("failed to store failed payment: %v", createErr)
			}
			return nil, fmt.Errorf("failed to create Stripe PaymentIntent: %w", err)
		}

		payment.StripePaymentIntentID = pi.ID
		payment.Status = model.PaymentStatusProcessing
		clientSecret = pi.ClientSecret
	} else {
		// Fallback mode without Stripe: simulate a payment intent ID.
		payment.StripePaymentIntentID = "pi_fallback_" + payment.ID
		payment.Status = model.PaymentStatusProcessing
		clientSecret = "fallback_secret_" + payment.ID
	}

	if err := s.repo.Create(payment); err != nil {
		return nil, fmt.Errorf("failed to store payment: %w", err)
	}

	// Cache the idempotency key -> payment ID mapping.
	s.cacheIdempotencyKey(ctx, req.IdempotencyKey, payment.ID)

	return &model.ProcessPaymentResponse{
		PaymentID:    payment.ID,
		ClientSecret: clientSecret,
		Status:       payment.Status,
	}, nil
}

// GetPayment retrieves a payment by ID.
func (s *PaymentService) GetPayment(ctx context.Context, id string) (*model.Payment, error) {
	payment, err := s.repo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("failed to get payment: %w", err)
	}
	return payment, nil
}

// GetPaymentByOrderID retrieves a payment by its associated order ID.
func (s *PaymentService) GetPaymentByOrderID(ctx context.Context, orderID string) (*model.Payment, error) {
	payment, err := s.repo.GetByOrderID(orderID)
	if err != nil {
		return nil, fmt.Errorf("failed to get payment by order ID: %w", err)
	}
	return payment, nil
}

// RefundPayment creates a refund for a payment via Stripe.
func (s *PaymentService) RefundPayment(ctx context.Context, paymentID string, req *model.RefundRequest) (*model.Refund, error) {
	payment, err := s.repo.GetByID(paymentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get payment: %w", err)
	}
	if payment == nil {
		return nil, fmt.Errorf("payment not found: %s", paymentID)
	}

	if payment.Status != model.PaymentStatusSucceeded && payment.Status != model.PaymentStatusPartiallyRefunded {
		return nil, fmt.Errorf("payment cannot be refunded in status: %s", payment.Status)
	}

	refundRecord := &model.Refund{
		ID:        uuid.New().String(),
		PaymentID: paymentID,
		Amount:    req.Amount,
		Reason:    req.Reason,
		Status:    model.PaymentStatusPending,
	}

	if s.stripeReady {
		params := &stripe.RefundParams{
			PaymentIntent: stripe.String(payment.StripePaymentIntentID),
			Amount:        stripe.Int64(req.Amount),
		}
		params.AddMetadata("reason", req.Reason)
		params.AddMetadata("payment_id", paymentID)

		r, err := refund.New(params)
		if err != nil {
			return nil, fmt.Errorf("failed to create Stripe refund: %w", err)
		}
		refundRecord.StripeRefundID = r.ID
		refundRecord.Status = string(r.Status)
	} else {
		// Fallback mode.
		refundRecord.StripeRefundID = "re_fallback_" + refundRecord.ID
		refundRecord.Status = model.PaymentStatusSucceeded
	}

	if err := s.repo.CreateRefund(refundRecord); err != nil {
		return nil, fmt.Errorf("failed to store refund: %w", err)
	}

	// Update payment status.
	if req.Amount >= payment.Amount {
		payment.Status = model.PaymentStatusRefunded
	} else {
		payment.Status = model.PaymentStatusPartiallyRefunded
	}
	if err := s.repo.Update(payment); err != nil {
		return nil, fmt.Errorf("failed to update payment status: %w", err)
	}

	return refundRecord, nil
}

// UpdatePaymentStatusByStripeID updates a payment status based on its Stripe PaymentIntent ID.
// This is used by webhook handlers.
func (s *PaymentService) UpdatePaymentStatusByStripeID(ctx context.Context, stripePaymentIntentID string, status string) error {
	// We need to look up the payment by Stripe PI ID. Since the repository
	// interface uses order ID and payment ID, we use a direct query approach.
	// In practice, we rely on the webhook handler to locate via metadata or
	// perform a lookup. Here we search by iterating - in production, add a
	// repo method for this. For now, update via the payment service layer.
	return fmt.Errorf("use UpdatePaymentStatus with a known payment instead")
}

// UpdatePaymentStatus updates the status of a known payment.
func (s *PaymentService) UpdatePaymentStatus(ctx context.Context, payment *model.Payment, status string) error {
	payment.Status = status
	return s.repo.Update(payment)
}

// GetPaymentByStripeIntentID looks up a payment by the Stripe PaymentIntent ID.
func (s *PaymentService) GetPaymentByStripeIntentID(stripeIntentID string) (*model.Payment, error) {
	// Use idempotency key or direct DB query. For simplicity, we scan through
	// the repository. In production, you'd add a dedicated repo method.
	// Here we use a fallback approach via the DB directly.
	return nil, fmt.Errorf("not implemented - use webhook metadata")
}

func (s *PaymentService) cacheIdempotencyKey(ctx context.Context, key, paymentID string) {
	err := s.redisClient.Set(ctx, idempotencyRedisKey(key), paymentID, 24*time.Hour).Err()
	if err != nil {
		log.Printf("WARNING: failed to cache idempotency key: %v", err)
	}
}

func idempotencyRedisKey(key string) string {
	return "idempotency:" + key
}
