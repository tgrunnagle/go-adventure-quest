package server

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// AC1.4: an attribute that there is not, and any move of points for an enemy, changes nothing on each way in, and no
// answer repeats what was sent. no e2e because the page sends none of these.
func TestAttributes_Refused(t *testing.T) {
	t.Parallel()
	const unknown = "luck<b>"
	forEnemies := []types.Action{{Type: "raise", Target: "str"}, {Type: "lower", Target: "str"}, {Type: "resetAttributes"}}
	ofUnknown := []types.Action{{Type: "raise", Target: unknown}, {Type: "lower", Target: unknown}}
	isRefusal := func(t *testing.T, what, message string) {
		t.Helper()
		if !strings.Contains(strings.ToLower(message), "invalid action") || strings.Contains(message, "luck") {
			t.Errorf("%s gives %q, want an invalid action without what was sent", what, message)
		}
	}

	t.Run("training step", func(t *testing.T) {
		t.Parallel()
		s := newSteppedServer(t)
		seed := int64(1)
		pair, untouched := newSteppedPairOn(t, s, quest.MapArena, &seed), newSteppedPairOn(t, s, quest.MapArena, &seed)
		enemyID := enemyStates(pair.room)[0]["id"].(string)
		refused := func(id string, action types.Action) {
			t.Helper()
			_, response := postStep(t, s, TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{pair.entry(map[string][]types.Action{id: {action}})}})
			if len(response.Rooms) != 1 {
				t.Fatalf("%d rooms in the answer", len(response.Rooms))
			}
			isRefusal(t, fmt.Sprintf("%s for %s", action.Type, id), response.Rooms[0].Error)
		}
		for range 10 {
			for _, action := range forEnemies {
				refused(enemyID, action)
			}
			for _, action := range ofUnknown {
				refused(pair.firstID, action)
			}
			mustStep(t, s, 1, pair.entry(nil))
			mustStep(t, s, 1, untouched.entry(nil))
		}
		if got, want := enemyStates(pair.room), enemyStates(untouched.room); !reflect.DeepEqual(got, want) {
			t.Errorf("the enemies are %v, want %v as without the actions", got, want)
		}
		if attrs := storedState(t, pair.room, pair.firstID, quest.StateAttributes); attrs != "" {
			t.Errorf("the hero has %q", attrs)
		}
	})

	t.Run("bot action API", func(t *testing.T) {
		t.Parallel()
		it := newItemTest(t)
		send := func(id string, action types.Action) (int, string) {
			rr := doJSON(t, it.server.HandleBotAction, http.MethodPost, "/api/rooms/"+it.room.ID+"/players/"+id+"/action",
				types.BotActionRequest{Actions: []types.Action{action}}, map[string]string{"X-Player-Token": it.player.Token})
			return rr.Code, rr.Body.String()
		}
		if code, body := send(it.player.ID, types.Action{Type: "raise", Target: "str"}); code != http.StatusOK {
			t.Errorf("a known attribute: %d %s", code, body)
		}
		for _, action := range ofUnknown {
			code, body := send(it.player.ID, action)
			if code != http.StatusBadRequest {
				t.Errorf("%s of an unknown attribute: %d, want 400", action.Type, code)
			}
			isRefusal(t, action.Type, body)
		}
		enemyID := enemyStates(it.room)[0]["id"].(string)
		for _, action := range forEnemies {
			if code, body := send(enemyID, action); code != http.StatusNotFound {
				t.Errorf("%s for an enemy: %d %s, want 404", action.Type, code, body)
			}
		}
		it.advance()
		if attrs := it.state(it.player.ID)[quest.StateAttributes]; attrs != "" {
			t.Errorf("the hero has %q", attrs)
		}
	})

	t.Run("WebSocket", func(t *testing.T) {
		t.Parallel()
		st := newControlTest(t)
		room, player, _ := questRoom(t, st.server)
		client := st.connect(room, player.ID, player.Token)
		before := room.GetAllGameObjectStates()
		for _, action := range ofUnknown {
			client.action(action)
		}
		client.rejoin(room, player) // Answered after what was sent before it
		if got := room.GetAllGameObjectStates(); !reflect.DeepEqual(got, before) {
			t.Errorf("the game is %v, want %v", got, before)
		}
	})

	t.Run("enemy controller", func(t *testing.T) {
		t.Parallel()
		st := newControlTest(t, withoutEnemyControl())
		room, _, clock := questRoom(t, st.server)
		tick := (&itemTest{room: room, clock: clock}).advance
		tick()
		enemyID := engagedEnemy(t, room)
		controller := st.connectController(room, issueControlToken(st.server, room))
		moves := []map[string]any{{"type": "raise", "target": "str"}, {"type": "lower", "target": "str"}, {"type": "resetAttributes"}}
		controller.actorsHandled(st.server, room, map[string]any{enemyID: moves})
		tick()
		if got := controlledEnemies(room); len(got) != 0 {
			t.Fatalf("moves of points take control of %v", got)
		}
		if attrs, has := findState(enemyStates(room), enemyID)[quest.StateAttributes]; has {
			t.Errorf("the enemy has %v", attrs)
		}
		// The others of the same message count
		controller.actorsHandled(st.server, room, map[string]any{enemyID: append(moves, map[string]any{"type": "direction", "direction": 1.0})})
		tick()
		if got := controlledEnemies(room); !reflect.DeepEqual(got, []string{enemyID}) {
			t.Errorf("with a direction besides them %v are controlled, want %s", got, enemyID)
		}
	})
}

func findState(states []map[string]interface{}, id string) map[string]interface{} {
	for _, state := range states {
		if state["id"] == id {
			return state
		}
	}
	return nil
}
