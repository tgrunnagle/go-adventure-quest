package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"go-ws-server/pkg/engine/game_maps"
)

// WorldState is what the rules have saved of a world.
type WorldState struct {
	// Zones has the state of each zone, by its map
	Zones map[game_maps.MapType]json.RawMessage
	// Heroes has what each player has that has anything, by whose it is
	Heroes map[Owner]json.RawMessage
}

// HasAccounts reports whether something belongs to an account. A server without login does not open such a world,
// as it cannot tell whose player somebody is.
func (s *WorldState) HasAccounts() bool {
	for owner := range s.Heroes {
		if owner.Account != "" {
			return true
		}
	}
	return false
}

// Owner says whose something is that outlasts a player: an account's or, if it has none, a username's (see Join).
// Only one of the two is set, and both are empty for the username that is empty.
type Owner struct {
	Account, Username string
}

// NewOwner returns the owner of what a player with an account, or "" without login, and a username has.
func NewOwner(account, username string) Owner {
	if account != "" {
		return Owner{Account: account}
	}
	return Owner{Username: username}
}

// What the text of an Owner begins with
const (
	accountPrefix  = "account:"
	usernamePrefix = "username:"
)

// MarshalText makes an Owner the key of a JSON object.
func (o Owner) MarshalText() ([]byte, error) {
	if o.Account != "" {
		return []byte(accountPrefix + o.Account), nil
	}
	return []byte(usernamePrefix + o.Username), nil
}

// UnmarshalText reads what MarshalText returned.
func (o *Owner) UnmarshalText(text []byte) error {
	if account, isAccount := strings.CutPrefix(string(text), accountPrefix); isAccount && account != "" {
		*o = Owner{Account: account}
		return nil
	}
	if username, isUsername := strings.CutPrefix(string(text), usernamePrefix); isUsername {
		*o = Owner{Username: username}
		return nil
	}
	return errors.New("neither an account nor a username") // Without the text, as nobody may see an account
}

// SavedGame is a Game whose worlds can outlast their rooms. Its rulesets are SavedRulesets.
type SavedGame interface {
	Game
	// SplitWorld returns the state of a world that was saved before zones and players had one each, when a
	// world was a single room on mapType.
	SplitWorld(mapType game_maps.MapType, state json.RawMessage) (*WorldState, error)
	// CheckWorld returns an error if the game cannot play a saved world on maps, such as with an item that it
	// does not know. The error tells the players why.
	CheckWorld(maps *game_maps.Catalog, state *WorldState) error
	// HeroZone returns the map on which a player starts when it joins, from what is saved for it, or an empty
	// one if any will do.
	HeroZone(hero json.RawMessage) game_maps.MapType
}

// SavedRuleset is a Ruleset whose state can outlast its room. The rooms of a game without it are never
// saved. The room calls its methods while holding its simulation lock, as those of Ruleset, and not in a
// training room.
type SavedRuleset interface {
	Ruleset
	// Save returns what has changed since Save was last called, or since the rules were made or loaded. The
	// room asks after each tick, input, join and leave. What a player had that has left is among it too.
	Save() (Changes, error)
	// NoteChanges lets the next Save also return the changes that the rules would only let it return after the next
	// tick, so that many inputs between two ticks need not make as many saves. The room calls it as it closes.
	NoteChanges()
	// SaveZone returns all of the state that outlasts the room, but for that of its players.
	SaveZone() (json.RawMessage, error)
	// Load replaces that state by a saved one, which CheckWorld has accepted. The room is new and has no
	// players. After an error the room is not used.
	Load(zone json.RawMessage) error
}

// Changes are the states that have changed. Whoever saves them saves them together.
type Changes struct {
	// Zone is the state of the zone, or nil if that has not changed
	Zone json.RawMessage
	// Heroes has the states of the players that have changed, by whose they are. One that has nothing any more
	// has a nil state
	Heroes map[Owner]json.RawMessage
}

// IsEmpty reports whether nothing has changed.
func (c Changes) IsEmpty() bool {
	return c.Zone == nil && len(c.Heroes) == 0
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
