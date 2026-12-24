package interfaces

import (
	"context"
	"net/http"

	"gateway/internal/domain"

	otelMetric "go.opentelemetry.io/otel/metric"
	"gorm.io/gorm"
)

type ConfigService interface {
	LoadConfig() error
	GetConfig() *domain.Config
}

// MonitoringService defines the interface for monitoring and metrics operations
type MonitoringService interface {
	Start() error
	Stop()
	GetHandler() http.Handler
	AddInt64Counter(ctx context.Context, meterName string, counterName string, value int64, labelName, labelValue string) error
	RecordInt64Gauge(ctx context.Context, meterName string, counterName string, value int64, labelName, labelValue string, options ...otelMetric.Int64GaugeOption) error
	RecordInt64Histogram(ctx context.Context, meterName string, counterName string, value int64, labelName, labelValue string, options ...otelMetric.Int64HistogramOption) error
}

type SignatureService interface {
	Verify(timestamp, signature string, body []byte) error
}

type WebhookService interface {
	// AcceptWebhook stores the event for the workers. It never waits for the processing.
	AcceptWebhook(ctx context.Context, event *domain.WebhookEvent) error
}

type OrderService interface {
	// GetOrder returns nil if there is no such order.
	GetOrder(ctx context.Context, id string) (*domain.Order, error)
	// ApplyEvent has to be called in the critical section of the order.
	ApplyEvent(ctx context.Context, tx *gorm.DB, event *domain.WebhookEvent) error
}

// BackgroundService runs until Stop, which waits for the work in progress.
type BackgroundService interface {
	Start()
	Stop()
}
