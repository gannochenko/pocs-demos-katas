package config

import (
	"sync"

	"github.com/kelseyhightower/envconfig"
	"github.com/pkg/errors"

	"gateway/internal/domain"
)

type Service struct {
	initMu sync.Mutex
	Config *domain.Config
}

func NewConfigService() *Service {
	return &Service{}
}

func (s *Service) GetConfig() *domain.Config {
	return s.Config
}

func (s *Service) LoadConfig() error {
	s.initMu.Lock()
	defer s.initMu.Unlock()

	if s.Config != nil {
		return nil
	}

	var config domain.Config
	if err := envconfig.Process("GATEWAY", &config); err != nil {
		return errors.Wrap(err, "could not read environment")
	}

	if err := config.Validate(); err != nil {
		return errors.Wrap(err, "invalid config")
	}

	s.Config = &config

	return nil
}
