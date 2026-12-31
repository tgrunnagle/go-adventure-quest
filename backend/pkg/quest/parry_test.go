package quest

import (
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// pressGuardAnew lets go of the button of the guard and presses it.
func (r *testRoom) pressGuardAnew(hero *Actor) {
	r.guard(hero, false)
	r.guard(hero, true)
}

// blowTick returns how many ticks the room of facing runs before the one in which the first blow reaches the hero.
func blowTick(t *testing.T, cell string) int {
	t.Helper()
	room, hero, _, _ := facing(t, cell)
	for i := range 150 {
		if room.run(tick); hero.health < Hero.MaxHealth {
			return i
		}
	}
	t.Fatalf("%s: no blow reaches the hero", cell)
	return 0
}

// AC2.2: a blow up to 160 ms after the press is parried, and a later one is blocked. That runs from the press,
// also if the guard has to wait, and only a press does it.
func TestParry_Window(t *testing.T) {
	t.Parallel()
	// at does something so long before the blow
	type at struct {
		before time.Duration
		do     func(*testRoom, *Actor)
	}
	press, letGo := (*testRoom).pressGuardAnew, func(room *testRoom, hero *Actor) { room.guard(hero, false) }
	repeat := func(room *testRoom, hero *Actor) {
		room.act(hero, types.Action{Type: "guard", IsDown: true, IsRepeat: true})
	}
	roll := func(room *testRoom, hero *Actor) { room.dodge(hero, 0) }
	type test struct {
		name string
		does []at
		want []string // How the guard meets the blow, or nothing if it hurts
	}
	tests := []test{
		// The attack takes 400 ms: with a tick until it begins, the guard comes up 60 ms before the blow
		{"a guard that waits for the end of an attack", []at{{480 * time.Millisecond, (*testRoom).strikeAhead}, {140 * time.Millisecond, press}}, []string{DefenceParry}},
		{"one that waits, pressed too early", []at{{480 * time.Millisecond, (*testRoom).strikeAhead}, {180 * time.Millisecond, press}}, []string{DefenceBlock}},
		{"one that waits still", []at{{400 * time.Millisecond, (*testRoom).strikeAhead}, {100 * time.Millisecond, press}}, nil},
		// This roll takes 40 ms
		{"one that is up again after a roll", []at{{140 * time.Millisecond, press}, {120 * time.Millisecond, roll}}, []string{DefenceBlock}},
		{"one that a page presses again", []at{{60 * time.Millisecond, repeat}}, []string{DefenceBlock}},
		{"one that is let go", []at{{100 * time.Millisecond, press}, {60 * time.Millisecond, letGo}}, nil},
	}
	for before := tick; before <= 220*time.Millisecond; before += tick {
		want := DefenceParry
		if before > 160*time.Millisecond {
			want = DefenceBlock
		}
		tests = append(tests, test{"pressed " + before.String() + " before", []at{{before, press}}, []string{want}})
	}
	for _, cell := range []string{"E", "A", "R"} {
		falls := blowTick(t, cell)
		for _, tt := range tests {
			room, hero, _, enemy := facing(t, cell)
			enemy.health = 1 << 30
			hero.kind.Roll = Roll{Stamina: 1, SpeedPxPerSec: 0, IFrames: 10 * time.Millisecond, Moving: 20 * time.Millisecond, Recovery: 20 * time.Millisecond}
			var events []*game_objects.GameEvent
			for i := range falls + 1 {
				for _, one := range tt.does {
					if i == falls+1-int(one.before/tick) {
						one.do(room, hero)
					}
				}
				events = append(events, room.run(tick)...)
			}
			damage, cost := enemy.kind.Attack.Damage, 0.0
			if len(tt.want) > 0 {
				damage = 0
			}
			if slices.Contains(tt.want, DefenceBlock) {
				cost = 1.5 * float64(enemy.kind.Attack.Damage)
			}
			if hows := met(events, enemy, hero); !slices.Equal(hows, tt.want) || hero.health != 100-damage {
				t.Errorf("%s, %s: met by %v with %d health left, want %v and %d lost", cell, tt.name, hows, hero.health, tt.want, damage)
			}
			// The attacks and rolls of the hero cost something too
			if len(tt.does) == 1 && hero.stamina() != 100-cost {
				t.Errorf("%s, %s: %v stamina left, want %v", cell, tt.name, hero.stamina(), 100-cost)
			}
		}
	}
}

// AC2.3: a press parries only if the one before it was at least 500 ms earlier.
func TestParry_NoMashing(t *testing.T) {
	t.Parallel()
	room, hero, _, enemy := facing(t, "E")
	enemy.doing, enemy.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
	bolt := &Archer.Attack
	// parries reports whether the press of now would parry a blow 100 ms later
	parries := func() bool {
		room.pressGuardAnew(hero)
		room.run(100 * time.Millisecond)
		hero.staminaLeft = 100
		hows := met(room.rules.land(enemy, hero, bolt, enemy.x, enemy.y), enemy, hero)
		if len(hows) != 1 {
			t.Fatalf("the blow is met by %v", hows)
		}
		return hows[0] == DefenceParry
	}
	if !parries() {
		t.Fatal("the first press does not parry")
	}
	for i := range 20 {
		if room.run(100 * time.Millisecond); parries() {
			t.Errorf("press %d, 200 ms after the one before, parries", i+2)
		}
	}
	for _, tt := range []struct {
		wait time.Duration
		want bool
	}{{480 * time.Millisecond, false}, {500 * time.Millisecond, true}, {480 * time.Millisecond, false}, {2 * time.Second, true}} {
		if room.run(tt.wait - 100*time.Millisecond); parries() != tt.want {
			t.Errorf("a press %v after the one before parries = %v, want %v", tt.wait, !tt.want, tt.want)
		}
	}

	// The page that says again that the button is held does not press it, so a press after that counts
	room.run(time.Second)
	room.guard(hero, false)
	room.act(hero, types.Action{Type: "guard", IsDown: true, IsRepeat: true})
	if !parries() {
		t.Error("a press after a repeat does not parry")
	}
}

// AC2.4: what a parry does to each mechanic, to the others in the way, and to two attackers at once. Whoever is staggered
// by it stands open for two strikes.
func TestParry_Mechanics(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		for _, off := range []float64{0, 1.19, -1.21} {
			falls := blowTick(t, cell)
			room, hero, behind, enemy := facing(t, cell)
			room.look(hero, math.Pi+off)
			if cell == "E" {
				// In the arc of the club too
				room.put(behind, 440, 410)
			}
			room.run(time.Duration(falls-4) * tick)
			room.guard(hero, true)
			events := room.run(5 * tick)
			if off == -1.21 {
				if hero.health == Hero.MaxHealth || len(met(events, enemy, hero)) != 0 || enemy.act() != "" {
					t.Errorf("%s: a blow from outside the arc is parried", cell)
				}
				continue
			}
			parried := ofType(events, EventActorDefended)
			if len(parried) != 1 || parried[0].Data["how"] != "parry" || hero.health != 100 || hero.stamina() != 100 {
				t.Fatalf("%s: the parry gives %v and leaves %d health and %v stamina", cell, parried, hero.health, hero.stamina())
			}
			x := enemy.x
			if cell == "A" {
				if actIs(t, "after its bolt", enemy, ""); enemy.swing() != SwingRecovery || len(room.bolts()) != 0 {
					t.Errorf("after the parry the archer is in %q, and there are %d bolts", enemy.swing(), len(room.bolts()))
				}
				continue
			}
			if isHurt := behind.health < Hero.MaxHealth; isHurt != (cell == "E") {
				t.Errorf("%s: the other hero has %d health", cell, behind.health)
			}
			if cell == "R" && (enemy.distanceTo(400, 400) >= 150 || enemy.distanceTo(400, 400) < 100) {
				t.Errorf("the charge ends at %v, want where it reached the hero at 550", x)
			}
			// The state after the tick of the parry, and all of the 1.5 s
			health := enemy.health
			for i := range 75 {
				actIs(t, "parried", enemy, ActStagger)
				if lost, strikes := health-enemy.health, i/25; i%25 == 0 && lost != strikes*Sword.Primary.Damage {
					t.Errorf("%s: %d strikes in the stagger take %d health", cell, strikes, lost)
				}
				if i == 0 || i == 25 {
					room.guard(hero, false)
					room.look(hero, math.Pi)
					room.strikeAhead(hero)
				}
				if dx, _ := enemy.GetStateValue("dx"); enemy.x != x || dx != 0.0 || enemy.swing() != "" {
					t.Fatalf("%s: a staggered enemy moves by %v or is in %q", cell, dx, enemy.swing())
				}
				room.run(tick)
			}
			actIs(t, "after 1.5 s", enemy, "")
			if behind.health < Hero.MaxHealth-20 {
				t.Errorf("%s: it struck again meanwhile", cell)
			}
		}
	}

	// Two blows in one tick are both parried
	room, hero := field(t, empty(60, 40), "EE")
	enemies := []*Actor{room.enemy(0), room.enemy(1)}
	for i, enemy := range enemies {
		enemy.kind.SpeedPxPerSec = 0
		room.settle(enemy, 400, 390+20*float64(i))
	}
	room.put(hero, 440, 400)
	room.look(hero, math.Pi)
	room.run(400 * time.Millisecond)
	room.guard(hero, true)
	events := room.run(100 * time.Millisecond)
	for _, enemy := range enemies {
		if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceParry}) || enemy.act() != ActStagger {
			t.Errorf("one of two blows is met by %v, and its enemy is in %q", hows, enemy.act())
		}
	}
	if hero.health != 100 || hero.stamina() != 100 {
		t.Errorf("two parries leave %d health and %v stamina", hero.health, hero.stamina())
	}
}

