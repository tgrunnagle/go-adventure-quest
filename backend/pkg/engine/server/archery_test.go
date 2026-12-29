package server

import (
	"encoding/json"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/game"
)

// The tests of the server play the archery, unless they need another game (see toy_game_test.go).

// botArchery is the archery for the tests of bot players, which none of the shipped games has.
type botArchery struct{ game.Archery }

func (botArchery) BotPlayers() bool { return true }

// playersOf returns the player objects of the room in the order they joined. The caller must hold
// simLock if the room is ticking.
func playersOf(room *GameRoom) []*game.PlayerGameObject {
	var players []*game.PlayerGameObject
	for _, object := range room.Objects() {
		if player, ok := object.(*game.PlayerGameObject); ok {
			players = append(players, player)
		}
	}
	return players
}

// decodeStats returns the statistics that the API sends as those of the archery.
func decodeStats(t *testing.T, stats engine.Stats) game.PlayerStats {
	t.Helper()
	var decoded game.PlayerStats
	encoded, err := json.Marshal(stats)
	if err == nil {
		err = json.Unmarshal(encoded, &decoded)
	}
	if err != nil {
		t.Fatalf("decode stats %v: %v", stats, err)
	}
	return decoded
}

// statsOf returns the statistics of a player, and whether it has any.
func statsOf(t *testing.T, room *GameRoom, id string) (game.PlayerStats, bool) {
	t.Helper()
	stats, exists := room.Stats()[id]
	return decodeStats(t, stats), exists
}

// recordDeath makes the rules count a death, as when the event of it is raised. Both IDs may be
// empty.
func recordDeath(room *GameRoom, victimID, killerID string) {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	room.rules.AfterEvent(game_objects.NewGameEvent(room.ID, game.EventPlayerDied,
		map[string]interface{}{"objectID": victimID, "killerID": killerID}, 1, nil))
}

// totalKills returns how many deaths the rules have counted since the last reset.
func totalKills(room *GameRoom) int {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	return room.rules.RoomState().(game.RoomState).TotalKills
}
