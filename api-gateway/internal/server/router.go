// Package server wires the gateway's routes and middleware together.
package server

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/config"
	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/middleware"
	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/proxy"
)

// NewRouter builds the gateway's HTTP handler. rdb may be nil, in which case
// rate limiting is switched off.
func NewRouter(cfg *config.Config, rdb *redis.Client) (*gin.Engine, error) {
	router := gin.New()

	var trusted []string
	for _, p := range strings.Split(cfg.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			trusted = append(trusted, p)
		}
	}
	if err := router.SetTrustedProxies(trusted); err != nil {
		return nil, fmt.Errorf("invalid TRUSTED_PROXIES: %w", err)
	}

	router.Use(gin.Recovery())
	router.Use(middleware.LoggingMiddleware())
	router.Use(middleware.CORSMiddleware())
	if rdb != nil {
		router.Use(middleware.RateLimiterMiddleware(rdb, middleware.DefaultRateLimiterConfig()))
	}
	router.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	router.Use(middleware.BodyLimitMiddleware(middleware.MaxBodyBytes))

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "api-gateway"})
	})

	cb := middleware.NewCircuitBreaker(middleware.DefaultCircuitBreakerConfig())
	for _, backend := range []struct {
		name, url string
		prefixes  []string
	}{
		{"product-service", cfg.ProductServiceURL, []string{"/products", "/categories"}},
		{"order-service", cfg.OrderServiceURL, []string{"/orders"}},
		{"payment-service", cfg.PaymentServiceURL, []string{"/payments", "/webhooks"}},
		{"user-service", cfg.UserServiceURL, []string{"/users", "/auth"}},
	} {
		rp, err := proxy.NewReverseProxy(backend.url)
		if err != nil {
			return nil, fmt.Errorf("create %s proxy: %w", backend.name, err)
		}
		for _, prefix := range backend.prefixes {
			group := router.Group("/api/v1"+prefix, cb.Middleware(backend.name))
			// Both forms are needed: with only "/*path" the router answers
			// "/products" with a redirect to "/products/", and the backend
			// redirects it straight back.
			group.Any("", rp.ProxyHandler())
			group.Any("/*path", rp.ProxyHandler())
		}
	}

	return router, nil
}
