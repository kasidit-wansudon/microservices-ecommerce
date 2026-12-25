package proxy

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// StatusClientClosedRequest is the (nginx) status for a client that hung up
// before the backend answered.
const StatusClientClosedRequest = 499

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

	// The gateway owns these headers. Without this a browser would see the
	// CORS headers twice (gateway + backend) and reject the response.
	proxy.ModifyResponse = func(resp *http.Response) error {
		for name := range resp.Header {
			if strings.HasPrefix(name, "Access-Control-") {
				resp.Header.Del(name)
			}
		}
		resp.Header.Set("X-Request-ID", resp.Request.Header.Get("X-Request-ID"))
		return nil
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, context.Canceled) {
			w.WriteHeader(StatusClientClosedRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			_, _ = w.Write([]byte(`{"error":"request body too large"}`))
			return
		}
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

		// Set forwarded headers. httputil appends the peer address to
		// X-Forwarded-For by itself, so drop whatever an untrusted client sent.
		c.Request.Header.Del("X-Forwarded-For")
		c.Request.Header.Set("X-Real-IP", c.ClientIP())
		c.Request.Header.Set("X-Forwarded-Host", c.Request.Host)
		c.Request.Header.Set("X-Forwarded-Proto", "http")
		if c.Request.TLS != nil {
			c.Request.Header.Set("X-Forwarded-Proto", "https")
		}

		rp.ServeHTTP(c.Writer, c.Request)
	}
}
