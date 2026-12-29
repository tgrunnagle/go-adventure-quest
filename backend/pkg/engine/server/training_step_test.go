package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// stepRoomResult is a room entry of a training step response, decoded for tests.
type stepRoomResult struct {
	RoomID       string                            `json:"roomId"`
	SimTimeMs    *int64                            `json:"simTimeMs"`
	ObjectStates map[string]map[string]interface{} `json:"objectStates"`
	PlayerStats  map[string]engine.Stats           `json:"playerStats"`
	ErrorCode    string                            `json:"errorCode"`
	Error        string                            `json:"error"`
}

type stepResponse struct {
	Success bool             `json:"success"`
	Rooms   []stepRoomResult `json:"rooms"`
	Error   string           `json:"error"`
}

// steppedPair is a stepped room with two players, on the Vale unless a test says otherwise.
type steppedPair struct {
	room                    *GameRoom
	created                 CreateGameHTTPResponse
	firstID, secondID       string
	firstToken, secondToken string
}

func newSteppedPair(t *testing.T, s *Server, seed *int64) steppedPair {
	t.Helper()
	return newSteppedPairOn(t, s, quest.MapVale, seed)
}

func newSteppedPairOn(t *testing.T, s *Server, mapType game_maps.MapType, seed *int64) steppedPair {
	t.Helper()
	created := createSteppedRoomOn(t, s, mapType, seed)
	joined := joinRoom(t, s, created, "second", false)
	return steppedPair{
		room:        mustRoom(t, s, created.RoomID),
		created:     created,
		firstID:     created.PlayerID,
		secondID:    joined.PlayerID,
		firstToken:  created.PlayerToken,
		secondToken: joined.PlayerToken,
	}
}

// entry returns a non-reset room entry for the pair with the given actions.
func (p steppedPair) entry(actions map[string][]types.Action) TrainingStepRoomRequest {
	return TrainingStepRoomRequest{RoomID: p.room.ID, PlayerToken: p.firstToken, Actions: actions}
}

// postStepRaw posts a raw body to the training step handler.
func postStepRaw(t *testing.T, s *Server, body []byte) (*httptest.ResponseRecorder, stepResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/training/step", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.HandleTrainingStep(rr, req)
	var resp stepResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to decode step response (status %d): %v; body %s", rr.Code, err, rr.Body.String())
	}
	return rr, resp
}

// postStep posts a training step request and returns the decoded response.
func postStep(t *testing.T, s *Server, req TrainingStepRequest) (*httptest.ResponseRecorder, stepResponse) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("Failed to marshal step request: %v", err)
	}
	return postStepRaw(t, s, body)
}

// mustStep posts a training step request that must succeed for every room.
func mustStep(t *testing.T, s *Server, ticks int, entries ...TrainingStepRoomRequest) []stepRoomResult {
	t.Helper()
	rr, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: ticks, Rooms: entries})
	if rr.Code != http.StatusOK || !resp.Success {
		t.Fatalf("step: status %d, body %s", rr.Code, rr.Body.String())
	}
	for _, room := range resp.Rooms {
		if room.ErrorCode != "" {
			t.Fatalf("step: room %s failed: %s %s", room.RoomID, room.ErrorCode, room.Error)
		}
	}
	return resp.Rooms
}

func keyAction(key string, isDown bool) types.Action {
	return types.Action{Type: "key", Key: key, IsDown: isDown}
}

func stateFloat(t *testing.T, states map[string]map[string]interface{}, id, key string) float64 {
	t.Helper()
	state, ok := states[id]
	if !ok {
		t.Fatalf("object %s missing from objectStates", id)
	}
	value, ok := state[key].(float64)
	if !ok {
		t.Fatalf("object %s state %q = %v, want a number", id, key, state[key])
	}
	return value
}

// stepUntilDead steps the room of a pair tick by tick until its first hero is dead, and returns the result
// of the step in which it dies.
func stepUntilDead(t *testing.T, s *Server, pair steppedPair) stepRoomResult {
	t.Helper()
	for range 3000 {
		if result := mustStep(t, s, 1, pair.entry(nil))[0]; stateBool(t, result.ObjectStates, pair.firstID, constants.StateDead) {
			return result
		}
	}
	t.Fatal("the hero is alive after a minute of sim time in the arena")
	return stepRoomResult{}
}

