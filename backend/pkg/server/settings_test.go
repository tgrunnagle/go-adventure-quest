package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"go-ws-server/pkg/server/types"
)

// featureActs reports whether an optional feature acts in a room built with opts, in the
// situation in which it always acts with every feature on.
type featureActs func(t *testing.T, opts ...RoomOption) bool

// featureProbes tell for each optional feature whether it acts.
var featureProbes = map[string]featureActs{
	// The winner of a match of one round, who dashed, gets the award for dashes
	FeatureAwards: func(t *testing.T, opts ...RoomOption) bool {
		t.Helper()
		room, clock := newManualClockRoom(t, nil, append([]RoomOption{WithRounds(1)}, opts...)...)
		m := &matchTest{t: t, room: room, clock: clock}
		m.tick(0)
		m.playRound(1)
		dash(room, "killer")
		m.kill("killer", "victim")
		m.assertPhase(types.MatchPhaseMatchOver, 1)
		room.simLock.Lock()
		defer room.simLock.Unlock()
		return len(room.matchInfo().Awards) > 0
	},
}

func TestDisabledFeatures(t *testing.T) {
	t.Parallel()
	if len(featureProbes) != len(optionalFeatures) {
		t.Fatalf("%d probes for %d optional features", len(featureProbes), len(optionalFeatures))
	}
	// nil is a room with every feature on
	cases := []string{""}
	for _, feature := range optionalFeatures {
		cases = append(cases, feature.name)
	}
	for _, disabled := range cases {
		name := disabled
		if name == "" {
			name = "none off"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var opts []RoomOption
			if disabled != "" {
				opts = append(opts, WithDisabledFeatures(disabled))
			}
			for _, feature := range optionalFeatures {
				t.Run(feature.name, func(t *testing.T) {
					t.Parallel()
					want := feature.name != disabled
					if got := featureProbes[feature.name](t, opts...); got != want {
						t.Errorf("%s acts = %v with %q off, want %v", feature.name, got, disabled, want)
					}
				})
			}
		})
	}
}

func TestDisabledFeatures_TrainingRoom_EveryFeatureOn(t *testing.T) {
	t.Parallel()
	room, _ := newManualClockRoom(t, &TrainingOptions{Enabled: true}, WithDisabledFeatures(FeatureAwards))
	room.simLock.Lock()
	defer room.simLock.Unlock()
	if room.featureOff(FeatureAwards) {
		t.Error("awards are off in a training room, which has no settings")
	}
}

