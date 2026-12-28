package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// rawStepKeys steps one room entry by ticks and returns the keys of its entry in the response as
// sent, so that a test can tell a key that is left out from one that is empty.
func rawStepKeys(t *testing.T, s *Server, ticks int, entry TrainingStepRoomRequest) map[string]json.RawMessage {
	t.Helper()
	body, err := json.Marshal(TrainingStepRequest{TicksPerStep: ticks, Rooms: []TrainingStepRoomRequest{entry}})
	if err != nil {
		t.Fatalf("Failed to marshal step request: %v", err)
	}
	rr, resp := postStepRaw(t, s, body)
	if rr.Code != http.StatusOK || !resp.Success || resp.Rooms[0].ErrorCode != "" {
		t.Fatalf("step: status %d, body %s", rr.Code, rr.Body.String())
	}
	var raw struct {
		Rooms []map[string]json.RawMessage `json:"rooms"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &raw); err != nil {
		t.Fatalf("Failed to decode step response: %v", err)
	}
	return raw.Rooms[0]
}

// stepEntry returns a non-reset entry of the room without actions.
func (r soloStepped) stepEntry() TrainingStepRoomRequest {
	return TrainingStepRoomRequest{RoomID: r.room.ID, PlayerToken: r.created.PlayerToken}
}

func TestHandleTrainingStep_SuddenDeath_LavaInResult(t *testing.T) {
	t.Parallel()

	s := newSteppedServer(t)
	for _, tt := range []struct {
		name  string
		req   CreateGameHTTPRequest
		delay time.Duration
	}{
		{name: "default delay", req: CreateGameHTTPRequest{SuddenDeath: true}, delay: 40 * time.Second},
		{name: "lava delay 10", req: CreateGameHTTPRequest{SuddenDeath: true, LavaDelaySec: intPtr(10)}, delay: 10 * time.Second},
		{name: "lava delay 60", req: CreateGameHTTPRequest{SuddenDeath: true, LavaDelaySec: intPtr(60)}, delay: 60 * time.Second},
		{name: "lava delay 0", req: CreateGameHTTPRequest{SuddenDeath: true, LavaDelaySec: intPtr(0)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newSoloStepped(t, s, tt.req)
			assertLava := func(result stepRoomResult, resetMs int64) {
				t.Helper()
				startMs := resetMs + tt.delay.Milliseconds()
				if got := result.Lava; got == nil || got.StartMs != startMs || got.EndMs != startMs+20000 || got.FromY != 640 || got.ToY != -40 {
					t.Errorf("lava at %d ms = %+v, want from 640 at %d to -40 at %d", *result.SimTimeMs, got, startMs, startMs+20000)
				}
			}
			// Before the first reset its clock runs from the room's creation
			created := r.room.SimTimeMs()
			assertLava(r.step(t, 4), created)
			for range 2 {
				r.step(t, 7)
				reset := r.reset(t, nil)
				assertLava(reset, *reset.SimTimeMs)
				assertLava(r.step(t, 50), *reset.SimTimeMs)
				assertLava(r.step(t, ticksOf(tt.delay+25*time.Second)), *reset.SimTimeMs)
			}
		})
	}

	plain := newSoloStepped(t, s, CreateGameHTTPRequest{})
	if keys := rawStepKeys(t, s, 4, plain.stepEntry()); keys["lava"] != nil {
		t.Errorf("a room without sudden death has lava %s, want none", keys["lava"])
	}
}
