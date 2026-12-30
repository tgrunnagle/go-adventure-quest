package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// doRaw sends a request with a raw body to the server of a siemTest, and returns the status and
// the error of the answer.
func (st *siemTest) doRaw(method, path, token string, body []byte) (int, string) {
	st.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("X-Player-Token", token)
	}
	rr := httptest.NewRecorder()
	st.http.Config.Handler.ServeHTTP(rr, req)
	var response struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		st.t.Fatalf("%s %s: status %d, body %s", method, path, rr.Code, rr.Body.String())
	}
	if response.Success != (rr.Code == http.StatusOK) {
		st.t.Errorf("%s %s: status %d with success %v", method, path, rr.Code, response.Success)
	}
	return rr.Code, response.Error
}

// deniedEvent is the SIEM event of a denied access to a room.
func deniedEvent(operation deniedOperation, reason deniedReason, room *GameRoom) siemEvent {
	return siemEvent{"adventure_quest.access.denied", map[string]any{"operation": string(operation), "reason": string(reason), "room.id": room.ID}}
}

// A room name is required, not only spaces, and has at most 64 characters, on a change of settings
// and on a create.
// A refused one changes or creates nothing.
func TestRoomName_Validation(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	longest := strings.Repeat("é", MaxRoomNameLength)
	tooLong := strings.Repeat("a", MaxRoomNameLength+1)

	for _, tt := range []struct {
		name     string
		roomName *string
		status   int
		err      string
		// want is the room's name after the request
		want string
	}{
		{"empty", new(""), 400, "RoomName is required", "room"},
		{"only spaces", new("   "), 400, "RoomName is required", "room"},
		{"65 characters", &tooLong, 400, "RoomName must have at most 64 characters", "room"},
		{"64 characters", &longest, 200, "", longest},
		{"left out", nil, 200, "", longest},
	} {
		t.Run("settings, "+tt.name, func(t *testing.T) {
			body := map[string]any{}
			if tt.roomName != nil {
				body["roomName"] = *tt.roomName
			}
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			status, message := st.doRaw(http.MethodPut, "/api/rooms/"+room.ID+"/settings", created.PlayerToken, encoded)
			if status != tt.status || message != tt.err {
				t.Errorf("status %d with error %q, want %d with %q", status, message, tt.status, tt.err)
			}
			if got := room.RoomName(); got != tt.want {
				t.Errorf("the room is named %q, want %q", got, tt.want)
			}
		})
	}

	for _, tt := range []struct {
		name     string
		roomName string
		status   int
		err      string
	}{
		{"empty", "", 400, "PlayerName and RoomName are required"},
		{"only spaces", "   ", 400, "RoomName is required"},
		{"65 characters", tooLong, 400, "RoomName must have at most 64 characters"},
		{"64 characters", longest, 200, ""},
	} {
		t.Run("create, "+tt.name, func(t *testing.T) {
			rooms := len(st.server.roomManager.GetGameRoomIDs())
			req := freePlayRequest
			req.RoomName = tt.roomName
			rr := doJSON(t, st.server.HandleCreateGame, http.MethodPost, "/api/createGame", req, nil)
			var response CreateGameHTTPResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if rr.Code != tt.status || response.Error != tt.err {
				t.Errorf("status %d with error %q, want %d with %q", rr.Code, response.Error, tt.status, tt.err)
			}
			wantRooms := rooms
			if tt.status == http.StatusOK {
				wantRooms++
				defer st.server.roomManager.RemoveGameRoom(response.RoomID)
				if response.RoomName != tt.roomName {
					t.Errorf("the response names the room %q, want %q", response.RoomName, tt.roomName)
				}
			}
			if got := len(st.server.roomManager.GetGameRoomIDs()); got != wantRooms {
				t.Errorf("%d rooms, want %d", got, wantRooms)
			}
		})
	}
}

