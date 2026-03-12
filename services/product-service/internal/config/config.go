package config

import "os"

// Config holds all configuration for the product service.
type Config struct {
	Port             string
	GRPCPort         string
	DatabaseURL      string
	RedisURL         string
	ElasticsearchURL string
}

// LoadConfig reads configuration from environment variables with sensible defaults.
func LoadConfig() *Config {
	return &Config{
		Port:             getEnv("PORT", "8081"),
		GRPCPort:         getEnv("GRPC_PORT", "50051"),
		DatabaseURL:      getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/products?sslmode=disable"),
		RedisURL:         getEnv("REDIS_URL", "redis://localhost:6379/0"),
		ElasticsearchURL: getEnv("ELASTICSEARCH_URL", "http://localhost:9200"),
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
