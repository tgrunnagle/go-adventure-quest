package quest

import (
	"math"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
)

// passageRoom returns a room with two passages: the west one at (110, 210), where one arrives at (110, 210) too, and
// the east one at (510, 210), where one arrives at (550, 210). The room is the zone "test" of a world that begins
// in the zone "home".
func passageRoom(t *testing.T) *testRoom {
	t.Helper()
	rows := with(with(empty(40, 30), 20, 20, '@'), 30, 25, 'C')
	metadata := func(passages, spawn string) []byte {
		return []byte(`{"map_name": "Test", "layout_file": "test.txt", "view_size": {"x": 40, "y": 30}, "screen_size": {"x": 10, "y": 8},
			"spawn_indices": [` + spawn + `], "passages": [` + passages + `]}`)
	}
	var layout []byte
	for _, row := range rows {
		layout = append(append(layout, row...), '\n')
	}
	catalog := game_maps.NewCatalog(fstest.MapFS{
		"test.txt": {Data: layout},
		"test.json": {Data: metadata(`{"id": "west", "cell": {"x": 5, "y": 10}, "to": {"map": "home", "passage": "a"}, "arrival": {"x": 5, "y": 10}},
			{"id": "east", "cell": {"x": 25, "y": 10}, "to": {"map": "home", "passage": "b"}, "arrival": {"x": 27, "y": 10}}`, `{"x": 20, "y": 20}`)},
		"home.json": {Data: metadata(`{"id": "a", "to": {"map": "test", "passage": "west"}}, {"id": "b", "to": {"map": "test", "passage": "east"}}`, `{"x": 1, "y": 1}`)},
	})
	gameMap, err := catalog.Load("test")
	if err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, engine.Options{}, gameMap)
	room.passages, room.first = gameMap.GetPassages(), "home"
	room.rules = Quest{}.NewRuleset(room).(*rules)
	return room
}

// departures lets a tick pass and returns who is to leave in it.
func (r *testRoom) departures() []engine.Departure {
	r.clock.Advance(tick)
	return r.rules.AfterTick(r.objects).Departures
}

// A hero within 24 px of a passage goes through it, and one that is further away does not.
func TestPassage_Touched(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		x, y float64
		to   string
	}{{110 + PassageTouchPx, 210, "a"}, {110 + PassageTouchPx + 0.5, 210, ""}, {510, 210 - PassageTouchPx, "b"}, {300, 210, ""}} {
		room := passageRoom(t)
		hero := room.join("ann")
		room.put(hero, tt.x, tt.y)
		got := room.departures()
		if tt.to == "" {
			if len(got) != 0 {
				t.Errorf("at (%v, %v) the hero leaves by %+v", tt.x, tt.y, got)
			}
			continue
		}
		if len(got) != 1 || got[0].PlayerID != "ann" || got[0].To != "home" || got[0].Passage != tt.to {
			t.Errorf("at (%v, %v) there are the departures %+v, want ann to passage %q of home", tt.x, tt.y, got, tt.to)
		}
	}
}

// A hero does not get past a passage in a long tick, as after a moment in which the server stood still.
func TestPassage_TouchedInALongTick(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		x, y float64
		key  string
		to   string
	}{{430, 210, "D", "b"}, {590, 210, "A", "b"}, {510, 130, "S", "b"}, {430, 210 + PassageTouchPx + 1, "D", ""}} {
		room := passageRoom(t)
		hero := room.join("ann")
		room.put(hero, tt.x, tt.y)
		room.key(hero, tt.key, true)
		room.clock.Advance(time.Second)
		got := room.rules.AfterTick(room.objects).Departures
		if room.rules.passageBetween(hero.x, hero.y, hero.x, hero.y) != nil {
			t.Fatalf("the hero stops at (%v, %v) on the passage, want past it", hero.x, hero.y)
		}
		if tt.to == "" {
			if len(got) != 0 {
				t.Errorf("from (%v, %v) with %s the hero leaves by %+v", tt.x, tt.y, tt.key, got)
			}
		} else if len(got) != 1 || got[0].Passage != tt.to {
			t.Errorf("from (%v, %v) with %s there are the departures %+v, want one to passage %q", tt.x, tt.y, tt.key, got, tt.to)
		}
	}
}

