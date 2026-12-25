package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/product-service/internal/model"
)

// newTestRepo needs a throwaway PostgreSQL database in TEST_DATABASE_URL.
func newTestRepo(t *testing.T) *PostgresProductRepository {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo, err := NewPostgresProductRepository(db)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func addProduct(t *testing.T, repo *PostgresProductRepository, name string, stock int) *model.Product {
	t.Helper()
	p := &model.Product{Name: name, Price: 10, Stock: stock, SKU: uuid.NewString(), Active: true}
	if err := repo.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

func stockOf(t *testing.T, repo *PostgresProductRepository, id string) int {
	t.Helper()
	n, err := repo.GetStock(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReserveIsAllOrNothingAndRepeatable(t *testing.T) {
	repo, ctx := newTestRepo(t), context.Background()
	plenty, scarce := addProduct(t, repo, "plenty", 10), addProduct(t, repo, "scarce", 1)

	failing := uuid.NewString()
	err := repo.Reserve(ctx, failing, []model.InventoryItem{
		{ProductID: plenty.ID, Quantity: 3}, {ProductID: scarce.ID, Quantity: 2},
	})
	if !errors.Is(err, model.ErrInsufficientStock) {
		t.Fatalf("want ErrInsufficientStock, got %v", err)
	}
	if got := stockOf(t, repo, plenty.ID); got != 10 {
		t.Errorf("a failed reservation took stock: %d", got)
	}
	if err := repo.Release(ctx, failing); err != nil || stockOf(t, repo, plenty.ID) != 10 {
		t.Errorf("releasing nothing must change nothing (err=%v)", err)
	}

	order := uuid.NewString()
	for i := 0; i < 2; i++ { // the second call is a retry
		if err := repo.Reserve(ctx, order, []model.InventoryItem{{ProductID: plenty.ID, Quantity: 3}}); err != nil {
			t.Fatal(err)
		}
	}
	if got := stockOf(t, repo, plenty.ID); got != 7 {
		t.Errorf("after reserving 3 of 10: %d", got)
	}
	for i := 0; i < 2; i++ {
		if err := repo.Release(ctx, order); err != nil {
			t.Fatal(err)
		}
	}
	if got := stockOf(t, repo, plenty.ID); got != 10 {
		t.Errorf("after releasing twice: %d", got)
	}
}

func TestConcurrentOrdersNeverOversell(t *testing.T) {
	repo := newTestRepo(t)
	p := addProduct(t, repo, "last five", 5)

	var wg sync.WaitGroup
	var mu sync.Mutex
	sold := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := repo.Reserve(context.Background(), uuid.NewString(), []model.InventoryItem{{ProductID: p.ID, Quantity: 1}})
			if err == nil {
				mu.Lock()
				sold++
				mu.Unlock()
			} else if !errors.Is(err, model.ErrInsufficientStock) {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if sold != 5 || stockOf(t, repo, p.ID) != 0 {
		t.Errorf("sold %d of 5, stock left %d", sold, stockOf(t, repo, p.ID))
	}
}

func ptr[T any](v T) *T { return &v }

func TestEditingAProductKeepsTheOtherFields(t *testing.T) {
	repo, ctx := newTestRepo(t), context.Background()
	category := &model.Category{Name: "Lights"}
	if err := repo.CreateCategory(ctx, category); err != nil {
		t.Fatal(err)
	}
	p := &model.Product{
		Name: "old name", Description: "d", Price: 10, Stock: 10, SKU: uuid.NewString(), Active: true,
		CategoryID: category.ID, Images: model.StringSlice{"a.png"}, Attributes: model.JSONMap{"color": "red"},
	}
	if err := repo.Create(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := repo.Reserve(ctx, uuid.NewString(), []model.InventoryItem{{ProductID: p.ID, Quantity: 4}}); err != nil {
		t.Fatal(err)
	}

	got, err := repo.Update(ctx, p.ID, model.UpdateProductRequest{Name: ptr("new name")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new name" || got.Description != "d" || got.Price != 10 || got.Stock != 6 || got.SKU != p.SKU ||
		got.CategoryID != category.ID || len(got.Images) != 1 || got.Attributes["color"] != "red" || !got.Active {
		t.Errorf("only the name should have changed, and 4 of 10 are reserved: %+v", got)
	}

	got, err = repo.Update(ctx, p.ID, model.UpdateProductRequest{
		Description: ptr(""), Price: ptr(12.5), Stock: ptr(0), CategoryID: ptr(""), Images: []string{},
		Attributes: map[string]any{}, Active: ptr(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "new name" || got.Description != "" || got.Price != 12.5 || got.Stock != 0 || got.CategoryID != "" ||
		len(got.Images) != 0 || len(got.Attributes) != 0 || got.Active {
		t.Errorf("empty values must be stored too: %+v", got)
	}

	if _, err := repo.Update(ctx, uuid.NewString(), model.UpdateProductRequest{Name: ptr("x")}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("unknown product: want ErrNotFound, got %v", err)
	}
}

func TestTwoEditsAtOnceAreBothKept(t *testing.T) {
	repo, ctx := newTestRepo(t), context.Background()
	p := addProduct(t, repo, "lamp", 1)
	for round := 1; round <= 20; round++ {
		price, description := float64(round), strconv.Itoa(round)
		var wg sync.WaitGroup
		for _, changes := range []model.UpdateProductRequest{{Price: &price}, {Description: &description}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := repo.Update(ctx, p.ID, changes); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		got, err := repo.GetByID(ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Price != price || got.Description != description {
			t.Fatalf("round %d: stored price %v and description %q", round, got.Price, got.Description)
		}
	}
}

func TestSearchAndConstraints(t *testing.T) {
	repo, ctx := newTestRepo(t), context.Background()
	marker := uuid.NewString()
	hit := addProduct(t, repo, marker+" 100% cotton", 1)
	addProduct(t, repo, marker+" 1000 pieces", 1)
	hidden := addProduct(t, repo, marker+" 100% hidden", 1)
	if _, err := repo.Update(ctx, hidden.ID, model.UpdateProductRequest{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	res, err := repo.Search(ctx, marker+" 100%", model.ListParams{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 || res.Products[0].ID != hit.ID {
		t.Errorf("a %% in the query must be literal and inactive products hidden, got %d results", res.Total)
	}

	dup := &model.Product{Name: "dup", Price: 1, SKU: hit.SKU}
	if err := repo.Create(ctx, dup); !errors.Is(err, model.ErrConflict) {
		t.Errorf("duplicate SKU: want ErrConflict, got %v", err)
	}
	orphan := &model.Product{Name: "x", Price: 1, SKU: uuid.NewString(), CategoryID: "nope"}
	if err := repo.Create(ctx, orphan); !errors.Is(err, model.ErrInvalid) {
		t.Errorf("unknown category: want ErrInvalid, got %v", err)
	}
}

func TestTextThatCannotBeStoredIsInvalid(t *testing.T) {
	repo, ctx := newTestRepo(t), context.Background()
	_, get := repo.GetByID(ctx, "a\x00b")
	_, search := repo.Search(ctx, "\xff", model.ListParams{})
	_, stock := repo.GetStock(ctx, "a\x00b")
	for what, err := range map[string]error{
		"get":        get,
		"search":     search,
		"stock":      stock,
		"delete":     repo.Delete(ctx, "a\x00b"),
		"name":       repo.Create(ctx, &model.Product{Name: "a\x00b", Price: 1, SKU: uuid.NewString()}),
		"attributes": repo.Create(ctx, &model.Product{Name: "x", Price: 1, SKU: uuid.NewString(), Attributes: model.JSONMap{"a": "\x00"}}),
		"long SKU":   repo.Create(ctx, &model.Product{Name: "x", Price: 1, SKU: strings.Repeat("s", 101)}),
		"category":   repo.CreateCategory(ctx, &model.Category{Name: "a\x00b"}),
	} {
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", what, err)
		}
	}
}
