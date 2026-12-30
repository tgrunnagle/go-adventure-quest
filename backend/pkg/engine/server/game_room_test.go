package server

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/quest"
)

func TestCalculateTickInterval_Default(t *testing.T) {
	interval, multiplier, err := calculateTickInterval(nil)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if interval != DefaultTickInterval {
		t.Errorf("Expected interval %v, got %v", DefaultTickInterval, interval)
	}
	if multiplier != 1.0 {
		t.Errorf("Expected multiplier 1.0, got %v", multiplier)
	}
}

func TestCalculateTickInterval_WithInterval(t *testing.T) {
	tests := []struct {
		name           string
		config         *TickConfig
		wantInterval   time.Duration
		wantMultiplier float64
		wantErr        bool
	}{
		{
			name:           "Normal interval (10ms)",
			config:         &TickConfig{TickInterval: 10 * time.Millisecond},
			wantInterval:   10 * time.Millisecond,
			wantMultiplier: 2.0,
			wantErr:        false,
		},
		{
			name:           "Fast interval (2ms)",
			config:         &TickConfig{TickInterval: 2 * time.Millisecond},
			wantInterval:   2 * time.Millisecond,
			wantMultiplier: 10.0,
			wantErr:        false,
		},
		{
			name:           "Slow interval (40ms)",
			config:         &TickConfig{TickInterval: 40 * time.Millisecond},
			wantInterval:   40 * time.Millisecond,
			wantMultiplier: 0.5,
			wantErr:        false,
		},
		{
			name:         "Too fast (below minimum)",
			config:       &TickConfig{TickInterval: 500 * time.Microsecond},
			wantInterval: 0,
			wantErr:      true,
		},
		{
			name:         "Too slow (above maximum)",
			config:       &TickConfig{TickInterval: 2000 * time.Millisecond},
			wantInterval: 0,
			wantErr:      true,
		},
		{
			name:           "Minimum allowed (1ms)",
			config:         &TickConfig{TickInterval: 1 * time.Millisecond},
			wantInterval:   1 * time.Millisecond,
			wantMultiplier: 20.0,
			wantErr:        false,
		},
		{
			name:           "Maximum allowed (1000ms)",
			config:         &TickConfig{TickInterval: 1000 * time.Millisecond},
			wantInterval:   1000 * time.Millisecond,
			wantMultiplier: 0.02,
			wantErr:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			interval, multiplier, err := calculateTickInterval(tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("calculateTickInterval() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if interval != tt.wantInterval {
					t.Errorf("calculateTickInterval() interval = %v, want %v", interval, tt.wantInterval)
				}
				if multiplier != tt.wantMultiplier {
					t.Errorf("calculateTickInterval() multiplier = %v, want %v", multiplier, tt.wantMultiplier)
				}
			}
		})
	}
}

func TestCalculateTickInterval_WithMultiplier(t *testing.T) {
	tests := []struct {
		name           string
		config         *TickConfig
		wantInterval   time.Duration
		wantMultiplier float64
		wantErr        bool
	}{
		{
			name:           "2x speed",
			config:         &TickConfig{TickMultiplier: 2.0},
			wantInterval:   10 * time.Millisecond,
			wantMultiplier: 2.0,
			wantErr:        false,
		},
		{
			name:           "10x speed",
			config:         &TickConfig{TickMultiplier: 10.0},
			wantInterval:   2 * time.Millisecond,
			wantMultiplier: 10.0,
			wantErr:        false,
		},
		{
			name:           "Half speed",
			config:         &TickConfig{TickMultiplier: 0.5},
			wantInterval:   40 * time.Millisecond,
			wantMultiplier: 0.5,
			wantErr:        false,
		},
		{
			name:         "Too fast multiplier (results in < 1ms)",
			config:       &TickConfig{TickMultiplier: 100.0},
			wantInterval: 0,
			wantErr:      true,
		},
		{
			name:         "Too slow multiplier (results in > 1000ms)",
			config:       &TickConfig{TickMultiplier: 0.01},
			wantInterval: 0,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			interval, multiplier, err := calculateTickInterval(tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("calculateTickInterval() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if interval != tt.wantInterval {
					t.Errorf("calculateTickInterval() interval = %v, want %v", interval, tt.wantInterval)
				}
				if multiplier != tt.wantMultiplier {
					t.Errorf("calculateTickInterval() multiplier = %v, want %v", multiplier, tt.wantMultiplier)
				}
			}
		})
	}
}

