package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Headers that tell the backends who is calling.
const (
	HeaderUserID    = "X-User-ID"
	HeaderUserRole  = "X-User-Role"
	HeaderUserEmail = "X-User-Email"
)

var identityHeaders = []string{HeaderUserID, HeaderUserRole, HeaderUserEmail}

// AuthMiddleware returns a Gin middleware that validates JWT tokens from the
// Authorization header and passes the caller's identity on to the backends. It
// skips authentication for public routes such as health checks, login,
// registration, and browsing the catalogue.
func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The backends trust these headers, so a client must never be able to
		// send them itself, not even on public routes.
		for _, h := range identityHeaders {
			c.Request.Header.Del(h)
		}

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
		claims := jwt.MapClaims{}
		_, err := jwt.ParseWithClaims(tokenString, claims, func(*jwt.Token) (interface{}, error) {
			return []byte(jwtSecret), nil
		}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		userID, _ := claims["sub"].(string)
		if userID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token claims"})
			return
		}
		role, _ := claims["role"].(string)
		email, _ := claims["email"].(string)

		c.Request.Header.Set(HeaderUserID, userID)
		c.Request.Header.Set(HeaderUserRole, role)
		c.Request.Header.Set(HeaderUserEmail, email)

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

	// Stripe signs its calls itself; the payment service checks the signature.
	if path == "/api/v1/webhooks/stripe" && method == http.MethodPost {
		return true
	}

	// Browsing the catalogue is public.
	if method == http.MethodGet {
		for _, prefix := range []string{"/api/v1/products", "/api/v1/categories"} {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				return true
			}
		}
	}

	return false
}
