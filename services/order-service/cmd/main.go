package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/streadway/amqp"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/config"
	ordergrpc "github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/grpc"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/handler"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/middleware"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/saga"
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

	// ---------- Redis ----------
	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisURL,
	})
	defer rdb.Close()

	if err := rdb.Ping(context.Background()).Err(); err != nil {
		log.Printf("warning: redis ping failed: %v (continuing without cache)", err)
	} else {
		log.Println("connected to Redis")
	}

	// ---------- RabbitMQ ----------
	rabbitConn, err := amqp.Dial(cfg.RabbitMQURL)
	if err != nil {
		log.Printf("warning: failed to connect to RabbitMQ: %v (continuing without events)", err)
	} else {
		defer rabbitConn.Close()
		log.Println("connected to RabbitMQ")
	}

	var publisher saga.EventPublisher
	if rabbitConn != nil {
		ch, err := rabbitConn.Channel()
		if err != nil {
			log.Printf("warning: failed to open RabbitMQ channel: %v", err)
		} else {
			defer ch.Close()
			publisher = NewRabbitMQPublisher(ch)
		}
	}

	// ---------- Repository ----------
	repo, err := repository.NewPostgresOrderRepository(db)
	if err != nil {
		log.Fatalf("failed to initialize repository: %v", err)
	}

	// ---------- External service clients ----------
	productClient := NewStubProductClient()
	paymentClient := NewStubPaymentClient()

	// ---------- Service layer ----------
	orderService := service.NewOrderService(repo, productClient, paymentClient, publisher)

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
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  30 * time.Second,
	}

	// ---------- gRPC server ----------
	grpcServer := ordergrpc.NewOrderGRPCServer(orderService)

	// ---------- Start servers ----------
	errCh := make(chan error, 2)

	go func() {
		log.Printf("HTTP server listening on :%s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("HTTP server error: %w", err)
		}
	}()

	go func() {
		if err := grpcServer.Start(cfg.GRPCPort); err != nil {
			errCh <- fmt.Errorf("gRPC server error: %w", err)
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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	}

	log.Println("order-service stopped")
}

// ============================================================
// RabbitMQ event publisher
// ============================================================

// RabbitMQPublisher publishes order events to a RabbitMQ exchange.
type RabbitMQPublisher struct {
	channel *amqp.Channel
}

// NewRabbitMQPublisher creates a new publisher and declares the exchange.
func NewRabbitMQPublisher(ch *amqp.Channel) *RabbitMQPublisher {
	// Declare a topic exchange for order events.
	if err := ch.ExchangeDeclare(
		"order_events", // name
		"topic",        // kind
		true,           // durable
		false,          // auto-deleted
		false,          // internal
		false,          // no-wait
		nil,            // args
	); err != nil {
		log.Printf("warning: failed to declare exchange: %v", err)
	}
	return &RabbitMQPublisher{channel: ch}
}

// Publish serializes the payload to JSON and publishes it to the order_events exchange.
func (p *RabbitMQPublisher) Publish(_ context.Context, event string, payload interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal event payload: %w", err)
	}

	return p.channel.Publish(
		"order_events", // exchange
		event,          // routing key (e.g. "order.created")
		false,          // mandatory
		false,          // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			Body:         body,
			DeliveryMode: amqp.Persistent,
			Timestamp:    time.Now(),
		},
	)
}

// ============================================================
// Stub service clients (replace with real gRPC clients)
// ============================================================

// StubProductClient is a placeholder product-service client that always succeeds.
type StubProductClient struct{}

// NewStubProductClient creates a stub product client.
func NewStubProductClient() *StubProductClient { return &StubProductClient{} }

func (c *StubProductClient) ValidateInventory(_ context.Context, _ []model.OrderItem) error {
	log.Println("[stub] ValidateInventory: OK")
	return nil
}

func (c *StubProductClient) ReserveInventory(_ context.Context, orderID string, _ []model.OrderItem) error {
	log.Printf("[stub] ReserveInventory for order %s: OK", orderID)
	return nil
}

func (c *StubProductClient) ReleaseInventory(_ context.Context, orderID string, _ []model.OrderItem) error {
	log.Printf("[stub] ReleaseInventory for order %s: OK", orderID)
	return nil
}

// StubPaymentClient is a placeholder payment-service client that always succeeds.
type StubPaymentClient struct{}

// NewStubPaymentClient creates a stub payment client.
func NewStubPaymentClient() *StubPaymentClient { return &StubPaymentClient{} }

func (c *StubPaymentClient) ProcessPayment(_ context.Context, orderID string, _ string, amount float64) (string, error) {
	paymentID := fmt.Sprintf("pay_%s", orderID[:8])
	log.Printf("[stub] ProcessPayment for order %s amount %.2f: payment_id=%s", orderID, amount, paymentID)
	return paymentID, nil
}

func (c *StubPaymentClient) RefundPayment(_ context.Context, paymentID string) error {
	log.Printf("[stub] RefundPayment %s: OK", paymentID)
	return nil
}
