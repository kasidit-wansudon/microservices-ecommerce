// Package events publishes messages to RabbitMQ.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher sends JSON messages to one topic exchange. It connects when it is
// needed and connects again after the broker was away.
type Publisher struct {
	url, exchange string

	mu   sync.Mutex
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewPublisher creates a publisher for the given exchange. It does not connect yet.
func NewPublisher(url, exchange string) *Publisher {
	return &Publisher{url: url, exchange: exchange}
}

// Publish sends one message and waits until the broker has confirmed it.
func (p *Publisher) Publish(ctx context.Context, routingKey string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal event payload: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	// A connection that died while it was idle is only noticed when it is used,
	// so give a fresh one a chance.
	for attempt := 0; ; attempt++ {
		if err = p.send(ctx, routingKey, body); err == nil {
			return nil
		}
		p.reset()
		if attempt == 1 || ctx.Err() != nil {
			return fmt.Errorf("publish %s: %w", routingKey, err)
		}
	}
}

func (p *Publisher) send(ctx context.Context, routingKey string, body []byte) error {
	if p.ch == nil {
		if err := p.connect(); err != nil {
			return err
		}
	}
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

func (p *Publisher) connect() error {
	conn, err := amqp.DialConfig(p.url, amqp.Config{Dial: amqp.DefaultDial(3 * time.Second), Heartbeat: 10 * time.Second})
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

func (p *Publisher) reset() {
	if p.conn != nil {
		_ = p.conn.Close()
	}
	p.conn, p.ch = nil, nil
}

// Close disconnects from the broker.
func (p *Publisher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reset()
}
