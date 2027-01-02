package quest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
)

// raise lets a hero spend points on an attribute, one by one.
func (r *testRoom) raise(hero *Actor, attribute string, points int) {
	for range points {
		r.act(hero, types.Action{Type: "raise", Target: attribute})
	}
}

// lower lets a hero take points back from an attribute, one by one.
func (r *testRoom) lower(hero *Actor, attribute string, points int) {
	for range points {
		r.act(hero, types.Action{Type: "lower", Target: attribute})
	}
}

// attributesAre fails the test unless clients get that a hero has spent these points.
func attributesAre(t *testing.T, what string, hero *Actor, want string) {
	t.Helper()
	if attrs, _ := hero.GetStateValue(StateAttributes); attrs != want {
		t.Errorf("%s: attributes %q, want %q", what, attrs, want)
	}
}

// AC1.2: a hero spends no point that it does not have, takes back none that it has not spent, and gets all back at once.
func TestAttributes_Limits(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	step := func(what, want string, free int, isChange bool) {
		t.Helper()
		if room.run(tick); hero.freePoints() != free {
			t.Errorf("%s: %d free points, want %d", what, hero.freePoints(), free)
		}
		attributesAre(t, what, hero, want)
		if changed := !room.save().IsEmpty(); changed != isChange {
			t.Errorf("%s: something to save = %v, want %v", what, changed, isChange)
		}
	}
	step("a new hero", "", 0, false)
	room.raise(hero, "str", 1)
	step("raised at level 1", "", 0, false)
	room.lower(hero, "con", 1)
	step("lowered at the start", "", 0, false)
	hero.gain(40)
	step("level 2", "", 3, true)
	room.act(hero, types.Action{Type: "resetAttributes"})
	step("nothing to take back", "", 3, false)
	room.raise(hero, "con", 1)
	room.raise(hero, "str", 2)
	step("all points spent", "str:2,con:1", 0, true)
	room.raise(hero, "dex", 1)
	step("raised without a point", "str:2,con:1", 0, false)
	room.lower(hero, "dex", 1)
	step("lowered another one at its start", "str:2,con:1", 0, false)
	room.lower(hero, "con", 1)
	step("lowered", "str:2", 1, true)
	room.lower(hero, "con", 1)
	step("lowered at its start", "str:2", 1, false)
	room.raise(hero, "dex", 1)
	step("moved to another", "str:2,dex:1", 0, true)
	room.act(hero, types.Action{Type: "resetAttributes"})
	step("all taken back", "", 3, true)

	hero.gain(levels.most())
	step("the last level", "", 57, true)
}

// AC1.3: each action counts as it arrives, whatever the hero does, and those between two ticks are one change to save.
func TestAttributes_AnyTime(t *testing.T) {
	t.Parallel()
	for level, want := range map[int]string{2: "con:3", 3: "con:5"} {
		room, hero := alone(t)
		hero.xp = levels.start(level)
		room.raise(hero, "con", 5)
		if !room.save().IsEmpty() {
			t.Errorf("level %d: there is something to save before the tick", level)
		}
		room.run(tick)
		attributesAre(t, "five raised", hero, want)
	}

	room, hero := alone(t)
	hero.xp = levels.start(2)
	saves := 0
	for range 100 {
		for _, action := range []string{"raise", "lower"} {
			room.act(hero, types.Action{Type: action, Target: "str"})
			if !room.save().IsEmpty() {
				saves++
			}
		}
	}
	for range 5 {
		if room.run(tick); !room.save().IsEmpty() {
			saves++
		}
	}
	if saves != 1 {
		t.Errorf("200 moves between two ticks give %d changes to save, want 1", saves)
	}

	whateverItDoes(t, func(act string, room *testRoom, hero *Actor) {
		hero.xp = levels.start(2)
		before, until := hero.doing, hero.doingUntil
		room.raise(hero, "con", 2)
		if got := hero.attributesText(); got != "con:2" {
			t.Errorf("%s: raised to %q", act, got)
		}
		room.lower(hero, "con", 1)
		if got := hero.attributesText(); got != "con:1" {
			t.Errorf("%s: lowered to %q", act, got)
		}
		room.raise(hero, "str", 1)
		room.act(hero, types.Action{Type: "resetAttributes"})
		if got := hero.attributesText(); got != "" {
			t.Errorf("%s: %q after all is taken back", act, got)
		}
		if hero.doing != before || hero.doingUntil != until {
			t.Errorf("%s: the hero is in %q after it", act, hero.doing)
		}
		if act == "dead" && hero.health != 0 {
			t.Errorf("a dead hero has %d health", hero.health)
		}
	})
}

