package quest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// AC1.2: a level begins at exactly the experience of the table. no e2e because level 20 takes hours of play.
func TestLevel_Table(t *testing.T) {
	t.Parallel()
	for level, xp := range map[int]int{2: 40, 3: 160, 4: 400, 6: 1400, 10: 6600, 20: 53200} {
		if at, before := levels.level(xp), levels.level(xp-1); at != level || before != level-1 {
			t.Errorf("%d experience is level %d and one less %d, want %d and %d", xp, at, before, level, level-1)
		}
	}
	if level := levels.level(0); level != 1 {
		t.Errorf("without experience a hero has level %d, want 1", level)
	}

	room := newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, '@'), 1, 1, 'R')...)
	hero := room.join("ann")
	is := func(what string, level, xp int) {
		t.Helper()
		room.run(tick)
		if state := hero.GetState(); state[StateLevel] != level || state[StateXP] != xp {
			t.Errorf("%s: level %v with %v experience, want %d with %d", what, state[StateLevel], state[StateXP], level, xp)
		}
	}
	is("a new hero", 1, 0)
	hero.health = 50
	hero.gain(160)
	is("two levels at once", 3, 160)
	if hero.health != 50 {
		t.Errorf("a new level heals from 50 to %d", hero.health)
	}
	hero.gain(53200 - 160 - 1)
	is("one less than the last level", 19, 53199)
	room.enemy(0).health = 0
	is("the last level", 20, 53200)
	room.save()
	room.enemy(0).live(30, 30)
	room.enemy(0).health = 0
	is("another kill", 20, 53200)
	if !room.save().IsEmpty() {
		t.Error("a hero that gets no more experience has something to save")
	}
}

// AC1.3: who gets the experience of an enemy, for each kind. no e2e because it is a table of variations of AC1.1.
func TestExperience_WhoGetsIt(t *testing.T) {
	t.Parallel()
	for kind, xp := range map[string]int{"skeleton": 50, "archer": 40, "brute": 100, "marauder": 40, "hunter": 50, "shieldbearer": 60} {
		for name, tt := range map[string]struct {
			harms bool
			// then is what happens to the hero before the enemy is buried
			then  func(room *testRoom, hero, enemy *Actor)
			gets  bool
			kills int
		}{
			"harmed it and lives":      {true, nil, true, 1},
			"lives":                    {false, nil, true, 0},
			"harmed it and is dead":    {true, func(_ *testRoom, hero, _ *Actor) { hero.die() }, true, 1},
			"is dead":                  {false, func(_ *testRoom, hero, _ *Actor) { hero.die() }, false, 0},
			"harmed it and dies too":   {true, func(_ *testRoom, hero, _ *Actor) { hero.health = 0 }, true, 1},
			"dies too":                 {false, func(_ *testRoom, hero, _ *Actor) { hero.health = 0 }, false, 0},
			"harmed it and left":       {true, func(room *testRoom, _, _ *Actor) { room.leave("ann") }, false, 0},
			"left":                     {false, func(room *testRoom, _, _ *Actor) { room.leave("ann") }, false, 0},
			"has a lethal blow coming": {false, letBlowHang, true, 0},
		} {
			// The hero that dies in the same tick may come before the enemy among the actors, or after it
			for _, isFirst := range []bool{false, true} {
				room := newTestRoom(t, engine.Options{}, with(with(empty(60, 40), 50, 30, '@'), 2, 2, enemyKind(kind).Cell)...)
				hero, other, enemy := room.join("ann"), room.join("ben"), room.enemy(0)
				if isFirst {
					actors := room.rules.actors
					actors[0], actors[1] = actors[1], actors[0]
				}
				room.run(tick)
				for range 2 {
					// More than one blow is still one share
					room.rules.harm(other, enemy, 1, 0, 0)
					if tt.harms {
						room.rules.harm(hero, enemy, 1, 0, 0)
					}
				}
				if tt.then != nil {
					tt.then(room, hero, enemy)
				}
				enemy.health = 0
				room.rules.bury()
				want := 0
				if tt.gets {
					want = xp
				}
				if hero.xp != want || hero.stats.kills != tt.kills {
					t.Errorf("%s, a hero that %s: %d experience and %d kills, want %d and %d", kind, name, hero.xp, hero.stats.kills, want, tt.kills)
				}
				if other.xp != xp || other.stats.kills != 1 {
					t.Errorf("%s, with a hero that %s: who killed it has %d experience and %d kills, want %d and 1", kind, name, other.xp, other.stats.kills, xp)
				}
				room.run(tick)
				if other.xp != xp {
					t.Errorf("%s: a tick later who killed it has %d experience", kind, other.xp)
				}
			}
		}
	}
}

// letBlowHang lets a blow of an enemy that would kill a hero touch it, and wait for its hold.
func letBlowHang(room *testRoom, hero, enemy *Actor) {
	room.t.Helper()
	hero.health = 1
	room.noteDelayOf(hero, 200*time.Millisecond)
	room.fall(enemy, hero)
	if len(hero.unsettled) != 1 || hero.health != 1 {
		room.t.Fatalf("%d blows wait, and the hero has %d health", len(hero.unsettled), hero.health)
	}
}

