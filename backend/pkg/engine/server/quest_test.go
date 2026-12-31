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
	s := NewServer(quest.Quest{})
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
	s := NewServer(quest.Quest{}, WithTrainingStepAPI(true))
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

// A training step cannot name a marauder or a hunter, and what an enemy controller sends for one does nothing, while
// the skeleton of the same message does what it is told.
func TestScriptOnlyEnemy_NotControlled(t *testing.T) {
	t.Parallel()
	t.Run("training step", func(t *testing.T) {
		t.Parallel()
		s := newControlTest(t, withoutEnemyControl(), WithTrainingStepAPI(true)).server
		rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
			PlayerName: "player", RoomName: "room", MapType: string(quest.MapRuins), TrainingMode: true, Stepped: true,
		}, nil)
		var created CreateGameHTTPResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
			t.Fatalf("create a stepped room: %d %s", rr.Code, rr.Body.String())
		}
		stepped := mustRoom(t, s, created.RoomID)
		stepError := func(actorID string) string {
			rr := doJSON(t, s.HandleTrainingStep, http.MethodPost, "/api/training/step", TrainingStepRequest{
				TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{{RoomID: stepped.ID, PlayerToken: created.PlayerToken,
					Actions: map[string][]types.Action{actorID: {{Type: "key", Key: "D", IsDown: true}}}}},
			}, nil)
			var response TrainingStepResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || len(response.Rooms) != 1 {
				t.Fatalf("step: %d %s", rr.Code, rr.Body.String())
			}
			return response.Rooms[0].Error
		}
		marauders, hunters, skeletons := enemiesOfKind(stepped, "marauder"), enemiesOfKind(stepped, "hunter"), enemiesOfKind(stepped, "skeleton")
		if len(marauders) != 2 || len(hunters) != 1 || len(skeletons) != 1 {
			t.Fatalf("the room has the marauders %v, the hunters %v and the skeletons %v", marauders, hunters, skeletons)
		}
		unknown := stepError("nobody")
		for _, id := range []string{marauders[0], hunters[0]} {
			if got := stepError(id); unknown == "" || got != strings.ReplaceAll(unknown, "nobody", id) {
				t.Errorf("a step that names %s: %q, want %q as for an unknown actor", id, got, unknown)
			}
		}
		if got := stepError(skeletons[0]); got != "" {
			t.Errorf("a step that names the skeleton: %q", got)
		}
	})
	t.Run("enemy controller", func(t *testing.T) {
		t.Parallel()
		st := newControlTest(t, withoutEnemyControl())
		s := st.server
		// Two rooms with the same game, of which one has a controller. One hero walks to the skeleton, another
		// one to a marauder, and a third one to the hunter
		type ruins struct {
			room   *GameRoom
			clock  *simclock.ManualClock
			heroes [3]string
		}
		newRuins := func() ruins {
			clock := simclock.NewManualClock()
			room, first, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "room", "ann", quest.MapRuins, nil, nil, WithClock(clock))
			if err != nil {
				t.Fatal(err)
			}
			s.roomManager.AddGameRoom(room)
			heroes := [3]string{first.ID}
			for i, name := range []string{"ben", "cat"} {
				player, err := AddPlayerToGame(room, name, room.Password, false)
				if err != nil {
					t.Fatal(err)
				}
				heroes[i+1] = player.ID
			}
			return ruins{room, clock, heroes}
		}
		tick := func(r ruins) {
			r.clock.Advance(DefaultTickInterval)
			applyEvent(r.room, game_objects.NewGameEvent(r.room.ID, game_objects.EventGameTick, nil, 1, nil))
		}
		walk := func(r ruins, hero int, key, axis string, until float64) {
			for _, isDown := range []bool{true, false} {
				event, err := r.room.rules.ParseAction(r.heroes[hero], types.Action{Type: "key", Key: key, IsDown: isDown})
				if err != nil {
					t.Fatal(err)
				}
				applyEvent(r.room, event)
				for i := 0; isDown; i++ {
					at := r.room.GetAllGameObjectStates()[r.heroes[hero]][axis].(float64)
					if (key == "D" || key == "S") == (at >= until) {
						break
					}
					if i > 500 {
						t.Fatalf("hero %d does not get to %s = %v", hero, axis, until)
					}
					tick(r)
				}
			}
		}
		controlled, untouched := newRuins(), newRuins()
		for _, r := range []ruins{controlled, untouched} {
			// Through the middle of the map to below the hunter
			walk(r, 2, "W", "y", 365)
			walk(r, 2, "D", "x", 340)
			walk(r, 2, "W", "y", 300)
			walk(r, 2, "D", "x", 450)
			walk(r, 0, "A", "x", 50)
			walk(r, 1, "S", "y", 550)
			walk(r, 0, "W", "y", 260)
			walk(r, 1, "D", "x", 460)
			walk(r, 2, "W", "y", 200)
		}
		room := controlled.room
		marauders, hunter, skeleton := enemiesOfKind(room, "marauder"), enemiesOfKind(room, "hunter")[0], enemiesOfKind(room, "skeleton")[0]
		controller := st.connectController(room, issueControlToken(s, room))
		marauder := marauders[slices.IndexFunc(marauders, func(id string) bool { return room.GetAllGameObjectStates()[id][quest.StateEngaged] == true })]
		x := room.GetAllGameObjectStates()[skeleton]["x"].(float64)
		inputs := []map[string]any{{"type": "key", "key": "D", "isDown": true}, {"type": "direction", "direction": 1.0}, {"type": "key", "key": "SPACE", "isDown": true}}
		for i := range 100 {
			controller.actorsHandled(s, room, map[string]any{marauder: inputs, hunter: inputs, skeleton: inputs[:2]})
			tick(controlled)
			tick(untouched)
			states, want := room.GetAllGameObjectStates(), untouched.room.GetAllGameObjectStates()
			for _, id := range []string{marauder, hunter} {
				if states[id][quest.StateEngaged] != true || states[id][quest.StateControlled] != false {
					t.Fatalf("after tick %d %s is %v, want it engaged and not controlled", i, id, states[id])
				}
			}
			for _, id := range append([]string{hunter}, marauders...) {
				if !reflect.DeepEqual(states[id], want[id]) {
					t.Fatalf("after tick %d %s is %v, want %v as without inputs", i, id, states[id], want[id])
				}
			}
		}
		if state := room.GetAllGameObjectStates()[skeleton]; state[quest.StateControlled] != true || state["dir"] != 1.0 || state["x"].(float64) < x+100 {
			t.Errorf("the skeleton is %v, want it to walk right from %v and look to 1 as its inputs say", state, x)
		}
	})
}