// AC1.5: whoever arrives on a passage does not go back at once, also if it stands still, attacks or rolls there,
// and does once it has been off all passages. no e2e because it is about single ticks.
func TestPassage_NotBackAtOnce(t *testing.T) {
	t.Parallel()
	room := passageRoom(t)
	hero := room.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Passage: "west"}})
	if hero.distanceTo(110, 210) > SpawnSpacingPx+1 || hero.dead {
		t.Fatalf("the hero arrives at (%v, %v), want beside the passage", hero.x, hero.y)
	}
	room.put(hero, 110, 210)
	stays := func(what string, d time.Duration) {
		t.Helper()
		for range d / tick {
			if got := room.departures(); len(got) != 0 {
				t.Fatalf("%s: the hero goes through again: %+v", what, got)
			}
		}
	}
	stays("standing", 2*time.Second)
	room.key(hero, "SPACE", true)
	stays("attacking", time.Second)
	// To the other passage without a tick in between: it was not off all of them
	room.put(hero, 510, 210)
	stays("at the other passage", time.Second)
	room.put(hero, 510, 210+PassageTouchPx+1)
	stays("beside it", tick)
	room.put(hero, 510, 210)
	if got := room.departures(); len(got) != 1 || got[0].Passage != "b" {
		t.Fatalf("back on the passage: %+v, want the hero to go through", got)
	}
	// If the room keeps it, it is due in each tick
	if got := room.departures(); len(got) != 1 {
		t.Errorf("a hero that could not go is not due any more")
	}

	// Two who arrive at once do not stand in each other
	other := room.enter(engine.Join{PlayerID: "ben", Name: "ben", Username: "ben", Arrival: &engine.Arrival{Passage: "east"}})
	third := room.enter(engine.Join{PlayerID: "cat", Name: "cat", Username: "cat", Arrival: &engine.Arrival{Passage: "east"}})
	if other.distanceTo(third.x, third.y) < 2*Hero.RadiusPx {
		t.Errorf("two arrive at (%v, %v) and (%v, %v)", other.x, other.y, third.x, third.y)
	}
}

// A hero goes through in a roll and in an attack, and arrives doing nothing, with its health, its stamina, its broken
// guard and its counts, but without the keys that it held.
func TestPassage_KeepsWhatAHeroHas(t *testing.T) {
	t.Parallel()
	for _, act := range []types.Action{
		{Type: "key", Key: "SPACE", IsDown: true}, {Type: "dodge", Direction: 0}, {Type: "guard", IsDown: true},
	} {
		room := passageRoom(t)
		hero := room.join("ann")
		room.put(hero, 200, 210)
		room.arm(hero, Bow)
		hero.stats = actorStats{kills: 3, deaths: 2, damage: 70}
		hero.gain(170)
		hero.health = 41
		hero.dir, hero.aim = 1, 1
		hero.staminaLeft, hero.staminaBackFrom = 60, room.clock.Now().Add(10*time.Second)
		hero.setMana(40)
		room.key(hero, "D", true)
		room.act(hero, act)
		room.run(2 * tick)
		if hero.swing() == "" && hero.act() == "" {
			t.Fatalf("%s: the hero does nothing", act.Type)
		}
		hero.guardBroken = true
		room.put(hero, 110, 210)
		got := room.departures()
		if len(got) != 1 {
			t.Fatalf("%s: the departures %+v", act.Type, got)
		}
		stamina, wait, dir := hero.stamina(), hero.staminaBackFrom.Sub(room.clock.Now()), hero.dir
		mana := hero.mana()
		room.leave("ann")

		next := passageRoom(t)
		next.saved = room.saved
		next.clock.Advance(time.Hour) // Its clock is another one
		came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Passage: "west", Luggage: got[0].Luggage}})
		if came.health != 41 || came.stats != hero.stats || came.weapon() != Bow || !came.guardBroken || came.dir != dir {
			t.Errorf("%s: arrives with health %d, %+v, the %s and direction %v", act.Type, came.health, came.stats, came.weapon().ID, came.dir)
		}
		if state := came.GetState(); state[StateLevel] != 3 || state[StateXP] != 170 {
			t.Errorf("%s: arrives at level %v with %v experience, want 3 with 170", act.Type, state[StateLevel], state[StateXP])
		}
		if math.Abs(came.stamina()-stamina) > 1e-6 || came.staminaBackFrom.Sub(next.clock.Now()) != wait {
			t.Errorf("%s: arrives with stamina %v, back in %v, want %v and %v", act.Type, came.stamina(), came.staminaBackFrom.Sub(next.clock.Now()), stamina, wait)
		}
		if math.Abs(came.mana()-mana) > 1e-6 || mana < 40 {
			t.Errorf("%s: arrives with mana %v, want %v", act.Type, came.mana(), mana)
		}
		if came.swing() != "" || came.act() != "" {
			t.Errorf("%s: arrives doing %q%q", act.Type, came.swing(), came.act())
		}
		x := came.x
		if next.run(time.Second); came.x != x {
			t.Errorf("%s: a key from before the passage moves the hero", act.Type)
		}
	}
}

