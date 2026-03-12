package config

import "os"

// Config holds all configuration for the order service.
type Config struct {
	Port              string
	GRPCPort          string
	DatabaseURL       string
	RedisURL          string
	RabbitMQURL       string
	ProductServiceURL string
	PaymentServiceURL string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		Port:              getEnv("PORT", "8082"),
		GRPCPort:          getEnv("GRPC_PORT", "50052"),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orders?sslmode=disable"),
		RedisURL:          getEnv("REDIS_URL", "localhost:6379"),
		RabbitMQURL:       getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "localhost:50051"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "localhost:50053"),
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
