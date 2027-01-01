package quest

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
)

// learn lets a hero learn ranks of a skill, one by one.
func (r *testRoom) learn(hero *Actor, skill string, ranks int) {
	for range ranks {
		r.act(hero, types.Action{Type: "learn", Target: skill})
	}
}

// unlearn lets a hero take ranks of a skill back, one by one.
func (r *testRoom) unlearn(hero *Actor, skill string, ranks int) {
	for range ranks {
		r.act(hero, types.Action{Type: "unlearn", Target: skill})
	}
}

// skillsAre fails the test unless clients get that a hero has these ranks.
func skillsAre(t *testing.T, what string, hero *Actor, want string) {
	t.Helper()
	if skills, _ := hero.GetStateValue(StateSkills); skills != want {
		t.Errorf("%s: skills %q, want %q", what, skills, want)
	}
}

// aloneAt returns the room of alone with a hero at a level.
func aloneAt(t *testing.T, level int) (*testRoom, *Actor) {
	t.Helper()
	room, hero := alone(t)
	hero.xp = levels.start(level)
	return room, hero
}

// AC1.2: a hero learns nothing without a free point, past the last rank, or without what the skill needs. no e2e because
// 20 Constitution takes level 5; the browser test is that of AC1.1.
func TestLearn_Refused(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		level, con   int
		before       string // Learned first, one rank each
		skill        string
		want         string
		free, change int
	}{
		"at level 1":               {1, 0, "", "vigor", "", 0, 0},
		"with a point":             {2, 0, "", "vigor", "vigor:1", 0, 1},
		"without a free point":     {2, 0, "vigor", "breath", "vigor:1", 0, 0},
		"at rank 4":                {20, 0, "edge edge edge edge", "edge", "edge:5", 14, 1},
		"at rank 5":                {20, 0, "edge edge edge edge edge", "edge", "edge:5", 14, 0},
		"19 Constitution":          {20, 9, "vigor", "bulwark", "vigor:1", 18, 0},
		"20 Constitution":          {20, 10, "vigor", "bulwark", "vigor:1,bulwark:1", 17, 1},
		"no Vigor":                 {20, 10, "breath", "bulwark", "breath:1", 18, 0},
		"no Vigor and too few Con": {20, 9, "", "bulwark", "", 19, 0},
	} {
		room, hero := aloneAt(t, tt.level)
		room.raise(hero, "con", tt.con)
		for _, skill := range strings.Fields(tt.before) {
			room.learn(hero, skill, 1)
		}
		room.run(tick)
		room.save()
		room.learn(hero, tt.skill, 1)
		room.run(tick)
		skillsAre(t, name, hero, tt.want)
		if hero.freeSkillPoints() != tt.free {
			t.Errorf("%s: %d free skill points, want %d", name, hero.freeSkillPoints(), tt.free)
		}
		if changed := !room.save().IsEmpty(); changed != (tt.change > 0) {
			t.Errorf("%s: something to save = %v", name, changed)
		}
	}
}

// AC1.3: what a learned skill needs cannot be taken back before it. no e2e because 20 Constitution takes level 5.
func TestUnlearn_KeepsWhatIsNeeded(t *testing.T) {
	t.Parallel()
	room, hero := aloneAt(t, 20)
	is := func(what, attributes, skills string) {
		t.Helper()
		room.run(tick)
		attributesAre(t, what, hero, attributes)
		skillsAre(t, what, hero, skills)
	}
	room.unlearn(hero, "vigor", 1)
	is("nothing to take back", "", "")
	room.raise(hero, "str", 4)
	room.raise(hero, "con", 12)
	room.learn(hero, "vigor", 2)
	room.learn(hero, "bulwark", 2)
	is("learned", "str:4,con:12", "vigor:2,bulwark:2")
	room.unlearn(hero, "vigor", 1)
	is("the rank of Vigor that is not needed", "str:4,con:12", "vigor:1,bulwark:2")
	room.unlearn(hero, "vigor", 1)
	is("the last rank of Vigor", "str:4,con:12", "vigor:1,bulwark:2")
	room.lower(hero, "con", 2)
	is("down to 20 Constitution", "str:4,con:10", "vigor:1,bulwark:2")
	room.lower(hero, "con", 1)
	is("below 20 Constitution", "str:4,con:10", "vigor:1,bulwark:2")
	room.raise(hero, "con", 5)
	room.act(hero, types.Action{Type: "resetAttributes"})
	is("all attributes with Bulwark", "con:10", "vigor:1,bulwark:2")
	room.unlearn(hero, "bulwark", 1)
	room.unlearn(hero, "vigor", 1)
	room.lower(hero, "con", 1)
	is("with a rank of Bulwark left", "con:10", "vigor:1,bulwark:1")

	room.unlearn(hero, "bulwark", 1)
	room.unlearn(hero, "vigor", 1)
	room.lower(hero, "con", 1)
	is("one by one without Bulwark", "con:9", "")
	room.act(hero, types.Action{Type: "resetAttributes"})
	is("all attributes without Bulwark", "", "")

	room.raise(hero, "con", 10)
	room.learn(hero, "edge", 3)
	room.learn(hero, "vigor", 2)
	room.learn(hero, "bulwark", 5)
	is("learned again", "con:10", "edge:3,vigor:2,bulwark:5")
	room.act(hero, types.Action{Type: "resetSkills"})
	is("all skills", "con:10", "")
	if hero.freeSkillPoints() != 19 || hero.freePoints() != 47 {
		t.Errorf("%d free skill points and %d free attribute points, want 19 and 47", hero.freeSkillPoints(), hero.freePoints())
	}
	room.lower(hero, "con", 10)
	is("Constitution after that", "", "")
}

