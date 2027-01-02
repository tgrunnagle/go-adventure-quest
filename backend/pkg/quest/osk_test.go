package quest

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
)

// oskField returns a room with Mother Osk at (600, 400) on open ground, which is all her hall, and a hero 50 px to her
// right, who looks at her and does not die of a blow. She has just raised her guard.
func oskField(t *testing.T) (room *testRoom, osk, hero *Actor) {
	t.Helper()
	room = newTestRoom(t, engine.Options{}, with(with(empty(60, 40), 2, 2, '@'), 30, 20, 'O')...)
	osk, hero = room.enemy(0), room.join("ann")
	room.settle(osk, 600, 400)
	hero.health = 1 << 30
	room.put(hero, 650, 400)
	room.look(hero, math.Pi)
	room.run(tick)
	actIs(t, "a hero in her hall", osk, ActGuard)
	return room, osk, hero
}

// AC2.1: what a blow from the front on the guard of Mother Osk does, the one that breaks it, that she has none in an
// attack, and a parry of hers. no e2e because it needs exact ticks; the browser shows her guard in quest.test.mjs.
func TestOsk_Guard(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond

	t.Run("blows from the front, until one breaks it", func(t *testing.T) {
		t.Parallel()
		room, osk, hero := oskField(t)
		hold := func() { osk.attackFrom = room.clock.Now().Add(time.Hour) }
		blow := func() []*game_objects.GameEvent {
			t.Helper()
			for range 200 {
				hold()
				room.setStamina(hero, 100)
				room.strikeAhead(hero)
				if events := room.run(tick); len(ofType(events, EventActorDefended)) > 0 {
					return events
				}
			}
			t.Fatal("her guard meets no blow")
			return nil
		}
		if mst, _ := osk.GetStateValue(StateMaxStamina); mst != 140 {
			t.Errorf("the state says a full stamina of %v, want 140", mst)
		}
		for i, want := range []float64{102.5, 65, 27.5} {
			events := blow()
			if hows := met(events, hero, osk); !slices.Equal(hows, []string{DefenceBlock}) || osk.health != 1200 || osk.stamina() != want {
				t.Fatalf("blow %d is met by %v and leaves %d health and %v stamina, want a block, 1200 and %v", i+1, hows, osk.health, osk.stamina(), want)
			}
			if hits := ofType(events, EventActorHit); len(hits) > 0 {
				t.Errorf("the clients hear of hit %d, which was blocked", i+1)
			}
			staminaIs(t, fmt.Sprintf("after blow %d", i+1), osk, int(want+0.5))
			actIs(t, "after a block", osk, ActGuard)
		}
		// 27.5 stamina hold 18 of the damage of 25
		if hows := met(blow(), hero, osk); !slices.Equal(hows, []string{DefenceBreak}) || osk.health != 1200-7 {
			t.Fatalf("the fourth blow is met by %v and leaves %d health, want a break and 1193", hows, osk.health)
		}
		staminaIs(t, "a broken guard", osk, 0)
		for range int(2000*ms/tick) - 1 {
			hold()
			room.run(tick)
			actIs(t, "after the break", osk, ActStagger)
		}
		room.run(tick)
		actIs(t, "2 s after the break", osk, ActGuard)
	})

	t.Run("a blow while she is staggered, and one from behind", func(t *testing.T) {
		t.Parallel()
		room, osk, hero := oskField(t)
		osk.stagger(time.Second)
		room.strikeAhead(hero)
		if room.run(Sword.Primary.Windup + tick); osk.health != 1175 || osk.stamina() != 140 {
			t.Errorf("staggered she has %d health and %v stamina left, want 1175 and 140", osk.health, osk.stamina())
		}
		room, osk, _ = oskField(t)
		other := room.join("ben")
		room.put(other, 540, 400) // Ann is nearer, so Osk looks at her
		room.look(other, 0)
		room.strikeAhead(other)
		if room.run(Sword.Primary.Windup + tick); osk.health != 1175 || osk.stamina() != 140 {
			t.Errorf("struck from behind she has %d health and %v stamina left, want 1175 and 140", osk.health, osk.stamina())
		}
	})

	for _, tt := range []struct {
		mechanic Mechanic
		distance float64
		parts    []string
	}{
		{MechanicSweep, 50, []string{SwingWindup, SwingRecovery}},
		{MechanicCharge, 150, []string{SwingWindup, SwingStrike, SwingRecovery}},
	} {
		t.Run("none in a "+string(tt.mechanic), func(t *testing.T) {
			t.Parallel()
			for _, part := range tt.parts {
				room, osk, hero := oskField(t)
				room.put(hero, 600+tt.distance, 400)
				room.untilSwing(osk, part)
				if osk.attack().Mechanic != tt.mechanic {
					t.Fatalf("she begins a %s", osk.attack().Mechanic)
				}
				actIs(t, "in the "+part, osk, "")
				// From the front, as a guard would meet it
				ahead := place{osk.x + 50*math.Cos(osk.dir), osk.y + 50*math.Sin(osk.dir)}
				events := room.rules.land(hero, osk, attackOf(Sword), ahead.x, ahead.y)
				if len(met(events, hero, osk)) != 0 || osk.health != 1175 || osk.stamina() != 140 {
					t.Errorf("a blow in the %s leaves %d health and %v stamina, want 1175 and 140", part, osk.health, osk.stamina())
				}
				// It is up again once the attack is over
				for osk.swing() != "" {
					actIs(t, "in the rest of the attack", osk, "")
					room.run(tick)
				}
				actIs(t, "after the attack", osk, ActGuard)
			}
		})
	}

	t.Run("a parry staggers her", func(t *testing.T) {
		t.Parallel()
		room, osk, hero := oskField(t)
		room.untilSwing(osk, SwingWindup)
		room.run(700 * ms)
		room.pressGuardAnew(hero)
		if hows := met(room.run(120*ms), osk, hero); !slices.Equal(hows, []string{DefenceParry}) {
			t.Fatalf("her sweep is met by %v, want a parry", hows)
		}
		actIs(t, "after the parry", osk, ActStagger)
		if state, _ := osk.GetStateValue(StateAttack); state != "" {
			t.Errorf("staggered she is in a %v", state)
		}
		room.run(1480 * ms)
		actIs(t, "1.5 s after the parry", osk, ActGuard)
	})

	t.Run("she walks slower under it", func(t *testing.T) {
		t.Parallel()
		room, osk, hero := oskField(t)
		room.put(hero, 1000, 400)
		room.run(tick)
		x := osk.x
		room.run(time.Second)
		if walked := osk.x - x; math.Abs(walked-50) > 0.01 {
			t.Errorf("she walks %v px in a second, want 50", walked)
		}
		actIs(t, "on her way", osk, ActGuard)
	})
}