// whateverItDoes calls check with a hero that is dead, and with one in each move that it can be in.
func whateverItDoes(t *testing.T, check func(act string, room *testRoom, hero *Actor)) {
	t.Helper()
	for act, prepare := range map[string]func(*testing.T) (*testRoom, *Actor){
		"dead": func(t *testing.T) (*testRoom, *Actor) {
			room, hero := alone(t)
			hero.health = 0
			room.run(tick)
			return room, hero
		},
		SwingWindup: func(t *testing.T) (*testRoom, *Actor) {
			room, hero := alone(t)
			room.strikeAhead(hero)
			room.untilSwing(hero, SwingWindup)
			return room, hero
		},
		SwingRecovery: func(t *testing.T) (*testRoom, *Actor) {
			room, hero := alone(t)
			room.strikeAhead(hero)
			room.untilSwing(hero, SwingRecovery)
			return room, hero
		},
		ActRoll: func(t *testing.T) (*testRoom, *Actor) {
			room, hero := alone(t)
			room.dodge(hero, 0)
			room.run(tick)
			return room, hero
		},
		ActGuard: func(t *testing.T) (*testRoom, *Actor) {
			room, hero := alone(t)
			room.guard(hero, true)
			room.run(tick)
			return room, hero
		},
		ActStagger: func(t *testing.T) (*testRoom, *Actor) {
			room, hero, _ := broken(t)
			return room, hero
		},
	} {
		room, hero := prepare(t)
		if act == "dead" && !hero.dead {
			t.Fatal("the hero is not dead")
		}
		doing := hero.act()
		if swing := hero.swing(); swing != "" {
			doing = swing
		}
		if act != "dead" && doing != act {
			t.Fatalf("the hero is in %q, want %q", doing, act)
		}
		check(act, room, hero)
	}
}

// Unknown attributes and enemies are refused without what was sent, and an event that names an enemy does nothing.
func TestAttributes_ParseRefused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	for _, name := range []string{"raise", "lower"} {
		for _, target := range []string{"", "luck<script>", "STR"} {
			_, err := room.rules.ParseAction(hero.GetID(), types.Action{Type: name, Target: target})
			if err == nil || !strings.HasPrefix(err.Error(), "Invalid action") || strings.Contains(err.Error(), "luck") {
				t.Errorf("%s of %q: the error is %v", name, target, err)
			}
		}
	}
	for _, name := range []string{"raise", "lower", "resetAttributes"} {
		if _, err := room.rules.ParseAction(enemy.GetID(), types.Action{Type: name, Target: "str"}); err == nil || !strings.HasPrefix(err.Error(), "Invalid action") {
			t.Errorf("%s for an enemy: the error is %v", name, err)
		}
		enemy.Handle(room.rules.event(EventAttributeInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataAction: name, dataTarget: "str"}), nil)
	}
	if room.run(tick); len(enemy.spent) != 0 || enemy.hasMovedPoints {
		t.Error("an enemy has spent points")
	}
	if _, has := enemy.GetStateValue(StateAttributes); has {
		t.Error("an enemy has attributes")
	}
}