// no e2e for the refusals because a page sends none of these requests; game-master.spec.js renames
// a room.
func TestHandleChangeSettings(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	second := joinRoom(t, st.server, created, "second", false)
	trainingCreated, trainingRoom := st.create(CreateGameHTTPRequest{PlayerName: "trainer", RoomName: "training", MapType: "vale", TrainingMode: true})
	trainingSecond := joinRoom(t, st.server, trainingCreated, "second", false)
	spectator := joinRoom(t, st.server, trainingCreated, "spectator", true)
	st.take()

	const valid, invalid = `{"roomName": "renamed"}`, `{"roomName": " "}`
	tooLarge := `{"roomName": "` + strings.Repeat("a", maxSettingsBodyBytes) + `"}`
	path := func(roomID string) string { return "/api/rooms/" + roomID + "/settings" }

	const missing = "Player token is required (provide via X-Player-Token header or Authorization: Bearer header)"
	for _, tt := range []struct {
		name   string
		method string // PUT if empty
		path   string
		token  string
		body   string
		status int
		err    string
		want   []siemEvent
	}{
		{name: "another player", path: path(room.ID), token: second.PlayerToken, body: valid, status: 403, err: notGameMasterMessage, want: []siemEvent{deniedEvent(deniedChangeSettings, deniedNotGameMaster, room)}},
		{name: "another player with an invalid body", path: path(room.ID), token: second.PlayerToken, body: invalid, status: 403, err: notGameMasterMessage, want: []siemEvent{deniedEvent(deniedChangeSettings, deniedNotGameMaster, room)}},
		{name: "a spectator of a training room", path: path(trainingRoom.ID), token: spectator.PlayerToken, body: valid, status: 403, err: notGameMasterMessage, want: []siemEvent{deniedEvent(deniedChangeSettings, deniedNotGameMaster, trainingRoom)}},
		{name: "no token", path: path(room.ID), body: valid, status: 401, err: missing, want: []siemEvent{deniedEvent(deniedChangeSettings, deniedMissingToken, room)}},
		{name: "a token of nobody in the room", path: path(room.ID), token: "wrong", body: valid, status: 403, err: "Player token is not authorized for this room", want: []siemEvent{deniedEvent(deniedChangeSettings, deniedInvalidToken, room)}},
		{name: "another player of a training room", path: path(trainingRoom.ID), token: trainingSecond.PlayerToken, body: valid, status: 403, err: notGameMasterMessage, want: []siemEvent{deniedEvent(deniedChangeSettings, deniedNotGameMaster, trainingRoom)}},
		{name: "the game master of a training room", path: path(trainingRoom.ID), token: trainingCreated.PlayerToken, body: valid, status: 409, err: "A training room has no settings"},
		{name: "a body over 1 MiB", path: path(room.ID), token: created.PlayerToken, body: tooLarge, status: 400, err: "Invalid request format"},
		{name: "no JSON", path: path(room.ID), token: created.PlayerToken, body: "a name", status: 400, err: "Invalid request format"},
		{name: "an unknown room", path: path("no-such-room"), token: created.PlayerToken, body: valid, status: 404, err: "Room not found"},
		{name: "another method", method: http.MethodPost, path: path(room.ID), token: created.PlayerToken, body: valid, status: 405, err: "Method not allowed"},
		{name: "a room ID with a slash", path: path("a/b"), token: created.PlayerToken, body: valid, status: 400, err: "Invalid URL format. Expected: /api/rooms/{roomId}/settings"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			method := tt.method
			if method == "" {
				method = http.MethodPut
			}
			status, message := st.doRaw(method, tt.path, tt.token, []byte(tt.body))
			if status != tt.status || message != tt.err {
				t.Errorf("status %d with error %q, want %d with %q", status, message, tt.status, tt.err)
			}
			st.assertEvents(t, tt.want...)
			if got := room.RoomName(); got != "room" {
				t.Errorf("the room is named %q, want it unchanged", got)
			}
			if got := trainingRoom.RoomName(); got != "training" {
				t.Errorf("the training room is named %q, want it unchanged", got)
			}
		})
	}

	t.Run("a preflight", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, path(room.ID), nil)
		rr := httptest.NewRecorder()
		st.http.Config.Handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || rr.Header().Get("Access-Control-Allow-Methods") != "PUT, OPTIONS" {
			t.Errorf("status %d with Access-Control-Allow-Methods %q, want 200 and PUT, OPTIONS", rr.Code, rr.Header().Get("Access-Control-Allow-Methods"))
		}
	})

	t.Run("the game master", func(t *testing.T) {
		if status, message := st.doRaw(http.MethodPut, path(room.ID), created.PlayerToken, []byte(valid)); status != 200 || message != "" {
			t.Fatalf("status %d with error %q, want 200", status, message)
		}
		st.assertEvents(t)
		if got := room.RoomName(); got != "renamed" {
			t.Errorf("the room is named %q, want %q", got, "renamed")
		}
	})
}

// drain empties a queue and returns how many items it had.
func drain[T any](queue chan T) int {
	for n := 0; ; n++ {
		select {
		case <-queue:
		default:
			return n
		}
	}
}

