package server

import (
	"reflect"
	"testing"

	"go-ws-server/pkg/server/constants"
	"go-ws-server/pkg/server/game_objects"
)

func TestPlayer_ArrowPickups_Counted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		arrows     int
		wantArrows int
		wantTaken  bool
		want       game_objects.ActionCounts
	}{
		{name: "with room", arrows: 2, wantArrows: 3, wantTaken: true, want: game_objects.ActionCounts{ArrowPickups: 1}},
		{name: "full", arrows: constants.PlayerMaxArrows, wantArrows: constants.PlayerMaxArrows},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, clock := newManualClockRoom(t, nil)
			player := joinAt(t, room, "player", openX, openY)
			player.SetState(constants.StateArrowCount, tt.arrows)
			arrow := placeLooseArrow(t, room, "arrow", openX, openY)

			// The later ticks must not count it again
			for range 3 {
				placePlayer(room, player, openX, openY)
				clock.Advance(testTickInterval)
				applyEvent(room, roomTick(room))
			}

			if got := storedArrowCount(t, player); got != tt.wantArrows {
				t.Errorf("the player has %d arrows, want %d", got, tt.wantArrows)
			}
			if taken := !inRoom(room, arrow); taken != tt.wantTaken {
				t.Errorf("arrow taken = %v, want %v", taken, tt.wantTaken)
			}
			assertStats(t, room, "player", PlayerStats{ActionCounts: tt.want})
		})
	}
}

func TestSteppedRoom_PickupCounts(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	first, second := roomPlayer(t, pair.room, pair.firstID), roomPlayer(t, pair.room, pair.secondID)
	placePlayer(pair.room, first, openX, openY)
	placePlayer(pair.room, second, openX-200, groundY)
	first.SetState(constants.StateArrowCount, 2)
	placeArrow(pair.room, "arrow", second, openX, openY, true)

	stats := mustStep(t, s, 4, pair.entry(nil))[0].PlayerStats
	want := map[string]PlayerStats{
		pair.firstID:  {ActionCounts: game_objects.ActionCounts{ArrowPickups: 1}},
		pair.secondID: {},
	}
	if !reflect.DeepEqual(stats, want) {
		t.Errorf("stats = %+v, want %+v", stats, want)
	}

	reset := TrainingStepRoomRequest{RoomID: pair.room.ID, PlayerToken: pair.firstToken, Reset: true}
	want = map[string]PlayerStats{pair.firstID: {}, pair.secondID: {}}
	if stats := mustStep(t, s, 1, reset)[0].PlayerStats; !reflect.DeepEqual(stats, want) {
		t.Errorf("stats after a reset = %+v, want %+v", stats, want)
	}
}
