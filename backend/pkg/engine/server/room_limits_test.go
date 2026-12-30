package server

import (
	"encoding/json"
	"fmt"
	"go-ws-server/pkg/quest"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// fillRoom joins players, and in a training room spectators too, through the API until the room is full, and
// returns them.
func fillRoom(t *testing.T, s *Server, created CreateGameHTTPResponse) []JoinGameHTTPResponse {
	t.Helper()
	room := mustRoom(t, s, created.RoomID)
	var joined []JoinGameHTTPResponse
	for i := room.GetNumberOfConnectedPlayers(); i < MaxRoomPlayers; i++ {
		joined = append(joined, joinRoom(t, s, created, fmt.Sprintf("player-%d", i), room.IsTrainingMode() && i%4 == 0))
	}
	return joined
}

// assertRefused checks the status and the error of a response that refuses a request.
func assertRefused(t *testing.T, rr *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	var response struct {
		Success *bool  `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("decoding the response: %v", err)
	}
	if rr.Code != status || response.Success == nil || *response.Success || response.Error != message {
		t.Errorf("status %d, body %s, want status %d, success false and error %q", rr.Code, rr.Body.String(), status, message)
	}
}

func TestHandleJoinGame_RoomFull(t *testing.T) {
	t.Parallel()
	for _, isTraining := range []bool{false, true} {
		t.Run(fmt.Sprintf("training room: %v", isTraining), func(t *testing.T) {
			t.Parallel()
			st := newSIEMTest(t)
			req := freePlayRequest
			req.TrainingMode = isTraining
			created, room := st.create(req)
			joined := fillRoom(t, st.server, created)
			st.take()

			join := func(password string, spectator bool) *httptest.ResponseRecorder {
				return doJSON(t, st.server.HandleJoinGame, http.MethodPost, "/api/joinGame", JoinGameHTTPRequest{
					PlayerName: "late", RoomCode: created.RoomCode, RoomPassword: password, IsSpectator: spectator,
				}, nil)
			}
			// Who and what is in the room, by ID
			contents := func() map[string][]string {
				ids := map[string][]string{}
				for _, object := range room.ObjectManager.GetAllObjects() {
					ids["objects"] = append(ids["objects"], object.GetID())
				}
				for id := range room.Stats() {
					ids["stats"] = append(ids["stats"], id)
				}
				room.LockObject.Lock()
				defer room.LockObject.Unlock()
				for id := range room.Players {
					ids["players"] = append(ids["players"], id)
				}
				for _, list := range ids {
					slices.Sort(list)
				}
				return ids
			}
			before := contents()

			assertRefused(t, join(created.RoomPassword, false), http.StatusConflict, "Room is full")
			if isTraining {
				assertRefused(t, join(created.RoomPassword, true), http.StatusConflict, "Room is full")
			}
			st.assertEvents(t)
			if after := contents(); !reflect.DeepEqual(after, before) {
				t.Errorf("the refused joins changed the room from %v to %v", before, after)
			}

			assertRefused(t, join("wrong", false), http.StatusForbidden, "invalid room password")
			st.assertEvents(t, siemEvent{"adventure_quest.access.denied", map[string]any{
				"operation": "join", "reason": "wrong_password", "room.id": room.ID,
			}})

			member := &ConnectedPlayer{ID: joined[0].PlayerID, Token: joined[0].PlayerToken}
			client := st.connect(room, member.ID, member.Token)
			if response := client.rejoin(room, member); !response.Success {
				t.Errorf("rejoin to the full room: %+v, want success", response)
			}

			client.exit()
			joinRoom(t, st.server, created, "next", false)
			assertRefused(t, join(created.RoomPassword, false), http.StatusConflict, "Room is full")
		})
	}
}

func TestHandleJoinGame_RoomFull_Concurrent(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)

	var succeeded, refused atomic.Int32
	runConcurrently(40, func(i int) {
		rr := doJSON(t, st.server.HandleJoinGame, http.MethodPost, "/api/joinGame", JoinGameHTTPRequest{
			PlayerName: fmt.Sprintf("player-%d", i), RoomCode: created.RoomCode, RoomPassword: created.RoomPassword,
		}, nil)
		switch rr.Code {
		case http.StatusOK:
			succeeded.Add(1)
		case http.StatusConflict:
			refused.Add(1)
		}
	})
	if succeeded.Load() != 15 || refused.Load() != 25 {
		t.Errorf("%d joins succeeded and %d were refused, want 15 and 25", succeeded.Load(), refused.Load())
	}
	if got := room.GetNumberOfConnectedPlayers(); got != 16 {
		t.Errorf("the room holds %d, want 16", got)
	}
}

func TestHandleAddBot_RoomFull(t *testing.T) {
	var spawns atomic.Int32
	botService := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		spawns.Add(1)
		writeJSON(w, botServiceSpawnResponse{Success: true, BotID: "bot"})
	}))
	defer botService.Close()
	t.Setenv("BOT_SERVICE_URL", botService.URL)

	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	joined := fillRoom(t, st.server, created)
	addBot := func() *httptest.ResponseRecorder {
		return doJSON(t, st.server.HandleAddBot, http.MethodPost, "/api/rooms/"+room.ID+"/bots",
			AddBotRequest{BotType: "neural_network"}, map[string]string{"X-Player-Token": created.PlayerToken})
	}

	assertRefused(t, addBot(), http.StatusConflict, "Room is full")
	if got := spawns.Load(); got != 0 {
		t.Errorf("the bot service got %d requests for a full room, want none", got)
	}

	room.RemovePlayer(joined[0].PlayerID)
	if rr := addBot(); rr.Code != http.StatusOK || spawns.Load() != 1 {
		t.Errorf("after one left: status %d and %d requests to the bot service, want 200 and 1", rr.Code, spawns.Load())
	}
}

// AddGameRoom adds a room whatever the limits, and starts no tick loop.
func (s *RoomManager) AddGameRoom(room *GameRoom) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	s.addLocked(room)
}

const serverFullError = "The server is full, try again later"

// removeRooms removes the rooms of the server, with their tick loops, when the test ends.
func removeRooms(t *testing.T, s *Server) {
	t.Helper()
	t.Cleanup(func() {
		for _, id := range s.roomManager.GetGameRoomIDs() {
			s.roomManager.RemoveGameRoom(id)
		}
	})
}

func TestHandleCreateGame_ServerFull(t *testing.T) {
	t.Parallel()

	t.Run("training step API off", func(t *testing.T) {
		t.Parallel()
		st := newSIEMTest(t, WithTrainingStepAPI(false))
		removeRooms(t, st.server)
		create := func() *httptest.ResponseRecorder {
			return doJSON(t, st.server.HandleCreateGame, http.MethodPost, "/api/createGame", freePlayRequest, nil)
		}
		for range 50 {
			st.create(freePlayRequest)
		}

		assertRefused(t, create(), http.StatusServiceUnavailable, serverFullError)
		st.assertEvents(t)
		roomIDs := st.server.roomManager.GetGameRoomIDs()
		if len(roomIDs) != 50 {
			t.Errorf("%d rooms after the refused create, want 50", len(roomIDs))
		}

		st.server.serverLock.Lock()
		st.server.lastActivity[roomIDs[0]] = time.Now().Add(-ROOM_INACTIVE_TIMEOUT - time.Minute)
		st.server.serverLock.Unlock()
		st.server.cleanupInactiveRooms()
		if rr := create(); rr.Code != http.StatusOK {
			t.Errorf("create after the cleanup removed a room: status %d, body %s, want 200", rr.Code, rr.Body.String())
		}
		assertRefused(t, create(), http.StatusServiceUnavailable, serverFullError)
	})

	t.Run("training step API on", func(t *testing.T) {
		t.Parallel()
		s := newSteppedServer(t)
		removeRooms(t, s)
		for i := range 51 {
			if rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", freePlayRequest, nil); rr.Code != http.StatusOK {
				t.Fatalf("room %d: status %d, body %s, want 200", i+1, rr.Code, rr.Body.String())
			}
		}
	})
}

func TestHandleCreateGame_ServerFull_Concurrent(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{})
	removeRooms(t, s)

	var succeeded, refused atomic.Int32
	runConcurrently(80, func(int) {
		rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", freePlayRequest, nil)
		switch rr.Code {
		case http.StatusOK:
			succeeded.Add(1)
		case http.StatusServiceUnavailable:
			refused.Add(1)
		}
	})
	if succeeded.Load() != 50 || refused.Load() != 30 {
		t.Errorf("%d creates succeeded and %d were refused, want 50 and 30", succeeded.Load(), refused.Load())
	}
	if got := len(s.roomManager.GetGameRoomIDs()); got != 50 {
		t.Errorf("%d rooms exist, want 50", got)
	}
}

func TestHandleCreateGame_AcceleratedRoom(t *testing.T) {
	t.Parallel()
	const (
		disabled   = "a tickMultiplier above 1 is disabled on this server; start it with TRAINING_STEP_API_ENABLED=true to enable it"
		outOfRange = "tickMultiplier must be between 1.0 and 20.0"
	)
	tests := []struct {
		name           string
		training       bool
		tickMultiplier float64
		// The error with the training step API off and on, empty for a success
		errorOff, errorOn string
	}{
		{"no multiplier", true, 0, "", ""},
		{"multiplier 1", true, 1, "", ""},
		{"multiplier 1.5", true, 1.5, disabled, ""},
		{"multiplier 10", true, 10, disabled, ""},
		{"multiplier 21", true, 21, outOfRange, outOfRange},
		{"multiplier 10 without training mode", false, 10, "", ""},
	}
	for _, tt := range tests {
		for enabled, wantError := range map[bool]string{false: tt.errorOff, true: tt.errorOn} {
			t.Run(fmt.Sprintf("%s, training step API %v", tt.name, enabled), func(t *testing.T) {
				t.Parallel()
				s := NewServer(quest.Quest{}, WithTrainingStepAPI(enabled))
				removeRooms(t, s)
				rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
					PlayerName: "p", RoomName: "r", MapType: "vale", TrainingMode: tt.training, TickMultiplier: tt.tickMultiplier,
				}, nil)
				if wantError != "" {
					assertRefused(t, rr, http.StatusBadRequest, wantError)
				} else if rr.Code != http.StatusOK {
					t.Errorf("status %d, body %s, want 200", rr.Code, rr.Body.String())
				}
			})
		}
	}
}
