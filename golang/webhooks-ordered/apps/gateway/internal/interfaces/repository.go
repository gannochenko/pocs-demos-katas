package interfaces

import (
	"context"
	"time"

	"gateway/internal/database"
	"gateway/internal/domain"

	"gorm.io/gorm"
)

type WebhookEventRepository interface {
	Insert(ctx context.Context, tx *gorm.DB, event *domain.WebhookEvent, delay time.Duration) (bool, error)
	ListReadyEntities(ctx context.Context, tx *gorm.DB, limit int) ([]string, error)
	TryLockEntity(ctx context.Context, tx *gorm.DB, entityID string) (bool, error)
	GetNext(ctx context.Context, tx *gorm.DB, entityID string) (*database.WebhookEvent, error)
	MarkDone(ctx context.Context, tx *gorm.DB, id int64) error
	MarkDead(ctx context.Context, tx *gorm.DB, id int64, reason string) error
	ScheduleRetry(ctx context.Context, tx *gorm.DB, id int64, reason string, delay time.Duration) error
	DeleteProcessed(ctx context.Context, tx *gorm.DB, retention time.Duration, limit int) (int64, error)
}

type OrderRepository interface {
	Get(ctx context.Context, tx *gorm.DB, id string) (*domain.Order, error)
	Save(ctx context.Context, tx *gorm.DB, order *domain.Order) error
}
