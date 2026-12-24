package processor

import (
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"gateway/internal/database"
	"gateway/internal/domain"
	"gateway/internal/interfaces"

	"github.com/pkg/errors"
	"gorm.io/gorm"

	"lib/logger"
)

// candidates is how many ready entities a worker looks at before it gives up until the next poll.
const candidates = 32

// Service is a pool of workers. Each one takes a ready entity, enters its critical section, and processes
// its earliest event, all in one transaction.
type Service struct {
	db                     *gorm.DB
	config                 *domain.WorkerConfig
	log                    *slog.Logger
	webhookEventRepository interfaces.WebhookEventRepository
	orderService           interfaces.OrderService
	monitoringService      interfaces.MonitoringService

	wg     sync.WaitGroup
	cancel context.CancelFunc
}

func NewService(
	db *gorm.DB,
	config *domain.WorkerConfig,
	log *slog.Logger,
	webhookEventRepository interfaces.WebhookEventRepository,
	orderService interfaces.OrderService,
	monitoringService interfaces.MonitoringService,
) *Service {
	return &Service{
		db:                     db,
		config:                 config,
		log:                    log,
		webhookEventRepository: webhookEventRepository,
		orderService:           orderService,
		monitoringService:      monitoringService,
	}
}

func (s *Service) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel

	if !s.config.LockEnabled {
		logger.Warning(ctx, s.log, "the critical section is turned off, orders WILL get corrupted")
	}

	for range s.config.Count {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.work(ctx)
		}()
	}
}

func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

func (s *Service) work(ctx context.Context) {
	for ctx.Err() == nil {
		// not cancelled by Stop: an event in progress is finished, not abandoned
		processCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.config.ProcessTimeout)
		processed, err := s.ProcessNext(processCtx)
		cancel()

		if err != nil {
			logger.Error(ctx, s.log, "could not process next event", logger.F("error", err.Error()))
		}

		if err != nil || !processed {
			// jitter, so that the workers don't poll in step
			pause := s.config.PollInterval/2 + rand.N(s.config.PollInterval)
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	}
}

// ProcessNext processes one event and returns false if there was nothing to do.
func (s *Service) ProcessNext(ctx context.Context) (bool, error) {
	entityIDs, err := s.webhookEventRepository.ListReadyEntities(ctx, nil, candidates)
	if err != nil {
		return false, err
	}

	// otherwise all the workers would fight for the first one
	rand.Shuffle(len(entityIDs), func(i, j int) {
		entityIDs[i], entityIDs[j] = entityIDs[j], entityIDs[i]
	})

	for _, entityID := range entityIDs {
		processed, err := s.processEntity(ctx, entityID)
		if err != nil {
			return false, errors.Wrapf(err, "could not process entity %q", entityID)
		}
		if processed {
			return true, nil
		}
	}

	return false, nil
}

func (s *Service) processEntity(ctx context.Context, entityID string) (bool, error) {
	var event *database.WebhookEvent
	result := ""

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if s.config.LockEnabled {
			locked, err := s.webhookEventRepository.TryLockEntity(ctx, tx, entityID)
			if err != nil {
				return err
			}
			if !locked {
				return nil // another worker is on it
			}
		}

		// Read the event only now, inside of the critical section: the entity list may be outdated already.
		// The isolation level is READ COMMITTED, so this query sees what the previous lock holder has committed.
		var err error
		event, err = s.webhookEventRepository.GetNext(ctx, tx, entityID)
		if err != nil || event == nil {
			return err
		}

		if applyErr := s.apply(ctx, tx, event); applyErr != nil {
			result, err = s.fail(ctx, tx, event, applyErr)
			return err
		}

		result = "done"
		return s.webhookEventRepository.MarkDone(ctx, tx, event.ID)
	})
	if err != nil {
		return false, errors.Wrap(err, "transaction failed")
	}

	if event == nil {
		return false, nil
	}

	_ = s.monitoringService.AddInt64Counter(ctx, "webhooks", "webhooks_processed", 1, "result", result)

	return true, nil
}

// apply runs the business logic in a savepoint: if it fails, its changes are undone,
// but the transaction stays alive to record the failure.
func (s *Service) apply(ctx context.Context, tx *gorm.DB, event *database.WebhookEvent) error {
	return tx.Transaction(func(tx *gorm.DB) (err error) {
		// a poisonous event must not take the whole gateway down
		defer func() {
			if r := recover(); r != nil {
				err = errors.Errorf("panic: %v", r)
			}
		}()

		return s.orderService.ApplyEvent(ctx, tx, &domain.WebhookEvent{
			EventID:        event.EventID,
			EntityID:       event.EntityID,
			EventType:      domain.EventType(event.EventType),
			EventTimestamp: event.EventTimestamp,
			Payload:        json.RawMessage(event.Payload),
		})
	})
}

func (s *Service) fail(ctx context.Context, tx *gorm.DB, event *database.WebhookEvent, reason error) (string, error) {
	attempt := event.Attempts + 1
	fields := []*logger.Field{
		logger.F("event_id", event.EventID),
		logger.F("entity_id", event.EntityID),
		logger.F("attempt", attempt),
		logger.F("error", reason.Error()),
	}

	if attempt >= s.config.MaxAttempts || errors.Is(reason, domain.ErrInvalidEvent) {
		logger.Error(ctx, s.log, "event is dead", fields...)
		return "dead", s.webhookEventRepository.MarkDead(ctx, tx, event.ID, reason.Error())
	}

	logger.Warning(ctx, s.log, "event failed, will retry", fields...)
	return "retry", s.webhookEventRepository.ScheduleRetry(ctx, tx, event.ID, reason.Error(), s.backoff(attempt))
}

func (s *Service) backoff(attempt int) time.Duration {
	delay := s.config.BackoffBase
	for i := 1; i < attempt && delay < s.config.BackoffMax; i++ {
		delay *= 2
	}

	return min(delay, s.config.BackoffMax)
}
