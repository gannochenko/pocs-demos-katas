package domain

import (
	"slices"

	"github.com/pkg/errors"
)

type HTTPConfig struct {
	Addr string `envconfig:"ADDR" default:":4000"`
	// AllowedOrigins may call the API from a browser. Empty means nobody.
	AllowedOrigins []string `envconfig:"ALLOWED_ORIGINS"`
}

type TokenConfig struct {
	JWKSURL  string `envconfig:"JWKS_URL"`
	Issuer   string `envconfig:"ISSUER"`
	Audience string `envconfig:"AUDIENCE"`
}

type Config struct {
	HTTP  HTTPConfig  `envconfig:"HTTP"`
	Token TokenConfig `envconfig:"TOKEN"`
}

func (c *Config) Validate() error {
	// an empty issuer or audience would silently turn the corresponding check off
	if c.Token.JWKSURL == "" || c.Token.Issuer == "" || c.Token.Audience == "" {
		return errors.New("token JWKS url, issuer and audience are required")
	}

	if slices.Contains(c.HTTP.AllowedOrigins, "*") {
		return errors.New("allowed origins must be listed explicitly")
	}

	return nil
}
