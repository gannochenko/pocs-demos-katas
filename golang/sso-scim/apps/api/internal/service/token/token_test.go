package token

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"api/internal/domain"
)

const (
	issuer   = "http://auth.test"
	audience = "test-api"
	keyID    = "key-1"
)

func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, change func(jwt.MapClaims)) string {
	t.Helper()

	c := jwt.MapClaims{
		"sub": "user-1", "email": "user@example.com", "name": "Test User",
		"iss": issuer, "aud": audience, "exp": time.Now().Add(time.Minute).Unix(),
	}
	if change != nil {
		change(c)
	}

	token := jwt.NewWithClaims(method, c)
	token.Header["kid"] = kid

	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func TestVerify(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)

	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "kid": keyID,
			"x": base64.RawURLEncoding.EncodeToString(public),
		}}})
	}))
	defer jwks.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	service, err := NewService(ctx, domain.TokenConfig{JWKSURL: jwks.URL, Issuer: issuer, Audience: audience},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}

	eddsa := jwt.SigningMethodEdDSA
	set := func(name string, value any) func(jwt.MapClaims) {
		return func(c jwt.MapClaims) { c[name] = value }
	}
	remove := func(name string) func(jwt.MapClaims) {
		return func(c jwt.MapClaims) { delete(c, name) }
	}

	tests := map[string]struct {
		token string
		valid bool
	}{
		"valid":                    {sign(t, eddsa, private, keyID, nil), true},
		"expired":                  {sign(t, eddsa, private, keyID, set("exp", time.Now().Add(-time.Minute).Unix())), false},
		"no expiration":            {sign(t, eddsa, private, keyID, remove("exp")), false},
		"another issuer":           {sign(t, eddsa, private, keyID, set("iss", "http://evil.test")), false},
		"another audience":         {sign(t, eddsa, private, keyID, set("aud", "another-api")), false},
		"no subject":               {sign(t, eddsa, private, keyID, remove("sub")), false},
		"signed by a stranger":     {sign(t, eddsa, stranger, keyID, nil), false},
		"unknown key":              {sign(t, eddsa, stranger, "key-2", nil), false},
		"not signed":               {sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, keyID, nil), false},
		"public key as the secret": {sign(t, jwt.SigningMethodHS256, []byte(public), keyID, nil), false},
		"garbage":                  {"garbage", false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			identity, err := service.Verify(ctx, test.token)
			if test.valid != (err == nil) {
				t.Fatalf("valid = %v, got error %v", test.valid, err)
			}
			if test.valid && (identity.UserID != "user-1" || identity.Email != "user@example.com") {
				t.Fatalf("unexpected identity: %+v", identity)
			}
		})
	}
}
