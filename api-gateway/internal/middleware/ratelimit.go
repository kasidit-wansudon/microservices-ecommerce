package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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

// slidingWindow drops expired entries, counts the rest and records the request
// only when it is allowed, all in one atomic step.
var slidingWindow = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, ARGV[1])
local count = redis.call('ZCARD', KEYS[1])
if count >= tonumber(ARGV[4]) then
  return -1
end
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[3])
redis.call('PEXPIRE', KEYS[1], ARGV[5])
return count + 1
`)

// RateLimiterMiddleware returns a Gin middleware that enforces a Redis-backed
// sliding window per client IP. Above the limit it answers 429. If Redis is
// unavailable, requests pass (fail open).
func RateLimiterMiddleware(rdb *redis.Client, cfg RateLimiterConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		now := time.Now().UnixMilli()
		window := cfg.Window.Milliseconds()

		used, err := slidingWindow.Run(c.Request.Context(), rdb,
			[]string{"ratelimit:" + c.ClientIP()},
			now-window, now, uuid.NewString(), cfg.MaxRequests, window,
		).Int()
		if err != nil {
			c.Next()
			return
		}

		c.Header("X-RateLimit-Limit", strconv.Itoa(cfg.MaxRequests))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(cfg.Window).Unix(), 10))
		if used < 0 {
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("Retry-After", strconv.Itoa(int(cfg.Window.Seconds())))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate limit exceeded",
				"retry_after": cfg.Window.Seconds(),
			})
			return
		}
		c.Header("X-RateLimit-Remaining", strconv.Itoa(cfg.MaxRequests-used))

		c.Next()
	}
}
