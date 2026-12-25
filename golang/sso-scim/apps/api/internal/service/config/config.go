package config

import (
	"github.com/kelseyhightower/envconfig"
	"github.com/pkg/errors"

	"api/internal/domain"
)

func Load() (*domain.Config, error) {
	var config domain.Config
	if err := envconfig.Process("API", &config); err != nil {
		return nil, errors.Wrap(err, "could not read environment")
	}

	if err := config.Validate(); err != nil {
		return nil, errors.Wrap(err, "invalid config")
	}

	return &config, nil
}