// AC2.1: the numbers of the tables, and that an attribute changes no others. no e2e because it is a table.
func TestAttributes_Numbers(t *testing.T) {
	t.Parallel()
	values := []int{10, 15, 20, 30, 40, 67}
	for _, tt := range []struct {
		weapon       *Weapon
		better, same string
		want         []DamageRange
	}{
		{realWeapons["sword"], "str", "dex", []DamageRange{{22, 28}, {23, 29}, {24, 31}, {26, 34}, {29, 36}, {35, 44}}},
		{realWeapons["longsword"], "str", "dex", []DamageRange{{34, 56}, {36, 59}, {37, 62}, {41, 67}, {44, 73}, {53, 88}}},
		{realWeapons["greatsword"], "str", "dex", []DamageRange{{50, 90}, {53, 95}, {55, 99}, {60, 108}, {65, 117}, {79, 141}}},
		{realWeapons["mace"], "str", "dex", []DamageRange{{70, 100}, {74, 105}, {77, 110}, {84, 120}, {91, 130}, {110, 157}}},
		{realWeapons["bow"], "dex", "str", []DamageRange{{12, 18}, {13, 19}, {13, 20}, {14, 22}, {16, 23}, {19, 28}}},
	} {
		// Each value with the least that can be drawn, and then with the most
		for n := range 2 * len(values) {
			i, draw := n/2, drawsLeast
			if n%2 == 1 {
				draw = drawsMost
			}
			value := values[i]
			for _, attribute := range []string{tt.better, tt.same, "con"} {
				room, hero := alone(t)
				hero.xp = levels.most()
				room.arm(hero, tt.weapon)
				hero.intn = draw
				room.raise(hero, attribute, value-10)
				ends := tt.weapon.Damage
				if attribute == tt.better {
					ends = tt.want[i]
				}
				want := []int{ends.Min, ends.Max}[n%2]
				room.strikeAhead(hero)
				room.untilSwing(hero, SwingWindup)
				// All else is that of the weapon
				attack := tt.weapon.Primary
				attack.Damage = want
				if *hero.attack() != attack {
					t.Errorf("%s with %d %s: the attack is %+v, want %+v", tt.weapon.ID, value, attribute, *hero.attack(), attack)
				}
			}
		}
	}
	for value, want := range map[int][2]int{10: {100, 100}, 20: {120, 110}, 40: {160, 130}, 67: {214, 157}} {
		for _, attribute := range []string{"con", "str", "dex"} {
			room, hero := alone(t)
			hero.xp = levels.most()
			room.raise(hero, attribute, value-10)
			room.run(tick)
			full := want
			if attribute != "con" {
				full = [2]int{100, 100}
			}
			if state := hero.GetState(); state[StateMaxHealth] != full[0] || state[StateMaxStamina] != full[1] {
				t.Errorf("%d %s: full health %v and stamina %v, want %v", value, attribute, state[StateMaxHealth], state[StateMaxStamina], full)
			}
		}
	}
}

