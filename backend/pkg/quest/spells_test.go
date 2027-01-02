package quest

import (
	"math"
	"testing"
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// spells are the two, with what each has at 10, 20 and 67 Intelligence.
var spells = []struct {
	id               string
	windup, recovery time.Duration
	// damage is by the rank and then by the Intelligence. firebolts are the ranks of Firebolt with it
	firebolts int
	damage    [5][3]int
	mana      [3]float64
	cooldown  [3]time.Duration
}{
	{"firebolt", 300 * ms, 300 * ms, 0, [5][3]int{{30, 33, 47}, {38, 42, 60}, {46, 51, 72}, {54, 59, 85}, {62, 68, 97}},
		[3]float64{12, 11.7, 10.29}, [3]time.Duration{1500 * ms, 1425 * ms, 1072500 * time.Microsecond}},
	{"fireball", 450 * ms, 400 * ms, 1, [5][3]int{{38, 42, 60}, {47, 52, 74}, {56, 62, 88}, {65, 72, 102}, {74, 81, 116}},
		[3]float64{25, 24.375, 21.4375}, [3]time.Duration{4 * time.Second, 3800 * ms, 2860 * ms}},
}

// AC2.2: damage, mana and cooldown of the spells, at each rank, with any weapon, and that no other attribute and no
// other passive skill changes them. no e2e because these ranks take many minutes of play.
func TestFire_Numbers(t *testing.T) {
	t.Parallel()
	check := func(what string, hero *Actor, skill string, damage int, mana float64, cooldown time.Duration) {
		t.Helper()
		use := hero.use(levels.skill(skill), hero.weapon())
		if use.attack.Damage != damage || math.Abs(use.cost-mana) > 1e-9 || use.cooldown != cooldown {
			t.Errorf("%s: %s does %d damage for %v mana and %v, want %d, %v and %v", what, skill, use.attack.Damage, use.cost, use.cooldown, damage, mana, cooldown)
		}
	}
	for _, weapon := range []*Weapon{Sword, Longsword, Bow} {
		for _, spell := range spells {
			for i, points := range []int{0, 10, 57} {
				for rank := 1; rank <= 5; rank++ {
					room, hero := aloneAt(t, 20)
					if weapon != Sword {
						room.arm(hero, weapon)
					}
					room.raise(hero, "int", points)
					ranks := map[string]int{"edge": 5, "flight": 5, "firebolt": spell.firebolts}
					ranks[spell.id] = rank
					setRanks(hero, ranks)
					check(weapon.ID, hero, spell.id, spell.damage[rank-1][i], spell.mana[i], spell.cooldown[i])
				}
			}
			for _, other := range []string{"str", "dex", "con"} {
				room, hero := aloneAt(t, 20)
				room.raise(hero, other, 57)
				setRanks(hero, map[string]int{"firebolt": 1, spell.id: 1})
				check("67 "+other, hero, spell.id, spell.damage[0][0], spell.mana[0], spell.cooldown[0])
			}
		}
	}

	// Each rank of Firebolt makes Fireball better
	for rank, want := range map[int]int{2: 41, 5: 50} {
		_, hero := aloneAt(t, 20)
		setRanks(hero, map[string]int{"firebolt": rank, "fireball": 1})
		check("more of Firebolt", hero, "fireball", want, 25, 4*time.Second)
	}
	room, hero := aloneAt(t, 20)
	room.raise(hero, "int", 57)
	setRanks(hero, map[string]int{"firebolt": 5, "fireball": 5})
	check("all of both", hero, "fireball", 135, 21.4375, 2860*ms)

	// And those are what happens, with a real cast
	for _, spell := range spells {
		for _, weapon := range []*Weapon{Sword, Bow} {
			room, hero, enemy := against(t, "R", weapon, 200)
			setRanks(hero, map[string]int{"firebolt": 1, spell.id: 1})
			before, stamina := hero.mana(), hero.stamina()
			room.use(hero, spell.id)
			room.run(tick)
			atkIs(t, "as the cast begins", hero, spell.id)
			if got := before - hero.mana(); hero.swing() != SwingWindup || math.Abs(got-spell.mana[0]) > 1e-9 || hero.stamina() != stamina {
				t.Errorf("%s with a %s: in %q it cost %v mana and %v stamina", spell.id, weapon.ID, hero.swing(), got, stamina-hero.stamina())
			}
			if left := hero.cooldowns[levels.skill(spell.id)].Sub(room.clock.Now()); left != spell.cooldown[0] {
				t.Errorf("%s has a cooldown of %v, want %v", spell.id, left, spell.cooldown[0])
			}
			room.run((spell.windup+tick-1)/tick*tick - tick) // To the last tick before its end
			if hero.swing() != SwingWindup || len(room.bolts()) != 0 {
				t.Errorf("%s: before the end of its wind-up it is in %q with %d bolts", spell.id, hero.swing(), len(room.bolts()))
			}
			room.run(tick)
			if hero.swing() != SwingRecovery || len(room.bolts()) != 1 {
				t.Fatalf("%s: after its wind-up it is in %q with %d bolts", spell.id, hero.swing(), len(room.bolts()))
			}
			if atk, _ := room.bolts()[0].GetStateValue(StateUsedSkill); atk != spell.id {
				t.Errorf("the bolt of %s says %q", spell.id, atk)
			}
			room.run(spell.recovery)
			if hero.swing() != "" {
				t.Errorf("%s: after its recovery it is in %q", spell.id, hero.swing())
			}
			if room.run(time.Second); enemy.health != Brute.MaxHealth-spell.damage[0][0] {
				t.Errorf("%s with a %s takes %d health, want %d", spell.id, weapon.ID, Brute.MaxHealth-enemy.health, spell.damage[0][0])
			}
		}
	}

	// The bolt of a plain shot says no skill
	room, hero, _ = against(t, "E", Bow, 200)
	room.strikeAhead(hero)
	room.run(300 * ms)
	if atk, _ := room.bolts()[0].GetStateValue(StateUsedSkill); atk != "" {
		t.Errorf("the bolt of a strike says %q", atk)
	}
}

// Warmth gives 15% more mana back for each rank, on top of the Intelligence.
func TestWarmth(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		points, rank int
		want         float64
	}{{0, 1, 3.45}, {0, 2, 3.9}, {0, 5, 5.25}, {57, 5, 11.235}} {
		room, hero := aloneAt(t, 20)
		room.raise(hero, "int", tt.points)
		hero.setMana(0)
		room.run(time.Second) // At the rate without the skill
		before := hero.mana()
		room.learn(hero, "warmth", tt.rank)
		if got := hero.mana(); math.Abs(got-before) > 1e-9 {
			t.Errorf("rank %d gives %v mana at once", tt.rank, got-before)
		}
		room.run(time.Second)
		if got := hero.mana() - before; math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("with %d points and rank %d a second gives %v, want %v", tt.points, tt.rank, got, tt.want)
		}
	}
}

