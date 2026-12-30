// Package logintest has a stand-in for an OpenID Connect provider, for tests of the login.
package logintest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/google/uuid"
)

// Audience is the audience of the access tokens of a Provider.
const Audience = "quest-server"

// Provider is a provider of access tokens on loopback.
type Provider struct {
	t      testing.TB
	server *httptest.Server
	// Fetches counts the requests for the keys
	Fetches atomic.Int32

	mu sync.Mutex
	// signer signs the tokens, and served are the keys that the provider shows
	signer jose.JSONWebKey
	served []jose.JSONWebKey
	// keysURL is where the provider says that its keys are, or "" for where they are
	keysURL string
	// answer replaces every answer of the provider, unless it is nil
	answer http.HandlerFunc
	now    func() time.Time
}

// NewProvider starts a provider, which ends with the test.
func NewProvider(t testing.TB) *Provider {
	t.Helper()
	p := &Provider{t: t, now: time.Now}
	p.Rotate()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		p.writeJSON(w, map[string]any{"issuer": p.Issuer(), "jwks_uri": p.namedKeysURL()})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		p.Fetches.Add(1)
		p.mu.Lock()
		served := p.served
		p.mu.Unlock()
		p.writeJSON(w, jose.JSONWebKeySet{Keys: served})
	})
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		answer := p.answer
		p.mu.Unlock()
		if answer != nil {
			answer(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *Provider) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		p.t.Errorf("the provider cannot answer: %v", err)
	}
}

// Issuer returns the URL of the provider, as its tokens name it. A server takes http only on localhost.
func (p *Provider) Issuer() string {
	return strings.Replace(p.server.URL, "127.0.0.1", "localhost", 1)
}

// KeysURL returns where the provider shows its keys.
func (p *Provider) KeysURL() string { return p.server.URL + "/keys" }

func (p *Provider) namedKeysURL() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.keysURL != "" {
		return p.keysURL
	}
	return p.KeysURL()
}

// NameKeysURL makes the provider say that its keys are somewhere else.
func (p *Provider) NameKeysURL(keysURL string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keysURL = keysURL
}

// Serve replaces the keys that the provider shows.
func (p *Provider) Serve(served ...jose.JSONWebKey) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.served = served
}

// SetClock makes the times of the tokens count from now.
func (p *Provider) SetClock(now func() time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now = now
}

// NewKey returns a new private key.
func (p *Provider) NewKey() jose.JSONWebKey {
	p.t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		p.t.Fatal(err)
	}
	return jose.JSONWebKey{Key: private, KeyID: uuid.NewString(), Algorithm: string(jose.ES256), Use: "sig"}
}

// Rotate gives the provider a new key, in place of the one before.
func (p *Provider) Rotate() {
	p.t.Helper()
	key := p.NewKey()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.signer, p.served = key, []jose.JSONWebKey{key.Public()}
}

// Fail makes the provider answer every request with 500.
func (p *Provider) Fail() {
	p.setAnswer(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
}

// Hang makes the provider answer no request until the client gives up.
func (p *Provider) Hang() {
	p.setAnswer(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
}

// Recover ends what Fail or Hang began.
func (p *Provider) Recover() { p.setAnswer(nil) }

func (p *Provider) setAnswer(answer http.HandlerFunc) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.answer = answer
}

// Claims returns the claims of a good access token of an account, with changes. A nil change leaves a claim out.
func (p *Provider) Claims(subject, name string, changes map[string]any) map[string]any {
	p.mu.Lock()
	now := p.now()
	p.mu.Unlock()
	claims := map[string]any{
		"iss": p.Issuer(), "aud": []string{Audience, "other"}, "sub": subject, "preferred_username": name,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
	maps.Copy(claims, changes)
	maps.DeleteFunc(claims, func(_ string, value any) bool { return value == nil })
	return claims
}

// Token returns an access token of an account, with changed claims.
func (p *Provider) Token(subject, name string, changes map[string]any) string {
	p.t.Helper()
	p.mu.Lock()
	signer := p.signer
	p.mu.Unlock()
	return p.Sign(signer, p.Claims(subject, name, changes))
}

// Sign returns a token with claims that a key has signed.
func (p *Provider) Sign(key jose.JSONWebKey, claims map[string]any) string {
	p.t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.SignatureAlgorithm(key.Algorithm), Key: key}, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		p.t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		p.t.Fatal(err)
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		p.t.Fatal(err)
	}
	return token
}

// ServedKey returns the public key that the provider shows.
func (p *Provider) ServedKey() jose.JSONWebKey {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.served[0]
}

// Unsigned returns a token with claims and the algorithm "none".
func Unsigned(t testing.TB, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return encode([]byte(`{"alg":"none","typ":"JWT"}`)) + "." + encode(payload) + "."
}
