// Package gateway talks to the payment provider.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/client"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
)

// Intent is the provider's view of a payment.
type Intent struct {
	ID           string
	ClientSecret string
	Status       string // one of the model.PaymentStatus* values
}

// Gateway is everything the payment service needs from a payment provider.
type Gateway interface {
	// Create starts a payment. It is safe to repeat for the same payment.
	// model.ErrDeclined means the provider said no; any other error means that
	// the outcome is unknown.
	Create(ctx context.Context, p *model.Payment, paymentMethodID string) (*Intent, error)
	Get(ctx context.Context, intentID string) (*Intent, error)
	Cancel(ctx context.Context, intentID string) error
	// Refund returns the provider's refund ID. It is safe to repeat for the same
	// refund. model.ErrRefused means the provider said no; any other error means
	// that the outcome is unknown.
	Refund(ctx context.Context, intentID string, r *model.Refund) (string, error)
}

// Stripe is the real provider.
type Stripe struct {
	api *client.API
}

// NewStripe creates a gateway for the given secret key.
func NewStripe(secretKey string) *Stripe {
	return &Stripe{api: client.New(secretKey, nil)}
}

// Create implements Gateway.
func (s *Stripe) Create(ctx context.Context, p *model.Payment, paymentMethodID string) (*Intent, error) {
	params := &stripe.PaymentIntentParams{
		Amount:   stripe.Int64(p.Amount),
		Currency: stripe.String(p.Currency),
		AutomaticPaymentMethods: &stripe.PaymentIntentAutomaticPaymentMethodsParams{
			Enabled: stripe.Bool(true),
		},
		// Stripe copies this metadata to the charge, which is how the
		// charge.refunded webhook finds the payment again.
		Metadata: map[string]string{
			"payment_id": p.ID,
			"order_id":   p.OrderID,
			"user_id":    p.UserID,
		},
	}
	if paymentMethodID != "" {
		params.PaymentMethod = stripe.String(paymentMethodID)
		params.Confirm = stripe.Bool(true)
		// Nobody is there to follow a redirect to the bank.
		params.AutomaticPaymentMethods.AllowRedirects = stripe.String("never")
	}
	params.Context = ctx
	params.SetIdempotencyKey(p.ID)

	pi, err := s.api.PaymentIntents.New(params)
	if err != nil {
		if msg, refused := refusal(err); refused {
			return nil, fmt.Errorf("%w: %s", model.ErrDeclined, msg)
		}
		return nil, fmt.Errorf("create PaymentIntent: %w", err)
	}
	return toIntent(pi), nil
}

// Get implements Gateway.
func (s *Stripe) Get(ctx context.Context, intentID string) (*Intent, error) {
	params := &stripe.PaymentIntentParams{}
	params.Context = ctx
	pi, err := s.api.PaymentIntents.Get(intentID, params)
	if err != nil {
		return nil, fmt.Errorf("get PaymentIntent: %w", err)
	}
	return toIntent(pi), nil
}

// Cancel implements Gateway.
func (s *Stripe) Cancel(ctx context.Context, intentID string) error {
	params := &stripe.PaymentIntentCancelParams{}
	params.Context = ctx
	if _, err := s.api.PaymentIntents.Cancel(intentID, params); err != nil {
		return fmt.Errorf("cancel PaymentIntent: %w", err)
	}
	return nil
}

// Refund implements Gateway.
func (s *Stripe) Refund(ctx context.Context, intentID string, r *model.Refund) (string, error) {
	params := &stripe.RefundParams{
		PaymentIntent: stripe.String(intentID),
		Amount:        stripe.Int64(r.Amount),
	}
	params.AddMetadata("reason", r.Reason)
	params.AddMetadata("payment_id", r.PaymentID)
	params.Context = ctx
	params.SetIdempotencyKey(r.ID)

	refund, err := s.api.Refunds.New(params)
	if err != nil {
		if msg, refused := refusal(err); refused {
			return "", fmt.Errorf("%w: %s", model.ErrRefused, msg)
		}
		return "", fmt.Errorf("create refund: %w", err)
	}
	return refund.ID, nil
}

// refusal tells an answer of Stripe that nothing was done from an error after
// which nobody knows.
func refusal(err error) (msg string, refused bool) {
	var stripeErr *stripe.Error
	if errors.As(err, &stripeErr) && stripeErr.HTTPStatusCode >= 400 && stripeErr.HTTPStatusCode < 500 &&
		stripeErr.HTTPStatusCode != 409 && stripeErr.HTTPStatusCode != 429 {
		return stripeErr.Msg, true
	}
	return "", false
}

func toIntent(pi *stripe.PaymentIntent) *Intent {
	status := model.PaymentStatusProcessing
	switch pi.Status {
	case stripe.PaymentIntentStatusSucceeded:
		status = model.PaymentStatusSucceeded
	case stripe.PaymentIntentStatusCanceled:
		status = model.PaymentStatusCancelled
	}
	return &Intent{ID: pi.ID, ClientSecret: pi.ClientSecret, Status: status}
}

// Simulated accepts payments without moving money, for local development. The
// payment method "pm_card_declined" is refused, so that the failure path can be
// tried out too.
type Simulated struct{}

// Create implements Gateway.
func (Simulated) Create(_ context.Context, p *model.Payment, paymentMethodID string) (*Intent, error) {
	if strings.HasSuffix(paymentMethodID, "declined") {
		return nil, fmt.Errorf("%w: simulated", model.ErrDeclined)
	}
	return &Intent{ID: "pi_simulated_" + p.ID, Status: model.PaymentStatusSucceeded}, nil
}

// Get implements Gateway.
func (Simulated) Get(_ context.Context, intentID string) (*Intent, error) {
	return &Intent{ID: intentID, Status: model.PaymentStatusSucceeded}, nil
}

// Cancel implements Gateway.
func (Simulated) Cancel(context.Context, string) error { return nil }

// Refund implements Gateway.
func (Simulated) Refund(_ context.Context, _ string, r *model.Refund) (string, error) {
	return "re_simulated_" + r.ID, nil
}
