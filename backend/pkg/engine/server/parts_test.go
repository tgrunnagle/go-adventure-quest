package server

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/quest"
)

// AC1.4: a player who comes into view of a skeleton in its wind-up gets with the first state of it when that ends and how
// long it takes in all. no e2e because it needs exact ticks.
func TestParts_ComingIntoView(t *testing.T) {
	t.Parallel()
	const skeleton = "enemy-50-5"
	// A hall of 1200 px, with the start at its left end and a skeleton near the other
	wall, way := strings.Repeat("B", 60), "B"+strings.Repeat(".", 58)+"B"
	rows := []string{wall, way, way, way, way, way[:50] + "E" + way[51:], way, way, way, wall}
	game := worldGame{maps: game_maps.NewCatalog(fstest.MapFS{
		"hall.json": {Data: []byte(`{"map_name": "Hall", "layout_file": "hall.txt", "view_size": {"x": 60, "y": 10},
			"screen_size": {"x": 20, "y": 10}, "spawn_indices": [{"x": 4, "y": 5}]}`)},
		"hall.txt": {Data: []byte(strings.Join(rows, "\n"))},
	})}
	s := NewServer(game)
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	clock := simclock.NewManualClock()
	room, ann, err := NewGameWithPlayerAndTrainingConfig(game, "room", "ann", "hall", nil, nil, WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	s.roomManager.AddGameRoom(room)
	ben, err := AddPlayerToGame(room, "ben", room.Password, false)
	if err != nil {
		t.Fatal(err)
	}
	client := connectPlayer(t, httpServer.URL, room, ben)
	client.rejoin(room, ben)

	key := func(id, key string, isDown bool) { applyEvent(room, actionEvent(t, room, id, keyAction(key, isDown))) }
	apart := func(id string) float64 {
		return math.Abs(storedFloat(t, room, skeleton, constants.StateX) - storedFloat(t, room, id, constants.StateX))
	}
	swings := func(part string) func() bool {
		return func() bool { return storedState(t, room, skeleton, quest.StateSwing) == part }
	}
	// Ann draws the blows of the skeleton, and ben stops just before he would see it
	key(ann.ID, "D", true)
	tickUntil(t, room, clock, "ann gets to the skeleton", func() bool { return apart(ann.ID) < 60 })
	key(ann.ID, "D", false)
	key(ben.ID, "D", true)
	tickUntil(t, room, clock, "ben comes near", func() bool { return apart(ben.ID) < 725 })
	key(ben.ID, "D", false)
	tickUntil(t, room, clock, "the skeleton rests", func() bool { return !swings(quest.SwingWindup)() })
	tickUntil(t, room, clock, "the skeleton winds up", swings(quest.SwingWindup))
	endMs := clock.Now().UnixMilli() + 450

	key(ben.ID, "D", true)
	for range 20 {
		update := tickUpdate(t, room, clock)
		if err := s.sendGameUpdate(GameUpdateQueueItem{RoomID: room.ID, Update: update}); err != nil {
			t.Fatal(err)
		}
		// Each update is sent by itself, so wait for this one
		got, _ := client.nextGameState(5 * time.Second)
		for got.Seq != update.Seq {
			got, _ = client.nextGameState(5 * time.Second)
		}
		state := got.ObjectStates[skeleton]
		if state == nil {
			continue
		}
		nowMs := clock.Now().UnixMilli()
		if nowMs <= endMs-450 || state[quest.StateSwing] != quest.SwingWindup {
			t.Fatalf("the first state of the skeleton is %v, so the test shows nothing", state)
		}
		if state[quest.StateEndMs] != float64(endMs) || state[quest.StatePartMs] != 450.0 {
			t.Errorf("%d ms into the wind-up ben gets endMs %v and partMs %v, want %d and 450", nowMs-endMs+450, state[quest.StateEndMs], state[quest.StatePartMs], endMs)
		}
		return
	}
	t.Fatal("ben has not come into view of the skeleton in its wind-up")
}