// AC2.3: a spell needs its whole cost, waits for it as long as a press is remembered, and has nothing to do with
// stamina. no e2e because it needs exact ticks.
func TestSpells_Mana(t *testing.T) {
	t.Parallel()
	caster := func(mana float64) (*testRoom, *Actor) {
		room, hero := aloneAt(t, 20)
		room.learn(hero, "firebolt", 1)
		room.run(tick)
		hero.setMana(mana)
		return room, hero
	}
	// A press counts in the same moment, without a tick before it that would give mana
	press := func(room *testRoom, hero *Actor) {
		room.use(hero, "firebolt")
		hero.startPressed()
	}

	room, hero := caster(12)
	if press(room, hero); hero.swing() != SwingWindup || hero.mana() != 0 {
		t.Errorf("with exactly the cost the hero is in %q with %v mana left", hero.swing(), hero.mana())
	}
	room, hero = caster(11.99)
	if press(room, hero); hero.swing() != "" || hero.mana() != 11.99 || len(hero.cooldowns) != 0 {
		t.Errorf("with too little the hero is in %q with %v mana left and %v", hero.swing(), hero.mana(), hero.cooldowns)
	}

	// 3 mana in a second are 0.75 in the 250 ms for which a press is remembered
	for _, tt := range []struct {
		mana   float64
		begins bool
	}{{11.3, true}, {11.2, false}, {0, false}} {
		room, hero := caster(tt.mana)
		room.use(hero, "firebolt")
		began := false
		for range 50 {
			before := hero.mana()
			room.run(tick)
			if hero.swing() != "" {
				began = true
				if before+0.06 < 12-1e-9 || hero.mana() > 0.06+1e-9 {
					t.Errorf("it begins with %v mana, and leaves %v", before, hero.mana())
				}
				break
			}
		}
		if began != tt.begins {
			t.Errorf("a press with %v mana begins: %v, want %v", tt.mana, began, tt.begins)
		}
		if !began && math.Abs(hero.mana()-tt.mana-3) > 1e-9 {
			t.Errorf("a press that is forgotten leaves %v mana of %v", hero.mana(), tt.mana+3)
		}
	}

	// Stamina plays no part
	for _, stamina := range []float64{0, 50} {
		room, hero := caster(100)
		room.setStamina(hero, stamina)
		press(room, hero)
		if hero.swing() != SwingWindup || hero.stamina() != stamina || hero.mana() != 88 || len(hero.defences.spent) != 0 {
			t.Errorf("with %v stamina the hero is in %q with %v stamina and %v mana", stamina, hero.swing(), hero.stamina(), hero.mana())
		}
	}

	// A stagger in the wind-up loses the mana, and no bolt flies
	room, hero = caster(100)
	press(room, hero)
	room.run(100 * ms)
	hero.stagger(600 * ms)
	room.run(time.Second)
	if want := 88 + 3*1.1; len(room.bolts()) != 0 || math.Abs(hero.mana()-want) > 1e-9 {
		t.Errorf("after a stagger there are %d bolts and %v mana, want none and %v", len(room.bolts()), hero.mana(), want)
	}
}

