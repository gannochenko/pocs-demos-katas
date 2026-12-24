package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"gateway/internal/controller"
	webhooksV1Handlers "gateway/internal/controller/v1/webhooks"
	"gateway/internal/database"
	"gateway/internal/factory/service"
	webhooksV1 "gateway/internal/http/v1"
	"gateway/internal/middleware"
	"gateway/internal/service/config"
	"gateway/internal/service/monitoring"

	"github.com/labstack/echo/v4"
	echomiddleware "github.com/labstack/echo/v4/middleware"
	"github.com/pkg/errors"

	"lib/logger"
	libMiddleware "lib/middleware"
	"lib/util"
)

const shutdownTimeout = 10 * time.Second

func run(w io.Writer) error {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	log := slog.New(slog.NewJSONHandler(w, nil))

	configService := config.NewConfigService()
	if err := configService.LoadConfig(); err != nil {
		return errors.Wrap(err, "could not load config")
	}
	conf := configService.Config

	httpDB := database.NewDatabase(conf.Database.DSN, conf.Database.HTTPMaxConns, log)
	closeHTTPDB, err := httpDB.Connect()
	if err != nil {
		return errors.Wrap(err, "could not connect to database")
	}
	defer func() { _ = closeHTTPDB() }()

	// a connection per worker, and one for the cleaner
	backgroundDB := database.NewDatabase(conf.Database.DSN, conf.Worker.Count+1, log)
	closeBackgroundDB, err := backgroundDB.Connect()
	if err != nil {
		return errors.Wrap(err, "could not connect to database")
	}
	defer func() { _ = closeBackgroundDB() }()

	monitoringService := monitoring.NewService(configService)
	if err := monitoringService.Start(); err != nil {
		return errors.Wrap(err, "could not start monitoring service")
	}
	defer monitoringService.Stop()

	httpServices := service.NewFactory(httpDB.DB, conf, log, monitoringService)
	backgroundServices := service.NewFactory(backgroundDB.DB, conf, log, monitoringService)

	e := echo.New()
	e.HideBanner = true
	e.Server.ReadTimeout = 10 * time.Second

	e.HTTPErrorHandler = libMiddleware.ErrorHandler(log)
	e.Use(libMiddleware.LoggerMiddleware(log))
	e.Use(middleware.ObservabilityMiddleware(monitoringService))
	e.Use(echomiddleware.BodyLimit("1M"))

	// Register system endpoints
	healthHandler := controller.NewHealthHandler()
	e.GET("/health", healthHandler.Health)
	e.GET("/metrics", echo.WrapHandler(monitoringService.GetHandler()))

	webhooksV1.RegisterHandlers(e, webhooksV1Handlers.NewWebhooksHandler(
		httpServices.GetSignatureService(),
		httpServices.GetWebhookService(),
		httpServices.GetOrderService(),
	))

	processorService := backgroundServices.GetProcessorService()
	cleanerService := backgroundServices.GetCleanerService()

	err = util.Run(ctx, func() error {
		processorService.Start()
		cleanerService.Start()

		go func() {
			if err := e.Start(conf.HTTP.Addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
				cancel(errors.Wrap(err, "http server failed"))
			}
		}()

		return nil
	}, func() error {
		// first stop accepting webhooks, then let the workers finish what they have started
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancelShutdown()

		if err := e.Shutdown(shutdownCtx); err != nil {
			logger.Error(ctx, log, errors.Wrap(err, "could not shutdown echo server").Error())
		}

		processorService.Stop()
		cleanerService.Stop()

		return nil
	})
	if err != nil {
		return err
	}

	return context.Cause(ctx)
}

func main() {
	if err := run(os.Stdout); err != nil {
		logger.Error(context.Background(), slog.New(slog.NewJSONHandler(os.Stdout, nil)),
			"the application has failed", logger.F("error", err.Error()))

		os.Exit(1)
	}
}
