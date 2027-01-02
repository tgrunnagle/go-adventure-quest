package quest

import (
	"encoding/json"
	"fmt"
	"testing"
	"testing/fstest"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// The places of the two fires of the zone "test" of travelRoom.
const (
	westFire, eastFire, homeFire = "checkpoint-10-10", "checkpoint-30-10", "checkpoint-home-30-5"

	westX, eastX, fireY = 210.0, 610.0, 210.0
)

// travelRoom returns a room with two fires and a passage right between them, at (410, 210). The room is the zone "test" of a
// world that begins in the zone "home", which has a fire too, or with isHome it is that zone. Cells that are marked come on
// top.
func travelRoom(t *testing.T, isHome bool, marks map[[2]int]byte) *testRoom {
	t.Helper()
	layout := func(marks ...map[[2]int]byte) *fstest.MapFile {
		rows := with(empty(40, 30), 20, 20, '@')
		for _, some := range marks {
			for at, cell := range some {
				rows = with(rows, at[0], at[1], cell)
			}
		}
		var data []byte
		for _, row := range rows {
			data = append(append(data, row...), '\n')
		}
		return &fstest.MapFile{Data: data}
	}
	metadata := func(name, prefix, passage string) *fstest.MapFile {
		return &fstest.MapFile{Data: fmt.Appendf(nil, `{"map_name": %[1]q, "layout_file": "%[1]s.txt", "view_size": {"x": 40, "y": 30}, "screen_size": {"x": 10, "y": 8},
			"id_prefix": %[2]q, "spawn_indices": [{"x": 20, "y": 20}], "passages": [%[3]s]}`, name, prefix, passage)}
	}
	catalog := game_maps.NewCatalog(fstest.MapFS{
		"test.txt":  layout(map[[2]int]byte{{10, 10}: 'C', {30, 10}: 'C'}, marks),
		"test.json": metadata("test", "", `{"id": "mid", "cell": {"x": 20, "y": 10}, "to": {"map": "home", "passage": "a"}, "arrival": {"x": 20, "y": 13}}`),
		"home.txt":  layout(map[[2]int]byte{{30, 5}: 'C'}),
		"home.json": metadata("home", "home", `{"id": "a", "cell": {"x": 5, "y": 25}, "to": {"map": "test", "passage": "mid"}, "arrival": {"x": 8, "y": 25}}`),
	})
	test, err := catalog.Load("test")
	if err != nil {
		t.Fatal(err)
	}
	home, err := catalog.Load("home")
	if err != nil {
		t.Fatal(err)
	}
	if isHome {
		test, home = home, test
	}
	room := roomOn(t, engine.Options{}, test)
	room.passages, room.first, room.otherMaps = test.GetPassages(), "home", []game_maps.Map{home}
	room.rules = Quest{}.NewRuleset(room).(*rules)
	return room
}

// A hero keeps every fire that it touches, in the order in which it first did, and says so once. It comes back with them,
// but not with one that no map has any more.
func TestFires_Touched(t *testing.T) {
	t.Parallel()
	room := travelRoom(t, false, nil)
	hero := room.join("ann")
	for _, tt := range []struct {
		x       float64
		want    string
		changes bool
	}{
		{westX + CheckpointTouchPx + 1, "", false},
		{westX + CheckpointTouchPx, westFire, true},
		{westX, westFire, false},
		{eastX, westFire + "," + eastFire, true},
		{westX, westFire + "," + eastFire, true}, // Its checkpoint is another one again
		{westX, westFire + "," + eastFire, false},
	} {
		room.save()
		room.put(hero, tt.x, fireY)
		room.run(tick)
		if got := hero.GetState()[StateFires]; got != tt.want {
			t.Fatalf("at x = %v the hero has the fires %q, want %q", tt.x, got, tt.want)
		}
		if hero.hasChanged != tt.changes {
			t.Errorf("at x = %v it is to be saved: %v, want %v", tt.x, hero.hasChanged, tt.changes)
		}
	}

	room.saved[engine.Owner{Username: "ben"}] = json.RawMessage(`{"version": 13, "zone": "test", "checkpoint": "` + westFire + `", "fires": [
		{"zone": "home", "id": "` + homeFire + `"}, {"zone": "test", "id": "checkpoint-1-1"}, {"zone": "gone", "id": "` + eastFire + `"}, {"zone": "test", "id": "` + westFire + `"}]}`)
	ben := room.join("ben")
	if got := ben.GetState()[StateFires]; got != homeFire+","+westFire {
		t.Errorf("the hero comes back with the fires %q, want the two that the world has", got)
	}

	room.rules.Reset()
	if got := hero.GetState()[StateFires]; got != "" {
		t.Errorf("after a reset the hero has the fires %q, want none", got)
	}
}

// checkFires checks that each fire of a shipped map has one name, which no other fire of its map has.
func checkFires(t *testing.T, room *testRoom, metadata *game_maps.MapMetadata) {
	t.Helper()
	names, isNamed := make(map[string]bool), make(map[string]bool)
	for _, named := range metadata.Fires {
		id := metadata.FireID(named)
		if named.Name == "" || names[named.Name] || isNamed[id] {
			t.Errorf("%s has the name %q, want one of its own", id, named.Name)
		}
		names[named.Name], isNamed[id] = true, true
	}
	for _, checkpoint := range room.rules.checkpoints {
		if !isNamed[checkpoint.GetID()] {
			t.Errorf("%s has no name in the file of its map", checkpoint.GetID())
		}
		delete(isNamed, checkpoint.GetID())
	}
	if len(isNamed) != 0 {
		t.Errorf("there are names for %v, where no fire is", isNamed)
	}
}
