package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/config"
	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/middleware"
	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/proxy"
)

func main() {
	// Load configuration.
	cfg := config.Load()

	// Set up Redis client for rate limiting.
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisURL,
	})

	// Verify Redis connectivity (non-fatal: the gateway degrades gracefully).
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("WARNING: Redis unavailable at %s: %v (rate limiting will be disabled)", cfg.RedisURL, err)
	} else {
		log.Printf("Connected to Redis at %s", cfg.RedisURL)
	}

	// Build reverse proxies for each backend service.
	productProxy, err := proxy.NewReverseProxy(cfg.ProductServiceURL)
	if err != nil {
		log.Fatalf("failed to create product proxy: %v", err)
	}
	orderProxy, err := proxy.NewReverseProxy(cfg.OrderServiceURL)
	if err != nil {
		log.Fatalf("failed to create order proxy: %v", err)
	}
	paymentProxy, err := proxy.NewReverseProxy(cfg.PaymentServiceURL)
	if err != nil {
		log.Fatalf("failed to create payment proxy: %v", err)
	}
	userProxy, err := proxy.NewReverseProxy(cfg.UserServiceURL)
	if err != nil {
		log.Fatalf("failed to create user proxy: %v", err)
	}

	// Set up circuit breaker.
	cb := middleware.NewCircuitBreaker(middleware.DefaultCircuitBreakerConfig())

	// Configure Gin router.
	router := gin.New()

	// Global middleware stack.
	router.Use(middleware.LoggingMiddleware())
	router.Use(middleware.CORSMiddleware())
	router.Use(middleware.RateLimiterMiddleware(rdb, middleware.DefaultRateLimiterConfig()))
	router.Use(middleware.AuthMiddleware(cfg.JWTSecret))

	// Health check (local, not proxied).
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "healthy",
			"service": "api-gateway",
		})
	})

	// API v1 route groups with circuit breaker and proxy handlers.
	v1 := router.Group("/api/v1")
	{
		// Product service routes.
		products := v1.Group("/products")
		products.Use(cb.Middleware("product-service"))
		products.Any("/*path", productProxy.ProxyHandler())

		// Order service routes.
		orders := v1.Group("/orders")
		orders.Use(cb.Middleware("order-service"))
		orders.Any("/*path", orderProxy.ProxyHandler())

		// Payment service routes.
		payments := v1.Group("/payments")
		payments.Use(cb.Middleware("payment-service"))
		payments.Any("/*path", paymentProxy.ProxyHandler())

		// User service routes.
		users := v1.Group("/users")
		users.Use(cb.Middleware("user-service"))
		users.Any("/*path", userProxy.ProxyHandler())

		// Auth routes (also proxied to user service).
		auth := v1.Group("/auth")
		auth.Use(cb.Middleware("user-service"))
		auth.Any("/*path", userProxy.ProxyHandler())
	}

	// Create the HTTP server.
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Start server in a goroutine.
	go func() {
		log.Printf("API Gateway starting on port %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	// Graceful shutdown: wait for interrupt signal.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down API Gateway...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server forced to shutdown: %v", err)
	}

	// Close Redis connection.
	if err := rdb.Close(); err != nil {
		log.Printf("error closing Redis: %v", err)
	}

	log.Println("API Gateway stopped")
}