// enemiesOfKind returns the IDs of the enemies of a kind in a room.
func enemiesOfKind(room *GameRoom, kind string) []string {
	var ids []string
	for _, state := range enemyStates(room) {
		if state[quest.StateKind] == kind {
			ids = append(ids, state["id"].(string))
		}
	}
	return ids
}

// itemTest is a player that is connected to a room of the quest with a bow, bowID, near its hero.
type itemTest struct {
	t      *testing.T
	server *Server
	url    string
	room   *GameRoom
	player *ConnectedPlayer
	clock  *simclock.ManualClock
	client *playerClient
	bowID  string
}

func newItemTest(t *testing.T) *itemTest {
	t.Helper()
	s := NewServer(quest.Quest{})
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	room, player, clock := questRoom(t, s)
	it := &itemTest{t: t, server: s, url: httpServer.URL, room: room, player: player, clock: clock}
	it.connect()
	for _, object := range room.ObjectManager.GetAllObjects() {
		if object.GetObjectType() == quest.ObjectTypeItem && object.GetState()[quest.StateKind] == "bow" {
			it.bowID = object.GetID()
		}
	}
	return it
}

// connect opens a connection of the player, which client is from then on.
func (it *itemTest) connect() {
	it.t.Helper()
	it.client = connectPlayer(it.t, it.url, it.room, it.player)
}

func (it *itemTest) advance() {
	it.clock.Advance(DefaultTickInterval)
	applyEvent(it.room, game_objects.NewGameEvent(it.room.ID, game_objects.EventGameTick, nil, 1, nil))
}

// act sends an Action message and runs the tick that applies it.
func (it *itemTest) act(action map[string]any) {
	it.t.Helper()
	it.client.send("Action", action)
	// The reply comes after the server has applied what was sent before
	it.client.rejoin(it.room, it.player)
	it.advance()
}

func (it *itemTest) state(id string) map[string]interface{} {
	it.t.Helper()
	it.room.simLock.Lock()
	defer it.room.simLock.Unlock()
	object, exists := it.room.ObjectManager.GetObject(id)
	if !exists {
		it.t.Fatalf("there is no %s", id)
	}
	return object.GetState()
}