func TestCalculateTickInterval_IntervalTakesPrecedence(t *testing.T) {
	// When both TickInterval and TickMultiplier are set, TickInterval should take precedence
	config := &TickConfig{
		TickInterval:   5 * time.Millisecond,
		TickMultiplier: 10.0, // Would result in 2ms, but should be ignored
	}

	interval, _, err := calculateTickInterval(config)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if interval != 5*time.Millisecond {
		t.Errorf("Expected interval 5ms, got %v", interval)
	}
}

func TestNewGameRoomWithTickConfig(t *testing.T) {
	tests := []struct {
		name           string
		config         *TickConfig
		wantInterval   time.Duration
		wantMultiplier float64
		wantErr        bool
	}{
		{
			name:           "Default config (nil)",
			config:         nil,
			wantInterval:   DefaultTickInterval,
			wantMultiplier: 1.0,
			wantErr:        false,
		},
		{
			name:           "Custom interval 10ms",
			config:         &TickConfig{TickInterval: 10 * time.Millisecond},
			wantInterval:   10 * time.Millisecond,
			wantMultiplier: 2.0,
			wantErr:        false,
		},
		{
			name:           "Custom multiplier 5x",
			config:         &TickConfig{TickMultiplier: 5.0},
			wantInterval:   4 * time.Millisecond,
			wantMultiplier: 5.0,
			wantErr:        false,
		},
		{
			name:    "Invalid interval (too fast)",
			config:  &TickConfig{TickInterval: 100 * time.Microsecond},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewGameRoomWithTickConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if room.TickInterval != tt.wantInterval {
					t.Errorf("Room.TickInterval = %v, want %v", room.TickInterval, tt.wantInterval)
				}
				if room.TickMultiplier != tt.wantMultiplier {
					t.Errorf("Room.TickMultiplier = %v, want %v", room.TickMultiplier, tt.wantMultiplier)
				}
			}
		})
	}
}

