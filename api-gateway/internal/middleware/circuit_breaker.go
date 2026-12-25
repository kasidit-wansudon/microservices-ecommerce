package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/proxy"
)

// CircuitState represents the state of a circuit breaker.
type CircuitState int

const (
	// StateClosed is the normal state; requests flow through.
	StateClosed CircuitState = iota
	// StateOpen means the circuit is tripped; requests are rejected immediately.
	StateOpen
	// StateHalfOpen allows a single probe request to test recovery.
	StateHalfOpen
)

// String returns the human-readable name of the circuit state.
func (s CircuitState) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "unknown"
	}
}

// CircuitBreakerConfig holds the tunables for a circuit breaker.
type CircuitBreakerConfig struct {
	// MaxFailures is the number of consecutive failures before the circuit opens.
	MaxFailures int
	// Timeout is how long the circuit stays open before transitioning to half-open.
	Timeout time.Duration
}

// DefaultCircuitBreakerConfig returns sensible defaults.
func DefaultCircuitBreakerConfig() CircuitBreakerConfig {
	return CircuitBreakerConfig{
		MaxFailures: 5,
		Timeout:     30 * time.Second,
	}
}

// serviceCircuit tracks the circuit state for one backend service.
type serviceCircuit struct {
	mu              sync.Mutex
	state           CircuitState
	failures        int
	lastFailureTime time.Time
	probing         bool
}

// CircuitBreaker manages circuit breakers for multiple backend services.
type CircuitBreaker struct {
	mu       sync.RWMutex
	circuits map[string]*serviceCircuit
	config   CircuitBreakerConfig
}

// NewCircuitBreaker creates a CircuitBreaker with the given configuration.
func NewCircuitBreaker(cfg CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		circuits: make(map[string]*serviceCircuit),
		config:   cfg,
	}
}

// getCircuit returns (or lazily creates) the circuit for a service.
func (cb *CircuitBreaker) getCircuit(service string) *serviceCircuit {
	cb.mu.RLock()
	sc, ok := cb.circuits[service]
	cb.mu.RUnlock()
	if ok {
		return sc
	}

	cb.mu.Lock()
	defer cb.mu.Unlock()

	// Double-check after acquiring write lock.
	if sc, ok = cb.circuits[service]; ok {
		return sc
	}
	sc = &serviceCircuit{state: StateClosed}
	cb.circuits[service] = sc
	return sc
}

// AllowRequest checks whether a request to the given service should proceed.
// It returns true if allowed, false if the circuit is open.
func (cb *CircuitBreaker) AllowRequest(service string) bool {
	sc := cb.getCircuit(service)
	sc.mu.Lock()
	defer sc.mu.Unlock()

	switch sc.state {
	case StateClosed:
		return true
	case StateOpen:
		// Check if the timeout has elapsed; if so, transition to half-open.
		if time.Since(sc.lastFailureTime) > cb.config.Timeout {
			sc.state = StateHalfOpen
			sc.probing = true
			return true
		}
		return false
	case StateHalfOpen:
		// Only one probe at a time; everybody else waits for its result.
		if sc.probing {
			return false
		}
		sc.probing = true
		return true
	default:
		return true
	}
}

// RecordSuccess marks a successful response from a service, resetting the
// circuit to closed.
func (cb *CircuitBreaker) RecordSuccess(service string) {
	sc := cb.getCircuit(service)
	sc.mu.Lock()
	defer sc.mu.Unlock()

	sc.failures = 0
	sc.state = StateClosed
	sc.probing = false
}

// RecordFailure marks a failed response from a service. If the consecutive
// failure count exceeds MaxFailures the circuit opens.
func (cb *CircuitBreaker) RecordFailure(service string) {
	sc := cb.getCircuit(service)
	sc.mu.Lock()
	defer sc.mu.Unlock()

	sc.failures++
	sc.probing = false
	sc.lastFailureTime = time.Now()

	if sc.failures >= cb.config.MaxFailures {
		sc.state = StateOpen
	}
}

// RecordAborted marks a request whose client went away or whose answer broke off
// half way. It says nothing about
// the health of the service, but it frees the probe slot.
func (cb *CircuitBreaker) RecordAborted(service string) {
	sc := cb.getCircuit(service)
	sc.mu.Lock()
	defer sc.mu.Unlock()

	sc.probing = false
}

// Middleware returns a Gin middleware that guards a named service with this
// circuit breaker. When the circuit is open, requests receive a 503 Service
// Unavailable response without being forwarded.
func (cb *CircuitBreaker) Middleware(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !cb.AllowRequest(service) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":   fmt.Sprintf("service %s is temporarily unavailable", service),
				"circuit": "open",
			})
			return
		}

		finished := false
		defer func() {
			// The proxy panics when an answer breaks off in the middle. That must
			// not keep the probe slot, or nobody would get through any more.
			switch status := c.Writer.Status(); {
			case !finished, status == proxy.StatusClientClosedRequest:
				cb.RecordAborted(service)
			case unreachable(status):
				cb.RecordFailure(service)
			default:
				cb.RecordSuccess(service)
			}
		}()
		c.Next()
		finished = true
	}
}

// unreachable reports whether the status means that the service did not answer.
// A plain 500 does not count: the service is there and had trouble with this one
// request, which is no reason to turn everybody else away.
func unreachable(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}
