package server

import (
	"fmt"
	"testing"
	"time"

	"go-ws-server/pkg/server/game_objects"
	"go-ws-server/pkg/server/simclock"
	"go-ws-server/pkg/server/types"
)

// tickUpdate runs one tick of the room and returns the update that clients get for it.
func tickUpdate(t *testing.T, room *GameRoom, clock *simclock.ManualClock) *types.GameUpdate {
	t.Helper()
	clock.Advance(testTickInterval)
	update := eventUpdate(room, roomTick(room))
	if update == nil {
		t.Fatal("the tick sent no update")
	}
	return update
}

// runTicks ticks the room for d of sim time.
func runTicks(room *GameRoom, clock *simclock.ManualClock, d time.Duration) {
	for elapsed := time.Duration(0); elapsed < d; elapsed += testTickInterval {
		clock.Advance(testTickInterval)
		applyEvent(room, roomTick(room))
	}
}

func storedArrow(t *testing.T, room *GameRoom, id string) *game_objects.ArrowGameObject {
	t.Helper()
	obj, _ := room.ObjectManager.GetObject(id)
	if obj == nil {
		t.Fatalf("arrow %s is not in the room", id)
	}
	return obj.(*game_objects.ArrowGameObject)
}

// placeLooseArrow puts a landed arrow with no kind of the killer at (x, y).
func placeLooseArrow(t *testing.T, room *GameRoom, id string, x, y float64) *game_objects.ArrowGameObject {
	t.Helper()
	placeArrow(room, id, roomPlayer(t, room, "killer"), x, y, true)
	return storedArrow(t, room, id)
}

func inRoom(room *GameRoom, arrow *game_objects.ArrowGameObject) bool {
	obj, exists := room.ObjectManager.GetObject(arrow.GetID())
	return exists && obj != nil
}

// stateNumber returns a number in a player's stored state.
func stateNumber(t *testing.T, player *game_objects.PlayerGameObject, key string) float64 {
	t.Helper()
	value, _ := player.GetStateValue(key)
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	t.Fatalf("the player has %s = %v", key, value)
	return 0
}

// newQuietServer returns a server that runs none of its workers: the updates it queues stay in
// its queue, so that a test can count them.
func newQuietServer() *Server {
	return &Server{
		gameStateUpdateQueue: make(chan GameUpdateQueueItem, 100),
		spectatorUpdateQueue: make(chan SpectatorUpdateQueueItem, 100),
		connectionsByRoom:    make(map[string]map[string]*Connection),
		lastActivity:         make(map[string]time.Time),
		lastPersonConnected:  make(map[string]time.Time),
		roomManager:          NewRoomManager(),
	}
}

// roomTest plays a room on a manual clock, with the players "killer" and "victim" and any that a
// test adds.
type roomTest struct {
	t     *testing.T
	room  *GameRoom
	clock *simclock.ManualClock
	// arrows counts the arrows placed so far, for their IDs
	arrows int
}

// tick moves the clock by d and applies one game tick.
func (m *roomTest) tick(d time.Duration) {
	m.clock.Advance(d)
	applyEvent(m.room, roomTick(m.room))
}

// shoot puts an arrow in flight on victim, so that the next tick kills it.
func (m *roomTest) shoot(killer, victim string) {
	m.t.Helper()
	m.arrows++
	target := roomPlayer(m.t, m.room, victim)
	// Clear of the others, so that the arrow meets nobody else
	placePlayer(m.room, target, 300+20*float64(m.arrows%10), 200)
	x, y := playerXY(m.t, target)
	placeArrow(m.room, fmt.Sprintf("shot-%d", m.arrows), roomPlayer(m.t, m.room, killer), x, y, false)
}

// kill makes killer shoot victim in the tick it applies.
func (m *roomTest) kill(killer, victim string) {
	m.t.Helper()
	m.shoot(killer, victim)
	m.tick(0)
	m.assertDead(victim, true)
}

func (m *roomTest) assertDead(id string, want bool) {
	m.t.Helper()
	if got := playerDead(m.t, roomPlayer(m.t, m.room, id)); got != want {
		m.t.Errorf("%s dead = %v, want %v", id, got, want)
	}
}
