package signature

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"

	"gateway/internal/domain"

	"github.com/pkg/errors"
)

type Service struct {
	config *domain.WebhookConfig
}

func NewService(config *domain.WebhookConfig) *Service {
	return &Service{config: config}
}

// Verify checks that the body was signed with one of the secrets, and not too long ago.
func (s *Service) Verify(timestamp, signature string, body []byte) error {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.Wrap(domain.ErrInvalidSignature, "malformed timestamp")
	}

	if time.Since(time.Unix(seconds, 0)).Abs() > s.config.SignatureTolerance {
		return errors.Wrap(domain.ErrInvalidSignature, "timestamp is out of tolerance")
	}

	actual, err := hex.DecodeString(signature)
	if err != nil {
		return errors.Wrap(domain.ErrInvalidSignature, "malformed signature")
	}

	for _, secret := range s.config.Secrets {
		// constant time comparison
		if hmac.Equal(actual, sign(secret, timestamp, body)) {
			return nil
		}
	}

	return errors.Wrap(domain.ErrInvalidSignature, "signature mismatch")
}

// Sign is what the provider does.
func Sign(secret, timestamp string, body []byte) string {
	return hex.EncodeToString(sign(secret, timestamp, body))
}

func sign(secret, timestamp string, body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)

	return mac.Sum(nil)
}
