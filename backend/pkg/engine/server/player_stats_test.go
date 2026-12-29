package server

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"
)

// The APIs that send player stats send these keys, which bot2 and the client read.
func TestStats_KeysSent(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	// keysOf decodes body and returns the keys of the stats of the first player in the
	// playerStats of what pick returns
	keysOf := func(t *testing.T, body []byte, pick func(raw map[string]json.RawMessage) json.RawMessage) []string {
		t.Helper()
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			t.Fatalf("decode %s: %v", body, err)
		}
		var playerStats map[string]map[string]json.RawMessage
		if err := json.Unmarshal(pick(raw), &playerStats); err != nil {
			t.Fatalf("decode playerStats of %s: %v", body, err)
		}
		stats, ok := playerStats[pair.firstID]
		if !ok {
			t.Fatalf("no stats of %s in %s", pair.firstID, body)
		}
		return slices.Sorted(maps.Keys(stats))
	}

	tests := []struct {
		name string
		body func(t *testing.T) []byte
		pick func(raw map[string]json.RawMessage) json.RawMessage
		want []string
	}{
		{
			name: "training step API",
			body: func(t *testing.T) []byte {
				t.Helper()
				rr, _ := postStep(t, s, TrainingStepRequest{TicksPerStep: 1, Rooms: []TrainingStepRoomRequest{pair.entry(nil)}})
				return rr.Body.Bytes()
			},
			pick: func(raw map[string]json.RawMessage) json.RawMessage {
				var rooms []map[string]json.RawMessage
				_ = json.Unmarshal(raw["rooms"], &rooms)
				if len(rooms) != 1 {
					return nil
				}
				return rooms[0]["playerStats"]
			},
			want: []string{"arrowPickups", "arrowsShot", "catches", "dashes", "deaths", "kills", "stompKills"},
		},
		{
			name: "room stats API",
			body: func(t *testing.T) []byte {
				t.Helper()
				rr := doJSON(t, s.HandleGetRoomStats, http.MethodGet,
					"/api/rooms/"+pair.room.ID+"/stats?playerToken="+pair.firstToken, nil, nil)
				if rr.Code != http.StatusOK {
					t.Fatalf("status %d, body %s", rr.Code, rr.Body.String())
				}
				return rr.Body.Bytes()
			},
			pick: func(raw map[string]json.RawMessage) json.RawMessage { return raw["playerStats"] },
			want: []string{"playerId", "playerName", "stats"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keysOf(t, tt.body(t), tt.pick); !slices.Equal(got, tt.want) {
				t.Errorf("keys %v, want %v", got, tt.want)
			}
		})
	}
}

// The archery keeps the statistics of a player who left the room.
func TestRoomStats_PlayerLeft_StillListed(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	pair := newSteppedPair(t, s, nil)
	pair.room.RemovePlayer(pair.secondID)

	rr := doJSON(t, s.HandleGetRoomStats, http.MethodGet, "/api/rooms/"+pair.room.ID+"/stats", nil, map[string]string{"X-Player-Token": pair.firstToken})
	var stats GetRoomStatsHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode %s: %v", rr.Body.String(), err)
	}
	if len(stats.PlayerStats) != 2 || stats.PlayerStats[pair.firstID] == nil || stats.PlayerStats[pair.secondID] == nil {
		t.Errorf("the statistics are %s, want those of both players", rr.Body.String())
	}
}
