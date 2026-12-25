package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/service"
)

// anasRepo holds one order, which belongs to user "ana".
type anasRepo struct {
	repository.OrderRepository
}

func (anasRepo) GetByID(context.Context, string) (*model.Order, error) {
	return &model.Order{ID: "o1", UserID: "ana", Status: model.OrderStatusDelivered}, nil
}

func (anasRepo) ListByUserID(_ context.Context, userID string) ([]*model.Order, error) {
	return []*model.Order{{ID: "orders of " + userID}}, nil
}

func TestWhoMayDoWhat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewOrderHandler(service.NewOrderService(anasRepo{}, nil, nil, nil)).RegisterRoutes(router.Group("/api/v1"))

	for _, tc := range []struct {
		name, method, path, user, role, body string
		code                                 int
		contains                             string
	}{
		{"anonymous", "GET", "/api/v1/orders/o1", "", "", "", 401, ""},
		{"owner reads", "GET", "/api/v1/orders/o1", "ana", "user", "", 200, `"id":"o1"`},
		{"stranger reads", "GET", "/api/v1/orders/o1", "bob", "user", "", 404, "order not found"},
		{"admin reads", "GET", "/api/v1/orders/o1", "root", "admin", "", 200, `"id":"o1"`},
		{"stranger cancels", "POST", "/api/v1/orders/o1/cancel", "bob", "user", "", 404, ""},
		{"owner cancels too late", "POST", "/api/v1/orders/o1/cancel", "ana", "user", "", 409, "delivered"},
		{"owner lists", "GET", "/api/v1/orders", "ana", "user", "", 200, "orders of ana"},
		{"stranger cannot list for others", "GET", "/api/v1/orders?user_id=ana", "bob", "user", "", 200, "orders of bob"},
		{"admin lists for others", "GET", "/api/v1/orders?user_id=ana", "root", "admin", "", 200, "orders of ana"},
		{"customer sets status", "PUT", "/api/v1/orders/o1/status", "ana", "user", `{"status":"shipping"}`, 403, ""},
		{"negative quantity", "POST", "/api/v1/orders", "ana", "user",
			`{"items":[{"product_id":"p","quantity":-1}],"shipping_address":{"street":"s","city":"c","zip_code":"z","country":"TH"}}`, 400, "Quantity"},
		{"endless street", "POST", "/api/v1/orders", "ana", "user",
			`{"items":[{"product_id":"p","quantity":1}],"shipping_address":{"street":"` + strings.Repeat("s", 10000) + `","city":"c","zip_code":"z","country":"TH"}}`, 400, "Street"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-User-ID", tc.user)
			req.Header.Set("X-User-Role", tc.role)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.contains) {
				t.Errorf("got %d %s, want %d containing %q", rec.Code, rec.Body, tc.code, tc.contains)
			}
		})
	}
}
