package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/types"
)

// Archery is the game: players that shoot and stomp each other in free play.
type Archery struct{}

// Name returns the name of the game.
func (Archery) Name() string { return "archery" }

// BotPlayers reports that the Bot Service has no bot that plays the archery.
func (Archery) BotPlayers() bool { return false }

// Maps returns the maps of the game.
func (Archery) Maps() *game_maps.Catalog {
	return maps
}

// NewRuleset returns the rules of a new room.
func (Archery) NewRuleset(room engine.Room) engine.Ruleset {
	return &ruleset{room: room, stats: make(map[string]*PlayerStats)}
}

// PlayerStats holds the statistics of a player since the room's last reset.
type PlayerStats struct {
	Kills  int `json:"kills"`
	Deaths int `json:"deaths"`
	// ActionCounts is kept by the player's game object
	ActionCounts
}

// asStats returns the statistics by the names that clients read.
func (s PlayerStats) asStats() engine.Stats {
	return engine.Stats{
		"kills":        float64(s.Kills),
		"deaths":       float64(s.Deaths),
		"stompKills":   float64(s.StompKills),
		"catches":      float64(s.Catches),
		"arrowsShot":   float64(s.ArrowsShot),
		"dashes":       float64(s.Dashes),
		"arrowPickups": float64(s.ArrowPickups),
	}
}

// RoomState is the state of the rules that every update carries.
type RoomState struct {
	// TotalKills is how many players have died since the last reset, by whatever cause
	TotalKills int `json:"totalKills"`
}

// ruleset is the rules of one room (see engine.Ruleset).
type ruleset struct {
	room engine.Room
	// stats holds the kills and deaths of each player, without the action counts. A player that
	// left keeps its entry until the room is gone
	stats map[string]*PlayerStats
	// deaths is how many players have died since the last reset
	deaths int
}

// NewPlayer returns the player object of a join. In a room with teams it is on the team that the
// join asks for, or else on the smaller one. One that spectated before is dead and respawns after
// the usual time, so that nobody skips a respawn by switching twice.
func (r *ruleset) NewPlayer(join engine.Join) game_objects.GameObject {
	options := r.room.Options()
	player := NewPlayerGameObjectWithRespawnTime(join.PlayerID, join.Name,
		func() (float64, float64) { return r.spawnLocation(r.livingPlayerPositions(join.PlayerID)) },
		r.room.Map().WrapPosition, r.respawnTimeSec(), r.room.Clock())
	if options.Teams {
		team := join.Team
		if team == engine.NoTeam {
			team = r.smallerTeam()
		}
		player.SetTeam(team)
	}
	if options.NoRespawn {
		player.DisableRespawn()
	}
	if join.FromSpectator {
		player.StartRespawning()
	}
	r.stats[join.PlayerID] = &PlayerStats{}
	return player
}

// PlayerLeft drops the statistics of a player that spectates now. Those of one that left the room
// stay.
func (r *ruleset) PlayerLeft(playerID string, spectates bool) {
	if spectates {
		delete(r.stats, playerID)
	}
}

// Controls reports whether object is a player: nothing else takes actions.
func (r *ruleset) Controls(object game_objects.GameObject) bool {
	_, isPlayer := object.(*PlayerGameObject)
	return isPlayer
}

// ParseAction returns the input event of a key, click or direction action.
func (r *ruleset) ParseAction(actorID string, action types.Action) (*game_objects.GameEvent, error) {
	data := map[string]interface{}{"playerId": actorID}
	switch action.Type {
	case "key":
		key := strings.ToUpper(action.Key)
		if !slices.Contains([]string{"W", "A", "S", "D", "SPACE"}, key) {
			return nil, errors.New("Invalid key value. Must be W, A, S, D, or SPACE") //nolint:staticcheck // ST1005: the text is the bot action API's error message
		}
		data["key"] = key
		data["isDown"] = action.IsDown
		return r.inputEvent(EventPlayerKeyInput, data), nil

	case "click":
		data["x"] = action.X
		data["y"] = action.Y
		data["isDown"] = action.IsDown
		data["button"] = action.Button
		return r.inputEvent(EventPlayerClickInput, data), nil

	case "direction":
		data["direction"] = action.Direction
		return r.inputEvent(EventPlayerDirection, data), nil

	default:
		return nil, fmt.Errorf("Invalid action type: %s. Must be key, click, or direction", action.Type) //nolint:staticcheck // ST1005: the text is the bot action API's error message
	}
}

// ReleaseInput returns the event that releases every key a player holds.
func (r *ruleset) ReleaseInput(playerID string) *game_objects.GameEvent {
	return r.inputEvent(EventPlayerKeysReleased, map[string]interface{}{"playerId": playerID})
}

func (r *ruleset) inputEvent(eventType game_objects.EventType, data map[string]interface{}) *game_objects.GameEvent {
	return game_objects.NewGameEvent(r.room.RoomID(), eventType, data, 1, nil)
}

// AfterTick finds the stomps of the tick.
func (r *ruleset) AfterTick(objects []game_objects.GameObject) engine.TickResult {
	players, events := ResolveStomps(r.room.RoomID(), objects)
	result := engine.TickResult{Events: events}
	for _, player := range players {
		result.Updated = append(result.Updated, player)
	}
	return result
}

