package proxy

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ReverseProxy wraps httputil.ReverseProxy with the target URL.
type ReverseProxy struct {
	target *url.URL
	proxy  *httputil.ReverseProxy
}

// NewReverseProxy creates a new ReverseProxy that forwards requests to targetURL.
func NewReverseProxy(targetURL string) (*ReverseProxy, error) {
	target, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(target)

	// Customize the director to preserve the original request path.
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("proxy error: %v", err)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"service unavailable"}`))
	}

	return &ReverseProxy{
		target: target,
		proxy:  proxy,
	}, nil
}

// ServeHTTP forwards the request through the underlying reverse proxy.
func (rp *ReverseProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rp.proxy.ServeHTTP(w, r)
}

// ProxyHandler returns a gin.HandlerFunc that proxies requests to the target service.
// It injects a request ID and forwarding headers before proxying.
func (rp *ReverseProxy) ProxyHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Generate or propagate request ID.
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}
		c.Request.Header.Set("X-Request-ID", requestID)

		// Set forwarded headers.
		c.Request.Header.Set("X-Forwarded-For", c.ClientIP())
		c.Request.Header.Set("X-Forwarded-Host", c.Request.Host)
		c.Request.Header.Set("X-Forwarded-Proto", "http")
		if c.Request.TLS != nil {
			c.Request.Header.Set("X-Forwarded-Proto", "https")
		}

		// Propagate user_id from auth middleware if present.
		if userID, exists := c.Get("user_id"); exists {
			if uid, ok := userID.(string); ok {
				c.Request.Header.Set("X-User-ID", uid)
			}
		}

		rp.ServeHTTP(c.Writer, c.Request)

		// Set the request ID on the response as well.
		c.Header("X-Request-ID", requestID)
	}
}
