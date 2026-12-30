package quest

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

func savedBy(t *testing.T, room *testRoom) string {
	t.Helper()
	document, err := room.rules.Save()
	if err != nil {
		t.Fatal(err)
	}
	return string(document)
}

// loadedRoom returns a new room on a map with a saved state.
func loadedRoom(t *testing.T, gameMap game_maps.Map, document string) *testRoom {
	t.Helper()
	room := roomOn(t, engine.Options{}, gameMap)
	if err := room.rules.Load(json.RawMessage(document)); err != nil {
		t.Fatal(err)
	}
	return room
}

// Whatever heroes do, the rules say so when what they save has changed, and only then. Now and then the game
// goes on in a new room from what was saved, which holds the same.
func TestSave_RandomRun_ChangedIsRightAndLoadGivesTheSame(t *testing.T) {
	t.Parallel()
	const ticks = 4000
	rows := with(with(with(with(empty(16, 10), 3, 3, '@'), 5, 3, 'L'), 5, 5, 'W'), 12, 3, 'C')
	rows = with(rows, 12, 7, 'C')
	room := newTestRoom(t, engine.Options{}, rows...)
	script := rand.New(rand.NewSource(1)) //nolint:gosec // G404: the test needs repeatable draws
	names := []string{"ann", "ben", "", "nul\x00"}
	heroes := make(map[string]*Actor)
	last := savedBy(t, room)
	changes, same, loads := 0, 0, 0
	for i := range ticks {
		name := names[script.Intn(len(names))]
		hero := heroes[name]
		switch script.Intn(9) {
		case 0:
			if hero == nil {
				heroes[name] = room.join(name)
			} else if script.Intn(4) == 0 {
				room.leave(name)
				delete(heroes, name)
			}
		case 1, 2:
			if hero != nil && !hero.dead {
				item := room.rules.items[script.Intn(2)]
				room.put(hero, item.x, item.y)
				room.pickup(hero)
			}
		case 3, 4:
			if hero != nil {
				room.equip(hero, []string{"", room.rules.items[script.Intn(2)].GetID()}[script.Intn(2)])
			}
		case 5:
			if hero != nil {
				room.drop(hero, room.rules.items[script.Intn(2)].GetID())
			}
		case 6:
			if hero != nil && !hero.dead {
				checkpoint := room.rules.checkpoints[script.Intn(2)]
				room.put(hero, checkpoint.x, checkpoint.y)
			}
		case 7:
			if hero != nil && script.Intn(4) == 0 {
				hero.health = 0
			}
		case 8:
			if script.Intn(20) == 0 {
				room = loadedRoom(t, room.gameMap, last)
				clear(heroes)
				loads++
			}
		}
		room.run(tick)

		said := room.rules.Changed()
		now := savedBy(t, room)
		if said != (now != last) {
			t.Fatalf("tick %d: Changed is %v, with\n%s\nafter\n%s", i, said, now, last)
		}
		if room.rules.Changed() {
			t.Fatalf("tick %d: Changed is true right after Save", i)
		}
		if said {
			changes++
		} else {
			same++
		}
		if loaded := savedBy(t, loadedRoom(t, room.gameMap, now)); loaded != now {
			t.Fatalf("tick %d: a room loaded from\n%s\nsaves\n%s", i, now, loaded)
		}
		last = now
	}
	if changes < 100 || same < 100 || loads < 10 {
		t.Errorf("%d changes, %d ticks without and %d loads, which is too few to show anything", changes, same, loads)
	}
}

func TestLoad_Refused(t *testing.T) {
	t.Parallel()
	const bow = `{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30}`
	for name, tt := range map[string]struct{ document, want string }{
		"no JSON":            {`{`, "cannot be read"},
		"other version":      {`{"version": 2, "items": "new"}`, "unknown format 2"},
		"wrong type":         {`{"version": 1, "items": 3}`, "cannot be read"},
		"unknown kind":       {`{"version": 1, "items": [{"id": "item-1-1", "kind": "wand", "x": 1, "y": 1}]}`, `"wand"`},
		"no place":           {`{"version": 1, "items": [{"id": "item-1-1", "kind": "bow", "x": 1e300, "y": 1}]}`, "no place"},
		"one item twice":     {`{"version": 1, "items": [` + bow + `, ` + bow + `]}`, "twice"},
		"unknown checkpoint": {`{"version": 1, "heroes": {"ann": {"checkpoint": "checkpoint-9-9"}}}`, "checkpoint-9-9"},
		"item not held":      {`{"version": 1, "items": [` + bow + `], "heroes": {"ann": {"equipped": "item-1-1"}}}`, "item-1-1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room := newTestRoom(t, engine.Options{}, with(empty(10, 8), 3, 3, '@')...)
			if err := room.rules.Load(json.RawMessage(tt.document)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load = %v, want an error with %q", err, tt.want)
			}
		})
	}
}