// AfterEvent counts a death: for the room, the player that died and the one that killed it. A
// player gets no kill for its own death.
func (r *ruleset) AfterEvent(event *game_objects.GameEvent) {
	if event.EventType != EventPlayerDied {
		return
	}
	r.deaths++
	victimID, _ := event.Data["objectID"].(string)
	killerID, _ := event.Data["killerID"].(string)
	if killerID == victimID {
		killerID = ""
	}
	if stats, exists := r.stats[victimID]; exists {
		stats.Deaths++
	}
	if stats, exists := r.stats[killerID]; exists {
		stats.Kills++
	}
	if victimID != "" {
		r.room.ReportDeath(victimID, killerID)
	}
}

// Reset clears the arrows and everything else that is not a player, puts each player, alive and in
// its initial state, at a spawn location, and sets all counts to 0.
func (r *ruleset) Reset() {
	for _, object := range r.room.Objects() {
		if _, isPlayer := object.(*PlayerGameObject); !isPlayer {
			r.room.RemoveObject(object.GetID())
		}
	}

	// Place the players in the order they joined, so that a seeded reset hands out the
	// same spawn locations every time. Only the players placed here occupy a location:
	// where the others stood before must not affect the draw.
	var placed []game_maps.Coords
	for _, player := range r.players() {
		x, y := r.spawnLocation(placed)
		player.Reset(x, y)
		player.ClearActionCounts()
		placed = append(placed, game_maps.Coords{X: x, Y: y})
	}

	r.deaths = 0
	for playerID := range r.stats {
		r.stats[playerID] = &PlayerStats{}
	}
}

// IsPublicEvent reports whether clients get events of a type.
func (r *ruleset) IsPublicEvent(eventType game_objects.EventType) bool {
	return eventType == EventPlayerDied || eventType == EventArrowCaught || eventType == EventObjectCollision
}

// RoomState returns the RoomState.
func (r *ruleset) RoomState() any {
	return RoomState{TotalKills: r.deaths}
}

// Stats returns the PlayerStats of each player. The action counts of one that has left are 0.
func (r *ruleset) Stats() map[string]engine.Stats {
	counts := make(map[string]ActionCounts, len(r.stats))
	for _, player := range r.players() {
		counts[player.GetID()] = player.ActionCounts()
	}
	all := make(map[string]engine.Stats, len(r.stats))
	for playerID, stats := range r.stats {
		all[playerID] = PlayerStats{Kills: stats.Kills, Deaths: stats.Deaths, ActionCounts: counts[playerID]}.asStats()
	}
	return all
}

// ViewArea returns nil: a client shows the whole room.
func (r *ruleset) ViewArea(string) *geo.Box { return nil }

// EpisodeOver reports whether as many players have died as the room's MaxKills.
func (r *ruleset) EpisodeOver() bool {
	maxKills := r.room.Options().MaxKills
	return maxKills > 0 && r.deaths >= maxKills
}

// players returns the room's players in the order they joined.
func (r *ruleset) players() []*PlayerGameObject {
	var players []*PlayerGameObject
	for _, object := range r.room.Objects() {
		if player, ok := object.(*PlayerGameObject); ok {
			players = append(players, player)
		}
	}
	return players
}

// smallerTeam returns the team with fewer players, or Team1 if both have as many.
func (r *ruleset) smallerTeam() int {
	members := make(map[int]int)
	for _, player := range r.players() {
		members[player.Team()]++
	}
	if members[engine.Team2] < members[engine.Team1] {
		return engine.Team2
	}
	return engine.Team1
}

// respawnTimeSec returns how long a player is dead.
func (r *ruleset) respawnTimeSec() float64 {
	if r.room.Options().InstantRespawn {
		return 0
	}
	return PlayerRespawnTimeSec
}

// spawnLocation picks one of the map's spawn locations with the room's random
// source, uniformly among those no occupant is within SpawnOccupiedDistancePx of,
// or among all of them when every one is occupied.
func (r *ruleset) spawnLocation(occupants []game_maps.Coords) (float64, float64) {
	locations := r.room.Map().GetRespawnLocations()
	free := make([]*game_maps.Coords, 0, len(locations))
	for _, location := range locations {
		occupied := slices.ContainsFunc(occupants, func(occupant game_maps.Coords) bool {
			return math.Hypot(occupant.X-location.X, occupant.Y-location.Y) <= SpawnOccupiedDistancePx
		})
		if !occupied {
			free = append(free, location)
		}
	}
	if len(free) == 0 {
		free = locations
	}
	location := free[r.room.Intn(len(free))]
	return location.X, location.Y
}

// livingPlayerPositions returns the positions of the living players other than
// exceptID, as of the last event each one handled. A respawn calls it with the player's
// eventMutex held, so it must not call GetState, which waits for a player's event: two
// players respawning at once would wait for each other.
func (r *ruleset) livingPlayerPositions(exceptID string) []game_maps.Coords {
	var positions []game_maps.Coords
	for _, player := range r.players() {
		if player.GetID() == exceptID {
			continue
		}
		if x, y, alive := player.Location(); alive {
			positions = append(positions, game_maps.Coords{X: x, Y: y})
		}
	}
	return positions
}
