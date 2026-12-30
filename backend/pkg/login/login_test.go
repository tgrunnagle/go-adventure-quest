package login

import (
	"crypto/x509"
	"errors"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/login/logintest"
)

// The tests of the server show the checks of a token over HTTP (TestLogin_EveryPath) and the fetches of the keys
// (TestLogin_ProviderGone). These are the cases that make no difference there.

func newChecker(t *testing.T, provider *logintest.Provider) *Checker {
	t.Helper()
	checker, err := New(provider.Issuer(), logintest.Audience, "")
	if err != nil {
		t.Fatal(err)
	}
	return checker
}

func TestCheckLogin_Account(t *testing.T) {
	t.Parallel()
	provider := logintest.NewProvider(t)
	checker := newChecker(t, provider)
	tests := []struct {
		name  string
		token string
		want  engine.Account
	}{
		{"named", provider.Token("id-1", "ann", nil), engine.Account{Subject: "id-1", Name: "ann"}},
		{"one audience", provider.Token("id-1", "ann", map[string]any{"aud": logintest.Audience}), engine.Account{Subject: "id-1", Name: "ann"}},
		{"no name", provider.Token("id-1", "", map[string]any{"preferred_username": nil}), engine.Account{Subject: "id-1"}},
		{"a name that is no text", provider.Token("id-1", "", map[string]any{"preferred_username": 7}), engine.Account{Subject: "id-1"}},
	}
	for _, tt := range tests {
		if got, err := checker.CheckLogin(t.Context(), tt.token); err != nil || got != tt.want {
			t.Errorf("%s: %+v, %v, want %+v", tt.name, got, err, tt.want)
		}
	}
}

func TestCheckLogin_Invalid(t *testing.T) {
	t.Parallel()
	provider := logintest.NewProvider(t)
	checker := newChecker(t, provider)
	if _, err := checker.CheckLogin(t.Context(), provider.Token("id-1", "ann", nil)); err != nil {
		t.Fatal(err)
	}

	// Whoever knows the public key could sign with it as the secret of a symmetric algorithm
	public, err := x509.MarshalPKIXPublicKey(provider.ServedKey().Key)
	if err != nil {
		t.Fatal(err)
	}
	secret := jose.JSONWebKey{Key: public, KeyID: provider.ServedKey().KeyID, Algorithm: string(jose.HS256)}
	tests := map[string]string{
		"empty":              "",
		"no token":           "abc",
		"no subject":         provider.Token("", "ann", nil),
		"no expiry":          provider.Token("id-1", "ann", map[string]any{"exp": nil}),
		"not valid yet":      provider.Token("id-1", "ann", map[string]any{"nbf": time.Now().Add(time.Hour).Unix()}),
		"no audience":        provider.Token("id-1", "ann", map[string]any{"aud": nil}),
		"symmetric":          provider.Sign(secret, provider.Claims("id-1", "ann", nil)),
		"changed after sign": provider.Token("id-1", "ann", nil) + "A",
	}
	for name, token := range tests {
		if got, err := checker.CheckLogin(t.Context(), token); !errors.Is(err, engine.ErrInvalidLogin) || got != (engine.Account{}) {
			t.Errorf("%s: %+v, %v, want no account and ErrInvalidLogin", name, got, err)
		}
	}
}
