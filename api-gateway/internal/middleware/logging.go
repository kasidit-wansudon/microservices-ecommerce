package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

// LoggingMiddleware returns a Gin middleware that logs each request's method,
// path, status code, and duration.
func LoggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		// Process request.
		c.Next()

		duration := time.Since(start)
		statusCode := c.Writer.Status()
		clientIP := c.ClientIP()
		method := c.Request.Method

		if query != "" {
			path = path + "?" + query
		}

		log.Printf("[API-GW] %s | %3d | %13v | %15s | %-7s %s",
			time.Now().Format("2006/01/02 - 15:04:05"),
			statusCode,
			duration,
			clientIP,
			method,
			path,
		)

		// Log errors if any.
		if len(c.Errors) > 0 {
			for _, e := range c.Errors {
				log.Printf("[API-GW] Error: %s", e.Error())
			}
		}
	}
}
