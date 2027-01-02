// Package engine is the seam between the engine and a game. The engine runs rooms: their players,
// connections, tick loop, objects, events and updates (engine/server). A game says what happens in
// them: it implements Game and Ruleset, and uses the room only through Room.
//
// No package under engine may import a game; TestEngine_DoesNotImportGame checks it.
package engine

import (
	"encoding/json"
	"time"

	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/types"
)

// Game is what a server runs: its maps, and the rules of its rooms.
type Game interface {
	// Name is the name of the game, for clients.
	Name() string
	// BotPlayers reports whether the bots of the Bot Service can play the game.
	BotPlayers() bool
	// Maps returns the maps that a room can be created on.
	Maps() *game_maps.Catalog
	// NewRuleset returns the rules of a new room, which keep the state of that room only. It may
	// put the first objects in the room. The room has no players yet.
	NewRuleset(room Room) Ruleset
}

// Ruleset is the rules of one room, with their state.
//
// The room calls every method but ParseAction, ReleaseInput and Moves while holding its simulation lock,
// so a ruleset needs no lock for its state. It must not wait for anything that needs that lock.
type Ruleset interface {
	// NewPlayer returns the object of a player that joins, which the room then adds. The ID of the
	// object must be that of the player. In a room that is no training room, the player gets what is
	// in join.Saved.
	NewPlayer(join Join) game_objects.GameObject
	// PlayerLeft is called when the object of a player has been taken out of the room, as the player left
	// it. In a room that is no training room, what the player had goes with it: the room has saved that (see
	// SavedRuleset), for the next object of its account or, without
	// login, of its username. It returns what else its next object in the world is to get, or nil for nothing. That is
	// not saved, and what it is worth ends by itself.
	PlayerLeft(playerID string) *Keepsake

	// Controls reports whether actions can control an object: a player, or an actor of the game
	// such as an enemy.
	Controls(object game_objects.GameObject) bool
	// ParseAction returns the event of an action of the object with the ID actorID, or an error
	// that tells the client why the action is invalid. WebSocket messages, the bot action API and
	// the training step API all go through it. It is called on any goroutine, without a lock, and
	// so must depend on nothing that changes.
	ParseAction(actorID string, action types.Action) (*game_objects.GameEvent, error)
	// ReleaseInput returns the event that ends every input a player holds, such as a key, for a
	// player whose connection is gone. Like ParseAction it is called without a lock.
	ReleaseInput(playerID string) *game_objects.GameEvent
	// Moves returns the numbers by which players move, encoded as JSON, or nil for none. A client gets them
	// as it rejoins, and shows by them what the inputs of its player do before the server has answered. They
	// never change, and like ParseAction it is called without a lock.
	Moves() any

	// AfterTick is called once every object has handled a tick, for what depends on where they all
	// are. objects are all objects of the room, those of the map first.
	AfterTick(objects []game_objects.GameObject) TickResult
	// AfterEvent is called for each event that goes to the clients, after the room has handled it.
	AfterEvent(event *game_objects.GameEvent)
	// Reset starts a new episode: it puts the room's objects and the state of the rules back to
	// their start. The room has reseeded its random source before if it was asked to.
	Reset()

	// IsPublicEvent reports whether events of a type go to the clients. Those of objects that were
	// created or destroyed always do.
	IsPublicEvent(eventType game_objects.EventType) bool
	// RoomState returns the state of the rules that goes into every update and training step
	// result, encoded as JSON, or nil for none.
	RoomState() any
	// Stats returns the statistics since the last reset of each actor that has any, by its ID. The
	// caller may keep the result.
	Stats() map[string]Stats
	// ViewArea returns the part of the map that a player gets updates of, or nil for all of it. What
	// is outside stays unknown to the player's client. Only the objects of the map are always known.
	ViewArea(playerID string) *geo.Box
	// EpisodeOver reports whether a training episode has ended by the rules. The room itself ends
	// one that has lasted for its maximum duration.
	EpisodeOver() bool
}

