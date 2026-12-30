// Package login checks the access tokens of an OpenID Connect provider (see
// docs/architecture/backend/login.md).
package login

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"

	"go-ws-server/pkg/engine"
)

// The environment variables of the login.
const (
	// IssuerEnvVar holds the URL of the provider, as its tokens name it.
	IssuerEnvVar = "OIDC_ISSUER_URL"
	// AudienceEnvVar holds what the audience of an access token must have in it.
	AudienceEnvVar = "OIDC_AUDIENCE"
	// KeysURLEnvVar holds where the server fetches the provider's keys, if that is not where the provider
	// says.
	KeysURLEnvVar = "OIDC_KEYS_URL"
	// DisabledEnvVar turns login off when it is "true".
	DisabledEnvVar = "LOGIN_DISABLED"
)

// signingAlgorithms are the algorithms that a token may be signed with. All are asymmetric: with another one,
// whoever knows the public key could sign.
var signingAlgorithms = []jose.SignatureAlgorithm{
	jose.RS256, jose.RS384, jose.RS512, jose.PS256, jose.PS384, jose.PS512, jose.ES256, jose.ES384, jose.ES512, jose.EdDSA,
}

// Checker is an engine.LoginChecker for the access tokens of one provider, which must be JWTs.
type Checker struct {
	issuer string
	config oidc.Config
	keys   *keys
}

// Option customizes a Checker.
type Option func(*Checker)

// WithClock makes the checker read the time from now, for the times of tokens and for when it may fetch the
// keys again. Tests use it to wait less.
func WithClock(now func() time.Time) Option {
	return func(c *Checker) {
		c.config.Now, c.keys.now = now, now
	}
}

// FromEnvironment returns the checker that the environment variables read by getenv ask for, or nil if they turn
// login off. Any other answer than one of these two is an error, so that no server is open by mistake.
func FromEnvironment(getenv func(string) string) (*Checker, error) {
	issuer, audience, keysURL := getenv(IssuerEnvVar), getenv(AudienceEnvVar), getenv(KeysURLEnvVar)
	if getenv(DisabledEnvVar) == "true" {
		if issuer != "" || audience != "" || keysURL != "" {
			return nil, fmt.Errorf("%s=true cannot be combined with %s, %s or %s", DisabledEnvVar, IssuerEnvVar, AudienceEnvVar, KeysURLEnvVar)
		}
		return nil, nil
	}
	if issuer == "" || audience == "" {
		return nil, fmt.Errorf("set %s and %s to require login, or %s=true to let everybody in", IssuerEnvVar, AudienceEnvVar, DisabledEnvVar)
	}
	return New(issuer, audience, keysURL)
}

// New returns a checker for the access tokens that a provider, the issuer, makes for an audience. With an empty
// keysURL the provider says where its keys are. It does not call the provider yet.
func New(issuer, audience, keysURL string, options ...Option) (*Checker, error) {
	parsed, err := parseURL(issuer)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", IssuerEnvVar, err)
	}
	if parsed.Scheme != "https" && parsed.Hostname() != "localhost" {
		return nil, fmt.Errorf("%s must be an https URL, or an http URL on localhost", IssuerEnvVar)
	}
	if keysURL != "" {
		if _, err := parseURL(keysURL); err != nil {
			return nil, fmt.Errorf("%s: %w", KeysURLEnvVar, err)
		}
	}
	algorithms := make([]string, len(signingAlgorithms))
	for i, algorithm := range signingAlgorithms {
		algorithms[i] = string(algorithm)
	}
	c := &Checker{
		issuer: issuer,
		config: oidc.Config{ClientID: audience, SupportedSigningAlgs: algorithms, Now: time.Now},
		keys:   &keys{issuer: issuer, url: keysURL, client: &http.Client{Timeout: fetchTimeout}, now: time.Now},
	}
	for _, option := range options {
		option(c)
	}
	return c, nil
}

// parseURL parses an absolute http or https URL.
func parseURL(text string) (*url.URL, error) {
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return nil, errors.New("want an absolute http or https URL")
	}
	return parsed, nil
}

// CheckLogin returns the account of an access token: one that the provider signed for the audience, that is in
// its time, and that names a subject. Whatever go-oidc finds wrong with a token is left out of the error, as it
// quotes claims.
func (c *Checker) CheckLogin(ctx context.Context, accessToken string) (engine.Account, error) {
	// The verifier does not pass on which error the keys gave
	source := &keySource{keys: c.keys}
	token, err := oidc.NewVerifier(c.issuer, source, &c.config).Verify(ctx, accessToken)
	if source.unavailable {
		return engine.Account{}, engine.ErrLoginUnavailable
	}
	if err != nil || token.Subject == "" {
		return engine.Account{}, engine.ErrInvalidLogin
	}
	return engine.Account{Subject: token.Subject, Name: nameOf(token)}, nil
}

// nameOf returns the name in the claim preferred_username, or "" if there is none or it is no text.
func nameOf(token *oidc.IDToken) string {
	var claims map[string]any
	if err := token.Claims(&claims); err != nil {
		return ""
	}
	name, _ := claims["preferred_username"].(string)
	return name
}
