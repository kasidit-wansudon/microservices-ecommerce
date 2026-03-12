package model

import "time"

// Payment status constants.
const (
	PaymentStatusPending            = "pending"
	PaymentStatusProcessing         = "processing"
	PaymentStatusSucceeded          = "succeeded"
	PaymentStatusFailed             = "failed"
	PaymentStatusRefunded           = "refunded"
	PaymentStatusPartiallyRefunded  = "partially_refunded"
)

// Payment represents a payment record in the system.
type Payment struct {
	ID                    string    `json:"id" db:"id"`
	OrderID               string    `json:"order_id" db:"order_id"`
	UserID                string    `json:"user_id" db:"user_id"`
	Amount                int64     `json:"amount" db:"amount"`
	Currency              string    `json:"currency" db:"currency"`
	Status                string    `json:"status" db:"status"`
	StripePaymentIntentID string    `json:"stripe_payment_intent_id" db:"stripe_payment_intent_id"`
	IdempotencyKey        string    `json:"idempotency_key" db:"idempotency_key"`
	CreatedAt             time.Time `json:"created_at" db:"created_at"`
	UpdatedAt             time.Time `json:"updated_at" db:"updated_at"`
}

// Refund represents a refund record associated with a payment.
type Refund struct {
	ID             string    `json:"id" db:"id"`
	PaymentID      string    `json:"payment_id" db:"payment_id"`
	Amount         int64     `json:"amount" db:"amount"`
	Reason         string    `json:"reason" db:"reason"`
	Status         string    `json:"status" db:"status"`
	StripeRefundID string    `json:"stripe_refund_id" db:"stripe_refund_id"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
}

// ProcessPaymentRequest represents the input for processing a new payment.
type ProcessPaymentRequest struct {
	OrderID        string `json:"order_id" binding:"required"`
	UserID         string `json:"user_id" binding:"required"`
	Amount         int64  `json:"amount" binding:"required,gt=0"`
	Currency       string `json:"currency" binding:"required"`
	IdempotencyKey string `json:"idempotency_key" binding:"required"`
}

// ProcessPaymentResponse represents the output after processing a payment.
type ProcessPaymentResponse struct {
	PaymentID    string `json:"payment_id"`
	ClientSecret string `json:"client_secret,omitempty"`
	Status       string `json:"status"`
}

// RefundRequest represents the input for refunding a payment.
type RefundRequest struct {
	Amount int64  `json:"amount" binding:"required,gt=0"`
	Reason string `json:"reason" binding:"required"`
}
