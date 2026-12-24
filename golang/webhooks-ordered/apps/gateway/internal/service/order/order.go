package order

import (
	"context"
	"time"

	"gateway/internal/domain"
	"gateway/internal/interfaces"

	"gorm.io/gorm"
)

type Service struct {
	config          *domain.WorkerConfig
	orderRepository interfaces.OrderRepository
}

func NewService(config *domain.WorkerConfig, orderRepository interfaces.OrderRepository) *Service {
	return &Service{config: config, orderRepository: orderRepository}
}

func (s *Service) GetOrder(ctx context.Context, id string) (*domain.Order, error) {
	return s.orderRepository.Get(ctx, nil, id)
}

// ApplyEvent is a read-modify-write: without the critical section parallel events overwrite each other's changes.
func (s *Service) ApplyEvent(ctx context.Context, tx *gorm.DB, event *domain.WebhookEvent) error {
	order, err := s.orderRepository.Get(ctx, tx, event.EntityID)
	if err != nil {
		return err
	}
	if order == nil {
		order = domain.NewOrder(event.EntityID)
	}

	if s.config.ProcessingDelay > 0 {
		time.Sleep(s.config.ProcessingDelay)
	}

	if err := order.Apply(event); err != nil {
		return err
	}

	return s.orderRepository.Save(ctx, tx, order)
}
