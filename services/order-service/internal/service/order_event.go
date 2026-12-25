package service

import (
	"context"
	"log"
	"time"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
)

// OrderEvent is the message on the order_events exchange. The notification
// service reads it, so the field names are a contract (contracts/order-event.json).
type OrderEvent struct {
	OrderID            string       `json:"orderId"`
	UserID             string       `json:"userId"`
	CustomerName       string       `json:"customerName"`
	CustomerEmail      string       `json:"customerEmail"`
	Items              []EventItem  `json:"items"`
	Subtotal           float64      `json:"subtotal"`
	Tax                float64      `json:"tax"`
	Shipping           float64      `json:"shipping"`
	Total              float64      `json:"total"`
	ShippingAddress    EventAddress `json:"shippingAddress"`
	Status             string       `json:"status"`
	PreviousStatus     string       `json:"previousStatus,omitempty"`
	CancellationReason string       `json:"cancellationReason,omitempty"`
	Timestamp          string       `json:"timestamp"`
}

// EventItem is one line of an OrderEvent.
type EventItem struct {
	Name     string  `json:"name"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
}

// EventAddress is the shipping address of an OrderEvent.
type EventAddress struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	State   string `json:"state"`
	ZipCode string `json:"zipCode"`
	Country string `json:"country"`
}

func newOrderEvent(o *model.Order, previousStatus, reason string, at time.Time) OrderEvent {
	ev := OrderEvent{
		OrderID:            o.ID,
		UserID:             o.UserID,
		CustomerName:       o.CustomerName,
		CustomerEmail:      o.CustomerEmail,
		Items:              make([]EventItem, 0, len(o.Items)),
		Tax:                o.Tax,
		Shipping:           o.ShippingCost,
		Total:              o.TotalAmount,
		ShippingAddress:    EventAddress(o.ShippingAddress),
		Status:             o.Status,
		PreviousStatus:     previousStatus,
		CancellationReason: reason,
		Timestamp:          at.UTC().Format(time.RFC3339),
	}
	for _, it := range o.Items {
		ev.Items = append(ev.Items, EventItem{Name: it.ProductName, Quantity: it.Quantity, Price: it.UnitPrice})
		ev.Subtotal += it.TotalPrice
	}
	ev.Subtotal = cents(ev.Subtotal)
	return ev
}

// publish announces a change. The change itself is already stored, so a broker
// that is down costs an e-mail and not the order.
func (s *OrderService) publish(ctx context.Context, routingKey string, o *model.Order, previousStatus, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.publisher.Publish(ctx, routingKey, newOrderEvent(o, previousStatus, reason, time.Now())); err != nil {
		log.Printf("order %s: event %s was not sent: %v", o.ID, routingKey, err)
	}
}
