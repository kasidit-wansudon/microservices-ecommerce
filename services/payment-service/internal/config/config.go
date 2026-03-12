package config

import "os"

// Config holds all configuration for the payment service.
type Config struct {
	Port                 string
	GRPCPort             string
	DatabaseURL          string
	RedisURL             string
	StripeSecretKey      string
	StripeWebhookSecret  string
}

// LoadConfig reads configuration from environment variables with sensible defaults.
func LoadConfig() *Config {
	return &Config{
		Port:                getEnv("PORT", "8083"),
		GRPCPort:            getEnv("GRPC_PORT", "50053"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/payments?sslmode=disable"),
		RedisURL:            getEnv("REDIS_URL", "redis://localhost:6379/0"),
		StripeSecretKey:     getEnv("STRIPE_SECRET_KEY", ""),
		StripeWebhookSecret: getEnv("STRIPE_WEBHOOK_SECRET", ""),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
