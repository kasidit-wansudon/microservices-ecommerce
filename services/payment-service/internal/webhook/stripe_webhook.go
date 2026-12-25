package webhook

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/webhook"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
)

// StripeWebhookHandler handles incoming Stripe webhook events.
type StripeWebhookHandler struct {
	webhookSecret string
	payments      *service.PaymentService
}

// NewStripeWebhookHandler creates a new StripeWebhookHandler.
func NewStripeWebhookHandler(webhookSecret string, payments *service.PaymentService) *StripeWebhookHandler {
	return &StripeWebhookHandler{webhookSecret: webhookSecret, payments: payments}
}

// RegisterRoutes registers webhook routes on the Gin engine.
func (h *StripeWebhookHandler) RegisterRoutes(r *gin.Engine) {
	r.POST("/api/v1/webhooks/stripe", h.HandleWebhook)
}

// HandleWebhook handles POST /api/v1/webhooks/stripe. Any status outside 2xx
// makes Stripe deliver the event again later.
func (h *StripeWebhookHandler) HandleWebhook(c *gin.Context) {
	if h.webhookSecret == "" {
		// Not 503: anybody may call this, and the gateway shuts off a service that
		// keeps answering with that.
		c.JSON(http.StatusNotImplemented, gin.H{"error": "webhooks are not configured"})
		return
	}

	const maxBodySize = 1 << 20
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBodySize))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}

	// The account's API version is usually not the one this library was built
	// for. The few fields read below are the same in all of them.
	event, err := webhook.ConstructEventWithOptions(body, c.GetHeader("Stripe-Signature"), h.webhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		log.Printf("Webhook signature verification failed: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
		return
	}

	if err := h.handle(c, &event); err != nil {
		log.Printf("Error handling %s (%s): %v", event.Type, event.ID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process event"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"received": true})
}

func (h *StripeWebhookHandler) handle(c *gin.Context, event *stripe.Event) error {
	ctx := c.Request.Context()

	switch event.Type {
	case "payment_intent.succeeded", "payment_intent.payment_failed":
		var pi stripe.PaymentIntent
		if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
			return err
		}
		paymentID := pi.Metadata["payment_id"]
		if paymentID == "" {
			log.Printf("PaymentIntent %s was not created by this shop", pi.ID)
			return nil
		}
		if event.Type == "payment_intent.succeeded" {
			return h.payments.MarkSucceeded(ctx, paymentID, pi.ID)
		}
		reason := ""
		if pi.LastPaymentError != nil {
			reason = pi.LastPaymentError.Msg
		}
		return h.payments.MarkFailed(ctx, paymentID, pi.ID, reason)

	case "charge.refunded":
		var charge stripe.Charge
		if err := json.Unmarshal(event.Data.Raw, &charge); err != nil {
			return err
		}
		if charge.PaymentIntent == nil {
			return nil
		}
		return h.payments.MarkRefunded(ctx, charge.PaymentIntent.ID, charge.AmountRefunded)
	}
	return nil
}