// A rename queues one full update, and a request that changes nothing queues none.
func TestHandleChangeSettings_Update(t *testing.T) {
	t.Parallel()
	room, _ := newManualClockRoom(t, nil, withWallClock(newWallClock().Now))
	room.setGameMaster("ann")
	s := newQuietServer()
	s.roomManager.AddGameRoom(room)
	for _, tt := range []struct {
		name string
		body map[string]any
		want int
	}{
		{"the name it has", map[string]any{"roomName": room.RoomName()}, 0},
		{"no name", map[string]any{}, 0},
		{"another name", map[string]any{"roomName": "renamed"}, 1},
	} {
		rr := doJSON(t, s.HandleChangeSettings, http.MethodPut, "/api/rooms/"+room.ID+"/settings", tt.body, map[string]string{"X-Player-Token": "ann-token"})
		if rr.Code != http.StatusOK {
			t.Fatalf("%s: status %d, body %s", tt.name, rr.Code, rr.Body.String())
		}
		if got := drain(s.gameStateUpdateQueue); got != tt.want {
			t.Errorf("%s: %d updates queued, want %d", tt.name, got, tt.want)
		}
	}
}

// The role can pass between the check of the request and the change.
func TestRename_NotGameMaster_Refused(t *testing.T) {
	t.Parallel()
	room, _ := newManualClockRoom(t, nil)
	room.setGameMaster("ann")
	before := room.RoomName()
	if changed, err := room.rename("ben", "renamed"); changed || !errors.Is(err, errNotGameMaster) {
		t.Errorf("changed = %v with error %v, want %v", changed, err, errNotGameMaster)
	}
	if got := room.RoomName(); got != before {
		t.Errorf("the room is named %q, want %q", got, before)
	}
}

func TestFullUpdate_Settings(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		training *TrainingOptions
		opts     []RoomOption
		// want is the JSON of settings in a full update, "" for none
		want string
	}{
		"a live room":     {want: `{"roomName":"room"}`},
		"a training room": {training: &TrainingOptions{Enabled: true}},
		"a stepped room":  {training: &TrainingOptions{Enabled: true}, opts: []RoomOption{AsStepped()}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "room-id", "room", "PASSWORD", "ABCD", quest.MapVale, nil, tt.training, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(fullUpdate(room))
			if err != nil {
				t.Fatal(err)
			}
			var sent map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &sent); err != nil {
				t.Fatal(err)
			}
			if got := string(sent["settings"]); got != tt.want {
				t.Errorf("the full update has settings %s, want %s", got, tt.want)
			}
		})
	}

	t.Run("an update that is not full", func(t *testing.T) {
		t.Parallel()
		room, clock := newManualClockRoom(t, nil)
		pressKey(t, room, "ann", "D")
		if update := tickUpdate(t, room, clock); update.FullUpdate || update.Settings != nil {
			t.Errorf("a tick's update has full = %v and settings %+v, want neither", update.FullUpdate, update.Settings)
		}
	})
}

// Renames through the HTTP handler race rejoins through the WebSocket handler, HTTP joins, ticks and
// full updates. Run under the race detector (task be:test:race).
func TestChangeSettings_Concurrent(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(CreateGameHTTPRequest{PlayerName: "first", RoomName: "room", MapType: "vale"})
	second := joinRoom(t, st.server, created, "second", false)
	secondPlayer := &ConnectedPlayer{ID: second.PlayerID, Token: second.PlayerToken}
	path := "/api/rooms/" + room.ID + "/settings"
	names := []string{"first", "second", "third"}
	known := append(slices.Clone(names), "room")
	// The workers report failures with t.Errorf and go on, as t.Fatalf would end only the worker
	rename := func(name string) (int, error) {
		body, err := json.Marshal(map[string]any{"roomName": name})
		if err != nil {
			return 0, err
		}
		return serveStatus(st, http.MethodPut, path, created.PlayerToken, body)
	}

	runConcurrently(4, func(i int) {
		for j := range 20 {
			switch i {
			case 0:
				if status, err := rename(names[j%len(names)]); err != nil || status != http.StatusOK {
					t.Errorf("rename: status %d, error %v", status, err)
				}
			case 1:
				// A rejoin through the WebSocket handler
				if name, err := rejoinRoomName(st.http.URL, room, secondPlayer); err != nil {
					t.Errorf("rejoin: %v", err)
				} else if !slices.Contains(known, name) {
					t.Errorf("a rejoin names the room %q", name)
				}
			case 2:
				// A join through the HTTP handler
				body, err := json.Marshal(JoinGameHTTPRequest{
					PlayerName: fmt.Sprintf("joined-%d", j), RoomCode: created.RoomCode, RoomPassword: created.RoomPassword,
				})
				if err != nil {
					t.Errorf("join: %v", err)
					continue
				}
				if status, err := serveStatus(st, http.MethodPost, "/api/joinGame", "", body); err != nil || (status != http.StatusOK && status != http.StatusConflict) {
					t.Errorf("join: status %d, error %v", status, err)
				}
			case 3:
				if settings := fullUpdate(room).Settings; settings == nil || !slices.Contains(known, settings.RoomName) {
					t.Errorf("a full update has the settings %+v, want a known name", settings)
				}
			}
		}
	})

	if status, err := rename("final"); err != nil || status != http.StatusOK {
		t.Fatalf("the last rename: status %d, error %v, want 200", status, err)
	}
	if name, err := rejoinRoomName(st.http.URL, room, secondPlayer); err != nil || name != "final" {
		t.Errorf("a rejoin after the rename names the room %q with error %v, want %q", name, err, "final")
	}
	if name := fullUpdate(room).Settings.RoomName; name != "final" {
		t.Errorf("a full update after the rename names the room %q, want %q", name, "final")
	}
}

