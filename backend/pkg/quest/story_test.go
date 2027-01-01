package quest

import (
	"encoding/json"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// saves lets another zone of the world of a room have saved a document, as a change of it if isNew.
func (r *testRoom) saves(zone game_maps.MapType, document string, isNew bool) {
	r.savedZones = map[game_maps.MapType]json.RawMessage{zone: json.RawMessage(document)}
	if isNew {
		r.zonesRevision++
	}
}

const (
	fallenWarden = `{"version":11,"items":[],"bossesLeft":["warden"]}`
	nobodyFallen = `{"version":11,"items":[]}`
)

// AC1.3: as long as no zone has saved anything else, the rules do not read what the zones have saved, whatever heroes do:
// here that would tell them that nobody has fallen. TestWorld_SavedZones shows that the number stands still meanwhile. no
// e2e because a player does not notice it.
func TestFallen_ReadsOnlyChanges(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	hero := room.join("ann")
	room.join("ben")
	room.saves(MapCrypt, fallenWarden, true)
	if room.run(tick); !room.rules.hasFallen("warden") {
		t.Fatal("the rules do not know that the Warden has fallen in the Crypt")
	}
	room.saves(MapCrypt, nobodyFallen, false)
	for i := range 1000 {
		if i%100 == 0 {
			room.leave("ben")
			room.join("ben")
		}
		hero.gain(1)
		if room.run(tick); !room.rules.hasFallen("warden") {
			t.Fatalf("in tick %d the rules have read what the zones saved", i)
		}
		if changes := room.save(); changes.Zone != nil || len(changes.Heroes) == 0 {
			t.Fatalf("in tick %d the changes are %+v, want some of heroes only", i, changes)
		}
	}
	room.saves(MapCrypt, nobodyFallen, true)
	if room.run(tick); room.rules.hasFallen("warden") {
		t.Error("the rules have not read what a zone saved anew")
	}
	// Its own zone it knows better than what that saved last
	room.saves(room.gameMap.GetType(), fallenWarden, true)
	if room.run(time.Second); room.rules.hasFallen("warden") {
		t.Error("the rules have read what their own zone saved")
	}
}
