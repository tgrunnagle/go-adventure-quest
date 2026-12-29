package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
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

// AC2.6 of the items: a player sends actions with items as an Action message. One of an unknown type or
// shape is dropped without an answer, and the connection goes on. AC2.5: a player that loses its connection
// has its items when it connects again.
func TestQuest_ActionMessage_PicksUpAndEquips(t *testing.T) {
	t.Parallel()
	s := NewServer(game.Archery{}, WithGame(quest.Quest{}))
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	room, player, clock := questRoom(t, s)
	client := connectPlayer(t, httpServer.URL, room, player)

	advance := func() {
		clock.Advance(DefaultTickInterval)
		applyEvent(room, game_objects.NewGameEvent(room.ID, game_objects.EventGameTick, nil, 1, nil))
	}
	tick := func() {
		// The reply comes after the server has applied what was sent before
		client.rejoin(room, player)
		advance()
	}
	// walk goes to the left, and also down. It is a request, since a rejoin releases the keys
	walk := func(down bool) {
		doJSON(t, s.HandleBotAction, http.MethodPost, "/api/rooms/"+room.ID+"/players/"+player.ID+"/action",
			types.BotActionRequest{Actions: []types.Action{{Type: "key", Key: "A", IsDown: true}, {Type: "key", Key: "S", IsDown: down}}},
			map[string]string{"X-Player-Token": player.Token})
	}
	state := func(id string) map[string]interface{} {
		room.simLock.Lock()
		defer room.simLock.Unlock()
		object, exists := room.ObjectManager.GetObject(id)
		if !exists {
			t.Fatalf("there is no %s", id)
		}
		return object.GetState()
	}
	var bow string
	for _, object := range room.ObjectManager.GetAllObjects() {
		if object.GetObjectType() == quest.ObjectTypeItem && object.GetState()[quest.StateKind] == "bow" {
			bow = object.GetID()
		}
	}
	client.send("Action", map[string]any{"type": "teleport", "target": bow})
	client.send("Action", "pickup")
	client.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: player.Token})
	for {
		var msg types.Message
		if err := client.ws.ReadJSON(&msg); err != nil {
			t.Fatalf("after invalid actions: %v", err)
		}
		if msg.Type == "RejoinGameResponse" {
			break
		}
		// What the room sends by itself. The answer to an action would come before that to the rejoin
		if msg.Type != "GameState" && msg.Type != "Spectators" {
			t.Errorf("an invalid action was answered with %s %s", msg.Type, msg.Payload)
		}
	}

	// The bow lies to the left of the start and a little below it
	for i := range 80 {
		client.send("Action", map[string]any{"type": "pickup"})
		client.rejoin(room, player)
		walk(i < 8)
		advance()
		if state(bow)[quest.StateOwner] == player.ID {
			break
		}
	}
	if owner := state(bow)[quest.StateOwner]; owner != player.ID {
		t.Fatalf("the bow is of %q, want the player's", owner)
	}
	client.send("Action", map[string]any{"type": "equip", "target": bow})
	tick()
	if hero := state(player.ID); hero[quest.StateWeapon] != "bow" || hero[quest.StateEquipped] != bow {
		t.Errorf("the hero has the state %v, want it to have the bow", hero)
	}

	// The hero stops once the server has noticed that the connection is gone
	waitForWalk := func(walks bool) {
		for deadline := time.Now().Add(5 * time.Second); (state(player.ID)[constants.StateDx] != 0.0) != walks; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("whether the hero walks is not %v after 5 s", walks)
			}
			advance()
		}
	}
	client.key("D", true)
	waitForWalk(true)
	_ = client.ws.Close()
	waitForWalk(false)
	client = connectPlayer(t, httpServer.URL, room, player)
	tick()
	if hero := state(player.ID); hero[quest.StateWeapon] != "bow" || hero[quest.StateEquipped] != bow || state(bow)[quest.StateOwner] != player.ID {
		t.Errorf("after a new connection the hero has the state %v and the bow %v", hero, state(bow))
	}

	client.send("Action", map[string]any{"type": "drop", "target": bow})
	tick()
	if hero := state(player.ID); hero[quest.StateWeapon] != "sword" || state(bow)[quest.StateOwner] != "" {
		t.Errorf("after the drop the hero has the state %v and the bow %v", hero, state(bow))
	}
}

// AC2.6 of the items: the error of a training step for an unknown type does not repeat what was sent.
func TestQuest_TrainingStep_UnknownAction_IsNotRepeated(t *testing.T) {
	t.Parallel()
	s := NewServer(game.Archery{}, WithGame(quest.Quest{}), WithTrainingStepAPI(true))
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
		PlayerName: "player", RoomName: "room", MapType: string(quest.MapArena), TrainingMode: true, Stepped: true,
	}, nil)
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
		t.Fatalf("create a stepped room: %d %s", rr.Code, rr.Body.String())
	}
	step := func(action types.Action) (*httptest.ResponseRecorder, TrainingStepResponse) {
		rr := doJSON(t, s.HandleTrainingStep, http.MethodPost, "/api/training/step", TrainingStepRequest{
			TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{{
				RoomID: created.RoomID, PlayerToken: created.PlayerToken, Actions: map[string][]types.Action{created.PlayerID: {action}},
			}},
		}, nil)
		var response TrainingStepResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return rr, response
	}
	rr, response := step(types.Action{Type: "summon", Target: "a-dragon"})
	body := rr.Body.String()
	failed := rr.Code != http.StatusOK || (len(response.Rooms) == 1 && response.Rooms[0].Error != "")
	if !failed || !strings.Contains(body, "Invalid action") || strings.Contains(body, "summon") || strings.Contains(body, "a-dragon") {
		t.Errorf("an unknown type: %d %s, want an error that does not repeat it", rr.Code, body)
	}
	if rr, response = step(types.Action{Type: "pickup"}); len(response.Rooms) != 1 || response.Rooms[0].Error != "" {
		t.Errorf("a pickup in a training step: %d %s", rr.Code, rr.Body.String())
	}
}
