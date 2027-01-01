package types

import (
	"encoding/json"
	"go-ws-server/pkg/engine/game_objects"
	"math"
	"strconv"
)

// Message represents a WebSocket message
type Message struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Request/Response structs
type RejoinGameRequest struct {
	RoomID      string `json:"roomId"`
	PlayerID    string `json:"playerId"`
	PlayerToken string `json:"playerToken"`
	// AccessToken proves the account of the player, on a server that requires login
	AccessToken string `json:"accessToken,omitempty"`
}

// LoginReason is why a server that requires login refuses a request because of its access token.
type LoginReason string

const (
	// LoginRequired means that the access token is missing or proves no account
	LoginRequired LoginReason = "login_required"
	// LoginUnavailable means that the access token cannot be checked now
	LoginUnavailable LoginReason = "login_unavailable"
)

// RejoinGameResponse answers a RejoinGameRequest.
//
// The server also sends it without a request, when the player has gone into another zone of its world and the
// connection has followed it there: what comes after it is about the new room.
type RejoinGameResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	// Reason is set for a refusal because of the login
	Reason       LoginReason `json:"reason,omitempty"`
	RoomID       string      `json:"roomId"` // The room that the player is in, which may be another one of the world than was asked for
	RoomName     string      `json:"roomName"`
	RoomCode     string      `json:"roomCode"`
	RoomPassword string      `json:"roomPassword"`
	PlayerName   string      `json:"playerName"`
	PlayerID     string      `json:"playerId"`
	MapTheme     string      `json:"mapTheme"` // Art to draw the room with
	// Game is the name of the game that the room plays (engine.Game.Name)
	Game string `json:"game"`
	// MapSizeX and MapSizeY are the size of the map in pixels. One larger than the canvas scrolls
	MapSizeX int `json:"mapSizeX"`
	MapSizeY int `json:"mapSizeY"`
	// Zone is the map of the room, as the catalog names it, and ZoneName its name for people
	Zone     string `json:"zone"`
	ZoneName string `json:"zoneName"`
	// Moves is what the client needs to predict how its player moves (engine.Ruleset.Moves). It is left out if
	// the game has none, and in a training room, whose sim clock need not go as fast as that of the client
	Moves any `json:"moves,omitempty"`
}

type KeyStatusRequest struct {
	Key    string `json:"key"`    // Key that changed (W, A, S, D, SPACE)
	IsDown bool   `json:"isDown"` // True when pressed, false when released
	// SeenMs is as in Action
	SeenMs *float64 `json:"seenMs,omitempty"`
	// N is as in Action
	N InputNumber `json:"n,omitempty"`
}

type ClientStateRequest struct {
	Direction float64 `json:"dir"` // Direction in radians
	// SeenMs is as in Action
	SeenMs *float64 `json:"seenMs,omitempty"`
}

type PlayerClickRequest struct {
	X      float64 `json:"x"`      // Click position X
	Y      float64 `json:"y"`      // Click position Y
	IsDown bool    `json:"isDown"` // True for mouse down, false for mouse up
	Button int     `json:"button"` // 0 for left click, 2 for right click
	// Height is as in Action
	Height *float64 `json:"height,omitempty"`
	// SeenMs is as in Action
	SeenMs *float64 `json:"seenMs,omitempty"`
	// N is as in Action
	N InputNumber `json:"n,omitempty"`
}

type GameUpdateEvent struct {
	Type game_objects.EventType `json:"type"`
	Data map[string]interface{} `json:"data"`
}

type GameUpdate struct {
	// Seq grows with each update of a room. Of two updates, the one whose states were
	// read later has the higher one, so a client can tell which is newer.
	Seq int64 `json:"seq"`
	// SimTimeMs is the room's sim clock when the states were read, the time base of the
	// times in them. It can be apart from the wall clock, the server's own included.
	SimTimeMs    int64                             `json:"simTimeMs"`
	FullUpdate   bool                              `json:"fullUpdate"`
	ObjectStates map[string]map[string]interface{} `json:"objectStates"` // Map of ObjectID -> ObjectState
	Events       []GameUpdateEvent                 `json:"events"`       // List of events
	// Training mode state (only included when training mode is enabled)
	TrainingComplete bool               `json:"trainingComplete,omitempty"` // True when training completion conditions are met
	TrainingInfo     *TrainingStateInfo `json:"trainingInfo,omitempty"`     // Training metadata for spectators
	// MapTheme is the theme of the map the states were read on, the art to draw it with. Every
	// full update has it; other updates leave it out
	MapTheme string `json:"mapTheme,omitempty"`
	// GameMasterID is the ID of the player who may manage the room's bots. Every full
	// update has it, and leaves it out while the room has none; other updates always leave it out
	GameMasterID string `json:"gameMasterId,omitempty"`
	// GameMasterName is the name that the game master joined with, in every update that has
	// GameMasterID and in no other. A game master who is far away has no state in the ObjectStates of
	// a player, which would tell it
	GameMasterName string `json:"gameMasterName,omitempty"`
	// RoomState is the state of the room's rules (engine.Ruleset.RoomState), in every update
	RoomState any `json:"roomState,omitempty"`
	// Settings are the room's settings. Every full update of a room that is not a training room
	// has them; other updates, and every update of a training room, leave them out
	Settings *RoomSettings `json:"settings,omitempty"`
	// Views holds the update as it goes to each player that gets only a part of the map
	// (engine.Ruleset.ViewArea), by the player's ID: nil if there is nothing in it for the player.
	// Everyone else gets the update itself. It is not sent
	Views map[string]*GameUpdate `json:"-"`
}

