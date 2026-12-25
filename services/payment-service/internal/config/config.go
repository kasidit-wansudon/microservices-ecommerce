package config

import (
	"errors"
	"os"
)

// Config holds all configuration for the payment service.
type Config struct {
	Port                string
	GRPCPort            string
	DatabaseURL         string
	RabbitMQURL         string
	StripeSecretKey     string
	StripeWebhookSecret string
	// Simulate accepts every payment without charging anybody. It has to be
	// switched on explicitly, so that a missing Stripe key can never turn a real
	// shop into one that gives everything away.
	Simulate bool
}

// LoadConfig reads configuration from environment variables.
func LoadConfig() (*Config, error) {
	cfg := &Config{
		Port:                getEnv("PORT", "8083"),
		GRPCPort:            getEnv("GRPC_PORT", "50053"),
		DatabaseURL:         getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/payments_db?sslmode=disable"),
		RabbitMQURL:         getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		StripeSecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
		Simulate:            os.Getenv("PAYMENT_SIMULATION") == "true",
	}
	switch {
	case cfg.Simulate && cfg.StripeSecretKey != "":
		return nil, errors.New("set either STRIPE_SECRET_KEY or PAYMENT_SIMULATION=true, not both")
	case !cfg.Simulate && cfg.StripeSecretKey == "":
		return nil, errors.New("STRIPE_SECRET_KEY is required (or PAYMENT_SIMULATION=true for local use)")
	case !cfg.Simulate && cfg.StripeWebhookSecret == "":
		return nil, errors.New("STRIPE_WEBHOOK_SECRET is required: without it anybody could report a payment as paid")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
