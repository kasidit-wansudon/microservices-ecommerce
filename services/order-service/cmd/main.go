package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/client"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/config"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/events"
	ordergrpc "github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/grpc"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/handler"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/middleware"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/service"
)

func main() {
	cfg := config.Load()

	// ---------- PostgreSQL ----------
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatalf("failed to ping database: %v", err)
	}
	log.Println("connected to PostgreSQL")

	// ---------- Repository ----------
	repo, err := repository.NewPostgresOrderRepository(db)
	if err != nil {
		log.Fatalf("failed to initialize repository: %v", err)
	}

	// ---------- External service clients ----------
	productConn, err := dial(cfg.ProductServiceGRPC)
	if err != nil {
		log.Fatalf("product service address: %v", err)
	}
	defer productConn.Close()
	paymentConn, err := dial(cfg.PaymentServiceGRPC)
	if err != nil {
		log.Fatalf("payment service address: %v", err)
	}
	defer paymentConn.Close()

	publisher := events.NewPublisher(cfg.RabbitMQURL, "order_events")
	defer publisher.Close()

	// ---------- Service layer ----------
	orderService := service.NewOrderService(repo, client.NewProductClient(productConn), client.NewPaymentClient(paymentConn), publisher)

	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	defer stopConsumer()
	go events.ConsumePayments(consumerCtx, cfg.RabbitMQURL, func(ctx context.Context, ev events.PaymentEvent) error {
		return orderService.HandlePayment(ctx, ev.OrderID, ev.PaymentID, ev.Status == "succeeded", ev.FailureReason)
	})

	// ---------- HTTP server (Gin) ----------
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(middleware.Recovery())
	router.Use(middleware.RequestID())
	router.Use(middleware.Logger())
	router.Use(middleware.CORS())

	router.GET("/health", handler.HealthCheck)

	api := router.Group("/api/v1")
	orderHandler := handler.NewOrderHandler(orderService)
	orderHandler.RegisterRoutes(api)

	httpServer := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  30 * time.Second,
	}

	// ---------- gRPC server ----------
	grpcServer, err := ordergrpc.StartGRPCServer(cfg.GRPCPort, orderService)
	if err != nil {
		log.Fatalf("failed to start gRPC server: %v", err)
	}

	// ---------- Start servers ----------
	errCh := make(chan error, 1)

	go func() {
		log.Printf("HTTP server listening on :%s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("HTTP server error: %w", err)
		}
	}()

	// ---------- Graceful shutdown ----------
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-quit:
		log.Printf("received signal %v, shutting down", sig)
	case err := <-errCh:
		log.Printf("server error: %v, shutting down", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second) // let running sagas finish
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	grpcServer.GracefulStop()

	log.Println("order-service stopped")
}

// dial prepares a connection inside the cluster's network. It is established
// when it is first used, so the services can start in any order.
func dial(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}
