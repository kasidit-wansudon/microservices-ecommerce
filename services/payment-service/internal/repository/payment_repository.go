package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
)

// PaymentRepository defines the interface for payment data persistence. Lookups
// return model.ErrNotFound if there is no such payment.
type PaymentRepository interface {
	// CreateOrGet stores the payment, or returns the one that already uses its
	// idempotency key.
	CreateOrGet(ctx context.Context, payment *model.Payment) (*model.Payment, error)
	GetByID(ctx context.Context, id string) (*model.Payment, error)
	GetByOrderID(ctx context.Context, orderID string) (*model.Payment, error)
	GetByIntentID(ctx context.Context, intentID string) (*model.Payment, error)
	// Transition changes the status if the current one is in from, and reports
	// whether it did. A non-empty intentID is stored as well.
	Transition(ctx context.Context, id, to, intentID string, from ...string) (bool, error)
	// StartRefund records a refund if that much money is left; amount 0 is
	// replaced by everything that is left.
	StartRefund(ctx context.Context, refund *model.Refund) error
	// FinishRefund stores the outcome and updates the payment's status.
	FinishRefund(ctx context.Context, refund *model.Refund) error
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
	_, err := r.db.Exec(`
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
	ALTER TABLE payments ADD COLUMN IF NOT EXISTS customer_email VARCHAR(255) NOT NULL DEFAULT '';
	ALTER TABLE payments ADD COLUMN IF NOT EXISTS customer_name VARCHAR(255) NOT NULL DEFAULT '';
	CREATE INDEX IF NOT EXISTS idx_payments_order_id ON payments(order_id);
	CREATE INDEX IF NOT EXISTS idx_payments_stripe_pi ON payments(stripe_payment_intent_id);

	CREATE TABLE IF NOT EXISTS refunds (
		id VARCHAR(36) PRIMARY KEY,
		payment_id VARCHAR(36) NOT NULL REFERENCES payments(id),
		amount BIGINT NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		status VARCHAR(30) NOT NULL DEFAULT 'pending',
		stripe_refund_id VARCHAR(255) DEFAULT '',
		created_at TIMESTAMP NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_refunds_payment_id ON refunds(payment_id);`)
	return err
}

// CreateOrGet implements PaymentRepository.
func (r *PostgresPaymentRepository) CreateOrGet(ctx context.Context, p *model.Payment) (*model.Payment, error) {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO payments (id, order_id, user_id, amount, currency, status, idempotency_key, customer_email, customer_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (idempotency_key) DO NOTHING`,
		p.ID, p.OrderID, p.UserID, p.Amount, p.Currency, p.Status, p.IdempotencyKey, p.CustomerEmail, p.CustomerName)
	if err != nil {
		return nil, err
	}
	return r.get(ctx, "WHERE idempotency_key = $1", p.IdempotencyKey)
}

// GetByID retrieves a payment by its ID.
func (r *PostgresPaymentRepository) GetByID(ctx context.Context, id string) (*model.Payment, error) {
	return r.get(ctx, "WHERE id = $1", id)
}

// GetByOrderID retrieves the latest payment of an order.
func (r *PostgresPaymentRepository) GetByOrderID(ctx context.Context, orderID string) (*model.Payment, error) {
	return r.get(ctx, "WHERE order_id = $1 ORDER BY created_at DESC LIMIT 1", orderID)
}

// GetByIntentID retrieves a payment by the ID the provider gave it.
func (r *PostgresPaymentRepository) GetByIntentID(ctx context.Context, intentID string) (*model.Payment, error) {
	if intentID == "" {
		return nil, model.ErrNotFound
	}
	return r.get(ctx, "WHERE stripe_payment_intent_id = $1", intentID)
}

func (r *PostgresPaymentRepository) get(ctx context.Context, where string, arg any) (*model.Payment, error) {
	p := &model.Payment{}
	err := r.db.QueryRowContext(ctx, `
		SELECT id, order_id, user_id, amount, currency, status, COALESCE(stripe_payment_intent_id, ''),
		       idempotency_key, customer_email, customer_name, created_at, updated_at
		FROM payments `+where, arg).Scan(
		&p.ID, &p.OrderID, &p.UserID, &p.Amount, &p.Currency, &p.Status, &p.StripePaymentIntentID,
		&p.IdempotencyKey, &p.CustomerEmail, &p.CustomerName, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query payment: %w", err)
	}
	return p, nil
}

// Transition implements PaymentRepository.
func (r *PostgresPaymentRepository) Transition(ctx context.Context, id, to, intentID string, from ...string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE payments
		SET status = $2, updated_at = NOW(),
		    stripe_payment_intent_id = CASE WHEN $3 = '' THEN stripe_payment_intent_id ELSE $3 END
		WHERE id = $1 AND status = ANY($4)`, id, to, intentID, pq.Array(from))
	if err != nil {
		return false, fmt.Errorf("update payment status: %w", err)
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// StartRefund implements PaymentRepository.
func (r *PostgresPaymentRepository) StartRefund(ctx context.Context, refund *model.Refund) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var left int64
	if err := tx.QueryRowContext(ctx, `SELECT amount FROM payments WHERE id = $1 FOR UPDATE`, refund.PaymentID).Scan(&left); err != nil {
		return fmt.Errorf("lock payment: %w", err)
	}
	var refunded int64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM refunds WHERE payment_id = $1 AND status <> $2`,
		refund.PaymentID, model.PaymentStatusFailed).Scan(&refunded); err != nil {
		return fmt.Errorf("sum refunds: %w", err)
	}
	left -= refunded

	if refund.Amount == 0 {
		refund.Amount = left
	}
	if refund.Amount <= 0 || refund.Amount > left {
		return fmt.Errorf("%w: only %d is left to refund", model.ErrInvalid, left)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO refunds (id, payment_id, amount, reason, status) VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at`,
		refund.ID, refund.PaymentID, refund.Amount, refund.Reason, refund.Status).Scan(&refund.CreatedAt); err != nil {
		return fmt.Errorf("store refund: %w", err)
	}
	return tx.Commit()
}

// FinishRefund implements PaymentRepository.
func (r *PostgresPaymentRepository) FinishRefund(ctx context.Context, refund *model.Refund) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Same lock as StartRefund, so that the sum below is final.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM payments WHERE id = $1 FOR UPDATE`, refund.PaymentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refunds SET status = $2, stripe_refund_id = $3 WHERE id = $1`,
		refund.ID, refund.Status, refund.StripeRefundID); err != nil {
		return err
	}
	if refund.Status == model.PaymentStatusSucceeded {
		if _, err := tx.ExecContext(ctx, `
			UPDATE payments p SET updated_at = NOW(), status = CASE
				WHEN (SELECT SUM(amount) FROM refunds WHERE payment_id = p.id AND status = $2) >= p.amount THEN $3
				ELSE $4 END
			WHERE id = $1`,
			refund.PaymentID, model.PaymentStatusSucceeded, model.PaymentStatusRefunded, model.PaymentStatusPartiallyRefunded); err != nil {
			return err
		}
	}
	return tx.Commit()
}
