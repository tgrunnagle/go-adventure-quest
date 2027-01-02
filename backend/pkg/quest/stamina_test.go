package quest

import (
	"fmt"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

// alone returns a hero in the middle of open ground.
func alone(t *testing.T) (*testRoom, *Actor) {
	t.Helper()
	room := newTestRoom(t, engine.Options{}, with(empty(60, 40), 30, 20, '@')...)
	return room, room.join("ann")
}

// staminaIs fails the test unless clients get that a hero has this stamina.
func staminaIs(t *testing.T, what string, hero *Actor, want int) {
	t.Helper()
	if st, _ := hero.GetStateValue(StateStamina); st != want {
		t.Errorf("%s: stamina %v, want %d", what, st, want)
	}
}

// setStamina gives a hero what it has as if it had spent the rest just now.
func (r *testRoom) setStamina(hero *Actor, stamina float64) {
	hero.staminaLeft, hero.staminaBackFrom = stamina, r.clock.Now().Add(hero.kind.Stamina.Pause)
}

// strikeAhead sends one press of an attack where the hero looks.
func (r *testRoom) strikeAhead(hero *Actor) { r.key(hero, "SPACE", true) }

// AC1.1: a hero that strikes without a pause pays for each blow as it begins, and after the one that takes
// the last of its stamina it cannot strike at that pace.
func TestStamina_AttacksCost(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		weapon *Weapon
		// blows are how many it takes until the stamina is gone
		cost, blows int
	}{{Sword, 15, 7}, {Longsword, 26, 4}, {Bow, 12, 9}} {
		room, hero := alone(t)
		if tt.weapon != Sword {
			room.arm(hero, tt.weapon)
		}
		if max, _ := hero.GetStateValue(StateMaxStamina); max != 100 {
			t.Fatalf("the full stamina is %v, want 100", max)
		}
		attack := tt.weapon.Primary.Windup + tt.weapon.Primary.Recovery
		began := make([]time.Duration, 0, tt.blows+1)
		start, last := room.clock.Now(), ""
		for len(began) <= tt.blows {
			room.strikeAhead(hero)
			room.run(tick)
			if hero.swing() == SwingWindup && last != SwingWindup {
				began = append(began, room.clock.Now().Sub(start))
				if n := len(began); n <= tt.blows {
					staminaIs(t, tt.weapon.ID, hero, max(0, 100-n*tt.cost))
				}
			}
			if last = hero.swing(); room.clock.Now().Sub(start) > 20*time.Second {
				t.Fatalf("%s: only %d blows in 20 s", tt.weapon.ID, len(began))
			}
		}
		for i := 1; i < tt.blows; i++ {
			if pace := began[i] - began[i-1]; pace != attack {
				t.Errorf("%s: blow %d comes %v after the one before, want %v", tt.weapon.ID, i+1, pace, attack)
			}
		}
		// The first tick with any stamina again
		if waited := began[tt.blows] - began[tt.blows-1]; waited != Hero.Stamina.Pause+tick {
			t.Errorf("%s: blow %d comes %v after the one before, want %v", tt.weapon.ID, tt.blows+1, waited, Hero.Stamina.Pause+tick)
		}
	}
}

// An attack with a greatsword takes longer than the pause, so some stamina is back before the next one, and the hero never
// has to wait.
func TestStamina_GreatswordStrikesOn(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	room.arm(hero, Greatsword)
	attack := Greatsword.Primary.Windup + Greatsword.Primary.Recovery
	for i, want := range []int{62, 32, 2, 0, 0, 0} {
		room.strikeAhead(hero)
		room.run(tick)
		staminaIs(t, fmt.Sprintf("blow %d", i+1), hero, want)
		if hero.swing() != SwingWindup {
			t.Fatalf("blow %d does not begin", i+1)
		}
		room.run(attack - tick)
	}
}

// AC1.2: 800 ms after some was last spent it rises by 40 per second, up to 100, and a new cost starts the
// pause again.
func TestStamina_ComesBackAfterPause(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	strike := func() {
		room.strikeAhead(hero)
		room.run(tick)
	}
	strike()
	staminaIs(t, "as the blow begins", hero, 85)
	room.run(400 * time.Millisecond)
	strike()
	staminaIs(t, "as the second blow begins", hero, 70)
	room.run(800 * time.Millisecond)
	staminaIs(t, "800 ms after it", hero, 70)
	room.run(100 * time.Millisecond)
	staminaIs(t, "900 ms after it", hero, 74)
	room.run(400 * time.Millisecond)
	staminaIs(t, "1300 ms after it", hero, 90)
	strike()
	// 90 and a tick, which is 0.8, less 15
	staminaIs(t, "as the third blow begins", hero, 76)
	room.run(800 * time.Millisecond)
	staminaIs(t, "800 ms after that", hero, 76)
	room.run(500 * time.Millisecond)
	staminaIs(t, "1300 ms after that", hero, 96)
	room.run(5 * time.Second)
	staminaIs(t, "in the end", hero, 100)
}

// The state changes at most once in a tick, and not at all once the stamina is back.
func TestStamina_SentOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	hero.publish(nil)
	room.setStamina(hero, 98)
	sent := 0
	for range 100 {
		room.clock.Advance(tick)
		sent += len(room.rules.AfterTick(room.objects).Updated)
	}
	if sent != 3 { // 98 as it is spent, and then 99 and 100
		t.Errorf("the hero is sent %d times, want 3", sent)
	}
}

// AC1.3: with 1 stamina left an attack starts, takes it and deals full damage. With 0 none starts.
func TestStamina_LastBitBuysOneMove(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		stamina float64
		want    int
	}{{1, Sword.Primary.Damage}, {0, 0}} {
		room, hero := field(t, empty(60, 40), "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		room.settle(enemy, 400, 400)
		room.put(hero, 440, 400)
		room.setStamina(hero, tt.stamina)
		room.act(hero, types.Action{Type: "click", X: enemy.x, Y: enemy.y, IsDown: true})
		if room.run(tick); (hero.swing() == SwingWindup) != (tt.want > 0) {
			t.Errorf("with %v stamina the hero is in %q after a press", tt.stamina, hero.swing())
		}
		staminaIs(t, "after the press", hero, 0)
		if room.run(500 * time.Millisecond); enemy.health != Skeleton.MaxHealth-tt.want {
			t.Errorf("with %v stamina the blow takes %d health, want %d", tt.stamina, Skeleton.MaxHealth-enemy.health, tt.want)
		}
	}
}

// A press without stamina waits for 250 ms, as one in an attack does, and is then forgotten.
func TestStamina_PressWithoutIt_WaitsAndIsForgotten(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		early time.Duration
		want  string
	}{{240 * time.Millisecond, SwingWindup}, {260 * time.Millisecond, ""}} {
		room, hero := alone(t)
		room.setStamina(hero, 0)
		// The first tick with stamina is a tick after the pause
		room.run(Hero.Stamina.Pause + tick - tt.early)
		room.strikeAhead(hero)
		if room.run(tt.early); hero.swing() != tt.want {
			t.Errorf("pressed %v before the stamina comes back, the hero is in %q, want %q", tt.early, hero.swing(), tt.want)
		}
		if room.run(tt.early); tt.want == "" && hero.swing() != "" {
			t.Error("a press that was forgotten becomes an attack")
		}
	}
}
