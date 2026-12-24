package signature

import (
	"strconv"
	"testing"
	"time"

	"gateway/internal/domain"

	"github.com/pkg/errors"
)

func TestVerify(t *testing.T) {
	service := NewService(&domain.WebhookConfig{
		Secrets:            []string{"new", "old"},
		SignatureTolerance: 5 * time.Minute,
	})

	at := func(shift time.Duration) string {
		return strconv.FormatInt(time.Now().Add(shift).Unix(), 10)
	}
	now := at(0)
	body := []byte(`{"a": 1}`)

	tests := map[string]struct {
		timestamp string
		signature string
		body      []byte
		valid     bool
	}{
		"current secret":     {now, Sign("new", now, body), body, true},
		"previous secret":    {now, Sign("old", now, body), body, true},
		"unknown secret":     {now, Sign("other", now, body), body, false},
		"tampered body":      {now, Sign("new", now, body), []byte(`{"a": 2}`), false},
		"reformatted body":   {now, Sign("new", now, body), []byte(`{"a":1}`), false},
		"tampered timestamp": {at(time.Second), Sign("new", now, body), body, false},
		"expired":            {at(-6 * time.Minute), Sign("new", at(-6*time.Minute), body), body, false},
		"from the future":    {at(6 * time.Minute), Sign("new", at(6*time.Minute), body), body, false},
		"malformed":          {now, "not hex", body, false},
		"empty signature":    {now, "", body, false},
		"empty timestamp":    {"", Sign("new", "", body), body, false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := service.Verify(test.timestamp, test.signature, test.body)
			if test.valid && err != nil {
				t.Fatalf("expected a valid signature, got %v", err)
			}
			if !test.valid && !errors.Is(err, domain.ErrInvalidSignature) {
				t.Fatalf("expected ErrInvalidSignature, got %v", err)
			}
		})
	}
}
