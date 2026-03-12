package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/stripe/stripe-go/v76"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/config"
	grpcserver "github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/grpc"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/handler"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/service"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/webhook"
)

func main() {
	// Load configuration.
	cfg := config.LoadConfig()

	// Initialize PostgreSQL connection.
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	// Initialize Redis client.
	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("Failed to parse Redis URL: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()

	ctx := context.Background()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to ping Redis: %v", err)
	}
	log.Println("Connected to Redis")

	// Initialize Stripe.
	if cfg.StripeSecretKey != "" {
		stripe.Key = cfg.StripeSecretKey
		log.Println("Stripe API key configured")
	} else {
		log.Println("WARNING: Stripe API key not set - running in fallback mode")
	}

	// Initialize repository.
	paymentRepo, err := repository.NewPostgresPaymentRepository(db)
	if err != nil {
		log.Fatalf("Failed to initialize payment repository: %v", err)
	}

	// Initialize service.
	paymentService := service.NewPaymentService(paymentRepo, redisClient, cfg.StripeSecretKey)

	// Initialize HTTP handlers.
	paymentHandler := handler.NewPaymentHandler(paymentService)
	webhookHandler := webhook.NewStripeWebhookHandler(cfg.StripeWebhookSecret, paymentRepo)

	// Setup Gin router.
	router := gin.Default()
	paymentHandler.RegisterRoutes(router)
	webhookHandler.RegisterRoutes(router)

	// Start gRPC server.
	grpcSrv, err := grpcserver.StartGRPCServer(cfg.GRPCPort, paymentService)
	if err != nil {
		log.Fatalf("Failed to start gRPC server: %v", err)
	}

	// Start HTTP server.
	httpServer := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("HTTP server listening on port %s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Graceful shutdown.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down servers...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Shutdown HTTP server.
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	// Shutdown gRPC server.
	grpcSrv.GracefulStop()

	log.Println("Servers shut down gracefully")
}
