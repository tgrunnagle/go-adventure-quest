package server

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

func TestIsTrainingComplete_ManualClock_UsesSimTime(t *testing.T) {
	t.Parallel()

	clock := simclock.NewManualClock()
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{
		Enabled:            true,
		MaxGameDurationSec: 60,
	}, WithClock(clock))
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	steps := []struct {
		name         string
		advance      time.Duration
		sleep        time.Duration
		wantElapsed  float64
		wantComplete bool
	}{
		{name: "at start", wantElapsed: 0, wantComplete: false},
		{name: "real time passes, sim clock does not", sleep: 50 * time.Millisecond, wantElapsed: 0, wantComplete: false},
		{name: "just short of the limit", advance: 59*time.Second + 999*time.Millisecond, wantElapsed: 59.999, wantComplete: false},
		{name: "at the limit", advance: time.Millisecond, wantElapsed: 60, wantComplete: true},
		{name: "past the limit", advance: time.Second, wantElapsed: 61, wantComplete: true},
	}

	for _, step := range steps {
		time.Sleep(step.sleep)
		clock.Advance(step.advance)
		if got := room.GetTrainingElapsedSeconds(); math.Abs(got-step.wantElapsed) > 1e-9 {
			t.Errorf("%s: GetTrainingElapsedSeconds() = %v, want %v", step.name, got, step.wantElapsed)
		}
		if got := room.IsTrainingComplete(); got != step.wantComplete {
			t.Errorf("%s: IsTrainingComplete() = %v, want %v", step.name, got, step.wantComplete)
		}
	}
}

// A reset leaves nothing of the life before it: a room in which a hero is dead and waits to come back goes on
// after it as one in which nothing has happened.
func TestGameRoomReset_PendingRespawn_Cleared(t *testing.T) {
	t.Parallel()
	room, clock := newArenaRoom(t, nil, WithSeed(7))
	control, controlClock := newArenaRoom(t, nil, WithSeed(7))

	tickUntil(t, room, clock, "ann dies", func() bool { return isDead(t, room, "ann") })
	room.Reset()
	control.Reset()
	assertDead(t, room, "ann", false)

	// The rooms show different times, so the end of what an actor does counts from now
	statesOf := func(room *GameRoom, clock *simclock.ManualClock) map[string]map[string]interface{} {
		states := room.GetAllGameObjectStates()
		for _, state := range states {
			if endMs, isActor := state[quest.StateEndMs].(int64); isActor && endMs != 0 {
				state[quest.StateEndMs] = endMs - clock.Now().UnixMilli()
			}
		}
		return states
	}

	// Past the time at which the dead hero would have come back
	for elapsed := time.Duration(0); elapsed <= quest.Hero.Respawn+time.Second; elapsed += testTickInterval {
		if got, want := statesOf(room, clock), statesOf(control, controlClock); !reflect.DeepEqual(got, want) {
			t.Fatalf("%v after the reset the objects are\n%v, want\n%v as in the room where nobody died", elapsed, got, want)
		}
		tickRoom(room, clock)
		tickRoom(control, controlClock)
	}
}

func TestPlayerRespawn_DisableRespawnTimer_AliveNextTick(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		options TrainingOptions
		// deadFor is how much later than the tick that kills it the hero is back
		deadFor time.Duration
	}{
		{"respawn timer", TrainingOptions{Enabled: true}, quest.Hero.Respawn},
		{"no respawn timer", TrainingOptions{Enabled: true, DisableRespawnTimer: true}, testTickInterval},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, clock := newArenaRoom(t, &tt.options)
			dead := func() bool { return isDead(t, room, "ann") }
			tickUntil(t, room, clock, "ann dies", dead)
			if got := tickUntil(t, room, clock, "ann comes back", func() bool { return !dead() }); got != tt.deadFor {
				t.Errorf("ann is back after %v, want %v", got, tt.deadFor)
			}
			if deaths := room.Stats()["ann"]["deaths"]; deaths != 1 {
				t.Errorf("ann has %v deaths, want 1", deaths)
			}
		})
	}
}

func TestGameRoom_SameSeedSameInputs_IdenticalTrajectories(t *testing.T) {
	t.Parallel()

	const ticks = 1500
	server := NewServer(quest.Quest{})
	roomA, clockA := newArenaRoom(t, nil, WithSeed(42))
	roomB, clockB := newArenaRoom(t, nil, WithSeed(42))

	boltFlew, heroRespawned := false, false
	for tick := range ticks {
		for _, run := range []struct {
			room  *GameRoom
			clock *simclock.ManualClock
		}{{roomA, clockA}, {roomB, clockB}} {
			run.clock.Advance(testTickInterval)
			if tick%4 == 0 {
				first, second := scriptedStepActions(tick / 4)
				for id, actions := range map[string][]types.Action{"ann": first, "ben": second} {
					for _, action := range actions {
						server.processEvent(run.room, actionEvent(t, run.room, id, action))
					}
				}
			}
			server.processEvent(run.room, roomTick(run.room))
		}

		a, b := roomA.GetAllGameObjectStates(), roomB.GetAllGameObjectStates()
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("tick %d: the rooms diverged:\nroom A: %v\nroom B: %v", tick, a, b)
		}
		if statsA, statsB := roomA.Stats(), roomB.Stats(); !reflect.DeepEqual(statsA, statsB) {
			t.Fatalf("tick %d: the statistics diverged:\nroom A: %v\nroom B: %v", tick, statsA, statsB)
		}
		boltFlew = boltFlew || len(objectsOfType(roomA, quest.ObjectTypeBolt)) > 0
		heroRespawned = heroRespawned || (roomA.Stats()["ann"]["deaths"] > 0 && !isDead(t, roomA, "ann"))
	}

	// The scripted game must have attacks of both sides, a death and a respawn, or the comparison above
	// proves little.
	if damage := roomA.Stats()["ann"]["damage"]; !boltFlew || !heroRespawned || damage == 0 {
		t.Errorf("scripted game too quiet: a bolt flew %v, ann respawned %v and did %v damage", boltFlew, heroRespawned, damage)
	}
}

