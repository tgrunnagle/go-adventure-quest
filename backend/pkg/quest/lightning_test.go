package quest

import (
	"cmp"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// stormField returns a room with a hero at (600, 600) that looks to the right, has 20 Intelligence and a rank of both spells
// of Lightning, and enemies of some cells that do nothing by themselves at some places. It returns these in the order of the
// cells, which is that in the room for those of one kind.
func stormField(t *testing.T, rows []string, cells string, places ...place) (*testRoom, *Actor, []*Actor) {
	t.Helper()
	room, hero := field(t, rows, cells)
	hero.xp = levels.most()
	room.raise(hero, "int", 10)
	room.learn(hero, "lightning", 1)
	room.learn(hero, "chain", 1)
	room.put(hero, 600, 600)
	room.look(hero, 0)
	enemies := make([]*Actor, len(places))
	for i := range places {
		enemies[i] = room.enemy(i)
	}
	slices.SortFunc(enemies, func(a, b *Actor) int { return cmp.Compare(a.x, b.x) }) // Which is how field places them
	for i, at := range places {
		room.settle(enemies[i], at.x, at.y)
		enemies[i].stagger(time.Hour)
	}
	return room, hero, enemies
}

// raiseGuard puts up the guard of an enemy that did nothing, in a direction, with so much stamina. A tick would let it turn
// to its target, or take the guard down without one.
func (r *testRoom) raiseGuard(enemy *Actor, dir, stamina float64) {
	enemy.doing, enemy.guardUp, enemy.guardFrom, enemy.dir = "", true, r.clock.Now(), dir
	enemy.staminaLeft, enemy.staminaBackFrom = stamina, r.clock.Now().Add(time.Hour)
}

// struckIn returns the places among some enemies of those that a hero harmed, in the order of its hits.
func struckIn(enemies []*Actor, hero *Actor, events []*game_objects.GameEvent) []int {
	var struck []int
	for _, hit := range hitsBy(events, hero) {
		struck = append(struck, slices.IndexFunc(enemies, func(a *Actor) bool { return a.GetID() == hit.Data["objectID"] }))
	}
	return struck
}

// AC2.2: whom a Lightning harms, and where it ends. no e2e because it needs exact places; the browser test is that of AC2.1.
func TestLightning_GoesThrough(t *testing.T) {
	t.Parallel()
	const damage = 24 // With 20 Intelligence
	wall := empty(80, 60)
	for y := 20; y < 40; y++ {
		wall = with(wall, 40, y, 'B') // From x 800 to 820
	}
	guarded := func(dir, stamina float64) func(*testRoom, []*Actor) {
		return func(room *testRoom, enemies []*Actor) { room.raiseGuard(enemies[1], dir, stamina) }
	}
	for _, tt := range []struct {
		name   string
		rows   []string
		cells  string
		places []place
		// ready is what comes before the bolt flies, or nil. Then no tick passes until its end
		ready func(room *testRoom, enemies []*Actor)
		// lost is what each enemy loses, and order those that are hit, from the first on
		lost  []int
		order []int
		// endX is where the bolt ends
		endX float64
	}{
		{"three in a row, of which two touch each other", nil, "EEE", []place{{828, 600}, {700, 600}, {800, 605}}, nil,
			[]int{damage, damage, damage}, []int{1, 2, 0}, 1000},
		// It touches both first in the same tick, the later one in the room before the other
		{"two in one tick", nil, "EE", []place{{706, 600}, {700, 600}}, nil, []int{damage, damage}, []int{1, 0}, 1000},
		{"two that stand in the hero", nil, "EE", []place{{610, 600}, {605, 600}}, func(room *testRoom, enemies []*Actor) {
			room.put(enemies[0], 610, 600) // They have pushed each other away
			room.put(enemies[1], 605, 600)
		}, []int{damage, damage}, []int{1, 0}, 1000},
		{"at the edge of its way, and beside it", nil, "EE", []place{{700, 618.9}, {750, 619.1}}, nil, []int{damage, 0}, []int{0}, 1000},
		{"a wall", wall, "EE", []place{{750, 600}, {840, 600}}, nil, []int{damage, 0}, []int{0}, 795},
		{"its range", nil, "EE", []place{{1018, 600}, {1020, 600}}, nil, []int{damage, 0}, []int{0}, 1000},
		{"a guard that stops it", nil, "ESE", []place{{700, 600}, {760, 600}, {820, 600}}, guarded(math.Pi, 100), []int{damage, 0, 0}, []int{0}, 0},
		{"a guard that looks away", nil, "ESE", []place{{700, 600}, {760, 600}, {820, 600}}, guarded(0, 100), []int{damage, damage, damage}, []int{0, 1, 2}, 1000},
		// 24 damage cost 36 stamina, and 12 pay for 8 of them
		{"a guard that it breaks", nil, "ESE", []place{{700, 600}, {760, 600}, {820, 600}}, guarded(math.Pi, 12), []int{damage, 16, damage}, []int{0, 1, 2}, 1000},
		{"one that it kills", nil, "EE", []place{{700, 600}, {760, 600}}, func(_ *testRoom, enemies []*Actor) { enemies[0].health = 5 }, []int{150, damage}, []int{0, 1}, 1000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rows := tt.rows
			if rows == nil {
				rows = empty(80, 60)
			}
			room, hero, enemies := stormField(t, rows, tt.cells, tt.places...)
			ally := room.join("ben")
			room.put(ally, 720, 600)
			room.use(hero, "lightning")
			events := room.run(380 * ms)
			if len(room.bolts()) != 1 {
				t.Fatalf("%d bolts fly", len(room.bolts()))
			}
			if tt.ready != nil {
				tt.ready(room, enemies)
			}
			bolt, flew := room.bolts()[0], 0
			for ; len(room.rules.bolts) > 0 && flew < 100; flew++ {
				if tt.ready != nil {
					events = append(events, room.rules.fly(bolt, tick.Seconds())...)
				} else {
					events = append(events, room.run(tick)...)
				}
			}
			for i, lost := range tt.lost {
				enemy := enemies[i]
				if got := enemy.kind.MaxHealth - enemy.health; got != lost {
					t.Errorf("the enemy at %v loses %d health, want %d", tt.places[i], got, lost)
				}
			}
			if got := struckIn(enemies, hero, events); !reflect.DeepEqual(got, tt.order) {
				t.Errorf("it hits %v, want %v", got, tt.order)
			}
			if tt.endX != 0 && math.Abs(bolt.x-tt.endX) > 1e-3 {
				t.Errorf("it ends at x = %v, want %v", bolt.x, tt.endX)
			}
			if tt.endX == 0 && (flew > 10 || bolt.x > 760) {
				t.Errorf("it ends at x = %v after %d ticks, want at the guard", bolt.x, flew)
			}
			if ally.health != Hero.MaxHealth {
				t.Errorf("it harms a hero: %d health", ally.health)
			}
		})
	}

	// Any other bolt still ends at the first that it hits
	room, hero, enemies := stormField(t, empty(80, 60), "EE", place{700, 600}, place{760, 600})
	room.learn(hero, "firebolt", 1)
	room.use(hero, "firebolt")
	if got := len(hitsBy(room.run(2*time.Second), hero)); got != 1 || enemies[1].health != Skeleton.MaxHealth {
		t.Errorf("a Firebolt hits %d times", got)
	}
}

