package webhook

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/webhook"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
)

// StripeWebhookHandler handles incoming Stripe webhook events.
type StripeWebhookHandler struct {
	webhookSecret string
	repo          repository.PaymentRepository
}

// NewStripeWebhookHandler creates a new StripeWebhookHandler.
func NewStripeWebhookHandler(webhookSecret string, repo repository.PaymentRepository) *StripeWebhookHandler {
	return &StripeWebhookHandler{
		webhookSecret: webhookSecret,
		repo:          repo,
	}
}

// RegisterRoutes registers webhook routes on the Gin engine.
func (h *StripeWebhookHandler) RegisterRoutes(r *gin.Engine) {
	r.POST("/api/v1/webhooks/stripe", h.HandleWebhook)
}

// HandleWebhook handles POST /api/v1/webhooks/stripe.
func (h *StripeWebhookHandler) HandleWebhook(c *gin.Context) {
	const maxBodySize = 65536
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBodySize))
	if err != nil {
		log.Printf("Error reading webhook body: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}

	var event stripe.Event

	if h.webhookSecret != "" {
		// Verify the webhook signature when secret is configured.
		sigHeader := c.GetHeader("Stripe-Signature")
		event, err = webhook.ConstructEvent(body, sigHeader, h.webhookSecret)
		if err != nil {
			log.Printf("Webhook signature verification failed: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
			return
		}
	} else {
		// Fallback: parse the event without signature verification (development only).
		log.Println("WARNING: Stripe webhook secret not configured, skipping signature verification")
		if err := json.Unmarshal(body, &event); err != nil {
			log.Printf("Failed to parse webhook event: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid event payload"})
			return
		}
	}

	switch event.Type {
	case "payment_intent.succeeded":
		if err := h.handlePaymentIntentSucceeded(event); err != nil {
			log.Printf("Error handling payment_intent.succeeded: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process event"})
			return
		}
	case "payment_intent.payment_failed":
		if err := h.handlePaymentIntentFailed(event); err != nil {
			log.Printf("Error handling payment_intent.payment_failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process event"})
			return
		}
	case "charge.refunded":
		if err := h.handleChargeRefunded(event); err != nil {
			log.Printf("Error handling charge.refunded: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process event"})
			return
		}
	default:
		log.Printf("Unhandled webhook event type: %s", event.Type)
	}

	c.JSON(http.StatusOK, gin.H{"received": true})
}

func (h *StripeWebhookHandler) handlePaymentIntentSucceeded(event stripe.Event) error {
	var pi stripe.PaymentIntent
	if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
		return fmt.Errorf("failed to unmarshal payment intent: %w", err)
	}

	paymentID := pi.Metadata["payment_id"]
	if paymentID == "" {
		log.Printf("No payment_id in PaymentIntent metadata for %s", pi.ID)
		return nil
	}

	payment, err := h.repo.GetByID(paymentID)
	if err != nil {
		return fmt.Errorf("failed to get payment %s: %w", paymentID, err)
	}
	if payment == nil {
		log.Printf("Payment not found for ID %s (Stripe PI: %s)", paymentID, pi.ID)
		return nil
	}

	payment.Status = model.PaymentStatusSucceeded
	if err := h.repo.Update(payment); err != nil {
		return fmt.Errorf("failed to update payment status: %w", err)
	}

	log.Printf("Payment %s marked as succeeded (Stripe PI: %s)", paymentID, pi.ID)
	return nil
}

func (h *StripeWebhookHandler) handlePaymentIntentFailed(event stripe.Event) error {
	var pi stripe.PaymentIntent
	if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
		return fmt.Errorf("failed to unmarshal payment intent: %w", err)
	}

	paymentID := pi.Metadata["payment_id"]
	if paymentID == "" {
		log.Printf("No payment_id in PaymentIntent metadata for %s", pi.ID)
		return nil
	}

	payment, err := h.repo.GetByID(paymentID)
	if err != nil {
		return fmt.Errorf("failed to get payment %s: %w", paymentID, err)
	}
	if payment == nil {
		log.Printf("Payment not found for ID %s (Stripe PI: %s)", paymentID, pi.ID)
		return nil
	}

	payment.Status = model.PaymentStatusFailed
	if err := h.repo.Update(payment); err != nil {
		return fmt.Errorf("failed to update payment status: %w", err)
	}

	log.Printf("Payment %s marked as failed (Stripe PI: %s)", paymentID, pi.ID)
	return nil
}

func (h *StripeWebhookHandler) handleChargeRefunded(event stripe.Event) error {
	var charge stripe.Charge
	if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
		return fmt.Errorf("failed to unmarshal charge: %w", err)
	}

	// Stripe Charge has a PaymentIntent field.
	if charge.PaymentIntent == nil {
		log.Printf("No PaymentIntent on charge %s", charge.ID)
		return nil
	}

	paymentID := charge.PaymentIntent.Metadata["payment_id"]
	if paymentID == "" {
		log.Printf("No payment_id in charge metadata for %s", charge.ID)
		return nil
	}

	payment, err := h.repo.GetByID(paymentID)
	if err != nil {
		return fmt.Errorf("failed to get payment %s: %w", paymentID, err)
	}
	if payment == nil {
		log.Printf("Payment not found for ID %s", paymentID)
		return nil
	}

	if charge.AmountRefunded >= charge.Amount {
		payment.Status = model.PaymentStatusRefunded
	} else {
		payment.Status = model.PaymentStatusPartiallyRefunded
	}

	if err := h.repo.Update(payment); err != nil {
		return fmt.Errorf("failed to update payment status: %w", err)
	}

	log.Printf("Payment %s updated after charge.refunded event", paymentID)
	return nil
}
