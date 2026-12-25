package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	echomiddleware "github.com/labstack/echo/v4/middleware"
	"github.com/pkg/errors"

	"api/internal/controller"
	"api/internal/middleware"
	"api/internal/service/config"
	"api/internal/service/token"
)

const shutdownTimeout = 10 * time.Second

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conf, err := config.Load()
	if err != nil {
		return errors.Wrap(err, "could not load config")
	}

	tokenService, err := token.NewService(ctx, conf.Token, log)
	if err != nil {
		return errors.Wrap(err, "could not create token service")
	}

	e := echo.New()
	e.HideBanner = true
	e.Server.ReadTimeout = 10 * time.Second
	e.Use(echomiddleware.Recover())

	// echo treats an empty list as "everyone", so without origins there is no CORS at all
	if len(conf.HTTP.AllowedOrigins) > 0 {
		e.Use(echomiddleware.CORSWithConfig(echomiddleware.CORSConfig{
			AllowOrigins: conf.HTTP.AllowedOrigins,
			AllowMethods: []string{http.MethodGet},
			AllowHeaders: []string{echo.HeaderAuthorization},
		}))
	}

	e.GET("/health", controller.Health)

	// everything under /v1 requires a token
	v1 := e.Group("/v1", middleware.Auth(tokenService, log))
	v1.GET("/me", controller.Me)

	failed := make(chan error, 1)
	go func() {
		if err := e.Start(conf.HTTP.Addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- errors.Wrap(err, "http server failed")
		}
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	return errors.Wrap(e.Shutdown(shutdownCtx), "could not shutdown http server")
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(log); err != nil {
		log.Error("the application has failed", "error", err.Error())
		os.Exit(1)
	}
}
