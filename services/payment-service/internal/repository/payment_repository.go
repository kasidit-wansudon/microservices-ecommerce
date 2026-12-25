package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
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
	// Announce calls send if the payment has the given status and send has not
	// succeeded for that status before. Others who want to announce the same
	// payment wait meanwhile.
	Announce(ctx context.Context, id, status string, send func(*model.Payment) error) error
	// StartRefund records a refund if that much money is left; amount 0 is
	// replaced by everything that is left. If an earlier refund of that amount
	// (or, with amount 0, of any) has no known outcome yet, refund becomes that
	// one, so that it is continued instead of paid out a second time. If there
	// was nothing left for amount 0, the status is "refunded".
	StartRefund(ctx context.Context, refund *model.Refund) error
	// FinishRefund stores the outcome and updates the payment's status.
	FinishRefund(ctx context.Context, refund *model.Refund) error
	// SyncRefunds records what was refunded without this service, given the
	// total the provider has refunded so far.
	SyncRefunds(ctx context.Context, paymentID string, total int64) error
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
	ALTER TABLE payments ADD COLUMN IF NOT EXISTS announced_status VARCHAR(30) NOT NULL DEFAULT '';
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
		return nil, translate(err)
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
	return getPayment(ctx, r.db, where, arg)
}

func getPayment(ctx context.Context, db interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, where string, arg any) (*model.Payment, error) {
	p := &model.Payment{}
	err := db.QueryRowContext(ctx, `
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
		return nil, fmt.Errorf("query payment: %w", translate(err))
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

// Announce implements PaymentRepository.
func (r *PostgresPaymentRepository) Announce(ctx context.Context, id, status string, send func(*model.Payment) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	p, err := getPayment(ctx, tx, "WHERE id = $1 FOR UPDATE", id)
	if err != nil {
		return err
	}
	var announced string
	if err := tx.QueryRowContext(ctx, `SELECT announced_status FROM payments WHERE id = $1`, id).Scan(&announced); err != nil {
		return fmt.Errorf("query announced status: %w", err)
	}
	if p.Status != status || announced == status {
		return nil
	}
	if err := send(p); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE payments SET announced_status = $2 WHERE id = $1`, id, status); err != nil {
		return fmt.Errorf("store announced status: %w", err)
	}
	return tx.Commit()
}

