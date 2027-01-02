package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// A server lists the maps of its game, and its rooms play that game.
func TestNewServer_AnotherGame_IsPlayed(t *testing.T) {
	t.Parallel()
	s := NewServer(toyGame{})
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)

	rr := doJSON(t, s.HandleGetMaps, http.MethodGet, "/api/maps", nil, nil)
	var maps GetMapsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &maps); err != nil {
		t.Fatal(err)
	}
	if len(maps.Maps) != 1 || maps.Maps[0].Type != string(toyMap) || maps.Maps[0].Game != "toy" {
		t.Errorf("the maps are %+v, want the one of the toy", maps.Maps)
	}

	created := createFreeRoom(t, s, string(toyMap))
	room := mustRoom(t, s, created.RoomID)
	player, _ := room.GetPlayer(created.PlayerID)
	if got := roomObject(t, room, created.PlayerID).GetObjectType(); got != "walker" {
		t.Errorf("the player is a %s, want a walker", got)
	}
	if reply := connectPlayer(t, httpServer.URL, room, player).rejoin(room, player); reply.Game != "toy" || reply.MapSizeX != 80 || reply.MapSizeY != 60 {
		t.Errorf("the rejoin says %q, %dx%d, want the toy, 80x60", reply.Game, reply.MapSizeX, reply.MapSizeY)
	}

	rr = doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame",
		CreateGameHTTPRequest{PlayerName: "player", RoomName: "room", MapType: "vale"}, nil)
	if body := rr.Body.String(); rr.Code != http.StatusBadRequest || !strings.Contains(body, string(toyMap)) {
		t.Errorf("a map of another game: %d %s, want 400 with the map of the toy", rr.Code, body)
	}
}

// Every message with an input takes the seen time of it to the rules, and one without it none.
func TestHandleConnection_Inputs_CarrySeenTime(t *testing.T) {
	t.Parallel()
	game := toyGame{actions: make(chan types.Action, 1)}
	s := NewServer(game)
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	created := createFreeRoom(t, s, string(toyMap))
	room := mustRoom(t, s, created.RoomID)
	player, _ := room.GetPlayer(created.PlayerID)
	client := connectPlayer(t, httpServer.URL, room, player)
	for i, tt := range []struct {
		message    string
		payload    map[string]any
		wantAction string
	}{
		{"Key", map[string]any{"key": "W", "isDown": true}, "key"},
		{"Click", map[string]any{"x": 1, "y": 2, "isDown": true}, "click"},
		{"ClientState", map[string]any{"dir": 1}, "direction"},
		{"Action", map[string]any{"type": "guard", "isDown": true}, "guard"},
	} {
		client.send(tt.message, tt.payload)
		if got := <-game.actions; got.Type != tt.wantAction || got.SeenMs != nil {
			t.Errorf("%s without a seen time gives %+v, want a %s without one", tt.message, got, tt.wantAction)
		}
		want := 1234.5 + float64(i)
		tt.payload["seenMs"] = want
		client.send(tt.message, tt.payload)
		if got := <-game.actions; got.Type != tt.wantAction || got.SeenMs == nil || *got.SeenMs != want {
			t.Errorf("%s gives %+v, want a %s with the seen time %v", tt.message, got, tt.wantAction, want)
		}
	}
}

// AC1.1: the maps are those of the quest only, the Vale first, on which a world begins unless its create names another.
func TestHandleGetMaps_Quest_ValeFirst(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{})
	rr := doJSON(t, s.HandleGetMaps, http.MethodGet, "/api/maps", nil, nil)
	var response GetMapsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, m := range response.Maps {
		types = append(types, m.Type)
		if m.Game != "quest" {
			t.Errorf("map %q is of the game %q, want quest", m.Type, m.Game)
		}
	}
	if want := []string{"vale", "arena", "ruins", "moor", "crypt", "parish"}; !slices.Equal(types, want) {
		t.Errorf("the maps are %v, want %v", types, want)
	}
}

// AC1.1: a create on a map that the server no longer has is refused, and names those that it has.
func TestHandleCreateGame_UnknownMap_RefusedWithValidMaps(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{})
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame",
		CreateGameHTTPRequest{PlayerName: "player", RoomName: "room", MapType: "default"}, nil)
	assertRefused(t, rr, http.StatusBadRequest, "invalid mapType 'default', valid types are: [vale arena ruins moor crypt parish]")
	if ids := s.roomManager.GetGameRoomIDs(); len(ids) != 0 {
		t.Errorf("rooms %v after a refused create, want none", ids)
	}
}

// AC1.2 of #27: the quest has no bot players, so a room of it refuses to list or add bots with a message
// that says so, and the Bot Service is not asked.
func TestHandleAddBot_NoBotPlayers(t *testing.T) {
	fake := startFakeBotService(t, func(*http.Request) (int, string) { return http.StatusOK, "[]" })
	s := NewServer(quest.Quest{})
	created := createFreeRoom(t, s, string(quest.MapVale))
	path := "/api/rooms/" + created.RoomID + "/bots"
	headers := map[string]string{"X-Player-Token": created.PlayerToken}
	for name, rr := range map[string]*httptest.ResponseRecorder{
		"list":              doJSON(t, s.HandleListBots, http.MethodGet, path, nil, headers),
		"add by difficulty": doJSON(t, s.HandleAddBot, http.MethodPost, path, map[string]string{"difficulty": "medium"}, headers),
		"add a model":       doJSON(t, s.HandleAddBot, http.MethodPost, path, map[string]string{"botType": "neural_network", "modelId": "model"}, headers),
	} {
		t.Run(name, func(t *testing.T) {
			assertRefused(t, rr, http.StatusConflict, "This game has no bot players")
		})
	}
	for _, request := range fake.take() {
		if strings.HasPrefix(request.URL.Path, "/bots") {
			t.Errorf("the Bot Service got %s %s, want no request about bots", request.Method, request.URL.Path)
		}
	}
}

func createFreeRoom(t *testing.T, s *Server, mapType string) CreateGameHTTPResponse {
	t.Helper()
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame",
		CreateGameHTTPRequest{PlayerName: "player", RoomName: "room", MapType: mapType}, nil)
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
		t.Fatalf("create a room on %s: %d %s", mapType, rr.Code, rr.Body.String())
	}
	room := mustRoom(t, s, created.RoomID)
	t.Cleanup(room.StopTickLoop)
	return created
}
