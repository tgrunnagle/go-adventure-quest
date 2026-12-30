package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"

	"go-ws-server/pkg/engine"
)

const (
	// fetchTimeout bounds fetching the keys, with asking the provider where they are.
	fetchTimeout = 5 * time.Second
	// fetchInterval is the least time from the start of one fetch to the start of the next.
	fetchInterval = 10 * time.Second
	// maxKeysBytes is the most that is read of the provider's keys.
	maxKeysBytes = 1 << 20
	// maxLoggedError is the most characters of an error of the provider that are logged.
	maxLoggedError = 200
)

// keys are the public keys of the provider. They are fetched when a token has a key that is not among them, and
// kept until a later fetch succeeds.
type keys struct {
	issuer string
	// url is where the keys are, or "" until the provider has said so. Only the fetch that runs uses it
	url    string
	client *http.Client
	now    func() time.Time

	// mu guards what follows
	mu sync.Mutex
	// known is never changed, only replaced
	known []jose.JSONWebKey
	// fetchedAt is when the last fetch began, and lastFailed whether it failed
	fetchedAt  time.Time
	lastFailed bool
	// ended counts the fetches that have ended
	ended int
	// fetching is closed at the end of the fetch that runs, and nil while none does
	fetching chan struct{}
}

// keySource is the oidc.KeySet for one token. It notes whether the keys could not be had.
type keySource struct {
	*keys
	unavailable bool
}

// VerifySignature returns the payload of a token that one of the provider's keys has signed.
func (s *keySource) VerifySignature(ctx context.Context, token string) ([]byte, error) {
	payload, err := s.verify(ctx, token)
	s.unavailable = errors.Is(err, engine.ErrLoginUnavailable)
	return payload, err
}

// verify returns the payload of a token that one of the keys has signed. Only for a token whose key is unknown
// does it fetch the keys, or wait for a fetch that runs. Its errors are those of engine.LoginChecker.
func (k *keys) verify(ctx context.Context, token string) ([]byte, error) {
	signed, err := jose.ParseSignedCompact(token, signingAlgorithms)
	if err != nil {
		return nil, engine.ErrInvalidLogin
	}
	for {
		known, fetches := k.current()
		payload, isKnown := verifyWith(known, signed)
		if payload != nil {
			return payload, nil
		}
		if isKnown {
			return nil, engine.ErrInvalidLogin
		}
		fetched, err := k.fetchAfter(fetches)
		if err != nil {
			return nil, err
		}
		select {
		case <-fetched:
		case <-ctx.Done():
			return nil, engine.ErrLoginUnavailable
		}
	}
}

// verifyWith returns the payload of a token if one of the keys has signed it, and otherwise whether the key
// that the token names is among them.
func verifyWith(known []jose.JSONWebKey, signed *jose.JSONWebSignature) (payload []byte, isKnown bool) {
	keyID := signed.Signatures[0].Header.KeyID
	for _, key := range known {
		if keyID != "" && key.KeyID != keyID {
			continue
		}
		// A token without a key ID may have a key that is not known yet
		isKnown = keyID != ""
		if payload, err := signed.Verify(&key); err == nil {
			return payload, true
		}
	}
	return nil, isKnown
}

// current returns the keys that are known, and how many fetches have ended.
func (k *keys) current() ([]jose.JSONWebKey, int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.known, k.ended
}

// closed is a channel that is closed.
var closed = func() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}()

// fetchAfter returns a channel that is closed once more fetches have ended than the caller knows of. It starts
// a fetch if none runs and the last began long enough ago. Otherwise nothing can be learned now, and its error
// says what that means for a token whose key is unknown: ErrLoginUnavailable if the last fetch failed, or else
// ErrInvalidLogin.
func (k *keys) fetchAfter(ended int) (<-chan struct{}, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	switch {
	case k.ended != ended:
		return closed, nil
	case k.fetching != nil:
		return k.fetching, nil
	case !k.fetchedAt.IsZero() && k.now().Sub(k.fetchedAt) < fetchInterval:
		if k.lastFailed {
			return nil, engine.ErrLoginUnavailable
		}
		return nil, engine.ErrInvalidLogin
	}
	k.fetchedAt = k.now()
	k.fetching = make(chan struct{})
	// Not with the context of a request: others wait for the keys too
	go k.fetch(k.fetching)
	return k.fetching, nil
}

// fetch fetches the keys and closes done.
func (k *keys) fetch(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	fetched, err := k.load(ctx)
	if err != nil {
		// Of the provider only, never of a token
		log.Printf("The keys of the login provider could not be fetched: %.*q", maxLoggedError, err.Error())
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if err == nil {
		k.known = fetched
	}
	k.lastFailed = err != nil
	k.ended++
	k.fetching = nil
	close(done)
}

// maxRedirects is how many redirects a request follows, as many as http.Client by default.
const maxRedirects = 10

// refuseDowngrade is the CheckRedirect of a client that does not leave https once it is there, since whoever can
// change the keys on their way can sign a token for any account.
func refuseDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("a redirect leads away from https")
	}
	return nil
}

// load reads the provider's keys, and first asks it where they are if that is not known.
func (k *keys) load(ctx context.Context) ([]jose.JSONWebKey, error) {
	client := *k.client
	client.CheckRedirect = refuseDowngrade
	if k.url == "" {
		provider, err := oidc.NewProvider(oidc.ClientContext(ctx, &client), k.issuer)
		if err != nil {
			return nil, err
		}
		var metadata struct {
			KeysURL string `json:"jwks_uri"`
		}
		if err := provider.Claims(&metadata); err != nil {
			return nil, err
		}
		keysURL, err := parseURL(metadata.KeysURL)
		if err != nil {
			return nil, fmt.Errorf("jwks_uri: %w", err)
		}
		// For the same reason as in refuseDowngrade
		if strings.HasPrefix(k.issuer, "https:") && keysURL.Scheme != "https" {
			return nil, errors.New("jwks_uri: want an https URL, as the issuer has one")
		}
		k.url = metadata.KeysURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the keys came with status %d", resp.StatusCode)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxKeysBytes)).Decode(&set); err != nil {
		return nil, fmt.Errorf("the keys cannot be read: %w", err)
	}
	// A provider may list keys for encryption too
	var signing []jose.JSONWebKey
	for _, key := range set.Keys {
		if key.Valid() && key.IsPublic() && (key.Use == "" || key.Use == "sig") {
			signing = append(signing, key)
		}
	}
	if len(signing) == 0 {
		return nil, errors.New("there is no key for signatures")
	}
	return signing, nil
}
