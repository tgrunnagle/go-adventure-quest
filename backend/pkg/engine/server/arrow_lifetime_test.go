package server

import (
	"testing"
	"time"

	"go-ws-server/pkg/game"
)

func TestRespawn_RefillsArrows(t *testing.T) {
	t.Parallel()
	for _, arrows := range []int{0, 1, game.PlayerMaxArrows} {
		room, clock := newManualClockRoom(t, nil)
		victim := roomPlayer(t, room, "victim")
		placePlayer(room, victim, openX, openY)
		victim.SetState(game.StateArrowCount, arrows)
		placeArrow(room, "shot", roomPlayer(t, room, "killer"), openX, openY, false)

		runTicks(room, clock, testTickInterval)
		if !playerDead(t, victim) || storedArrowCount(t, victim) != arrows {
			t.Fatalf("dead: %v with %d arrows, want dead with %d", playerDead(t, victim), storedArrowCount(t, victim), arrows)
		}
		runTicks(room, clock, time.Duration(game.PlayerRespawnTimeSec*float64(time.Second)))
		if playerDead(t, victim) {
			t.Fatal("the victim has not respawned")
		}
		if got := storedArrowCount(t, victim); got != game.PlayerStartingArrows {
			t.Errorf("respawned with %d arrows after dying with %d, want %d", got, arrows, game.PlayerStartingArrows)
		}
	}
}