// AC2.2: a point moved never gives health or stamina, and what is over is cut. no e2e because it needs exact times.
func TestAttributes_NoFreeHealth(t *testing.T) {
	t.Parallel()
	has := func(what string, hero *Actor, health int, stamina float64) {
		t.Helper()
		if hero.health != health || math.Abs(hero.stamina()-stamina) > 1e-6 {
			t.Errorf("%s: %d health and %v stamina, want %d and %v", what, hero.health, hero.stamina(), health, stamina)
		}
	}
	room, hero := alone(t)
	hero.xp = levels.start(2)
	room.run(time.Minute)
	room.raise(hero, "con", 3)
	has("long rested", hero, 100, 100)
	if full := hero.numbers(); full.maxHealth != 106 || full.maxStamina != 103 {
		t.Errorf("full are %d and %d, want 106 and 103", full.maxHealth, full.maxStamina)
	}
	room.run(time.Second)
	has("a second later", hero, 100, 103)

	// Under a guard nothing comes back, but what is over still goes
	hero.health = 106
	room.guard(hero, true)
	room.run(tick)
	actIs(t, "with its guard up", hero, ActGuard)
	room.lower(hero, "con", 3)
	has("taken back under a guard", hero, 100, 100)
	room.guard(hero, false)
	room.run(tick)

	hero.health = 60
	room.raise(hero, "con", 3)
	has("hurt", hero, 60, 100)
	room.lower(hero, "con", 3)

	room.setStamina(hero, 40)
	for range 10 {
		room.raise(hero, "con", 3)
		room.lower(hero, "con", 3)
	}
	has("to and fro", hero, 60, 40)
	// The pause has neither ended nor begun anew: 800 ms, and then 40 in a second
	room.run(400 * time.Millisecond)
	room.raise(hero, "con", 3)
	room.run(400 * time.Millisecond)
	has("at the end of the pause", hero, 60, 40)
	room.run(500 * time.Millisecond)
	has("half a second later", hero, 60, 60)
	for range 10 {
		room.lower(hero, "con", 3)
		room.raise(hero, "con", 3)
	}
	has("to and fro as it comes back", hero, 60, 60)
	room.run(500 * time.Millisecond)
	has("another half later", hero, 60, 80)
}

// AC2.3: a hero comes back with all the health and stamina that its Constitution gives. no e2e because AC1.1 shows the
// numbers on a page, and that a hero comes back is shown elsewhere.
func TestAttributes_Respawn(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	hero.xp = levels.most()
	room.raise(hero, "con", 10)
	hero.health = 0
	room.run(tick)
	if !hero.dead {
		t.Fatal("the hero is not dead")
	}
	room.raise(hero, "con", 20)
	room.run(Hero.Respawn + tick)
	if state := hero.GetState(); hero.dead || state[constants.StateHealth] != 160 || state[StateMaxHealth] != 160 || state[StateStamina] != 130 || state[StateMaxStamina] != 130 {
		t.Errorf("the hero is back with %v", state)
	}
}

// AC2.4: a blow does the damage from when its wind-up began, and a held one its own whatever happens to Constitution.
// no e2e because it needs exact times.
func TestAttributes_BlowUnderWay(t *testing.T) {
	t.Parallel()
	blowUnderWay(t, func(room *testRoom, hero *Actor) {
		room.raise(hero, "str", 10)
		room.raise(hero, "dex", 10)
	}, map[*Weapon]int{Sword: 28, Bow: 17})

	for _, tt := range []struct {
		move         string
		before       int
		health, want int
	}{
		{"raise", 0, 100, 80}, {"raise", 0, 30, 10}, {"lower", 10, 120, 80}, {"lower", 10, 100, 80}, {"lower", 10, 30, 10},
	} {
		room, hero, _, enemy := staged(t, "E")
		hero.xp = levels.most()
		room.raise(hero, "con", tt.before)
		hero.health = tt.health
		room.noteDelayOf(hero, 200*time.Millisecond)
		room.fall(enemy, hero)
		if len(hero.unsettled) != 1 {
			t.Fatalf("%d blows wait", len(hero.unsettled))
		}
		for range 10 {
			room.act(hero, types.Action{Type: tt.move, Target: "con"})
		}
		if hero.health != min(tt.health, hero.numbers().maxHealth) {
			t.Errorf("%s with %d health: %d while the blow waits", tt.move, tt.health, hero.health)
		}
		if room.run(time.Second); hero.health != tt.want || hero.dead {
			t.Errorf("%s with %d health: %d after the blow, want %d", tt.move, tt.health, hero.health, tt.want)
		}
	}
}

