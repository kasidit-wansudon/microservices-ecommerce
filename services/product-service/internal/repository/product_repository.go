package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
)

// ProductRepository defines the interface for product data access.
type ProductRepository interface {
	Create(ctx context.Context, product *model.Product) error
	GetByID(ctx context.Context, id string) (*model.Product, error)
	// Update writes only the fields that are set and returns the product. So
	// nobody undoes a reservation or somebody else's edit made at the same time.
	Update(ctx context.Context, id string, changes model.UpdateProductRequest) (*model.Product, error)
	Delete(ctx context.Context, id string) error
	List(ctx context.Context, params model.ListParams) (*model.ListResult, error)
	Search(ctx context.Context, query string, params model.ListParams) (*model.ListResult, error)
	CreateCategory(ctx context.Context, category *model.Category) error
	ListCategories(ctx context.Context) ([]model.Category, error)
	Reserve(ctx context.Context, orderID string, items []model.InventoryItem) error
	Release(ctx context.Context, orderID string) error
	GetStock(ctx context.Context, id string) (int, error)
}

// PostgresProductRepository is a PostgreSQL implementation of ProductRepository.
type PostgresProductRepository struct {
	db *sql.DB
}

// NewPostgresProductRepository creates a new PostgresProductRepository and initializes the tables.
func NewPostgresProductRepository(db *sql.DB) (*PostgresProductRepository, error) {
	repo := &PostgresProductRepository{db: db}
	if err := repo.initTables(); err != nil {
		return nil, fmt.Errorf("failed to initialize tables: %w", err)
	}
	return repo, nil
}

func (r *PostgresProductRepository) initTables() error {
	categoriesTable := `
	CREATE TABLE IF NOT EXISTS categories (
		id VARCHAR(36) PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		description TEXT DEFAULT '',
		parent_id VARCHAR(36) REFERENCES categories(id),
		created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
		updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);`

	productsTable := `
	CREATE TABLE IF NOT EXISTS products (
		id VARCHAR(36) PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		description TEXT DEFAULT '',
		price DECIMAL(10,2) NOT NULL DEFAULT 0,
		category_id VARCHAR(36) REFERENCES categories(id),
		stock INTEGER NOT NULL DEFAULT 0,
		sku VARCHAR(100) UNIQUE NOT NULL,
		images JSONB DEFAULT '[]',
		attributes JSONB DEFAULT '{}',
		active BOOLEAN DEFAULT true,
		created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
		updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);`

	// One row per order and product. It makes reserving and releasing safe to
	// repeat, which the order saga relies on after a timeout.
	reservationsTable := `
	CREATE TABLE IF NOT EXISTS inventory_reservations (
		order_id   VARCHAR(36) NOT NULL,
		product_id VARCHAR(36) NOT NULL,
		quantity   INTEGER NOT NULL CHECK (quantity > 0),
		released   BOOLEAN NOT NULL DEFAULT false,
		created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		PRIMARY KEY (order_id, product_id)
	);`

	indexCategory := `CREATE INDEX IF NOT EXISTS idx_products_category_id ON products(category_id);`
	indexActive := `CREATE INDEX IF NOT EXISTS idx_products_active ON products(active);`

	for _, stmt := range []string{categoriesTable, productsTable, reservationsTable, indexCategory, indexActive} {
		if _, err := r.db.Exec(stmt); err != nil {
			return fmt.Errorf("failed to execute statement: %w", err)
		}
	}
	return nil
}

