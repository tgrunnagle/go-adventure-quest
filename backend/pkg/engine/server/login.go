package server

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

const (
	// NOBODY_TIMEOUT is how long a connection may belong to neither a player nor an enemy controller, on a
	// server that requires login.
	NOBODY_TIMEOUT = 10 * time.Second
	// maxMessageBytes is the most bytes that a WebSocket message may have there.
	maxMessageBytes = 64 << 10
)

// The errors in the answers to a request without a good login.
const (
	loginRequiredMessage    = "Sign in to play"
	loginUnavailableMessage = "The login cannot be checked now, try again later"
	namelessAccountMessage  = "The account has no username"
	noBotPlayerMessage      = "A bot player cannot join a server that requires login"
)

// WithLogin makes the server require login: every request under /api/ and every RejoinGame then needs an
// access token that checker accepts. Without it, or with nil, everybody may play.
func WithLogin(checker engine.LoginChecker) ServerOption {
	return func(s *Server) {
		s.login = checker
	}
}

// withNobodyTimeout replaces NOBODY_TIMEOUT. Tests use it to wait less.
func withNobodyTimeout(timeout time.Duration) ServerOption {
	return func(s *Server) {
		s.nobodyTimeout = timeout
	}
}

// loginResponse is the answer to a request that is refused because of its login.
type loginResponse struct {
	Success bool              `json:"success"`
	Error   string            `json:"error"`
	Reason  types.LoginReason `json:"reason,omitempty"`
}

// checkLogin returns the account of an access token. If there is none it returns the reason and the error for
// the client instead, and reports a refused token as denied access. Without login it returns the zero account,
// as which everybody plays.
func (s *Server) checkLogin(ctx context.Context, client netip.Prefix, accessToken string) (engine.Account, types.LoginReason, string) {
	if s.login == nil {
		return engine.Account{}, "", ""
	}
	if accessToken == "" {
		s.reportDenied(client, deniedLogin, deniedMissingLogin, nil)
		return engine.Account{}, types.LoginRequired, loginRequiredMessage
	}
	account, err := s.login.CheckLogin(ctx, accessToken)
	switch {
	case errors.Is(err, engine.ErrLoginUnavailable):
		return engine.Account{}, types.LoginUnavailable, loginUnavailableMessage
	case err != nil || account.Subject == "":
		s.reportDenied(client, deniedLogin, deniedInvalidLogin, nil)
		return engine.Account{}, types.LoginRequired, loginRequiredMessage
	}
	return account, "", ""
}

// accountKey is the key of the account in the context of a request.
type accountKey struct{}

// accountOf returns the account that sent a request, which requireLogin has checked, or the zero account
// without login.
func accountOf(r *http.Request) engine.Account {
	account, _ := r.Context().Value(accountKey{}).(engine.Account)
	return account
}

// requireLogin returns next behind the login: it gets only the requests with the access token of an account. A
// preflight, which cannot have one, is answered here. Without login it returns next itself.
func (s *Server) requireLogin(next http.Handler) http.Handler {
	if s.login == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Player-Token")
			w.WriteHeader(http.StatusOK)
			return
		}
		account, reason, message := s.checkLogin(r.Context(), s.limits.clientOf(r), bearerToken(r))
		if reason != "" {
			status := http.StatusServiceUnavailable
			if reason == types.LoginRequired {
				status = http.StatusUnauthorized
				w.Header().Set("WWW-Authenticate", "Bearer")
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			writeJSON(w, loginResponse{Error: message, Reason: reason})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accountKey{}, account)))
	})
}

// bearerToken returns the token of a request's Authorization: Bearer header, or "" without one.
func bearerToken(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// playerToken returns the player token of a request, or "" without one. With login it comes in the
// X-Player-Token header only, as the Authorization header holds the access token. Without login it may come in
// that one too, or in the query of a request that only reads.
func (s *Server) playerToken(r *http.Request) string {
	if token := r.Header.Get("X-Player-Token"); token != "" || s.login != nil {
		return token
	}
	return bearerToken(r)
}

// playerTokenForReading is playerToken for a request that only reads.
func (s *Server) playerTokenForReading(r *http.Request) string {
	if token := r.URL.Query().Get("playerToken"); token != "" && s.login == nil {
		return token
	}
	return s.playerToken(r)
}

// missingPlayerTokenMessage is the error for a request without a player token, which says where to put one.
// isReading is whether the request only reads.
func (s *Server) missingPlayerTokenMessage(isReading bool) string {
	where := "X-Player-Token header or Authorization: Bearer header"
	switch {
	case s.login != nil:
		where = "X-Player-Token header"
	case isReading:
		where = "playerToken query param, X-Player-Token header, or Authorization: Bearer header"
	}
	return "Player token is required (provide via " + where + ")"
}

// playerNameOf returns the name that the sender of a create or join plays under: that of its account, or
// without login the one that it asks for.
func (s *Server) playerNameOf(r *http.Request, asked string) string {
	if s.login == nil {
		return asked
	}
	return accountOf(r).Name
}

// refuseAccountName answers a create or join of an account whose name nobody can play under, and reports
// whether it did.
func (s *Server) refuseAccountName(w http.ResponseWriter, r *http.Request) bool {
	if s.login == nil {
		return false
	}
	name, message := accountOf(r).Name, ""
	if name == "" {
		message = namelessAccountMessage
	} else if err := validatePlayerName(name); err != nil {
		message = err.Error()
	}
	if message == "" {
		return false
	}
	w.WriteHeader(http.StatusForbidden)
	writeJSON(w, loginResponse{Error: message})
	return true
}

// nobodyDeadline returns when a connection that belongs to nobody is to be closed, and whether it is to be.
// Only the goroutine that reads may call it.
func (s *Server) nobodyDeadline(conn *Connection) (time.Time, bool) {
	if s.login == nil {
		return time.Time{}, false
	}
	roomID, _ := s.placeOf(conn)
	return conn.nobodySince.Add(s.nobodyTimeout), roomID == ""
}