// serveStatus sends a request with a raw body to the server of a siemTest and returns the status of
// the answer. It reports failures as errors rather than through t, so that a worker goroutine may
// call it.
func serveStatus(st *siemTest, method, path, token string, body []byte) (int, error) {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if token != "" {
		req.Header.Set("X-Player-Token", token)
	}
	rr := httptest.NewRecorder()
	st.http.Config.Handler.ServeHTTP(rr, req)
	var response struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		return rr.Code, fmt.Errorf("%s %s: status %d, body %s: %w", method, path, rr.Code, rr.Body.String(), err)
	}
	return rr.Code, nil
}

// rejoinRoomName opens a connection to the server at url, rejoins room as player on it once, and
// returns the room's name in the reply, or the server's error when it refuses the rejoin. It reports failures as errors rather than through t, so
// that a worker goroutine may call it.
func rejoinRoomName(url string, room *GameRoom, player *ConnectedPlayer) (string, error) {
	ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(url, "http")+"/ws", nil)
	if err != nil {
		return "", fmt.Errorf("dial: %w", err)
	}
	_ = resp.Body.Close()
	defer func() { _ = ws.Close() }()
	payload, err := json.Marshal(types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: player.Token}) //nolint:gosec // G117: the message carries the tokens
	if err != nil {
		return "", err
	}
	if err := ws.WriteJSON(types.Message{Type: "RejoinGame", Payload: payload}); err != nil {
		return "", fmt.Errorf("send RejoinGame: %w", err)
	}
	if err := ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return "", err
	}
	for {
		var msg types.Message
		if err := ws.ReadJSON(&msg); err != nil {
			return "", fmt.Errorf("waiting for RejoinGameResponse: %w", err)
		}
		if msg.Type == "RejoinGameResponse" {
			var response types.RejoinGameResponse
			if err := json.Unmarshal(msg.Payload, &response); err != nil {
				return "", fmt.Errorf("RejoinGameResponse: %w", err)
			}
			if !response.Success {
				return "", fmt.Errorf("the rejoin was refused: %s", response.Error)
			}
			return response.RoomName, nil
		}
	}
}

func TestPeers_ChangeSettings(t *testing.T) {
	t.Parallel()
	pods := startPeers(t, 2)
	owner, other := pods[0], pods[1]
	room, player := owner.addRoom(t)
	const body = `{"roomName": "renamed"}`

	wrong := peerRequest{method: http.MethodPut, path: "/api/rooms/" + room.ID + "/settings", body: body, header: map[string]string{"X-Player-Token": "wrong"}}
	wrong.do(t, other.url).checkError(t, http.StatusForbidden, "Player token is not authorized for this room")

	request := peerRequest{method: http.MethodPut, path: "/api/rooms/" + room.ID + "/settings", body: body, header: map[string]string{"X-Player-Token": player.Token}}
	got := request.do(t, other.url)
	if got.status != http.StatusOK || got.body["success"] != true {
		t.Fatalf("got %d %v, want the change accepted", got.status, got.body)
	}
	got.checkCORS(t)
	if got := room.RoomName(); got != "renamed" {
		t.Errorf("the room on its owner is named %q, want %q", got, "renamed")
	}
}
