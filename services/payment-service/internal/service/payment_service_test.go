package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/gateway"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/model"
	"github.com/kasidit-wansudon/microservices-ecommerce/services/payment-service/internal/repository"
)

// fakeGateway behaves like Stripe: it charges once per payment ID and refunds
// once per refund ID.
type fakeGateway struct {
	gateway.Simulated
	mu        sync.Mutex
	status    string
	err       error
	charged   map[string]bool
	cancelled int
	cancelErr error
	refunded  int64
	refundErr error
	refundIDs []string
	// loseAnswer carries the next refund out, but reports a network error;
	// hang waits until the caller gives up, and does nothing.
	loseAnswer, hang bool
}

func (g *fakeGateway) Create(_ context.Context, p *model.Payment, _ string) (*gateway.Intent, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.err != nil {
		return nil, g.err
	}
	g.charged[p.ID] = true
	return &gateway.Intent{ID: "pi_" + p.ID, ClientSecret: "secret_" + p.ID, Status: g.status}, nil
}

func (g *fakeGateway) Get(_ context.Context, id string) (*gateway.Intent, error) {
	return &gateway.Intent{ID: id, ClientSecret: "again", Status: g.status}, nil
}

func (g *fakeGateway) Cancel(context.Context, string) error { g.cancelled++; return g.cancelErr }