// assertNotWalking checks that no key moves a player, which shows in the next tick.
func assertNotWalking(t *testing.T, room *GameRoom, id string) {
	t.Helper()
	applyEvent(room, roomTick(room))
	if dx := storedFloat(t, room, id, constants.StateDx); dx != 0 {
		t.Errorf("player dx = %v, want 0: a rejected action was applied", dx)
	}
}

func TestHandleTrainingStep_HeldRight_AdvancesEightyMillis(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	x := storedFloat(t, pair.room, pair.firstID, constants.StateX)
	simBefore := pair.room.SimTimeMs()

	results := mustStep(t, s, 4, pair.entry(map[string][]types.Action{pair.firstID: {keyAction("D", true)}}))

	got := results[0]
	if got.SimTimeMs == nil || *got.SimTimeMs != simBefore+80 {
		t.Fatalf("simTimeMs = %v, want %d", got.SimTimeMs, simBefore+80)
	}
	if moved := stateFloat(t, got.ObjectStates, pair.firstID, constants.StateX) - x; math.Abs(moved-13.6) > 1e-9 {
		t.Errorf("player moved %v px along x, want 13.6 (170 px/s over 80 ms)", moved)
	}
}

func TestHandleTrainingStep_Kill_StatsAndStateInSameResponse(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPairOn(t, s, quest.MapArena, nil)
	result := stepUntilDead(t, s, pair)

	if stats := result.PlayerStats[pair.firstID]; stats["deaths"] != 1 || stats["kills"] != 0 {
		t.Errorf("the stats of the dead hero = %v, want 1 death and no kills", stats)
	}
	killers := 0
	for id, stats := range result.PlayerStats {
		if id != pair.firstID && id != pair.secondID && stats["kills"] >= 1 {
			killers++
		}
	}
	if killers == 0 {
		t.Errorf("the stats = %v, want a kill of an enemy", result.PlayerStats)
	}
}

func TestHandleTrainingStep_DisableRespawn_DeadUntilReset(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
		PlayerName:          "first",
		RoomName:            "stepped",
		MapType:             string(quest.MapArena),
		TrainingMode:        true,
		Stepped:             true,
		DisableRespawnTimer: true,
		DisableRespawn:      true,
	}, nil)
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || rr.Code != http.StatusOK {
		t.Fatalf("create stepped room: status %d, error %v, body %s", rr.Code, err, rr.Body.String())
	}
	if !created.DisableRespawn {
		t.Error("the response does not confirm disableRespawn")
	}
	pair := steppedPair{room: mustRoom(t, s, created.RoomID), created: created, firstID: created.PlayerID, firstToken: created.PlayerToken}
	stepUntilDead(t, s, pair)

	// 10 s of sim time, over three times the respawn time
	var result stepRoomResult
	for range 10 {
		result = mustStep(t, s, 50, pair.entry(nil))[0]
	}
	if !stateBool(t, result.ObjectStates, pair.firstID, constants.StateDead) {
		t.Error("the hero has respawned, want it dead until the reset")
	}
	if deaths := result.PlayerStats[pair.firstID]["deaths"]; deaths != 1 {
		t.Errorf("deaths = %v, want 1", deaths)
	}

	reset := pair.entry(nil)
	reset.Reset = true
	if result = mustStep(t, s, 1, reset)[0]; stateBool(t, result.ObjectStates, pair.firstID, constants.StateDead) {
		t.Error("the hero is dead after the reset, want it alive")
	}
}

func TestHandleCreateGame_DisableRespawnWithoutStepped_BadRequest(t *testing.T) {
	t.Parallel()

	rr := doJSON(t, newSteppedServer(t).HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
		PlayerName:     "first",
		RoomName:       "training",
		MapType:        "vale",
		TrainingMode:   true,
		DisableRespawn: true,
	}, nil)
	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "disableRespawn requires stepped") {
		t.Errorf("status %d, body %s, want 400 naming stepped", rr.Code, rr.Body.String())
	}
}

