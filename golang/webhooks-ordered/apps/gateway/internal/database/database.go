package database

import (
	_ "embed"
	"log/slog"
	"sync"
	"time"

	"github.com/pkg/errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

//go:embed schema.sql
var schema string

type Database struct {
	DB        *gorm.DB
	dsn       string
	maxConns  int
	logger    *slog.Logger
	closeOnce sync.Once
}

func NewDatabase(dsn string, maxConns int, logger *slog.Logger) *Database {
	return &Database{
		dsn:      dsn,
		maxConns: maxConns,
		logger:   logger,
	}
}

func (d *Database) Connect() (func() error, error) {
	db, err := gorm.Open(postgres.Open(d.dsn), &gorm.Config{
		Logger: gormlogger.New(slog.NewLogLogger(d.logger.Handler(), slog.LevelWarn), gormlogger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  gormlogger.Warn,
			IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, errors.Wrap(err, "failed to connect to database")
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, errors.Wrap(err, "failed to get database instance")
	}
	sqlDB.SetMaxOpenConns(d.maxConns)
	sqlDB.SetMaxIdleConns(d.maxConns)

	d.DB = db
	d.logger.Info("connected to database")

	return func() error {
		var closeErr error
		d.closeOnce.Do(func() {
			if err := sqlDB.Close(); err != nil {
				closeErr = errors.Wrap(err, "failed to close database connection")
				return
			}

			d.logger.Info("database connection closed")
		})
		return closeErr
	}, nil
}

func (d *Database) Migrate() error {
	return errors.Wrap(d.DB.Exec(schema).Error, "could not apply schema")
}
