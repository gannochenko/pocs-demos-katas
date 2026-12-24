// Package integration tests the gateway against a real Postgres, see docker-compose.yml.
package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	webhooksV1Handlers "gateway/internal/controller/v1/webhooks"
	"gateway/internal/database"
	"gateway/internal/domain"
	"gateway/internal/factory/service"
	webhooksV1 "gateway/internal/http/v1"
	"gateway/internal/interfaces"
	"gateway/internal/repository/webhook_event"
	"gateway/internal/service/cleaner"
	"gateway/internal/service/monitoring"
	"gateway/internal/service/order"
	"gateway/internal/service/processor"
	"gateway/internal/service/signature"

	orderRepository "gateway/internal/repository/order"

	"github.com/labstack/echo/v4"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	libMiddleware "lib/middleware"
)

const (
	defaultDSN = "host=localhost port=5433 user=admin password=admin dbname=webhooks_test sslmode=disable"
	secret     = "test-secret"
)

type env struct {
	t      *testing.T
	db     *gorm.DB
	config *domain.Config
	log    *slog.Logger
	events *webhook_event.Repository
	orders interfaces.OrderService
	server *httptest.Server
}

func setup(t *testing.T) *env {
	t.Helper()

	dsn := os.Getenv("GATEWAY_TEST_DATABASE_DSN")
	if dsn == "" {
		dsn = defaultDSN
	}

	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	db := database.NewDatabase(dsn, 20, log)
	closeDb, err := db.Connect()
	if err != nil {
		t.Fatalf("is Postgres running? make run_infra: %v", err)
	}
	t.Cleanup(func() { _ = closeDb() })

	// the tables are about to be truncated, make sure this is not somebody's data
	var name string
	must(t, db.DB.Raw("SELECT current_database()").Scan(&name).Error)
	if !strings.HasSuffix(name, "_test") {
		t.Fatalf("refusing to run against %q: the name of a test database must end with _test", name)
	}
	must(t, db.Migrate())
	must(t, db.DB.Exec("TRUNCATE webhook_events, orders").Error)

	config := &domain.Config{
		Webhook: domain.WebhookConfig{Secrets: []string{secret}, SignatureTolerance: time.Minute, InsertTimeout: time.Second},
		Worker: domain.WorkerConfig{
			Count: 8, PollInterval: 10 * time.Millisecond, MaxAttempts: 3,
			BackoffMax: time.Minute, ProcessTimeout: 10 * time.Second, LockEnabled: true,
		},
		Cleanup: domain.CleanupConfig{Interval: time.Hour, Retention: time.Hour, BatchSize: 2},
	}

	e := &env{t: t, db: db.DB, config: config, log: log, events: webhook_event.New(db.DB)}
	e.orders = order.NewService(&config.Worker, orderRepository.New(db.DB))

	services := service.NewFactory(db.DB, config, log, monitoring.NewService(nil))
	router := echo.New()
	router.HTTPErrorHandler = libMiddleware.ErrorHandler(log)
	webhooksV1.RegisterHandlers(router, webhooksV1Handlers.NewWebhooksHandler(
		services.GetSignatureService(), services.GetWebhookService(), services.GetOrderService(),
	))
	e.server = httptest.NewServer(router)
	t.Cleanup(e.server.Close)

	return e
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (e *env) processor(orders interfaces.OrderService) *processor.Service {
	return processor.NewService(e.db, &e.config.Worker, e.log, e.events, orders, monitoring.NewService(nil))
}

var baseTime = time.Now().Add(-time.Hour).Truncate(time.Second)

func event(id string, entityID string, second int, eventType domain.EventType, amount int64) *domain.WebhookEvent {
	return &domain.WebhookEvent{
		EventID: id, EntityID: entityID, EventType: eventType,
		EventTimestamp: baseTime.Add(time.Duration(second) * time.Second),
		Payload:        json.RawMessage(fmt.Sprintf(`{"amount_cents": %d}`, amount)),
	}
}

func (e *env) insert(delay time.Duration, events ...*domain.WebhookEvent) {
	e.t.Helper()
	for _, event := range events {
		_, err := e.events.Insert(context.Background(), nil, event, delay)
		must(e.t, err)
	}
}

func (e *env) processNext(p *processor.Service) bool {
	e.t.Helper()
	processed, err := p.ProcessNext(context.Background())
	must(e.t, err)
	return processed
}

func (e *env) count(where string) int64 {
	e.t.Helper()
	var count int64
	must(e.t, e.db.Raw("SELECT count(*) FROM webhook_events WHERE "+where).Scan(&count).Error)
	return count
}

func (e *env) order(id string) *domain.Order {
	e.t.Helper()
	order, err := e.orders.GetOrder(context.Background(), id)
	must(e.t, err)
	if order == nil {
		e.t.Fatalf("order %s not found", id)
	}
	return order
}

func (e *env) post(body string, sign string) int {
	e.t.Helper()
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	request, err := http.NewRequest(http.MethodPost, e.server.URL+"/v1/payments/webhooks", strings.NewReader(body))
	must(e.t, err)
	request.Header.Set("X-Webhook-Timestamp", timestamp)
	request.Header.Set("X-Webhook-Signature", signature.Sign(sign, timestamp, []byte(body)))
	response, err := http.DefaultClient.Do(request)
	must(e.t, err)
	must(e.t, response.Body.Close())
	return response.StatusCode
}

func webhookBody(eventID, entityID string) string {
	return fmt.Sprintf(`{"event_id": %q, "entity_id": %q, "event_timestamp": "2026-01-01T00:00:00Z",
		"event_type": "order.created", "payload": {"amount_cents": 100}}`, eventID, entityID)
}

// recorder remembers the order of events, and detects parallel processing of one entity.
type recorder struct {
	interfaces.OrderService
	mu       sync.Mutex
	active   map[string]bool
	seen     []string
	overlaps int
	fail     func(event *domain.WebhookEvent) error
}

func (r *recorder) ApplyEvent(ctx context.Context, tx *gorm.DB, event *domain.WebhookEvent) error {
	r.mu.Lock()
	if r.active == nil {
		r.active = map[string]bool{}
	}
	if r.active[event.EntityID] {
		r.overlaps++
	}
	r.active[event.EntityID] = true
	r.seen = append(r.seen, event.EventID)
	r.mu.Unlock()

	time.Sleep(2 * time.Millisecond)
	defer func() {
		r.mu.Lock()
		r.active[event.EntityID] = false
		r.mu.Unlock()
	}()

	if err := r.OrderService.ApplyEvent(ctx, tx, event); err != nil {
		return err
	}
	if r.fail != nil {
		return r.fail(event)
	}
	return nil
}

func TestHTTPAccept(t *testing.T) {
	e := setup(t)

	tests := []struct {
		name   string
		body   string
		secret string
		status int
	}{
		{"valid", webhookBody("e1", "o1"), secret, http.StatusOK},
		{"duplicate", webhookBody("e1", "o1"), secret, http.StatusOK},
		{"wrong secret", webhookBody("e2", "o1"), "wrong", http.StatusUnauthorized},
		{"malformed", `{`, secret, http.StatusBadRequest},
		{"no entity", webhookBody("e3", ""), secret, http.StatusBadRequest},
		{"unknown type", strings.Replace(webhookBody("e4", "o1"), "order.created", "nope", 1), secret, http.StatusBadRequest},
		{"unstorable", strings.Replace(webhookBody("e5", "o1"), `"amount_cents": 100`, `"a": "\u0000"`, 1), secret, http.StatusBadRequest},
	}
	for _, test := range tests {
		if status := e.post(test.body, test.secret); status != test.status {
			t.Errorf("%s: expected %d, got %d", test.name, test.status, status)
		}
	}

	if count := e.count("true"); count != 1 {
		t.Fatalf("expected 1 stored event, got %d", count)
	}
}

func TestParallelDuplicatesAreStoredOnce(t *testing.T) {
	e := setup(t)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if status := e.post(webhookBody("same", "o1"), secret); status != http.StatusOK {
				t.Errorf("unexpected status %d", status)
			}
		}()
	}
	wg.Wait()

	if count := e.count("true"); count != 1 {
		t.Fatalf("expected 1 stored event, got %d", count)
	}
}