// Create inserts a new product into the database.
func (r *PostgresProductRepository) Create(ctx context.Context, product *model.Product) error {
	if product.ID == "" {
		product.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	product.CreatedAt = now
	product.UpdatedAt = now

	query := `
		INSERT INTO products (id, name, description, price, category_id, stock, sku, images, attributes, active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	_, err := r.db.ExecContext(ctx, query,
		product.ID,
		product.Name,
		product.Description,
		product.Price,
		nullableString(product.CategoryID),
		product.Stock,
		product.SKU,
		product.Images,
		product.Attributes,
		product.Active,
		product.CreatedAt,
		product.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create product: %w", translate(err))
	}
	return nil
}

// GetByID retrieves a product by its ID.
func (r *PostgresProductRepository) GetByID(ctx context.Context, id string) (*model.Product, error) {
	product, err := scanProduct(r.db.QueryRowContext(ctx, `
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products WHERE id = $1`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get product: %w", translate(err))
	}
	return product, nil
}

// Update modifies an existing product.
func (r *PostgresProductRepository) Update(ctx context.Context, id string, changes model.UpdateProductRequest) (*model.Product, error) {
	// nil keeps the column; an empty category clears it.
	var images, attributes any
	if changes.Images != nil {
		images = model.StringSlice(changes.Images)
	}
	if changes.Attributes != nil {
		attributes = model.JSONMap(changes.Attributes)
	}
	product, err := scanProduct(r.db.QueryRowContext(ctx, `
		UPDATE products SET
			name = COALESCE($2, name),
			description = COALESCE($3, description),
			price = COALESCE($4, price),
			category_id = NULLIF(COALESCE($5, category_id), ''),
			stock = COALESCE($6, stock),
			sku = COALESCE($7, sku),
			images = COALESCE($8, images),
			attributes = COALESCE($9, attributes),
			active = COALESCE($10, active),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at`,
		id, changes.Name, changes.Description, changes.Price, changes.CategoryID, changes.Stock, changes.SKU,
		images, attributes, changes.Active))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("product %w", model.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to update product: %w", translate(err))
	}
	return product, nil
}

// Delete removes a product by ID.
func (r *PostgresProductRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM products WHERE id = $1`
	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete product: %w", translate(err))
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("product %w", model.ErrNotFound)
	}
	return nil
}

// List returns a paginated list of products.
func (r *PostgresProductRepository) List(ctx context.Context, params model.ListParams) (*model.ListResult, error) {
	if params.Page <= 0 {
		params.Page = 1
	}
	if params.PageSize <= 0 {
		params.PageSize = 20
	}

	// Count total
	var total int
	countQuery := `SELECT COUNT(*) FROM products WHERE active`
	if err := r.db.QueryRowContext(ctx, countQuery).Scan(&total); err != nil {
		return nil, fmt.Errorf("failed to count products: %w", translate(err))
	}

	// Build order clause
	orderClause := buildOrderClause(params.Sort, params.Order)

	offset := (params.Page - 1) * params.PageSize
	query := fmt.Sprintf(`
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products
		WHERE active
		%s
		LIMIT $1 OFFSET $2`, orderClause)

	rows, err := r.db.QueryContext(ctx, query, params.PageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list products: %w", translate(err))
	}
	defer rows.Close()

	products, err := scanProducts(rows)
	if err != nil {
		return nil, err
	}

	totalPages := total / params.PageSize
	if total%params.PageSize != 0 {
		totalPages++
	}

	return &model.ListResult{
		Products:   products,
		Total:      total,
		Page:       params.Page,
		PageSize:   params.PageSize,
		TotalPages: totalPages,
	}, nil
}

// Search searches for products matching the query string.
func (r *PostgresProductRepository) Search(ctx context.Context, query string, params model.ListParams) (*model.ListResult, error) {
	if params.Page <= 0 {
		params.Page = 1
	}
	if params.PageSize <= 0 {
		params.PageSize = 20
	}

	searchPattern := "%" + likeEscaper.Replace(query) + "%"

	// Count total matching
	var total int
	countQuery := `SELECT COUNT(*) FROM products WHERE active AND (name ILIKE $1 OR description ILIKE $1 OR sku ILIKE $1)`
	if err := r.db.QueryRowContext(ctx, countQuery, searchPattern).Scan(&total); err != nil {
		return nil, fmt.Errorf("failed to count search results: %w", translate(err))
	}

	orderClause := buildOrderClause(params.Sort, params.Order)
	offset := (params.Page - 1) * params.PageSize

	searchQuery := fmt.Sprintf(`
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products
		WHERE active AND (name ILIKE $1 OR description ILIKE $1 OR sku ILIKE $1)
		%s
		LIMIT $2 OFFSET $3`, orderClause)

	rows, err := r.db.QueryContext(ctx, searchQuery, searchPattern, params.PageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to search products: %w", translate(err))
	}
	defer rows.Close()

	products, err := scanProducts(rows)
	if err != nil {
		return nil, err
	}

	totalPages := total / params.PageSize
	if total%params.PageSize != 0 {
		totalPages++
	}

	return &model.ListResult{
		Products:   products,
		Total:      total,
		Page:       params.Page,
		PageSize:   params.PageSize,
		TotalPages: totalPages,
	}, nil
}

