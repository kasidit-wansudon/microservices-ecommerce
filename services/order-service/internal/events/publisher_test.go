package events

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

// A broker that accepts connections and then says nothing, like one that is
// overloaded, must not hold up whoever has something to publish.
func TestSilentBrokerDoesNotHoldAnybodyUp(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	go func() {
		for {
			if _, err := lis.Accept(); err != nil {
				return
			}
		}
	}()
	p := NewPublisher("amqp://guest:guest@"+lis.Addr().String()+"/", "test_events")

	publish := func() time.Duration {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		if err := p.Publish(ctx, "key", "message"); err == nil {
			t.Error("nobody confirmed the message")
		}
		return time.Since(start)
	}

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if took := publish(); took > time.Second {
				t.Errorf("one of five at once waited %s, the limit was 200ms", took)
			}
		}()
	}
	wg.Wait()
	if took := publish(); took > 100*time.Millisecond {
		t.Errorf("right after that the broker was tried again for %s", took)
	}
	p.Close()
}