func TestHandleTrainingStep_Reset_ReturnsFullInitialState(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPairOn(t, s, quest.MapArena, nil)
	initial := pair.room.GetAllGameObjectStates()
	stepUntilDead(t, s, pair)
	simBefore := pair.room.SimTimeMs()

	seed := int64(9)
	results := mustStep(t, s, 4, TrainingStepRoomRequest{RoomID: pair.room.ID, PlayerToken: pair.firstToken, Reset: true, Seed: &seed})
	got := results[0]

	if got.SimTimeMs == nil || *got.SimTimeMs != simBefore {
		t.Errorf("simTimeMs after reset = %v, want %d (a reset advances no ticks and does not rewind)", got.SimTimeMs, simBefore)
	}
	for _, id := range []string{pair.firstID, pair.secondID} {
		if stateBool(t, got.ObjectStates, id, constants.StateDead) {
			t.Errorf("player %s dead after reset", id)
		}
		for _, key := range []string{constants.StateX, constants.StateY} {
			if at := stateFloat(t, got.ObjectStates, id, key); at != initial[id][key] {
				t.Errorf("player %s at %s = %v after reset, want %v as at first", id, key, at, initial[id][key])
			}
		}
		if stats := got.PlayerStats[id]; !reflect.DeepEqual(stats, questStats(0, 0, 0)) {
			t.Errorf("player %s stats after reset = %v, want zero", id, stats)
		}
	}
	blocks := pair.room.Map().GetObjects()
	if len(blocks) == 0 {
		t.Fatal("the map has no blocks")
	}
	for id := range blocks {
		if _, ok := got.ObjectStates[id]; !ok {
			t.Errorf("block %s missing from the reset step's objectStates", id)
		}
	}

	// A step that is not a reset carries no block.
	results = mustStep(t, s, 1, pair.entry(nil))
	for id := range blocks {
		if _, ok := results[0].ObjectStates[id]; ok {
			t.Errorf("block %s present in a non-reset step's objectStates", id)
			break
		}
	}
}

func TestHandleTrainingStep_UnencodableState_ErrorNotEmptyBody(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	healthy, broken := newSteppedPair(t, s, nil), newSteppedPair(t, s, nil)
	// A NaN cannot be encoded as JSON. The rules do not write this key, so it stays.
	roomObject(t, broken.room, broken.firstID).SetState("broken", math.NaN())

	rr, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{
		healthy.entry(nil),
		broken.entry(nil),
		{RoomID: "no-such-room", PlayerToken: healthy.firstToken},
	}})
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
	if resp.Success {
		t.Errorf("response = %+v, want success false", resp)
	}
	wantMessage := fmt.Sprintf("failed to encode the state of rooms [%s]; the other rooms were stepped, except rooms [no-such-room], whose entries failed validation and were not advanced", broken.room.ID)
	if resp.Error != wantMessage {
		t.Errorf("error = %q, want %q", resp.Error, wantMessage)
	}
	if got := healthy.room.SimTimeMs(); got != 20 {
		t.Errorf("healthy room sim time = %d, want 20: it was stepped", got)
	}
}

