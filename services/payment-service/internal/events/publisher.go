// Package events publishes messages to RabbitMQ.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// pause is how long a broker that did not answer in time is left alone. Without
// it every sender in that time would wait in vain once more.
const pause = 5 * time.Second

// Publisher sends JSON messages to one topic exchange. It connects when it is
// needed and connects again after the broker was away.
type Publisher struct {
	url, exchange string

	// busy holds one token while the fields below are in use. Unlike a mutex it
	// can be waited for with a deadline.
	busy        chan struct{}
	sock        net.Conn
	conn        *amqp.Connection
	ch          *amqp.Channel
	pausedUntil time.Time
}

// NewPublisher creates a publisher for the given exchange. It does not connect yet.
func NewPublisher(url, exchange string) *Publisher {
	return &Publisher{url: url, exchange: exchange, busy: make(chan struct{}, 1)}
}

// Publish sends one message and waits until the broker has confirmed it. It
// returns when ctx ends, whatever the broker does.
func (p *Publisher) Publish(ctx context.Context, routingKey string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal event payload: %w", err)
	}

	select {
	case p.busy <- struct{}{}:
		defer func() { <-p.busy }()
	case <-ctx.Done():
		return fmt.Errorf("publish %s: other messages are still waiting: %w", routingKey, ctx.Err())
	}
	if time.Now().Before(p.pausedUntil) {
		return fmt.Errorf("publish %s: the broker did not answer a moment ago", routingKey)
	}

	// A connection that died while it was idle is only noticed when it is used,
	// so give a fresh one a chance.
	for attempt := 0; ; attempt++ {
		if err = p.send(ctx, routingKey, body); err == nil {
			return nil
		}
		p.reset()
		if ctx.Err() != nil {
			p.pausedUntil = time.Now().Add(pause)
		}
		if attempt == 1 || ctx.Err() != nil {
			return fmt.Errorf("publish %s: %w", routingKey, err)
		}
	}
}

func (p *Publisher) send(ctx context.Context, routingKey string, body []byte) error {
	if p.ch == nil {
		if err := p.connect(ctx); err != nil {
			return err
		}
	}
	defer closeWhenDone(ctx, p.sock)()

	confirm, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, p.exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
	})
	if err != nil {
		return err
	}
	acked, err := confirm.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return fmt.Errorf("broker refused the message")
	}
	return nil
}

func (p *Publisher) connect(ctx context.Context) error {
	stop := func() bool { return true }
	defer func() { stop() }()
	conn, err := amqp.DialConfig(p.url, amqp.Config{
		Heartbeat: 10 * time.Second,
		Dial: func(network, addr string) (sock net.Conn, err error) {
			dialer := net.Dialer{Timeout: 3 * time.Second}
			if sock, err = dialer.DialContext(ctx, network, addr); err == nil {
				p.sock, stop = sock, closeWhenDone(ctx, sock)
			}
			return sock, err
		},
	})
	if err != nil {
		return err
	}
	p.conn = conn
	if p.ch, err = conn.Channel(); err != nil {
		return err
	}
	if err = p.ch.ExchangeDeclare(p.exchange, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	return p.ch.Confirm(false)
}

// closeWhenDone closes the socket if ctx ends before stop is called. Most calls
// of the library know no deadline; without a socket they give up.
func closeWhenDone(ctx context.Context, sock net.Conn) (stop func() bool) {
	return context.AfterFunc(ctx, func() { _ = sock.Close() })
}

// reset drops a connection that is of no use any more, without the farewell a
// silent broker would never answer.
func (p *Publisher) reset() {
	if p.sock != nil {
		_ = p.sock.Close()
	}
	p.sock, p.conn, p.ch = nil, nil, nil
}

// Close disconnects from the broker.
func (p *Publisher) Close() {
	p.busy <- struct{}{}
	defer func() { <-p.busy }()
	if p.conn != nil {
		_ = p.conn.CloseDeadline(time.Now().Add(time.Second))
	}
	p.reset()
}
