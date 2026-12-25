package config

import (
	"errors"
	"os"
)

// Config holds all configuration for the API gateway.
type Config struct {
	Port              string
	JWTSecret         string
	RedisURL          string
	ProductServiceURL string
	OrderServiceURL   string
	PaymentServiceURL string
	UserServiceURL    string
	// TrustedProxies lists the proxies (IPs or CIDRs, comma separated) whose
	// X-Forwarded-For header is believed. Empty means: trust nobody.
	TrustedProxies string
}

// Load reads configuration from environment variables. The JWT secret has no
// default on purpose: a well-known fallback would let anybody sign tokens.
func Load() (*Config, error) {
	cfg := &Config{
		Port:              getEnv("PORT", "8080"),
		JWTSecret:         os.Getenv("JWT_SECRET"),
		RedisURL:          getEnv("REDIS_URL", "redis://localhost:6379"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:8081"),
		OrderServiceURL:   getEnv("ORDER_SERVICE_URL", "http://localhost:8082"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:8083"),
		UserServiceURL:    getEnv("USER_SERVICE_URL", "http://localhost:8084"),
		TrustedProxies:    os.Getenv("TRUSTED_PROXIES"),
	}
	if cfg.JWTSecret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
