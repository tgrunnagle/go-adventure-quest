package engine

import (
	"context"
	"encoding/json"
	"errors"
)

// SavedRuleset is a Ruleset whose state can outlast its room. The rooms of a game without it are never
// saved. The room calls its methods while holding its simulation lock, as those of Ruleset.
type SavedRuleset interface {
	Ruleset
	// Changed reports whether what Save returns has changed since Save was last called, or since the rules
	// were made or loaded. The room asks after each tick, input, join and leave.
	Changed() bool
	// Save returns all of the state that outlasts the room, as one JSON document.
	Save() (json.RawMessage, error)
	// Load replaces that state by a saved one. The room is new and has no players. It returns an error if
	// the game cannot play it, such as with an item that it does not know. The room is then not used.
	Load(saved json.RawMessage) error
	// HasAccounts reports whether something of that state belongs to an account (see Join.Account). A server
	// without login does not open such a world, as it cannot tell whose player somebody is.
	HasAccounts() bool
}

// ErrDatabaseTaken is the error of a WorldStore whose database belongs to a server that started later.
var ErrDatabaseTaken = errors.New("another server has taken over the database")

// WorldStore keeps worlds by their codes. Its methods may be called on any goroutine, and end with their
// context. No text of an error holds the address of the database or a password. Any error but
// ErrDatabaseTaken means that the database cannot be used now.
type WorldStore interface {
	// Codes returns the codes that worlds had when the store was opened.
	Codes() []string
	// Load returns the document of a world and its revision, or nil if there is no such world.
	Load(ctx context.Context, code string) (document []byte, revision int64, err error)
	// Save writes a document, unless the one that the world has is of this revision or a newer one, and
	// reports whether it did. With nil it deletes the world: then only a newer revision can bring it back.
	// After an error the document may have been written, or may still be.
	Save(ctx context.Context, code string, revision int64, document []byte) (saved bool, err error)
	// Check returns ErrDatabaseTaken if the database belongs to another server.
	Check(ctx context.Context) error
}