// AC1.4: each action counts as it arrives, whatever the hero does, and those between two ticks are one change to save.
// no e2e because it needs exact ticks.
func TestLearn_AnyTime(t *testing.T) {
	t.Parallel()
	for level, want := range map[int]string{4: "vigor:3", 6: "vigor:5"} {
		room, hero := aloneAt(t, level)
		room.learn(hero, "vigor", 5)
		if !room.save().IsEmpty() {
			t.Errorf("level %d: there is something to save before the tick", level)
		}
		if room.run(tick); room.save().IsEmpty() {
			t.Errorf("level %d: there is nothing to save after the tick", level)
		}
		skillsAre(t, "five learned", hero, want)
	}

	whateverItDoes(t, func(act string, room *testRoom, hero *Actor) {
		hero.xp = levels.start(3)
		before, until := hero.doing, hero.doingUntil
		room.learn(hero, "vigor", 2)
		if got := hero.skillsText(); got != "vigor:2" {
			t.Errorf("%s: learned to %q", act, got)
		}
		room.unlearn(hero, "vigor", 1)
		if got := hero.skillsText(); got != "vigor:1" {
			t.Errorf("%s: unlearned to %q", act, got)
		}
		room.act(hero, types.Action{Type: "resetSkills"})
		if got := hero.skillsText(); got != "" {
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

// Unknown skills and enemies are refused without what was sent, and an event that names an enemy does nothing.
func TestSkills_ParseRefused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	for _, name := range []string{"learn", "unlearn"} {
		for _, target := range []string{"", "luck<script>", "VIGOR", "con"} {
			_, err := room.rules.ParseAction(hero.GetID(), types.Action{Type: name, Target: target})
			if err == nil || !strings.HasPrefix(err.Error(), "Invalid action") || strings.Contains(err.Error(), "luck") {
				t.Errorf("%s of %q: the error is %v", name, target, err)
			}
		}
	}
	for _, name := range []string{"learn", "unlearn", "resetSkills"} {
		if _, err := room.rules.ParseAction(enemy.GetID(), types.Action{Type: name, Target: "vigor"}); err == nil || !strings.HasPrefix(err.Error(), "Invalid action") {
			t.Errorf("%s for an enemy: the error is %v", name, err)
		}
		enemy.Handle(room.rules.event(EventSkillInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataAction: name, dataTarget: "vigor"}), nil)
	}
	if room.run(tick); len(enemy.ranks) != 0 || enemy.hasMovedPoints {
		t.Error("an enemy has learned something")
	}
	if _, has := enemy.GetStateValue(StateSkills); has {
		t.Error("an enemy has skills")
	}
}

// AC2.1: the numbers of the tables, and that a skill changes no others. no e2e because rank 5 takes many minutes of
// play; the browser test is that of AC1.1.
func TestSkills_Numbers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		weapon                  *Weapon
		attribute, better, same string
		want                    []int // At each rank
		at20, at67              int   // At rank 5, with so much of the attribute
	}{
		{Sword, "str", "edge", "flight", []int{25, 27, 29, 31, 33, 35}, 38, 49},
		{Longsword, "str", "edge", "flight", []int{35, 38, 41, 43, 46, 49}, 53, 69},
		{Bow, "dex", "flight", "edge", []int{15, 16, 17, 19, 20, 21}, 23, 30},
	} {
		does := func(skill string, rank, points, want int) {
			t.Helper()
			room, hero := aloneAt(t, 20)
			if tt.weapon != Sword {
				room.arm(hero, tt.weapon)
			}
			room.raise(hero, tt.attribute, points)
			room.learn(hero, skill, rank)
			room.strikeAhead(hero)
			room.untilSwing(hero, SwingWindup)
			// All else is that of the weapon
			attack := tt.weapon.Primary
			attack.Damage = want
			if *hero.attack() != attack {
				t.Errorf("%s with rank %d of %s and %d %s: the attack is %+v, want %+v", tt.weapon.ID, rank, skill, 10+points, tt.attribute, *hero.attack(), attack)
			}
		}
		for rank, want := range tt.want {
			does(tt.better, rank, 0, want)
			does(tt.same, rank, 0, tt.want[0])
			does("vigor", rank, 0, tt.want[0])
		}
		does(tt.better, 5, 10, tt.at20)
		does(tt.better, 5, 57, tt.at67)
	}

	for con, want := range map[int]struct{ health, stamina [3]int }{
		10: {[3]int{100, 108, 140}, [3]int{100, 106, 130}},
		20: {[3]int{120, 130, 168}, [3]int{110, 117, 143}},
		67: {[3]int{214, 231, 300}, [3]int{157, 166, 204}},
	} {
		for i, rank := range []int{0, 1, 5} {
			for skill, full := range map[string][2]int{
				"vigor":  {want.health[i], want.stamina[0]},
				"breath": {want.health[0], want.stamina[i]},
				"edge":   {want.health[0], want.stamina[0]},
			} {
				room, hero := aloneAt(t, 20)
				room.raise(hero, "con", con-10)
				room.learn(hero, skill, rank)
				room.run(tick)
				if state := hero.GetState(); state[StateMaxHealth] != full[0] || state[StateMaxStamina] != full[1] {
					t.Errorf("%d Constitution and rank %d of %s: full health %v and stamina %v, want %v", con, rank, skill, state[StateMaxHealth], state[StateMaxStamina], full)
				}
			}
		}
	}
}