// AC2.3: whom a Chain Lightning strikes, in which order, and what it says of that. no e2e because it needs exact places and
// level 5; the browser test is that of AC2.1.
func TestChain_WhoIsStruck(t *testing.T) {
	t.Parallel()
	const damage = 34 // With 20 Intelligence
	at := func(distance, angle float64) place {
		return place{600 + distance*math.Cos(angle), 600 + distance*math.Sin(angle)}
	}
	// A wall from x 760 to 780, above y 600
	wall := empty(80, 60)
	for y := 10; y < 30; y++ {
		wall = with(wall, 38, y, 'B')
	}
	guarded := func(i int, dir, stamina float64) func(*testRoom, []*Actor) {
		return func(room *testRoom, enemies []*Actor) { room.raiseGuard(enemies[i], dir, stamina) }
	}
	for _, tt := range []struct {
		name   string
		rows   []string
		cells  string
		places []place
		// ready is what comes before the strikes, or nil. Then they come without a tick
		ready func(room *testRoom, enemies []*Actor)
		// way are the enemies that it reaches, one after the other, and lost is what each enemy loses
		way, lost []int
	}{
		// The one at 700 is the nearest ahead, then the one 60 px from that, and not the one that is nearer to the hero
		{"three of four", nil, "EEEE", []place{{870, 600}, {760, 600}, {700, 600}, {700, 690}}, nil,
			[]int{2, 1, 3}, []int{0, damage, damage, damage}},
		{"the nearest of the last, not of the hero", nil, "EEEE", []place{{700, 600}, {800, 600}, {900, 600}, {610, 660}}, nil,
			[]int{0, 1, 2}, []int{damage, damage, damage, 0}},
		{"the first in the room of two as near", nil, "EEE", []place{{700, 600}, {700, 700}, {700, 500}}, nil,
			[]int{0, 1}, []int{damage, damage, 0}},
		{"never the same again", nil, "EE", []place{{700, 600}, {760, 600}}, nil, []int{0, 1}, []int{damage, damage}},
		{"just near enough", nil, "EEE", []place{{839.9, 600}, {959.8, 600}, {1079.9, 600}}, nil, []int{0, 1}, []int{damage, damage, 0}},
		{"just too far", nil, "EE", []place{{840.1, 600}, {900, 600}}, nil, nil, []int{0, 0}},
		{"just ahead", nil, "E", []place{at(200, 0.49)}, nil, []int{0}, []int{damage}},
		{"just beside", nil, "E", []place{at(200, -0.51)}, nil, nil, []int{0}},
		{"one in the same place", nil, "E", []place{{600, 600}}, nil, []int{0}, []int{damage}},
		{"behind the hero, but near the first", nil, "EE", []place{{640, 600}, {540, 600}}, nil, []int{0, 1}, []int{damage, damage}},
		// The second is the nearest to the hero, and to the first, and the wall hides it from both
		{"a wall", wall, "EEE", []place{{790, 560}, {740, 590}, {740, 680}}, nil, []int{1, 2}, []int{0, damage, damage}},
		{"a wall before the first", wall, "E", []place{{800, 560}}, nil, nil, []int{0}},
		{"a guard first", nil, "SEE", []place{{700, 600}, {760, 600}, {780, 600}}, guarded(0, math.Pi, 100), []int{0}, []int{0, 0, 0}},
		// The first is above the second, and the hero to its left
		{"a second that looks at the first", nil, "ESE", []place{{700, 600}, {700, 690}, {700, 780}}, guarded(1, -math.Pi/2, 100),
			[]int{0, 1}, []int{damage, 0, 0}},
		{"a second that looks away from the first", nil, "ESE", []place{{700, 600}, {700, 690}, {700, 780}}, guarded(1, math.Pi/2, 100),
			[]int{0, 1, 2}, []int{damage, damage, damage}},
		{"a second that looks at the hero", nil, "ESE", []place{{700, 600}, {700, 690}, {700, 780}}, func(room *testRoom, enemies []*Actor) {
			room.raiseGuard(enemies[1], math.Atan2(-90, -100), 100)
			enemies[1].kind.Guard.HalfArcRad = 0.5
		}, []int{0, 1, 2}, []int{damage, damage, damage}},
		// 34 damage cost 51 stamina, and 15 pay for 10 of them
		{"a guard that it breaks", nil, "SE", []place{{700, 600}, {760, 600}}, guarded(0, math.Pi, 15), []int{0, 1}, []int{24, damage}},
		{"one that it kills", nil, "EE", []place{{700, 600}, {760, 600}}, func(_ *testRoom, enemies []*Actor) { enemies[0].health = 5 }, []int{0, 1}, []int{150, damage}},
		{"the dead", nil, "EE", []place{{700, 600}, {760, 600}}, func(_ *testRoom, enemies []*Actor) { enemies[0].health, enemies[0].dead = 0, true },
			[]int{1}, []int{150, damage}},
		{"nobody", nil, "E", []place{{300, 600}}, nil, nil, []int{0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rows := tt.rows
			if rows == nil {
				rows = empty(80, 60)
			}
			room, hero, enemies := stormField(t, rows, tt.cells, tt.places...)
			ally := room.join("ben")
			room.put(ally, 650, 600)
			hero.setMana(100)
			room.use(hero, "chain")
			room.run(tick)
			if left := hero.cooldowns[levels.skill("chain")].Sub(room.clock.Now()); left != 5700*ms || math.Abs(hero.mana()-(100.072-27.3)) > 1e-9 {
				t.Errorf("it costs %v mana, and has a cooldown of %v", 100.072-hero.mana(), left)
			}
			if events := room.run(380 * ms); len(ofType(events, EventChained)) != 0 || len(hitsBy(events, hero)) != 0 {
				t.Error("it strikes before the end of its wind-up")
			}
			var events []*game_objects.GameEvent
			if tt.ready != nil {
				tt.ready(room, enemies)
				events = room.rules.strike(hero, hero.attack())
			} else {
				events = room.run(tick)
			}

			points := [][2]float64{{600, 600}}
			var hit []int
			for _, i := range tt.way {
				points = append(points, [2]float64{tt.places[i].x, tt.places[i].y})
				if tt.lost[i] > 0 {
					hit = append(hit, i)
				}
			}
			if !room.rules.IsPublicEvent(EventChained) {
				t.Error("clients do not get the event")
			}
			chained := ofType(events, EventChained)
			if want := (map[string]interface{}{"attackerID": hero.GetID(), "x": 600.0, "y": 600.0, "points": points}); len(chained) != 1 || !reflect.DeepEqual(chained[0].Data, want) {
				t.Errorf("it says %v, want once %v", chained, want)
			}
			if got := struckIn(enemies, hero, events); !reflect.DeepEqual(got, hit) {
				t.Errorf("it hits %v, want %v", got, hit)
			}
			for i, lost := range tt.lost {
				enemy := enemies[i]
				if got := enemy.kind.MaxHealth - enemy.health; got != lost {
					t.Errorf("the enemy at %v loses %d health, want %d", tt.places[i], got, lost)
				}
			}
			if tt.ready != nil {
				return
			}
			if later := room.run(time.Second); len(ofType(later, EventChained)) != 0 || len(hitsBy(later, hero)) != 0 || len(room.bolts()) != 0 {
				t.Error("it goes on after its tick")
			}
			if ally.health != Hero.MaxHealth || hero.health != Hero.MaxHealth {
				t.Errorf("the heroes have %d and %d health", hero.health, ally.health)
			}
		})
	}

	t.Run("who has no target looks where the hero stood", func(t *testing.T) {
		t.Parallel()
		room, hero, enemies := stormField(t, empty(80, 60), "EE", place{700, 600}, place{800, 600})
		room.use(hero, "chain")
		room.run(400 * ms)
		for i := range 2 {
			enemies[i].brain.pursue(nil)
		}
		room.run(tick)
		for i := range 2 {
			if b := enemies[i].brain; b.target != hero || b.seenX != 600 || b.seenY != 600 {
				t.Errorf("enemy %d goes for %v, last seen at (%v, %v)", i, b.target, b.seenX, b.seenY)
			}
		}
	})
}

