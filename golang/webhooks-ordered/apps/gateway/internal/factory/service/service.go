package service

import (
	"log/slog"

	"gateway/internal/domain"
	"gateway/internal/factory/repository"
	"gateway/internal/interfaces"
	"gateway/internal/service/cleaner"
	"gateway/internal/service/order"
	"gateway/internal/service/processor"
	"gateway/internal/service/signature"
	"gateway/internal/service/webhook"

	"gorm.io/gorm"
)

// Factory is created per connection pool: one for the HTTP handlers and another one for the background work,
// so that busy workers can't leave the handlers without a connection.
type Factory struct {
	db                *gorm.DB
	config            *domain.Config
	log               *slog.Logger
	repositoryFactory *repository.Factory
	monitoringService interfaces.MonitoringService

	signatureService interfaces.SignatureService
	webhookService   interfaces.WebhookService
	orderService     interfaces.OrderService
	processorService interfaces.BackgroundService
	cleanerService   interfaces.BackgroundService
}

func NewFactory(db *gorm.DB, config *domain.Config, log *slog.Logger, monitoringService interfaces.MonitoringService) *Factory {
	return &Factory{
		db:                db,
		config:            config,
		log:               log,
		repositoryFactory: repository.NewFactory(db),
		monitoringService: monitoringService,
	}
}

func (f *Factory) GetSignatureService() interfaces.SignatureService {
	if f.signatureService == nil {
		f.signatureService = signature.NewService(&f.config.Webhook)
	}
	return f.signatureService
}

func (f *Factory) GetWebhookService() interfaces.WebhookService {
	if f.webhookService == nil {
		f.webhookService = webhook.NewService(f.config, f.repositoryFactory.GetWebhookEventRepository(), f.monitoringService)
	}
	return f.webhookService
}

func (f *Factory) GetOrderService() interfaces.OrderService {
	if f.orderService == nil {
		f.orderService = order.NewService(&f.config.Worker, f.repositoryFactory.GetOrderRepository())
	}
	return f.orderService
}

func (f *Factory) GetProcessorService() interfaces.BackgroundService {
	if f.processorService == nil {
		f.processorService = processor.NewService(
			f.db, &f.config.Worker, f.log,
			f.repositoryFactory.GetWebhookEventRepository(), f.GetOrderService(), f.monitoringService,
		)
	}
	return f.processorService
}

func (f *Factory) GetCleanerService() interfaces.BackgroundService {
	if f.cleanerService == nil {
		f.cleanerService = cleaner.NewService(&f.config.Cleanup, f.log, f.repositoryFactory.GetWebhookEventRepository())
	}
	return f.cleanerService
}