func (g *fakeGateway) Refund(ctx context.Context, _ string, r *model.Refund) (string, error) {
	if g.hang {
		<-ctx.Done()
		return "", ctx.Err()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refundErr != nil {
		return "", g.refundErr
	}
	if !slices.Contains(g.refundIDs, r.ID) {
		if g.refunded+r.Amount > 1000 {
			return "", fmt.Errorf("%w: greater than unrefunded amount", model.ErrRefused)
		}
		g.refundIDs = append(g.refundIDs, r.ID)
		g.refunded += r.Amount
	}
	if g.loseAnswer {
		g.loseAnswer = false
		return "", errors.New("connection reset")
	}
	return "re_" + r.ID, nil
}

type fakePublisher struct {
	mu     sync.Mutex
	err    error
	events []string
	last   PaymentEvent
	slow   time.Duration
	silent bool // waits until the caller gives up
}

func (p *fakePublisher) Publish(ctx context.Context, key string, payload any) error {
	time.Sleep(p.slow)
	if p.silent {
		<-ctx.Done()
		return ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	p.events = append(p.events, key)
	p.last = payload.(PaymentEvent)
	return nil
}

// setup needs a throwaway PostgreSQL database in TEST_DATABASE_URL.
func setup(t *testing.T) (*PaymentService, *fakeGateway, *fakePublisher) {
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
	repo, err := repository.NewPostgresPaymentRepository(db)
	if err != nil {
		t.Fatal(err)
	}
	gw := &fakeGateway{status: model.PaymentStatusSucceeded, charged: map[string]bool{}}
	pub := &fakePublisher{}
	return NewPaymentService(repo, gw, pub), gw, pub
}

func request() *model.ProcessPaymentRequest {
	return &model.ProcessPaymentRequest{
		OrderID: uuid.NewString(), UserID: "u1", Amount: 1000, Currency: "USD",
		IdempotencyKey: uuid.NewString(), CustomerEmail: "a@example.com",
	}
}

func pay(t *testing.T, s *PaymentService, req *model.ProcessPaymentRequest) *model.ProcessPaymentResponse {
	t.Helper()
	resp, err := s.ProcessPayment(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func statusOf(t *testing.T, s *PaymentService, id string) string {
	t.Helper()
	p, err := s.GetPayment(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Status
}

func TestSameKeyChargesOnce(t *testing.T) {
	s, gw, pub := setup(t)
	req := request()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.ProcessPayment(context.Background(), req); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(gw.charged) != 1 {
		t.Errorf("customer was charged %d times", len(gw.charged))
	}
	if pub.last.Amount != 10 || pub.last.Currency != "USD" || pub.last.CustomerEmail != "a@example.com" {
		t.Errorf("unexpected event: %+v", pub.last)
	}

	other := request()
	other.IdempotencyKey = req.IdempotencyKey
	if _, err := s.ProcessPayment(context.Background(), other); !errors.Is(err, model.ErrInvalid) {
		t.Errorf("key reused for another order: want ErrInvalid, got %v", err)
	}
}

func TestUnknownOutcomeCanBeRetriedButDeclinedCannot(t *testing.T) {
	s, gw, _ := setup(t)
	ctx, req := context.Background(), request()

	gw.err = errors.New("connection reset")
	if _, err := s.ProcessPayment(ctx, req); err == nil {
		t.Fatal("expected an error")
	}
	gw.err = nil
	if got := pay(t, s, req).Status; got != model.PaymentStatusSucceeded {
		t.Errorf("retry after a network error: %s", got)
	}

	req = request()
	gw.err = model.ErrDeclined
	if _, err := s.ProcessPayment(ctx, req); !errors.Is(err, model.ErrDeclined) {
		t.Fatalf("want ErrDeclined, got %v", err)
	}
	gw.err = nil
	if got := pay(t, s, req).Status; got != model.PaymentStatusFailed {
		t.Errorf("declined payment must stay failed, got %s", got)
	}
}

func TestRefundsNeverExceedThePayment(t *testing.T) {
	s, gw, _ := setup(t)
	ctx := context.Background()
	id := pay(t, s, request()).PaymentID

	refund := func(amount int64) error {
		_, err := s.RefundPayment(ctx, id, &model.RefundRequest{Amount: amount, Reason: "test"})
		return err
	}
	if err := refund(400); err != nil || statusOf(t, s, id) != model.PaymentStatusPartiallyRefunded {
		t.Fatalf("partial refund: %v, %s", err, statusOf(t, s, id))
	}
	if err := refund(700); !errors.Is(err, model.ErrInvalid) {
		t.Errorf("refunding 700 of the remaining 600: %v", err)
	}

	gw.refundErr = errors.New("stripe is down")
	if err := refund(0); err == nil {
		t.Error("expected an error")
	}
	gw.refundErr = nil // the failed attempt must not use up the money

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = refund(600) }()
	}
	wg.Wait()
	if gw.refunded != 1000 || statusOf(t, s, id) != model.PaymentStatusRefunded {
		t.Errorf("refunded %d of 1000, status %s", gw.refunded, statusOf(t, s, id))
	}
	if err := refund(0); err != nil {
		t.Errorf("repeating a full refund must be harmless: %v", err)
	}
	if gw.refunded != 1000 {
		t.Errorf("repeated refund paid out again: %d", gw.refunded)
	}
}

func TestAsynchronousPayment(t *testing.T) {
	s, gw, pub := setup(t)
	ctx := context.Background()
	gw.status = model.PaymentStatusProcessing
	req := request()

	first := pay(t, s, req)
	if first.Status != model.PaymentStatusProcessing || first.ClientSecret == "" || len(pub.events) != 0 {
		t.Fatalf("unexpected: %+v, events %v", first, pub.events)
	}
	if again := pay(t, s, req); again.ClientSecret == "" {
		t.Error("a repeated call must return the client secret again")
	}

	// Publishing fails, so the webhook has to report an error and Stripe repeats.
	pub.err = errors.New("broker is down")
	if err := s.MarkSucceeded(ctx, first.PaymentID, "pi"); err == nil {
		t.Error("a lost event must be reported")
	}
	pub.err = nil
	if err := s.MarkSucceeded(ctx, first.PaymentID, "pi"); err != nil || len(pub.events) != 1 {
		t.Errorf("second delivery: %v, events %v", err, pub.events)
	}

	// A late failure message must not undo the success.
	if err := s.MarkFailed(ctx, first.PaymentID, "pi", "late"); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(t, s, first.PaymentID); got != model.PaymentStatusSucceeded || len(pub.events) != 1 {
		t.Errorf("status %s, events %v", got, pub.events)
	}
}

func TestSuccessIsAnnouncedOnce(t *testing.T) {
	s, _, pub := setup(t)
	ctx, req := context.Background(), request()

	// Stripe's message arrives while the answer to the charge is being handled.
	pub.slow = 50 * time.Millisecond
	id := pay(t, s, req).PaymentID
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.MarkSucceeded(ctx, id, "pi_"+id); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if !reflect.DeepEqual(pub.events, []string{"payment.succeeded"}) {
		t.Errorf("events %v", pub.events)
	}

	// If it could not be sent, Stripe's message is the second chance.
	pub.events, pub.err = nil, errors.New("broker is down")
	id = pay(t, s, request()).PaymentID
	pub.err = nil
	if err := s.MarkSucceeded(ctx, id, "pi_"+id); err != nil || len(pub.events) != 1 {
		t.Errorf("events %v, %v", pub.events, err)
	}
}

func TestSilentBrokerDoesNotDelayThePayment(t *testing.T) {
	s, _, pub := setup(t)
	pub.silent = true
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := s.ProcessPayment(ctx, request())
			if err != nil || resp.Status != model.PaymentStatusSucceeded {
				t.Errorf("got %+v, %v", resp, err)
			}
		}()
	}
	wg.Wait()
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("the customer waited %s for an e-mail", took)
	}
}

