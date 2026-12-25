package model

import (
	"errors"
	"time"
)

// Errors the outer layers translate into HTTP and gRPC status codes.
var (
	ErrInvalid  = errors.New("invalid request")
	ErrNotFound = errors.New("payment not found")
	ErrDeclined = errors.New("payment declined")
	ErrRefused  = errors.New("refund refused")
)

// Payment status constants.
const (
	PaymentStatusPending           = "pending"    // recorded, Stripe not asked yet
	PaymentStatusProcessing        = "processing" // waiting for the customer or the bank
	PaymentStatusSucceeded         = "succeeded"
	PaymentStatusFailed            = "failed"
	PaymentStatusCancelled         = "cancelled"
	PaymentStatusRefunded          = "refunded"
	PaymentStatusPartiallyRefunded = "partially_refunded"
)

// Payment represents a payment record in the system. Amounts are in the
// smallest unit of the currency.
type Payment struct {
	ID                    string    `json:"id"`
	OrderID               string    `json:"order_id"`
	UserID                string    `json:"user_id"`
	Amount                int64     `json:"amount"`
	Currency              string    `json:"currency"`
	Status                string    `json:"status"`
	StripePaymentIntentID string    `json:"stripe_payment_intent_id"`
	IdempotencyKey        string    `json:"idempotency_key"`
	CustomerEmail         string    `json:"customer_email"`
	CustomerName          string    `json:"customer_name"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// Refund represents a refund record associated with a payment.
type Refund struct {
	ID             string    `json:"id"`
	PaymentID      string    `json:"payment_id"`
	Amount         int64     `json:"amount"`
	Reason         string    `json:"reason"`
	Status         string    `json:"status"`
	StripeRefundID string    `json:"stripe_refund_id"`
	CreatedAt      time.Time `json:"created_at"`
}

// ProcessPaymentRequest represents the input for processing a new payment.
type ProcessPaymentRequest struct {
	OrderID         string `json:"order_id" binding:"required"`
	UserID          string `json:"user_id" binding:"required"`
	Amount          int64  `json:"amount" binding:"required,gt=0"`
	Currency        string `json:"currency" binding:"required,len=3"`
	PaymentMethodID string `json:"payment_method_id"`
	IdempotencyKey  string `json:"idempotency_key" binding:"required"`
	CustomerEmail   string `json:"customer_email"`
	CustomerName    string `json:"customer_name"`
}

// ProcessPaymentResponse represents the output after processing a payment.
type ProcessPaymentResponse struct {
	PaymentID    string `json:"payment_id"`
	ClientSecret string `json:"client_secret,omitempty"`
	Status       string `json:"status"`
}

// RefundRequest represents the input for refunding a payment. Amount 0 refunds
// everything that is left.
type RefundRequest struct {
	Amount int64  `json:"amount" binding:"gte=0"`
	Reason string `json:"reason" binding:"required"`
}
