package model

import "errors"

// Errors the outer layers translate into HTTP and gRPC status codes.
var (
	ErrInvalid           = errors.New("invalid request")
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("already exists")
	ErrInsufficientStock = errors.New("insufficient stock")
)

// InventoryItem is a quantity of one product that belongs to an order.
type InventoryItem struct {
	ProductID string
	Quantity  int
}
