package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// viewTest is a room of the toy in which a walker knows what is up to 4 steps away. The walkers start
// at 0 and the slime at 10.
type viewTest struct {
	t    *testing.T
	room *GameRoom
}

func newViewTest(t *testing.T, walkers ...string) *viewTest {
	t.Helper()
	room, err := NewGameRoom(toyGame{sight: 4}, "room", "room", "PASSWORD", "CODE", "field")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range walkers {
		if err := room.AddPlayer(id, &ConnectedPlayer{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	return &viewTest{t: t, room: room}
}

// walk sets the direction of an actor and returns the views of the tick after it.
func (v *viewTest) walk(id string, direction int) map[string]*types.GameUpdate {
	v.t.Helper()
	applyEvent(v.room, v.room.rules.(*toyRules).walk(id, direction))
	return v.tick()
}

func (v *viewTest) tick() map[string]*types.GameUpdate {
	v.t.Helper()
	update := eventUpdate(v.room, roomTick(v.room))
	if update == nil {
		v.t.Fatal("the tick sent no update")
	}
	return update.Views
}

// positions returns where a view shows each object, and nil for one that it shows as removed.
func positions(view *types.GameUpdate) map[string]any {
	if view == nil {
		return nil
	}
	shown := make(map[string]any)
	for id, state := range view.ObjectStates {
		if state == nil {
			shown[id] = nil
		} else {
			shown[id] = state["position"]
		}
	}
	return shown
}

func (v *viewTest) check(when string, view *types.GameUpdate, want map[string]any) {
	v.t.Helper()
	if got := positions(view); !reflect.DeepEqual(got, want) {
		v.t.Errorf("%s: the view shows %v, want %v", when, got, want)
	}
}

func TestViews_ObjectCrossesTheEdge_SentWholeThenRemoved(t *testing.T) {
	t.Parallel()
	v := newViewTest(t, "alice")

	full := fullUpdate(v.room)
	v.check("full update", full.Views["alice"], map[string]any{"alice": 0, "block-0-2": nil})
	if full.Views["alice"].ObjectStates["block-0-2"] == nil {
		t.Error("the full update lacks the block of the map")
	}
	if _, everything := full.ObjectStates[toySlimeID]; !everything {
		t.Error("the update for everyone else lacks the slime")
	}

	for position := 9; position > 4; position-- {
		if view, limited := v.walk(toySlimeID, -1)["alice"]; !limited || view != nil {
			t.Fatalf("slime at %d: alice gets %v, want nothing", position, positions(view))
		}
	}
	v.check("the slime comes in", v.tick()["alice"], map[string]any{toySlimeID: 4})
	v.check("the slime moves inside", v.tick()["alice"], map[string]any{toySlimeID: 3})
	// Standing still, it is not sent again
	applyEvent(v.room, v.room.rules.(*toyRules).walk(toySlimeID, 0))
	v.check("alice walks to 4 from the slime", v.walk("alice", -1)["alice"], map[string]any{"alice": -1})
	v.check("alice walks off", v.tick()["alice"], map[string]any{"alice": -2, toySlimeID: nil})
	v.check("the slime is gone", v.tick()["alice"], map[string]any{"alice": -3})
}

func TestViews_ViewerComesNear_GetsWhatStandsStill(t *testing.T) {
	t.Parallel()
	v := newViewTest(t, "alice", "bob")
	fullUpdate(v.room)
	var views map[string]*types.GameUpdate
	for range 6 {
		views = v.walk("alice", 1)
	}
	v.check("alice at 6", views["alice"], map[string]any{"alice": 6, toySlimeID: 10})
	if views["bob"] != nil {
		t.Errorf("bob at 0 gets %v of alice at 6, want nothing", positions(views["bob"]))
	}
	v.check("a full update", fullUpdate(v.room).Views["bob"], map[string]any{"bob": 0, "block-0-2": nil})
}

// The name of the game master comes with it, as a player has no state of one who is far away.
func TestViews_GameMasterFarAway_IsNamed(t *testing.T) {
	t.Parallel()
	v := newViewTest(t, "alice", "bob")
	v.room.setGameMaster("alice")
	for range 6 {
		v.walk("alice", 1)
	}
	view := fullUpdate(v.room).Views["bob"]
	if state := view.ObjectStates["alice"]; state != nil {
		t.Errorf("bob at 0 has the state %v of alice at 6, want none", state)
	}
	if view.GameMasterID != "alice" || view.GameMasterName != "alice" {
		t.Errorf("bob gets the game master %q %q, want alice", view.GameMasterID, view.GameMasterName)
	}
}

func TestViews_Events_OnlyThoseOfTheArea(t *testing.T) {
	t.Parallel()
	v := newViewTest(t, "alice")
	event := func(eventType game_objects.EventType, data map[string]any) types.GameUpdateEvent {
		return types.GameUpdateEvent{Type: eventType, Data: data}
	}
	near := event("hit", map[string]any{"x": 3.0, "y": 0.0})
	far := event("hit", map[string]any{"x": 30.0, "y": 0.0})
	noPlace := event("news", map[string]any{"text": "hello"})
	known := event(game_objects.EventObjectDestroyed, map[string]any{"objectID": "alice"})
	unknown := event(game_objects.EventObjectDestroyed, map[string]any{"objectID": toySlimeID})

	v.room.simLock.Lock()
	defer v.room.simLock.Unlock()
	update := &types.GameUpdate{Events: []types.GameUpdateEvent{near, far, noPlace, known, unknown}}
	v.room.addViews(update)
	if got, want := update.Views["alice"].Events, []types.GameUpdateEvent{near, noPlace, known}; !reflect.DeepEqual(got, want) {
		t.Errorf("alice gets the events %v, want %v", got, want)
	}
}

func TestViews_PlayerLeaves_ForgetsWhatItKnew(t *testing.T) {
	t.Parallel()
	v := newViewTest(t, "alice")
	fullUpdate(v.room)
	v.room.RemovePlayer("alice")
	if len(v.room.seen) != 0 {
		t.Errorf("the room still keeps %v of a player that left", v.room.seen)
	}
}

// Over their connections a player gets its area, and a spectator of a training room everything.
func TestSendGameUpdate_LimitedView_PerConnection(t *testing.T) {
	t.Parallel()
	s := NewServer(toyGame{sight: 4})
	room, alice, err := NewGameWithPlayerAndTrainingConfig(toyGame{sight: 4}, "room", "alice", "field", nil, &TrainingOptions{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	s.roomManager.AddGameRoom(room)
	watcher, err := AddPlayerToGame(room, "watcher", room.Password, true)
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)

	idsOf := func(player *ConnectedPlayer) []string {
		client := connectPlayer(t, httpServer.URL, room, player)
		_ = client.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			var message types.Message
			if err := client.ws.ReadJSON(&message); err != nil {
				t.Fatal(err)
			}
			var update types.GameUpdate
			if message.Type != "GameState" {
				continue
			}
			if err := json.Unmarshal(message.Payload, &update); err != nil {
				t.Fatal(err)
			}
			if update.FullUpdate {
				return slices.Sorted(maps.Keys(update.ObjectStates))
			}
		}
	}
	want := []string{alice.ID, "block-0-2"}
	slices.Sort(want)
	if got := idsOf(alice); !reflect.DeepEqual(got, want) {
		t.Errorf("alice gets %v, want %v", got, want)
	}
	want = append(want, toySlimeID)
	slices.Sort(want)
	if got := idsOf(watcher); !reflect.DeepEqual(got, want) {
		t.Errorf("the spectator gets %v, want %v", got, want)
	}
}
