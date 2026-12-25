package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stripe/stripe-go/v76"
	"github.com/stripe/stripe-go/v76/client"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
)

// Only a clear "no" may count as a refund that did not happen.
func TestRefundTellsRefusedFromUnknown(t *testing.T) {
	for code, refused := range map[int]bool{400: true, 404: true, 409: false, 429: false, 500: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Idempotency-Key"); got != "refund-1" {
				t.Errorf("idempotency key %q", got)
			}
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","message":"no"}}`))
		}))
		backend := stripe.GetBackendWithConfig(stripe.APIBackend, &stripe.BackendConfig{
			URL: stripe.String(srv.URL), MaxNetworkRetries: stripe.Int64(0),
			LeveledLogger: &stripe.LeveledLogger{Level: stripe.LevelNull},
		})
		gw := &Stripe{api: client.New("sk_test", &stripe.Backends{API: backend, Uploads: backend})}

		_, err := gw.Refund(context.Background(), "pi_1", &model.Refund{ID: "refund-1", Amount: 1})
		if err == nil || errors.Is(err, model.ErrRefused) != refused {
			t.Errorf("answer %d: got %v, refused should be %v", code, err, refused)
		}
		srv.Close()
	}
}