// CreateCategory inserts a new category into the database.
func (r *PostgresProductRepository) CreateCategory(ctx context.Context, category *model.Category) error {
	if category.ID == "" {
		category.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	category.CreatedAt = now
	category.UpdatedAt = now

	query := `
		INSERT INTO categories (id, name, description, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`

	var parentID interface{}
	if category.ParentID != nil && *category.ParentID != "" {
		parentID = *category.ParentID
	}

	_, err := r.db.ExecContext(ctx, query,
		category.ID,
		category.Name,
		category.Description,
		parentID,
		category.CreatedAt,
		category.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create category: %w", translate(err))
	}
	return nil
}

// ListCategories returns all categories.
func (r *PostgresProductRepository) ListCategories(ctx context.Context) ([]model.Category, error) {
	query := `SELECT id, name, description, parent_id, created_at, updated_at FROM categories ORDER BY name`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list categories: %w", err)
	}
	defer rows.Close()

	categories := []model.Category{}
	for rows.Next() {
		var cat model.Category
		if err := rows.Scan(&cat.ID, &cat.Name, &cat.Description, &cat.ParentID, &cat.CreatedAt, &cat.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan category: %w", err)
		}
		categories = append(categories, cat)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating categories: %w", err)
	}
	return categories, nil
}

// Reserve takes the items out of stock in one transaction. If one of them is
// short, nothing changes.
func (r *PostgresProductRepository) Reserve(ctx context.Context, orderID string, items []model.InventoryItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	for _, it := range items {
		inserted, err := tx.ExecContext(ctx, `
			INSERT INTO inventory_reservations (order_id, product_id, quantity)
			VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, orderID, it.ProductID, it.Quantity)
		if err != nil {
			return fmt.Errorf("record reservation: %w", translate(err))
		}
		if n, err := inserted.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			continue // reserved by an earlier call for the same order
		}

		updated, err := tx.ExecContext(ctx, `
			UPDATE products SET stock = stock - $2, updated_at = NOW()
			WHERE id = $1 AND active AND stock >= $2`, it.ProductID, it.Quantity)
		if err != nil {
			return fmt.Errorf("update stock: %w", err)
		}
		if n, err := updated.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return fmt.Errorf("product %s: %w", it.ProductID, model.ErrInsufficientStock)
		}
	}
	return tx.Commit()
}

// Release puts the reserved items of an order back, once.
func (r *PostgresProductRepository) Release(ctx context.Context, orderID string) error {
	_, err := r.db.ExecContext(ctx, `
		WITH freed AS (
			UPDATE inventory_reservations SET released = true
			WHERE order_id = $1 AND NOT released
			RETURNING product_id, quantity
		)
		UPDATE products p SET stock = p.stock + freed.quantity, updated_at = NOW()
		FROM freed WHERE p.id = freed.product_id`, orderID)
	if err != nil {
		return fmt.Errorf("release stock: %w", translate(err))
	}
	return nil
}

// GetStock returns the current stock for a product.
func (r *PostgresProductRepository) GetStock(ctx context.Context, id string) (int, error) {
	var stock int
	query := `SELECT stock FROM products WHERE id = $1`
	err := r.db.QueryRowContext(ctx, query, id).Scan(&stock)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("product %w", model.ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get stock: %w", translate(err))
	}
	return stock, nil
}

// Helper functions

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// translate turns constraint violations into errors the client can act on.
func translate(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code.Name() {
		case "unique_violation":
			return fmt.Errorf("SKU %w", model.ErrConflict)
		case "foreign_key_violation":
			return fmt.Errorf("%w: unknown category", model.ErrInvalid)
		}
		if pqErr.Code.Class() == "22" { // wrong data, such as a zero byte in a text
			return fmt.Errorf("%w: a value is too long, too large or contains invalid characters", model.ErrInvalid)
		}
	}
	return err
}

func nullableString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func buildOrderClause(sort, order string) string {
	allowedSorts := map[string]bool{
		"name": true, "price": true, "created_at": true, "updated_at": true, "stock": true,
	}
	sortCol := "created_at"
	if allowedSorts[strings.ToLower(sort)] {
		sortCol = strings.ToLower(sort)
	}
	orderDir := "DESC"
	if strings.ToUpper(order) == "ASC" {
		orderDir = "ASC"
	}
	return fmt.Sprintf("ORDER BY %s %s, id", sortCol, orderDir)
}

func scanProduct(row interface{ Scan(dest ...any) error }) (*model.Product, error) {
	p := &model.Product{}
	return p, row.Scan(
		&p.ID, &p.Name, &p.Description, &p.Price,
		&p.CategoryID, &p.Stock, &p.SKU, &p.Images,
		&p.Attributes, &p.Active, &p.CreatedAt, &p.UpdatedAt,
	)
}

func scanProducts(rows *sql.Rows) ([]model.Product, error) {
	products := []model.Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan product: %w", err)
		}
		products = append(products, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating products: %w", translate(err))
	}
	return products, nil
}
