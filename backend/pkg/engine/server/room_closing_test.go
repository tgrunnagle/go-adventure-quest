package server

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
)

// leaveAll makes everybody leave a room.
func leaveAll(room *GameRoom) {
	room.LockObject.Lock()
	ids := slices.Collect(maps.Keys(room.Players))
	room.LockObject.Unlock()
	for _, id := range ids {
		room.RemovePlayer(id)
	}
}

// A closed room neither changes nor lets anybody in.
func TestRoom_Closed_IgnoresEverything(t *testing.T) {
	t.Parallel()
	room, clock := newManualClockRoom(t, nil)
	room.setGameMaster("ann")
	pressKey(t, room, "ann", "D")
	tickRoom(room, clock)
	x := storedFloat(t, room, "ann", constants.StateX)
	tickRoom(room, clock)
	if storedFloat(t, room, "ann", constants.StateX) == x {
		t.Fatal("ann does not walk before the room is closed")
	}
	if !room.world.close(nil) || room.world.close(nil) {
		t.Fatal("the room was not closed once")
	}

	x = storedFloat(t, room, "ann", constants.StateX)
	tickRoom(room, clock)
	room.reset(nil)
	if got := storedFloat(t, room, "ann", constants.StateX); got != x {
		t.Errorf("ann is at %v, want still at %v", got, x)
	}
	if err := room.AddPlayer("cat", &ConnectedPlayer{ID: "cat", Name: "cat"}); !errors.Is(err, errRoomClosed) {
		t.Errorf("a join got %v, want %v", err, errRoomClosed)
	}
	room.RemovePlayer("ben")
	if room.setSpectator("ann", true) || room.GetPlayerCount() != 2 {
		t.Error("a player left, joined or switched its role")
	}
	if changed, err := room.rename("ann", "other"); changed || !errors.Is(err, errRoomClosed) || room.RoomName() != "room" {
		t.Errorf("a rename got %v, %v, and the name is %q", changed, err, room.RoomName())
	}
	if _, err := room.claimConnection("ann", "ann"); !errors.Is(err, errPlayerNotFound) {
		t.Errorf("a rejoin got %v, want %v", err, errPlayerNotFound)
	}
}

// A room that somebody has come to since the mark stays open.
func TestRoom_Close_NotAfterAnArrival(t *testing.T) {
	t.Parallel()
	room, _ := newManualClockRoom(t, nil)
	mark := &worldMark{arrivals: room.world.arrivalCount()}
	addPlayer(t, room, "cat")
	if room.world.close(mark) {
		t.Fatal("the room was closed on somebody who had just joined")
	}
	if !room.world.close(&worldMark{arrivals: room.world.arrivalCount()}) {
		t.Fatal("the room was not closed though nobody had come")
	}
}

// Whoever is let in while the cleanup looks at the room is in a room that stays. Without a database everybody
// else finds no room.
func TestCleanup_WhileSomebodyJoins(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	let, refused := 0, 0
	const rounds = 300
	for round := range rounds {
		created, room := st.create(freePlayRequest)
		leaveAll(room)
		var answer *httptest.ResponseRecorder
		runConcurrently(2, func(i int) {
			if i == 0 {
				answer = st.joinAs(created, "second", false)
			} else {
				// A little later in each round, by less than a sleep can be
				for began := time.Now(); time.Since(began) < time.Duration(round)*time.Millisecond/rounds; {
					continue
				}
				st.server.removeInactiveRooms()
			}
		})
		if answer.Code == http.StatusNotFound {
			refused++
			if _, exists := st.server.GetRoom(room.ID); exists {
				t.Fatal("a join found no room, but it is there")
			}
			continue
		}
		joined := decodeJoin(t, answer)
		if _, inRoom := mustRoom(t, st.server, room.ID).GetPlayer(joined.PlayerID); !inRoom {
			t.Fatal("a player was let in, and is not in the room")
		}
		let++
		st.server.roomManager.RemoveGameRoom(room.ID)
	}
	st.server.serverLock.Lock()
	defer st.server.serverLock.Unlock()
	if left := len(st.server.lastActivity); left > let {
		t.Errorf("the server remembers the activity of %d rooms, of which it removed all but %d", left, let)
	}
	if let == 0 || refused == 0 {
		t.Errorf("%d joins came first and %d after the cleanup, which shows too little", let, refused)
	}
}
