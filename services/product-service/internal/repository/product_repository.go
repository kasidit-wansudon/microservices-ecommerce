package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
)

// ProductRepository defines the interface for product data access.
type ProductRepository interface {
	Create(ctx context.Context, product *model.Product) error
	GetByID(ctx context.Context, id string) (*model.Product, error)
	Update(ctx context.Context, product *model.Product) error
	Delete(ctx context.Context, id string) error
	List(ctx context.Context, params model.ListParams) (*model.ListResult, error)
	Search(ctx context.Context, query string, params model.ListParams) (*model.ListResult, error)
	CreateCategory(ctx context.Context, category *model.Category) error
	ListCategories(ctx context.Context) ([]model.Category, error)
	UpdateStock(ctx context.Context, id string, quantity int) error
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

	indexSKU := `CREATE INDEX IF NOT EXISTS idx_products_sku ON products(sku);`
	indexCategory := `CREATE INDEX IF NOT EXISTS idx_products_category_id ON products(category_id);`
	indexActive := `CREATE INDEX IF NOT EXISTS idx_products_active ON products(active);`

	for _, stmt := range []string{categoriesTable, productsTable, indexSKU, indexCategory, indexActive} {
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
		return fmt.Errorf("failed to create product: %w", err)
	}
	return nil
}

// GetByID retrieves a product by its ID.
func (r *PostgresProductRepository) GetByID(ctx context.Context, id string) (*model.Product, error) {
	query := `
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products WHERE id = $1`

	product := &model.Product{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&product.ID,
		&product.Name,
		&product.Description,
		&product.Price,
		&product.CategoryID,
		&product.Stock,
		&product.SKU,
		&product.Images,
		&product.Attributes,
		&product.Active,
		&product.CreatedAt,
		&product.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get product: %w", err)
	}
	return product, nil
}

// Update modifies an existing product.
func (r *PostgresProductRepository) Update(ctx context.Context, product *model.Product) error {
	product.UpdatedAt = time.Now().UTC()

	query := `
		UPDATE products
		SET name = $2, description = $3, price = $4, category_id = $5, stock = $6,
		    sku = $7, images = $8, attributes = $9, active = $10, updated_at = $11
		WHERE id = $1`

	result, err := r.db.ExecContext(ctx, query,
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
		product.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update product: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("product not found")
	}
	return nil
}

// Delete removes a product by ID.
func (r *PostgresProductRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM products WHERE id = $1`
	result, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete product: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("product not found")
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
	countQuery := `SELECT COUNT(*) FROM products`
	if err := r.db.QueryRowContext(ctx, countQuery).Scan(&total); err != nil {
		return nil, fmt.Errorf("failed to count products: %w", err)
	}

	// Build order clause
	orderClause := buildOrderClause(params.Sort, params.Order)

	offset := (params.Page - 1) * params.PageSize
	query := fmt.Sprintf(`
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products
		%s
		LIMIT $1 OFFSET $2`, orderClause)

	rows, err := r.db.QueryContext(ctx, query, params.PageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list products: %w", err)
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

	searchPattern := "%" + query + "%"

	// Count total matching
	var total int
	countQuery := `SELECT COUNT(*) FROM products WHERE name ILIKE $1 OR description ILIKE $1 OR sku ILIKE $1`
	if err := r.db.QueryRowContext(ctx, countQuery, searchPattern).Scan(&total); err != nil {
		return nil, fmt.Errorf("failed to count search results: %w", err)
	}

	orderClause := buildOrderClause(params.Sort, params.Order)
	offset := (params.Page - 1) * params.PageSize

	searchQuery := fmt.Sprintf(`
		SELECT id, name, description, price, COALESCE(category_id, ''), stock, sku, images, attributes, active, created_at, updated_at
		FROM products
		WHERE name ILIKE $1 OR description ILIKE $1 OR sku ILIKE $1
		%s
		LIMIT $2 OFFSET $3`, orderClause)

	rows, err := r.db.QueryContext(ctx, searchQuery, searchPattern, params.PageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to search products: %w", err)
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
		return fmt.Errorf("failed to create category: %w", err)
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

	var categories []model.Category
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

// UpdateStock atomically updates the stock for a product.
func (r *PostgresProductRepository) UpdateStock(ctx context.Context, id string, quantity int) error {
	query := `UPDATE products SET stock = stock + $2, updated_at = NOW() WHERE id = $1 AND stock + $2 >= 0`
	result, err := r.db.ExecContext(ctx, query, id, quantity)
	if err != nil {
		return fmt.Errorf("failed to update stock: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("product not found or insufficient stock")
	}
	return nil
}

// GetStock returns the current stock for a product.
func (r *PostgresProductRepository) GetStock(ctx context.Context, id string) (int, error) {
	var stock int
	query := `SELECT stock FROM products WHERE id = $1`
	err := r.db.QueryRowContext(ctx, query, id).Scan(&stock)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("product not found")
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get stock: %w", err)
	}
	return stock, nil
}

// Helper functions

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
	return fmt.Sprintf("ORDER BY %s %s", sortCol, orderDir)
}

func scanProducts(rows *sql.Rows) ([]model.Product, error) {
	var products []model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(
			&p.ID, &p.Name, &p.Description, &p.Price,
			&p.CategoryID, &p.Stock, &p.SKU, &p.Images,
			&p.Attributes, &p.Active, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan product: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating products: %w", err)
	}
	return products, nil
}