// Join is a player that gets an object.
type Join struct {
	PlayerID string
	Name     string
	// Username is the name in the form that is the same for all names that stand for one player of the
	// game. Outside of training rooms and without login, no two objects of players have the same at one time
	Username string
	// Account is the subject of the account that joins, or "" without login. Outside of training rooms, an
	// account has one object at a time. The rules must not show it to anybody, nor put it into an error
	Account string
	// Saved is what the rules last saved for the account or username, in a room of this world or an earlier one, or nil
	// for nothing. It is nil in a training room too
	Saved json.RawMessage
	// Arrival is set for a player that comes from another zone of the world
	Arrival *Arrival
	// Keepsake is what the rules of the room that the account or username was in before, any zone of the world, returned
	// from PlayerLeft, and KeptFor how long ago that was. Keepsake is nil for nothing, or if it does not count any more
	Keepsake *Keepsake
	KeptFor  time.Duration
}

// Keepsake is what a player leaves behind that is not saved, such as how long it has to wait for something.
// The rooms of a world have clocks of their own, so it should have no times.
type Keepsake struct {
	// What is for the rules only. The world does not look into it
	What any
	// For is how long it counts, after which the world forgets it
	For time.Duration
}

// Arrival is how a player comes from another zone.
type Arrival struct {
	// Passage and Luggage are those of its Departure
	Passage string
	Luggage any
}

// Departure is a player that is to go into another zone of the world.
type Departure struct {
	PlayerID string
	// To is the map of the other zone
	To game_maps.MapType
	// Passage is the passage of the other map that it comes through, or empty if it starts there as after a join
	Passage string
	// Luggage is what the rules of the other room get with it, besides what is saved of the player. The room
	// does not look into it
	Luggage any
}

// TickResult is what a ruleset did after a tick.
type TickResult struct {
	// Updated are the objects whose state has changed
	Updated []game_objects.GameObject
	// Events go to the clients, and those that create or destroy an object do that
	Events []*game_objects.GameEvent
	// Departures are the players that are to leave for another zone now. The room calls PlayerLeft for each, and
	// NewPlayer of the other room, or ignores it if nobody may go now
	Departures []Departure
}

// Stats are the statistics of one actor, by name.
type Stats map[string]float64

// Options are the choices of who created the room that are for the rules to keep.
type Options struct {
	// Training is whether the room is a training room. The other options are set in one only
	Training bool
	// MaxKills is the number of kills that ends an episode, or 0 for no limit
	MaxKills int
	// InstantRespawn brings the dead back at once
	InstantRespawn bool
	// NoRespawn keeps the dead dead until the reset, and goes before InstantRespawn
	NoRespawn bool
}

// Room is what a ruleset may use of its room. Its methods may be called on any goroutine, but one
// that changes the room only by the rules' methods that the room calls under its simulation lock.
type Room interface {
	// RoomID returns the ID of the room, which its events carry.
	RoomID() string
	// Options returns the options that the room was created with.
	Options() Options
	// Clock returns the sim clock, the only time that rules and objects may read.
	Clock() game_objects.Clock
	// Map returns the map of the room.
	Map() game_maps.Map
	// Passages returns the passages of the map that lead into other zones of the room's world. There are none in a
	// training room, a stepped room or any other whose world is one zone.
	Passages() []game_maps.Passage
	// FirstMap returns the map of the first zone of the room's world, where players start.
	FirstMap() game_maps.MapType
	// ZoneMaps returns the maps of all zones of the room's world, the room's own among them. They must not be changed.
	// While the rules are made, the zones that come after the room are still missing.
	ZoneMaps() []game_maps.Map
	// SavedZones returns what the rules of each zone of the room's world last saved, the room's own among them, by
	// their maps, with a number that grows each time that a zone saves something else, and never with what players have.
	// The map is the caller's, and the states must not be changed. There are none in a training room, and for a game
	// that saves nothing. It may be called while the room holds its simulation lock.
	SavedZones() (zones map[game_maps.MapType]json.RawMessage, revision int64)
	// Intn returns a random number in [0, n) from the room's random source, which a seed makes
	// repeatable. n must be positive.
	Intn(n int) int
	// Objects returns the objects of the room, besides the map's, in the order they were added.
	Objects() []game_objects.GameObject
	// AddObject puts an object in the room, and lets it handle the events it asks for.
	AddObject(object game_objects.GameObject)
	// RemoveObject takes an object out of the room, if it is there.
	RemoveObject(id string)
	// ReportDeath tells the room's security log that a player died, by another player if killerID
	// is not empty.
	ReportDeath(playerID, killerID string)
}
