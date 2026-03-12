package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// RateLimiterConfig holds the configuration for the rate limiter.
type RateLimiterConfig struct {
	// MaxRequests is the maximum number of requests allowed within the Window.
	MaxRequests int
	// Window is the sliding window duration for rate limiting.
	Window time.Duration
}

// DefaultRateLimiterConfig returns a sensible default rate limiter configuration.
func DefaultRateLimiterConfig() RateLimiterConfig {
	return RateLimiterConfig{
		MaxRequests: 100,
		Window:      time.Minute,
	}
}

// RateLimiterMiddleware returns a Gin middleware that enforces rate limiting
// using a Redis-backed sliding window approach. Each client is identified by
// IP address. When the limit is exceeded, a 429 Too Many Requests response
// is returned.
func RateLimiterMiddleware(rdb *redis.Client, cfg RateLimiterConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := context.Background()

		// Identify client by IP, or by API key if provided.
		clientID := c.ClientIP()
		if apiKey := c.GetHeader("X-API-Key"); apiKey != "" {
			clientID = "apikey:" + apiKey
		}

		key := fmt.Sprintf("ratelimit:%s", clientID)
		now := time.Now().UnixMilli()
		windowStart := now - cfg.Window.Milliseconds()

		pipe := rdb.Pipeline()

		// Remove entries outside the current window.
		pipe.ZRemRangeByScore(ctx, key, "0", fmt.Sprintf("%d", windowStart))

		// Count current entries in the window.
		countCmd := pipe.ZCard(ctx, key)

		// Add the current request timestamp.
		pipe.ZAdd(ctx, key, redis.Z{
			Score:  float64(now),
			Member: fmt.Sprintf("%d", now),
		})

		// Set expiry on the key so it auto-cleans up.
		pipe.Expire(ctx, key, cfg.Window+time.Second)

		_, err := pipe.Exec(ctx)
		if err != nil {
			// If Redis is unavailable, allow the request (fail open).
			c.Next()
			return
		}

		count := countCmd.Val()
		if count >= int64(cfg.MaxRequests) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate limit exceeded",
				"retry_after": cfg.Window.Seconds(),
			})
			return
		}

		// Set rate limit headers.
		remaining := int64(cfg.MaxRequests) - count - 1
		if remaining < 0 {
			remaining = 0
		}
		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", cfg.MaxRequests))
		c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(cfg.Window).Unix()))

		c.Next()
	}
}
