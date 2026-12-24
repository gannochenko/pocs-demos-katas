package middleware

import (
	"gateway/internal/interfaces"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/pkg/errors"
)

func ObservabilityMiddleware(monitoringService interfaces.MonitoringService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			err := next(c)

			if err != nil {
				status := http.StatusInternalServerError

				var httpErr *echo.HTTPError
				if errors.As(err, &httpErr) {
					status = httpErr.Code
				}

				if status >= http.StatusInternalServerError {
					_ = monitoringService.AddInt64Counter(c.Request().Context(), "http", "http_errors", 1, "", "")
				}
			}

			_ = monitoringService.AddInt64Counter(c.Request().Context(), "http", "http_requests", 1, "", "")

			return err
		}
	}
}
