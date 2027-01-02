package server

import (
	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

type MapInfo struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// Game is the name of the game that the map belongs to
	Game        string `json:"game"`
	CanvasSizeX int    `json:"canvas_size_x"`
	CanvasSizeY int    `json:"canvas_size_y"`
	// Theme is the art the client draws the map with: a key of ROOM_THEMES in frontend/public/RoomThemes.js
	Theme string `json:"theme"`
	// Layout is the whole map, a row of cells per string: 'B' for a block and '.' for open space
	Layout []string `json:"layout"`
	// Fires are the checkpoints of the map that have a name
	Fires []FireInfo `json:"fires"`
}

// FireInfo is a checkpoint of a map. Heroes have its ID in their state.
type FireInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type GetMapsResponse struct {
	Maps []MapInfo `json:"maps"`
}

type CreateGameRequest struct {
	RoomName   string `json:"room_name"`
	PlayerName string `json:"player_name"`
	MapType    string `json:"map_type"`
}

type CreateGameResponse struct {
	RoomID      string `json:"room_id"`
	RoomCode    string `json:"room_code"`
	RoomName    string `json:"room_name"`
	PlayerID    string `json:"player_id"`
	PlayerToken string `json:"player_token"`
	CanvasSizeX int    `json:"canvas_size_x"`
	CanvasSizeY int    `json:"canvas_size_y"`
}

type JoinGameRequest struct {
	RoomCode   string `json:"room_code"`
	PlayerName string `json:"player_name"`
}

type JoinGameResponse struct {
	RoomID      string `json:"room_id"`
	RoomName    string `json:"room_name"`
	PlayerID    string `json:"player_id"`
	PlayerToken string `json:"player_token"`
	CanvasSizeX int    `json:"canvas_size_x"`
	CanvasSizeY int    `json:"canvas_size_y"`
}

// PlayerStatsDTO is the statistics of a player in API responses
type PlayerStatsDTO struct {
	PlayerID string `json:"playerId"`
	// PlayerName is empty once the player has left the room
	PlayerName string `json:"playerName"`
	// Stats are the statistics that the game keeps, by name
	Stats engine.Stats `json:"stats"`
}

// GetRoomStatsHTTPResponse represents the response to a room stats request
type GetRoomStatsHTTPResponse struct {
	Success     bool                       `json:"success"`
	RoomID      string                     `json:"roomId,omitempty"`
	PlayerStats map[string]*PlayerStatsDTO `json:"playerStats,omitempty"`
	Error       string                     `json:"error,omitempty"`
}

// TrainingSessionInfo represents a single training session available for spectating
type TrainingSessionInfo struct {
	RoomID         string  `json:"roomId"`
	RoomCode       string  `json:"roomCode"`
	TickMultiplier float64 `json:"tickMultiplier"`
	PlayerCount    int     `json:"playerCount"`
	SpectatorCount int     `json:"spectatorCount"`
	Duration       string  `json:"duration"` // How long session has been running (e.g., "5m32s")
}

// GetTrainingSessionsResponse represents the response to a training sessions request
type GetTrainingSessionsResponse struct {
	Sessions []TrainingSessionInfo `json:"sessions"`
}

// TrainingStepRequest is the body of POST /api/training/step. The training step API
// is training-only and unversioned: its shape may still change.
type TrainingStepRequest struct {
	// TicksPerStep is how many 20 ms ticks each non-reset room advances
	TicksPerStep int `json:"ticksPerStep"`
	// Rooms lists the rooms to step, each at most once
	Rooms []TrainingStepRoomRequest `json:"rooms"`
}

// TrainingStepRoomRequest is one room's entry in a training step request.
type TrainingStepRoomRequest struct {
	RoomID string `json:"roomId"`
	// PlayerToken must be that of the player who created the room, while it is in the room and
	// not a spectator (see GameRoom.isCreatorToken)
	PlayerToken string `json:"playerToken"`
	// Reset resets the room for a new episode instead of advancing it
	Reset bool `json:"reset,omitempty"`
	// Close removes the room instead of advancing it; it is allowed only on its own
	Close bool `json:"close,omitempty"`
	// Seed reseeds the room's random source on a reset; it is allowed only with Reset
	Seed *int64 `json:"seed,omitempty"`
	// Actions maps the ID of a player, or of another actor that the game lets actions control, to
	// the actions to apply for it before the ticks
	Actions map[string][]types.Action `json:"actions,omitempty"`
}

// TrainingStepResponse is the response of POST /api/training/step. On success
// Rooms holds one entry per requested room, in request order.
type TrainingStepResponse struct {
	Success bool                     `json:"success"`
	Rooms   []TrainingStepRoomResult `json:"rooms,omitempty"`
	Error   string                   `json:"error,omitempty"`
}

// TrainingStepRoomResult is one room's entry in a training step response. A room that was stepped
// carries SimTimeMs, ObjectStates, PlayerStats and RoomState; a room that was closed carries only RoomID; a
// room that failed validation carries ErrorCode and Error and was not changed.
type TrainingStepRoomResult struct {
	RoomID string `json:"roomId"`
	// SimTimeMs is the room's manual clock in milliseconds. It only increases; a
	// reset does not rewind it.
	SimTimeMs *int64 `json:"simTimeMs,omitempty"`
	// ObjectStates holds the states of the objects besides the map's, plus those on a reset step
	ObjectStates map[string]map[string]interface{} `json:"objectStates,omitempty"`
	// PlayerStats holds the statistics that the game keeps of each player, or other actor, by its ID
	PlayerStats map[string]engine.Stats `json:"playerStats,omitempty"`
	// RoomState is the state of the room's rules (engine.Ruleset.RoomState)
	RoomState any `json:"roomState,omitempty"`
	// ErrorCode is one of not_found, forbidden or invalid
	ErrorCode string `json:"errorCode,omitempty"`
	Error     string `json:"error,omitempty"`
}

// HealthCheckResponse represents the response to a health check request
type HealthCheckResponse struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
}