func TestRefundOfAnOpenPaymentCancelsIt(t *testing.T) {
	s, gw, _ := setup(t)
	gw.status = model.PaymentStatusProcessing
	id := pay(t, s, request()).PaymentID

	for i := 0; i < 2; i++ {
		if _, err := s.RefundPayment(context.Background(), id, &model.RefundRequest{Reason: "order cancelled"}); err != nil {
			t.Fatal(err)
		}
	}
	if gw.cancelled != 1 || gw.refunded != 0 || statusOf(t, s, id) != model.PaymentStatusCancelled {
		t.Errorf("cancelled %d, refunded %d, status %s", gw.cancelled, gw.refunded, statusOf(t, s, id))
	}
}

func TestTextThatCannotBeStoredIsInvalid(t *testing.T) {
	s, gw, _ := setup(t)
	ctx, req := context.Background(), request()
	id := pay(t, s, req).PaymentID
	charged := len(gw.charged)

	bad := request()
	bad.CustomerName = "a\x00b"
	_, process := s.ProcessPayment(ctx, bad)
	_, get := s.GetPayment(ctx, "a\x00b")
	_, refund := s.RefundPayment(ctx, id, &model.RefundRequest{Amount: 1, Reason: "a\x00b"})
	for what, err := range map[string]error{"customer name": process, "payment ID": get, "reason": refund} {
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", what, err)
		}
	}
	if len(gw.charged) != charged || gw.refunded != 0 {
		t.Errorf("money moved: %d charges, refunded %d", len(gw.charged)-charged, gw.refunded)
	}
}

// Stripe refuses to cancel what is cancelled already or was paid meanwhile.
func TestCancellingAnOpenPaymentTooLate(t *testing.T) {
	for actual, want := range map[string]struct {
		status   string
		refunded int64
		fails    bool
	}{
		model.PaymentStatusCancelled:  {model.PaymentStatusCancelled, 0, false},
		model.PaymentStatusSucceeded:  {model.PaymentStatusRefunded, 1000, false},
		model.PaymentStatusProcessing: {model.PaymentStatusProcessing, 0, true},
	} {
		s, gw, _ := setup(t)
		gw.status = model.PaymentStatusProcessing
		id := pay(t, s, request()).PaymentID
		gw.status, gw.cancelErr = actual, errors.New("cannot be cancelled")
		_, err := s.RefundPayment(context.Background(), id, &model.RefundRequest{Reason: "order cancelled"})
		if (err != nil) != want.fails || gw.refunded != want.refunded || statusOf(t, s, id) != want.status {
			t.Errorf("%s at the provider: %v, refunded %d, stored as %s", actual, err, gw.refunded, statusOf(t, s, id))
		}
	}
}

func TestRefundWithoutAnAnswerIsContinued(t *testing.T) {
	ctx := context.Background()
	refund := func(s *PaymentService, id string, amount int64) error {
		_, err := s.RefundPayment(ctx, id, &model.RefundRequest{Amount: amount, Reason: "test"})
		return err
	}

	t.Run("provider too slow", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		gw.hang = true
		short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		if _, err := s.RefundPayment(short, id, &model.RefundRequest{Reason: "order cancelled"}); err == nil {
			t.Fatal("expected an error")
		}
		gw.hang = false
		if err := refund(s, id, 0); err != nil {
			t.Fatal(err)
		}
		if gw.refunded != 1000 || statusOf(t, s, id) != model.PaymentStatusRefunded {
			t.Errorf("refunded %d of 1000, status %s", gw.refunded, statusOf(t, s, id))
		}
	})

	t.Run("answer lost", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		gw.loseAnswer = true
		if err := refund(s, id, 400); err == nil {
			t.Fatal("expected an error")
		}
		if err := refund(s, id, 400); err != nil || gw.refunded != 400 {
			t.Fatalf("repeated refund of 400: paid out %d, %v", gw.refunded, err)
		}
		if err := refund(s, id, 400); err != nil || gw.refunded != 800 {
			t.Errorf("a new refund of the same amount: paid out %d, %v", gw.refunded, err)
		}
	})

	t.Run("everything, after a part without an answer", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		gw.loseAnswer = true
		_ = refund(s, id, 400)
		if err := refund(s, id, 0); err != nil || gw.refunded != 1000 || statusOf(t, s, id) != model.PaymentStatusRefunded {
			t.Errorf("refunded %d of 1000, status %s, %v", gw.refunded, statusOf(t, s, id), err)
		}
	})

	t.Run("two at the same time", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		var wg sync.WaitGroup
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := refund(s, id, 0); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if gw.refunded != 1000 || len(gw.refundIDs) != 1 {
			t.Errorf("paid out %d in %d refunds", gw.refunded, len(gw.refundIDs))
		}
	})
}

