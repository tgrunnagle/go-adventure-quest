package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"go-ws-server/pkg/server/constants"
)

// createSteppedRoomWith creates a stepped training room through the handler from req, which
// gets a player name, a room name, trainingMode and stepped, and the default map if it names none.
func createSteppedRoomWith(t *testing.T, s *Server, req CreateGameHTTPRequest) CreateGameHTTPResponse {
	t.Helper()
	req.PlayerName, req.RoomName = "first", "stepped"
	req.TrainingMode, req.Stepped = true, true
	if req.MapType == "" {
		req.MapType = "default"
	}
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", req, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("create stepped room: status %d, body %s", rr.Code, rr.Body.String())
	}
	var resp CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to decode create response: %v", err)
	}
	return resp
}

// soloStepped is a stepped room with only the player who created it.
type soloStepped struct {
	s       *Server
	room    *GameRoom
	created CreateGameHTTPResponse
}

func newSoloStepped(t *testing.T, s *Server, req CreateGameHTTPRequest) soloStepped {
	t.Helper()
	created := createSteppedRoomWith(t, s, req)
	return soloStepped{s: s, room: mustRoom(t, s, created.RoomID), created: created}
}

// reset resets the room with seed, or without one if it is nil, and returns the reset step.
func (r soloStepped) reset(t *testing.T, seed *int64) stepRoomResult {
	t.Helper()
	return mustStep(t, r.s, 1, TrainingStepRoomRequest{RoomID: r.room.ID, PlayerToken: r.created.PlayerToken, Reset: true, Seed: seed})[0]
}

// step advances the room by ticks ticks, in steps of at most MaxTicksPerStep, and returns the
// last step's result.
func (r soloStepped) step(t *testing.T, ticks int) stepRoomResult {
	t.Helper()
	var result stepRoomResult
	for ticks > 0 {
		n := min(ticks, MaxTicksPerStep)
		result = mustStep(t, r.s, n, TrainingStepRoomRequest{RoomID: r.room.ID, PlayerToken: r.created.PlayerToken})[0]
		ticks -= n
	}
	return result
}

// intPtr returns a pointer to n, for the optional ints of a request.
func intPtr(n int) *int {
	return &n
}

// ticksOf returns how many ticks of sim time d is.
func ticksOf(d time.Duration) int {
	return int(d / DefaultTickInterval)
}

// statesOfType returns the states in objectStates of the objects of one type, by ID.
func statesOfType(states map[string]map[string]interface{}, objectType string) map[string]map[string]interface{} {
	found := map[string]map[string]interface{}{}
	for id, state := range states {
		if state != nil && state["objectType"] == objectType {
			found[id] = state
		}
	}
	return found
}

