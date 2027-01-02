package server

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

// AC1.4: an attribute that there is not, and any move of points for an enemy, changes nothing on each way in, and no
// answer repeats what was sent. no e2e because the page sends none of these.
func TestAttributes_Refused(t *testing.T) {
	t.Parallel()
	refusesMoves(t, pointMoves{spend: "raise", takeBack: "lower", reset: "resetAttributes", known: "str",
		event: quest.EventAttributeInput, state: quest.StateAttributes})
}

// pointMoves are the actions that move the points of one kind: those that spend one and take one back, with one target
// that there is, and the one that takes all back. Without the last two it is the use of an active skill, or its
// assignment to a slot.
type pointMoves struct {
	spend, takeBack, reset, known string
	// slot is the slot of an action that has one, and wrongSlots are those that there are not
	slot       int
	wrongSlots []int
	// without is what a hero without points has as the state
	without string
	// unknown are further targets that there are not, besides one that nothing has
	unknown []string
	// event is their input event, and state the key of the points
	event game_objects.EventType
	state string
}

// refusesMoves sends moves with an unknown target and for an enemy on each way in, and checks that they change nothing.
func refusesMoves(t *testing.T, moves pointMoves) {
	t.Helper()
	spend := types.Action{Type: moves.spend, Target: moves.known, Slot: moves.slot}
	forEnemies := []types.Action{spend}
	if moves.takeBack != "" {
		forEnemies = append(forEnemies, types.Action{Type: moves.takeBack, Target: moves.known}, types.Action{Type: moves.reset})
	}
	unknown := append([]string{"luck<b>"}, moves.unknown...)
	var ofUnknown []types.Action
	for _, target := range unknown {
		ofUnknown = append(ofUnknown, types.Action{Type: moves.spend, Target: target, Slot: moves.slot})
		if moves.takeBack != "" {
			ofUnknown = append(ofUnknown, types.Action{Type: moves.takeBack, Target: target})
		}
	}
	for _, slot := range moves.wrongSlots {
		ofUnknown = append(ofUnknown, types.Action{Type: moves.spend, Target: moves.known, Slot: slot})
	}
	isRefusal := func(t *testing.T, what, message string) {
		t.Helper()
		if !strings.Contains(strings.ToLower(message), "invalid action") ||
			slices.ContainsFunc(unknown, func(target string) bool {
				return strings.Contains(message, target) || strings.Contains(message, "luck")
			}) {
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
		if points := storedState(t, pair.room, pair.firstID, moves.state); points != moves.without {
			t.Errorf("the hero has %q", points)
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
		if code, body := send(it.player.ID, spend); code != http.StatusOK {
			t.Errorf("a known target: %d %s", code, body)
		}
		for _, action := range ofUnknown {
			code, body := send(it.player.ID, action)
			if code != http.StatusBadRequest {
				t.Errorf("%s of an unknown target: %d, want 400", action.Type, code)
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
		if points := it.state(it.player.ID)[moves.state]; points != moves.without {
			t.Errorf("the hero has %q", points)
		}
	})

	t.Run("WebSocket", func(t *testing.T) {
		t.Parallel()
		st := newControlTest(t)
		room, player, _ := questRoom(t, st.server)
		client := st.connect(room, player.ID, player.Token)
		witness := &moveWitness{BaseGameObject: game_objects.NewBaseGameObject("witness", constants.ObjectTypeBlock), event: moves.event}
		room.simLock.Lock()
		room.AddObject(witness)
		room.simLock.Unlock()
		for _, action := range append(ofUnknown, spend) {
			client.action(action)
		}
		client.rejoin(room, player) // Answered after what was sent before it
		room.simLock.Lock()
		defer room.simLock.Unlock()
		if want := []any{moves.known}; !reflect.DeepEqual(witness.targets, want) {
			t.Errorf("the objects of the room get moves of points of %v, want only the known one, %v", witness.targets, want)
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
		var sent []map[string]any
		for _, action := range forEnemies {
			sent = append(sent, map[string]any{"type": action.Type, "target": action.Target, "slot": action.Slot})
		}
		controller.actorsHandled(st.server, room, map[string]any{enemyID: sent})
		tick()
		if got := controlledEnemies(room); len(got) != 0 {
			t.Fatalf("moves of points take control of %v", got)
		}
		if points, has := findState(enemyStates(room), enemyID)[moves.state]; has {
			t.Errorf("the enemy has %v", points)
		}
		// The others of the same message count
		controller.actorsHandled(st.server, room, map[string]any{enemyID: append(sent, map[string]any{"type": "direction", "direction": 1.0})})
		tick()
		if got := controlledEnemies(room); !reflect.DeepEqual(got, []string{enemyID}) {
			t.Errorf("with a direction besides them %v are controlled, want %s", got, enemyID)
		}
	})
}

// moveWitness notes the targets of the moves of points that reach the objects of a room by an event.
type moveWitness struct {
	*game_objects.BaseGameObject
	event   game_objects.EventType
	targets []any
}

func (w *moveWitness) GetEventTypes() []game_objects.EventType {
	return []game_objects.EventType{w.event}
}

func (w *moveWitness) Handle(event *game_objects.GameEvent, _ []game_objects.GameObject) *game_objects.GameObjectHandleEventResult {
	w.targets = append(w.targets, event.Data["target"])
	return game_objects.NewGameObjectHandleEventResult(false, nil)
}

func findState(states []map[string]interface{}, id string) map[string]interface{} {
	for _, state := range states {
		if state["id"] == id {
			return state
		}
	}
	return nil
}

// hasAttributes waits until a hero has spent these points.
func hasAttributes(t *testing.T, room *GameRoom, playerID, attributes string) {
	t.Helper()
	roomState(t, room, playerID, quest.StateAttributes, attributes)
}

// AC4.2: a restarted server gives each player its attributes back, also when a move of a point was the last thing that
// happened, and worlds from before there were attributes open with all points free. no e2e because the browser tests
// share one server.
func TestWorld_KeepsAttributes(t *testing.T) {
	t.Parallel()
	raise := func(attribute string) types.Action { return types.Action{Type: "raise", Target: attribute} }

	t.Run("restart", func(t *testing.T) {
		t.Parallel()
		database := storetest.NewDatabase(t)
		wt := startWorldServer(t, levelGame(), database)
		created, room := wt.create(worldRequest)
		ben := joinRoom(t, wt.server, created, "Ben", false)
		ann, benClient := wt.connect(room, created.PlayerID, created.PlayerToken), wt.connect(room, ben.PlayerID, ben.PlayerToken)
		ann.killSkeleton(room, created.PlayerID)
		hasLevel(t, room, ben.PlayerID, 2, 50)
		for range 3 {
			ann.action(raise("str"))
		}
		benClient.action(raise("con"))
		hasAttributes(t, room, created.PlayerID, "str:3")
		hasAttributes(t, room, ben.PlayerID, "con:1")
		if !wt.server.worlds.flush(t.Context(), created.RoomCode) {
			t.Fatal("the world was not saved")
		}

		// The last thing before the server stops, without a tick after it
		room.StopTickLoop()
		applyEvent(room, actionEvent(t, room, ben.PlayerID, raise("dex")))
		if !wt.server.Shutdown(t.Context()) {
			t.Fatal("not everything was saved")
		}
		wt = startWorldServer(t, levelGame(), database)
		back, woken := wt.wakes(created, "ANN")
		hasAttributes(t, woken, back.PlayerID, "str:3")
		hasAttributes(t, woken, joinRoom(t, wt.server, created, "ben", false).PlayerID, "dex:1,con:1")
		hasAttributes(t, woken, joinRoom(t, wt.server, created, "cat", false).PlayerID, "")
	})

	t.Run("leaves without a tick", func(t *testing.T) {
		t.Parallel()
		wt := startWorldServer(t, levelGame(), storetest.NewDatabase(t))
		created, room := wt.create(worldRequest)
		ben := joinRoom(t, wt.server, created, "Ben", false)
		wt.connect(room, created.PlayerID, created.PlayerToken).killSkeleton(room, created.PlayerID)
		hasLevel(t, room, ben.PlayerID, 2, 50)
		room.StopTickLoop()
		applyEvent(room, actionEvent(t, room, ben.PlayerID, raise("dex")))
		room.RemovePlayer(ben.PlayerID)
		again := joinRoom(t, wt.server, created, "Ben", false)
		hasAttributes(t, room, again.PlayerID, "dex:1")

		// Who takes the place of a player that has lost its connection has what that one had, too
		wt.connect(room, again.PlayerID, again.PlayerToken).disconnect(room, again.PlayerID)
		applyEvent(room, actionEvent(t, room, again.PlayerID, raise("dex")))
		hasAttributes(t, room, joinRoom(t, wt.server, created, "Ben", false).PlayerID, "dex:2")
	})

	for version := 1; version <= 4; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			wt, back, woken := wakesOlder(t, version)
			roomState(t, woken, back.PlayerID, quest.StateCheckpoint, "checkpoint-14-5")
			hasAttributes(t, woken, back.PlayerID, "")
			// Level 3 with version 4 gives 6 points. The others have no experience, and level 2 after the skeleton
			client, want := wt.connect(woken, back.PlayerID, back.PlayerToken), "con:6"
			if version < 4 {
				hasLevel(t, woken, back.PlayerID, 1, 0)
				client.killSkeleton(woken, back.PlayerID)
				hasLevel(t, woken, back.PlayerID, 2, 50)
				want = "con:3"
			}
			for range 7 {
				client.action(raise("con"))
			}
			hasAttributes(t, woken, back.PlayerID, want)
		})
	}
}

// wakesOlder returns the world of ann, as an older version of the quest saved it, with the hero that she has in it.
func wakesOlder(t *testing.T, version int) (*worldTest, JoinGameHTTPResponse, *GameRoom) {
	t.Helper()
	state := map[int]string{
		1:  `"version":1,"state":` + firstVersion,
		2:  `"version":1,"state":{"version":2,"items":[],"heroes":[{"username":"ANN","checkpoint":"checkpoint-14-5"}]}`,
		3:  `"version":2,"zones":{"yard":{"version":3,"items":[]}},"heroes":{"username:ANN":{"version":3,"zone":"yard","checkpoint":"checkpoint-14-5"}}`,
		4:  `"version":2,"zones":{"yard":{"version":4,"items":[]}},"heroes":{"username:ANN":{"version":4,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160}}`,
		5:  `"version":2,"zones":{"yard":{"version":5,"items":[]}},"heroes":{"username:ANN":{"version":5,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2}}}`,
		6:  `"version":2,"zones":{"yard":{"version":6,"items":[]}},"heroes":{"username:ANN":{"version":6,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1}}}`,
		7:  `"version":2,"zones":{"yard":{"version":7,"items":[]}},"heroes":{"username:ANN":{"version":7,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1}}}`,
		8:  `"version":2,"zones":{"yard":{"version":8,"items":[]}},"heroes":{"username:ANN":{"version":8,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1}}}`,
		9:  `"version":2,"zones":{"yard":{"version":9,"items":[]}},"heroes":{"username:ANN":{"version":9,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1}}}`,
		10: `"version":2,"zones":{"yard":{"version":10,"items":[]}},"heroes":{"username:ANN":{"version":10,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1},"slots":["","","",""]}}`,
		11: `"version":2,"zones":{"yard":{"version":11,"items":[]}},"heroes":{"username:ANN":{"version":11,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1},"slots":["","","",""]}}`,
		12: `"version":2,"zones":{"yard":{"version":12,"items":[]}},"heroes":{"username:ANN":{"version":12,"zone":"yard","checkpoint":"checkpoint-14-5","xp":160,"attributes":{"str":2},"skills":{"edge":1},"slots":["","","",""]}}`,
	}[version]
	return wakesSaved(t, state)
}

// wakesSaved returns the world of ann with a state from the store, and the hero that she has in it.
func wakesSaved(t *testing.T, state string) (*worldTest, JoinGameHTTPResponse, *GameRoom) {
	t.Helper()
	database := storetest.NewDatabase(t)
	wt := startWorldServer(t, levelGame(), database)
	created, room := wt.create(worldRequest)
	wt.sleep(room)
	storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = '{"name":"old name","password":"%s","map":"yard","scriptedEnemies":true,%s}'`, created.RoomPassword, state))
	back, woken := wt.wakes(created, "Ann")
	return wt, back, woken
}
