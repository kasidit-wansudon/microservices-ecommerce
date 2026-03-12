package model

import (
	"time"
)

// Order status constants.
const (
	OrderStatusPending           = "pending"
	OrderStatusConfirmed         = "confirmed"
	OrderStatusPaymentProcessing = "payment_processing"
	OrderStatusPaid              = "paid"
	OrderStatusShipping          = "shipping"
	OrderStatusDelivered         = "delivered"
	OrderStatusCancelled         = "cancelled"
	OrderStatusRefunded          = "refunded"
)

// ShippingAddress represents a delivery address for an order.
type ShippingAddress struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	State   string `json:"state"`
	ZipCode string `json:"zip_code"`
	Country string `json:"country"`
}

// OrderItem represents a single line item in an order.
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
	Items           []OrderItem     `json:"items"`
	TotalAmount     float64         `json:"total_amount"`
	ShippingCost    float64         `json:"shipping_cost"`
	Tax             float64         `json:"tax"`
	Status          string          `json:"status"`
	PaymentID       string          `json:"payment_id,omitempty"`
	ShippingAddress ShippingAddress `json:"shipping_address"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// CreateOrderRequest is the payload for creating a new order.
type CreateOrderRequest struct {
	UserID          string          `json:"user_id" binding:"required"`
	Items           []OrderItem     `json:"items" binding:"required,min=1"`
	ShippingAddress ShippingAddress `json:"shipping_address" binding:"required"`
}

// UpdateStatusRequest is the payload for updating order status.
type UpdateStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// ValidStatus checks whether a given status string is a valid order status.
func ValidStatus(status string) bool {
	switch status {
	case OrderStatusPending, OrderStatusConfirmed, OrderStatusPaymentProcessing,
		OrderStatusPaid, OrderStatusShipping, OrderStatusDelivered,
		OrderStatusCancelled, OrderStatusRefunded:
		return true
	}
	return false
}
