package server

import (
	"encoding/json"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// AC2.2: a player gets the times of its hero after a pickup, and with the first state after a rejoin and in another zone.
func TestTimes_ReachThePlayer(t *testing.T) {
	t.Parallel()
	const sword, both = "sword:140:260,sword+bash:300:400:4000", "sword:140:260,sword+bash:300:400:4000,longsword:140:260,longsword+bash:300:400:4000"
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	yard.world.lock.Lock()
	yard.world.state.Heroes[engine.Owner{Username: "BEN"}] = json.RawMessage(`{"version": 9, "xp": 160, "skills": {"bash": 1}}`)
	yard.world.lock.Unlock()
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	// The times in the next state of the hero that its player gets
	nextTimes := func() any {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; {
			update, _ := ben.nextGameState(time.Until(deadline))
			if state := update.ObjectStates[joined.PlayerID]; state != nil {
				return state[quest.StateTimes]
			}
		}
	}
	if got := nextTimes(); got != sword {
		t.Errorf("after the join the times are %v, want %s", got, sword)
	}
	ben.walk(yard, joined.PlayerID, 90, 90) // There the longsword is the nearest
	ben.action(types.Action{Type: "pickup"})
	got := nextTimes()
	for deadline := time.Now().Add(5 * time.Second); got == sword && time.Now().Before(deadline); {
		got = nextTimes()
	}
	if got != both {
		t.Errorf("after the pickup the times are %v, want %s", got, both)
	}

	ben.disconnect(yard, joined.PlayerID)
	ben = st.connect(yard, joined.PlayerID, joined.PlayerToken)
	if got := nextTimes(); got != both {
		t.Errorf("after the rejoin the times are %v, want %s", got, both)
	}
	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)
	if got := nextTimes(); got != both {
		t.Errorf("in the field the times are %v, want %s", got, both)
	}
}
