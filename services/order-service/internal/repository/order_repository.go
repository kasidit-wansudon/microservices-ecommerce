package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
)

// OrderRepository defines the interface for order persistence.
type OrderRepository interface {
	Create(ctx context.Context, order *model.Order) error
	GetByID(ctx context.Context, id string) (*model.Order, error)
	Update(ctx context.Context, order *model.Order) error
	ListByUserID(ctx context.Context, userID string) ([]*model.Order, error)
	// Transition changes the status if the current one is in from, and reports
	// whether it did. A non-empty paymentID is stored as well.
	Transition(ctx context.Context, id, to, paymentID string, from ...string) (bool, error)
}

// PostgresOrderRepository implements OrderRepository with PostgreSQL.
type PostgresOrderRepository struct {
	db *sql.DB
}

// NewPostgresOrderRepository creates a new PostgreSQL-backed repository and
// ensures the required tables exist.
func NewPostgresOrderRepository(db *sql.DB) (*PostgresOrderRepository, error) {
	repo := &PostgresOrderRepository{db: db}
	if err := repo.migrate(); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}
	return repo, nil
}

func (r *PostgresOrderRepository) migrate() error {
	query := `
	CREATE TABLE IF NOT EXISTS orders (
		id              VARCHAR(36) PRIMARY KEY,
		user_id         VARCHAR(36) NOT NULL,
		total_amount    DECIMAL(12,2) NOT NULL DEFAULT 0,
		shipping_cost   DECIMAL(12,2) NOT NULL DEFAULT 0,
		tax             DECIMAL(12,2) NOT NULL DEFAULT 0,
		status          VARCHAR(32)  NOT NULL DEFAULT 'pending',
		payment_id      VARCHAR(36),
		shipping_address JSONB NOT NULL DEFAULT '{}',
		created_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		updated_at      TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS order_items (
		id           SERIAL PRIMARY KEY,
		order_id     VARCHAR(36) NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		product_id   VARCHAR(36) NOT NULL,
		product_name VARCHAR(255) NOT NULL,
		quantity     INT NOT NULL DEFAULT 1,
		unit_price   DECIMAL(12,2) NOT NULL DEFAULT 0,
		total_price  DECIMAL(12,2) NOT NULL DEFAULT 0
	);

	ALTER TABLE orders ADD COLUMN IF NOT EXISTS customer_name VARCHAR(255) NOT NULL DEFAULT '';
	ALTER TABLE orders ADD COLUMN IF NOT EXISTS customer_email VARCHAR(255) NOT NULL DEFAULT '';

	CREATE INDEX IF NOT EXISTS idx_orders_user_id ON orders(user_id);
	CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);
	CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items(order_id);
	`
	_, err := r.db.Exec(query)
	return err
}

