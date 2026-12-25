package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/order-service/internal/saga"
)

type memoryRepo struct {
	mu        sync.Mutex
	orders    map[string]model.Order
	updateErr error // for the first Update only
	down      bool  // every Update fails
}

func (r *memoryRepo) Create(_ context.Context, o *model.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orders[o.ID] = *o
	return nil
}

func (r *memoryRepo) GetByID(_ context.Context, id string) (*model.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orders[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	return &o, nil
}

func (r *memoryRepo) Update(ctx context.Context, o *model.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.down {
		return errors.New("connection lost")
	}
	if err := r.updateErr; err != nil {
		r.updateErr = nil
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	r.orders[o.ID] = *o
	return nil
}

func (r *memoryRepo) ListByUserID(context.Context, string) ([]*model.Order, error) { return nil, nil }

func (r *memoryRepo) Transition(_ context.Context, id, to, paymentID string, from ...string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o := r.orders[id]
	if !slices.Contains(from, o.Status) {
		return false, nil
	}
	o.Status = to
	if paymentID != "" {
		o.PaymentID = paymentID
	}
	r.orders[id] = o
	return true, nil
}

// shop plays the product service, the payment service and the broker.
type shop struct {
	stock     int
	reserved  map[string]int
	payErr    error
	async     bool
	refundErr error
	onRefund  func() // runs once, while the first RefundPayment is under way
	// for the next ReleaseInventory only
	releaseErr error
	paid       map[string]float64
	refunds    []string
	events     []string
	lastEvent  OrderEvent
}

func (s *shop) Quote(_ context.Context, items []model.CreateOrderItem) ([]model.OrderItem, error) {
	out := []model.OrderItem{}
	for _, it := range items {
		out = append(out, model.OrderItem{ProductID: it.ProductID, ProductName: "Lamp", Quantity: it.Quantity, UnitPrice: 12.50})
	}
	return out, nil
}

func (s *shop) ValidateInventory(context.Context, []model.OrderItem) error { return nil }

func (s *shop) ReserveInventory(_ context.Context, orderID string, items []model.OrderItem) error {
	if items[0].Quantity > s.stock {
		return model.ErrRejected
	}
	s.stock -= items[0].Quantity
	s.reserved[orderID] = items[0].Quantity
	return nil
}

func (s *shop) ReleaseInventory(ctx context.Context, orderID string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := s.releaseErr; err != nil {
		s.releaseErr = nil
		return err
	}
	s.stock += s.reserved[orderID]
	delete(s.reserved, orderID)
	return nil
}

func (s *shop) ProcessPayment(_ context.Context, o *model.Order, _ string) (*saga.PaymentResult, error) {
	if s.payErr != nil {
		return nil, s.payErr
	}
	if slices.Contains(s.refunds, "pay-"+o.ID) {
		return nil, fmt.Errorf("%w: payment refunded", model.ErrRejected)
	}
	s.paid[o.ID] = o.TotalAmount
	return &saga.PaymentResult{PaymentID: "pay-" + o.ID, Completed: !s.async, ClientSecret: "secret"}, nil
}

func (s *shop) RefundPayment(ctx context.Context, paymentID, _ string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	refundErr := s.refundErr
	if during := s.onRefund; during != nil {
		s.onRefund = nil
		during()
	}
	if refundErr != nil {
		return refundErr
	}
	s.refunds = append(s.refunds, paymentID)
	return nil
}

func (s *shop) Publish(_ context.Context, key string, payload any) error {
	s.events = append(s.events, key)
	s.lastEvent = payload.(OrderEvent)
	return nil
}

func setup() (*OrderService, *memoryRepo, *shop) {
	repo := &memoryRepo{orders: map[string]model.Order{}}
	sh := &shop{stock: 10, reserved: map[string]int{}, paid: map[string]float64{}}
	return NewOrderService(repo, sh, sh, sh), repo, sh
}

func lamps(n int) *model.CreateOrderRequest {
	return &model.CreateOrderRequest{UserID: "u1", CustomerEmail: "ana@example.com", Items: []model.CreateOrderItem{{ProductID: "p1", Quantity: n}}}
}

func create(t *testing.T, s *OrderService, n int) *model.Order {
	t.Helper()
	o, err := s.CreateOrder(context.Background(), lamps(n))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func wantStatus(t *testing.T, r *memoryRepo, id, want string) {
	t.Helper()
	if got := r.orders[id].Status; got != want {
		t.Errorf("stored status %q, want %q", got, want)
	}
}

func TestCreateOrder(t *testing.T) {
	s, repo, sh := setup()
	o := create(t, s, 2)

	// 2 x 12.50 = 25.00, 8 % tax = 2.00, shipping 5.99
	if o.TotalAmount != 32.99 || o.Tax != 2 || sh.paid[o.ID] != 32.99 {
		t.Errorf("total %v, tax %v, charged %v", o.TotalAmount, o.Tax, sh.paid[o.ID])
	}
	wantStatus(t, repo, o.ID, model.OrderStatusConfirmed)
	if sh.stock != 8 || !reflect.DeepEqual(sh.events, []string{"order.confirmed"}) {
		t.Errorf("stock %d, events %v", sh.stock, sh.events)
	}
}

func TestQuantityMustBePositive(t *testing.T) {
	s, repo, _ := setup()
	for _, n := range []int{0, -5} {
		if _, err := s.CreateOrder(context.Background(), lamps(n)); !errors.Is(err, model.ErrInvalid) {
			t.Errorf("quantity %d: want ErrInvalid, got %v", n, err)
		}
	}
	if len(repo.orders) != 0 {
		t.Error("an invalid order was stored")
	}
}

func TestDeclinedPaymentReleasesTheStock(t *testing.T) {
	s, repo, sh := setup()
	sh.payErr = model.ErrRejected
	o, err := s.CreateOrder(context.Background(), lamps(3))
	if !errors.Is(err, model.ErrRejected) || o == nil {
		t.Fatalf("got %v, %v", o, err)
	}
	wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
	if sh.stock != 10 || len(sh.events) != 0 {
		t.Errorf("stock %d, events %v", sh.stock, sh.events)
	}
}

func TestDatabaseFailureAfterPaymentRefundsAndReleases(t *testing.T) {
	s, repo, sh := setup()
	repo.updateErr = errors.New("connection lost")
	o, err := s.CreateOrder(context.Background(), lamps(1))
	if err == nil {
		t.Fatal("expected an error")
	}
	wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
	if sh.stock != 10 || len(sh.refunds) != 1 {
		t.Errorf("stock %d, refunds %v", sh.stock, sh.refunds)
	}
}

func TestCustomerHangsUp(t *testing.T) {
	s, repo, sh := setup()
	sh.payErr = errors.New("payment service is down")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o, _ := s.CreateOrder(ctx, lamps(1))
	wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
	if sh.stock != 10 {
		t.Errorf("stock stays blocked: %d", sh.stock)
	}
}

func TestPaymentFinishedLater(t *testing.T) {
	ctx := context.Background()

	t.Run("succeeded", func(t *testing.T) {
		s, repo, sh := setup()
		sh.async = true
		o := create(t, s, 1)
		wantStatus(t, repo, o.ID, model.OrderStatusPaymentProcessing)
		if o.PaymentClientSecret == "" || len(sh.events) != 0 {
			t.Errorf("secret %q, events %v", o.PaymentClientSecret, sh.events)
		}
		if err := s.HandlePayment(ctx, o.ID, "somebody-elses-payment", true, ""); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusPaymentProcessing)
		for i := 0; i < 2; i++ {
			if err := s.HandlePayment(ctx, o.ID, o.PaymentID, true, ""); err != nil {
				t.Fatal(err)
			}
		}
		wantStatus(t, repo, o.ID, model.OrderStatusConfirmed)
		if !reflect.DeepEqual(sh.events, []string{"order.confirmed"}) {
			t.Errorf("events %v", sh.events)
		}
	})

	t.Run("failed, then paid after all", func(t *testing.T) {
		s, repo, sh := setup()
		sh.async = true
		o := create(t, s, 1)
		if err := s.HandlePayment(ctx, o.ID, o.PaymentID, false, "card declined"); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if sh.stock != 10 || sh.lastEvent.CancellationReason != "card declined" {
			t.Errorf("stock %d, event %+v", sh.stock, sh.lastEvent)
		}
		if err := s.HandlePayment(ctx, o.ID, o.PaymentID, true, ""); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(sh.refunds, []string{o.PaymentID}) {
			t.Errorf("money for a cancelled order must go back, refunds %v", sh.refunds)
		}
	})

	t.Run("failed while the product service is down", func(t *testing.T) {
		s, repo, sh := setup()
		sh.async = true
		o := create(t, s, 1)
		sh.releaseErr = errors.New("product service is down")
		if err := s.HandlePayment(ctx, o.ID, o.PaymentID, false, "card declined"); err == nil {
			t.Error("the event has to be delivered again")
		}
		if err := s.HandlePayment(ctx, o.ID, o.PaymentID, false, "card declined"); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if sh.stock != 10 || len(sh.events) != 1 {
			t.Errorf("stock %d, events %v", sh.stock, sh.events)
		}
	})

	t.Run("event overtakes the saga", func(t *testing.T) {
		s, repo, _ := setup()
		repo.orders["o1"] = model.Order{ID: "o1", Status: model.OrderStatusPending, CreatedAt: time.Now()}
		if err := s.HandlePayment(ctx, "o1", "pay", true, ""); !errors.Is(err, ErrTryAgain) {
			t.Errorf("want ErrTryAgain, got %v", err)
		}
		// The process died after charging. The money is there, so the order counts.
		repo.orders["o1"] = model.Order{ID: "o1", Status: model.OrderStatusPending, CreatedAt: time.Now().Add(-time.Hour)}
		if err := s.HandlePayment(ctx, "o1", "pay", true, ""); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, "o1", model.OrderStatusConfirmed)
	})

	t.Run("the saga undid everything but could not store that", func(t *testing.T) {
		s, repo, sh := setup()
		repo.down = true
		o, err := s.CreateOrder(ctx, lamps(4))
		if err == nil {
			t.Fatal("expected an error")
		}
		repo.down = false
		stored := repo.orders[o.ID]
		stored.CreatedAt = time.Now().Add(-time.Hour)
		repo.orders[o.ID] = stored
		wantStatus(t, repo, o.ID, model.OrderStatusPending)

		sh.releaseErr = errors.New("product service is down")
		if err := s.HandlePayment(ctx, o.ID, "pay-"+o.ID, true, ""); err == nil {
			t.Error("the event has to be delivered again")
		}
		if err := s.HandlePayment(ctx, o.ID, "pay-"+o.ID, true, ""); err != nil {
			t.Fatal(err)
		}
		// The money and the items are back, so nothing may be shipped.
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if sh.stock != 10 || !reflect.DeepEqual(sh.events, []string{"order.cancelled"}) {
			t.Errorf("stock %d, events %v", sh.stock, sh.events)
		}
	})
}

func TestCancelOrder(t *testing.T) {
	ctx := context.Background()
	cancelledOnce := []string{"order.confirmed", "order.cancelled"}

	t.Run("refund refused", func(t *testing.T) {
		s, repo, sh := setup()
		o := create(t, s, 4)
		sh.refundErr = fmt.Errorf("%w: refund refused", model.ErrRejected)
		if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrRejected) {
			t.Fatalf("want ErrRejected, got %v", err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusConfirmed) // the customer paid and gets the goods
		if sh.stock != 6 || len(sh.events) != 1 {
			t.Errorf("stock %d, events %v", sh.stock, sh.events)
		}

		sh.refundErr = nil
		if err := s.CancelOrder(ctx, o.ID); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if sh.stock != 10 || len(sh.refunds) != 1 || !reflect.DeepEqual(sh.events, cancelledOnce) {
			t.Errorf("stock %d, refunds %v, events %v", sh.stock, sh.refunds, sh.events)
		}
	})

	t.Run("refund without an answer", func(t *testing.T) {
		s, repo, sh := setup()
		o := create(t, s, 4)
		sh.refundErr = context.DeadlineExceeded
		if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrUnfinished) {
			t.Fatalf("want ErrUnfinished, got %v", err)
		}
		// The money may be on its way back, so nothing may be shipped.
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if err := s.UpdateOrderStatus(ctx, o.ID, model.OrderStatusShipping); !errors.Is(err, model.ErrConflict) {
			t.Errorf("shipping it: %v", err)
		}

		sh.refundErr = nil
		if err := s.CancelOrder(ctx, o.ID); err != nil {
			t.Fatal(err)
		}
		if sh.stock != 10 || len(sh.refunds) != 1 || !reflect.DeepEqual(sh.events, cancelledOnce) {
			t.Errorf("stock %d, refunds %v, events %v", sh.stock, sh.refunds, sh.events)
		}
	})

	t.Run("cancelled twice at once, refund refused", func(t *testing.T) {
		s, repo, sh := setup()
		o := create(t, s, 4)
		touch := func(at time.Time) {
			stored := repo.orders[o.ID]
			stored.UpdatedAt = at
			repo.orders[o.ID] = stored
		}
		sh.refundErr = model.ErrRejected
		sh.onRefund = func() {
			touch(time.Now())
			sh.refundErr = errors.New("the same refund is under way")
			if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrUnfinished) {
				t.Errorf("want ErrUnfinished, got %v", err)
			}
		}
		if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrRejected) {
			t.Fatalf("want ErrRejected, got %v", err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusConfirmed)
		if sh.stock != 6 {
			t.Errorf("the items of a paid order went back on sale: stock %d", sh.stock)
		}

		// Cancelled long ago: nobody will take that back, so the items are free.
		stored := repo.orders[o.ID]
		stored.Status = model.OrderStatusCancelled
		repo.orders[o.ID] = stored
		touch(time.Now().Add(-time.Hour))
		sh.refundErr = model.ErrRejected
		if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrRejected) {
			t.Errorf("want ErrRejected, got %v", err)
		}
		wantStatus(t, repo, o.ID, model.OrderStatusCancelled)
		if sh.stock != 10 {
			t.Errorf("stock %d", sh.stock)
		}
	})

	t.Run("stock not returned", func(t *testing.T) {
		s, _, sh := setup()
		o := create(t, s, 4)
		sh.releaseErr = errors.New("product service is down")
		if err := s.CancelOrder(ctx, o.ID); !errors.Is(err, model.ErrUnfinished) {
			t.Fatalf("want ErrUnfinished, got %v", err)
		}
		if err := s.CancelOrder(ctx, o.ID); err != nil {
			t.Fatal(err)
		}
		if sh.stock != 10 || !reflect.DeepEqual(sh.events, cancelledOnce) {
			t.Errorf("stock %d, events %v", sh.stock, sh.events)
		}
	})

	t.Run("process killed after the status was stored", func(t *testing.T) {
		s, repo, sh := setup()
		o := create(t, s, 4)
		stored := repo.orders[o.ID]
		stored.Status = model.OrderStatusCancelled
		repo.orders[o.ID] = stored
		if err := s.CancelOrder(ctx, o.ID); err != nil {
			t.Fatal(err)
		}
		if sh.stock != 10 || !reflect.DeepEqual(sh.refunds, []string{o.PaymentID}) {
			t.Errorf("stock %d, refunds %v", sh.stock, sh.refunds)
		}
	})

	t.Run("process killed while the order was created", func(t *testing.T) {
		s, repo, sh := setup()
		sh.stock, sh.reserved["o1"] = 9, 1
		repo.orders["o1"] = model.Order{ID: "o1", Status: model.OrderStatusPending, CreatedAt: time.Now()}
		if err := s.CancelOrder(ctx, "o1"); !errors.Is(err, model.ErrConflict) {
			t.Errorf("the saga is still running: %v", err)
		}
		repo.orders["o1"] = model.Order{ID: "o1", Status: model.OrderStatusPending, CreatedAt: time.Now().Add(-time.Hour)}
		if err := s.CancelOrder(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		wantStatus(t, repo, "o1", model.OrderStatusCancelled)
		if sh.stock != 10 {
			t.Errorf("stock %d", sh.stock)
		}
	})
}