func TestTickLoopStartsAndStops(t *testing.T) {
	room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, &TickConfig{
		TickInterval: 5 * time.Millisecond, // Fast interval for quick testing
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	var tickCount int64
	room.StartTickLoop(func(r *GameRoom, event *game_objects.GameEvent) {
		atomic.AddInt64(&tickCount, 1)
	})

	// Wait for some ticks
	time.Sleep(30 * time.Millisecond)

	// Stop the tick loop
	room.StopTickLoop()

	// Capture the count after stopping
	countAfterStop := atomic.LoadInt64(&tickCount)

	// We should have at least a few ticks (30ms / 5ms = ~6 ticks)
	if countAfterStop < 3 {
		t.Errorf("Expected at least 3 ticks, got %d", countAfterStop)
	}

	// Wait a bit more and verify no more ticks happen
	time.Sleep(20 * time.Millisecond)
	countAfterWait := atomic.LoadInt64(&tickCount)

	if countAfterWait != countAfterStop {
		t.Errorf("Tick loop should have stopped, but tick count increased from %d to %d", countAfterStop, countAfterWait)
	}
}

func TestTickLoopCallsCallback(t *testing.T) {
	room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, &TickConfig{
		TickInterval: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	receivedEvents := make(chan *game_objects.GameEvent, 10)
	room.StartTickLoop(func(r *GameRoom, event *game_objects.GameEvent) {
		select {
		case receivedEvents <- event:
		default:
		}
	})
	defer room.StopTickLoop()

	// Wait for at least one event
	select {
	case event := <-receivedEvents:
		if event.EventType != game_objects.EventGameTick {
			t.Errorf("Expected EventGameTick, got %s", event.EventType)
		}
		if event.RoomID != "test-id" {
			t.Errorf("Expected room ID 'test-id', got %s", event.RoomID)
		}
	case <-time.After(50 * time.Millisecond):
		t.Error("Timeout waiting for tick event")
	}
}

func TestStopTickLoopIsIdempotent(t *testing.T) {
	room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	room.StartTickLoop(func(r *GameRoom, event *game_objects.GameEvent) {})

	// Stop multiple times - should not panic
	room.StopTickLoop()
	room.StopTickLoop() // Second stop should be safe
	room.StopTickLoop() // Third stop should also be safe
}

func TestStopTickLoopWithoutStart(t *testing.T) {
	room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Stopping a room that was never started should be safe
	room.StopTickLoop()
}

func TestStartTickLoopIgnoresDoubleStart(t *testing.T) {
	room, err := NewGameRoomWithTickConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, &TickConfig{
		TickInterval: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	var tickCount1 int64
	var tickCount2 int64

	// Start with first callback
	room.StartTickLoop(func(r *GameRoom, event *game_objects.GameEvent) {
		atomic.AddInt64(&tickCount1, 1)
	})

	// Try to start again with a different callback - should be ignored
	room.StartTickLoop(func(r *GameRoom, event *game_objects.GameEvent) {
		atomic.AddInt64(&tickCount2, 1)
	})

	// Wait for some ticks
	time.Sleep(30 * time.Millisecond)

	room.StopTickLoop()

	// Only the first callback should have been called
	count1 := atomic.LoadInt64(&tickCount1)
	count2 := atomic.LoadInt64(&tickCount2)

	if count1 < 3 {
		t.Errorf("Expected at least 3 ticks on first callback, got %d", count1)
	}
	if count2 != 0 {
		t.Errorf("Expected 0 ticks on second callback (should be ignored), got %d", count2)
	}
}

// Training mode tests

func TestNewGameRoomWithTrainingConfig(t *testing.T) {
	tests := []struct {
		name                string
		trainingOptions     *TrainingOptions
		wantTrainingEnabled bool
		wantInterval        time.Duration
		wantMultiplier      float64
		wantErr             bool
	}{
		{
			name:                "No training options (nil)",
			trainingOptions:     nil,
			wantTrainingEnabled: false,
			wantInterval:        DefaultTickInterval,
			wantMultiplier:      1.0,
			wantErr:             false,
		},
		{
			name: "Training mode enabled with 10x speed",
			trainingOptions: &TrainingOptions{
				Enabled:        true,
				TickMultiplier: 10.0,
			},
			wantTrainingEnabled: true,
			wantInterval:        2 * time.Millisecond,
			wantMultiplier:      10.0,
			wantErr:             false,
		},
		{
			name: "Training mode with all options",
			trainingOptions: &TrainingOptions{
				Enabled:             true,
				TickMultiplier:      5.0,
				MaxGameDurationSec:  60,
				DisableRespawnTimer: true,
				MaxKills:            20,
			},
			wantTrainingEnabled: true,
			wantInterval:        4 * time.Millisecond,
			wantMultiplier:      5.0,
			wantErr:             false,
		},
		{
			name: "Training mode disabled (enabled=false)",
			trainingOptions: &TrainingOptions{
				Enabled:        false,
				TickMultiplier: 10.0,
			},
			wantTrainingEnabled: false,
			wantInterval:        DefaultTickInterval,
			wantMultiplier:      1.0,
			wantErr:             false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, tt.trainingOptions)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewGameRoomWithTrainingConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr {
				if room.IsTrainingMode() != tt.wantTrainingEnabled {
					t.Errorf("Room.IsTrainingMode() = %v, want %v", room.IsTrainingMode(), tt.wantTrainingEnabled)
				}
				if room.TickInterval != tt.wantInterval {
					t.Errorf("Room.TickInterval = %v, want %v", room.TickInterval, tt.wantInterval)
				}
				if room.TickMultiplier != tt.wantMultiplier {
					t.Errorf("Room.TickMultiplier = %v, want %v", room.TickMultiplier, tt.wantMultiplier)
				}
			}
		})
	}
}

func TestTrainingModeKillTracking(t *testing.T) {
	room, _ := newToyRoom(t, &TrainingOptions{Enabled: true, MaxKills: 5})
	for i := range 5 {
		if room.IsTrainingComplete() {
			t.Errorf("the training is complete after %d kills, want 5", i)
		}
		touchSlime(t, room, "ann")
	}
	if !room.IsTrainingComplete() {
		t.Error("the training is not complete after 5 kills")
	}
}

func TestTrainingModeDurationTracking(t *testing.T) {
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{
		Enabled:            true,
		MaxGameDurationSec: 1, // 1 second for quick test
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Training should not be complete initially
	if room.IsTrainingComplete() {
		t.Error("Training should not be complete initially")
	}

	// Elapsed time should be very small initially
	elapsed := room.GetTrainingElapsedSeconds()
	if elapsed > 0.5 {
		t.Errorf("Initial elapsed time should be very small, got %v", elapsed)
	}

	// Wait for the duration to expire
	time.Sleep(1100 * time.Millisecond)

	// Training should be complete now
	if !room.IsTrainingComplete() {
		t.Error("Training should be complete after duration expires")
	}
}

func TestIsTrainingModeWithNoOptions(t *testing.T) {
	room, err := NewGameRoom(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	if room.IsTrainingMode() {
		t.Error("Room should not be in training mode by default")
	}

	if room.IsTrainingComplete() {
		t.Error("Training should never be complete when not in training mode")
	}
}

func TestNewGameWithPlayerAndTrainingConfig(t *testing.T) {
	room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{
		Enabled:             true,
		TickMultiplier:      5.0,
		DisableRespawnTimer: true,
		MaxKills:            10,
	})
	if err != nil {
		t.Fatalf("Failed to create room with player: %v", err)
	}

	if player == nil {
		t.Fatal("Player should not be nil")
	}

	if !room.IsTrainingMode() {
		t.Error("Room should be in training mode")
	}

	if room.TickMultiplier != 5.0 {
		t.Errorf("Room.TickMultiplier = %v, want 5.0", room.TickMultiplier)
	}

	if room.TrainingOptions.MaxKills != 10 {
		t.Errorf("Room.TrainingOptions.MaxKills = %v, want 10", room.TrainingOptions.MaxKills)
	}

	if !room.Options().InstantRespawn {
		t.Error("the rules are not told to respawn at once")
	}
}

// Reset tests

func TestGameRoomReset(t *testing.T) {
	room, clock := newManualClockRoom(t, &TrainingOptions{Enabled: true})
	x := storedFloat(t, room, "ann", constants.StateX)
	pressKey(t, room, "ann", "D")
	for range 10 {
		tickRoom(room, clock)
	}
	if got := storedFloat(t, room, "ann", constants.StateX); got <= x {
		t.Fatalf("the hero is at x = %v after 10 ticks, want it to the right of %v", got, x)
	}

	room.Reset()

	// Back at the start, and with no key held
	for range 2 {
		if got, dx := storedFloat(t, room, "ann", constants.StateX), storedFloat(t, room, "ann", constants.StateDx); got != x || dx != 0 {
			t.Errorf("after the reset the hero is at x = %v with dx = %v, want it at rest at %v", got, dx, x)
		}
		tickRoom(room, clock)
	}
	if _, exists := room.GetPlayer("ann"); !exists {
		t.Error("the player is not in the room after the reset")
	}
}

func TestGameRoomResetResetsTrainingStartTime(t *testing.T) {
	room, _, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Wait a bit so we can detect if the start time is reset
	time.Sleep(100 * time.Millisecond)

	// Get elapsed time before reset
	elapsedBefore := room.GetTrainingElapsedSeconds()
	if elapsedBefore < 0.05 {
		t.Error("Expected some elapsed time before reset")
	}

	// Reset the game
	room.Reset()

	// Get elapsed time after reset - should be very small
	elapsedAfter := room.GetTrainingElapsedSeconds()
	if elapsedAfter > 0.05 {
		t.Errorf("Elapsed time should be near 0 after reset, got %v", elapsedAfter)
	}
}

func TestGameRoomResetWithSpectator(t *testing.T) {
	// Create a room with a player
	room, _, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Add a spectator
	spectator, err := AddPlayerToGame(room, "spectator", room.Password, true)
	if err != nil {
		t.Fatalf("Failed to add spectator: %v", err)
	}

	// Reset the game
	room.Reset()

	// Verify spectator is still in the room
	_, spectatorExists := room.GetPlayer(spectator.ID)
	if !spectatorExists {
		t.Error("Spectator should still exist after reset")
	}

	// Verify spectators list still has the spectator
	spectators, _ := room.nextSpectatorList()
	found := false
	for _, name := range spectators {
		if name == "spectator" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Spectator should still be in spectators list after reset")
	}
}

// Player Stats tests

func TestPlayerStatsInitialization(t *testing.T) {
	room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, nil)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Verify player stats are initialized
	assertStats(t, room, player.ID, questStats(0, 0, 0))
}

func TestPlayerStatsNotInitializedForSpectators(t *testing.T) {
	room, _, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{Enabled: true})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Add a spectator
	spectator, err := AddPlayerToGame(room, "spectator", room.Password, true)
	if err != nil {
		t.Fatalf("Failed to add spectator: %v", err)
	}

	// Verify spectator does not have stats
	_, exists := room.Stats()[spectator.ID]
	if exists {
		t.Error("Spectator should not have player stats")
	}
}

