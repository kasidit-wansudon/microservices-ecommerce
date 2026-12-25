package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/repository"
)

// ProductService provides business logic for product operations.
type ProductService struct {
	repo repository.ProductRepository
}

// NewProductService creates a new ProductService.
func NewProductService(repo repository.ProductRepository) *ProductService {
	return &ProductService{repo: repo}
}

// CreateProduct validates and creates a new product.
func (s *ProductService) CreateProduct(ctx context.Context, req model.CreateProductRequest) (*model.Product, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("%w: product name is required", model.ErrInvalid)
	}
	if req.Price <= 0 {
		return nil, fmt.Errorf("%w: product price must be greater than zero", model.ErrInvalid)
	}
	if req.SKU == "" {
		return nil, fmt.Errorf("%w: product SKU is required", model.ErrInvalid)
	}

	active := true
	if req.Active != nil {
		active = *req.Active
	}

	product := &model.Product{
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		CategoryID:  req.CategoryID,
		Stock:       req.Stock,
		SKU:         req.SKU,
		Images:      model.StringSlice(req.Images),
		Attributes:  model.JSONMap(req.Attributes),
		Active:      active,
	}

	if err := s.repo.Create(ctx, product); err != nil {
		return nil, fmt.Errorf("failed to create product: %w", err)
	}
	return product, nil
}

// GetProduct retrieves a product by ID.
func (s *ProductService) GetProduct(ctx context.Context, id string) (*model.Product, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: product ID is required", model.ErrInvalid)
	}

	product, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get product: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %w", model.ErrNotFound)
	}
	return product, nil
}

// UpdateProduct updates an existing product with the provided fields.
func (s *ProductService) UpdateProduct(ctx context.Context, id string, req model.UpdateProductRequest) (*model.Product, error) {
	if id == "" {
		return nil, fmt.Errorf("%w: product ID is required", model.ErrInvalid)
	}

	product, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get product: %w", err)
	}
	if product == nil {
		return nil, fmt.Errorf("product %w", model.ErrNotFound)
	}

	// Apply partial updates
	if req.Name != nil {
		product.Name = *req.Name
	}
	if req.Description != nil {
		product.Description = *req.Description
	}
	if req.Price != nil {
		if *req.Price <= 0 {
			return nil, fmt.Errorf("%w: product price must be greater than zero", model.ErrInvalid)
		}
		product.Price = *req.Price
	}
	if req.CategoryID != nil {
		product.CategoryID = *req.CategoryID
	}
	if req.Stock != nil {
		if *req.Stock < 0 {
			return nil, fmt.Errorf("%w: stock cannot be negative", model.ErrInvalid)
		}
		product.Stock = *req.Stock
	}
	if req.SKU != nil {
		product.SKU = *req.SKU
	}
	if req.Images != nil {
		product.Images = model.StringSlice(req.Images)
	}
	if req.Attributes != nil {
		product.Attributes = model.JSONMap(req.Attributes)
	}
	if req.Active != nil {
		product.Active = *req.Active
	}

	if err := s.repo.Update(ctx, product, req.Stock != nil); err != nil {
		return nil, fmt.Errorf("failed to update product: %w", err)
	}
	return product, nil
}

// DeleteProduct removes a product by ID.
func (s *ProductService) DeleteProduct(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("%w: product ID is required", model.ErrInvalid)
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("failed to delete product: %w", err)
	}
	return nil
}

// ListProducts returns a paginated list of products.
func (s *ProductService) ListProducts(ctx context.Context, params model.ListParams) (*model.ListResult, error) {
	result, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("failed to list products: %w", err)
	}
	return result, nil
}

// SearchProducts searches for products matching the query.
func (s *ProductService) SearchProducts(ctx context.Context, query string, params model.ListParams) (*model.ListResult, error) {
	if query == "" {
		return s.ListProducts(ctx, params)
	}
	result, err := s.repo.Search(ctx, query, params)
	if err != nil {
		return nil, fmt.Errorf("failed to search products: %w", err)
	}
	return result, nil
}

// CheckInventory checks the available stock for a product.
func (s *ProductService) CheckInventory(ctx context.Context, productID string) (int, error) {
	if productID == "" {
		return 0, fmt.Errorf("%w: product ID is required", model.ErrInvalid)
	}
	stock, err := s.repo.GetStock(ctx, productID)
	if err != nil {
		return 0, fmt.Errorf("failed to check inventory: %w", err)
	}
	return stock, nil
}

// ReserveInventory takes all items of an order out of stock, or none of them.
// Repeating the call for the same order has no further effect.
func (s *ProductService) ReserveInventory(ctx context.Context, orderID string, items []model.InventoryItem) error {
	if orderID == "" || len(items) == 0 {
		return fmt.Errorf("%w: order ID and items are required", model.ErrInvalid)
	}

	// Merge repeated products, so that each row is locked and checked once.
	total := make(map[string]int, len(items))
	for _, it := range items {
		if it.ProductID == "" || it.Quantity <= 0 {
			return fmt.Errorf("%w: every item needs a product ID and a positive quantity", model.ErrInvalid)
		}
		total[it.ProductID] += it.Quantity
	}
	merged := make([]model.InventoryItem, 0, len(total))
	for id, q := range total {
		merged = append(merged, model.InventoryItem{ProductID: id, Quantity: q})
	}
	// A fixed order keeps two concurrent orders from deadlocking.
	sort.Slice(merged, func(i, j int) bool { return merged[i].ProductID < merged[j].ProductID })

	if err := s.repo.Reserve(ctx, orderID, merged); err != nil {
		return fmt.Errorf("failed to reserve inventory: %w", err)
	}
	return nil
}

// ReleaseInventory puts everything an order reserved back into stock.
func (s *ProductService) ReleaseInventory(ctx context.Context, orderID string) error {
	if orderID == "" {
		return fmt.Errorf("%w: order ID is required", model.ErrInvalid)
	}
	if err := s.repo.Release(ctx, orderID); err != nil {
		return fmt.Errorf("failed to release inventory: %w", err)
	}
	return nil
}

// CreateCategory creates a new product category.
func (s *ProductService) CreateCategory(ctx context.Context, req model.CreateCategoryRequest) (*model.Category, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("%w: category name is required", model.ErrInvalid)
	}

	category := &model.Category{
		Name:        req.Name,
		Description: req.Description,
		ParentID:    req.ParentID,
	}

	if err := s.repo.CreateCategory(ctx, category); err != nil {
		return nil, fmt.Errorf("failed to create category: %w", err)
	}
	return category, nil
}

// ListCategories returns all categories.
func (s *ProductService) ListCategories(ctx context.Context) ([]model.Category, error) {
	categories, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list categories: %w", err)
	}
	return categories, nil
}