// AC2.2: a guard pays by the rank of Bulwark as the blow is settled. no e2e because it needs exact numbers.
func TestSkills_Bulwark(t *testing.T) {
	t.Parallel()
	ready := func(t *testing.T, rank int) (*testRoom, *Actor, *Actor) {
		t.Helper()
		room, hero, _, enemy := staged(t, "E")
		hero.xp = levels.most()
		room.raise(hero, "con", 10)
		room.learn(hero, "vigor", 1)
		room.learn(hero, "bulwark", rank)
		hero.health = 100
		return room, hero, enemy
	}
	blocks := func(room *testRoom, hero, enemy *Actor) {
		room.guard(hero, true)
		room.run(300 * ms) // Past the parry
		actIs(t, "before the blow", hero, ActGuard)
		room.fall(enemy, hero)
	}
	costs := []float64{30, 28.2, 26.4, 24.6, 22.8, 21}
	for rank, want := range costs {
		room, hero, enemy := ready(t, rank)
		room.setStamina(hero, 100)
		blocks(room, hero, enemy)
		if cost := 100 - hero.stamina(); math.Abs(cost-want) > 1e-6 || hero.health != 100 {
			t.Errorf("rank %d: the blow costs %v stamina and leaves %d health, want %v and 100", rank, cost, hero.health, want)
		}
		// Exactly what it costs does not break the guard
		room, hero, enemy = ready(t, rank)
		room.setStamina(hero, want)
		if blocks(room, hero, enemy); hero.health != 100 || hero.act() != ActGuard {
			t.Errorf("rank %d: with %v stamina the hero is in %q with %d health", rank, want, hero.act(), hero.health)
		}
	}

	// 10 stamina are missing 20 / 1.5 = 13.3 of the damage at rank 0, and 11 / 1.05 = 10.5 at rank 5
	for rank, want := range map[int]int{0: 100 - 14, 5: 100 - 11} {
		room, hero, enemy := ready(t, rank)
		room.setStamina(hero, 10)
		if blocks(room, hero, enemy); hero.health != want || hero.act() != ActStagger {
			t.Errorf("rank %d: a guard with 10 stamina leaves %d health and the hero in %q, want %d and a stagger", rank, hero.health, hero.act(), want)
		}
	}

	// A blow that waits in its hold
	for _, tt := range []struct {
		before int
		move   string
		want   float64
	}{{0, "learn", 21}, {5, "unlearn", 30}} {
		room, hero, enemy := ready(t, tt.before)
		room.noteDelayOf(hero, 200*ms)
		room.setStamina(hero, 100)
		if blocks(room, hero, enemy); len(hero.unsettled) != 1 || hero.stamina() != 100 {
			t.Fatalf("%d blows wait, with %v stamina", len(hero.unsettled), hero.stamina())
		}
		for range 5 {
			room.act(hero, types.Action{Type: tt.move, Target: "bulwark"})
		}
		if room.run(300 * ms); math.Abs(100-hero.stamina()-tt.want) > 1e-6 || hero.health != 100 {
			t.Errorf("%s while the blow waits: it costs %v and leaves %d health, want %v and 100", tt.move, 100-hero.stamina(), hero.health, tt.want)
		}
	}
}

// AC2.3: a rank never gives health or stamina, and what is over is cut. no e2e because it needs exact ticks.
func TestSkills_NoFreeHealth(t *testing.T) {
	t.Parallel()
	has := func(what string, hero *Actor, health int, stamina float64) {
		t.Helper()
		if hero.health != health || math.Abs(hero.stamina()-stamina) > 1e-6 {
			t.Errorf("%s: %d health and %v stamina, want %d and %v", what, hero.health, hero.stamina(), health, stamina)
		}
	}
	room, hero := aloneAt(t, 3)
	room.run(time.Minute)
	room.learn(hero, "breath", 1)
	room.learn(hero, "vigor", 1)
	has("long rested", hero, 100, 100)
	if full := hero.numbers(); full.maxHealth != 108 || full.maxStamina != 106 {
		t.Errorf("full are %d and %d, want 108 and 106", full.maxHealth, full.maxStamina)
	}
	room.run(time.Second)
	has("a second later", hero, 100, 106)

	hero.health = 108
	room.guard(hero, true)
	room.run(tick)
	actIs(t, "with its guard up", hero, ActGuard)
	room.unlearn(hero, "breath", 1)
	has("Deep Breath taken back under a guard", hero, 108, 100)
	room.unlearn(hero, "vigor", 1)
	has("Vigor taken back under a guard", hero, 100, 100)
	room.guard(hero, false)
	room.run(tick)

	hero.health = 60
	room.setStamina(hero, 40)
	for range 10 {
		for _, skill := range []string{"vigor", "breath"} {
			room.learn(hero, skill, 1)
			room.unlearn(hero, skill, 1)
		}
	}
	has("to and fro", hero, 60, 40)
	// Nor does the pause begin anew or end: 800 ms, and then 40 in a second
	room.run(800 * ms)
	has("at the end of the pause", hero, 60, 40)
	room.run(500 * ms)
	has("half a second later", hero, 60, 60)
}

