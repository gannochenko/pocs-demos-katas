package main

import (
	"log/slog"
	"os"

	"gateway/internal/database"
	"gateway/internal/service/config"

	"github.com/pkg/errors"
)

func run(log *slog.Logger) error {
	configService := config.NewConfigService()
	if err := configService.LoadConfig(); err != nil {
		return errors.Wrap(err, "could not load config")
	}

	db := database.NewDatabase(configService.Config.Database.DSN, 1, log)
	closeDb, err := db.Connect()
	if err != nil {
		return errors.Wrap(err, "could not connect to database")
	}
	defer func() { _ = closeDb() }()

	return db.Migrate()
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(log); err != nil {
		log.Error("migration failed", "error", err.Error())
		os.Exit(1)
	}

	log.Info("migration completed")
}
