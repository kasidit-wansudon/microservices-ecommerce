package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// StringSlice is a custom type for storing []string as JSON in PostgreSQL.
type StringSlice []string

// Scan implements the sql.Scanner interface.
func (s *StringSlice) Scan(value interface{}) error {
	if value == nil {
		*s = StringSlice{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("failed to scan StringSlice: not []byte")
	}
	return json.Unmarshal(bytes, s)
}

// Value implements the driver.Valuer interface.
func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	bytes, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(bytes), nil
}

// JSONMap is a custom type for storing map[string]interface{} as JSON in PostgreSQL.
type JSONMap map[string]interface{}

// Scan implements the sql.Scanner interface.
func (m *JSONMap) Scan(value interface{}) error {
	if value == nil {
		*m = JSONMap{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("failed to scan JSONMap: not []byte")
	}
	return json.Unmarshal(bytes, m)
}

// Value implements the driver.Valuer interface.
func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	bytes, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(bytes), nil
}

// Product represents a product in the catalog.
type Product struct {
	ID          string      `json:"id" db:"id"`
	Name        string      `json:"name" db:"name"`
	Description string      `json:"description" db:"description"`
	Price       float64     `json:"price" db:"price"`
	CategoryID  string      `json:"category_id" db:"category_id"`
	Stock       int         `json:"stock" db:"stock"`
	SKU         string      `json:"sku" db:"sku"`
	Images      StringSlice `json:"images" db:"images"`
	Attributes  JSONMap     `json:"attributes" db:"attributes"`
	Active      bool        `json:"active" db:"active"`
	CreatedAt   time.Time   `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at" db:"updated_at"`
}

// Category represents a product category.
type Category struct {
	ID          string    `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	ParentID    *string   `json:"parent_id,omitempty" db:"parent_id"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

// CreateProductRequest represents the request body for creating a product.
type CreateProductRequest struct {
	Name        string                 `json:"name" binding:"required"`
	Description string                 `json:"description"`
	Price       float64                `json:"price" binding:"required,gt=0"`
	CategoryID  string                 `json:"category_id"`
	Stock       int                    `json:"stock" binding:"gte=0"`
	SKU         string                 `json:"sku" binding:"required"`
	Images      []string               `json:"images"`
	Attributes  map[string]interface{} `json:"attributes"`
	Active      *bool                  `json:"active"`
}

// UpdateProductRequest represents the request body for updating a product.
type UpdateProductRequest struct {
	Name        *string                `json:"name"`
	Description *string                `json:"description"`
	Price       *float64               `json:"price"`
	CategoryID  *string                `json:"category_id"`
	Stock       *int                   `json:"stock"`
	SKU         *string                `json:"sku"`
	Images      []string               `json:"images"`
	Attributes  map[string]interface{} `json:"attributes"`
	Active      *bool                  `json:"active"`
}

// CreateCategoryRequest represents the request body for creating a category.
type CreateCategoryRequest struct {
	Name        string  `json:"name" binding:"required"`
	Description string  `json:"description"`
	ParentID    *string `json:"parent_id"`
}

// ListParams holds pagination parameters.
type ListParams struct {
	Page     int    `form:"page" binding:"gte=0,lte=1000000"`
	PageSize int    `form:"page_size" binding:"gte=0,lte=100"`
	Sort     string `form:"sort"`
	Order    string `form:"order"`
}

// ListResult holds a paginated list result.
type ListResult struct {
	Products   []Product `json:"products"`
	Total      int       `json:"total"`
	Page       int       `json:"page"`
	PageSize   int       `json:"page_size"`
	TotalPages int       `json:"total_pages"`
}
