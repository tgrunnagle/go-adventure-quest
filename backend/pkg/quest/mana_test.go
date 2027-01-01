package quest

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

// manaIs fails the test unless clients get that a hero has this mana, of so much.
func manaIs(t *testing.T, what string, hero *Actor, want, full int) {
	t.Helper()
	if state := hero.GetState(); state[StateMana] != want || state[StateMaxMana] != full {
		t.Errorf("%s: mana %v of %v, want %d of %d", what, state[StateMana], state[StateMaxMana], want, full)
	}
}

// AC1.2: full mana and what comes back in a second, by the Intelligence and by nothing else, whatever the hero does. no
// e2e because 67 takes hours of play; the browser test is that of AC1.1.
func TestMana_Numbers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		value, full int
		back        float64
	}{{10, 100, 3}, {20, 120, 3.6}, {40, 160, 4.8}, {67, 214, 6.42}} {
		for _, attribute := range []string{"int", "str", "dex", "con"} {
			full, back := tt.full, tt.back
			if attribute != "int" {
				full, back = 100, 3
			}
			for name, does := range map[string]func(room *testRoom, hero *Actor){
				"nothing":    func(*testRoom, *Actor) {},
				"a guard":    func(room *testRoom, hero *Actor) { room.guard(hero, true) },
				"an attack":  func(room *testRoom, hero *Actor) { room.strikeAhead(hero) },
				"a roll":     func(room *testRoom, hero *Actor) { room.dodge(hero, 0) },
				"no stamina": func(room *testRoom, hero *Actor) { room.setStamina(hero, 0) },
				"a spell": func(room *testRoom, hero *Actor) {
					room.learn(hero, "firebolt", 1)
					hero.setMana(50)
					room.use(hero, "firebolt")
					if hero.startPressed(); hero.swing() != SwingWindup || hero.mana() >= 50 {
						t.Errorf("the spell has not begun: %q with %v mana", hero.swing(), hero.mana())
					}
					hero.setMana(10)
				},
				"a broken guard": func(_ *testRoom, hero *Actor) { hero.stagger(time.Second) },
			} {
				room, hero := aloneAt(t, 20)
				room.raise(hero, attribute, tt.value-10)
				hero.setMana(10)
				does(room, hero)
				room.run(time.Second)
				if got := hero.mana(); math.Abs(got-10-back) > 1e-9 {
					t.Errorf("%d %s, %s: %v mana after a second, want %v", tt.value, attribute, name, got, 10+back)
				}
				manaIs(t, name, hero, int(10+back), full)
				room.run(time.Duration(float64(full-10)/back*float64(time.Second)) - time.Second - tick)
				manaIs(t, name+", just before it is full", hero, full-1, full)
				room.run(2 * tick)
				manaIs(t, name+", at the end", hero, full, full)
				room.run(time.Second)
				manaIs(t, name+", after that", hero, full, full)
			}
		}
	}

	// A whole number that came in many parts is not rounded down to the one below
	room, hero := alone(t)
	hero.setMana(0)
	for second := 1; second <= 20; second++ {
		room.run(time.Second)
		manaIs(t, "after whole seconds", hero, 3*second, 100)
	}

	// An enemy has none
	room, _ = field(t, empty(60, 40), "S")
	for _, key := range []string{StateMana, StateMaxMana} {
		if _, has := room.enemy(0).GetStateValue(key); has {
			t.Errorf("an enemy has the state %s", key)
		}
	}
}

// AC1.3: a point moved never gives mana, what is over is cut off, and the time before a change counts at the rate of then.
// no e2e because it needs exact ticks; the browser test is that of AC1.1.
func TestMana_NothingForFree(t *testing.T) {
	t.Parallel()
	for _, start := range []float64{0, 50, 100} {
		room, hero := aloneAt(t, 20)
		hero.setMana(start)
		for range 10 {
			room.raise(hero, "int", 57)
			room.lower(hero, "int", 57)
			room.raise(hero, "int", 30)
			room.act(hero, types.Action{Type: "resetAttributes"})
			room.learn(hero, "warmth", 5)
			room.act(hero, types.Action{Type: "unlearn", Target: "warmth"})
			if rank := hero.ranks[levels.skill("warmth")]; rank != 4 {
				t.Fatalf("Warmth has rank %d, want 4", rank)
			}
			room.act(hero, types.Action{Type: "resetSkills"})
		}
		if got := hero.mana(); got != start {
			t.Errorf("with %v mana, points to and fro leave %v", start, got)
		}
		room.run(tick)
		manaIs(t, "after points to and fro", hero, int(start), 100)
	}

	room, hero := aloneAt(t, 20)
	room.raise(hero, "int", 20)
	if got := hero.mana(); got != 100 {
		t.Errorf("more full mana gives some at once: %v", got)
	}
	room.run(20 * time.Second)
	manaIs(t, "with 30 Intelligence", hero, 140, 140)
	room.lower(hero, "int", 15)
	room.run(tick)
	manaIs(t, "with 15 Intelligence", hero, 110, 110)
	room.raise(hero, "int", 15)
	if got := hero.mana(); got != 110 {
		t.Errorf("what was cut off is back: %v", got)
	}

	// 10 s at 3 in a second, 10 s at 6.42 and 10 s at 3
	room, hero = aloneAt(t, 20)
	hero.setMana(0)
	room.run(10 * time.Second)
	room.raise(hero, "int", 57)
	if got := hero.mana(); math.Abs(got-30) > 1e-9 {
		t.Errorf("the time before a raise gives %v, want 30", got)
	}
	room.run(10 * time.Second)
	room.act(hero, types.Action{Type: "resetAttributes"})
	if got := hero.mana(); math.Abs(got-94.2) > 1e-9 {
		t.Errorf("after a reset there is %v, want 94.2", got)
	}
	room.run(time.Second)
	if got := hero.mana(); math.Abs(got-97.2) > 1e-9 {
		t.Errorf("a second later there is %v, want 97.2", got)
	}

	// The same with Warmth: 10 s at 5.25 in a second, and 10 s at 3
	room, hero = aloneAt(t, 20)
	room.learn(hero, "warmth", 5)
	hero.setMana(0)
	room.run(10 * time.Second)
	room.act(hero, types.Action{Type: "resetSkills"})
	if got := hero.mana(); math.Abs(got-52.5) > 1e-9 {
		t.Errorf("the time with Warmth gives %v, want 52.5", got)
	}
	room.run(10 * time.Second)
	if got := hero.mana(); math.Abs(got-82.5) > 1e-9 {
		t.Errorf("10 s without it lead to %v, want 82.5", got)
	}
}

