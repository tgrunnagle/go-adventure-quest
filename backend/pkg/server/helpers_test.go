package server

import (
	"testing"
	"time"

	"go-ws-server/pkg/server/constants"
	"go-ws-server/pkg/server/game_objects"
	"go-ws-server/pkg/server/geo"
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

// sideline makes the room's two first players dead for good, so that they do not fall where
// the test's players go.
func sideline(t *testing.T, room *GameRoom) {
	t.Helper()
	for _, id := range []string{"killer", "victim"} {
		roomPlayer(t, room, id).StartDead()
	}
}

// addPost puts a block from x to x+20 on the ground, up to top.
func addPost(room *GameRoom, id string, x, top float64) {
	room.addObject(game_objects.NewBlockGameObject(id, []*geo.Point{
		geo.NewPoint(x, top), geo.NewPoint(x+20, top), geo.NewPoint(x+20, 560), geo.NewPoint(x, 560),
	}))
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

// arrowXY returns where an arrow is stored.
func arrowXY(arrow *game_objects.ArrowGameObject) [2]float64 {
	x, _ := arrow.GetStateValue(constants.StateX)
	y, _ := arrow.GetStateValue(constants.StateY)
	return [2]float64{x.(float64), y.(float64)}
}