// All enemies of the Vale together give 930, by which the levels were chosen. A hero that dies gives nothing.
func TestExperience_OfTheVale(t *testing.T) {
	t.Parallel()
	gameMap, err := maps.Load(MapVale)
	if err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, engine.Options{}, gameMap)
	hero, other := room.join("ann"), room.join("ben")
	other.health = 0
	for _, a := range room.rules.actors {
		if a.brain != nil {
			a.health = 0
		}
	}
	room.rules.bury()
	if hero.xp != 930 {
		t.Errorf("the Vale gives %d experience, want 930", hero.xp)
	}
}

// AC1.5: a data file that makes no sense is refused with an error that names the entry. no e2e because a server with
// such a file does not start.
func TestProgression_DataFile(t *testing.T) {
	t.Parallel()
	if levels.LastLevel != 20 || levels.XPFactor != 20 {
		t.Errorf("the levels are %+v", levels)
	}
	for file, want := range map[string]string{
		`{"xpFactor": 20}`:                                   "lastLevel",
		`{"lastLevel": 1, "xpFactor": 20}`:                   "lastLevel",
		`{"lastLevel": 20}`:                                  "xpFactor",
		`{"lastLevel": 20, "xpFactor": -1}`:                  "xpFactor",
		`{"lastLevel": 20, "xpFactor": 20, "firstLevel": 1}`: "firstLevel",
		`{`: "read the progression",
	} {
		if _, err := parseProgression([]byte(file), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: the error is %v, want one that names %s", file, err, want)
		}
	}
	if p, err := parseProgression([]byte(`{"lastLevel": 2, "xpFactor": 1, "pointsPerLevel": 1, "skillPointsPerLevel": 1, "mana": {"max": 1, "percentPerSec": 1},
		"attributes": [{"attribute": "con", "name": "Constitution", "start": 1, "perPoint": {"health": 1}}],
		"skillTrees": [{"name": "Endurance", "attribute": "con", "skills": [{"skill": "vigor", "name": "Vigor", "lastRank": 1, "perRank": {"healthPercent": 1}}]}]}`), nil); err != nil || p.most() != 2 {
		t.Errorf("two levels: %+v, %v", p, err)
	}

	for _, tt := range []struct{ old, new, kind string }{
		{`, "xp": 40`, ``, `"archer"`}, {`"xp": 100`, `"xp": 0`, `"brute"`}, {`"xp": 100`, `"xp": -100`, `"brute"`},
		{`"respawnMs": 3000`, `"respawnMs": 3000, "xp": 10`, `"hero"`},
	} {
		changed := strings.Replace(string(kindsFile), tt.old, tt.new, 1)
		if changed == string(kindsFile) {
			t.Fatalf("%s is not in the file", tt.old)
		}
		if _, _, err := parseKinds([]byte(changed)); err == nil || !strings.Contains(err.Error(), tt.kind) || !strings.Contains(err.Error(), "xp") {
			t.Errorf("%s in place of %s: the error is %v, want one that names xp and %s", tt.new, tt.old, err, tt.kind)
		}
	}
}

// AC2.4: a saved hero with more experience than the last level needs is at the last level with exactly that. no e2e
// because no page can make such a world.
func TestLoad_Experience(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		hero      string
		level, xp int
	}{
		{`{"version": 4, "xp": 40}`, 2, 40},
		{`{"version": 4, "xp": 53200}`, 20, 53200},
		{`{"version": 4, "xp": 53201}`, 20, 53200},
		{`{"version": 4, "xp": 9000000}`, 20, 53200},
		{`{"version": 5, "xp": 40}`, 2, 40},
		{`{"version": 6, "xp": 40}`, 2, 40},
		{`{"version": 7, "xp": 40}`, 2, 40},
		{`{"version": 8, "xp": 40}`, 2, 40},
		{`{"version": 9, "xp": 40}`, 2, 40},
		{`{"version": 10, "xp": 40}`, 2, 40},
		{`{"version": 12, "xp": 40}`, 2, 40},
		{`{"version": 13, "xp": 40}`, 2, 40},
		{`{"version": 4}`, 1, 0},
		{`{"version": 3}`, 1, 0},
	} {
		owner := engine.Owner{Username: "ANN"}
		state := &engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{}, Heroes: map[engine.Owner]json.RawMessage{owner: json.RawMessage(tt.hero)}}
		if err := (Quest{}).CheckWorld(Quest{}.Maps(), state); err != nil {
			t.Errorf("%s is refused: %v", tt.hero, err)
		}
		room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
		room.saved = state.Heroes
		hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"}).GetState()
		if hero[StateLevel] != tt.level || hero[StateXP] != tt.xp {
			t.Errorf("%s gives level %v with %v experience, want %d with %d", tt.hero, hero[StateLevel], hero[StateXP], tt.level, tt.xp)
		}
	}
}
