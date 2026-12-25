package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
)

// newTestRepo needs a throwaway PostgreSQL database in TEST_DATABASE_URL.
func newTestRepo(t *testing.T) (*PostgresOrderRepository, *sql.DB) {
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
	repo, err := NewPostgresOrderRepository(db)
	if err != nil {
		t.Fatal(err)
	}
	return repo, db
}

func addOrder(t *testing.T, repo *PostgresOrderRepository, userID string, at time.Time, products ...string) string {
	t.Helper()
	o := &model.Order{
		ID: uuid.NewString(), UserID: userID, Status: model.OrderStatusConfirmed,
		CustomerName: "Ana", TotalAmount: 32.99, CreatedAt: at, UpdatedAt: at,
	}
	for _, p := range products {
		o.Items = append(o.Items, model.OrderItem{ProductID: p, ProductName: p, Quantity: 1, UnitPrice: 1, TotalPrice: 1})
	}
	if err := repo.Create(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	return o.ID
}

// A list that needs a second connection while it holds the first one blocks the
// whole service as soon as enough of them run at the same time.
func TestListNeedsOneConnection(t *testing.T) {
	repo, db := newTestRepo(t)
	user, now := uuid.NewString(), time.Now()
	older := addOrder(t, repo, user, now.Add(-time.Hour), "lamp", "chair")
	newer := addOrder(t, repo, user, now, "table")
	addOrder(t, repo, uuid.NewString(), now, "somebody else's")

	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	orders, err := repo.ListByUserID(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 2 || orders[0].ID != newer || orders[1].ID != older {
		t.Fatalf("want the two own orders, newest first, got %+v", orders)
	}
	if got := orders[0].Items; len(got) != 1 || got[0].ProductID != "table" {
		t.Errorf("items of the newer order: %+v", got)
	}
	if got := orders[1].Items; len(got) != 2 || got[0].ProductID != "lamp" || got[1].ProductID != "chair" {
		t.Errorf("items of the older order: %+v", got)
	}
}

func TestTextThatCannotBeStoredIsInvalid(t *testing.T) {
	repo, _ := newTestRepo(t)
	ctx := context.Background()
	order := func(name, street string) *model.Order {
		return &model.Order{ID: uuid.NewString(), UserID: "u", CustomerName: name, ShippingAddress: model.ShippingAddress{Street: street}}
	}
	_, get := repo.GetByID(ctx, "a\x00b")
	_, list := repo.ListByUserID(ctx, "\xff")
	for what, err := range map[string]error{
		"order ID":      get,
		"user ID":       list,
		"customer name": repo.Create(ctx, order("a\x00b", "")),
		"address":       repo.Create(ctx, order("Ana", "a\x00b")),
	} {
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", what, err)
		}
	}
}
