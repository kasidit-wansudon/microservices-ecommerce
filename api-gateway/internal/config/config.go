package config

import "os"

// Config holds all configuration for the API gateway.
type Config struct {
	Port              string
	JWTSecret         string
	RedisURL          string
	ProductServiceURL string
	OrderServiceURL   string
	PaymentServiceURL string
	UserServiceURL    string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() *Config {
	return &Config{
		Port:              getEnv("PORT", "8080"),
		JWTSecret:         getEnv("JWT_SECRET", "default-secret-change-me"),
		RedisURL:          getEnv("REDIS_URL", "localhost:6379"),
		ProductServiceURL: getEnv("PRODUCT_SERVICE_URL", "http://localhost:8081"),
		OrderServiceURL:   getEnv("ORDER_SERVICE_URL", "http://localhost:8082"),
		PaymentServiceURL: getEnv("PAYMENT_SERVICE_URL", "http://localhost:8083"),
		UserServiceURL:    getEnv("USER_SERVICE_URL", "http://localhost:8084"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