// frostAndLightning are the four spells, with what each has at 10, 20 and 67 Intelligence.
var frostAndLightning = []struct {
	id, first string
	// damage is by the rank and then by the Intelligence, with a rank of first
	damage   [5][3]int
	mana     [3]float64
	cooldown [3]time.Duration
}{
	{"icebolt", "", [5][3]int{{20, 22, 31}, {26, 29, 41}, {32, 35, 50}, {38, 42, 60}, {44, 48, 69}},
		[3]float64{12, 11.7, 10.29}, [3]time.Duration{2 * time.Second, 1900 * ms, 1430 * ms}},
	{"nova", "icebolt", [5][3]int{{17, 19, 27}, {22, 24, 35}, {27, 30, 42}, {32, 35, 50}, {37, 41, 58}},
		[3]float64{25, 24.375, 21.4375}, [3]time.Duration{6 * time.Second, 5700 * ms, 4290 * ms}},
	{"lightning", "", [5][3]int{{22, 24, 35}, {28, 31, 44}, {34, 37, 53}, {40, 44, 63}, {46, 51, 72}},
		[3]float64{14, 13.65, 12.005}, [3]time.Duration{2500 * ms, 2375 * ms, 1787500 * time.Microsecond}},
	{"chain", "lightning", [5][3]int{{31, 34, 49}, {38, 42, 60}, {45, 50, 71}, {52, 57, 82}, {59, 65, 93}},
		[3]float64{28, 27.3, 24.01}, [3]time.Duration{6 * time.Second, 5700 * ms, 4290 * ms}},
}

