package domain

import (
	"encoding/json"
	"time"

	"github.com/pkg/errors"
)

type EventType string

const (
	EventTypeOrderCreated    EventType = "order.created"
	EventTypePaymentCaptured EventType = "payment.captured"
	EventTypePaymentRefunded EventType = "payment.refunded"
	EventTypeOrderShipped    EventType = "order.shipped"
	EventTypeOrderCancelled  EventType = "order.cancelled"
)

func (t EventType) IsValid() bool {
	switch t {
	case EventTypeOrderCreated, EventTypePaymentCaptured, EventTypePaymentRefunded,
		EventTypeOrderShipped, EventTypeOrderCancelled:
		return true
	}

	return false
}

var (
	ErrInvalidSignature = errors.New("invalid signature")
	// ErrInvalidEvent means that sending or processing the same event again can't succeed.
	ErrInvalidEvent = errors.New("invalid event")
)

type WebhookEvent struct {
	EventID        string
	EntityID       string
	EventType      EventType
	EventTimestamp time.Time
	Payload        json.RawMessage
}

type AmountPayload struct {
	AmountCents int64 `json:"amount_cents"`
}

func (e *WebhookEvent) Amount() (int64, error) {
	var payload AmountPayload
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return 0, errors.Wrapf(ErrInvalidEvent, "could not parse payload: %s", err)
	}
	if payload.AmountCents <= 0 {
		return 0, errors.Wrap(ErrInvalidEvent, "amount_cents must be positive")
	}

	return payload.AmountCents, nil
}
