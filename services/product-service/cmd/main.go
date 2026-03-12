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
	"github.com/olivere/elastic/v7"
	"github.com/redis/go-redis/v9"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/config"
	grpcserver "github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/grpc"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/handler"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/middleware"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/repository"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/service"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Println("Starting product-service...")

	// Load configuration
	cfg := config.LoadConfig()

	// Set up PostgreSQL connection
	db, err := setupPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	defer db.Close()
	log.Println("Connected to PostgreSQL")

	// Set up Redis connection (optional, with graceful fallback)
	rdb := setupRedis(cfg.RedisURL)
	if rdb != nil {
		defer rdb.Close()
		log.Println("Connected to Redis")
	} else {
		log.Println("Redis not available, continuing without cache")
	}

	// Set up Elasticsearch client (optional, with graceful fallback)
	esClient := setupElasticsearch(cfg.ElasticsearchURL)
	if esClient != nil {
		log.Println("Connected to Elasticsearch")
	} else {
		log.Println("Elasticsearch not available, continuing without search indexing")
	}

	// Initialize repository
	repo, err := repository.NewPostgresProductRepository(db)
	if err != nil {
		log.Fatalf("Failed to initialize repository: %v", err)
	}

	// Initialize service layer
	svc := service.NewProductService(repo)

	// Initialize HTTP handler
	h := handler.NewProductHandler(svc)

	// Set up Gin router with middleware
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(middleware.Recovery())
	router.Use(middleware.RequestID())
	router.Use(middleware.Logger())
	router.Use(middleware.CORS())

	// Register HTTP routes
	h.RegisterRoutes(router)

	// Create HTTP server
	httpServer := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start gRPC server
	grpcSrv, err := grpcserver.StartGRPCServer(cfg.GRPCPort, svc)
	if err != nil {
		log.Fatalf("Failed to start gRPC server: %v", err)
	}

	// Start HTTP server in a goroutine
	go func() {
		log.Printf("HTTP server listening on port %s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Printf("Received signal %v, shutting down...", sig)

	// Create shutdown context with timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown HTTP server
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP server shutdown error: %v", err)
	} else {
		log.Println("HTTP server stopped")
	}

	// Stop gRPC server
	grpcSrv.GracefulStop()
	log.Println("gRPC server stopped")

	log.Println("Product service stopped")
}

func setupPostgres(databaseURL string) (*sql.DB, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, err
	}

	// Configure connection pool
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Test the connection
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	return db, nil
}

func setupRedis(redisURL string) *redis.Client {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("Failed to parse Redis URL: %v", err)
		return nil
	}

	rdb := redis.NewClient(opts)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("Failed to connect to Redis: %v", err)
		return nil
	}
	return rdb
}

func setupElasticsearch(elasticsearchURL string) *elastic.Client {
	client, err := elastic.NewClient(
		elastic.SetURL(elasticsearchURL),
		elastic.SetSniff(false),
		elastic.SetHealthcheck(true),
		elastic.SetHealthcheckTimeout(5*time.Second),
	)
	if err != nil {
		log.Printf("Failed to connect to Elasticsearch: %v", err)
		return nil
	}
	return client
}
