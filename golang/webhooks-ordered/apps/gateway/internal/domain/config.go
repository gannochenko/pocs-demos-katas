package domain

import (
	"time"

	"github.com/pkg/errors"
)

type HTTPConfig struct {
	Addr string `envconfig:"ADDR" default:":2024"`
}

type ServiceConfig struct {
	Name    string `envconfig:"NAME" default:"webhooks-gateway"`
	Version string `envconfig:"VERSION" default:"1.0.0"`
}

type DatabaseConfig struct {
	DSN string `envconfig:"DSN" default:"host=localhost port=5433 user=admin password=admin dbname=webhooks sslmode=disable"`
	// HTTPMaxConns limits the pool of the HTTP handlers. The workers have a pool of their own.
	HTTPMaxConns int `envconfig:"HTTP_MAX_CONNS" default:"10"`
}

type WebhookConfig struct {
	// Secrets are all accepted at the same time, which allows to rotate them without downtime.
	Secrets            []string      `envconfig:"SECRETS"`
	SignatureTolerance time.Duration `envconfig:"SIGNATURE_TOLERANCE" default:"5m"`
	InsertTimeout      time.Duration `envconfig:"INSERT_TIMEOUT" default:"2s"`
}

type WorkerConfig struct {
	Count        int           `envconfig:"COUNT" default:"8"`
	PollInterval time.Duration `envconfig:"POLL_INTERVAL" default:"200ms"`
	// OrderingWindow is how long an event waits for the earlier ones to arrive.
	OrderingWindow time.Duration `envconfig:"ORDERING_WINDOW" default:"3s"`
	MaxAttempts    int           `envconfig:"MAX_ATTEMPTS" default:"5"`
	BackoffBase    time.Duration `envconfig:"BACKOFF_BASE" default:"1s"`
	BackoffMax     time.Duration `envconfig:"BACKOFF_MAX" default:"1m"`
	ProcessTimeout time.Duration `envconfig:"PROCESS_TIMEOUT" default:"30s"`

	// LockEnabled turns the critical section off, for demonstration only.
	LockEnabled bool `envconfig:"LOCK_ENABLED" default:"true"`
	// ProcessingDelay is a pause between reading and writing an order, for demonstration only.
	ProcessingDelay time.Duration `envconfig:"PROCESSING_DELAY" default:"0"`
}

type CleanupConfig struct {
	Interval time.Duration `envconfig:"INTERVAL" default:"1m"`
	// Retention is also the deduplication window: keep it longer than the provider keeps redelivering.
	Retention time.Duration `envconfig:"RETENTION" default:"72h"`
	BatchSize int           `envconfig:"BATCH_SIZE" default:"1000"`
}

type Config struct {
	HTTP     HTTPConfig     `envconfig:"HTTP"`
	Service  ServiceConfig  `envconfig:"SERVICE"`
	Database DatabaseConfig `envconfig:"DATABASE"`
	Webhook  WebhookConfig  `envconfig:"WEBHOOK"`
	Worker   WorkerConfig   `envconfig:"WORKER"`
	Cleanup  CleanupConfig  `envconfig:"CLEANUP"`
}

func (c *Config) Validate() error {
	// an empty secret would make the signature forgeable by anyone
	if len(c.Webhook.Secrets) == 0 {
		return errors.New("at least one webhook secret is required")
	}
	for _, secret := range c.Webhook.Secrets {
		if secret == "" {
			return errors.New("webhook secret must not be empty")
		}
	}

	if c.Database.HTTPMaxConns < 1 || c.Worker.Count < 1 || c.Worker.MaxAttempts < 1 || c.Cleanup.BatchSize < 1 {
		return errors.New("connection, worker, attempt and batch limits must be positive")
	}

	if c.Webhook.InsertTimeout <= 0 || c.Worker.PollInterval <= 0 || c.Worker.ProcessTimeout <= 0 ||
		c.Cleanup.Interval <= 0 || c.Cleanup.Retention <= 0 {
		return errors.New("timeouts, intervals and retention must be positive")
	}

	return nil
}
