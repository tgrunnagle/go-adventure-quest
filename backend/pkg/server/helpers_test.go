package server

import (
	"slices"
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

// click sends a press or release of a mouse button at (x, y).
func click(room *GameRoom, id string, button int, isDown bool, x, y float64) {
	applyEvent(room, game_objects.NewGameEvent(room.ID, game_objects.EventPlayerClickInput, map[string]interface{}{
		"playerId": id, "isDown": isDown, "button": button, "x": x, "y": y,
	}, 1, nil))
}

// shoot makes a player fire an arrow at (x, y) at once, and returns it.
func shoot(t *testing.T, room *GameRoom, id string, x, y float64) *game_objects.ArrowGameObject {
	t.Helper()
	before := make(map[string]bool)
	for _, obj := range room.ObjectManager.GetAllObjects() {
		before[obj.GetID()] = true
	}
	click(room, id, 0, true, x, y)
	click(room, id, 0, false, x, y)
	for _, obj := range room.ObjectManager.GetAllObjects() {
		if arrow, ok := obj.(*game_objects.ArrowGameObject); ok && !before[arrow.GetID()] {
			return arrow
		}
	}
	t.Fatalf("%s fired no arrow", id)
	return nil
}

// placeLooseArrow puts a landed arrow with no kind of the killer at (x, y).
func placeLooseArrow(t *testing.T, room *GameRoom, id string, x, y float64) *game_objects.ArrowGameObject {
	t.Helper()
	placeArrow(room, id, roomPlayer(t, room, "killer"), x, y, true)
	return storedArrow(t, room, id)
}

// winRound plays the round that has just started to a win by winner, which kills every other
// player.
func (m *matchTest) winRound(round int, winner string, players []string) {
	m.t.Helper()
	m.playRound(round)
	for _, player := range players {
		if player != winner {
			m.kill(winner, player)
		}
	}
}

// endRoundWait ticks on from the end of a round or match to the countdown of the next round.
func (m *matchTest) endRoundWait() {
	m.t.Helper()
	if m.room.match.phase == types.MatchPhaseMatchOver {
		m.tick(matchOverTime)
	} else {
		m.assertPhase(types.MatchPhaseRoundOver, m.room.match.round)
		m.tick(roundOverTime)
	}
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

// assertScores checks the scores in the match state that clients get, in join order.
func (m *matchTest) assertScores(want ...types.MatchScore) {
	m.t.Helper()
	if got := m.room.matchInfo().Scores; !slices.Equal(got, want) {
		m.t.Errorf("scores = %v, want %v", got, want)
	}
}
