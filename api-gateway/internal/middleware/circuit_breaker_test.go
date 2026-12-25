package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/microservices-ecommerce/api-gateway/internal/proxy"
)

func TestCircuitBreaker(t *testing.T) {
	cb := NewCircuitBreaker(CircuitBreakerConfig{MaxFailures: 2, Timeout: 20 * time.Millisecond})

	cb.RecordFailure("svc")
	if !cb.AllowRequest("svc") {
		t.Fatal("one failure must not open the circuit")
	}
	cb.RecordFailure("svc")
	if cb.AllowRequest("svc") {
		t.Fatal("two failures must open the circuit")
	}
	if !cb.AllowRequest("other") {
		t.Fatal("services must not share a circuit")
	}

	time.Sleep(30 * time.Millisecond)
	if !cb.AllowRequest("svc") {
		t.Fatal("after the timeout one probe must pass")
	}
	if cb.AllowRequest("svc") {
		t.Fatal("only one probe may run at a time")
	}
	cb.RecordAborted("svc")
	if !cb.AllowRequest("svc") {
		t.Fatal("an aborted probe must free the slot")
	}
	cb.RecordSuccess("svc")
	if !cb.AllowRequest("svc") || !cb.AllowRequest("svc") {
		t.Fatal("a successful probe must close the circuit")
	}
}

// guarded starts a proxy behind a circuit breaker. The backend answers "/500"
// with that status, and "/broken" with half an answer.
func guarded(t *testing.T, cfg CircuitBreakerConfig) (get func(path string) int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.Header().Set("Content-Length", "1000000")
			_, _ = w.Write([]byte(strings.Repeat("x", 100000)))
			panic(http.ErrAbortHandler)
		}
		status, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		w.WriteHeader(status)
	}))
	t.Cleanup(backend.Close)
	rp, err := proxy.NewReverseProxy(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(gin.Recovery())
	router.Any("/*path", NewCircuitBreaker(cfg).Middleware("svc"), rp.ProxyHandler())
	gw := httptest.NewServer(router)
	t.Cleanup(gw.Close)
	return func(path string) int {
		resp, err := http.Get(gw.URL + path)
		if err != nil {
			return 0
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
}

func TestOnlyAnUnreachableServiceIsShutOff(t *testing.T) {
	for _, status := range []string{"/500", "/502", "/503", "/504"} {
		get := guarded(t, DefaultCircuitBreakerConfig())
		for i := 0; i < 5; i++ {
			get(status)
		}
		want := http.StatusServiceUnavailable
		if status == "/500" {
			want = http.StatusOK // one visitor's bad request must not close the shop
		}
		if got := get("/200"); got != want {
			t.Errorf("after five times %s the next request got %d, want %d", status, got, want)
		}
	}
}

func TestProbeThatBreaksOffDoesNotBlockTheService(t *testing.T) {
	get := guarded(t, CircuitBreakerConfig{MaxFailures: 1, Timeout: 20 * time.Millisecond})
	get("/502")
	if got := get("/200"); got != http.StatusServiceUnavailable {
		t.Fatalf("the circuit should be open, got %d", got)
	}
	time.Sleep(30 * time.Millisecond)
	get("/broken")
	if got := get("/200"); got != http.StatusOK {
		t.Errorf("the service is back, but the next request got %d", got)
	}
}