func TestHandleTrainingStep_OneBadRoom_OthersStillStep(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	first, third := newSteppedPair(t, s, nil), newSteppedPair(t, s, nil)
	body, err := json.Marshal(TrainingStepRequest{TicksPerStep: 2, Rooms: []TrainingStepRoomRequest{
		first.entry(nil),
		{RoomID: "no-such-room", PlayerToken: first.firstToken},
		third.entry(nil),
	}})
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/training/step", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	s.HandleTrainingStep(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rr.Code, rr.Body.String())
	}
	var raw struct {
		Success bool                         `json:"success"`
		Rooms   []map[string]json.RawMessage `json:"rooms"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if !raw.Success || len(raw.Rooms) != 3 {
		t.Fatalf("success = %v with %d rooms, want true with 3", raw.Success, len(raw.Rooms))
	}
	for i, want := range []string{first.room.ID, "no-such-room", third.room.ID} {
		var roomID string
		_ = json.Unmarshal(raw.Rooms[i]["roomId"], &roomID)
		if roomID != want {
			t.Errorf("rooms[%d].roomId = %q, want %q (request order)", i, roomID, want)
		}
	}
	for _, i := range []int{0, 2} {
		var simTimeMs int64
		if err := json.Unmarshal(raw.Rooms[i]["simTimeMs"], &simTimeMs); err != nil || simTimeMs != 40 {
			t.Errorf("rooms[%d].simTimeMs = %s, want 40", i, raw.Rooms[i]["simTimeMs"])
		}
		if _, ok := raw.Rooms[i]["errorCode"]; ok {
			t.Errorf("rooms[%d] carries errorCode on success", i)
		}
		if _, ok := raw.Rooms[i]["objectStates"]; !ok {
			t.Errorf("rooms[%d] has no objectStates", i)
		}
	}
	var errorCode string
	_ = json.Unmarshal(raw.Rooms[1]["errorCode"], &errorCode)
	if errorCode != TrainingStepErrorNotFound {
		t.Errorf("rooms[1].errorCode = %q, want %q", errorCode, TrainingStepErrorNotFound)
	}
	for _, key := range []string{"simTimeMs", "objectStates", "playerStats"} {
		if _, ok := raw.Rooms[1][key]; ok {
			t.Errorf("rooms[1] (unknown room) carries %s", key)
		}
	}
}

func TestHandleTrainingStep_BadOrSpectatorToken_RoomNotAdvanced(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	other := newSteppedPair(t, s, nil)
	spectator := joinRoom(t, s, pair.created, "watcher", true)

	tests := []struct {
		name  string
		token string
	}{
		{name: "unknown token", token: "not-a-token"},
		{name: "token of a player of another room", token: other.firstToken},
		{name: "spectator token", token: spectator.PlayerToken},
		{name: "empty token", token: ""},
		{name: "token of a player who joined the room", token: pair.secondToken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			simBefore := pair.room.SimTimeMs()
			entry := pair.entry(map[string][]types.Action{pair.firstID: {keyAction("D", true)}})
			entry.PlayerToken = tt.token
			rr, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 4, Rooms: []TrainingStepRoomRequest{entry}})

			if rr.Code != http.StatusOK || !resp.Success {
				t.Fatalf("status %d success %v, want 200 and true", rr.Code, resp.Success)
			}
			if got := resp.Rooms[0]; got.ErrorCode != TrainingStepErrorForbidden || got.SimTimeMs != nil || got.ObjectStates != nil {
				t.Errorf("room entry = %+v, want errorCode %q and no state", got, TrainingStepErrorForbidden)
			}
			if got := pair.room.SimTimeMs(); got != simBefore {
				t.Errorf("room sim time moved from %d to %d", simBefore, got)
			}
			assertNotWalking(t, pair.room, pair.firstID)
		})
	}

	// The creator's token still steps the room
	simBefore := pair.room.SimTimeMs()
	results := mustStep(t, s, 4, pair.entry(nil))
	if got := *results[0].SimTimeMs; got != simBefore+4*DefaultTickInterval.Milliseconds() {
		t.Errorf("the creator's step moved the sim time from %d to %d, want 4 ticks on", simBefore, got)
	}
}

func TestHandleTrainingStep_RequestValidation(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	held := map[string][]types.Action{pair.firstID: {keyAction("D", true)}}

	tooManyRooms := []TrainingStepRoomRequest{pair.entry(held)}
	for i := range MaxTrainingStepRooms {
		tooManyRooms = append(tooManyRooms, TrainingStepRoomRequest{RoomID: fmt.Sprintf("room-%d", i)})
	}
	marshal := func(req TrainingStepRequest) []byte {
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("Failed to marshal request: %v", err)
		}
		return body
	}
	// A valid request padded past 1 MiB with a field the handler ignores.
	oversized := marshal(TrainingStepRequest{TicksPerStep: 4, Rooms: []TrainingStepRoomRequest{pair.entry(held)}})
	oversized = append(oversized[:len(oversized)-1], []byte(`,"padding":"`+strings.Repeat("x", 1<<20)+`"}`)...)

	tests := []struct {
		name string
		body []byte
	}{
		{name: "ticksPerStep 0", body: marshal(TrainingStepRequest{TicksPerStep: 0, Rooms: []TrainingStepRoomRequest{pair.entry(held)}})},
		{name: "ticksPerStep 51", body: marshal(TrainingStepRequest{TicksPerStep: 51, Rooms: []TrainingStepRoomRequest{pair.entry(held)}})},
		{name: "257 rooms", body: marshal(TrainingStepRequest{TicksPerStep: 4, Rooms: tooManyRooms})},
		{name: "same room twice", body: marshal(TrainingStepRequest{TicksPerStep: 4, Rooms: []TrainingStepRoomRequest{pair.entry(held), pair.entry(nil)}})},
		{name: "no rooms", body: marshal(TrainingStepRequest{TicksPerStep: 4})},
		{name: "body over 1 MiB", body: oversized},
		{name: "malformed JSON", body: []byte(`{"ticksPerStep": 4, "rooms": [`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			simBefore := pair.room.SimTimeMs()
			rr, resp := postStepRaw(t, s, tt.body)
			if rr.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rr.Code)
			}
			if resp.Success || resp.Error == "" || resp.Rooms != nil {
				t.Errorf("response = %+v, want success false with an error and no rooms", resp)
			}
			if got := pair.room.SimTimeMs(); got != simBefore {
				t.Errorf("room sim time moved from %d to %d", simBefore, got)
			}
			assertNotWalking(t, pair.room, pair.firstID)
		})
	}

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/training/step", nil)
		rr := httptest.NewRecorder()
		s.HandleTrainingStep(rr, req)
		if rr.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET status = %d, want 405", rr.Code)
		}
		if origin := rr.Header().Get("Access-Control-Allow-Origin"); origin != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want no CORS headers", origin)
		}
	})
}

func TestHandleTrainingStep_RoomValidation_NothingApplied(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	seed := int64(1)
	d := keyAction("D", true)
	tooMany := make([]types.Action, MaxTrainingStepActionsPerActor+1)
	for i := range tooMany {
		tooMany[i] = d
	}

	tests := []struct {
		name  string
		entry func(p steppedPair, spectatorID string) TrainingStepRoomRequest
	}{
		{name: "actions key that is not a player", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			return p.entry(map[string][]types.Action{p.firstID: {d}, "nobody": {d}})
		}},
		{name: "actions key that is a spectator", entry: func(p steppedPair, spectatorID string) TrainingStepRoomRequest {
			return p.entry(map[string][]types.Action{p.firstID: {d}, spectatorID: {d}})
		}},
		{name: "unknown action type", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			return p.entry(map[string][]types.Action{p.firstID: {d, {Type: "teleport"}}})
		}},
		{name: "invalid key", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			return p.entry(map[string][]types.Action{p.firstID: {d, keyAction("Q", true)}})
		}},
		{name: "17 actions for one player", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			return p.entry(map[string][]types.Action{p.firstID: tooMany})
		}},
		{name: "actions with reset", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			e := p.entry(map[string][]types.Action{p.firstID: {d}})
			e.Reset = true
			return e
		}},
		{name: "seed without reset", entry: func(p steppedPair, _ string) TrainingStepRoomRequest {
			e := p.entry(map[string][]types.Action{p.firstID: {d}})
			e.Seed = &seed
			return e
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pair := newSteppedPair(t, s, nil)
			spectator := joinRoom(t, s, pair.created, "watcher", true)
			episode := pair.room.GetTrainingEpisode()

			rr, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 4, Rooms: []TrainingStepRoomRequest{tt.entry(pair, spectator.PlayerID)}})
			if rr.Code != http.StatusOK || !resp.Success {
				t.Fatalf("status %d success %v, want 200 and true", rr.Code, resp.Success)
			}
			if got := resp.Rooms[0]; got.ErrorCode != TrainingStepErrorInvalid || got.Error == "" || got.SimTimeMs != nil {
				t.Errorf("room entry = %+v, want errorCode %q with an error and no state", got, TrainingStepErrorInvalid)
			}
			if got := pair.room.SimTimeMs(); got != 0 {
				t.Errorf("room sim time = %d, want 0", got)
			}
			assertNotWalking(t, pair.room, pair.firstID)
			if got := pair.room.GetTrainingEpisode(); got != episode {
				t.Errorf("training episode = %d, want %d: the rejected entry reset the room", got, episode)
			}
		})
	}

	t.Run("wall-clock room", func(t *testing.T) {
		t.Parallel()
		rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
			PlayerName: "p", RoomName: "r", MapType: "vale", TrainingMode: true,
		}, nil)
		var created CreateGameHTTPResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
			t.Fatalf("create wall-clock room: status %d, body %s", rr.Code, rr.Body.String())
		}
		room := mustRoom(t, s, created.RoomID)
		t.Cleanup(room.StopTickLoop)

		_, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 4, Rooms: []TrainingStepRoomRequest{{
			RoomID: created.RoomID, PlayerToken: created.PlayerToken,
			Actions: map[string][]types.Action{created.PlayerID: {d}},
		}}})
		if got := resp.Rooms[0]; got.ErrorCode != TrainingStepErrorInvalid {
			t.Errorf("room entry = %+v, want errorCode %q", got, TrainingStepErrorInvalid)
		}
		assertNotWalking(t, room, created.PlayerID)
	})
}

func TestHandleTrainingStep_ConcurrentRequestsSameRoom_Serialised(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	simBefore := pair.room.SimTimeMs()

	const clients, stepsPerClient = 2, 100
	body, err := json.Marshal(TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{pair.entry(nil)}})
	if err != nil {
		t.Fatalf("Failed to marshal request: %v", err)
	}
	var wg sync.WaitGroup
	failures := make(chan string, clients*stepsPerClient)
	for range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range stepsPerClient {
				req := httptest.NewRequest(http.MethodPost, "/api/training/step", bytes.NewReader(body))
				rr := httptest.NewRecorder()
				s.HandleTrainingStep(rr, req)
				if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "errorCode") {
					failures <- rr.Body.String()
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Errorf("step failed: %s", failure)
	}

	want := simBefore + clients*stepsPerClient*DefaultTickInterval.Milliseconds()
	if got := pair.room.SimTimeMs(); got != want {
		t.Errorf("simTimeMs after %d concurrent steps = %d, want %d", clients*stepsPerClient, got, want)
	}
}

func TestTrainingStepRoute_FlagOff_NotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		flagOn     bool
		wantStatus int
	}{
		{name: "flag off", flagOn: false, wantStatus: http.StatusNotFound},
		{name: "flag on", flagOn: true, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			NewServer(quest.Quest{}, WithTrainingStepAPI(tt.flagOn)).RegisterRoutes(mux)

			// An empty step request: 400 from the handler when it is registered.
			req := httptest.NewRequest(http.MethodPost, "/api/training/step", strings.NewReader(`{"ticksPerStep": 4, "rooms": []}`))
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			if rr.Code != tt.wantStatus {
				t.Errorf("POST /api/training/step status = %d, want %d", rr.Code, tt.wantStatus)
			}

			// The other routes are registered either way.
			req = httptest.NewRequest(http.MethodGet, "/health", nil)
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("GET /health status = %d, want 200", rr.Code)
			}
		})
	}
}

// scriptedStepActions returns the actions of the first and second player for
// step n: walking, turning and striking on a 40-step cycle, to the enemies of the arena and back.
func scriptedStepActions(n int) (first, second []types.Action) {
	click := func(x, y float64) types.Action {
		return types.Action{Type: "click", IsDown: true, X: x, Y: y}
	}
	switch n % 40 {
	case 0:
		return []types.Action{keyAction("D", true)}, []types.Action{keyAction("A", true)}
	case 5:
		return []types.Action{keyAction("W", true), click(700, 300)}, []types.Action{{Type: "direction", Direction: 1.2}}
	case 12:
		return []types.Action{click(700, 300)}, []types.Action{keyAction("W", true), click(700, 300)}
	case 20:
		return []types.Action{keyAction("W", false), keyAction("SPACE", true)}, []types.Action{keyAction("SPACE", true), keyAction("A", false)}
	case 30:
		return []types.Action{keyAction("D", false), click(700, 300)}, []types.Action{keyAction("W", false), keyAction("D", true), keyAction("S", true)}
	case 35:
		return nil, []types.Action{keyAction("D", false), keyAction("S", false)}
	}
	return nil, nil
}

// comparableStates returns the states of a step with the IDs of the players replaced by their names, so that
// those of two rooms can be compared.
func comparableStates(p steppedPair, result stepRoomResult) map[string]map[string]interface{} {
	names := map[string]string{p.firstID: "first", p.secondID: "second"}
	states := make(map[string]map[string]interface{}, len(result.ObjectStates))
	for id, state := range result.ObjectStates {
		if name, isPlayer := names[id]; isPlayer {
			state = maps.Clone(state)
			state[constants.StateID] = name
			id = name
		}
		states[id] = state
	}
	return states
}

func TestHandleTrainingStep_SameSeedSameActions_SameStates(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	seed := int64(11)
	rooms := []steppedPair{newSteppedPairOn(t, s, quest.MapArena, &seed), newSteppedPairOn(t, s, quest.MapArena, &seed)}

	sawBolt, died := false, false
	for n := range 200 {
		entries := make([]TrainingStepRoomRequest, len(rooms))
		for i, p := range rooms {
			if n == 100 {
				resetSeed := int64(5)
				entries[i] = TrainingStepRoomRequest{RoomID: p.room.ID, PlayerToken: p.firstToken, Reset: true, Seed: &resetSeed}
				continue
			}
			first, second := scriptedStepActions(n)
			actions := map[string][]types.Action{}
			if first != nil {
				actions[p.firstID] = first
			}
			if second != nil {
				actions[p.secondID] = second
			}
			entries[i] = p.entry(actions)
		}
		results := mustStep(t, s, 4, entries...)

		a, b := comparableStates(rooms[0], results[0]), comparableStates(rooms[1], results[1])
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("step %d: rooms with the same seed and actions diverged:\nroom A %v\nroom B %v", n, a, b)
		}
		for i, id := range []string{rooms[0].firstID, rooms[0].secondID} {
			statsA, statsB := results[0].PlayerStats[id], results[1].PlayerStats[[]string{rooms[1].firstID, rooms[1].secondID}[i]]
			if !reflect.DeepEqual(statsA, statsB) {
				t.Fatalf("step %d: the stats of player %d diverged: room A %v, room B %v", n, i, statsA, statsB)
			}
			died = died || statsA["deaths"] > 0
		}
		sawBolt = sawBolt || slices.ContainsFunc(slices.Collect(maps.Values(a)), func(state map[string]interface{}) bool {
			return state["objectType"] == quest.ObjectTypeBolt
		})
	}
	if !sawBolt || !died {
		t.Errorf("the rooms were too quiet for the comparison to show much: a bolt flew %v, a hero died %v", sawBolt, died)
	}
}

func TestCleanupInactiveRooms_SteppedRoom_UsesLastStepTime(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	stepped, idle := newSteppedPair(t, s, nil), newSteppedPair(t, s, nil)

	// Both rooms were last active longer ago than the inactivity timeout.
	longAgo := time.Now().Add(-ROOM_INACTIVE_TIMEOUT - time.Minute)
	s.serverLock.Lock()
	s.lastActivity[stepped.room.ID] = longAgo
	s.lastActivity[idle.room.ID] = longAgo
	s.serverLock.Unlock()

	// Stepping one of them is activity.
	mustStep(t, s, 1, stepped.entry(nil))
	s.cleanupInactiveRooms()

	if _, exists := s.GetRoom(stepped.room.ID); !exists {
		t.Error("room being stepped was removed as inactive")
	}
	if _, exists := s.GetRoom(idle.room.ID); exists {
		t.Error("stepped room with no step for the inactivity timeout was not removed")
	}
}

func TestHandleTrainingStep_SuccessPath_NoPerStepLogs(t *testing.T) {
	// Not parallel: it captures the process-wide logger.
	s := newSteppedServer(t)
	pairs := []steppedPair{newSteppedPair(t, s, nil), newSteppedPair(t, s, nil)}

	var buf bytes.Buffer
	var mu sync.Mutex
	previous := log.Writer()
	log.SetOutput(&lockedWriter{mu: &mu, w: &buf})
	t.Cleanup(func() { log.SetOutput(previous) })

	const steps = 50
	for n := range steps {
		entries := make([]TrainingStepRoomRequest, len(pairs))
		for i, p := range pairs {
			if n%10 == 0 {
				entries[i] = TrainingStepRoomRequest{RoomID: p.room.ID, PlayerToken: p.firstToken, Reset: true}
				continue
			}
			first, second := scriptedStepActions(n)
			entries[i] = p.entry(map[string][]types.Action{p.firstID: first, p.secondID: second})
		}
		mustStep(t, s, 4, entries...)
	}
	mu.Lock()
	output := buf.String()
	mu.Unlock()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if output == "" {
		lines = nil
	}
	// Other tests' background goroutines may log while this test runs, so lines
	// that name none of this test's rooms or players are tolerated, but never one
	// per step.
	var ids []string
	for _, p := range pairs {
		ids = append(ids, p.room.ID, p.firstID, p.secondID)
	}
	for _, line := range lines {
		for _, id := range ids {
			if strings.Contains(line, id) {
				t.Errorf("success path logged about room or player %s: %q", id, line)
			}
		}
	}
	if len(lines) >= steps {
		t.Errorf("%d log lines over %d steps, want none per step: %q", len(lines), steps, output)
	}
}

// lockedWriter serialises writes to w.
type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func stateBool(t *testing.T, states map[string]map[string]interface{}, id, key string) bool {
	t.Helper()
	value, ok := states[id][key].(bool)
	if !ok {
		t.Fatalf("object %s state %q = %v, want a bool", id, key, states[id][key])
	}
	return value
}

func TestHandleTrainingStep_Close_RemovesRoomAndFreesPlace(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	closed, kept := newSteppedPair(t, s, nil), newSteppedPair(t, s, nil)
	entry := closed.entry(nil)
	entry.Close = true

	results := mustStep(t, s, 1, entry, kept.entry(nil))
	if results[0].RoomID != entry.RoomID || results[0].ObjectStates != nil {
		t.Errorf("close result = %+v, want only the room ID", results[0])
	}
	if _, exists := s.GetRoom(entry.RoomID); exists {
		t.Error("the closed room still exists")
	}
	mustRoom(t, s, kept.entry(nil).RoomID)
	if got := s.roomManager.steppedRooms; got != 1 {
		t.Errorf("stepped rooms counted = %d, want 1", got)
	}
	s.serverLock.Lock()
	_, tracked := s.lastActivity[entry.RoomID]
	s.serverLock.Unlock()
	if tracked {
		t.Error("the closed room's last activity is still kept")
	}

	_, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{entry}})
	if len(resp.Rooms) != 1 || resp.Rooms[0].ErrorCode != TrainingStepErrorNotFound {
		t.Errorf("second close = %+v, want %s", resp.Rooms, TrainingStepErrorNotFound)
	}
}

func TestHandleTrainingStep_InvalidClose_KeepsRoom(t *testing.T) {
	t.Parallel()

	seed := int64(1)
	tests := []struct {
		name   string
		change func(*TrainingStepRoomRequest)
		want   string
	}{
		{"wrong token", func(e *TrainingStepRoomRequest) { e.PlayerToken = "wrong" }, TrainingStepErrorForbidden},
		{"with reset", func(e *TrainingStepRoomRequest) { e.Reset = true }, TrainingStepErrorInvalid},
		{"with seed", func(e *TrainingStepRoomRequest) { e.Seed = &seed }, TrainingStepErrorInvalid},
		{"with actions", func(e *TrainingStepRoomRequest) {
			e.Actions = map[string][]types.Action{"p": {keyAction("D", true)}}
		}, TrainingStepErrorInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newSteppedServer(t)
			entry := newSteppedPair(t, s, nil).entry(nil)
			entry.Close = true
			tt.change(&entry)
			_, resp := postStep(t, s, TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{entry}})
			if len(resp.Rooms) != 1 || resp.Rooms[0].ErrorCode != tt.want {
				t.Errorf("close = %+v, want %s", resp.Rooms, tt.want)
			}
			mustRoom(t, s, entry.RoomID)
		})
	}
}

func TestGameRoom_IsCreatorToken(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	left := newSteppedPair(t, s, nil)
	left.room.RemovePlayer(left.firstID)
	// A room that NewGameWithPlayerAndTrainingConfig did not make has no creator
	noCreator, err := NewGameRoomWithTrainingConfig(quest.Quest{}, "room-id", "room", "PASSWORD", "ABCD", quest.MapVale, nil, &TrainingOptions{Enabled: true}, AsStepped())
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}
	addPlayer(t, noCreator, "player")

	tests := []struct {
		name  string
		room  *GameRoom
		token string
		want  bool
	}{
		{name: "the creator's token", room: pair.room, token: pair.firstToken, want: true},
		{name: "the token of a player who joined", room: pair.room, token: pair.secondToken, want: false},
		{name: "an empty token", room: pair.room, token: "", want: false},
		{name: "the token of a creator that left the room", room: left.room, token: left.firstToken, want: false},
		{name: "the other player of a room whose creator left", room: left.room, token: left.secondToken, want: false},
		{name: "a player of a room without a creator", room: noCreator, token: "player-token", want: false},
		{name: "an empty token in a room without a creator", room: noCreator, token: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.room.isCreatorToken(tt.token); got != tt.want {
				t.Errorf("isCreatorToken = %v, want %v", got, tt.want)
			}
		})
	}
}