// Create inserts a new order and its items into the database inside a transaction.
func (r *PostgresOrderRepository) Create(ctx context.Context, order *model.Order) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	addressJSON, err := json.Marshal(order.ShippingAddress)
	if err != nil {
		return fmt.Errorf("marshal shipping address: %w", err)
	}

	orderQuery := `
		INSERT INTO orders (id, user_id, total_amount, shipping_cost, tax, status, payment_id, shipping_address, created_at, updated_at, customer_name, customer_email)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	_, err = tx.ExecContext(ctx, orderQuery,
		order.ID, order.UserID, order.TotalAmount, order.ShippingCost, order.Tax,
		order.Status, order.PaymentID, addressJSON, order.CreatedAt, order.UpdatedAt,
		order.CustomerName, order.CustomerEmail,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", translate(err))
	}

	itemQuery := `
		INSERT INTO order_items (order_id, product_id, product_name, quantity, unit_price, total_price)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	for _, item := range order.Items {
		_, err = tx.ExecContext(ctx, itemQuery,
			order.ID, item.ProductID, item.ProductName, item.Quantity, item.UnitPrice, item.TotalPrice,
		)
		if err != nil {
			return fmt.Errorf("insert order item: %w", translate(err))
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// GetByID retrieves an order and its items by ID.
func (r *PostgresOrderRepository) GetByID(ctx context.Context, id string) (*model.Order, error) {
	order := &model.Order{}
	var addressJSON []byte

	orderQuery := `
		SELECT id, user_id, total_amount, shipping_cost, tax, status,
		       COALESCE(payment_id, ''), shipping_address, created_at, updated_at, customer_name, customer_email
		FROM orders WHERE id = $1
	`
	err := r.db.QueryRowContext(ctx, orderQuery, id).Scan(
		&order.ID, &order.UserID, &order.TotalAmount, &order.ShippingCost, &order.Tax,
		&order.Status, &order.PaymentID, &addressJSON, &order.CreatedAt, &order.UpdatedAt,
		&order.CustomerName, &order.CustomerEmail,
	)
	if err == sql.ErrNoRows {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query order: %w", translate(err))
	}

	if err := json.Unmarshal(addressJSON, &order.ShippingAddress); err != nil {
		return nil, fmt.Errorf("unmarshal shipping address: %w", err)
	}

	items, err := r.getOrderItems(ctx, id)
	if err != nil {
		return nil, err
	}
	order.Items = items[id]

	return order, nil
}

// Update replaces the full order record (excluding items).
func (r *PostgresOrderRepository) Update(ctx context.Context, order *model.Order) error {
	addressJSON, err := json.Marshal(order.ShippingAddress)
	if err != nil {
		return fmt.Errorf("marshal shipping address: %w", err)
	}

	order.UpdatedAt = time.Now()

	query := `
		UPDATE orders SET
			total_amount = $1, shipping_cost = $2, tax = $3, status = $4,
			payment_id = $5, shipping_address = $6, updated_at = $7
		WHERE id = $8
	`
	result, err := r.db.ExecContext(ctx, query,
		order.TotalAmount, order.ShippingCost, order.Tax, order.Status,
		order.PaymentID, addressJSON, order.UpdatedAt, order.ID,
	)
	if err != nil {
		return fmt.Errorf("update order: %w", translate(err))
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if rows == 0 {
		return model.ErrNotFound
	}
	return nil
}

// ListByUserID returns all orders for a given user.
func (r *PostgresOrderRepository) ListByUserID(ctx context.Context, userID string) ([]*model.Order, error) {
	query := `
		SELECT id, user_id, total_amount, shipping_cost, tax, status,
		       COALESCE(payment_id, ''), shipping_address, created_at, updated_at, customer_name, customer_email
		FROM orders WHERE user_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query orders: %w", translate(err))
	}
	defer rows.Close()

	orders := []*model.Order{}
	var ids []string
	for rows.Next() {
		order := &model.Order{}
		var addressJSON []byte
		if err := rows.Scan(
			&order.ID, &order.UserID, &order.TotalAmount, &order.ShippingCost, &order.Tax,
			&order.Status, &order.PaymentID, &addressJSON, &order.CreatedAt, &order.UpdatedAt,
			&order.CustomerName, &order.CustomerEmail,
		); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}

		if err := json.Unmarshal(addressJSON, &order.ShippingAddress); err != nil {
			return nil, fmt.Errorf("unmarshal shipping address: %w", err)
		}

		orders = append(orders, order)
		ids = append(ids, order.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}
	// Give the connection back before asking for the items. A request that keeps
	// one while it waits for a second can block the whole pool.
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close orders: %w", err)
	}

	items, err := r.getOrderItems(ctx, ids...)
	if err != nil {
		return nil, err
	}
	for _, order := range orders {
		order.Items = items[order.ID]
	}
	return orders, nil
}

// Transition implements OrderRepository.
func (r *PostgresOrderRepository) Transition(ctx context.Context, id, to, paymentID string, from ...string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE orders
		SET status = $2, updated_at = NOW(),
		    payment_id = CASE WHEN $3 = '' THEN payment_id ELSE $3 END
		WHERE id = $1 AND status = ANY($4)`, id, to, paymentID, pq.Array(from))
	if err != nil {
		return false, fmt.Errorf("update status: %w", translate(err))
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

// getOrderItems returns the items of the given orders by order ID.
func (r *PostgresOrderRepository) getOrderItems(ctx context.Context, orderIDs ...string) (map[string][]model.OrderItem, error) {
	query := `
		SELECT order_id, product_id, product_name, quantity, unit_price, total_price
		FROM order_items WHERE order_id = ANY($1) ORDER BY id
	`
	rows, err := r.db.QueryContext(ctx, query, pq.Array(orderIDs))
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", translate(err))
	}
	defer rows.Close()

	items := map[string][]model.OrderItem{}
	for rows.Next() {
		var orderID string
		var item model.OrderItem
		if err := rows.Scan(
			&orderID, &item.ProductID, &item.ProductName, &item.Quantity, &item.UnitPrice, &item.TotalPrice,
		); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items[orderID] = append(items[orderID], item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("items iteration: %w", err)
	}
	return items, nil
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
