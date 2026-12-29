package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"go-ws-server/pkg/engine/constants"
)

func TestHandleJoinGame_WrongPassword_Forbidden(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)

	rr := doJSON(t, st.server.HandleJoinGame, http.MethodPost, "/api/joinGame", JoinGameHTTPRequest{
		PlayerName: "second", RoomCode: created.RoomCode, RoomPassword: "wrong",
	}, nil)
	assertRefused(t, rr, http.StatusForbidden, "invalid room password")
	var response JoinGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || !reflect.DeepEqual(response, JoinGameHTTPResponse{Error: "invalid room password"}) {
		t.Errorf("response %+v (%v), want only the error", response, err)
	}
	if got := room.GetNumberOfConnectedPlayers(); got != 1 {
		t.Errorf("the room holds %d, want only its creator", got)
	}
}

func TestHandleResetGame_WrongPassword_Forbidden(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	// The hero walks, and the reset puts it back
	x := func() float64 { return storedFloat(t, room, created.PlayerID, constants.StateX) }
	start := x()
	pressKey(t, room, created.PlayerID, "D")
	waitUntil(t, "the hero walks", func() bool { return x() > start+1 })

	reset := func(password string) (int, string) {
		return st.do(siemRequest{http.MethodPost, "/api/rooms/" + room.ID + "/reset", map[string]string{"X-Player-Token": created.PlayerToken}, ResetGameHTTPRequest{RoomPassword: password}})
	}
	if status, message := reset("wrong"); status != http.StatusForbidden || message != "Invalid room password" || x() <= start {
		t.Errorf("reset with a wrong password: status %d, error %q and the hero at %v, want 403, %q and it right of %v", status, message, x(), "Invalid room password", start)
	}
	if status, _ := reset(created.RoomPassword); status != http.StatusOK || x() != start {
		t.Errorf("reset with the right password: status %d and the hero at %v, want 200 and %v", status, x(), start)
	}
}
