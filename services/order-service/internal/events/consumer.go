package events

import (
	"context"
	"encoding/json"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	paymentQueue   = "order.payment_events"
	redeliverDelay = 2 * time.Second
	reconnectDelay = 5 * time.Second
)

// PaymentEvent is what the order service needs from a message on the
// payment_events exchange (contracts/payment-event.json).
type PaymentEvent struct {
	PaymentID     string `json:"paymentId"`
	OrderID       string `json:"orderId"`
	Status        string `json:"status"`
	FailureReason string `json:"failureReason"`
}

// ConsumePayments calls handle for every payment result until ctx ends. If
// handle returns an error, the message is delivered again.
func ConsumePayments(ctx context.Context, url string, handle func(context.Context, PaymentEvent) error) {
	for ctx.Err() == nil {
		if err := consume(ctx, url, handle); err != nil && ctx.Err() == nil {
			log.Printf("payment events: %v, connecting again in %s", err, reconnectDelay)
		}
		select {
		case <-ctx.Done():
		case <-time.After(reconnectDelay):
		}
	}
}

func consume(ctx context.Context, url string, handle func(context.Context, PaymentEvent) error) error {
	conn, err := amqp.Dial(url)
	if err != nil {
		return err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := ch.Qos(10, 0, false); err != nil {
		return err
	}
	if err := ch.ExchangeDeclare("payment_events", "topic", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := ch.QueueDeclare(paymentQueue, true, false, false, false, nil); err != nil {
		return err
	}
	for _, key := range []string{"payment.succeeded", "payment.failed"} {
		if err := ch.QueueBind(paymentQueue, key, "payment_events", false, nil); err != nil {
			return err
		}
	}
	deliveries, err := ch.ConsumeWithContext(ctx, paymentQueue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	log.Println("listening for payment events")
	for d := range deliveries {
		// One goroutine per message, so that one waiting for its order does not
		// hold up the others. The prefetch count limits how many there are.
		go process(ctx, d, handle)
	}
	return amqp.ErrClosed
}

func process(ctx context.Context, d amqp.Delivery, handle func(context.Context, PaymentEvent) error) {
	var ev PaymentEvent
	if err := json.Unmarshal(d.Body, &ev); err != nil || ev.OrderID == "" || ev.PaymentID == "" {
		log.Printf("dropping malformed payment event: %v", err)
		_ = d.Reject(false)
		return
	}
	if err := handle(ctx, ev); err != nil {
		log.Printf("payment event for order %s: %v, trying again", ev.OrderID, err)
		select {
		case <-ctx.Done():
		case <-time.After(redeliverDelay):
		}
		_ = d.Nack(false, true)
		return
	}
	_ = d.Ack(false)
}