func TestAcceptDoesNotWaitForTheEntityLock(t *testing.T) {
	e := setup(t)
	e.insert(0, event("first", "o1", 0, domain.EventTypeOrderCreated, 100))

	tx := e.db.Begin()
	defer tx.Rollback()
	locked, err := e.events.TryLockEntity(context.Background(), tx, "o1")
	must(t, err)
	next, err := e.events.GetNext(context.Background(), tx, "o1")
	must(t, err)
	if !locked || next == nil {
		t.Fatal("could not simulate a busy worker")
	}

	// a blocked INSERT would hit the timeout of 1s and end with 503
	if status := e.post(webhookBody("second", "o1"), secret); status != http.StatusOK {
		t.Fatalf("expected 200 while the order is locked, got %d", status)
	}
	if e.processNext(e.processor(e.orders)) {
		t.Fatal("a locked order must not be processed by another worker")
	}
}

func TestAcceptFailsWhenTheEventIsNotStored(t *testing.T) {
	e := setup(t)
	e.config.Webhook.InsertTimeout = 100 * time.Millisecond

	tx := e.db.Begin()
	must(t, tx.Exec("LOCK TABLE webhook_events IN ACCESS EXCLUSIVE MODE").Error)
	status := e.post(webhookBody("e1", "o1"), secret)
	tx.Rollback()

	if status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", status)
	}
}