// AC2.4: a hero comes back with all the health and stamina that its skills give. no e2e because it is a variation of
// AC1.1.
func TestSkills_Respawn(t *testing.T) {
	t.Parallel()
	room, hero := aloneAt(t, 20)
	room.learn(hero, "vigor", 2)
	hero.health = 0
	if room.run(tick); !hero.dead {
		t.Fatal("the hero is not dead")
	}
	room.learn(hero, "vigor", 3)
	room.learn(hero, "breath", 5)
	room.run(Hero.Respawn + tick)
	if state := hero.GetState(); hero.dead || state[constants.StateHealth] != 140 || state[StateMaxHealth] != 140 || state[StateStamina] != 130 || state[StateMaxStamina] != 130 {
		t.Errorf("the hero is back with %v", state)
	}
}

// AC2.5: a rank changes the next blow, and none that has begun. no e2e because it needs exact ticks.
func TestSkills_BlowUnderWay(t *testing.T) {
	t.Parallel()
	blowUnderWay(t, func(room *testRoom, hero *Actor) {
		room.learn(hero, "edge", 5)
		room.learn(hero, "flight", 5)
	}, map[*Weapon]int{Sword: 35, Bow: 21})
}

// AC4.4: a reset takes the ranks with the levels, also from a hero that is away. no e2e because the page offers no reset.
func TestReset_Skills(t *testing.T) {
	t.Parallel()
	room, hero := aloneAt(t, 5)
	away := room.join("ben")
	away.xp = levels.start(5)
	for _, a := range []*Actor{hero, away} {
		room.learn(a, "vigor", 2)
		room.learn(a, "breath", 1)
	}
	room.run(tick)
	skillsAre(t, "before", hero, "vigor:2,breath:1")
	room.leave("ben")
	room.learn(hero, "edge", 1)
	room.rules.Reset()
	clear(room.saved) // As the engine does with those that are away
	room.run(tick)
	room.save()
	back := room.rejoin("ben")
	room.run(tick)
	for _, a := range []*Actor{hero, back} {
		skillsAre(t, "after the reset", a, "")
		if state := a.GetState(); a.freeSkillPoints() != 0 || state[constants.StateHealth] != 100 || state[StateMaxHealth] != 100 || state[StateMaxStamina] != 100 {
			t.Errorf("after the reset %s has %d free skill points and %v", a.GetID(), a.freeSkillPoints(), state)
		}
	}
}

// AC4.3: a hero whose saved ranks do not fit has all its skill points free, and nothing else changes, unless its attributes
// do not fit either. no e2e because no page can make such a world.
func TestLoad_SkillsThatDoNotFit(t *testing.T) {
	t.Parallel()
	const level5 = 800 // With 4 skill points and 12 attribute points
	for _, tt := range []struct{ attributes, skills, wantAttributes, want string }{
		{`{"str": 2, "con": 10}`, `{"vigor": 1, "bulwark": 3}`, "str:2,con:10", "vigor:1,bulwark:3"},
		{`{"str": 2}`, `{"edge": 4}`, "str:2", "edge:4"},
		{`{"str": 2}`, `{}`, "str:2", ""},
		// A skill that is gone
		{`{"str": 2}`, `{"luck": 1}`, "str:2", ""},
		{`{"str": 2}`, `{"edge": 1, "luck": 1}`, "str:2", ""},
		// No rank from 1 to the last
		{`{"str": 2}`, `{"edge": 0, "vigor": 1}`, "str:2", ""},
		{`{"str": 2}`, `{"edge": -1, "vigor": 1}`, "str:2", ""},
		{`{"str": 2}`, `{"edge": 1.5}`, "str:2", ""},
		{`{"str": 2}`, `{"edge": 1e300}`, "str:2", ""},
		// A need that is not met
		{`{"str": 2, "con": 9}`, `{"vigor": 1, "bulwark": 1}`, "str:2,con:9", ""},
		{`{"str": 2, "con": 10}`, `{"edge": 1, "bulwark": 1}`, "str:2,con:10", ""},
		// More ranks than points
		{`{"str": 2}`, `{"edge": 5}`, "str:2", ""},
		{`{"str": 2}`, `{"edge": 2, "vigor": 3}`, "str:2", ""},
		// Attributes that do not fit take along ranks that need them, but no others
		{`{"con": 13}`, `{"vigor": 1, "bulwark": 1}`, "", ""},
		{`{"con": 10, "luck": 1}`, `{"vigor": 1, "bulwark": 1}`, "", ""},
		{`{"con": 13}`, `{"vigor": 4}`, "", "vigor:4"},
	} {
		what := tt.attributes + " and " + tt.skills
		document := fmt.Sprintf(`{"Zones": {"test": {"version": 10, "items": []}}, "Heroes": {
			"username:ANN": {"version": 10, "xp": %d, "attributes": %s, "skills": %s},
			"username:BEN": {"version": 10, "xp": 160, "attributes": {"dex": 3}, "skills": {"flight": 2}}}}`, level5+5, tt.attributes, tt.skills)
		room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
		room = loadedRoom(t, room.gameMap, document)
		if len(room.saved) != 2 {
			t.Fatalf("%d heroes are saved", len(room.saved))
		}
		if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
			t.Errorf("%s: the world is refused: %v", what, err)
		}
		hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
		other := room.enter(engine.Join{PlayerID: "2", Name: "ben", Username: "BEN"})
		room.run(tick)
		attributesAre(t, what, hero, tt.wantAttributes)
		skillsAre(t, what, hero, tt.want)
		attributesAre(t, what+", the other", other, "dex:3")
		skillsAre(t, what+", the other", other, "flight:2")
		if hero.xp != level5+5 || levels.level(hero.xp) != 5 || tt.want == "" && hero.freeSkillPoints() != 4 {
			t.Errorf("%s: %d experience, level %d and %d free skill points", what, hero.xp, levels.level(hero.xp), hero.freeSkillPoints())
		}
	}

	// The last rank counts also where there are points for more
	saved, err := readHero(json.RawMessage(`{"version": 10, "xp": 53200, "skills": {"edge": 6}}`))
	if err != nil || saved.Skills != nil {
		t.Errorf("rank 6 of 5: %+v, %v", saved, err)
	}
	if saved, err = readHero(json.RawMessage(`{"version": 10, "xp": 53200, "skills": {"edge": 5, "vigor": 5}}`)); err != nil || len(saved.Skills) != 2 {
		t.Errorf("two last ranks: %+v, %v", saved, err)
	}
}