func TestStatusOnlyMovesForward(t *testing.T) {
	ctx := context.Background()
	s, _, _ := setup()
	id := create(t, s, 1).ID

	for _, step := range []struct {
		status string
		want   error
	}{
		{model.OrderStatusDelivered, model.ErrConflict}, // not shipped yet
		{model.OrderStatusCancelled, model.ErrInvalid},  // would skip the refund
		{model.OrderStatusShipping, nil},
		{model.OrderStatusShipping, model.ErrConflict},
		{model.OrderStatusDelivered, nil},
	} {
		if err := s.UpdateOrderStatus(ctx, id, step.status); !errors.Is(err, step.want) {
			t.Errorf("%s: got %v, want %v", step.status, err, step.want)
		}
	}
	if err := s.CancelOrder(ctx, id); !errors.Is(err, model.ErrConflict) {
		t.Errorf("cancelling a delivered order: %v", err)
	}
}

// The notification service tests read the same file.
func TestOrderEventContract(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/order-event.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	ev := newOrderEvent(&model.Order{
		ID: "5a1f3c1e-0000-4000-8000-000000000001", UserID: "u1", CustomerName: "Ana", CustomerEmail: "ana@example.com",
		Items:       []model.OrderItem{{ProductID: "p1", ProductName: "Lamp", Quantity: 2, UnitPrice: 12.5, TotalPrice: 25}},
		TotalAmount: 32.99, ShippingCost: 5.99, Tax: 2, Status: model.OrderStatusCancelled,
		ShippingAddress: model.ShippingAddress{Street: "1 Main St", City: "Bangkok", State: "BKK", ZipCode: "10110", Country: "TH"},
	}, model.OrderStatusConfirmed, "cancelled on request", time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC))
	b, _ := json.Marshal(ev)
	_ = json.Unmarshal(b, &got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("event does not match contracts/order-event.json\n got %v\nwant %v", got, want)
	}
}