// The blows on a hero wait as long after a passage as before it, as its player is as far from the server. One that
// has touched it before the passage does not follow it.
func TestPassage_KeepsTheHold(t *testing.T) {
	t.Parallel()
	const delay = 150 * time.Millisecond
	room := passageRoom(t)
	hero := room.join("ann")
	room.put(hero, 110, 210)
	seenMs := float64(room.clock.Now().Add(-delay).UnixMilli())
	room.actSeen(hero, types.Action{Type: "direction", Direction: 1}, seenMs)
	foe := room.join("foe")
	room.rules.touch(hero, &contact{by: foe, attack: foe.attack()})
	if len(hero.unsettled) != 1 || hero.hold() != delay+holdSpare {
		t.Fatalf("%d blows wait, for %v", len(hero.unsettled), hero.hold())
	}
	got := room.departures()
	if len(got) != 1 {
		t.Fatalf("the departures %+v", got)
	}
	room.leave("ann")

	next := passageRoom(t)
	next.clock.Advance(time.Hour)
	came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Passage: "west", Luggage: got[0].Luggage}})
	if came.hold() != delay+holdSpare {
		t.Errorf("a blow waits %v after the passage, want %v", came.hold(), delay+holdSpare)
	}
	if next.run(time.Second); came.health != Hero.MaxHealth {
		t.Errorf("the hero has %d health, want no blow from before the passage", came.health)
	}
	for range delaysKept {
		next.run(delaysFor / delaysKept)
		next.actSeen(came, types.Action{Type: "direction", Direction: 1}, float64(next.clock.Now().UnixMilli()))
	}
	if next.run(tick); came.hold() != holdSpare {
		t.Errorf("a blow waits %v after new inputs, want %v", came.hold(), holdSpare)
	}
}

// The dead come back at their checkpoint, in whatever zone that is, and at the start of the first zone before they
// have one. They go there when they are due, and their death counts once.
func TestPassage_TheDeadGoToTheirCheckpoint(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		checkpoint *Checkpoint
		first      game_maps.MapType
		to         game_maps.MapType
	}{
		"in another zone":           {newCheckpoint("far", "fire", 0, 0), "home", "far"},
		"none":                      {nil, "home", "home"},
		"none, in the first zone":   {nil, "test", ""},
		"in this zone":              {newCheckpoint("test", "fire", 300, 300), "home", ""},
		"in the first, which it is": {newCheckpoint("test", "fire", 300, 300), "test", ""},
	} {
		room := passageRoom(t)
		room.first = tt.first
		hero := room.join("ann")
		hero.checkpoint = tt.checkpoint
		room.put(hero, 110, 210) // Also the dead on a passage wait
		hero.health = 0
		room.run(Hero.Respawn - tick)
		if got := room.departures(); !hero.dead || len(got) != 0 {
			t.Fatalf("%s: before its time the hero is dead: %v, and leaves by %+v", name, hero.dead, got)
		}
		room.clock.Advance(tick)
		got := room.departures()
		if tt.to == "" {
			if hero.dead || len(got) != 0 {
				t.Errorf("%s: the hero is dead: %v, and leaves by %+v, want alive here", name, hero.dead, got)
			}
			continue
		}
		if !hero.dead || len(got) != 1 || got[0].To != tt.to || got[0].Passage != "" {
			t.Fatalf("%s: dead: %v, with the departures %+v, want one to %s", name, hero.dead, got, tt.to)
		}
		next := passageRoom(t)
		came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Luggage: got[0].Luggage}})
		if came.dead || came.health != Hero.MaxHealth || came.stamina() != float64(Hero.Stamina.Max) || came.stats.deaths != 1 {
			t.Errorf("%s: comes back dead: %v, with health %d, stamina %v and %d deaths", name, came.dead, came.health, came.stamina(), came.stats.deaths)
		}
	}
}
