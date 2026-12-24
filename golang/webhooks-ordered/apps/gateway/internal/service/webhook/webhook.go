package webhook

import (
	"context"

	"gateway/internal/domain"
	"gateway/internal/interfaces"

	"github.com/pkg/errors"
)

type Service struct {
	config                 *domain.Config
	webhookEventRepository interfaces.WebhookEventRepository
	monitoringService      interfaces.MonitoringService
}

func NewService(
	config *domain.Config,
	webhookEventRepository interfaces.WebhookEventRepository,
	monitoringService interfaces.MonitoringService,
) *Service {
	return &Service{
		config:                 config,
		webhookEventRepository: webhookEventRepository,
		monitoringService:      monitoringService,
	}
}

// AcceptWebhook is a single INSERT. When it returns nil the event is committed, and the caller may forget about it.
func (s *Service) AcceptWebhook(ctx context.Context, event *domain.WebhookEvent) error {
	ctx, cancel := context.WithTimeout(ctx, s.config.Webhook.InsertTimeout)
	defer cancel()

	inserted, err := s.webhookEventRepository.Insert(ctx, nil, event, s.config.Worker.OrderingWindow)
	if err != nil {
		return errors.Wrap(err, "could not store webhook event")
	}

	result := "accepted"
	if !inserted {
		result = "duplicate"
	}
	_ = s.monitoringService.AddInt64Counter(ctx, "webhooks", "webhooks_received", 1, "result", result)

	return nil
}