// The statistics are those of each player, and of the room's own actors.
func TestStats_AllPlayers(t *testing.T) {
	room, _ := newToyRoom(t, nil)
	touchSlime(t, room, "ben")
	touchSlime(t, room, "ben")
	want := map[string]engine.Stats{"ann": toyStats(0, 0), "ben": toyStats(0, 2), toySlimeID: toyStats(0, 0)}
	if got := room.Stats(); !reflect.DeepEqual(got, want) {
		t.Errorf("the statistics are %v, want %v", got, want)
	}
}

func TestStats_ReturnsCopy(t *testing.T) {
	room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, nil)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Get stats and modify the returned copy
	allStats := room.Stats()
	allStats[player.ID]["kills"] = 999

	// Verify original stats are unchanged
	assertStats(t, room, player.ID, questStats(0, 0, 0))
}

func TestPlayerStatsResetOnGameReset(t *testing.T) {
	room, _ := newToyRoom(t, &TrainingOptions{Enabled: true})
	touchSlime(t, room, "ann")
	touchSlime(t, room, "ben")
	touchSlime(t, room, "ben")
	assertStats(t, room, "ann", toyStats(0, 1))
	assertStats(t, room, "ben", toyStats(0, 2))
	if got := touches(room); got != 3 {
		t.Errorf("the room has counted %d deaths, want 3", got)
	}

	room.Reset()

	for _, id := range []string{"ann", "ben"} {
		assertStats(t, room, id, toyStats(0, 0))
	}
	if got := touches(room); got != 0 {
		t.Errorf("the room has counted %d deaths after the reset, want 0", got)
	}
}

