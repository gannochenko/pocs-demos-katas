package order

import (
	"context"

	"gateway/internal/database"
	"gateway/internal/domain"

	"github.com/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	session *gorm.DB
}

func New(session *gorm.DB) *Repository {
	return &Repository{session: session}
}

// Get returns nil if there is no such order.
func (r *Repository) Get(ctx context.Context, tx *gorm.DB, id string) (*domain.Order, error) {
	var order database.Order
	err := r.getRunner(tx).WithContext(ctx).Where("id = ?", id).First(&order).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "could not get order")
	}

	return &domain.Order{
		ID:            order.ID,
		Status:        domain.OrderStatus(order.Status),
		TotalCents:    order.TotalCents,
		PaidCents:     order.PaidCents,
		RefundedCents: order.RefundedCents,
		LastEventAt:   order.LastEventAt,
	}, nil
}

// Save overwrites the whole order, so the caller has to be in the critical section of the order.
func (r *Repository) Save(ctx context.Context, tx *gorm.DB, order *domain.Order) error {
	err := r.getRunner(tx).WithContext(ctx).
		Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&database.Order{
			ID:            order.ID,
			Status:        string(order.Status),
			TotalCents:    order.TotalCents,
			PaidCents:     order.PaidCents,
			RefundedCents: order.RefundedCents,
			LastEventAt:   order.LastEventAt,
		}).Error

	return errors.Wrap(err, "could not save order")
}

func (r *Repository) getRunner(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.session
}