func TestHandleCreateGame_SteppedSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		req        CreateGameHTTPRequest
		wantStatus int
	}{
		{name: "a match-only feature off in a stepped room", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, DisabledFeatures: []string{FeatureAwards}}, wantStatus: http.StatusBadRequest},
		{name: "spikes off in a stepped room", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, DisabledFeatures: []string{FeatureSpikes}}, wantStatus: http.StatusOK},
		{name: "every hazard off in a stepped room", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, DisabledFeatures: []string{FeatureJumpPads, FeatureSpikes, FeatureCrumblingPlatforms}}, wantStatus: http.StatusOK},
		{name: "spikes off in a training room that is not stepped", req: CreateGameHTTPRequest{TrainingMode: true, DisabledFeatures: []string{FeatureSpikes}}, wantStatus: http.StatusBadRequest},
		{name: "sudden death in a stepped room", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, SuddenDeath: true}, wantStatus: http.StatusOK},
		{name: "sudden death in a training room that is not stepped", req: CreateGameHTTPRequest{TrainingMode: true, SuddenDeath: true}, wantStatus: http.StatusBadRequest},
		{name: "lava delay 0", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, SuddenDeath: true, LavaDelaySec: intPtr(0)}, wantStatus: http.StatusOK},
		{name: "lava delay 60", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, SuddenDeath: true, LavaDelaySec: intPtr(60)}, wantStatus: http.StatusOK},
		{name: "lava delay below 0", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, SuddenDeath: true, LavaDelaySec: intPtr(-1)}, wantStatus: http.StatusBadRequest},
		{name: "lava delay above 60", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, SuddenDeath: true, LavaDelaySec: intPtr(61)}, wantStatus: http.StatusBadRequest},
		{name: "lava delay without sudden death", req: CreateGameHTTPRequest{TrainingMode: true, Stepped: true, LavaDelaySec: intPtr(10)}, wantStatus: http.StatusBadRequest},
		{name: "lava delay without stepped", req: CreateGameHTTPRequest{RoundsToWin: 3, SuddenDeath: true, LavaDelaySec: intPtr(10)}, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newSteppedServer(t)
			req := tt.req
			req.PlayerName, req.RoomName, req.MapType = "first", "stepped", "default"
			rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", req, nil)
			if rr.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d; body %s", rr.Code, tt.wantStatus, rr.Body.String())
			}
			var resp CreateGameHTTPResponse
			if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
				t.Fatalf("Failed to decode create response: %v", err)
			}
			if (tt.wantStatus == http.StatusOK) != resp.Success || (tt.wantStatus != http.StatusOK && resp.Error == "") {
				t.Errorf("response %+v, want success %v with an error when refused", resp, tt.wantStatus == http.StatusOK)
			}
		})
	}
}

// The Foundry's spikes: the left pair lies on the floor at x 40 to 80, so a player that stands
// on the floor at foundrySpikesX is in them
const foundrySpikesX = 60.0

func TestHandleTrainingStep_SpikesOff_NobodyDies(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		disabled []string
		wantDead bool
	}{
		{name: "spikes off", disabled: []string{FeatureSpikes}, wantDead: false},
		{name: "spikes on", disabled: nil, wantDead: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newSteppedServer(t)
			r := newSoloStepped(t, s, CreateGameHTTPRequest{MapType: "foundry", DisabledFeatures: tt.disabled})
			reset := r.reset(t, nil)
			if spikes := statesOfType(reset.ObjectStates, constants.ObjectTypeSpikes); len(spikes) != 4 {
				t.Errorf("the reset step has %d spikes objects, want the Foundry's 4", len(spikes))
			}

			placePlayer(r.room, roomPlayer(t, r.room, r.created.PlayerID), foundrySpikesX, foundryFloorY)
			result := r.step(t, ticksOf(time.Second))

			dead, _ := result.ObjectStates[r.created.PlayerID][constants.StateDead].(bool)
			if dead != tt.wantDead || (result.PlayerStats[r.created.PlayerID].Deaths == 1) != tt.wantDead {
				t.Errorf("dead = %v with %d deaths after a second in the spikes, want dead %v", dead, result.PlayerStats[r.created.PlayerID].Deaths, tt.wantDead)
			}
		})
	}
}

// A place on the Foundry's floor clear of its spikes, jump pads and crumbling platform
const foundryClearX = 260.0

// lavaReachesFloor is about how long after the lava begins to rise its surface is above a player
// that stands on the Foundry's floor: it rises 34 px/s from 640, and is at 480.2 after 4.7 s and
// at 479.5 one tick later.
const lavaReachesFloor = 4700 * time.Millisecond

