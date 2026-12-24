package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"

	"lib/logger"
)

func ErrorHandler(log *slog.Logger) echo.HTTPErrorHandler {
	return func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}

		var (
			code = http.StatusInternalServerError
			// Avoid leaking internal error messages to the client
			msg any = "Internal server error"
		)

		var httpErr *echo.HTTPError
		if errors.As(err, &httpErr) {
			code = httpErr.Code
			if code < http.StatusInternalServerError {
				msg = httpErr.Message
			} else if code != http.StatusInternalServerError {
				msg = http.StatusText(code)
			}
		}

		if err := c.JSON(code, map[string]any{"error": msg}); err != nil {
			logger.Error(c.Request().Context(), log, err.Error())
		}
	}
}