func TestRefundOfAFailedPaymentIsHarmless(t *testing.T) {
	s, gw, _ := setup(t)
	gw.status = model.PaymentStatusProcessing
	id := pay(t, s, request()).PaymentID
	if err := s.MarkFailed(context.Background(), id, "pi_"+id, "card declined"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefundPayment(context.Background(), id, &model.RefundRequest{Reason: "order cancelled"}); err != nil {
		t.Error(err)
	}
	if gw.refunded != 0 {
		t.Errorf("refunded %d of a payment nobody made", gw.refunded)
	}
}

func TestRefundMadeInTheDashboard(t *testing.T) {
	ctx, everything := context.Background(), &model.RefundRequest{Reason: "order cancelled"}
	// dashboard refunds at the provider and delivers its message, twice.
	dashboard := func(t *testing.T, s *PaymentService, gw *fakeGateway, id string, amount int64) {
		t.Helper()
		gw.refunded += amount
		for i := 0; i < 2; i++ {
			if err := s.MarkRefunded(ctx, "pi_"+id, gw.refunded); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("full", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		dashboard(t, s, gw, id, 1000)
		if got := statusOf(t, s, id); got != model.PaymentStatusRefunded {
			t.Errorf("status %s", got)
		}
	})

	t.Run("partial, then the order is cancelled", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		dashboard(t, s, gw, id, 300)
		if got := statusOf(t, s, id); got != model.PaymentStatusPartiallyRefunded {
			t.Errorf("status %s", got)
		}
		r, err := s.RefundPayment(ctx, id, everything)
		if err != nil || r.Amount != 700 || gw.refunded != 1000 || statusOf(t, s, id) != model.PaymentStatusRefunded {
			t.Errorf("got %+v, %v, refunded %d, status %s", r, err, gw.refunded, statusOf(t, s, id))
		}
	})

	t.Run("message about a refund of our own", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		gw.loseAnswer = true
		_, _ = s.RefundPayment(ctx, id, &model.RefundRequest{Amount: 400, Reason: "test"})
		dashboard(t, s, gw, id, 0) // the message arrives although the answer was lost
		if r, err := s.RefundPayment(ctx, id, everything); err != nil || r.Amount != 600 || gw.refunded != 1000 {
			t.Errorf("got %+v, %v, refunded %d", r, err, gw.refunded)
		}
	})

	t.Run("while a larger one is still open", func(t *testing.T) {
		s, gw, _ := setup(t)
		id := pay(t, s, request()).PaymentID
		gw.refundErr = errors.New("stripe is down")
		_, _ = s.RefundPayment(ctx, id, everything)
		gw.refundErr = nil
		dashboard(t, s, gw, id, 300)
		if _, err := s.RefundPayment(ctx, id, everything); err != nil || gw.refunded != 1000 {
			t.Errorf("refunded %d of 1000, %v", gw.refunded, err)
		}
	})
}

// The order and the notification service read the same file.
func TestPaymentEventContract(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/payment-event.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var ev PaymentEvent
	if err := dec.Decode(&ev); err != nil {
		t.Fatalf("contract has a field this service does not send: %v", err)
	}
	var want, got map[string]any
	b, _ := json.Marshal(ev)
	_ = json.Unmarshal(raw, &want)
	_ = json.Unmarshal(b, &got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("event does not match contracts/payment-event.json\n got %v\nwant %v", got, want)
	}
}