func TestEventsAreProcessedInOrderOfTimestamp(t *testing.T) {
	e := setup(t)
	e.insert(0,
		event("4-ship", "o1", 4, domain.EventTypeOrderShipped, 0),
		event("3-pay", "o1", 3, domain.EventTypePaymentCaptured, 60),
		event("1-create", "o1", 1, domain.EventTypeOrderCreated, 100),
		event("2-pay", "o1", 2, domain.EventTypePaymentCaptured, 40),
	)

	r := &recorder{OrderService: e.orders}
	p := e.processor(r)
	for e.processNext(p) {
	}

	if seen := strings.Join(r.seen, " "); seen != "1-create 2-pay 3-pay 4-ship" {
		t.Fatalf("wrong order: %s", seen)
	}
	if order := e.order("o1"); order.Status != domain.OrderStatusShipped || order.PaidCents != 100 {
		t.Fatalf("unexpected order %+v", order)
	}
}

func TestOrderingWindow(t *testing.T) {
	e := setup(t)
	r := &recorder{OrderService: e.orders}
	p := e.processor(r)

	e.insert(300*time.Millisecond, event("2-late", "o1", 2, domain.EventTypePaymentCaptured, 100))
	if e.processNext(p) {
		t.Fatal("the event must wait for the window to pass")
	}

	// the earlier event has arrived within the window, and has to be processed first
	e.insert(300*time.Millisecond, event("1-early", "o1", 1, domain.EventTypeOrderCreated, 100))
	time.Sleep(400 * time.Millisecond)
	for e.processNext(p) {
	}

	if seen := strings.Join(r.seen, " "); seen != "1-early 2-late" {
		t.Fatalf("wrong order: %s", seen)
	}
}

func TestLateEventCountsMoneyButKeepsStatus(t *testing.T) {
	e := setup(t)
	p := e.processor(e.orders)

	e.insert(0,
		event("e1", "o1", 1, domain.EventTypeOrderCreated, 100),
		event("e4", "o1", 4, domain.EventTypeOrderCancelled, 0),
	)
	for e.processNext(p) {
	}
	e.insert(0,
		event("e2", "o1", 2, domain.EventTypePaymentCaptured, 100),
		event("e3", "o1", 3, domain.EventTypeOrderShipped, 0),
	)
	for e.processNext(p) {
	}

	order := e.order("o1")
	if order.Status != domain.OrderStatusCancelled || order.PaidCents != 100 {
		t.Fatalf("unexpected order %+v", order)
	}
	if !order.LastEventAt.Equal(baseTime.Add(4 * time.Second)) {
		t.Fatalf("last_event_at went back to %s", order.LastEventAt)
	}
}

// runPayments pays an order in 40 parts by a pool of 8 workers and returns the resulting paid amount.
func runPayments(t *testing.T, lockEnabled bool) (paid int64, overlaps int) {
	e := setup(t)
	e.config.Worker.LockEnabled = lockEnabled
	e.config.Worker.ProcessingDelay = 5 * time.Millisecond

	e.insert(0, event("create", "o1", 0, domain.EventTypeOrderCreated, 4000))
	p := e.processor(e.orders)
	e.processNext(p)

	for i := range 40 {
		e.insert(0, event(fmt.Sprintf("pay-%02d", i), "o1", i+1, domain.EventTypePaymentCaptured, 100))
	}

	r := &recorder{OrderService: e.orders}
	pool := e.processor(r)
	pool.Start()
	defer pool.Stop()

	deadline := time.Now().Add(10 * time.Second)
	for e.count("status = 'pending'") > 0 {
		if time.Now().After(deadline) {
			t.Fatal("events were not processed in time")
		}
		time.Sleep(20 * time.Millisecond)
	}
	pool.Stop()

	return e.order("o1").PaidCents, r.overlaps
}

func TestCriticalSection(t *testing.T) {
	paid, overlaps := runPayments(t, true)
	if paid != 4000 || overlaps != 0 {
		t.Fatalf("expected 4000 paid without overlaps, got %d with %d overlaps", paid, overlaps)
	}
}

