package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gateway/internal/domain"
	webhooksV1 "gateway/internal/http/v1"
	"gateway/internal/interfaces"

	"github.com/labstack/echo/v4"
	"github.com/pkg/errors"
)

const (
	maxIDLength    = 255
	maxClockSkew   = 5 * time.Minute
	retryAfterSecs = "1"
)

// WebhooksHandler implements the ServerInterface
type WebhooksHandler struct {
	signatureService interfaces.SignatureService
	webhookService   interfaces.WebhookService
	orderService     interfaces.OrderService
}

// NewWebhooksHandler creates a new WebhooksHandler instance
func NewWebhooksHandler(
	signatureService interfaces.SignatureService,
	webhookService interfaces.WebhookService,
	orderService interfaces.OrderService,
) *WebhooksHandler {
	return &WebhooksHandler{
		signatureService: signatureService,
		webhookService:   webhookService,
		orderService:     orderService,
	}
}

// AcceptPaymentWebhook lets the caller go as soon as the event is stored. No business logic here.
func (h *WebhooksHandler) AcceptPaymentWebhook(ctx echo.Context, params webhooksV1.AcceptPaymentWebhookParams) error {
	// the signature covers the raw bytes, so they are read before any parsing
	body, err := io.ReadAll(ctx.Request().Body)
	if err != nil {
		var httpErr *echo.HTTPError
		if errors.As(err, &httpErr) {
			return httpErr // the body is too large
		}
		return echo.NewHTTPError(http.StatusBadRequest, "could not read body").SetInternal(err)
	}

	if err := h.signatureService.Verify(params.XWebhookTimestamp, params.XWebhookSignature, body); err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid signature").SetInternal(err)
	}

	var request webhooksV1.PaymentWebhookRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "malformed body").SetInternal(err)
	}

	event, err := toEvent(&request)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	if err := h.webhookService.AcceptWebhook(ctx.Request().Context(), event); err != nil {
		if errors.Is(err, domain.ErrInvalidEvent) {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid event").SetInternal(err)
		}

		// the event may or may not be stored: let the caller send it again, the deduplication takes care of the rest
		ctx.Response().Header().Set(echo.HeaderRetryAfter, retryAfterSecs)
		return echo.NewHTTPError(http.StatusServiceUnavailable, "could not store the event").SetInternal(err)
	}

	return ctx.JSON(http.StatusOK, webhooksV1.PaymentWebhookResponse{Message: "Webhook accepted"})
}

func (h *WebhooksHandler) GetOrder(ctx echo.Context, orderID string) error {
	order, err := h.orderService.GetOrder(ctx.Request().Context(), orderID)
	if err != nil {
		return errors.Wrap(err, "could not get order")
	}
	if order == nil {
		return echo.NewHTTPError(http.StatusNotFound, "order not found")
	}

	return ctx.JSON(http.StatusOK, webhooksV1.Order{
		Id:            order.ID,
		Status:        webhooksV1.OrderStatus(order.Status),
		TotalCents:    order.TotalCents,
		PaidCents:     order.PaidCents,
		RefundedCents: order.RefundedCents,
	})
}

func toEvent(request *webhooksV1.PaymentWebhookRequest) (*domain.WebhookEvent, error) {
	if request.EventId == "" || len(request.EventId) > maxIDLength {
		return nil, errors.Errorf("event_id is required and must not exceed %d bytes", maxIDLength)
	}

	if request.EntityId == "" || len(request.EntityId) > maxIDLength {
		return nil, errors.Errorf("entity_id is required and must not exceed %d bytes", maxIDLength)
	}

	if request.EventTimestamp.IsZero() {
		return nil, errors.New("event_timestamp is required")
	}

	if request.EventTimestamp.After(time.Now().Add(maxClockSkew)) {
		return nil, errors.New("event_timestamp must not be in the future")
	}

	eventType := domain.EventType(request.EventType)
	if !eventType.IsValid() {
		return nil, errors.New("event_type is unknown")
	}

	if request.Payload == nil {
		return nil, errors.New("payload is required")
	}

	payload, err := json.Marshal(request.Payload)
	if err != nil {
		return nil, errors.Wrap(err, "could not marshal payload")
	}

	return &domain.WebhookEvent{
		EventID:        request.EventId,
		EntityID:       request.EntityId,
		EventType:      eventType,
		EventTimestamp: request.EventTimestamp,
		Payload:        payload,
	}, nil
}
