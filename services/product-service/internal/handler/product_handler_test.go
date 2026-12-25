package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/service"
)

// stubRepo accepts new products and knows no existing ones.
type stubRepo struct {
	repository.ProductRepository
}

func (stubRepo) Create(context.Context, *model.Product) error { return nil }

func (stubRepo) GetByID(context.Context, string) (*model.Product, error) { return nil, nil }

func TestProductRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewProductHandler(service.NewProductService(stubRepo{})).RegisterRoutes(router)

	valid := `{"name":"Lamp","price":12.5,"sku":"L-1","stock":3}`
	for _, tc := range []struct {
		name, method, path, role, body string
		want                           int
	}{
		{"admin creates", "POST", "/api/v1/products", "admin", valid, 201},
		{"customer may not create", "POST", "/api/v1/products", "user", valid, 403},
		{"anonymous may not delete", "DELETE", "/api/v1/products/1", "", "", 403},
		{"price must be positive", "POST", "/api/v1/products", "admin", `{"name":"Lamp","price":0,"sku":"L-1"}`, 400},
		{"endless page number", "GET", "/api/v1/products?page=9223372036854775807&page_size=100", "", "", 400},
		{"endless page number in search", "GET", "/api/v1/products/search?q=a&page=9223372036854775807", "", "", 400},
		{"unknown product", "GET", "/api/v1/products/nope", "", "", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-User-Role", tc.role)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("got %d want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}