// drawNumbers draws random numbers as the rules of a room do.
func drawNumbers(room *GameRoom) []int {
	drawn := make([]int, 20)
	for i := range drawn {
		drawn[i] = room.Intn(1000)
	}
	return drawn
}

// seededDraws returns what a new room with a seed draws first.
func seededDraws(t *testing.T, seed int64) []int {
	t.Helper()
	room, err := NewGameRoom(toyGame{}, "room-id", "room", "PASSWORD", "ABCD", toyMap, WithSeed(seed))
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}
	return drawNumbers(room)
}

// The rules draw their random numbers from the room, so that its seed decides them.
func TestGameRoom_Intn_FollowsSeed(t *testing.T) {
	t.Parallel()
	first := seededDraws(t, 1)
	if again := seededDraws(t, 1); !slices.Equal(first, again) {
		t.Errorf("seed 1 draws %v and then %v", first, again)
	}
	if other := seededDraws(t, 2); slices.Equal(first, other) {
		t.Errorf("seeds 1 and 2 both draw %v", first)
	}
}

func TestHandleCreateGame_Seed_DecidesDraws(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	seed := int64(7)
	room, _ := s.GetRoom(createSteppedRoom(t, s, &seed).RoomID)
	if drawn, want := drawNumbers(room), seededDraws(t, seed); !slices.Equal(drawn, want) {
		t.Errorf("a room created with seed %d draws %v, want %v", seed, drawn, want)
	}
}

// What an episode draws depends on the seed of its reset only, not on the room's own seed or on what
// the room drew before.
func TestHandleTrainingStep_ResetSeed_IgnoresHistory(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	resetSeed := int64(5)
	want := seededDraws(t, resetSeed)
	for i, roomSeed := range []int64{7, 8} {
		created := createSteppedRoom(t, s, &roomSeed)
		room, _ := s.GetRoom(created.RoomID)
		for range i {
			drawNumbers(room)
		}
		mustStep(t, s, 1, TrainingStepRoomRequest{RoomID: created.RoomID, PlayerToken: created.PlayerToken, Reset: true, Seed: &resetSeed})
		if drawn := drawNumbers(room); !slices.Equal(drawn, want) {
			t.Errorf("a room of seed %d draws %v after a reset with seed %d, want %v", roomSeed, drawn, resetSeed, want)
		}
	}
}

func TestNewGameRoom_DefaultConstructors_UseWallClock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func() (*GameRoom, error)
	}{
		{name: "NewGameRoom", build: func() (*GameRoom, error) {
			return NewGameRoom(quest.Quest{}, "id", "room", "PASSWORD", "ABCD", quest.MapVale)
		}},
		{name: "NewGameRoomWithTickConfig", build: func() (*GameRoom, error) {
			return NewGameRoomWithTickConfig(quest.Quest{}, "id", "room", "PASSWORD", "ABCD", quest.MapVale, &TickConfig{TickMultiplier: 2})
		}},
		{name: "NewGameRoomWithTrainingConfig", build: func() (*GameRoom, error) {
			return NewGameRoomWithTrainingConfig(quest.Quest{}, "id", "room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{Enabled: true})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, err := tt.build()
			if err != nil {
				t.Fatalf("Failed to create room: %v", err)
			}
			if _, ok := room.Clock().(simclock.WallClock); !ok {
				t.Errorf("room clock is %T, want simclock.WallClock", room.Clock())
			}
		})
	}
}

func TestNewGameRoom_NilClock_ReturnsError(t *testing.T) {
	t.Parallel()

	if _, err := NewGameRoom(quest.Quest{}, "id", "room", "PASSWORD", "ABCD", quest.MapVale, WithClock(nil)); err == nil {
		t.Error("NewGameRoom with a nil clock returned no error")
	}
}

func TestGameRoomHandle_ManualClock_HeroUsesRoomClock(t *testing.T) {
	t.Parallel()
	room, clock := newManualClockRoom(t, nil)
	pressKey(t, room, "ann", "D")
	start := storedFloat(t, room, "ann", constants.StateX)

	// With the room clock still, a tick does not move the hero.
	applyEvent(room, roomTick(room))
	if got := storedFloat(t, room, "ann", constants.StateX); got != start {
		t.Fatalf("the hero moved from x=%v to x=%v on a tick with the room clock still", start, got)
	}

	tickRoom(room, clock)
	want := quest.Hero.SpeedPxPerSec * testTickInterval.Seconds()
	if moved := storedFloat(t, room, "ann", constants.StateX) - start; math.Abs(moved-want) > 1e-9 {
		t.Errorf("the hero moved %v px over 20 ms of room clock, want %v", moved, want)
	}
}
