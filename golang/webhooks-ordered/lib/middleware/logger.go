package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"lib/ctx"
	"lib/logger"
)

func LoggerMiddleware(log *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()

			operationID := uuid.New().String()

			ctx := ctx.WithOperationID(c.Request().Context(), operationID)
			c.SetRequest(c.Request().WithContext(ctx))

			c.Response().Header().Set("X-Operation-ID", operationID)

			err := next(c)

			fields := []*logger.Field{
				logger.F("method", c.Request().Method),
				logger.F("path", c.Request().URL.Path),
				logger.F("duration_ms", time.Since(start).Milliseconds()),
			}

			if err != nil {
				status := http.StatusInternalServerError

				var httpErr *echo.HTTPError
				if errors.As(err, &httpErr) {
					status = httpErr.Code
				}

				getLoggerByHTTPCode(status)(ctx, log, "HTTP request failed",
					append(fields, logger.F("status", status), logger.F("error", err.Error()))...)
			} else {
				logger.Info(ctx, log, "HTTP request processed",
					append(fields, logger.F("status", c.Response().Status))...)
			}

			return err
		}
	}
}

func getLoggerByHTTPCode(status int) logger.LoggerFn {
	switch {
	case status >= 500:
		return logger.Error
	case status >= 400:
		return logger.Warning
	default:
		return logger.Info
	}
}
