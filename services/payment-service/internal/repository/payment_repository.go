package repository

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
)

// PaymentRepository defines the interface for payment data persistence.
type PaymentRepository interface {
	Create(payment *model.Payment) error
	GetByID(id string) (*model.Payment, error)
	GetByOrderID(orderID string) (*model.Payment, error)
	Update(payment *model.Payment) error
	GetByIdempotencyKey(key string) (*model.Payment, error)
	CreateRefund(refund *model.Refund) error
}

// PostgresPaymentRepository is the PostgreSQL implementation of PaymentRepository.
type PostgresPaymentRepository struct {
	db *sql.DB
}

// NewPostgresPaymentRepository creates a new PostgresPaymentRepository and initializes tables.
func NewPostgresPaymentRepository(db *sql.DB) (*PostgresPaymentRepository, error) {
	repo := &PostgresPaymentRepository{db: db}
	if err := repo.initTables(); err != nil {
		return nil, fmt.Errorf("failed to initialize tables: %w", err)
	}
	return repo, nil
}

func (r *PostgresPaymentRepository) initTables() error {
	paymentsTable := `
	CREATE TABLE IF NOT EXISTS payments (
		id VARCHAR(36) PRIMARY KEY,
		order_id VARCHAR(36) NOT NULL,
		user_id VARCHAR(36) NOT NULL,
		amount BIGINT NOT NULL,
		currency VARCHAR(3) NOT NULL DEFAULT 'usd',
		status VARCHAR(30) NOT NULL DEFAULT 'pending',
		stripe_payment_intent_id VARCHAR(255) DEFAULT '',
		idempotency_key VARCHAR(255) UNIQUE NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT NOW(),
		updated_at TIMESTAMP NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_payments_order_id ON payments(order_id);
	CREATE INDEX IF NOT EXISTS idx_payments_idempotency_key ON payments(idempotency_key);
	CREATE INDEX IF NOT EXISTS idx_payments_stripe_pi ON payments(stripe_payment_intent_id);
	`

	refundsTable := `
	CREATE TABLE IF NOT EXISTS refunds (
		id VARCHAR(36) PRIMARY KEY,
		payment_id VARCHAR(36) NOT NULL REFERENCES payments(id),
		amount BIGINT NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		status VARCHAR(30) NOT NULL DEFAULT 'pending',
		stripe_refund_id VARCHAR(255) DEFAULT '',
		created_at TIMESTAMP NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_refunds_payment_id ON refunds(payment_id);
	`

	if _, err := r.db.Exec(paymentsTable); err != nil {
		return fmt.Errorf("failed to create payments table: %w", err)
	}
	if _, err := r.db.Exec(refundsTable); err != nil {
		return fmt.Errorf("failed to create refunds table: %w", err)
	}
	return nil
}

// Create inserts a new payment record.
func (r *PostgresPaymentRepository) Create(payment *model.Payment) error {
	if payment.ID == "" {
		payment.ID = uuid.New().String()
	}
	now := time.Now()
	payment.CreatedAt = now
	payment.UpdatedAt = now

	query := `
		INSERT INTO payments (id, order_id, user_id, amount, currency, status, stripe_payment_intent_id, idempotency_key, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.db.Exec(query,
		payment.ID,
		payment.OrderID,
		payment.UserID,
		payment.Amount,
		payment.Currency,
		payment.Status,
		payment.StripePaymentIntentID,
		payment.IdempotencyKey,
		payment.CreatedAt,
		payment.UpdatedAt,
	)
	return err
}

// GetByID retrieves a payment by its ID.
func (r *PostgresPaymentRepository) GetByID(id string) (*model.Payment, error) {
	query := `
		SELECT id, order_id, user_id, amount, currency, status, stripe_payment_intent_id, idempotency_key, created_at, updated_at
		FROM payments WHERE id = $1
	`
	payment := &model.Payment{}
	err := r.db.QueryRow(query, id).Scan(
		&payment.ID,
		&payment.OrderID,
		&payment.UserID,
		&payment.Amount,
		&payment.Currency,
		&payment.Status,
		&payment.StripePaymentIntentID,
		&payment.IdempotencyKey,
		&payment.CreatedAt,
		&payment.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return payment, nil
}

// GetByOrderID retrieves a payment by the associated order ID.
func (r *PostgresPaymentRepository) GetByOrderID(orderID string) (*model.Payment, error) {
	query := `
		SELECT id, order_id, user_id, amount, currency, status, stripe_payment_intent_id, idempotency_key, created_at, updated_at
		FROM payments WHERE order_id = $1
		ORDER BY created_at DESC LIMIT 1
	`
	payment := &model.Payment{}
	err := r.db.QueryRow(query, orderID).Scan(
		&payment.ID,
		&payment.OrderID,
		&payment.UserID,
		&payment.Amount,
		&payment.Currency,
		&payment.Status,
		&payment.StripePaymentIntentID,
		&payment.IdempotencyKey,
		&payment.CreatedAt,
		&payment.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return payment, nil
}

// Update modifies an existing payment record.
func (r *PostgresPaymentRepository) Update(payment *model.Payment) error {
	payment.UpdatedAt = time.Now()
	query := `
		UPDATE payments
		SET order_id = $2, user_id = $3, amount = $4, currency = $5, status = $6,
		    stripe_payment_intent_id = $7, idempotency_key = $8, updated_at = $9
		WHERE id = $1
	`
	result, err := r.db.Exec(query,
		payment.ID,
		payment.OrderID,
		payment.UserID,
		payment.Amount,
		payment.Currency,
		payment.Status,
		payment.StripePaymentIntentID,
		payment.IdempotencyKey,
		payment.UpdatedAt,
	)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("payment not found: %s", payment.ID)
	}
	return nil
}

// GetByIdempotencyKey retrieves a payment by its idempotency key.
func (r *PostgresPaymentRepository) GetByIdempotencyKey(key string) (*model.Payment, error) {
	query := `
		SELECT id, order_id, user_id, amount, currency, status, stripe_payment_intent_id, idempotency_key, created_at, updated_at
		FROM payments WHERE idempotency_key = $1
	`
	payment := &model.Payment{}
	err := r.db.QueryRow(query, key).Scan(
		&payment.ID,
		&payment.OrderID,
		&payment.UserID,
		&payment.Amount,
		&payment.Currency,
		&payment.Status,
		&payment.StripePaymentIntentID,
		&payment.IdempotencyKey,
		&payment.CreatedAt,
		&payment.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return payment, nil
}

// CreateRefund inserts a new refund record.
func (r *PostgresPaymentRepository) CreateRefund(refund *model.Refund) error {
	if refund.ID == "" {
		refund.ID = uuid.New().String()
	}
	refund.CreatedAt = time.Now()

	query := `
		INSERT INTO refunds (id, payment_id, amount, reason, status, stripe_refund_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.db.Exec(query,
		refund.ID,
		refund.PaymentID,
		refund.Amount,
		refund.Reason,
		refund.Status,
		refund.StripeRefundID,
		refund.CreatedAt,
	)
	return err
}