// AC3.1: damage, mana and cooldown of the four spells, and that nothing else changes them. no e2e because these ranks take
// many minutes of play; the browser tests are those of AC1.1 and AC2.1.
func TestFrostAndLightning_Numbers(t *testing.T) {
	t.Parallel()
	check := func(what string, hero *Actor, skill string, damage int, mana float64, cooldown time.Duration) {
		t.Helper()
		use := hero.use(levels.skill(skill), hero.weapon())
		if use.attack.Damage != damage || math.Abs(use.cost-mana) > 1e-9 || use.cooldown != cooldown {
			t.Errorf("%s: %s does %d damage for %v mana and %v, want %d, %v and %v", what, skill, use.attack.Damage, use.cost, use.cooldown, damage, mana, cooldown)
		}
	}
	for _, spell := range frostAndLightning {
		for _, weapon := range []*Weapon{Sword, Bow} {
			for i, points := range []int{0, 10, 57} {
				for rank := 1; rank <= 5; rank++ {
					room, hero := aloneAt(t, 20)
					if weapon != Sword {
						room.arm(hero, weapon)
					}
					room.raise(hero, "int", points)
					// Passive skills of other trees do nothing for it
					ranks := map[string]int{"edge": 5, "flight": 5, "warmth": 5, "chill": 5}
					if spell.id == "icebolt" || spell.id == "nova" {
						ranks["storm"] = 5
					}
					if spell.first != "" {
						ranks[spell.first] = 1
					}
					ranks[spell.id] = rank
					setRanks(hero, ranks)
					check(weapon.ID, hero, spell.id, spell.damage[rank-1][i], spell.mana[i], spell.cooldown[i])
				}
			}
		}
	}

	// The last column of the table of the issue, with 5 ranks of all
	room, hero := aloneAt(t, 20)
	room.raise(hero, "int", 57)
	setRanks(hero, map[string]int{"icebolt": 5, "nova": 5, "storm": 5, "lightning": 5, "chain": 5})
	check("all of it", hero, "icebolt", 69, 10.29, 1430*ms)
	check("all of it", hero, "nova", 71, 21.4375, 4290*ms)
	check("all of it", hero, "lightning", 91, 12.005, 1787500*time.Microsecond)
	check("all of it", hero, "chain", 140, 24.01, 4290*ms)

	// Each rank of Storm Mastery adds 8%, and one of Deep Chill 0.4 s to both slows, and to nothing else
	for rank := range 6 {
		_, hero := aloneAt(t, 20)
		setRanks(hero, map[string]int{"storm": rank, "chill": rank, "firebolt": 1, "icebolt": 1, "nova": 1, "lightning": 1, "chain": 1})
		check("Storm Mastery", hero, "lightning", []int{22, 24, 26, 27, 29, 31}[rank], 14, 2500*ms)
		check("Storm Mastery", hero, "chain", []int{31, 33, 36, 38, 41, 43}[rank], 28, 6*time.Second)
		check("Storm Mastery", hero, "firebolt", 30, 12, 1500*ms)
		for skill, want := range map[string]time.Duration{
			"icebolt": 2*time.Second + time.Duration(rank)*400*ms, "nova": 2*time.Second + time.Duration(rank)*400*ms, "firebolt": 0, "lightning": 0, "chain": 0,
		} {
			if got := hero.use(levels.skill(skill), hero.weapon()).attack.Slow; got != want {
				t.Errorf("with rank %d of Deep Chill %s slows for %v, want %v", rank, skill, got, want)
			}
		}
	}

	// And those are what happens, with a real cast
	for _, tt := range []struct {
		id               string
		damage           int
		windup, recovery time.Duration
	}{
		{"icebolt", 20, 300 * ms, 300 * ms}, {"nova", 17, 350 * ms, 400 * ms},
		{"lightning", 22, 350 * ms, 300 * ms}, {"chain", 31, 400 * ms, 400 * ms},
	} {
		room, hero, enemy := against(t, "R", Sword, 100)
		setRanks(hero, map[string]int{"icebolt": 1, "nova": 1, "lightning": 1, "chain": 1})
		stamina := hero.stamina()
		room.use(hero, tt.id)
		room.run(tick)
		atkIs(t, "as the cast begins", hero, tt.id)
		wound := 0
		for ; hero.swing() == SwingWindup; wound++ {
			room.run(tick)
		}
		recovered := 0
		for ; hero.swing() == SwingRecovery; recovered++ {
			room.run(tick)
		}
		rounded := func(d time.Duration) int { return int((d + tick - 1) / tick) }
		if wound != rounded(tt.windup) || wound+recovered != rounded(tt.windup+tt.recovery) || hero.stamina() != stamina {
			t.Errorf("%s winds up for %d ticks and recovers for %d, with %v stamina", tt.id, wound, recovered, hero.stamina())
		}
		if room.run(time.Second); enemy.health != Brute.MaxHealth-tt.damage {
			t.Errorf("%s takes %d health, want %d", tt.id, Brute.MaxHealth-enemy.health, tt.damage)
		}
	}
}