// Spectator throttling tests

func TestSpectatorThrottler_NoThrottlingForNormalRoom(t *testing.T) {
	// Create a room without training mode
	room, err := NewGameRoom(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Without training mode, ShouldThrottleSpectatorUpdate should always return false
	for i := 0; i < 100; i++ {
		if room.ShouldThrottleSpectatorUpdate() {
			t.Error("ShouldThrottleSpectatorUpdate should return false for non-training rooms")
		}
	}
}

func TestSpectatorThrottler_NoThrottlingFor1xSpeed(t *testing.T) {
	// Create a training room with 1x speed (no acceleration)
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{
		Enabled:        true,
		TickMultiplier: 1.0,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Without acceleration (1x speed), ShouldThrottleSpectatorUpdate should always return false
	for i := 0; i < 100; i++ {
		if room.ShouldThrottleSpectatorUpdate() {
			t.Error("ShouldThrottleSpectatorUpdate should return false for 1x speed training rooms")
		}
	}
}

func TestSpectatorThrottler_ThrottlesAcceleratedTraining(t *testing.T) {
	// Create a training room with 10x speed
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{
		Enabled:        true,
		TickMultiplier: 10.0,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// First call should not throttle (allows the update)
	if room.ShouldThrottleSpectatorUpdate() {
		t.Error("First call to ShouldThrottleSpectatorUpdate should return false")
	}

	// Immediate subsequent calls should throttle
	throttled := false
	for i := 0; i < 10; i++ {
		if room.ShouldThrottleSpectatorUpdate() {
			throttled = true
			break
		}
	}
	if !throttled {
		t.Error("Immediate subsequent calls should be throttled")
	}
}

func TestSpectatorThrottler_AllowsUpdateAfterMinInterval(t *testing.T) {
	// Create a training room with 10x speed
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "test-id", "test-room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{
		Enabled:        true,
		TickMultiplier: 10.0,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// First call should not throttle
	if room.ShouldThrottleSpectatorUpdate() {
		t.Error("First call should not throttle")
	}

	// Wait for longer than the minimum interval (16ms)
	time.Sleep(20 * time.Millisecond)

	// Next call should not throttle
	if room.ShouldThrottleSpectatorUpdate() {
		t.Error("Call after waiting should not throttle")
	}
}

func TestSpectatorCountAndPlayerCount(t *testing.T) {
	// Create a room with a player
	room, player1, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "player1", quest.MapVale, nil, &TrainingOptions{
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Initially: 1 player, 0 spectators
	if room.GetPlayerCount() != 1 {
		t.Errorf("Expected 1 player, got %d", room.GetPlayerCount())
	}
	if room.GetSpectatorCount() != 0 {
		t.Errorf("Expected 0 spectators, got %d", room.GetSpectatorCount())
	}
	if room.HasSpectators() {
		t.Error("Expected HasSpectators to return false")
	}

	// Add a second player
	_, err = AddPlayerToGame(room, "player2", room.Password, false)
	if err != nil {
		t.Fatalf("Failed to add player2: %v", err)
	}

	// Now: 2 players, 0 spectators
	if room.GetPlayerCount() != 2 {
		t.Errorf("Expected 2 players, got %d", room.GetPlayerCount())
	}
	if room.GetSpectatorCount() != 0 {
		t.Errorf("Expected 0 spectators, got %d", room.GetSpectatorCount())
	}

	// Add a spectator
	_, err = AddPlayerToGame(room, "spectator1", room.Password, true)
	if err != nil {
		t.Fatalf("Failed to add spectator: %v", err)
	}

	// Now: 2 players, 1 spectator
	if room.GetPlayerCount() != 2 {
		t.Errorf("Expected 2 players, got %d", room.GetPlayerCount())
	}
	if room.GetSpectatorCount() != 1 {
		t.Errorf("Expected 1 spectator, got %d", room.GetSpectatorCount())
	}
	if !room.HasSpectators() {
		t.Error("Expected HasSpectators to return true")
	}

	// Add another spectator
	_, err = AddPlayerToGame(room, "spectator2", room.Password, true)
	if err != nil {
		t.Fatalf("Failed to add second spectator: %v", err)
	}

	// Now: 2 players, 2 spectators
	if room.GetPlayerCount() != 2 {
		t.Errorf("Expected 2 players, got %d", room.GetPlayerCount())
	}
	if room.GetSpectatorCount() != 2 {
		t.Errorf("Expected 2 spectators, got %d", room.GetSpectatorCount())
	}

	// Remove first player
	room.RemovePlayer(player1.ID)

	// Now: 1 player, 2 spectators
	if room.GetPlayerCount() != 1 {
		t.Errorf("Expected 1 player after removal, got %d", room.GetPlayerCount())
	}
	if room.GetSpectatorCount() != 2 {
		t.Errorf("Expected 2 spectators after player removal, got %d", room.GetSpectatorCount())
	}
}

// Each concurrent join test repeats in fresh rooms, so that the joins overlap in some of them.
const (
	concurrentJoinRooms   = 50
	concurrentJoinsPerRun = 8
)

// newEmptyRoom builds a room with no players.
func newEmptyRoom(t *testing.T) *GameRoom {
	t.Helper()
	room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "room-id", "room", "PASSWORD", "ABCD", quest.MapVale, nil, nil)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}
	return room
}

// addPlayer adds a player with the given ID to the room. It may be called on any goroutine.
func addPlayer(t *testing.T, room *GameRoom, id string) {
	t.Helper()
	if err := room.AddPlayer(id, &ConnectedPlayer{ID: id, Name: id, Token: id + "-token"}); err != nil {
		t.Errorf("AddPlayer(%q) = %v, want no error", id, err)
	}
}

// runConcurrently calls fn with 0 to n-1, each on its own goroutine, releasing
// them all at once, and waits for them to return.
func runConcurrently(n int, fn func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			fn(i)
		})
	}
	close(start)
	wg.Wait()
}