// StartRefund implements PaymentRepository.
func (r *PostgresPaymentRepository) StartRefund(ctx context.Context, refund *model.Refund) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	paid, err := lockPayment(ctx, tx, refund.PaymentID)
	if err != nil {
		return err
	}

	err = tx.QueryRowContext(ctx, `
		SELECT id, amount, reason, created_at FROM refunds
		WHERE payment_id = $1 AND status = $2 AND (amount = $3 OR $3 = 0)
		ORDER BY created_at, id LIMIT 1`,
		refund.PaymentID, model.PaymentStatusPending, refund.Amount,
	).Scan(&refund.ID, &refund.Amount, &refund.Reason, &refund.CreatedAt)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("look for an open refund: %w", err)
	}

	given, err := sumRefunds(ctx, tx, refund.PaymentID, model.PaymentStatusPending, model.PaymentStatusSucceeded)
	if err != nil {
		return err
	}
	left := paid - given
	if refund.Amount == 0 {
		if left <= 0 {
			refund.Status = model.PaymentStatusRefunded
			return nil
		}
		refund.Amount = left
	}
	if refund.Amount <= 0 || refund.Amount > left {
		return fmt.Errorf("%w: only %d is left to refund", model.ErrInvalid, left)
	}
	if err := insertRefund(ctx, tx, refund); err != nil {
		return err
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
	if _, err := lockPayment(ctx, tx, refund.PaymentID); err != nil {
		return err
	}
	// Two requests may have continued the same refund. A success stays one.
	if _, err := tx.ExecContext(ctx, `
		UPDATE refunds SET status = $2, stripe_refund_id = $3
		WHERE id = $1 AND (status = $4 OR $2 = $5)`,
		refund.ID, refund.Status, refund.StripeRefundID,
		model.PaymentStatusPending, model.PaymentStatusSucceeded); err != nil {
		return err
	}
	if refund.Status == model.PaymentStatusSucceeded {
		if err := updateRefundedStatus(ctx, tx, refund.PaymentID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SyncRefunds implements PaymentRepository.
func (r *PostgresPaymentRepository) SyncRefunds(ctx context.Context, paymentID string, total int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	paid, err := lockPayment(ctx, tx, paymentID)
	if err != nil {
		return err
	}
	known, err := sumRefunds(ctx, tx, paymentID, model.PaymentStatusSucceeded)
	if err != nil {
		return err
	}
	unknown := min(total, paid) - known
	if unknown <= 0 {
		return nil // reported by the refund itself, or an old message
	}

	// First of all this is news about our own refunds whose answer was lost.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, amount FROM refunds WHERE payment_id = $1 AND status = $2 ORDER BY created_at, id`,
		paymentID, model.PaymentStatusPending)
	if err != nil {
		return fmt.Errorf("open refunds: %w", err)
	}
	defer rows.Close()
	var done []string
	for rows.Next() {
		var id string
		var amount int64
		if err := rows.Scan(&id, &amount); err != nil {
			return fmt.Errorf("open refunds: %w", err)
		}
		if amount <= unknown {
			unknown -= amount
			done = append(done, id)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("open refunds: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE refunds SET status = $2 WHERE id = ANY($1)`,
		pq.Array(done), model.PaymentStatusSucceeded); err != nil {
		return err
	}
	if unknown > 0 {
		if err := insertRefund(ctx, tx, &model.Refund{
			ID: uuid.NewString(), PaymentID: paymentID, Amount: unknown,
			Reason: "refunded at the payment provider", Status: model.PaymentStatusSucceeded,
		}); err != nil {
			return err
		}
	}
	// What is larger than the rest can no longer happen.
	if _, err := tx.ExecContext(ctx, `
		UPDATE refunds SET status = $2 WHERE payment_id = $1 AND status = $3 AND amount > $4 - (
			SELECT COALESCE(SUM(amount), 0) FROM refunds WHERE payment_id = $1 AND status = $5)`,
		paymentID, model.PaymentStatusFailed, model.PaymentStatusPending, paid, model.PaymentStatusSucceeded); err != nil {
		return err
	}
	if err := updateRefundedStatus(ctx, tx, paymentID); err != nil {
		return err
	}
	return tx.Commit()
}

// lockPayment makes everybody else who changes refunds of the payment wait, and
// returns the amount that was paid.
func lockPayment(ctx context.Context, tx *sql.Tx, id string) (paid int64, err error) {
	if err := tx.QueryRowContext(ctx, `SELECT amount FROM payments WHERE id = $1 FOR UPDATE`, id).Scan(&paid); err != nil {
		return 0, fmt.Errorf("lock payment: %w", err)
	}
	return paid, nil
}

func sumRefunds(ctx context.Context, tx *sql.Tx, paymentID string, status ...string) (sum int64, err error) {
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM refunds WHERE payment_id = $1 AND status = ANY($2)`,
		paymentID, pq.Array(status)).Scan(&sum); err != nil {
		return 0, fmt.Errorf("sum refunds: %w", err)
	}
	return sum, nil
}

func insertRefund(ctx context.Context, tx *sql.Tx, refund *model.Refund) error {
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO refunds (id, payment_id, amount, reason, status) VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at`,
		refund.ID, refund.PaymentID, refund.Amount, refund.Reason, refund.Status).Scan(&refund.CreatedAt); err != nil {
		return fmt.Errorf("store refund: %w", translate(err))
	}
	return nil
}

func updateRefundedStatus(ctx context.Context, tx *sql.Tx, paymentID string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE payments p SET updated_at = NOW(), status = CASE
			WHEN (SELECT SUM(amount) FROM refunds WHERE payment_id = p.id AND status = $2) >= p.amount THEN $3
			ELSE $4 END
		WHERE id = $1 AND status IN ($2, $4)`,
		paymentID, model.PaymentStatusSucceeded, model.PaymentStatusRefunded, model.PaymentStatusPartiallyRefunded)
	return err
}

// translate turns "this value cannot be stored" into an error the client can act
// on, such as a zero byte in a text. Class 22 of PostgreSQL means wrong data.
func translate(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code.Class() == "22" {
		return fmt.Errorf("%w: a value is too long, too large or contains invalid characters", model.ErrInvalid)
	}
	return err
}
