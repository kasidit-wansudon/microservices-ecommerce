package middleware

import (
	"testing"
	"time"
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
