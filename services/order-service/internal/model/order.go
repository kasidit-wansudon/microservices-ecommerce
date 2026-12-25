package model

import (
	"errors"
	"time"
)

// Errors the outer layers translate into HTTP status codes.
var (
	ErrInvalid  = errors.New("invalid request")
	ErrNotFound = errors.New("order not found")
	// ErrRejected means another service refused for a reason the customer may
	// know, such as missing stock or a declined card.
	ErrRejected = errors.New("rejected")
	// ErrConflict means the order is not in a status that allows the action.
	ErrConflict = errors.New("not possible in the current status")
	// ErrUnfinished means the order is cancelled, but the refund or the return to
	// stock is not certain yet. Cancelling again continues it.
	ErrUnfinished = errors.New("the order is cancelled, but the refund or the return to stock is not confirmed yet; please cancel again")
)

// Currency is the only currency the shop sells in.
const Currency = "usd"

// Order status constants.
const (
	OrderStatusPending           = "pending"            // the saga is running
	OrderStatusPaymentProcessing = "payment_processing" // waiting for the customer to finish paying
	OrderStatusConfirmed         = "confirmed"          // paid and reserved
	OrderStatusShipping          = "shipping"
	OrderStatusDelivered         = "delivered"
	OrderStatusCancelled         = "cancelled"
)

// ShippingAddress represents a delivery address for an order.
type ShippingAddress struct {
	Street  string `json:"street" binding:"required,max=200"`
	City    string `json:"city" binding:"required,max=200"`
	State   string `json:"state" binding:"max=200"`
	ZipCode string `json:"zip_code" binding:"required,max=200"`
	Country string `json:"country" binding:"required,max=200"`
}

// OrderItem represents a single line item in an order. Name and price are
// copied from the catalogue when the order is created.
type OrderItem struct {
	ProductID   string  `json:"product_id"`
	ProductName string  `json:"product_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	TotalPrice  float64 `json:"total_price"`
}

// Order represents a customer order.
type Order struct {
	ID              string          `json:"id"`
	UserID          string          `json:"user_id"`
	CustomerName    string          `json:"customer_name"`
	CustomerEmail   string          `json:"customer_email"`
	Items           []OrderItem     `json:"items"`
	TotalAmount     float64         `json:"total_amount"`
	ShippingCost    float64         `json:"shipping_cost"`
	Tax             float64         `json:"tax"`
	Status          string          `json:"status"`
	PaymentID       string          `json:"payment_id,omitempty"`
	ShippingAddress ShippingAddress `json:"shipping_address"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`

	// PaymentClientSecret lets the browser finish the payment with Stripe. It is
	// only part of the answer to "create order" and is never stored.
	PaymentClientSecret string `json:"payment_client_secret,omitempty"`
}

// CreateOrderRequest is the payload for creating a new order. The price is not
// part of it: it always comes from the catalogue.
type CreateOrderRequest struct {
	Items           []CreateOrderItem `json:"items" binding:"required,min=1,max=100,dive"`
	ShippingAddress ShippingAddress   `json:"shipping_address" binding:"required"`
	CustomerName    string            `json:"customer_name" binding:"max=200"`
	// Optional. With it the payment is confirmed at once; without it the answer
	// contains payment_client_secret and the order waits for the payment.
	PaymentMethodID string `json:"payment_method_id" binding:"max=255"`

	UserID        string `json:"-"`
	CustomerEmail string `json:"-"`
}

// CreateOrderItem is one requested product.
type CreateOrderItem struct {
	ProductID string `json:"product_id" binding:"required,max=36"`
	Quantity  int    `json:"quantity" binding:"required,min=1,max=1000"`
}

// UpdateStatusRequest is the payload for updating order status.
type UpdateStatusRequest struct {
	Status string `json:"status" binding:"required"`
}