// pickUpBow walks the hero to the bow, to the left of the start and a little below it, and picks it up.
func (it *itemTest) pickUpBow() {
	it.t.Helper()
	for i := range 80 {
		it.client.send("Action", map[string]any{"type": "pickup"})
		it.client.rejoin(it.room, it.player)
		// The keys go by a request, since a rejoin releases them
		doJSON(it.t, it.server.HandleBotAction, http.MethodPost, "/api/rooms/"+it.room.ID+"/players/"+it.player.ID+"/action",
			types.BotActionRequest{Actions: []types.Action{{Type: "key", Key: "A", IsDown: true}, {Type: "key", Key: "S", IsDown: i < 8}}},
			map[string]string{"X-Player-Token": it.player.Token})
		it.advance()
		if it.state(it.bowID)[quest.StateOwner] == it.player.ID {
			return
		}
	}
	it.t.Fatalf("the bow is of %q, want the player's", it.state(it.bowID)[quest.StateOwner])
}

// waitForWalk runs ticks until the hero walks or, for false, stands.
func (it *itemTest) waitForWalk(walks bool) {
	it.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); (it.state(it.player.ID)[constants.StateDx] != 0.0) != walks; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			it.t.Fatalf("whether the hero walks is not %v after 5 s", walks)
		}
		it.advance()
	}
}

// wantBow fails the test unless the hero has the bow equipped.
func (it *itemTest) wantBow(when string) {
	it.t.Helper()
	hero, bow := it.state(it.player.ID), it.state(it.bowID)
	if hero[quest.StateWeapon] != "bow" || hero[quest.StateEquipped] != it.bowID || bow[quest.StateOwner] != it.player.ID {
		it.t.Errorf("%s the hero has the state %v and the bow %v, want it to have the bow", when, hero, bow)
	}
}

// A player picks up, equips and drops an item with Action messages.
func TestQuest_ActionMessage_PicksUpEquipsAndDrops(t *testing.T) {
	t.Parallel()
	it := newItemTest(t)
	it.pickUpBow()
	it.act(map[string]any{"type": "equip", "target": it.bowID})
	it.wantBow("after the equip")
	it.act(map[string]any{"type": "drop", "target": it.bowID})
	if hero, bow := it.state(it.player.ID), it.state(it.bowID); hero[quest.StateWeapon] != "sword" || bow[quest.StateOwner] != "" {
		t.Errorf("after the drop the hero has the state %v and the bow %v", hero, bow)
	}
}

// AC2.6 of the items: an Action message of an unknown type or shape is dropped without an answer, and the
// connection goes on.
func TestQuest_ActionMessage_Invalid_IsNotAnswered(t *testing.T) {
	t.Parallel()
	it := newItemTest(t)
	it.client.send("Action", map[string]any{"type": "teleport", "target": it.bowID})
	it.client.send("Action", "pickup")
	it.client.send("RejoinGame", types.RejoinGameRequest{RoomID: it.room.ID, PlayerID: it.player.ID, PlayerToken: it.player.Token})
	for {
		var msg types.Message
		if err := it.client.ws.ReadJSON(&msg); err != nil {
			t.Fatalf("after invalid actions: %v", err)
		}
		if msg.Type == "RejoinGameResponse" {
			break
		}
		// What the room sends by itself. The answer to an action would come before that to the rejoin
		if msg.Type != "GameState" && msg.Type != "Party" {
			t.Errorf("an invalid action was answered with %s %s", msg.Type, msg.Payload)
		}
	}
}

// AC2.5 of the items: a player that loses its connection has its items when it connects again.
func TestQuest_Reconnect_KeepsItems(t *testing.T) {
	t.Parallel()
	it := newItemTest(t)
	it.pickUpBow()
	it.act(map[string]any{"type": "equip", "target": it.bowID})
	it.client.key("D", true)
	it.waitForWalk(true)
	_ = it.client.ws.Close()
	// The hero stops once the server has noticed that the connection is gone
	it.waitForWalk(false)
	it.wantBow("without a connection")
	it.connect()
	it.advance()
	it.wantBow("after a new connection")
}

// AC2.6 of the items: the error of a training step for an unknown type does not repeat what was sent.
func TestQuest_TrainingStep_UnknownAction_IsNotRepeated(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{}, WithTrainingStepAPI(true))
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