func TestAddPlayer_ConcurrentJoins_AddsEveryPlayer(t *testing.T) {
	t.Parallel()
	for range concurrentJoinRooms {
		room := newEmptyRoom(t)
		runConcurrently(concurrentJoinsPerRun, func(i int) {
			id := fmt.Sprintf("player-%d", i)
			addPlayer(t, room, id)
			// A client looks its player up right after joining, while others still join
			if _, exists := room.GetPlayer(id); !exists {
				t.Errorf("GetPlayer(%q) found no player after it joined", id)
			}
		})

		if got := room.GetPlayerCount(); got != concurrentJoinsPerRun {
			t.Fatalf("GetPlayerCount() = %d, want %d", got, concurrentJoinsPerRun)
		}
		if got := len(objectsOfType(room, quest.ObjectTypeHero)); got != concurrentJoinsPerRun {
			t.Fatalf("room has %d heroes, want %d", got, concurrentJoinsPerRun)
		}
	}
}

func TestAddPlayer_ConcurrentJoinsWithSameID_AddsExactlyOne(t *testing.T) {
	t.Parallel()
	for range concurrentJoinRooms {
		room := newEmptyRoom(t)
		var added atomic.Int32
		runConcurrently(concurrentJoinsPerRun, func(i int) {
			token := fmt.Sprintf("token-%d", i)
			err := room.AddPlayer("player", &ConnectedPlayer{ID: "player", Name: "player", Token: token})
			if err == nil {
				added.Add(1)
			} else if !errors.Is(err, errPlayerExists) {
				t.Errorf("AddPlayer = %v, want %v", err, errPlayerExists)
			}
		})

		if got := added.Load(); got != 1 {
			t.Fatalf("%d concurrent AddPlayer calls with the same ID succeeded, want 1", got)
		}
	}
}

