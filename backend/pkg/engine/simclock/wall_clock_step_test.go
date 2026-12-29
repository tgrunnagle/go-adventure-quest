package simclock_test

import (
	"maps"
	"testing"
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/server"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/quest"
)

// fakeHost is a machine whose wall clock can be set apart from the time that passes.
type fakeHost struct {
	wall    time.Time
	elapsed time.Duration
}

func newFakeHost() *fakeHost {
	return &fakeHost{wall: time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)}
}

// clock returns a WallClock made now, on this host. Make one per host.
func (h *fakeHost) clock() simclock.WallClock {
	return simclock.NewWallClockFrom(
		func() time.Time { return h.wall },
		func(time.Time) time.Duration { return h.elapsed },
	)
}

// pass lets real time pass, which both of the host's clocks follow.
func (h *fakeHost) pass(d time.Duration) {
	h.wall = h.wall.Add(d)
	h.elapsed += d
}

// stepBack sets the host's wall clock back, as a time sync does.
func (h *fakeHost) stepBack(d time.Duration) {
	h.wall = h.wall.Add(-d)
}

// stepSizes are the steps back each test plays through: none, for comparison, the one
// seen in Docker, and one far longer than any cooldown.
var stepSizes = []time.Duration{0, 2 * time.Second, time.Hour}

func TestWallClockNow_HostClockStepsBack_KeepsAdvancing(t *testing.T) {
	t.Parallel()

	host := newFakeHost()
	clock := host.clock()
	start := clock.Now()
	if !start.Equal(host.wall) {
		t.Errorf("a new clock reads %v, want the host's wall clock, %v", start, host.wall)
	}

	host.pass(300 * time.Millisecond)
	host.stepBack(2 * time.Second)
	if got := clock.Now().UnixMilli() - start.UnixMilli(); got != 300 {
		t.Errorf("the clock moved %d ms over 300 ms with a step back, want 300", got)
	}
	host.pass(50 * time.Millisecond)
	if got := clock.Now().UnixMilli() - start.UnixMilli(); got != 350 {
		t.Errorf("the clock moved %d ms over 350 ms with a step back, want 350", got)
	}
}

// swingChanges lets a hero strike once in a room on the clock of a host, and returns after how long each part
// of the attack began. In each part, and 100 ms after the hero joined, the wall clock of the host is set back
// by step.
func swingChanges(t *testing.T, step time.Duration) map[string]time.Duration {
	t.Helper()
	const tick = 10 * time.Millisecond
	host := newFakeHost()
	room, player, err := server.NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "room", "player", quest.MapVale, nil, nil, server.WithClock(host.clock()))
	if err != nil {
		t.Fatal(err)
	}
	hero, _ := room.ObjectManager.GetObject(player.ID)
	handle := func(event game_objects.EventType, data map[string]interface{}) {
		room.Handle([]*game_objects.GameEvent{game_objects.NewGameEvent(room.ID, event, data, 1, nil)})
	}
	host.pass(100 * time.Millisecond)
	host.stepBack(step)
	handle(quest.EventAttackInput, map[string]interface{}{"playerId": player.ID, "isDown": true})

	began := make(map[string]time.Duration)
	last := ""
	for elapsed := time.Duration(0); elapsed < 5*time.Second; elapsed += tick {
		handle(game_objects.EventGameTick, nil)
		if swing, _ := hero.GetStateValue(quest.StateSwing); swing != last {
			last = swing.(string)
			began[last] = elapsed
			if last == "" {
				return began
			}
			host.stepBack(step)
		}
		host.pass(tick)
	}
	t.Fatalf("with a step of %v the attack has not ended after 5 s: %v", step, began)
	return nil
}

func TestHeroAttack_HostClockStepsBack_KeepsLength(t *testing.T) {
	t.Parallel()
	want := swingChanges(t, stepSizes[0])
	if len(want) != 3 || want[quest.SwingWindup] != 0 || want[quest.SwingRecovery] <= 0 || want[""] <= want[quest.SwingRecovery] {
		t.Fatalf("the parts of the attack begin after %v, want a wind-up at once, then a recovery and the end", want)
	}
	for _, step := range stepSizes[1:] {
		if got := swingChanges(t, step); !maps.Equal(got, want) {
			t.Errorf("with a step of %v the parts of the attack begin after %v, want %v as without one", step, got, want)
		}
	}
}
