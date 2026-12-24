// The sender plays the payment provider: it signs the events, shuffles them, duplicates some, and sends them
// in parallel. Then it checks that every order has ended up in the expected state.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	webhooksV1 "gateway/internal/http/v1"
	"gateway/internal/service/config"
	"gateway/internal/service/signature"

	"github.com/google/uuid"
	"github.com/pkg/errors"
)

const (
	payments     = 10
	paymentCents = 1000
	refundCents  = 500
	maxSends     = 5
)

type sender struct {
	client *http.Client
	url    string
	secret string
}

type scenario struct {
	events   []webhooksV1.PaymentWebhookRequest
	expected webhooksV1.Order
}

// newScenario: an order is paid in several parts, then either shipped, or refunded and cancelled.
// In the latter case it is also "shipped" after the cancellation, which must have no effect.
func newScenario(cancelled bool) scenario {
	id := "ORD-" + uuid.NewString()[:8]
	timestamp := time.Now().Add(-time.Minute)
	s := scenario{}

	add := func(eventType webhooksV1.PaymentWebhookRequestEventType, amount int64) {
		payload := map[string]any{}
		if amount > 0 {
			payload["amount_cents"] = amount
		}
		timestamp = timestamp.Add(time.Second)
		s.events = append(s.events, webhooksV1.PaymentWebhookRequest{
			EventId:        uuid.NewString(),
			EntityId:       id,
			EventTimestamp: timestamp,
			EventType:      eventType,
			Payload:        payload,
		})
	}

	s.expected = webhooksV1.Order{Id: id, Status: "shipped", TotalCents: payments * paymentCents, PaidCents: payments * paymentCents}

	add("order.created", payments*paymentCents)
	for range payments {
		add("payment.captured", paymentCents)
	}
	if cancelled {
		add("payment.refunded", refundCents)
		add("order.cancelled", 0)
		s.expected.Status = "cancelled"
		s.expected.RefundedCents = refundCents
	}
	add("order.shipped", 0)

	return s
}

func (s *sender) send(event webhooksV1.PaymentWebhookRequest) error {
	body, err := json.Marshal(event)
	if err != nil {
		return errors.Wrap(err, "could not marshal event")
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	request, err := http.NewRequest(http.MethodPost, s.url+"/v1/payments/webhooks", bytes.NewReader(body))
	if err != nil {
		return errors.Wrap(err, "could not create request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Webhook-Timestamp", timestamp)
	request.Header.Set("X-Webhook-Signature", signature.Sign(s.secret, timestamp, body))

	response, err := s.client.Do(request)
	if err != nil {
		return errors.Wrap(err, "could not send event")
	}
	defer func() { _ = response.Body.Close() }()

	text, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		return errors.Errorf("unexpected status %d: %s", response.StatusCode, text)
	}

	return nil
}

func (s *sender) getOrder(id string) (order webhooksV1.Order, err error) {
	response, err := s.client.Get(s.url + "/v1/orders/" + id)
	if err != nil {
		return order, errors.Wrap(err, "could not get order")
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode == http.StatusNotFound {
		return order, nil
	}
	if response.StatusCode != http.StatusOK {
		return order, errors.Errorf("unexpected status %d", response.StatusCode)
	}

	return order, errors.Wrap(json.NewDecoder(response.Body).Decode(&order), "could not decode order")
}

func run() error {
	url := flag.String("url", "http://localhost:2024", "gateway url")
	orders := flag.Int("orders", 50, "number of orders")
	concurrency := flag.Int("concurrency", 20, "number of parallel requests")
	timeout := flag.Duration("timeout", 30*time.Second, "how long to wait for the orders to be processed")
	flag.Parse()

	configService := config.NewConfigService()
	if err := configService.LoadConfig(); err != nil {
		return errors.Wrap(err, "could not load config")
	}

	s := &sender{
		client: &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{MaxIdleConnsPerHost: *concurrency},
		},
		url:    *url,
		secret: configService.Config.Webhook.Secrets[0],
	}

	scenarios := make([]scenario, *orders)
	var queue []webhooksV1.PaymentWebhookRequest
	unique := 0
	for i := range scenarios {
		scenarios[i] = newScenario(i%2 == 1)
		unique += len(scenarios[i].events)
		for _, event := range scenarios[i].events {
			for range 1 + rand.IntN(2) {
				queue = append(queue, event)
			}
		}
	}
	rand.Shuffle(len(queue), func(i, j int) { queue[i], queue[j] = queue[j], queue[i] })

	fmt.Printf("sending %d events of %d orders, plus %d duplicates\n", unique, *orders, len(queue)-unique)

	start := time.Now()
	latencies, err := s.sendAll(queue, *concurrency)
	if err != nil {
		return err
	}

	slices.Sort(latencies)
	fmt.Printf("sent in %s, response time: p50 %s, p99 %s, max %s\n",
		time.Since(start).Round(time.Millisecond),
		latencies[len(latencies)/2].Round(time.Microsecond),
		latencies[len(latencies)*99/100].Round(time.Microsecond),
		latencies[len(latencies)-1].Round(time.Microsecond),
	)

	return s.check(scenarios, *timeout)
}

func (s *sender) sendAll(queue []webhooksV1.PaymentWebhookRequest, concurrency int) ([]time.Duration, error) {
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		latencies = make([]time.Duration, 0, len(queue))
		firstErr  error
		events    = make(chan webhooksV1.PaymentWebhookRequest)
	)

	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for event := range events {
				var (
					err     error
					latency time.Duration
				)
				for attempt := range maxSends {
					time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
					start := time.Now()
					err = s.send(event)
					latency = time.Since(start)
					if err == nil {
						break
					}
				}

				mu.Lock()
				latencies = append(latencies, latency)
				if err != nil && firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}()
	}

	for _, event := range queue {
		events <- event
	}
	close(events)
	wg.Wait()

	return latencies, firstErr
}

func (s *sender) check(scenarios []scenario, timeout time.Duration) error {
	start := time.Now()
	for {
		var mismatches []string
		for _, scenario := range scenarios {
			actual, err := s.getOrder(scenario.expected.Id)
			if err != nil {
				return err
			}
			if actual != scenario.expected {
				mismatches = append(mismatches, fmt.Sprintf("  expected %+v\n  actual   %+v", scenario.expected, actual))
			}
		}

		if len(mismatches) == 0 {
			fmt.Printf("OK: all %d orders are correct, waited for %s\n", len(scenarios), time.Since(start).Round(time.Millisecond))
			return nil
		}

		if time.Since(start) > timeout {
			for _, mismatch := range mismatches[:min(3, len(mismatches))] {
				fmt.Println(mismatch)
			}
			return errors.Errorf("%d of %d orders are wrong after %s", len(mismatches), len(scenarios), timeout)
		}

		time.Sleep(500 * time.Millisecond)
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Println("FAILED:", err)
		os.Exit(1)
	}
}
