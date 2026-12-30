package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// AC2.6 of the guard: a guard of a dead hero or a spectator changes nothing, and one that names an enemy is an
// invalid action, from a training step and from an enemy controller. The enemy goes on with its script.
func TestDefence_RefusedForEnemies(t *testing.T) {
	t.Parallel()
	guard := map[string]any{"type": "guard", "isDown": true}

	t.Run("dead hero and spectator", func(t *testing.T) {
		t.Parallel()
		it := newItemTest(t)
		hero := func() map[string]interface{} { return it.state(it.player.ID) }
		// By a request, since the rejoin with which act() waits lets go of the button
		press := func(isDown bool) int {
			return doJSON(t, it.server.HandleBotAction, http.MethodPost, "/api/rooms/"+it.room.ID+"/players/"+it.player.ID+"/action",
				types.BotActionRequest{Actions: []types.Action{{Type: "guard", IsDown: isDown}}}, map[string]string{"X-Player-Token": it.player.Token}).Code
		}
		if code := press(true); code != http.StatusOK {
			t.Fatalf("a guard of a living hero: %d", code)
		}
		it.advance()
		if act := hero()[quest.StateAct]; act != quest.ActGuard {
			t.Fatalf("a living hero is in %q, so the test shows nothing", act)
		}
		press(false)
		for i := 0; hero()["dead"] != true; i++ {
			if i > 5000 {
				t.Fatal("no enemy kills the hero")
			}
			it.advance()
		}
		before := hero()
		press(true)
		it.advance()
		if got := hero(); !reflect.DeepEqual(got, before) {
			t.Errorf("a guard changes a dead hero from %v to %v", before, got)
		}
		for i := 0; hero()["dead"] == true; i++ {
			if i > 5000 {
				t.Fatal("the hero never comes back")
			}
			it.advance()
		}
		it.advance()
		if act := hero()[quest.StateAct]; act != "" {
			t.Errorf("a hero whose button was pressed while it was dead is in %q", act)
		}

		it.client.send("SetSpectator", map[string]any{"isSpectator": true})
		waitUntil(t, "the player spectates", func() bool { return it.room.GetAllGameObjectStates()[it.player.ID] == nil })
		states := it.room.GetAllGameObjectStates()
		it.client.send("Action", guard)
		it.client.rejoin(it.room, it.player)
		press(true)
		if got := it.room.GetAllGameObjectStates(); !reflect.DeepEqual(got, states) {
			t.Error("a guard of a spectator changes the game")
		}
		it.client.send("SetSpectator", map[string]any{"isSpectator": false})
		waitUntil(t, "the player plays", func() bool { return it.room.GetAllGameObjectStates()[it.player.ID] != nil })
		it.advance()
		if act := hero()[quest.StateAct]; act != "" {
			t.Errorf("a hero whose button was pressed while it spectated is in %q", act)
		}
	})

	t.Run("training step", func(t *testing.T) {
		t.Parallel()
		s := newControlTest(t, withoutEnemyControl(), WithTrainingStepAPI(true)).server
		stepped := func() (*GameRoom, func(map[string][]types.Action) string) {
			rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
				PlayerName: "player", RoomName: "room", MapType: string(quest.MapArena), TrainingMode: true, Stepped: true,
			}, nil)
			var created CreateGameHTTPResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
				t.Fatalf("create a stepped room: %d %s", rr.Code, rr.Body.String())
			}
			return mustRoom(t, s, created.RoomID), func(actions map[string][]types.Action) string {
				rr := doJSON(t, s.HandleTrainingStep, http.MethodPost, "/api/training/step", TrainingStepRequest{
					TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{{RoomID: created.RoomID, PlayerToken: created.PlayerToken, Actions: actions}},
				}, nil)
				var response TrainingStepResponse
				if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || len(response.Rooms) != 1 {
					t.Fatalf("step: %d %s", rr.Code, rr.Body.String())
				}
				return response.Rooms[0].Error
			}
		}
		room, step := stepped()
		untouched, stepUntouched := stepped()
		enemyID := enemyStates(room)[0]["id"].(string)
		start := enemyStates(room)
		for range 100 {
			if got := step(map[string][]types.Action{enemyID: {{Type: "guard", IsDown: true}}}); !strings.Contains(strings.ToLower(got), "invalid action") {
				t.Fatalf("a step with a guard of an enemy gives the error %q, want an invalid action", got)
			}
			// The step that is refused runs no ticks
			for _, next := range []func(map[string][]types.Action) string{step, stepUntouched} {
				if got := next(nil); got != "" {
					t.Fatal(got)
				}
			}
		}
		if got, want := enemyStates(room), enemyStates(untouched); !reflect.DeepEqual(got, want) || reflect.DeepEqual(got, start) {
			t.Errorf("the enemies are %v, want %v as without the guards, and not %v as at the start", got, want, start)
		}
	})

	t.Run("enemy controller", func(t *testing.T) {
		t.Parallel()
		st := newControlTest(t, withoutEnemyControl())
		room, _, clock := questRoom(t, st.server)
		untouched, _, untouchedClock := questRoom(t, st.server)
		tick := func() {
			(&itemTest{room: room, clock: clock}).advance()
			(&itemTest{room: untouched, clock: untouchedClock}).advance()
		}
		tick()
		enemyID, start := engagedEnemy(t, room), enemyStates(room)
		controller := st.connectController(room, issueControlToken(st.server, room))
		for range 100 {
			controller.actorsHandled(st.server, room, map[string]any{enemyID: []map[string]any{guard}})
			tick()
			if got := controlledEnemies(room); len(got) != 0 {
				t.Fatalf("a guard takes control of %v", got)
			}
		}
		if got, want := enemyStates(room), enemyStates(untouched); !reflect.DeepEqual(got, want) || reflect.DeepEqual(got, start) {
			t.Errorf("the enemies are %v, want %v as without the guards, and not %v as at the start", got, want, start)
		}
		// The same connection does control it
		controller.actorsHandled(st.server, room, map[string]any{enemyID: []map[string]any{{"type": "direction", "direction": 1.0}}})
		tick()
		if got := controlledEnemies(room); !reflect.DeepEqual(got, []string{enemyID}) {
			t.Errorf("a direction takes control of %v, so the test shows nothing", got)
		}
	})
}