// AC2.5: a staggered enemy does nothing, whether a script or inputs move it, and then goes on with its target. A
// second parry begins the 1.5 s anew.
func TestStagger_EnemyScriptedAndControlled(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cell         string
		isControlled bool
	}{{"E", false}, {"R", false}, {"M", false}, {"E", true}, {"R", true}} {
		for _, isTwice := range []bool{false, true} {
			room, hero := field(t, empty(60, 40), tt.cell)
			enemy := room.enemy(0)
			hero.health, enemy.health = 1<<30, 1<<30
			room.settle(enemy, 400, 400)
			room.put(hero, 444, 400)
			room.look(hero, math.Pi)
			inputs := func() {
				if tt.isControlled {
					room.key(enemy, "D", true)
					room.look(enemy, 0.1)
					room.key(enemy, "SPACE", true)
				}
			}
			// parry lets the next blow of the enemy meet a guard that has just been raised
			parry := func() {
				room.pressGuardAnew(hero)
				room.run(tick)
				if hows := met(room.rules.land(enemy, hero, &enemy.kind.Attack, enemy.x, enemy.y), enemy, hero); !slices.Equal(hows, []string{DefenceParry}) {
					t.Fatalf("%+v: met by %v, want a parry", tt, hows)
				}
			}
			for range 200 {
				if inputs(); enemy.swing() == SwingWindup {
					break
				}
				room.run(tick)
			}
			if enemy.swing() != SwingWindup || enemy.brain.controlled != tt.isControlled {
				t.Fatalf("%+v: the enemy is in %q and controlled = %v", tt, enemy.swing(), enemy.brain.controlled)
			}
			parry()
			// The hero is somewhere else, still in sight
			room.guard(hero, false)
			room.put(hero, 500, 480)
			x, y, dir, health := enemy.x, enemy.y, enemy.dir, hero.health
			stands := func(d time.Duration) {
				t.Helper()
				for range d / tick {
					inputs()
					room.run(tick)
					actIs(t, tt.cell, enemy, ActStagger)
					if enemy.x != x || enemy.y != y || enemy.dir != dir || enemy.swing() != "" || hero.health != health || enemy.brain.target != hero {
						t.Fatalf("%+v: a staggered enemy does something, or loses its target", tt)
					}
				}
			}
			if isTwice {
				stands(time.Second)
				room.put(hero, 444, 400)
				parry()
				room.guard(hero, false)
				room.put(hero, 500, 480)
			}
			stands(1480 * time.Millisecond)
			inputs()
			room.run(tick)
			actIs(t, "1.5 s later", enemy, "")
			hasStruck := false
			for range 100 {
				inputs()
				room.run(tick)
				hasStruck = hasStruck || enemy.swing() == SwingRecovery
			}
			if enemy.brain.target != hero || (enemy.x == x && enemy.y == y && enemy.dir == dir && !hasStruck) {
				t.Errorf("%+v: after the stagger the enemy does not go on with its target", tt)
			}
			if enemy.brain.controlled != tt.isControlled {
				t.Errorf("%+v: after the stagger the enemy is controlled = %v", tt, enemy.brain.controlled)
			}
		}
	}
}
