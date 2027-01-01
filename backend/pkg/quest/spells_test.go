package quest

import (
	"math"
	"testing"
	"time"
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
}

// AC2.2: damage, mana and cooldown of the spells, at each rank, with any weapon, and that no other attribute and no
// other passive skill changes them. no e2e because these ranks take many minutes of play.
func TestFire_Numbers(t *testing.T) {
	t.Parallel()
	check := func(what string, hero *Actor, skill string, damage int, mana float64, cooldown time.Duration) {
		t.Helper()
		use := hero.use(levels.skill(skill))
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
			room.run(spell.windup - tick)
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
	room, hero, _ := against(t, "E", Bow, 200)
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