// blowUnderWay lets a hero of the last level become better in a wind-up and while a bolt flies. That blow does the damage
// of the weapon, and the next one what better says.
func blowUnderWay(t *testing.T, improve func(room *testRoom, hero *Actor), better map[*Weapon]int) {
	t.Helper()
	for _, tt := range []struct {
		weapon          *Weapon
		afterItIsLoosed bool
	}{{Sword, false}, {Bow, false}, {Bow, true}} {
		damage := tt.weapon.Damage.Min
		room, hero := field(t, empty(60, 40), "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		room.settle(enemy, 400, 400)
		distance := 40.0
		if tt.weapon == Bow {
			room.arm(hero, Bow)
			distance = 200
		}
		room.put(hero, 400+distance, 400)
		room.look(hero, math.Pi)
		hero.xp = levels.most()
		full := enemy.health
		room.strikeAhead(hero)
		room.untilSwing(hero, SwingWindup)
		if tt.afterItIsLoosed {
			if room.untilSwing(hero, SwingRecovery); len(room.bolts()) == 0 {
				t.Fatal("no bolt flies")
			}
		}
		improve(room, hero)
		if room.run(time.Second); full-enemy.health != damage {
			t.Errorf("%s, loosed %v: the blow under way does %d damage, want %d", tt.weapon.ID, tt.afterItIsLoosed, full-enemy.health, damage)
		}
		full = enemy.health
		room.strikeAhead(hero)
		if room.run(time.Second); full-enemy.health != better[tt.weapon] {
			t.Errorf("%s: the next blow does %d damage, want %d", tt.weapon.ID, full-enemy.health, better[tt.weapon])
		}
	}
}

// AC4.4: a reset takes the points with the levels, also from a hero that is away. no e2e because the page offers no
// reset.
func TestReset_Attributes(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	away := room.join("ben")
	for _, a := range []*Actor{hero, away} {
		a.xp = levels.start(3)
		room.raise(a, "con", 6)
	}
	room.run(tick)
	room.leave("ben")
	room.raise(hero, "con", 1)
	room.lower(hero, "con", 1)
	room.rules.Reset()
	clear(room.saved) // As the engine does with those that are away
	room.run(tick)
	room.save()
	back := room.rejoin("ben")
	room.run(tick)
	for _, a := range []*Actor{hero, back} {
		attributesAre(t, "after the reset", a, "")
		if state := a.GetState(); a.freePoints() != 0 || state[constants.StateHealth] != 100 || state[StateMaxHealth] != 100 || state[StateMaxStamina] != 100 {
			t.Errorf("after the reset %s has %d free points and %v", a.GetID(), a.freePoints(), state)
		}
	}
}

// What a hero leaves with it has back, though its points have moved since the last tick.
func TestLeave_KeepsMovedPoints(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	hero.gain(40)
	room.run(tick)
	room.save()
	room.raise(hero, "str", 2)
	if !room.save().IsEmpty() {
		t.Fatal("the points are saved before the hero leaves, which shows nothing")
	}
	room.objects = nil
	room.rules.PlayerLeft("ann")
	if room.save().IsEmpty() {
		t.Fatal("nothing to save as the hero leaves")
	}
	if !room.save().IsEmpty() {
		t.Error("something to save after that")
	}
	back := room.rejoin("ann")
	room.run(tick)
	attributesAre(t, "back again", back, "str:2")

	// So is a room that has no next tick
	room.raise(back, "str", 1)
	room.rules.NoteChanges()
	if room.save().IsEmpty() {
		t.Error("nothing to save after NoteChanges")
	}
}

// AC4.3: a hero whose saved points do not fit has all of them free, and nothing else changes. no e2e because no page
// can make such a world.
func TestLoad_AttributesThatDoNotFit(t *testing.T) {
	t.Parallel()
	for attributes, want := range map[string]string{
		`{"str": 2, "con": 1}`:          "str:2,con:1",
		`{"con": 3}`:                    "con:3",
		`{}`:                            "",
		`{"luck": 1}`:                   "",
		`{"str": 1, "luck": 1}`:         "",
		`{"str": 0}`:                    "",
		`{"str": -1, "dex": 2}`:         "",
		`{"str": 1.5}`:                  "",
		`{"str": 4}`:                    "",
		`{"str": 1e300}`:                "",
		`{"str": 2, "dex": 2}`:          "",
		`{"str": 1, "dex": 1, "con":2}`: "",
	} {
		document := fmt.Sprintf(`{"Zones": {"test": {"version": 5, "items": []}}, "Heroes": {
			"username:ANN": {"version": 5, "xp": 45, "attributes": %s},
			"username:BEN": {"version": 5, "xp": 40, "attributes": {"dex": 3}}}}`, attributes)
		room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
		room = loadedRoom(t, room.gameMap, document)
		if len(room.saved) != 2 {
			t.Fatalf("%d heroes are saved", len(room.saved))
		}
		if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
			t.Errorf("%s: the world is refused: %v", attributes, err)
		}
		hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
		other := room.enter(engine.Join{PlayerID: "2", Name: "ben", Username: "BEN"})
		room.run(tick)
		attributesAre(t, attributes, hero, want)
		attributesAre(t, attributes+", the other", other, "dex:3")
		free := 3
		if want != "" {
			free = 0
		}
		if hero.xp != 45 || hero.freePoints() != free {
			t.Errorf("%s: %d experience and %d free points, want 45 and %d", attributes, hero.xp, hero.freePoints(), free)
		}
	}
}