// lavaDeathAfter steps a room whose player stands on the Foundry's floor, from a reset at resetMs
// whose lava begins to rise delay after it, and checks that the player is alive until the lava
// reaches it, delay plus lavaReachesFloor after the reset, and dead within two ticks after that,
// by one death that is nobody's kill: nothing else kills there. It returns the sim time of the
// death, since the reset.
func lavaDeathAfter(t *testing.T, r soloStepped, resetMs int64, delay time.Duration) time.Duration {
	t.Helper()
	id := r.created.PlayerID
	reached := delay + lavaReachesFloor
	sinceReset := time.Duration(r.room.SimTimeMs()-resetMs) * time.Millisecond
	result := r.step(t, ticksOf(reached-sinceReset))
	if dead, _ := result.ObjectStates[id][constants.StateDead].(bool); dead {
		t.Fatalf("dead %d ms after the reset, before the lava reached it at %v", *result.SimTimeMs-resetMs, reached)
	}
	if y := stateFloat(t, result.ObjectStates, id, constants.StateY); y != foundryFloorY {
		t.Fatalf("the player is at y %v, want it standing on the floor at %v", y, foundryFloorY)
	}
	result = r.step(t, 2)
	if dead, _ := result.ObjectStates[id][constants.StateDead].(bool); !dead {
		t.Fatalf("alive %d ms after the reset, after the lava reached it at %v", *result.SimTimeMs-resetMs, reached)
	}
	if stats := result.PlayerStats[id]; stats.Deaths != 1 || stats.Kills != 0 {
		t.Errorf("stats %+v, want one death and no kill", stats)
	}
	return time.Duration(*result.SimTimeMs-resetMs) * time.Millisecond
}

func TestHandleTrainingStep_SuddenDeath_LavaAfterEachReset(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	t.Run("default delay", func(t *testing.T) {
		t.Parallel()
		r := newSoloStepped(t, s, CreateGameHTTPRequest{MapType: "foundry", SuddenDeath: true, DisableRespawn: true})
		// The second episode checks that a reset starts the lava's clock again
		for episode := range 2 {
			reset := r.reset(t, nil)
			placePlayer(r.room, roomPlayer(t, r.room, r.created.PlayerID), foundryClearX, foundryFloorY)
			result := r.step(t, ticksOf(39*time.Second))
			if dead, _ := result.ObjectStates[r.created.PlayerID][constants.StateDead].(bool); dead {
				t.Fatalf("episode %d: dead at 39 s", episode)
			}
			if died := lavaDeathAfter(t, r, *reset.SimTimeMs, 40*time.Second); died >= 60*time.Second {
				t.Errorf("episode %d: died %v after the reset, want before 60 s", episode, died)
			}
		}
	})
	t.Run("lava delay 10", func(t *testing.T) {
		t.Parallel()
		delay := 10
		r := newSoloStepped(t, s, CreateGameHTTPRequest{MapType: "foundry", SuddenDeath: true, LavaDelaySec: &delay, DisableRespawn: true})
		reset := r.reset(t, nil)
		placePlayer(r.room, roomPlayer(t, r.room, r.created.PlayerID), foundryClearX, foundryFloorY)
		if died := lavaDeathAfter(t, r, *reset.SimTimeMs, 10*time.Second); died >= 30*time.Second {
			t.Errorf("died %v after the reset, want before 30 s", died)
		}
	})
}

func TestFullUpdate_SteppedRoom_NoSettings(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	r := newSoloStepped(t, s, CreateGameHTTPRequest{SuddenDeath: true, DisabledFeatures: []string{FeatureSpikes}})
	r.room.simLock.Lock()
	settings := r.room.settings
	r.room.simLock.Unlock()
	if settings == nil || !settings.SuddenDeath {
		t.Fatalf("the stepped room keeps settings %+v, want those it was created with", settings)
	}
	if update := fullUpdate(r.room); update.Settings != nil {
		t.Errorf("a stepped room's full update has settings %+v, want none: a training room sends none", update.Settings)
	}
}

func TestGameRoom_IsCreatorToken(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	left := newSteppedPair(t, s, nil)
	left.room.RemovePlayer(left.firstID)
	// A room that NewGameWithPlayerAndTrainingConfig did not make has no creator
	noCreator, err := NewGameRoomWithTrainingConfig("room-id", "room", "PASSWORD", "ABCD", "meta/default.json", nil, &TrainingOptions{Enabled: true}, AsStepped())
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
