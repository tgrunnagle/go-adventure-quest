package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"go-ws-server/pkg/game"
	"go-ws-server/pkg/quest"
)

// A server with two games lists the maps of both, and a room plays the game of its map.
func TestWithGame_TwoGames_MapSaysWhichIsPlayed(t *testing.T) {
	t.Parallel()
	s := NewServer(game.Archery{}, WithGame(toyGame{}))
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)

	rr := doJSON(t, s.HandleGetMaps, http.MethodGet, "/api/maps", nil, nil)
	var maps GetMapsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &maps); err != nil {
		t.Fatal(err)
	}
	var listed [][2]string
	for _, info := range maps.Maps {
		listed = append(listed, [2]string{info.Type, info.Game})
	}
	if want := [][2]string{{"default", "archery"}, {"field", "toy"}}; !reflect.DeepEqual(listed, want) {
		t.Errorf("maps and their games = %v, want %v", listed, want)
	}

	for _, tt := range []struct {
		mapType, wantGame, wantPlayer string
		wantSizeX, wantSizeY          int
	}{
		{"default", "archery", "player", 800, 600},
		{"field", "toy", "walker", 80, 60},
	} {
		created := createFreeRoom(t, s, tt.mapType)
		room := mustRoom(t, s, created.RoomID)
		player, _ := room.GetPlayer(created.PlayerID)
		object, _ := room.ObjectManager.GetObject(created.PlayerID)
		if got := object.GetObjectType(); got != tt.wantPlayer {
			t.Errorf("a player on %s is a %s, want a %s", tt.mapType, got, tt.wantPlayer)
		}
		reply := connectPlayer(t, httpServer.URL, room, player).rejoin(room, player)
		if reply.Game != tt.wantGame || reply.MapSizeX != tt.wantSizeX || reply.MapSizeY != tt.wantSizeY {
			t.Errorf("rejoin on %s says %q, %dx%d, want %q, %dx%d", tt.mapType,
				reply.Game, reply.MapSizeX, reply.MapSizeY, tt.wantGame, tt.wantSizeX, tt.wantSizeY)
		}
	}

	rr = doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame",
		CreateGameHTTPRequest{PlayerName: "player", RoomName: "room", MapType: "nowhere"}, nil)
	if body := rr.Body.String(); rr.Code != http.StatusBadRequest || !strings.Contains(body, "default field") {
		t.Errorf("a map of no game: %d %s, want 400 with the maps of both games", rr.Code, body)
	}
}

// AC1.2 of #27: neither game of the server has bot players, so a room of either refuses to list or
// add bots with a message that says so, and the Bot Service is not asked.
func TestHandleAddBot_NoBotPlayers(t *testing.T) {
	fake := startFakeBotService(t, func(*http.Request) (int, string) { return http.StatusOK, "[]" })
	s := NewServer(game.Archery{}, WithGame(quest.Quest{}))

	for _, mapType := range []string{string(game.MapDefault), "vale"} {
		created := createFreeRoom(t, s, mapType)
		path := "/api/rooms/" + created.RoomID + "/bots"
		headers := map[string]string{"X-Player-Token": created.PlayerToken}
		for name, rr := range map[string]*httptest.ResponseRecorder{
			"list":              doJSON(t, s.HandleListBots, http.MethodGet, path, nil, headers),
			"add by difficulty": doJSON(t, s.HandleAddBot, http.MethodPost, path, map[string]string{"difficulty": "medium"}, headers),
			"add a model":       doJSON(t, s.HandleAddBot, http.MethodPost, path, map[string]string{"botType": "neural_network", "modelId": "model"}, headers),
		} {
			t.Run(name+" on "+mapType, func(t *testing.T) {
				assertRefused(t, rr, http.StatusConflict, "This game has no bot players")
			})
		}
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
