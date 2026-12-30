package server

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// numbered sends an input of the item test's player with any n, waits until it has arrived, and runs a tick.
func (it *itemTest) numbered(msgType string, payload map[string]any, n any) {
	it.t.Helper()
	if n != nil {
		payload["n"] = n
	}
	it.client.send(msgType, payload)
	// A refused rejoin changes nothing, and its answer comes after the server has applied what was sent before
	it.client.send("RejoinGame", types.RejoinGameRequest{RoomID: it.room.ID, PlayerID: it.player.ID, PlayerToken: "no such token"})
	if response := it.client.rejoinResponse(); response.Success {
		it.t.Fatal("a rejoin with a wrong token is accepted")
	}
	it.advance()
}

// AC1.9: an input without a number, or with one that is no whole number or lower than the last, still counts, but is
// not acknowledged. AC1.7: after a rejoin the numbers begin anew.
func TestInputNumbers(t *testing.T) {
	t.Parallel()
	it := newItemTest(t)
	id := it.player.ID
	is := func(what string, ack types.InputNumber, ackMs int64) {
		t.Helper()
		state := it.state(id)
		if state[quest.StateAck] != ack || state[quest.StateAckMs] != ackMs {
			t.Errorf("%s: ack %v at %v, want %v at %v", what, state[quest.StateAck], state[quest.StateAckMs], ack, ackMs)
		}
	}
	nowMs := func() int64 { return it.clock.Now().UnixMilli() }
	it.advance()
	is("at first", 0, 0)

	// Each of these changes what the hero does, so that it shows whether it counts
	it.numbered("Key", map[string]any{"key": "D", "isDown": true}, 1)
	first := nowMs()
	is("the first input", 1, first)
	it.advance()
	is("a tick later", 1, first)
	isDown := true
	for _, n := range []any{nil, 0, -3, 1, 2.5, "3", 1e300, true, []int{4}, map[string]int{"n": 5}} {
		isDown = !isDown
		it.numbered("Key", map[string]any{"key": "D", "isDown": isDown}, n)
		is("without a new number", 1, first)
		if dx := it.state(id)[constants.StateDx]; (dx != 0.0) != isDown {
			t.Errorf("n = %v: D is down = %v, but the hero walks at %v", n, isDown, dx)
		}
	}
	it.numbered("Key", map[string]any{"key": "D", "isDown": false}, 40)
	left := nowMs()
	is("a number may be left out", 40, left)
	it.numbered("Key", map[string]any{"key": "D", "isDown": true}, 7)
	is("a lower number", 40, left)
	if dx := it.state(id)[constants.StateDx]; dx == 0.0 {
		t.Error("an input with a lower number does not count")
	}
	it.numbered("Key", map[string]any{"key": "D", "isDown": false}, nil)

	// Every input that moves a hero has one
	it.numbered("Action", map[string]any{"type": "guard", "isDown": true}, 41)
	is("a guard", 41, nowMs())
	it.numbered("Click", map[string]any{"x": 1, "y": 1, "isDown": true, "button": 0}, 42)
	is("a click", 42, nowMs())
	state := it.state(id)
	if want := nowMs() + 140; state[quest.StateSwing] != quest.SwingWindup || state[quest.StateEndMs] != want {
		t.Errorf("the hero is in %q until %v, want a wind-up until %v", state[quest.StateSwing], state[quest.StateEndMs], want)
	}
	// 400 ms after its start the attack is over: a press 380 ms before that is forgotten, and a later one waits
	it.numbered("Action", map[string]any{"type": "dodge", "direction": 0}, 43)
	is("a roll", 43, nowMs())
	if wait := it.state(id)[quest.StateWait]; wait != types.InputNumber(0) {
		t.Errorf("a press waits that will be forgotten: %v", wait)
	}
	for range 10 {
		it.advance()
	}
	it.numbered("Action", map[string]any{"type": "dodge", "direction": 0}, 44)
	if wait := it.state(id)[quest.StateWait]; wait != types.InputNumber(44) {
		t.Errorf("the press %v waits, want 44", wait)
	}

	// The first update after a rejoin already has them at 0
	it.client.send("RejoinGame", types.RejoinGameRequest{RoomID: it.room.ID, PlayerID: id, PlayerToken: it.player.Token})
	response := it.client.rejoinResponse()
	moves, _ := response.Moves.(map[string]any)
	if speed, _ := moves["speedPxPerSec"].(float64); math.Abs(speed-quest.Hero.SpeedPxPerSec) > 1e-9 {
		t.Errorf("the answer to a rejoin has the moves %v", response.Moves)
	}
	is("after a rejoin", 0, 0)
	if wait := it.state(id)[quest.StateWait]; wait != types.InputNumber(0) {
		t.Errorf("after a rejoin the press %v waits, want none", wait)
	}
	it.numbered("Key", map[string]any{"key": "D", "isDown": true}, 1)
	is("the first input after a rejoin", 1, nowMs())
}

// A training room gives no moves: its sim clock need not go as fast as that of a client.
func TestRejoinGame_TrainingRoom_NoMoves(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{})
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	for _, options := range []*TrainingOptions{nil, {Enabled: true, TickMultiplier: 10}} {
		room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "room", "player", quest.MapArena, nil, options)
		if err != nil {
			t.Fatal(err)
		}
		s.roomManager.AddGameRoom(room)
		response := connectPlayer(t, httpServer.URL, room, player).rejoin(room, player)
		if isTraining := options != nil; (response.Moves == nil) != isTraining {
			t.Errorf("training room = %v: the answer to a rejoin has the moves %v", isTraining, response.Moves)
		}
	}
}
