package engine

import (
	"context"
	"errors"
)

// Account is who signed in.
type Account struct {
	// Subject is what the provider identifies the account by. It is never empty, and never changes.
	Subject string
	// Name is what others call the account, or "" if the provider does not say.
	Name string
}

// The errors of a LoginChecker. They hold no part of the token.
var (
	// ErrInvalidLogin is the refusal of an access token that proves no account here.
	ErrInvalidLogin = errors.New("the access token is not valid")
	// ErrLoginUnavailable means that a token cannot be judged now, as its key could not be fetched.
	ErrLoginUnavailable = errors.New("the login cannot be checked now")
)

// LoginChecker finds out whose access token a client sent. Its method may be called on any goroutine.
type LoginChecker interface {
	// CheckLogin returns the account of an access token, or an error that is ErrInvalidLogin or
	// ErrLoginUnavailable. It may wait for the provider for a few seconds.
	CheckLogin(ctx context.Context, accessToken string) (Account, error)
}
