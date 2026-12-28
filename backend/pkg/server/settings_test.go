package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"go-ws-server/pkg/server/constants"
	"go-ws-server/pkg/server/game_objects"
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
	// A player that walks onto a pad is thrown up
	FeatureJumpPads: func(t *testing.T, opts ...RoomOption) bool {
		t.Helper()
		room, clock, player := tileRoom(t, 300, groundY, opts...)
		addPad(room, "pad", 340, groundY)
		pressKey(room, "player", "D")
		thrown := false
		for range 20 {
			if len(eventsOf(tickUpdate(t, room, clock), game_objects.EventJumpPadUsed)) > 0 {
				thrown = true
			}
			if stateNumber(t, player, constants.StateDy) == padThrowDy {
				thrown = true
			}
		}
		return thrown
	},
	// A player that walks into spikes dies
	FeatureSpikes: func(t *testing.T, opts ...RoomOption) bool {
		t.Helper()
		room, clock, player := tileRoom(t, 300, groundY, opts...)
		addSpikes(room, "spikes", 340, groundY)
		pressKey(room, "player", "D")
		for range 40 {
			tickUpdate(t, room, clock)
			if playerDead(t, player) {
				return true
			}
		}
		if x, _, _ := player.Location(); x < 340+tileSize {
			t.Fatalf("the player is at x = %v, want past the spikes", x)
		}
		return false
	},
	// A platform that a player stands on goes
	FeatureCrumblingPlatforms: func(t *testing.T, opts ...RoomOption) bool {
		t.Helper()
		room, clock, _ := tileRoom(t, crumbleMidX, onCrumbleY, opts...)
		crumble := game_objects.NewCrumbleGameObject("crumble", rectAt(crumbleLeft, crumbleTop, crumbleCells*tileSize, tileSize))
		room.addObject(crumble)
		tickUntil(t, room, clock, clock.Now().Add(crumbleGoDelay+2*testTickInterval), nil)
		gone, goesMs := crumbleState(t, crumble)
		if !gone && goesMs != 0 {
			t.Fatalf("the platform is set off at %d and not gone", goesMs)
		}
		return gone || !isSolid(crumble)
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

func TestDisabledFeatures_CrumblingPlatformsTurnedOff_SetOffPlatformStillGoesAndReturns(t *testing.T) {
	t.Parallel()
	room, clock, player := tileRoom(t, crumbleMidX, onCrumbleY)
	crumble := game_objects.NewCrumbleGameObject("crumble", rectAt(crumbleLeft, crumbleTop, crumbleCells*tileSize, tileSize))
	room.addObject(crumble)
	tickUpdate(t, room, clock)
	goesAt := clock.Now().Add(crumbleGoDelay)
	if _, goesMs := crumbleState(t, crumble); goesMs != goesAt.UnixMilli() {
		t.Fatalf("goesMs = %d after the first tick on it, want %d", goesMs, goesAt.UnixMilli())
	}

	// The settings turn crumbling platforms off once the platform is set off
	room.simLock.Lock()
	room.settings.DisabledFeatures = []string{FeatureCrumblingPlatforms}
	room.simLock.Unlock()
	tickUntil(t, room, clock, goesAt, nil)
	if gone, _ := crumbleState(t, crumble); !gone || isSolid(crumble) {
		t.Fatal("the platform that was set off did not go")
	}
	tickUntil(t, room, clock, goesAt.Add(crumbleBackDelay+testTickInterval), nil)
	if gone, goesMs := crumbleState(t, crumble); gone || goesMs != 0 || !isSolid(crumble) {
		t.Fatalf("the platform has gone = %v and goesMs = %d after it went, want it back", gone, goesMs)
	}

	// Back, it is not set off again by a player that stands on it
	placePlayer(room, player, crumbleMidX, onCrumbleY)
	tickUntil(t, room, clock, clock.Now().Add(crumbleGoDelay+2*testTickInterval), nil)
	if gone, goesMs := crumbleState(t, crumble); gone || goesMs != 0 {
		t.Errorf("the platform has gone = %v and goesMs = %d with a player on it, want it solid and not set off", gone, goesMs)
	}
}

func TestDisabledFeatures_TrainingRoom_EveryFeatureOn(t *testing.T) {
	t.Parallel()
	room, clock := newManualClockRoom(t, &TrainingOptions{Enabled: true}, WithDisabledFeatures(FeatureSpikes))
	sideline(t, room)
	player := joinAt(t, room, "player", 300, groundY)
	addSpikes(room, "spikes", 340, groundY)
	pressKey(room, "player", "D")
	runTicks(room, clock, 40*testTickInterval)
	if !playerDead(t, player) {
		t.Error("spikes killed nobody in a training room, which has no settings")
	}
}

func TestHandleCreateGame_DisabledFeatures(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fields map[string]any
		// want are the features off in the room, or nil if the request is refused
		want []string
	}{
		"left out":                  {want: []string{}},
		"empty":                     {fields: map[string]any{"disabledFeatures": []string{}}, want: []string{}},
		"empty in training mode":    {fields: map[string]any{"trainingMode": true, "disabledFeatures": []string{}}, want: []string{}},
		"a hazard in free play":     {fields: map[string]any{"disabledFeatures": []string{"spikes"}}, want: []string{"spikes"}},
		"every one in a match":      {fields: map[string]any{"roundsToWin": 3, "disabledFeatures": []string{"spikes", "awards", "jump_pads", "crumbling_platforms"}}, want: []string{"awards", "crumbling_platforms", "jump_pads", "spikes"}},
		"an unknown name":           {fields: map[string]any{"disabledFeatures": []string{"spikes", "dash"}}},
		"a name of another case":    {fields: map[string]any{"disabledFeatures": []string{"Spikes"}}},
		"a repeated name":           {fields: map[string]any{"disabledFeatures": []string{"spikes", "jump_pads", "spikes"}}},
		"awards without rounds":     {fields: map[string]any{"disabledFeatures": []string{"awards"}}},
		"a hazard in training mode": {fields: map[string]any{"trainingMode": true, "disabledFeatures": []string{"spikes"}}},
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
				"disabledFeatures": []string{"spikes", "awards"},
			},
			want: `{"roomName":"room","roundsToWin":3,"mapRotation":false,"suddenDeath":true,"disabledFeatures":["awards","spikes"]}`,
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
		room, clock := newManualClockRoom(t, nil, WithDisabledFeatures(FeatureSpikes))
		update := tickUpdate(t, room, clock)
		if update.FullUpdate || update.Settings != nil {
			t.Errorf("a tick's update has full = %v and settings %+v, want neither", update.FullUpdate, update.Settings)
		}
		if full := fullUpdate(room); full.Settings == nil || !slices.Equal(full.Settings.DisabledFeatures, []string{FeatureSpikes}) {
			t.Errorf("the full update has settings %+v, want spikes off", full.Settings)
		}
	})

	t.Run("an update keeps the settings it was read with", func(t *testing.T) {
		t.Parallel()
		room, _ := newManualClockRoom(t, nil, WithDisabledFeatures(FeatureSpikes))
		update := fullUpdate(room)
		room.simLock.Lock()
		room.settings.DisabledFeatures[0] = FeatureJumpPads
		room.simLock.Unlock()
		if got := update.Settings.DisabledFeatures; !slices.Equal(got, []string{FeatureSpikes}) {
			t.Errorf("the update has disabledFeatures %v after the room's changed, want [spikes]", got)
		}
	})
}
