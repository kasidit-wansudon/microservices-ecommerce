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

func (stubRepo) Update(_ context.Context, _ string, changes model.UpdateProductRequest) (*model.Product, error) {
	return &model.Product{Price: *changes.Price}, nil
}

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
		{"price that rounds to nothing", "POST", "/api/v1/products", "admin", `{"name":"Lamp","price":0.004,"sku":"L-1"}`, 400},
		{"same when editing", "PUT", "/api/v1/products/1", "admin", `{"price":0.004}`, 400},
		{"lowest price", "PUT", "/api/v1/products/1", "admin", `{"price":0.01}`, 200},
		{"name cannot be removed", "PUT", "/api/v1/products/1", "admin", `{"name":""}`, 400},
		{"SKU cannot be removed", "PUT", "/api/v1/products/1", "admin", `{"sku":""}`, 400},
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

func TestPriceIsAnsweredAsItIsStored(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewProductHandler(service.NewProductService(stubRepo{})).RegisterRoutes(router)
	for method, path := range map[string]string{"POST": "/api/v1/products", "PUT": "/api/v1/products/1"} {
		req := httptest.NewRequest(method, path, strings.NewReader(`{"name":"Lamp","price":12.347,"sku":"L-1"}`))
		req.Header.Set("X-User-Role", "admin")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), `"price":12.35,`) {
			t.Errorf("%s: got %d %s", method, rec.Code, rec.Body)
		}
	}
}