// A data file whose attributes make no sense is refused with an error that names the entry.
func TestAttributes_DataFile(t *testing.T) {
	t.Parallel()
	want := []Attribute{
		{"str", "Strength", 10, PerPoint{AttackSet: "melee", DamagePercent: 1}},
		{"dex", "Dexterity", 10, PerPoint{AttackSet: "ranged", DamagePercent: 1}},
		{"con", "Constitution", 10, PerPoint{Health: 2, Stamina: 1}},
		{"int", "Intelligence", 10, PerPoint{Mana: 2}},
	}
	if levels.PointsPerLevel != 3 || !slices.Equal(levels.Attributes, want) {
		t.Errorf("%d points per level for %+v", levels.PointsPerLevel, levels.Attributes)
	}
	for _, tt := range []struct{ old, new, entry, want string }{
		{`"pointsPerLevel": 3,`, ``, "", "pointsPerLevel"},
		{`"attributes": [`, `"attributes": [], "others": [`, "", "others"},
		{`"dex"`, `"str"`, `"str"`, "two"},
		{`"dex"`, `"d:x"`, `"d:x"`, "letters"},
		{`"dex"`, `""`, `""`, "letters"},
		{`"Strength"`, `""`, `"str"`, "name"},
		{`"start": 10`, `"start": 0`, `"str"`, "start"},
		{`"health": 2`, `"health": -2`, `"con"`, "below 0"},
		{`"health": 2, "stamina": 1`, ``, `"con"`, "something"},
		{`"mana": 2`, `"mana": -2`, `"int"`, "below 0"},
		{`"percentPerSec": 3`, `"percentPerSec": 0`, "mana", "percentPerSec"},
		{`"mana": {"max": 100`, `"mana": {"max": 0`, "mana", "max"},
		{`"attackSet": "melee", `, ``, `"str"`, "attackSet"},
		{`"attackSet": "melee"`, `"attackSet": "magic"`, `"str"`, "magic"},
		{`"ranged", "damagePercent": 1`, `"ranged", "health": 1`, `"dex"`, "damagePercent"},
	} {
		changed := strings.Replace(string(progressionFile), tt.old, tt.new, 1)
		if changed == string(progressionFile) {
			t.Fatalf("%s is not in the file", tt.old)
		}
		_, err := parseProgression([]byte(changed), []string{"melee", "ranged"})
		if err == nil || !strings.Contains(err.Error(), tt.entry) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s in place of %s: the error is %v, want one that names %s and %s", tt.new, tt.old, err, tt.entry, tt.want)
		}
	}
}
