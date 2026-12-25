package controller

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/pkg/errors"

	"api/internal/middleware"
)

func Health(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// Me returns the caller as the API sees it.
func Me(c echo.Context) error {
	identity, err := middleware.GetIdentity(c)
	if err != nil {
		return errors.Wrap(err, "could not get the caller")
	}

	return c.JSON(http.StatusOK, identity)
}
