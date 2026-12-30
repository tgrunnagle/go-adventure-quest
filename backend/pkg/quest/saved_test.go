package quest

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// savedBy returns all that the rules would save now: the zone, and what each hero has, also those that are away.
func savedBy(t *testing.T, room *testRoom) string {
	t.Helper()
	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	heroes := make(map[string]json.RawMessage)
	for name, hero := range room.saved {
		heroes[name] = hero
	}
	for _, a := range room.rules.actors {
		if a.brain == nil {
			hero, err := room.rules.saveHero(a)
			if err != nil {
				t.Fatal(err)
			}
			if delete(heroes, a.username); hero != nil {
				heroes[a.username] = hero
			}
		}
	}
	all, err := json.Marshal(engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{room.gameMap.GetType(): zone}, Heroes: heroes})
	if err != nil {
		t.Fatal(err)
	}
	return string(all)
}

// loadedRoom returns a new room on a map with a saved state.
func loadedRoom(t *testing.T, gameMap game_maps.Map, document string) *testRoom {
	t.Helper()
	var state engine.WorldState
	if err := json.Unmarshal([]byte(document), &state); err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, engine.Options{}, gameMap)
	if err := room.rules.Load(state.Zones[gameMap.GetType()]); err != nil {
		t.Fatal(err)
	}
	for name, hero := range state.Heroes {
		room.saved[name] = hero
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
	itemIDs := []string{room.rules.items[0].GetID(), room.rules.items[1].GetID()}
	anyItem := func() *Item {
		if len(room.rules.items) == 0 {
			return nil // All are with heroes who are away
		}
		return room.rules.items[script.Intn(len(room.rules.items))]
	}
	heroes := make(map[string]*Actor)
	last := savedBy(t, room)
	changed, same, loads := 0, 0, 0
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
				if item := anyItem(); item != nil {
					room.put(hero, item.x, item.y)
				}
				room.pickup(hero)
			}
		case 3, 4:
			if hero != nil {
				room.equip(hero, []string{"", itemIDs[script.Intn(2)]}[script.Intn(2)])
			}
		case 5:
			if hero != nil {
				room.drop(hero, itemIDs[script.Intn(2)])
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

		now := savedBy(t, room)
		changes := room.save()
		said := !changes.IsEmpty()
		if said != (now != last) {
			t.Fatalf("tick %d: Save says that something has changed: %v, with\n%s\nafter\n%s", i, said, now, last)
		}
		if !room.save().IsEmpty() {
			t.Fatalf("tick %d: something has changed right after Save", i)
		}
		if zone := json.RawMessage(nil); changes.Zone != nil {
			if zone, _ = room.rules.SaveZone(); string(zone) != string(changes.Zone) {
				t.Fatalf("tick %d: Save returns the zone\n%s\nand SaveZone\n%s", i, changes.Zone, zone)
			}
		}
		if said {
			changed++
		} else {
			same++
		}
		if loaded := savedBy(t, loadedRoom(t, room.gameMap, now)); loaded != now {
			t.Fatalf("tick %d: a room loaded from\n%s\nsaves\n%s", i, now, loaded)
		}
		last = now
	}
	if changed < 100 || same < 100 || loads < 10 {
		t.Errorf("%d changes, %d ticks without and %d loads, which is too few to show anything", changed, same, loads)
	}
}

// A world that the server cannot play is refused, and the error says why.
func TestCheckWorld_Refused(t *testing.T) {
	t.Parallel()
	const bow = `{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30}`
	for name, tt := range map[string]struct{ zone, hero, want string }{
		"no JSON":            {`{`, "", "cannot be read"},
		"other version":      {`{"version": 3, "items": "new"}`, "", "unknown format 3"},
		"wrong type":         {`{"version": 2, "items": 3}`, "", "cannot be read"},
		"unknown kind":       {`{"version": 2, "items": [{"id": "item-1-1", "kind": "wand", "x": 1, "y": 1}]}`, "", `"wand"`},
		"no place":           {`{"version": 2, "items": [{"id": "item-1-1", "kind": "bow", "x": 1e300, "y": 1}]}`, "", "no place"},
		"one item twice":     {`{"version": 2, "items": [` + bow + `, ` + bow + `]}`, "", "twice"},
		"hero of version 3":  {"", `{"version": 3}`, "unknown format 3"},
		"hero, unknown kind": {"", `{"version": 2, "items": [{"id": "item-1-1", "kind": "wand"}]}`, `"wand"`},
		"held and lying":     {`{"version": 2, "items": [` + bow + `]}`, `{"version": 2, "items": [{"id": "item-1-1", "kind": "bow"}]}`, "twice"},
		"unknown checkpoint": {"", `{"version": 2, "zone": "vale", "checkpoint": "checkpoint-1-1"}`, "checkpoint-1-1"},
		"unknown zone":       {"", `{"version": 2, "zone": "sea", "checkpoint": "checkpoint-1-1"}`, `"sea"`},
		"item not held":      {`{"version": 2, "items": [` + bow + `]}`, `{"version": 2, "equipped": "item-1-1"}`, "item-1-1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := &engine.WorldState{Zones: make(map[game_maps.MapType]json.RawMessage), Heroes: make(map[string]json.RawMessage)}
			if tt.zone != "" {
				state.Zones[MapVale] = json.RawMessage(tt.zone)
			}
			if tt.hero != "" {
				state.Heroes["ANN"] = json.RawMessage(tt.hero)
			}
			if err := (Quest{}).CheckWorld(Quest{}.Maps(), state); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("CheckWorld = %v, want an error with %q", err, tt.want)
			}
		})
	}
}

// A state of format 1 is split into its zone and its heroes, with all that it had.
func TestSplitWorld(t *testing.T) {
	t.Parallel()
	split, err := Quest{}.SplitWorld(MapVale, json.RawMessage(`{"version": 1,
		"items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 40, "holder": "ANN"}, {"id": "item-2-2", "kind": "bow", "x": 50, "y": 60},
			{"id": "item-3-3", "kind": "longsword", "x": 70, "y": 80, "holder": ""}],
		"heroes": {"ANN": {"checkpoint": "checkpoint-8-8", "equipped": "item-1-1"}, "BEN": {"checkpoint": "checkpoint-8-8"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(split.Zones[MapVale]), `{"version":2,"items":[{"id":"item-2-2","kind":"bow","x":50,"y":60}]}`; got != want || len(split.Zones) != 1 {
		t.Errorf("the zone is %s, want %s", got, want)
	}
	for name, want := range map[string]string{
		"ANN": `{"version":2,"zone":"vale","checkpoint":"checkpoint-8-8","items":[{"id":"item-1-1","kind":"bow"}],"equipped":"item-1-1"}`,
		"BEN": `{"version":2,"zone":"vale","checkpoint":"checkpoint-8-8"}`,
		"":    `{"version":2,"items":[{"id":"item-3-3","kind":"longsword"}]}`,
	} {
		if got := string(split.Heroes[name]); got != want {
			t.Errorf("%q has %s, want %s", name, got, want)
		}
	}
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), split); err != nil {
		t.Errorf("the split world is refused: %v", err)
	}
	if _, err := (Quest{}).SplitWorld(MapVale, json.RawMessage(`{"version": 4}`)); err == nil || !strings.Contains(err.Error(), "unknown format 4") {
		t.Errorf("a state of format 4 gives the error %v", err)
	}
}