// Proves that the test above is able to fail.
func TestPaymentsAreLostWithoutCriticalSection(t *testing.T) {
	paid, overlaps := runPayments(t, false)
	if paid >= 4000 || overlaps == 0 {
		t.Fatalf("expected lost payments, got %d paid with %d overlaps", paid, overlaps)
	}
}

func TestDifferentOrdersAreProcessedInParallel(t *testing.T) {
	e := setup(t)
	e.insert(0,
		event("e1", "o1", 1, domain.EventTypeOrderCreated, 100),
		event("e2", "o2", 1, domain.EventTypeOrderCreated, 100),
	)

	tx := e.db.Begin()
	defer tx.Rollback()
	_, err := e.events.TryLockEntity(context.Background(), tx, "o1")
	must(t, err)

	if !e.processNext(e.processor(e.orders)) {
		t.Fatal("a busy order must not block the others")
	}
	if e.order("o2").TotalCents != 100 {
		t.Fatal("o2 was not processed")
	}
}

func TestFailedEventIsRetriedThenDies(t *testing.T) {
	e := setup(t)
	r := &recorder{OrderService: e.orders, fail: func(event *domain.WebhookEvent) error {
		switch event.EventID {
		case "broken":
			return errors.New("boom")
		case "panic":
			panic("boom")
		}
		return nil
	}}
	p := e.processor(r)

	e.insert(0,
		event("broken", "o1", 1, domain.EventTypePaymentCaptured, 1000),
		event("next", "o1", 2, domain.EventTypePaymentCaptured, 1),
		event("panic", "o2", 1, domain.EventTypePaymentCaptured, 1000),
		event("next2", "o2", 2, domain.EventTypePaymentCaptured, 1),
	)

	e.config.Worker.BackoffBase = time.Minute
	for e.processNext(p) {
	}
	if count := e.count("status = 'pending' AND attempts = 0 AND event_id LIKE 'next%'"); count != 2 {
		t.Fatal("the next event must wait while the previous one is being retried")
	}

	e.config.Worker.BackoffBase = 0
	must(t, e.db.Exec("UPDATE webhook_events SET available_at = now()").Error)
	for e.processNext(p) {
	}
	if count := e.count("status = 'dead' AND attempts = 3 AND last_error LIKE '%boom%'"); count != 2 {
		t.Fatalf("expected 2 dead events, got %d", count)
	}

	// the changes of the failed event are rolled back, those of the next one are not
	for _, id := range []string{"o1", "o2"} {
		if paid := e.order(id).PaidCents; paid != 1 {
			t.Fatalf("%s: expected 1 paid, got %d", id, paid)
		}
	}
}

func TestInvalidPayloadIsNotRetried(t *testing.T) {
	e := setup(t)
	e.insert(0, event("e1", "o1", 1, domain.EventTypePaymentCaptured, -5))
	e.processNext(e.processor(e.orders))

	if count := e.count("status = 'dead' AND attempts = 1"); count != 1 {
		t.Fatal("expected the event to die at once")
	}
}

func TestCleanup(t *testing.T) {
	e := setup(t)
	for i := range 5 {
		e.insert(0, event(fmt.Sprintf("old-done-%d", i), "o1", i, domain.EventTypeOrderCreated, 1))
	}
	e.insert(0,
		event("old-dead", "o1", 6, domain.EventTypeOrderCreated, 1),
		event("old-pending", "o1", 7, domain.EventTypeOrderCreated, 1),
		event("fresh-done", "o1", 8, domain.EventTypeOrderCreated, 1),
	)
	must(t, e.db.Exec(`UPDATE webhook_events SET received_at = now() - interval '2 hours'`).Error)
	must(t, e.db.Exec(`UPDATE webhook_events SET status = 'done', processed_at = now() - interval '2 hours' WHERE event_id LIKE 'old-done%'`).Error)
	must(t, e.db.Exec(`UPDATE webhook_events SET status = 'dead', processed_at = now() - interval '2 hours' WHERE event_id = 'old-dead'`).Error)
	must(t, e.db.Exec(`UPDATE webhook_events SET status = 'done', processed_at = now() WHERE event_id = 'fresh-done'`).Error)

	deleted, err := cleaner.NewService(&e.config.Cleanup, e.log, e.events).Clean(context.Background())
	must(t, err)

	if deleted != 6 || e.count("event_id IN ('old-pending', 'fresh-done')") != 2 {
		t.Fatalf("deleted %d, left %d", deleted, e.count("true"))
	}
}
