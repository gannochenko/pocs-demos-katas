package cleaner

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gateway/internal/domain"
	"gateway/internal/interfaces"

	"lib/logger"
)

// Service periodically deletes old processed events. Several gateway instances may do it at the same time:
// they skip the rows locked by each other.
type Service struct {
	config                 *domain.CleanupConfig
	log                    *slog.Logger
	webhookEventRepository interfaces.WebhookEventRepository

	wg     sync.WaitGroup
	cancel context.CancelFunc
}

func NewService(config *domain.CleanupConfig, log *slog.Logger, webhookEventRepository interfaces.WebhookEventRepository) *Service {
	return &Service{config: config, log: log, webhookEventRepository: webhookEventRepository}
}

func (s *Service) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()

		ticker := time.NewTicker(s.config.Interval)
		defer ticker.Stop()

		for {
			deleted, err := s.Clean(ctx)
			if err != nil && ctx.Err() == nil {
				logger.Error(ctx, s.log, "could not clean up events", logger.F("error", err.Error()))
			}
			if deleted > 0 {
				logger.Info(ctx, s.log, "old events deleted", logger.F("count", deleted))
			}

			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

// Clean deletes in batches, so that no transaction gets long.
func (s *Service) Clean(ctx context.Context) (int64, error) {
	var total int64
	for {
		deleted, err := s.webhookEventRepository.DeleteProcessed(ctx, nil, s.config.Retention, s.config.BatchSize)
		total += deleted
		if err != nil || deleted < int64(s.config.BatchSize) {
			return total, err
		}
	}
}