func TestHandleCreateGame_DisabledFeatures(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fields map[string]any
		// want are the features off in the room, or nil if the request is refused
		want []string
	}{
		"left out":                {want: []string{}},
		"empty":                   {fields: map[string]any{"disabledFeatures": []string{}}, want: []string{}},
		"empty in training mode":  {fields: map[string]any{"trainingMode": true, "disabledFeatures": []string{}}, want: []string{}},
		"awards in a match":       {fields: map[string]any{"roundsToWin": 3, "disabledFeatures": []string{"awards"}}, want: []string{"awards"}},
		"an unknown name":         {fields: map[string]any{"roundsToWin": 3, "disabledFeatures": []string{"awards", "dash"}}},
		"a name of another case":  {fields: map[string]any{"roundsToWin": 3, "disabledFeatures": []string{"Awards"}}},
		"a repeated name":         {fields: map[string]any{"roundsToWin": 3, "disabledFeatures": []string{"awards", "awards"}}},
		"awards without rounds":   {fields: map[string]any{"disabledFeatures": []string{"awards"}}},
		"awards in training mode": {fields: map[string]any{"trainingMode": true, "disabledFeatures": []string{"awards"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := NewServer()
			request := map[string]any{"playerName": "player", "roomName": "room", "mapType": "default"}
			maps.Copy(request, tt.fields)
			recorder := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", request, nil)
			if tt.want == nil {
				if recorder.Code != http.StatusBadRequest {
					t.Errorf("status %d, want 400: %s", recorder.Code, recorder.Body)
				}
				if ids := s.roomManager.GetGameRoomIDs(); len(ids) != 0 {
					t.Errorf("rooms %v were created, want none", ids)
				}
				return
			}
			if recorder.Code != http.StatusOK {
				t.Fatalf("status %d, want 200: %s", recorder.Code, recorder.Body)
			}
			var created CreateGameHTTPResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
				t.Fatalf("Failed to decode create response: %v", err)
			}
			room := mustRoom(t, s, created.RoomID)
			t.Cleanup(room.StopTickLoop)
			room.simLock.Lock()
			defer room.simLock.Unlock()
			var got []string
			for _, feature := range optionalFeatures {
				if room.featureOff(feature.name) {
					got = append(got, feature.name)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("features off %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFullUpdate_Settings(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fields map[string]any
		// want is the JSON of settings in a full update, "" for none
		want string
	}{
		"free play": {
			want: `{"roomName":"room","mapRotation":false,"suddenDeath":false}`,
		},
		"a match as the create form sends it by default": {
			fields: map[string]any{"roundsToWin": 5, "mapRotation": true, "suddenDeath": false},
			want:   `{"roomName":"room","roundsToWin":5,"mapRotation":true,"suddenDeath":false}`,
		},
		"a match with features off": {
			fields: map[string]any{
				"roundsToWin": 3, "suddenDeath": true,
				"disabledFeatures": []string{"awards"},
			},
			want: `{"roomName":"room","roundsToWin":3,"mapRotation":false,"suddenDeath":true,"disabledFeatures":["awards"]}`,
		},
		"a match with teams": {
			fields: map[string]any{"roundsToWin": 3, "teams": true},
			want:   `{"roomName":"room","roundsToWin":3,"mapRotation":false,"suddenDeath":false,"teams":true}`,
		},
		"a match without teams, as the create form sends it": {
			fields: map[string]any{"roundsToWin": 3, "teams": false},
			want:   `{"roomName":"room","roundsToWin":3,"mapRotation":false,"suddenDeath":false}`,
		},
		"an empty list of features": {
			fields: map[string]any{"disabledFeatures": []string{}},
			want:   `{"roomName":"room","mapRotation":false,"suddenDeath":false}`,
		},
		"a training room": {
			fields: map[string]any{"trainingMode": true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := NewServer()
			request := map[string]any{"playerName": "player", "roomName": "room", "mapType": "default"}
			maps.Copy(request, tt.fields)
			recorder := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", request, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status %d, want 200: %s", recorder.Code, recorder.Body)
			}
			var created CreateGameHTTPResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
				t.Fatalf("Failed to decode create response: %v", err)
			}
			room := mustRoom(t, s, created.RoomID)
			t.Cleanup(room.StopTickLoop)

			update := fullUpdate(room)
			encoded, err := json.Marshal(update)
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
			if tt.want == "" {
				return
			}

			// Sent back unchanged, they ask for the same room
			var again map[string]any
			if err := json.Unmarshal(sent["settings"], &again); err != nil {
				t.Fatal(err)
			}
			maps.Copy(again, map[string]any{"playerName": "player", "roomName": "room", "mapType": "default"})
			recorder = doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", again, nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("the settings sent back: status %d, want 200: %s", recorder.Code, recorder.Body)
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
				t.Fatal(err)
			}
			second := mustRoom(t, s, created.RoomID)
			t.Cleanup(second.StopTickLoop)
			if encoded, _ := json.Marshal(fullUpdate(second).Settings); string(encoded) != tt.want {
				t.Errorf("the room created from them has settings %s, want %s", encoded, tt.want)
			}
		})
	}

	t.Run("an update that is not full", func(t *testing.T) {
		t.Parallel()
		room, clock := newManualClockRoom(t, nil, WithRounds(3), WithDisabledFeatures(FeatureAwards))
		// The first tick starts the match, with a full update
		tickUpdate(t, room, clock)
		update := tickUpdate(t, room, clock)
		if update.FullUpdate || update.Settings != nil {
			t.Errorf("a tick's update has full = %v and settings %+v, want neither", update.FullUpdate, update.Settings)
		}
		if full := fullUpdate(room); full.Settings == nil || !slices.Equal(full.Settings.DisabledFeatures, []string{FeatureAwards}) {
			t.Errorf("the full update has settings %+v, want awards off", full.Settings)
		}
	})

	t.Run("an update keeps the settings it was read with", func(t *testing.T) {
		t.Parallel()
		room, _ := newManualClockRoom(t, nil, WithRounds(3), WithDisabledFeatures(FeatureAwards))
		update := fullUpdate(room)
		room.simLock.Lock()
		room.settings.DisabledFeatures[0] = "other"
		room.simLock.Unlock()
		if got := update.Settings.DisabledFeatures; !slices.Equal(got, []string{FeatureAwards}) {
			t.Errorf("the update has disabledFeatures %v after the room's changed, want [awards]", got)
		}
	})
}
