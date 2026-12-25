package webhook

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v76/webhook"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/gateway"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
)

const secret = "whsec_test"

type memoryRepo struct {
	repository.PaymentRepository
	payment model.Payment
}

func (r *memoryRepo) Transition(_ context.Context, _, to, _ string, _ ...string) (bool, error) {
	r.payment.Status = to
	return true, nil
}

func (r *memoryRepo) Announce(_ context.Context, _, _ string, send func(*model.Payment) error) error {
	return send(&r.payment)
}

type nullPublisher struct{}

func (nullPublisher) Publish(context.Context, string, any) error { return nil }

func TestWebhookSignature(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// Stripe sends the account's API version, not the library's.
	body := `{"id":"evt_1","object":"event","api_version":"2030-01-01","type":"payment_intent.succeeded",` +
		`"data":{"object":{"id":"pi_1","object":"payment_intent","metadata":{"payment_id":"p1"}}}}`
	signature := func(key string, at time.Time) string {
		return webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
			Payload: []byte(body), Secret: key, Timestamp: at,
		}).Header
	}

	for _, tc := range []struct {
		name, configured, header string
		code                     int
		status                   string
	}{
		{"valid", secret, signature(secret, time.Now()), 200, model.PaymentStatusSucceeded},
		{"missing signature", secret, "", 400, model.PaymentStatusProcessing},
		{"signed with another key", secret, signature("whsec_other", time.Now()), 400, model.PaymentStatusProcessing},
		{"old message replayed", secret, signature(secret, time.Now().Add(-time.Hour)), 400, model.PaymentStatusProcessing},
		{"no secret configured", "", signature("", time.Now()), 503, model.PaymentStatusProcessing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &memoryRepo{payment: model.Payment{ID: "p1", Status: model.PaymentStatusProcessing}}
			router := gin.New()
			NewStripeWebhookHandler(tc.configured, service.NewPaymentService(repo, gateway.Simulated{}, nullPublisher{})).RegisterRoutes(router)

			req := httptest.NewRequest("POST", "/api/v1/webhooks/stripe", strings.NewReader(body))
			req.Header.Set("Stripe-Signature", tc.header)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.code || repo.payment.Status != tc.status {
				t.Errorf("got %d/%s want %d/%s: %s", rec.Code, repo.payment.Status, tc.code, tc.status, rec.Body)
			}
		})
	}
}