// AC1.4: a hero has full mana when it comes back to life, when it joins and after a reset. no e2e because it is a
// variation of AC1.1.
func TestMana_Respawn(t *testing.T) {
	t.Parallel()
	room, hero := aloneAt(t, 3)
	room.run(tick)
	manaIs(t, "a new hero", hero, 100, 100)
	room.raise(hero, "int", 6)
	hero.setMana(5)
	hero.health = 0
	room.run(tick)
	hero.diedAt = hero.diedAt.Add(-Hero.Respawn)
	if room.run(tick); hero.dead {
		t.Fatal("the hero is still dead")
	}
	manaIs(t, "back to life", hero, 112, 112)

	hero.setMana(5)
	hero.hasChanged = true
	room.run(tick)
	room.leave("ann")
	hero = room.rejoin("ann")
	manaIs(t, "after a join", hero, 112, 112)
	for owner, document := range room.saved {
		var saved map[string]any
		if err := json.Unmarshal(document, &saved); err != nil {
			t.Fatal(err)
		}
		if len(saved) != 3 || saved["version"] == nil || saved["xp"] == nil || saved["attributes"] == nil {
			t.Errorf("%v is saved as %s, want no mana in it", owner, document)
		}
	}

	hero.setMana(5)
	room.rules.Reset()
	manaIs(t, "after a reset", hero, 100, 100)
}

// The dead go through a passage to their checkpoint, and come back with full mana.
func TestMana_DeadInAnotherZone(t *testing.T) {
	t.Parallel()
	room := passageRoom(t)
	hero := room.join("ann")
	hero.setMana(5)
	hero.health = 0
	room.run(tick)
	had := hero.pack()
	next := passageRoom(t)
	came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Luggage: had}})
	manaIs(t, "back to life in another zone", came, 100, 100)
}

// AC1.5: a world of the version before opens with its attributes, ranks and hotbars, and 10 Intelligence, and is saved in
// the new version. no e2e because it needs an older world.
func TestLoad_BeforeMana(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	room = loadedRoom(t, room.gameMap, `{"Zones": {"test": {"version": 10, "items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30}]}}, "Heroes": {
		"username:ANN": {"version": 10, "xp": 805, "attributes": {"str": 2, "con": 10}, "skills": {"bash": 2, "heavy": 1}, "slots": ["", "heavy", "", "bash"]}}}`)
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
		t.Errorf("the world is refused: %v", err)
	}
	if len(room.rules.items) != 1 {
		t.Errorf("the zone has %d items", len(room.rules.items))
	}
	hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
	room.run(tick)
	attributesAre(t, "opened", hero, "str:2,con:10")
	skillsAre(t, "opened", hero, "bash:2,heavy:1")
	barIs(t, "opened", room, hero, ",heavy,,bash")
	manaIs(t, "opened", hero, 100, 100)

	room.act(hero, types.Action{Type: "resetAttributes"})
	room.raise(hero, "int", 3)
	room.run(tick)
	room.save()
	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	for what, document := range map[string]json.RawMessage{"zone": zone, "hero": room.saved[engine.Owner{Username: "ANN"}]} {
		if version, err := versionOf(document); err != nil || version != savedVersion {
			t.Errorf("the %s is saved as %s, want version %d", what, document, savedVersion)
		}
	}
	saved, err := readHero(room.saved[engine.Owner{Username: "ANN"}])
	if err != nil || !reflect.DeepEqual(saved.Attributes, savedPoints{"int": 3}) || !reflect.DeepEqual(saved.Slots, []string{"", "heavy", "", "bash"}) {
		t.Errorf("saved are %+v, %v", saved, err)
	}
}
