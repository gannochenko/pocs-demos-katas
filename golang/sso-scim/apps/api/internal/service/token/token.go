package token

import (
	"context"
	"log/slog"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/pkg/errors"
	"golang.org/x/time/rate"

	"api/internal/domain"
)

const (
	jwksTimeout         = 5 * time.Second
	jwksRefreshInterval = time.Hour
	// a token with an unknown key makes us fetch the keys again, but not more often than this
	jwksUnknownKeyInterval = 10 * time.Second
	clockSkew              = 10 * time.Second
)

type claims struct {
	jwt.RegisteredClaims
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Service verifies the tokens locally: it only needs the public keys of the auth service.
type Service struct {
	keys   keyfunc.Keyfunc
	parser *jwt.Parser
}

// NewService starts a background refresh of the keys, which stops together with ctx.
// The auth service may be down at this moment: the keys will be fetched when a token arrives.
func NewService(ctx context.Context, conf domain.TokenConfig, log *slog.Logger) (*Service, error) {
	keys, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{conf.JWKSURL}, keyfunc.Override{
		HTTPTimeout:       jwksTimeout,
		RefreshInterval:   jwksRefreshInterval,
		RefreshUnknownKID: rate.NewLimiter(rate.Every(jwksUnknownKeyInterval), 1),
		RateLimitWaitMax:  time.Second,
		RefreshErrorHandlerFunc: func(url string) func(ctx context.Context, err error) {
			return func(ctx context.Context, err error) {
				log.WarnContext(ctx, "could not fetch the keys", "url", url, "error", err.Error())
			}
		},
	})
	if err != nil {
		return nil, errors.Wrap(err, "could not create key storage")
	}

	return &Service{
		keys: keys,
		parser: jwt.NewParser(
			// the algorithm is our choice, never the token's
			jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
			jwt.WithIssuer(conf.Issuer),
			jwt.WithAudience(conf.Audience),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(clockSkew),
		),
	}, nil
}

func (s *Service) Verify(ctx context.Context, raw string) (*domain.Identity, error) {
	var c claims
	if _, err := s.parser.ParseWithClaims(raw, &c, s.keys.KeyfuncCtx(ctx)); err != nil {
		return nil, errors.Wrap(err, "invalid token")
	}

	if c.Subject == "" {
		return nil, errors.New("token has no subject")
	}

	return &domain.Identity{UserID: c.Subject, Email: c.Email, Name: c.Name}, nil
}