func TestTrainingEpisodeCounter(t *testing.T) {
	// Create a training room
	room, _, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Initial episode should be 1
	if room.GetTrainingEpisode() != 1 {
		t.Errorf("Initial episode should be 1, got %d", room.GetTrainingEpisode())
	}

	// Reset should increment episode
	room.Reset()
	if room.GetTrainingEpisode() != 2 {
		t.Errorf("Episode after first reset should be 2, got %d", room.GetTrainingEpisode())
	}

	// Reset again
	room.Reset()
	if room.GetTrainingEpisode() != 3 {
		t.Errorf("Episode after second reset should be 3, got %d", room.GetTrainingEpisode())
	}
}

func TestGetRoomDuration(t *testing.T) {
	room, _, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "test-room", "test-player", quest.MapVale, nil, &TrainingOptions{
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}

	// Duration should be very small initially
	duration := room.GetRoomDuration()
	if duration > 100*time.Millisecond {
		t.Errorf("Initial duration should be very small, got %v", duration)
	}

	// Wait a bit
	time.Sleep(50 * time.Millisecond)

	// Duration should increase
	duration = room.GetRoomDuration()
	if duration < 40*time.Millisecond {
		t.Errorf("Duration should be at least 40ms after waiting, got %v", duration)
	}
}

func TestGameRoomReset_RepeatedEpisodes_NoObjectOrSubscriberGrowth(t *testing.T) {
	t.Parallel()
	room, clock := newArenaRoom(t, nil, WithSeed(3))
	room.Reset()
	wantObjects := room.ObjectManager.Len()
	wantSubscriptions := room.EventManager.SubscriptionCount()

	for range 200 {
		tickUntil(t, room, clock, "a bolt flies", func() bool { return len(objectsOfType(room, quest.ObjectTypeBolt)) > 0 })
		if got := room.ObjectManager.Len(); got != wantObjects+1 {
			t.Fatalf("objects with a bolt in the room = %d, want %d", got, wantObjects+1)
		}
		room.Reset()
	}

	if got := room.ObjectManager.Len(); got != wantObjects {
		t.Errorf("objects after 200 episodes = %d, want %d as after the first reset", got, wantObjects)
	}
	if got := room.EventManager.SubscriptionCount(); got != wantSubscriptions {
		t.Errorf("event subscriptions after 200 episodes = %d, want %d as after the first reset", got, wantSubscriptions)
	}
}

// A live room is never reset, so what a bolt leaves behind would add up for as long as it runs.
func TestGameRoom_BoltsWithoutReset_NoObjectOrSubscriberGrowth(t *testing.T) {
	t.Parallel()
	room, clock := newArenaRoom(t, nil, WithSeed(3))
	wantObjects := room.ObjectManager.Len()
	wantSubscriptions := room.EventManager.SubscriptionCount()

	for i := range 50 {
		var bolts []game_objects.GameObject
		tickUntil(t, room, clock, "a bolt flies", func() bool {
			bolts = objectsOfType(room, quest.ObjectTypeBolt)
			return len(bolts) > 0
		})
		tickUntil(t, room, clock, "the bolt is gone", func() bool { return len(objectsOfType(room, quest.ObjectTypeBolt)) == 0 })
		if object, exists := room.ObjectManager.GetObject(bolts[0].GetID()); exists || object != nil {
			t.Fatalf("GetObject() of removed bolt %d = %v, %v, want nothing", i, object, exists)
		}
	}

	if got := room.ObjectManager.Len(); got != wantObjects {
		t.Errorf("objects after 50 bolts came and went = %d, want %d", got, wantObjects)
	}
	if got := room.EventManager.SubscriptionCount(); got != wantSubscriptions {
		t.Errorf("event subscriptions after 50 bolts came and went = %d, want %d", got, wantSubscriptions)
	}
}
