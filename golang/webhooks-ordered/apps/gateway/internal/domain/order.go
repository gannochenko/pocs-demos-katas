package domain

import (
	"time"

	"github.com/pkg/errors"
)

type OrderStatus string

const (
	OrderStatusPending   OrderStatus = "pending"
	OrderStatusPaid      OrderStatus = "paid"
	OrderStatusShipped   OrderStatus = "shipped"
	OrderStatusCancelled OrderStatus = "cancelled"
)

// ErrOrderNotPaid is temporary: the payment may still be on its way.
var ErrOrderNotPaid = errors.New("order is not paid")

type Order struct {
	ID            string
	Status        OrderStatus
	TotalCents    int64
	PaidCents     int64
	RefundedCents int64
	LastEventAt   *time.Time
}

func NewOrder(id string) *Order {
	return &Order{ID: id, Status: OrderStatusPending}
}

// Apply changes the order according to the event. Events may come late, after newer ones, therefore:
//   - money always counts, whatever the status is;
//   - shipped and cancelled are final, no event moves an order out of them.
func (o *Order) Apply(event *WebhookEvent) error {
	switch event.EventType {
	case EventTypeOrderCreated:
		amount, err := event.Amount()
		if err != nil {
			return err
		}
		o.TotalCents = amount
	case EventTypePaymentCaptured:
		amount, err := event.Amount()
		if err != nil {
			return err
		}
		o.PaidCents += amount
	case EventTypePaymentRefunded:
		amount, err := event.Amount()
		if err != nil {
			return err
		}
		o.RefundedCents += amount
	case EventTypeOrderShipped:
		if !o.isFinal() {
			if o.Status != OrderStatusPaid {
				return ErrOrderNotPaid
			}
			o.Status = OrderStatusShipped
		}
	case EventTypeOrderCancelled:
		if !o.isFinal() {
			o.Status = OrderStatusCancelled
		}
	default:
		return errors.Wrapf(ErrInvalidEvent, "unknown event type %q", event.EventType)
	}

	if !o.isFinal() {
		o.Status = OrderStatusPending
		if o.TotalCents > 0 && o.PaidCents-o.RefundedCents >= o.TotalCents {
			o.Status = OrderStatusPaid
		}
	}

	if o.LastEventAt == nil || event.EventTimestamp.After(*o.LastEventAt) {
		timestamp := event.EventTimestamp
		o.LastEventAt = &timestamp
	}

	return nil
}

func (o *Order) isFinal() bool {
	return o.Status == OrderStatusShipped || o.Status == OrderStatusCancelled
}
