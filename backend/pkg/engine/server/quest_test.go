package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/game"
	"go-ws-server/pkg/quest"
)

// questRoom returns a free play room of a server on the quest's arena, on a clock that only the test
// moves, and its player.
func questRoom(t *testing.T, s *Server) (*GameRoom, *ConnectedPlayer, *simclock.ManualClock) {
	t.Helper()
	clock := simclock.NewManualClock()
	room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "room", "player", quest.MapArena, nil, nil, WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	s.roomManager.AddGameRoom(room)
	return room, player, clock
}

func enemyStates(room *GameRoom) []map[string]interface{} {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	var states []map[string]interface{}
	for _, object := range room.ObjectManager.GetAllObjects() {
		if object.GetObjectType() == quest.ObjectTypeEnemy {
			states = append(states, object.GetState())
		}
	}
	return states
}

// AC1.6: only a training step controls enemies. The bot action API does not know them, and what a
// player sends on its connection goes to its own hero, whomever it names.
func TestPlayerToken_CannotControlEnemy(t *testing.T) {
	t.Parallel()
	s := NewServer(game.Archery{}, WithGame(quest.Quest{}))
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	room, player, clock := questRoom(t, s)
	untouched, _, untouchedClock := questRoom(t, s)

	enemyID := enemyStates(room)[0]["id"].(string)
	if !slices.Contains(room.controllable(), enemyID) {
		t.Fatal("no training step could control the enemy, so the test shows nothing")
	}
	actions := types.BotActionRequest{Actions: []types.Action{{Type: "key", Key: "D", IsDown: true}, {Type: "direction", Direction: 1}}}
	send := func(id string) int {
		return doJSON(t, s.HandleBotAction, http.MethodPost, "/api/rooms/"+room.ID+"/players/"+id+"/action",
			actions, map[string]string{"X-Player-Token": player.Token}).Code
	}
	client := connectPlayer(t, httpServer.URL, room, player)
	for i := range 100 {
		if code := send(enemyID); code != http.StatusNotFound {
			t.Fatalf("an action of an enemy with a player's token: %d, want 404", code)
		}
		// Down and up between two ticks, so that the hero stays where it is in the other room
		for _, isDown := range []bool{true, false} {
			client.send("Key", map[string]any{"key": "D", "isDown": isDown, "playerId": enemyID, "actorId": enemyID, "id": enemyID})
		}
		client.send("ClientState", map[string]any{"direction": float64(i % 6), "playerId": enemyID, "actorId": enemyID, "id": enemyID})
		// The reply comes after the server has applied what was sent before
		client.rejoin(room, player)
		for _, r := range []struct {
			room  *GameRoom
			clock *simclock.ManualClock
		}{{room, clock}, {untouched, untouchedClock}} {
			r.clock.Advance(DefaultTickInterval)
			applyEvent(r.room, game_objects.NewGameEvent(r.room.ID, game_objects.EventGameTick, nil, 1, nil))
		}
		if got, want := enemyStates(room), enemyStates(untouched); !reflect.DeepEqual(got, want) {
			t.Fatalf("after tick %d the enemies are %v, want %v as without inputs", i, got, want)
		}
	}
	if code := send(player.ID); code != http.StatusOK {
		t.Errorf("an action of the player's own hero: %d, want 200", code)
	}
}

// A training step controls an enemy, and gets the statistics of enemies. The statistics of the room
// list its players only.
func TestQuest_TrainingStep_ControlsEnemy(t *testing.T) {
	t.Parallel()
	s := NewServer(game.Archery{}, WithGame(quest.Quest{}), WithTrainingStepAPI(true))
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
		PlayerName: "player", RoomName: "room", MapType: string(quest.MapArena), TrainingMode: true, Stepped: true,
	}, nil)
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
		t.Fatalf("create a stepped room: %d %s", rr.Code, rr.Body.String())
	}
	room := mustRoom(t, s, created.RoomID)
	enemyID := enemyStates(room)[0]["id"].(string)
	x := enemyStates(room)[0]["x"].(float64)

	step := func(actions map[string][]types.Action) TrainingStepRoomResult {
		rr := doJSON(t, s.HandleTrainingStep, http.MethodPost, "/api/training/step", TrainingStepRequest{
			TicksPerStep: 10, Rooms: []TrainingStepRoomRequest{{RoomID: room.ID, PlayerToken: created.PlayerToken, Actions: actions}},
		}, nil)
		var response TrainingStepResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || len(response.Rooms) != 1 || response.Rooms[0].Error != "" {
			t.Fatalf("step: %d %s", rr.Code, rr.Body.String())
		}
		return response.Rooms[0]
	}
	result := step(map[string][]types.Action{enemyID: {{Type: "key", Key: "D", IsDown: true}}})
	if now := enemyStates(room)[0]["x"].(float64); now <= x {
		t.Errorf("the enemy sent D goes from x = %v to %v, want to the right", x, now)
	}
	if len(result.PlayerStats) != 4 || result.PlayerStats[enemyID] == nil {
		t.Errorf("the step has the statistics %v, want those of the hero and 3 enemies", result.PlayerStats)
	}

	rr = doJSON(t, s.HandleGetRoomStats, http.MethodGet, "/api/rooms/"+room.ID+"/stats", nil, map[string]string{"X-Player-Token": created.PlayerToken})
	var stats GetRoomStatsHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if len(stats.PlayerStats) != 1 || stats.PlayerStats[created.PlayerID] == nil {
		t.Errorf("the statistics of the room are %s, want only the player's", rr.Body.String())
	}
}
