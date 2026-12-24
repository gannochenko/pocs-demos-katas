package repository

import (
	"gateway/internal/interfaces"
	"gateway/internal/repository/order"
	"gateway/internal/repository/webhook_event"

	"gorm.io/gorm"
)

type Factory struct {
	session                *gorm.DB
	webhookEventRepository interfaces.WebhookEventRepository
	orderRepository        interfaces.OrderRepository
}

func NewFactory(session *gorm.DB) *Factory {
	return &Factory{session: session}
}

func (f *Factory) GetWebhookEventRepository() interfaces.WebhookEventRepository {
	if f.webhookEventRepository == nil {
		f.webhookEventRepository = webhook_event.New(f.session)
	}
	return f.webhookEventRepository
}

func (f *Factory) GetOrderRepository() interfaces.OrderRepository {
	if f.orderRepository == nil {
		f.orderRepository = order.New(f.session)
	}
	return f.orderRepository
}
