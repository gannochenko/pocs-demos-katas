package webhook_event

import (
	"context"
	"strings"
	"time"

	"gateway/internal/database"
	"gateway/internal/domain"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// Repository uses the clock of the database only, so the clocks of the gateway instances don't have to match.
type Repository struct {
	session *gorm.DB
}

func New(session *gorm.DB) *Repository {
	return &Repository{session: session}
}

// Insert stores the event and returns false if an event with such event_id is already there.
func (r *Repository) Insert(ctx context.Context, tx *gorm.DB, event *domain.WebhookEvent, delay time.Duration) (bool, error) {
	result := r.getRunner(tx).WithContext(ctx).Exec(`
		INSERT INTO webhook_events (event_id, entity_id, event_type, event_timestamp, payload, available_at)
		VALUES (?, ?, ?, ?, ?, now() + make_interval(secs => ?))
		ON CONFLICT (event_id) DO NOTHING`,
		event.EventID, event.EntityID, string(event.EventType), event.EventTimestamp, string(event.Payload), delay.Seconds(),
	)
	if result.Error != nil {
		// class 22, data exception: Postgres can't store such a value, e.g. \u0000 in a string
		var pgErr *pgconn.PgError
		if errors.As(result.Error, &pgErr) && strings.HasPrefix(pgErr.Code, "22") {
			return false, errors.Wrap(domain.ErrInvalidEvent, pgErr.Message)
		}

		return false, errors.Wrap(result.Error, "could not insert webhook event")
	}

	return result.RowsAffected == 1, nil
}

// ListReadyEntities returns the entities whose earliest pending event is ready to be processed.
func (r *Repository) ListReadyEntities(ctx context.Context, tx *gorm.DB, limit int) ([]string, error) {
	var entityIDs []string
	err := r.getRunner(tx).WithContext(ctx).Raw(`
		SELECT entity_id FROM (
			SELECT DISTINCT ON (entity_id) entity_id, available_at
			FROM webhook_events
			WHERE status = 'pending'
			ORDER BY entity_id, event_timestamp, event_id
		) heads
		WHERE available_at <= now()
		ORDER BY available_at
		LIMIT ?`, limit,
	).Scan(&entityIDs).Error
	if err != nil {
		return nil, errors.Wrap(err, "could not list ready entities")
	}

	return entityIDs, nil
}

// TryLockEntity enters the critical section of the entity without waiting. It is left when the transaction ends.
func (r *Repository) TryLockEntity(ctx context.Context, tx *gorm.DB, entityID string) (bool, error) {
	var locked bool
	err := tx.WithContext(ctx).
		Raw("SELECT pg_try_advisory_xact_lock(hashtextextended(?, 0))", entityID).
		Scan(&locked).Error
	if err != nil {
		return false, errors.Wrap(err, "could not lock entity")
	}

	return locked, nil
}

// GetNext returns the earliest pending event of the entity, or nil if there is none or it is not ready yet.
// Later events are never returned instead of it, that would break the order.
func (r *Repository) GetNext(ctx context.Context, tx *gorm.DB, entityID string) (*database.WebhookEvent, error) {
	var rows []struct {
		database.WebhookEvent
		Ready bool
	}
	// SKIP LOCKED only matters when the critical section is turned off
	err := tx.WithContext(ctx).Raw(`
		SELECT *, available_at <= now() AS ready
		FROM webhook_events
		WHERE entity_id = ? AND status = 'pending'
		ORDER BY event_timestamp, event_id
		LIMIT 1
		FOR UPDATE SKIP LOCKED`, entityID,
	).Scan(&rows).Error
	if err != nil {
		return nil, errors.Wrap(err, "could not get next event")
	}

	if len(rows) == 0 || !rows[0].Ready {
		return nil, nil
	}

	return &rows[0].WebhookEvent, nil
}

func (r *Repository) MarkDone(ctx context.Context, tx *gorm.DB, id int64) error {
	err := r.getRunner(tx).WithContext(ctx).Exec(`
		UPDATE webhook_events
		SET status = 'done', attempts = attempts + 1, last_error = NULL, processed_at = now()
		WHERE id = ?`, id,
	).Error

	return errors.Wrap(err, "could not mark event as done")
}

func (r *Repository) MarkDead(ctx context.Context, tx *gorm.DB, id int64, reason string) error {
	err := r.getRunner(tx).WithContext(ctx).Exec(`
		UPDATE webhook_events
		SET status = 'dead', attempts = attempts + 1, last_error = ?, processed_at = now()
		WHERE id = ?`, reason, id,
	).Error

	return errors.Wrap(err, "could not mark event as dead")
}

func (r *Repository) ScheduleRetry(ctx context.Context, tx *gorm.DB, id int64, reason string, delay time.Duration) error {
	err := r.getRunner(tx).WithContext(ctx).Exec(`
		UPDATE webhook_events
		SET attempts = attempts + 1, last_error = ?, available_at = now() + make_interval(secs => ?)
		WHERE id = ?`, reason, delay.Seconds(), id,
	).Error

	return errors.Wrap(err, "could not schedule retry")
}

// DeleteProcessed deletes up to limit events processed earlier than retention ago. Pending events are never deleted.
func (r *Repository) DeleteProcessed(ctx context.Context, tx *gorm.DB, retention time.Duration, limit int) (int64, error) {
	result := r.getRunner(tx).WithContext(ctx).Exec(`
		DELETE FROM webhook_events WHERE id IN (
			SELECT id FROM webhook_events
			WHERE status <> 'pending' AND processed_at < now() - make_interval(secs => ?)
			ORDER BY processed_at
			LIMIT ?
			FOR UPDATE SKIP LOCKED
		)`, retention.Seconds(), limit,
	)
	if result.Error != nil {
		return 0, errors.Wrap(result.Error, "could not delete processed events")
	}

	return result.RowsAffected, nil
}

func (r *Repository) getRunner(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.session
}