// A page shows that a press waits only if its spell will begin, so not if it is forgotten before there is enough mana.
func TestSpells_Waiting(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		mana  float64
		waits bool
	}{{11.3, true}, {11.2, false}, {0, false}} {
		room, hero := aloneAt(t, 20)
		room.learn(hero, "firebolt", 1)
		room.run(tick)
		hero.setMana(tt.mana)
		action := skillOf("firebolt")
		action.N = 7
		room.act(hero, action)
		room.run(tick)
		if wait, _ := hero.GetStateValue(StateWait); (hero.waiting() == 7) != tt.waits || wait != hero.waiting() {
			t.Errorf("a press with %v mana waits: %v, want %v", tt.mana, wait, tt.waits)
		}
	}
}

// AC2.4: whom a Fireball harms. no e2e because it needs exact places, and 20 Intelligence takes level 5.
func TestFireball_Explodes(t *testing.T) {
	t.Parallel()
	const damage = 42 // With 20 Intelligence and a rank of both
	// cast returns a room with a hero at (600, 600) that looks to the right, and enemies that do nothing by themselves at
	// some places. Its function casts and returns the events until the bolt is gone.
	cast := func(t *testing.T, rows []string, cells string, places ...place) (*testRoom, *Actor, func() []*game_objects.GameEvent) {
		t.Helper()
		room, hero := field(t, rows, cells)
		hero.xp = levels.most()
		room.raise(hero, "int", 10)
		room.learn(hero, "firebolt", 1)
		room.learn(hero, "fireball", 1)
		room.put(hero, 600, 600)
		room.look(hero, 0)
		for i, at := range places {
			room.settle(room.enemy(i), at.x, at.y)
			room.enemy(i).stagger(time.Hour)
		}
		return room, hero, func() []*game_objects.GameEvent {
			t.Helper()
			room.use(hero, "fireball")
			events := room.run(480 * ms)
			if len(room.bolts()) != 1 {
				t.Fatalf("%d bolts fly", len(room.bolts()))
			}
			for range 100 {
				if len(room.bolts()) == 0 {
					return events
				}
				events = append(events, room.run(tick)...)
			}
			t.Fatal("the bolt flies on")
			return nil
		}
	}
	// explodedAt fails the test unless there is one explosion, near a place
	explodedAt := func(t *testing.T, hero *Actor, events []*game_objects.GameEvent, x, y float64) {
		t.Helper()
		exploded := ofType(events, EventExploded)
		if len(exploded) != 1 {
			t.Fatalf("%d explosions, want 1", len(exploded))
		}
		data := exploded[0].Data
		if math.Abs(data["x"].(float64)-x) > 1e-6 || math.Abs(data["y"].(float64)-y) > 1e-6 || data["radius"] != 60.0 || data["attackerID"] != hero.GetID() || len(data) != 4 {
			t.Errorf("the explosion is %v, want it at (%v, %v)", data, x, y)
		}
	}
	// harmed fails the test unless the enemies lost so much health, each in one hit
	harmed := func(t *testing.T, room *testRoom, hero *Actor, events []*game_objects.GameEvent, want ...int) {
		t.Helper()
		hits := 0
		for i, lost := range want {
			enemy := room.enemy(i)
			if got := enemy.kind.MaxHealth - enemy.health; got != lost {
				t.Errorf("enemy %d at (%v, %v) lost %d health, want %d", i, enemy.x, enemy.y, got, lost)
			}
			if lost > 0 {
				hits++
			}
		}
		if got := len(hitsBy(events, hero)); got != hits {
			t.Errorf("there are %d hits, want %d", got, hits)
		}
	}

	t.Run("on an enemy", func(t *testing.T) {
		t.Parallel()
		// It touches the first at 777, 23 px before its middle. The edge of a skeleton is 14 px from its middle
		const centre = 777.0
		room, hero, throw := cast(t, empty(80, 60), "EEEE", place{800, 600}, place{centre, 673.9}, place{centre, 525.9}, place{centre + 73.9, 600})
		events := throw()
		explodedAt(t, hero, events, centre, 600)
		harmed(t, room, hero, events, damage, damage, 0, damage)
		if hero.stats.damage != 3*damage {
			t.Errorf("the hero has done %d damage", hero.stats.damage)
		}
	})

	t.Run("on the edge of an enemy", func(t *testing.T) {
		t.Parallel()
		// 15 px beside the way of the bolt, whose edge and that of the skeleton are 23 px from their middles
		room, hero, throw := cast(t, empty(80, 60), "E", place{800, 615})
		events := throw()
		explodedAt(t, hero, events, 800-math.Sqrt(23*23-15*15), 600)
		harmed(t, room, hero, events, damage)
	})

	t.Run("at a wall", func(t *testing.T) {
		t.Parallel()
		// A wall from x 800 to 820, and an enemy on each side of it
		rows := empty(80, 60)
		for y := 20; y < 40; y++ {
			rows = with(rows, 40, y, 'B')
		}
		room, hero, throw := cast(t, rows, "EE", place{750, 650}, place{840, 600})
		events := throw()
		explodedAt(t, hero, events, 791, 600)
		harmed(t, room, hero, events, damage, 0)
	})

	t.Run("at the end of its range", func(t *testing.T) {
		t.Parallel()
		room, hero, throw := cast(t, empty(80, 60), "EE", place{980, 660}, place{980, 675})
		events := throw()
		explodedAt(t, hero, events, 980, 600)
		harmed(t, room, hero, events, damage, 0)
	})

	t.Run("not a hero, nor the dead", func(t *testing.T) {
		t.Parallel()
		room, hero, throw := cast(t, empty(80, 60), "EE", place{660, 600}, place{660, 640})
		other := room.join("ben")
		room.put(other, 640, 625)
		room.enemy(1).health = 0
		room.run(tick)
		events := throw()
		explodedAt(t, hero, events, 637, 600)
		if hero.health != Hero.MaxHealth || other.health != Hero.MaxHealth || len(ofType(events, EventActorHit)) != 1 {
			t.Errorf("the heroes have %d and %d health after %d hits", hero.health, other.health, len(ofType(events, EventActorHit)))
		}
	})

	t.Run("a Firebolt does not", func(t *testing.T) {
		t.Parallel()
		room, hero, _ := cast(t, empty(80, 60), "EE", place{800, 600}, place{800, 630})
		room.use(hero, "firebolt")
		events := room.run(2 * time.Second)
		if len(ofType(events, EventExploded)) != 0 || len(hitsBy(events, hero)) != 1 {
			t.Errorf("%d explosions and %d hits", len(ofType(events, EventExploded)), len(hitsBy(events, hero)))
		}
	})

	t.Run("a guard", func(t *testing.T) {
		t.Parallel()
		for name, tt := range map[string]struct {
			dir  float64
			lost int
			how  string
		}{
			// The centre is above the shieldbearer, and the hero to its left
			"that looks at the centre":  {-math.Pi / 2, 0, DefenceBlock},
			"that looks away from it":   {math.Pi / 2, damage, ""},
			"that looks at who shot it": {math.Pi * 0.99, damage, ""},
		} {
			room, hero, _ := cast(t, empty(80, 60), "ES", place{800, 600}, place{777, 650})
			guard := room.enemy(1)
			guard.kind.Guard.HalfArcRad = 1
			room.use(hero, "fireball")
			for range 60 {
				if len(room.bolts()) > 0 && room.bolts()[0].x > 760 {
					break
				}
				room.run(tick)
			}
			guard.doing = ""
			guard.guardUp, guard.guardFrom, guard.dir = true, room.clock.Now(), tt.dir
			bolt := room.bolts()[0]
			events, _ := room.rules.advanceBolt(bolt, 0.1)
			if lost := guard.kind.MaxHealth - guard.health; lost != tt.lost {
				t.Errorf("a guard %s: it lost %d health, want %d", name, lost, tt.lost)
			}
			if hows := met(events, hero, guard); tt.how == "" && len(hows) != 0 || tt.how != "" && (len(hows) != 1 || hows[0] != tt.how) {
				t.Errorf("a guard %s: it meets the explosion with %v, want %q", name, hows, tt.how)
			}
		}
	})

	t.Run("who has no target looks where the hero stood", func(t *testing.T) {
		t.Parallel()
		room, hero, _ := cast(t, empty(80, 60), "EE", place{950, 600}, place{950, 640})
		room.use(hero, "fireball")
		room.run(480 * ms)
		room.put(hero, 200, 1000)
		enemy := room.enemy(1)
		enemy.brain.pursue(nil)
		for range 100 {
			if room.run(tick); len(room.bolts()) == 0 {
				break
			}
		}
		if enemy.brain.target != hero || enemy.brain.seenX != 600 || enemy.brain.seenY != 600 {
			t.Errorf("the enemy goes for %v, last seen at (%v, %v), want the hero at (600, 600)", enemy.brain.target, enemy.brain.seenX, enemy.brain.seenY)
		}
	})
}