// AC3.4: a world of the version before opens with its attributes, ranks and hotbars, and is saved in the new version. no
// e2e because it needs an older world.
func TestLoad_BeforeFrost(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	room = loadedRoom(t, room.gameMap, `{"Zones": {"test": {"version": 11, "items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30}]}}, "Heroes": {
		"username:ANN": {"version": 11, "xp": 805, "attributes": {"int": 10, "con": 2}, "skills": {"bash": 1, "firebolt": 1, "fireball": 1}, "slots": ["", "fireball", "bash", "firebolt"]}}}`)
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
		t.Errorf("the world is refused: %v", err)
	}
	if len(room.rules.items) != 1 {
		t.Errorf("the zone has %d items", len(room.rules.items))
	}
	hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
	room.run(tick)
	attributesAre(t, "opened", hero, "con:2,int:10")
	skillsAre(t, "opened", hero, "bash:1,firebolt:1,fireball:1")
	barIs(t, "opened", room, hero, ",fireball,bash,firebolt")
	if hero.freeSkillPoints() != 1 {
		t.Errorf("it has %d free skill points, want 1", hero.freeSkillPoints())
	}

	room.learn(hero, "icebolt", 1)
	room.act(hero, types.Action{Type: "assign", Target: "icebolt", Slot: 1})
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
	back := loadedRoom(t, room.gameMap, savedBy(t, room)).enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
	if got := back.skillsText() + " " + back.slotsText() + " " + back.attributesText(); got != "bash:1,firebolt:1,fireball:1,icebolt:1 icebolt,fireball,bash,firebolt con:2,int:10" {
		t.Errorf("saved and opened again it has %q", got)
	}
}
