package quest

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
)

// savedBy returns all that the rules would save now: the zone, and what each hero has, also those that are away.
func savedBy(t *testing.T, room *testRoom) string {
	t.Helper()
	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	heroes := make(map[engine.Owner]json.RawMessage)
	for owner, hero := range room.saved {
		heroes[owner] = hero
	}
	for _, a := range room.rules.actors {
		if a.brain == nil {
			hero, err := room.rules.saveHero(a)
			if err != nil {
				t.Fatal(err)
			}
			if delete(heroes, a.owner()); hero != nil {
				heroes[a.owner()] = hero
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
	for owner, hero := range state.Heroes {
		room.saved[owner] = hero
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
	names := []string{"ann", "ben", "", "nul\x00", "account 1", "account 2"}
	itemIDs := []string{room.rules.items[0].GetID(), room.rules.items[1].GetID()}
	anyItem := func() *Item {
		if len(room.rules.items) == 0 {
			return nil // All are with heroes who are away
		}
		return room.rules.items[script.Intn(len(room.rules.items))]
	}
	heroes := make(map[string]*Actor)
	// Who has an account joins under a name that may be another one each time, and that others have too
	join := func(name string) *Actor {
		if !strings.HasPrefix(name, "account") {
			return room.join(name)
		}
		username := []string{"cleo", "dan"}[script.Intn(2)]
		return room.enter(engine.Join{PlayerID: name, Name: username, Username: username, Account: name})
	}
	last := savedBy(t, room)
	changed, same, loads, mostXP, mostSpent, mostRanks, assigned := 0, 0, 0, 0, 0, 0, 0
	for i := range ticks {
		name := names[script.Intn(len(names))]
		hero := heroes[name]
		switch script.Intn(13) {
		case 0:
			if hero == nil {
				heroes[name] = join(name)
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
			if hero != nil {
				hero.gain(script.Intn(4000)) // Often nothing in the end, when it has all that there is
			}
		case 9:
			if hero != nil {
				// One each tick, since two that end where they began count as a change too
				room.act(hero, types.Action{
					Type:   []string{"raise", "raise", "lower", "resetAttributes"}[script.Intn(4)],
					Target: levels.Attributes[script.Intn(len(levels.Attributes))].ID,
				})
			}
		case 10:
			if hero != nil {
				room.act(hero, types.Action{
					Type:   []string{"learn", "learn", "learn", "learn", "unlearn", "resetSkills"}[script.Intn(6)],
					Target: levels.skills[script.Intn(len(levels.skills))].ID,
				})
			}
		case 11:
			if script.Intn(20) == 0 {
				room = loadedRoom(t, room.gameMap, last)
				clear(heroes)
				loads++
			}
		case 12:
			if hero != nil {
				before := hero.slots
				room.act(hero, types.Action{
					Type: "assign", Slot: 1 + script.Intn(slotCount), Target: []string{"", "bash", "heavy", "challenge"}[script.Intn(4)],
				})
				if hero.slots != before {
					assigned++
				}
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
		if hero != nil {
			mostXP = max(mostXP, hero.xp)
			mostSpent = max(mostSpent, levels.points(levels.level(hero.xp))-hero.freePoints())
			mostRanks = max(mostRanks, levels.skillPoints(levels.level(hero.xp))-hero.freeSkillPoints())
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
	if mostXP != levels.most() {
		t.Errorf("no hero had more than %d experience, want one with all of it", mostXP)
	}
	if mostSpent < 5 || mostRanks < 5 {
		t.Errorf("no hero has spent more than %d attribute points or %d skill points", mostSpent, mostRanks)
	}
	if assigned < 20 {
		t.Errorf("only %d changes of the slots", assigned)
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
		"other version":      {`{"version": 2, "items": "new"}`, "", "unknown format 2"},
		"wrong gates":        {`{"version": 14, "items": [], "openGates": "all"}`, "", "cannot be read"},
		"wrong bosses":       {`{"version": 14, "items": [], "bossesLeft": "all"}`, "", "cannot be read"},
		"wrong type":         {`{"version": 14, "items": 3}`, "", "cannot be read"},
		"unknown kind":       {`{"version": 14, "items": [{"id": "item-1-1", "kind": "wand", "x": 1, "y": 1}]}`, "", `"wand"`},
		"no place":           {`{"version": 14, "items": [{"id": "item-1-1", "kind": "bow", "x": 1e300, "y": 1}]}`, "", "no place"},
		"one item twice":     {`{"version": 14, "items": [` + bow + `, ` + bow + `]}`, "", "twice"},
		"later version":      {`{"version": 15, "items": "new"}`, "", "unknown format 15"},
		"later hero":         {"", `{"version": 15}`, "unknown format 15"},
		"less than no xp":    {"", `{"version": 14, "xp": -1}`, "experience"},
		"hero of version 2":  {"", `{"version": 2}`, "unknown format 2"},
		"hero, unknown kind": {"", `{"version": 14, "items": [{"id": "item-1-1", "kind": "wand"}]}`, `"wand"`},
		"held and lying":     {`{"version": 14, "items": [` + bow + `]}`, `{"version": 14, "items": [{"id": "item-1-1", "kind": "bow"}]}`, "twice"},
		"unknown checkpoint": {"", `{"version": 14, "zone": "vale", "checkpoint": "checkpoint-1-1"}`, "checkpoint-1-1"},
		"unknown zone":       {"", `{"version": 14, "zone": "sea", "checkpoint": "checkpoint-1-1"}`, `"sea"`},
		"item not held":      {`{"version": 14, "items": [` + bow + `]}`, `{"version": 14, "equipped": "item-1-1"}`, "item-1-1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := &engine.WorldState{Zones: make(map[game_maps.MapType]json.RawMessage), Heroes: make(map[engine.Owner]json.RawMessage)}
			if tt.zone != "" {
				state.Zones[MapVale] = json.RawMessage(tt.zone)
			}
			if tt.hero != "" {
				state.Heroes[engine.Owner{Username: "ANN"}] = json.RawMessage(tt.hero)
			}
			if err := (Quest{}).CheckWorld(Quest{}.Maps(), state); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("CheckWorld = %v, want an error with %q", err, tt.want)
			}
		})
	}
}

// A saved fact that no file has any more does not keep the world from opening, and is saved again.
func TestLoad_UnknownFact(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	room = loadedRoom(t, room.gameMap, `{"Zones": {"test": {"version": 14, "items": []}}, "Heroes": {"username:ANN": {"version": 14, "facts": ["gone-fact"]}}}`)
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
		t.Errorf("the world is refused: %v", err)
	}
	hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
	room.run(tick)
	hero.xp, hero.hasChanged = 50, true
	room.save()
	if got, want := string(room.saved[engine.Owner{Username: "ANN"}]), `{"version":14,"xp":50,"facts":["gone-fact"]}`; got != want {
		t.Errorf("the hero is saved as %s, want %s", got, want)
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
	if got, want := string(split.Zones[MapVale]), `{"version":14,"items":[{"id":"item-2-2","kind":"bow","x":50,"y":60}]}`; got != want || len(split.Zones) != 1 {
		t.Errorf("the zone is %s, want %s", got, want)
	}
	for name, want := range map[string]string{
		"ANN": `{"version":14,"zone":"vale","checkpoint":"checkpoint-8-8","items":[{"id":"item-1-1","kind":"bow"}],"equipped":"item-1-1"}`,
		"BEN": `{"version":14,"zone":"vale","checkpoint":"checkpoint-8-8"}`,
		"":    `{"version":14,"items":[{"id":"item-3-3","kind":"longsword"}]}`,
	} {
		if got := string(split.Heroes[engine.Owner{Username: name}]); got != want {
			t.Errorf("%q has %s, want %s", name, got, want)
		}
	}
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), split); err != nil {
		t.Errorf("the split world is refused: %v", err)
	}
	if _, err := (Quest{}).SplitWorld(MapVale, json.RawMessage(`{"version": 15}`)); err == nil || !strings.Contains(err.Error(), "unknown format 15") {
		t.Errorf("a state of format 15 gives the error %v", err)
	}
}

// A state of format 2, whose heroes may have accounts, is split with all that it had. Read as the state
// of a zone, it is refused.
func TestSplitWorld_Accounts(t *testing.T) {
	t.Parallel()
	const document = `{"version": 2,
		"items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 40, "holder": {"account": "a"}}, {"id": "item-2-2", "kind": "bow", "x": 50, "y": 60},
			{"id": "item-3-3", "kind": "longsword", "x": 70, "y": 80, "holder": {"username": "ANN"}}, {"id": "item-4-4", "kind": "bow", "x": 70, "y": 80, "holder": {}}],
		"heroes": [{"account": "a", "username": "ANN", "checkpoint": "checkpoint-8-8", "equipped": "item-1-1"}, {"username": "ANN"}, {}]}`
	split, err := Quest{}.SplitWorld(MapVale, json.RawMessage(document))
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(split)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"Zones":{"vale":{"version":14,"items":[{"id":"item-2-2","kind":"bow","x":50,"y":60}]}},"Heroes":{` +
		`"account:a":{"version":14,"username":"ANN","zone":"vale","checkpoint":"checkpoint-8-8","items":[{"id":"item-1-1","kind":"bow"}],"equipped":"item-1-1"},` +
		`"username:":{"version":14,"items":[{"id":"item-4-4","kind":"bow"}]},` +
		`"username:ANN":{"version":14,"items":[{"id":"item-3-3","kind":"longsword"}]}}}`
	if string(got) != want {
		t.Errorf("the split world is\n%s\nwant\n%s", got, want)
	}
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), split); err != nil {
		t.Errorf("the split world is refused: %v", err)
	}
	var again engine.WorldState
	if err := json.Unmarshal(got, &again); err != nil || !reflect.DeepEqual(&again, split) {
		t.Errorf("read again it is %v, %v", again, err)
	}
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{MapVale: json.RawMessage(document)}}); err == nil {
		t.Error("the state of a whole world is taken for that of a zone")
	}
}

// A state of a world of one room that makes no sense is refused, and the error does not say whose hero it is.
func TestSplitWorld_Refused(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ document, want string }{
		"no JSON":           {`{`, "cannot be read"},
		"wrong type":        {`{"version": 1, "items": 3}`, "cannot be read"},
		"wrong type in 2":   {`{"version": 2, "heroes": {}}`, "cannot be read"},
		"one account twice": {`{"version": 2, "heroes": [{"account": "subject", "username": "ann"}, {"account": "subject", "username": "ben"}]}`, "a hero twice"},
		"no holder":         {`{"version": 2, "items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30, "holder": {"account": "subject"}}]}`, "item-1-1"},
		"that of a zone":    {`{"version": 14, "items": []}`, "unknown format 14"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := (Quest{}).SplitWorld(MapVale, json.RawMessage(tt.document)); err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "subject") {
				t.Errorf("SplitWorld = %v, want an error with %q and without the account", err, tt.want)
			}
		})
	}
}
