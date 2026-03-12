package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// AuthMiddleware returns a Gin middleware that validates JWT tokens from the
// Authorization header. It skips authentication for public routes such as
// health checks, login, registration, and product listing (GET).
func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip auth for public routes.
		if isPublicRoute(c) {
			c.Next()
			return
		}

		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing authorization header"})
			return
		}

		// Expect "Bearer <token>" format.
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header format"})
			return
		}
		tokenString := parts[1]

		// Parse and validate the JWT.
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			// Ensure the signing method is HMAC.
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})

		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		// Extract claims and set user_id in context.
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
			return
		}

		// Try user_id claim first, then fall back to sub.
		if userID, exists := claims["user_id"]; exists {
			c.Set("user_id", fmt.Sprintf("%v", userID))
		} else if sub, exists := claims["sub"]; exists {
			c.Set("user_id", fmt.Sprintf("%v", sub))
		}

		c.Next()
	}
}

// isPublicRoute returns true for routes that do not require authentication.
func isPublicRoute(c *gin.Context) bool {
	path := c.Request.URL.Path
	method := c.Request.Method

	// Health endpoint is always public.
	if path == "/health" {
		return true
	}

	// Auth endpoints (login, register) are public.
	if strings.HasPrefix(path, "/api/v1/auth/") {
		return true
	}

	// GET requests on products are public (browsing).
	if strings.HasPrefix(path, "/api/v1/products") && method == http.MethodGet {
		return true
	}

	return false
}