// A data file whose skills make no sense is refused with an error that names the entry.
func TestSkills_DataFile(t *testing.T) {
	t.Parallel()
	want := []SkillTree{
		{"Blade", "str", []Skill{
			{ID: "edge", Name: "Sharp Edge", LastRank: 5, PerRank: PerRank{AttackSet: "melee", DamagePercent: 8}},
			{ID: "bash", Name: "Bash", LastRank: 5, Active: &Active{
				AttackSet: "melee", Attack: attackEntry{Mechanic: MechanicSweep, WindupMs: 300, RecoveryMs: 400, ReachPx: 34, HalfArcRad: 1.05},
				StaggerMs: 600, Stamina: 25, CooldownMs: 4000, DamagePercent: 150, DamagePercentPerRank: 25,
			}},
			{ID: "whirl", Name: "Whirl", LastRank: 5, Active: &Active{
				AttackSet: "melee", Attack: attackEntry{Mechanic: MechanicSweep, WindupMs: 220, RecoveryMs: 380, ReachPx: 40, HalfArcRad: 3.1416},
				Stamina: 35, CooldownMs: 6000, DamagePercent: 110, DamagePercentPerRank: 15,
				Synergy: &Synergy{Skill: "bash", DamagePercentPerRank: 5}, PerPoint: ActiveExtras{ReachPx: 0.5},
			}, Needs: []Need{{Attribute: "str", Value: 20}, {Skill: "bash", Rank: 1}}},
		}},
		{"Bow", "dex", []Skill{
			{ID: "flight", Name: "True Flight", LastRank: 5, PerRank: PerRank{AttackSet: "ranged", DamagePercent: 8}},
			{ID: "heavy", Name: "Heavy Shot", LastRank: 5, Active: &Active{
				AttackSet: "ranged", Attack: attackEntry{Mechanic: MechanicShot, WindupMs: 500, RecoveryMs: 400, BoltRadiusPx: 8, BoltSpeedPxPerSec: 520, BoltRangePx: 420},
				Stamina: 25, CooldownMs: 4000, DamagePercent: 200, DamagePercentPerRank: 30, PerPoint: ActiveExtras{BoltRangePx: 2},
			}},
			{ID: "volley", Name: "Volley", LastRank: 5, Active: &Active{
				AttackSet: "ranged", Attack: attackEntry{Mechanic: MechanicShot, WindupMs: 300, RecoveryMs: 400, BoltRadiusPx: 5, BoltSpeedPxPerSec: 420, BoltRangePx: 360},
				Bolts: 3, BoltsApartRad: 0.2, Stamina: 28, CooldownMs: 6000, DamagePercent: 70, DamagePercentPerRank: 10,
				Synergy: &Synergy{Skill: "heavy", DamagePercentPerRank: 3}, PerPoint: ActiveExtras{BoltRangePx: 2},
			}, Needs: []Need{{Attribute: "dex", Value: 20}, {Skill: "heavy", Rank: 1}}},
		}},
		{"Endurance", "con", []Skill{
			{ID: "vigor", Name: "Vigor", LastRank: 5, PerRank: PerRank{HealthPercent: 8}},
			{ID: "breath", Name: "Deep Breath", LastRank: 5, PerRank: PerRank{StaminaPercent: 6}},
			{ID: "bulwark", Name: "Bulwark", LastRank: 5, PerRank: PerRank{GuardStaminaPercent: 6}, Needs: []Need{{Attribute: "con", Value: 20}, {Skill: "vigor", Rank: 1}}},
			{ID: "challenge", Name: "Challenge", LastRank: 5, Active: &Active{
				Attack:  attackEntry{Mechanic: MechanicTaunt, WindupMs: 300, RecoveryMs: 300, Heal: 20, TauntRadiusPx: 260, TauntMs: 6000},
				Stamina: 30, CooldownMs: 30000, HealPerRank: 5, PerPoint: ActiveExtras{Heal: 0.5, TauntRadiusPx: 2},
			}},
		}},
		{"Fire", "int", []Skill{
			{ID: "warmth", Name: "Warmth", LastRank: 5, PerRank: PerRank{ManaBackPercent: 15}},
			{ID: "firebolt", Name: "Firebolt", LastRank: 5, Active: &Active{
				Attack: attackEntry{Mechanic: MechanicShot, WindupMs: 300, RecoveryMs: 300, BoltRadiusPx: 6, BoltSpeedPxPerSec: 380, BoltRangePx: 380},
				Mana:   12, CooldownMs: 1500, Damage: 30, DamagePerRank: 8, PerPoint: ActiveExtras{DamagePercent: 1},
			}},
			{ID: "fireball", Name: "Fireball", LastRank: 5, Active: &Active{
				Attack: attackEntry{Mechanic: MechanicShot, WindupMs: 450, RecoveryMs: 400, BoltRadiusPx: 9, BoltSpeedPxPerSec: 320, BoltRangePx: 380, ExplosionRadiusPx: 60},
				Mana:   25, CooldownMs: 4000, Damage: 35, DamagePerRank: 9, Synergy: &Synergy{Skill: "firebolt", DamagePerRank: 3}, PerPoint: ActiveExtras{DamagePercent: 1},
			}, Needs: []Need{{Attribute: "int", Value: 20}, {Skill: "firebolt", Rank: 1}}},
		}},
		{"Frost", "int", []Skill{
			{ID: "chill", Name: "Deep Chill", LastRank: 5, PerRank: PerRank{SlowMs: 400}},
			{ID: "icebolt", Name: "Ice Bolt", LastRank: 5, Active: &Active{
				Attack: attackEntry{Mechanic: MechanicShot, WindupMs: 300, RecoveryMs: 300, BoltRadiusPx: 6, BoltSpeedPxPerSec: 360, BoltRangePx: 380},
				SlowMs: 2000, Mana: 12, CooldownMs: 2000, Damage: 20, DamagePerRank: 6, PerPoint: ActiveExtras{DamagePercent: 1},
			}},
			{ID: "nova", Name: "Frost Nova", LastRank: 5, Active: &Active{
				Attack: attackEntry{Mechanic: MechanicSweep, WindupMs: 350, RecoveryMs: 400, ReachPx: 100, HalfArcRad: 3.1416},
				SlowMs: 2000, Mana: 25, CooldownMs: 6000, Damage: 15, DamagePerRank: 5, Synergy: &Synergy{Skill: "icebolt", DamagePerRank: 2}, PerPoint: ActiveExtras{DamagePercent: 1},
			}, Needs: []Need{{Attribute: "int", Value: 20}, {Skill: "icebolt", Rank: 1}}},
		}},
		{"Lightning", "int", []Skill{
			{ID: "storm", Name: "Storm Mastery", LastRank: 5, PerRank: PerRank{SpellPercent: 8}},
			{ID: "lightning", Name: "Lightning", LastRank: 5, Active: &Active{
				Attack:      attackEntry{Mechanic: MechanicShot, WindupMs: 350, RecoveryMs: 300, BoltRadiusPx: 5, BoltSpeedPxPerSec: 900, BoltRangePx: 400},
				GoesThrough: true, Mana: 14, CooldownMs: 2500, Damage: 22, DamagePerRank: 6, PerPoint: ActiveExtras{DamagePercent: 1},
			}},
			{ID: "chain", Name: "Chain Lightning", LastRank: 5, Active: &Active{
				Attack: attackEntry{Mechanic: MechanicChain, WindupMs: 400, RecoveryMs: 400, HalfArcRad: 0.5, ChainFirstPx: 240, ChainNextPx: 120, ChainStrikes: 3},
				Mana:   28, CooldownMs: 6000, Damage: 28, DamagePerRank: 7, Synergy: &Synergy{Skill: "lightning", DamagePerRank: 3}, PerPoint: ActiveExtras{DamagePercent: 1},
			}, Needs: []Need{{Attribute: "int", Value: 20}, {Skill: "lightning", Rank: 1}}},
		}},
	}
	if levels.SkillPointsPerLevel != 1 || !reflect.DeepEqual(levels.SkillTrees, want) {
		t.Errorf("%d skill points per level for %+v", levels.SkillPointsPerLevel, levels.SkillTrees)
	}
	if want := (ActiveSavings{CooldownPercent: 0.5, CostPercent: 0.25}); levels.ActivePerPoint != want {
		t.Errorf("a point gives active skills %+v, want %+v", levels.ActivePerPoint, want)
	}
	var all []Skill
	for _, tree := range want {
		all = append(all, tree.Skills...)
	}
	if !reflect.DeepEqual(levels.skills, all) {
		t.Errorf("all skills are %+v", levels.skills)
	}
	const con, vigor = `{"attribute": "con", "value": 20}`, `{"skill": "vigor", "rank": 1}`
	for _, tt := range []struct{ old, new, entry, want string }{
		{`"skillPointsPerLevel": 1,`, ``, "", "skillPointsPerLevel"},
		{`"skillTrees": [`, `"skillTrees": [], "others": [`, "", "others"},
		{`"name": "Blade"`, `"name": ""`, "tree", "name"},
		{`"name": "Bow", "attribute": "dex"`, `"name": "Bow"`, `"Bow"`, "attribute"},
		{`"cooldownPercent": 0.5`, `"cooldownPercent": 2`, "activePerPoint", "cooldownPercent"},
		{`"costPercent": 0.25`, `"costPercent": -1`, "activePerPoint", "costPercent"},
		{`"flight"`, `"edge"`, `"edge"`, "two"},
		{`"flight"`, `"d,x"`, `"d,x"`, "letters"},
		{`"True Flight"`, `""`, `"flight"`, "name"},
		{`"Vigor", "lastRank": 5`, `"Vigor", "lastRank": 0`, `"vigor"`, "lastRank"},
		{`"healthPercent": 8`, `"healthPercent": -8`, `"vigor"`, "below 0"},
		{`"healthPercent": 8`, ``, `"vigor"`, "something"},
		{`"attackSet": "melee", "damagePercent": 8`, `"damagePercent": 8`, `"edge"`, "attackSet"},
		{`"attackSet": "melee", "damagePercent": 8`, `"attackSet": "magic", "damagePercent": 8`, `"edge"`, "magic"},
		{con, `{"attribute": "luck", "value": 20}`, `"bulwark"`, "luck"},
		{con, `{"attribute": "con", "value": 10}`, `"bulwark"`, "value"},
		{con, `{"attribute": "con", "value": 68}`, `"bulwark"`, "value"},
		{con, `{}`, `"bulwark"`, "one of"},
		{con, `{"attribute": "con", "value": 20, "skill": "vigor", "rank": 1}`, `"bulwark"`, "one of"},
		{vigor, `{"skill": "vigor"}`, `"bulwark"`, "rank"},
		{vigor, `{"skill": "vigor", "rank": 6}`, `"bulwark"`, "rank"},
		{vigor, `{"skill": "bulwark", "rank": 1}`, `"bulwark"`, "not before it"},
		// Active skills
		{`"name": "Bash", "lastRank": 5`, `"name": "Bash", "lastRank": 5, "perRank": {"healthPercent": 8}`, `"bash"`, "one of"},
		{`"attackSet": "melee", "stamina": 25`, `"stamina": 25`, `"bash"`, "attackSet"},
		{`"stamina": 25`, `"stamina": 0`, `"bash"`, "stamina"},
		{`"cooldownMs": 4000`, `"cooldownMs": 0`, `"bash"`, "cooldownMs"},
		{`"damagePercent": 150`, `"damagePercent": 0`, `"bash"`, "damagePercent"},
		{`"staggerMs": 600`, `"staggerMs": 249`, `"bash"`, "250"},
		{`"staggerMs": 600`, `"bolts": 3, "boltsApartRad": 0.2`, `"bash"`, "bolts"},
		{`"bolts": 3`, `"bolts": 1`, `"volley"`, "bolts"},
		{`"bolts": 3, `, ``, `"volley"`, "boltsApartRad"},
		{`"mechanic": "sweep", "windupMs": 300`, `"mechanic": "leap", "windupMs": 300`, `"bash"`, "leap"},
		{`"mechanic": "sweep", "windupMs": 300`, `"mechanic": "charge", "windupMs": 300`, `"bash"`, "charge"},
		{`"windupMs": 300, "recoveryMs": 400, "reachPx": 34`, `"windupMs": 300, "recoveryMs": 400`, `"bash"`, "reachPx"},
		{`"windupMs": 300, "recoveryMs": 400, "reachPx": 34`, `"windupMs": 300, "recoveryMs": 400, "reachPx": 34, "damage": 3`, `"bash"`, "damage"},
		{`"synergy": {"skill": "bash"`, `"synergy": {"skill": "whirl"`, `"whirl"`, "not before it"},
		{`"bash", "damagePercentPerRank": 5`, `"bash", "damagePercentPerRank": 0`, `"whirl"`, "damagePercentPerRank"},
		{`"perPoint": {"reachPx": 0.5}`, `"perPoint": {"boltRangePx": 0.5}`, `"whirl"`, "perPoint"},
		{`"perPoint": {"reachPx": 0.5}`, `"perPoint": {"reachPx": -1}`, `"whirl"`, "below 0"},
		{`"perPoint": {"reachPx": 0.5}`, `"perPoint": {"reachPx": 0.5, "heal": 1}`, `"whirl"`, "only a taunt"},
		{`"damagePercent": 150`, `"damagePercent": 150, "healPerRank": 1`, `"bash"`, "healPerRank"},
		{`"reachPx": 34`, `"reachPx": 34, "tauntRadiusPx": 260`, `"bash"`, "tauntRadiusPx"},
		{`"stamina": 30`, `"stamina": 30, "attackSet": "melee"`, `"challenge"`, "attackSet"},
		{`"stamina": 30`, `"stamina": 30, "damagePercent": 100`, `"challenge"`, "damagePercent"},
		{`"stamina": 30`, `"stamina": 30, "synergy": {"skill": "bash", "damagePercentPerRank": 5}`, `"challenge"`, "synergy"},
		{`"stamina": 30`, `"stamina": 0`, `"challenge"`, "stamina"},
		{`"healPerRank": 5`, `"healPerRank": 0`, `"challenge"`, "healPerRank"},
		{`{"heal": 0.5, "tauntRadiusPx": 2}`, `{"heal": -0.5, "tauntRadiusPx": 2}`, `"challenge"`, "below 0"},
		{`{"heal": 0.5, "tauntRadiusPx": 2}`, `{"heal": 0.5, "reachPx": 2}`, `"challenge"`, "reachPx"},
		{`"tauntRadiusPx": 260, `, ``, `"challenge"`, "tauntRadiusPx"},
		{`, "tauntMs": 6000`, ``, `"challenge"`, "tauntMs"},
		{`"tauntMs": 6000`, `"tauntMs": 6000, "damage": 3`, `"challenge"`, "damage"},
		// Spells
		{`"manaBackPercent": 15`, `"manaBackPercent": -15`, `"warmth"`, "below 0"},
		{`"mana": 12`, `"mana": 0`, `"firebolt"`, "one of stamina and mana"},
		{`"mana": 12`, `"mana": -12`, `"firebolt"`, "mana"},
		{`"mana": 12`, `"mana": 12, "stamina": 12`, `"firebolt"`, "one of stamina and mana"},
		{`"stamina": 25`, `"stamina": 25, "mana": 25`, `"bash"`, "one of stamina and mana"},
		{`"stamina": 30`, `"mana": 30`, `"challenge"`, "stamina"},
		{`"mana": 12`, `"mana": 12, "attackSet": "melee"`, `"firebolt"`, "attackSet"},
		{`"mana": 12`, `"mana": 12, "damagePercent": 100`, `"firebolt"`, "damagePercent"},
		{`"mana": 12`, `"mana": 12, "staggerMs": 600`, `"firebolt"`, "staggerMs"},
		{`"mana": 12`, `"mana": 12, "bolts": 3, "boltsApartRad": 0.2`, `"firebolt"`, "bolts"},
		{`"damage": 30, `, ``, `"firebolt"`, "damage"},
		{`"damagePerRank": 8, `, ``, `"firebolt"`, "damagePerRank"},
		{`"cooldownMs": 1500`, `"cooldownMs": 0`, `"firebolt"`, "cooldownMs"},
		{`"boltRadiusPx": 6, `, ``, `"firebolt"`, "boltRadiusPx"},
		{`"mechanic": "shot", "windupMs": 300, "recoveryMs": 300, "boltRadiusPx": 6, "boltSpeedPxPerSec": 380, "boltRangePx": 380`, `"mechanic": "charge", "windupMs": 300, "recoveryMs": 300, "chargeSpeedPxPerSec": 400, "chargeMs": 300`, `"firebolt"`, "a spell must be"},
		{`"reachPx": 100`, `"reachPx": 100, "explosionRadiusPx": 60`, `"nova"`, "explosionRadiusPx"},
		{`"spellPercent": 8`, `"spellPercent": -8`, `"storm"`, "below 0"},
		{`"staggerMs": 600`, `"goesThrough": true`, `"bash"`, "goesThrough"},
		{`"healPerRank": 5`, `"healPerRank": 5, "goesThrough": true`, `"challenge"`, "goesThrough"},
		{`"damage": 35, `, `"damage": 35, "goesThrough": true, `, `"fireball"`, "goesThrough"},
		{`"damage": 28, `, `"damage": 28, "goesThrough": true, `, `"chain"`, "goesThrough"},
		{`"chainNextPx": 120, `, ``, `"chain"`, "chainNextPx"},
		{`"chainStrikes": 3`, `"chainStrikes": 3, "reachPx": 30`, `"chain"`, "another mechanic"},
		{`"reachPx": 34`, `"reachPx": 34, "chainStrikes": 3`, `"bash"`, "chainStrikes"},
		{`"mechanic": "sweep", "windupMs": 300`, `"mechanic": "chain", "windupMs": 300`, `"bash"`, "only a spell"},
		{`"slowMs": 400`, `"slowMs": -400`, `"chill"`, "below 0"},
		{`"slowMs": 400`, `"slowMs": 0`, `"chill"`, "something"},
		{`"slowMs": 2000`, `"slowMs": -2000`, `"icebolt"`, "slowMs"},
		{`"staggerMs": 600`, `"slowMs": -600`, `"bash"`, "slowMs"},
		{`"healPerRank": 5`, `"healPerRank": 5, "slowMs": 600`, `"challenge"`, "slowMs"},
		{`"boltRangePx": 380}`, `"boltRangePx": 380, "slowMs": 600}`, "", "slowMs"},
		{`"explosionRadiusPx": 60`, `"explosionRadiusPx": -60`, `"fireball"`, "explosionRadiusPx"},
		{`"reachPx": 34`, `"reachPx": 34, "explosionRadiusPx": 60`, `"bash"`, "explosionRadiusPx"},
		{`"skill": "firebolt", "damagePerRank": 3`, `"skill": "fireball", "damagePerRank": 3`, `"fireball"`, "not before it"},
		{`"skill": "firebolt", "damagePerRank": 3`, `"skill": "firebolt"`, `"fireball"`, "damagePerRank"},
		{`"skill": "firebolt", "damagePerRank": 3`, `"skill": "firebolt", "damagePerRank": 3, "damagePercentPerRank": 3`, `"fireball"`, "damagePercentPerRank"},
		{`"perPoint": {"reachPx": 0.5}`, `"perPoint": {"reachPx": 0.5, "damagePercent": 1}`, `"whirl"`, "damagePercent in perPoint"},
		{`"damagePercent": 150`, `"damagePercent": 150, "damage": 3`, `"bash"`, "damage"},
		// Vigor would come after the skill that needs it
		{`"perRank": {"attackSet": "ranged", "damagePercent": 8}`, `"perRank": {"attackSet": "ranged", "damagePercent": 8}, "needs": [` + vigor + `]`, `"flight"`, "not before it"},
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
