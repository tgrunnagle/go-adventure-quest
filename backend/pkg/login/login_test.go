package login

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/simclock"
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

// Which of the keys that a provider shows count.
func TestCheckLogin_Keys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// served returns what the provider shows for the key of the token
		served func(key jose.JSONWebKey) jose.JSONWebKey
		want   error
	}{
		{"for signatures", func(key jose.JSONWebKey) jose.JSONWebKey { return key.Public() }, nil},
		{"without a use", func(key jose.JSONWebKey) jose.JSONWebKey { key.Use = ""; return key.Public() }, nil},
		{"for encryption", func(key jose.JSONWebKey) jose.JSONWebKey { key.Use = "enc"; return key.Public() }, engine.ErrInvalidLogin},
	}
	for _, tt := range tests {
		provider := logintest.NewProvider(t)
		key := provider.NewKey()
		provider.Serve(provider.ServedKey(), tt.served(key))
		token := provider.Sign(key, provider.Claims("id-1", "ann", nil))
		if _, err := newChecker(t, provider).CheckLogin(t.Context(), token); !errors.Is(err, tt.want) {
			t.Errorf("a key %s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

// A token that names no key may have a new one, so the keys are fetched again.
func TestCheckLogin_TokenWithoutKeyID(t *testing.T) {
	t.Parallel()
	provider, clock := logintest.NewProvider(t), simclock.NewManualClock()
	provider.SetClock(clock.Now)
	checker, err := New(provider.Issuer(), logintest.Audience, "", WithClock(clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.CheckLogin(t.Context(), provider.Token("id-1", "ann", nil)); err != nil {
		t.Fatal(err)
	}
	key := provider.NewKey()
	provider.Serve(provider.ServedKey(), key.Public())
	key.KeyID = ""
	token := provider.Sign(key, provider.Claims("id-1", "ann", nil))
	if _, err := checker.CheckLogin(t.Context(), token); !errors.Is(err, engine.ErrInvalidLogin) {
		t.Errorf("right after the last fetch: %v, want %v", err, engine.ErrInvalidLogin)
	}
	clock.Advance(fetchInterval)
	if _, err := checker.CheckLogin(t.Context(), token); err != nil {
		t.Errorf("after %v: %v, want an account", fetchInterval, err)
	}
}

// Without keys that can be used nothing is known of a token.
func TestCheckLogin_NoUsableKeys(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(p *logintest.Provider){
		"no keys": func(p *logintest.Provider) { p.Serve() },
		"only a key for encryption": func(p *logintest.Provider) {
			key := p.ServedKey()
			key.Use = "enc"
			p.Serve(key)
		},
		"only a private key":             func(p *logintest.Provider) { p.Serve(p.NewKey()) },
		"a path in place of the address": func(p *logintest.Provider) { p.NameKeysURL("/keys") },
		"an address of another scheme":   func(p *logintest.Provider) { p.NameKeysURL("ftp://localhost/keys") },
	} {
		provider := logintest.NewProvider(t)
		token := provider.Token("id-1", "ann", nil)
		change(provider)
		if _, err := newChecker(t, provider).CheckLogin(t.Context(), token); !errors.Is(err, engine.ErrLoginUnavailable) {
			t.Errorf("%s: %v, want %v", name, err, engine.ErrLoginUnavailable)
		}
	}
}

// Keys that came over http could be somebody else's.
func TestKeys_HTTPSIssuer_RefusesHTTPKeys(t *testing.T) {
	t.Parallel()
	provider := logintest.NewProvider(t)
	const discoveryPath = "/.well-known/openid-configuration"
	for _, tt := range []struct {
		name string
		// keysURL is what the provider names, a path being one of its own
		keysURL string
		// redirects has the paths of the provider that lead elsewhere
		redirects map[string]string
		// wantErr is a part of the error, or empty if the keys are good
		wantErr string
	}{
		{"keys at https", "/keys", nil, ""},
		{"keys at https after a redirect", "/moved", map[string]string{"/moved": "/keys"}, ""},
		{"keys at http", provider.KeysURL(), nil, "want an https URL"},
		{"keys redirected to http", "/moved", map[string]string{"/moved": provider.KeysURL()}, "away from https"},
		{"discovery redirected to http", "/keys", map[string]string{discoveryPath: provider.KeysURL()}, "away from https"},
	} {
		var server *httptest.Server
		server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if to, ok := tt.redirects[r.URL.Path]; ok {
				http.Redirect(w, r, to, http.StatusFound)
				return
			}
			keysURL := tt.keysURL
			if strings.HasPrefix(keysURL, "/") {
				keysURL = server.URL + keysURL
			}
			body := any(map[string]any{"issuer": server.URL, "jwks_uri": keysURL})
			if r.URL.Path == "/keys" {
				body = jose.JSONWebKeySet{Keys: []jose.JSONWebKey{provider.ServedKey()}}
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(body); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)
		k := &keys{issuer: server.URL, client: server.Client(), now: time.Now}
		got, err := k.load(t.Context())
		if tt.wantErr == "" && (err != nil || len(got) != 1) {
			t.Errorf("%s: %d, %v, want 1", tt.name, len(got), err)
		}
		if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
			t.Errorf("%s: %v, want %q", tt.name, err, tt.wantErr)
		}
	}
	if fetches := provider.Fetches.Load(); fetches != 0 {
		t.Errorf("%d requests went to the http address, want 0", fetches)
	}
}