// RoomSettings are the choices of a room that its game master may change while it runs.
type RoomSettings struct {
	// RoomName is the room's name
	RoomName string `json:"roomName"`
}

// TrainingStateInfo contains training-specific information for spectators
type TrainingStateInfo struct {
	Episode        int     `json:"episode"`        // Current training episode
	ElapsedTime    float64 `json:"elapsedTime"`    // Seconds since episode start
	TickMultiplier float64 `json:"tickMultiplier"` // Current tick speed multiplier
}

// ExitGameRequest is sent when a player wants to exit a game
type ExitGameRequest struct {
}

type ExitGameResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

// ErrorMessage is sent when an error occurs
type ErrorMessage struct {
	Message string `json:"message"`
}

// Action is one input of a player or of another actor that takes actions. The game says which types
// it has and which fields they use (engine.Ruleset.ParseAction)
type Action struct {
	Type      string  `json:"type"`                // "key", "click", "direction", "dodge", "guard", "pickup", "equip" or "drop" of an item, "raise", "lower" or "resetAttributes", "learn", "unlearn" or "resetSkills", "skill" to use an active one, "assign" to put one in a slot, or "talk" or "choose" in a conversation
	Key       string  `json:"key,omitempty"`       // For key actions: W/A/S/D/SPACE
	IsDown    bool    `json:"isDown,omitempty"`    // For key/click/guard actions
	IsRepeat  bool    `json:"isRepeat,omitempty"`  // For guard actions: it was held all the time, and is sent again after a rejoin
	X         float64 `json:"x,omitempty"`         // For click actions
	Y         float64 `json:"y,omitempty"`         // For click actions
	Button    int     `json:"button,omitempty"`    // For click actions: 0=left, 2=right
	Direction float64 `json:"direction,omitempty"` // For direction and dodge actions (radians)
	Target    string  `json:"target,omitempty"`    // For equip and drop actions: the ID of the item. For raise and lower actions: that of the attribute. For learn, unlearn, skill and assign actions: that of the skill, which is empty for an assign that empties the slot. For talk actions: that of the NPC, which is empty to end the conversation. For choose actions: that of the choice
	Slot      int     `json:"slot,omitempty"`      // For assign actions: the number of the slot, from 1 to 4
	// Height is how far over the feet of the enemy that the player points at the mouse is, in pixels. For click and skill
	// actions. nil if the player points at none
	Height *float64 `json:"height,omitempty"`
	// SeenMs is the sim time that the player's page showed when the player did this: simTimeMs of its newest
	// update and the time since that came. nil if the client does not say it
	SeenMs *float64 `json:"seenMs,omitempty"`
	// N is the number that the player's page gave this input, so that it can tell from an update whether the
	// input had arrived. Each is higher than the one before
	N InputNumber `json:"n,omitempty"`
}

// InputNumber is the number of an input: a whole number from 1, or 0 for an input without one. In JSON, whatever
// is no such number counts as none, so that it does not cost the input.
type InputNumber int64

// maxInputNumber is the largest whole number that JavaScript can count to.
const maxInputNumber = 1<<53 - 1

// UnmarshalJSON never returns an error.
func (n *InputNumber) UnmarshalJSON(data []byte) error {
	*n = 0
	if v, err := strconv.ParseFloat(string(data), 64); err == nil && v >= 1 && v <= maxInputNumber && v == math.Trunc(v) {
		*n = InputNumber(v)
	}
	return nil
}

// ControlEnemiesRequest asks for control of the enemies of a room
type ControlEnemiesRequest struct {
	RoomID string `json:"roomId"`
	// ControlToken is the token that the server gave the Bot Service for this room. It works once
	ControlToken string `json:"controlToken"`
}

// Party tells a page who plays and who watches in its world
type Party struct {
	// Seq grows with each message of the world, whichever zone it is for. Two can arrive in the wrong order
	Seq     int64         `json:"seq"`
	Players []PartyMember `json:"players"`
}

// PartyMember is a player or spectator of a world
type PartyMember struct {
	Name string `json:"name"`
	// Zone is the name of the zone that it is in, as players see it
	Zone        string `json:"zone"`
	IsSpectator bool   `json:"isSpectator"`
	// PartyPlace is there only for a hero in the zone of who gets the message, and its fields are left out for others
	*PartyPlace
}

// PartyPlace is where a hero is, in whole pixels
type PartyPlace struct {
	ID   string `json:"id"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Dead bool   `json:"dead"`
}

// ControlEnemiesResponse answers a ControlEnemiesRequest, before any update
type ControlEnemiesResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	// MapSizeX and MapSizeY are the size of the map in pixels
	MapSizeX int `json:"mapSizeX"`
	MapSizeY int `json:"mapSizeY"`
}

// ActorActionsRequest carries the actions of the enemies of a room from their controller
type ActorActionsRequest struct {
	// Actors holds a list of Action by the ID of the enemy. Each is decoded by itself, so that an
	// invalid one leaves the others alone
	Actors map[string]json.RawMessage `json:"actors"`
}

// BotActionRequest represents a request to submit bot actions
type BotActionRequest struct {
	Actions []Action `json:"actions"`
}

// BotActionResponse represents the response to a bot action request
type BotActionResponse struct {
	Success          bool   `json:"success"`
	ActionsProcessed int    `json:"actionsProcessed,omitempty"`
	Timestamp        int64  `json:"timestamp,omitempty"`
	Error            string `json:"error,omitempty"`
}
