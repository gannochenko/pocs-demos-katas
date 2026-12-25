package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/pkg/errors"

	"api/internal/domain"
)

const identityKey = "identity"

type TokenVerifier interface {
	Verify(ctx context.Context, raw string) (*domain.Identity, error)
}

// Auth lets a request through only with a valid "Authorization: Bearer <token>" header.
func Auth(verifier TokenVerifier, log *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			scheme, raw, _ := strings.Cut(c.Request().Header.Get(echo.HeaderAuthorization), " ")
			if !strings.EqualFold(scheme, "Bearer") || raw == "" {
				return unauthorized(c)
			}

			identity, err := verifier.Verify(c.Request().Context(), raw)
			if err != nil {
				// the reason is for us, not for the caller
				log.InfoContext(c.Request().Context(), "token rejected", "error", err.Error())
				return unauthorized(c)
			}

			c.Set(identityKey, identity)

			return next(c)
		}
	}
}

func unauthorized(c echo.Context) error {
	c.Response().Header().Set(echo.HeaderWWWAuthenticate, "Bearer")
	return echo.NewHTTPError(http.StatusUnauthorized)
}

// GetIdentity returns the caller. It fails if the route is not behind Auth.
func GetIdentity(c echo.Context) (*domain.Identity, error) {
	identity, ok := c.Get(identityKey).(*domain.Identity)
	if !ok {
		return nil, errors.New("no identity in the context")
	}

	return identity, nil
}
