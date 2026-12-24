package database

import "time"

type WebhookEventStatus string

const (
	WebhookEventStatusPending WebhookEventStatus = "pending"
	WebhookEventStatusDone    WebhookEventStatus = "done"
	WebhookEventStatusDead    WebhookEventStatus = "dead"
)

type WebhookEvent struct {
	ID             int64 `gorm:"primaryKey"`
	EventID        string
	EntityID       string
	EventType      string
	EventTimestamp time.Time
	Payload        string `gorm:"type:jsonb"`
	Status         WebhookEventStatus
	Attempts       int
	LastError      *string
	AvailableAt    time.Time
	ReceivedAt     time.Time
	ProcessedAt    *time.Time
}
