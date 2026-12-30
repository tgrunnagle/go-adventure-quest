package quest

import (
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
)

// guarding returns a room in which a shieldbearer that stays where it is has just raised its guard towards a hero
// to its right, distance px away. The hero looks at it.
func guarding(t *testing.T, distance float64) (room *testRoom, hero, enemy *Actor) {
	t.Helper()
	room, hero = field(t, empty(60, 40), "S")
	enemy = room.enemy(0)
	enemy.kind.SpeedPxPerSec, enemy.kind.Guard.SpeedPxPerSec = 0, 0
	room.settle(enemy, 400, 400)
	room.put(hero, 400+distance, 400)
	room.look(hero, math.Pi)
	room.run(tick)
	actIs(t, "a hero in sight", enemy, ActGuard)
	return room, hero, enemy
}

// AC1.3: what blows and bolts from the front cost, the one that breaks the guard, and how the stamina comes back.
func TestShieldbearer_GuardAndBreak(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		weapon   *Weapon
		distance float64
		// stamina is what is left after each blow that the guard holds
		stamina []float64
	}{
		{Sword, 40, []float64{62.5, 25}},
		{Bow, 150, []float64{77.5, 55, 32.5, 10}},
	} {
		t.Run("broken by a "+tt.weapon.ID, func(t *testing.T) {
			room, hero, enemy := guarding(t, tt.distance)
			if tt.weapon != defaultWeapon {
				room.arm(hero, tt.weapon)
			}
			if maxStamina, _ := enemy.GetStateValue(StateMaxStamina); maxStamina != 100 {
				t.Errorf("the state says a full stamina of %v, want 100", maxStamina)
			}
			start := room.clock.Now()
			// blow lets the hero strike until the guard has met the blow
			blow := func() []*game_objects.GameEvent {
				for range 200 {
					room.strikeAhead(hero)
					events := room.run(tick)
					if len(ofType(events, EventActorDefended)) > 0 {
						return events
					}
				}
				t.Fatalf("%s: the guard meets no blow", tt.weapon.ID)
				return nil
			}
			for i, want := range tt.stamina {
				events := blow()
				if hows := met(events, hero, enemy); !slices.Equal(hows, []string{DefenceBlock}) || enemy.health != 100 || enemy.stamina() != want {
					t.Fatalf("%s: blow %d is met by %v and leaves %d health and %v stamina, want a block, 100 and %v",
						tt.weapon.ID, i+1, hows, enemy.health, enemy.stamina(), want)
				}
				if hits := ofType(events, EventActorHit); len(hits) > 0 {
					t.Errorf("%s: the clients hear of a hit that was blocked", tt.weapon.ID)
				}
				staminaIs(t, tt.weapon.ID, enemy, int(math.Ceil(want)))
			}
			events := blow()
			hits := ofType(events, EventActorHit)
			if hows := met(events, hero, enemy); !slices.Equal(hows, []string{DefenceBreak}) || len(hits) != 1 || hits[0].Data["damage"] != 9 || enemy.health != 91 {
				t.Fatalf("%s: the last blow is met by %v with the hits %v and leaves %d health, want a break and 9 damage", tt.weapon.ID, hows, hits, enemy.health)
			}
			if took := room.clock.Now().Sub(start); tt.weapon == Sword && took > 1000*time.Millisecond {
				t.Errorf("three blows of a sword take %v, want them to fit in the pause", took)
			}
			staminaIs(t, "a broken guard", enemy, 0)

			// Staggered for 1.5 s, in which stamina comes back at once, as that of a hero does
			room.run(1500*time.Millisecond - tick)
			actIs(t, "1480 ms after the break", enemy, ActStagger)
			staminaIs(t, "1480 ms after the break", enemy, 37)
			room.run(tick)
			if enemy.act() == ActStagger {
				t.Error("it is staggered for more than 1.5 s")
			}
		})
	}

	// 25 per second come back from 800 ms after a block on
	t.Run("stamina comes back under the guard", func(t *testing.T) {
		room, hero, enemy := guarding(t, 40)
		enemy.attackFrom = room.clock.Now().Add(time.Hour)
		room.strikeAhead(hero)
		room.run(Sword.Primary.Windup + tick)
		if enemy.stamina() != 62.5 {
			t.Fatalf("a blow leaves %v stamina, want 62.5", enemy.stamina())
		}
		for _, tt := range []struct {
			after time.Duration
			want  float64
		}{{800 * time.Millisecond, 62.5}, {time.Second, 87.5}, {480 * time.Millisecond, 99.5}, {time.Second, 100}} {
			room.run(tt.after)
			if math.Abs(enemy.stamina()-tt.want) > 1e-6 {
				t.Errorf("%v later it has %v stamina, want %v", tt.after, enemy.stamina(), tt.want)
			}
			actIs(t, "while stamina comes back", enemy, ActGuard)
		}
	})

	// Not from the front, and just at the edge of the guard
	t.Run("only from the front", func(t *testing.T) {
		for _, tt := range []struct {
			off       float64
			isCovered bool
		}{{1.19, true}, {-1.19, true}, {1.21, false}, {-1.21, false}, {math.Pi, false}} {
			room, _, enemy := guarding(t, 100)
			other := room.join("ben")
			room.put(other, 400+40*math.Cos(tt.off), 400+40*math.Sin(tt.off))
			// It has chosen its target, and looks there
			room.look(other, tt.off+math.Pi)
			room.strikeAhead(other)
			events := room.run(Sword.Primary.Windup + tick)
			want := 75
			if tt.isCovered {
				want = 100
			}
			if isMet := len(met(events, other, enemy)) == 1; enemy.health != want || isMet != tt.isCovered {
				t.Errorf("a blow from %v rad beside its front leaves %d health, met by the guard: %v; want %d", tt.off, enemy.health, isMet, want)
			}
		}
	})
}

// AC1.3: the guard never parries, however late it comes up before the blow, so nobody who strikes it staggers.
func TestShieldbearer_NeverParries(t *testing.T) {
	t.Parallel()
	blocks := 0
	for wait := time.Duration(0); wait <= Sword.Primary.Windup; wait += tick {
		room, hero := field(t, empty(60, 40), "S")
		enemy := room.enemy(0)
		room.settle(enemy, 400, 400)
		room.put(hero, 440, 400)
		room.look(hero, math.Pi)
		// Staggered until wait before the blow
		enemy.stagger(Sword.Primary.Windup - wait)
		enemy.dir = 0
		enemy.brain.target = hero
		room.strikeAhead(hero)
		events := room.run(Sword.Primary.Windup + tick)
		if hows := met(events, hero, enemy); slices.Contains(hows, DefenceParry) || hero.act() == ActStagger {
			t.Errorf("a guard raised %v before the blow meets it by %v", wait, hows)
		} else {
			blocks += len(hows)
		}
	}
	if blocks < 5 {
		t.Errorf("the guard met only %d of the blows, so the test shows little", blocks)
	}
}

// AC1.4: when the guard is up, tick by tick.
func TestShieldbearer_WhenGuardIsUp(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "S")
	enemy := room.enemy(0)
	hero.health = 1 << 30
	room.settle(enemy, 400, 400)
	room.run(time.Second)
	actIs(t, "without a hero in sight", enemy, "")

	// It becomes engaged, and attacks 1500 ms later, though the hero is in its reach
	room.put(hero, 440, 400)
	room.run(tick)
	engagedAt := room.clock.Now()
	for range 3 {
		for room.clock.Now().Sub(engagedAt) < 1500*time.Millisecond {
			if enemy.swing() != "" {
				t.Fatalf("it attacks %v after its pause began, want 1500 ms", room.clock.Now().Sub(engagedAt))
			}
			actIs(t, "in its pause", enemy, ActGuard)
			room.run(tick)
		}
		for i := range 1300 / 20 {
			if want := map[bool]string{true: SwingWindup, false: SwingRecovery}[i < 25]; enemy.swing() != want {
				t.Fatalf("%d ms after its pause it is in %q, want %q", i*20, enemy.swing(), want)
			}
			actIs(t, "in its attack", enemy, "")
			room.run(tick)
		}
		engagedAt = room.clock.Now()
	}

	// Under its guard it walks at its full speed, towards the hero
	room.put(hero, 640, 400)
	fromX := enemy.x
	room.run(500 * time.Millisecond)
	if walked := enemy.x - fromX; math.Abs(walked-40) > 0.01 {
		t.Errorf("it walks %v px in 500 ms, want 40", walked)
	}
	actIs(t, "on its way to the hero", enemy, ActGuard)

	// A parry of its blow staggers it, and the pause begins with the end of the attack
	room.put(hero, enemy.x+40, 400)
	room.untilSwing(enemy, SwingWindup)
	enemy.stagger(500 * time.Millisecond)
	staggeredAt := room.clock.Now()
	for range 480 / 20 {
		room.run(tick)
		actIs(t, "staggered", enemy, ActStagger)
	}
	room.run(tick)
	actIs(t, "after the stagger", enemy, ActGuard)
	room.untilSwing(enemy, SwingWindup)
	if waited := room.clock.Now().Sub(staggeredAt); waited != 1500*time.Millisecond {
		t.Errorf("after a stagger that ended its attack it attacks %v later, want 1500 ms", waited)
	}

	// The hero is gone, and it goes home
	room.untilSwing(enemy, "")
	room.setStamina(enemy, 10)
	room.put(enemy, 500, 400)
	room.put(hero, 1100, 700)
	room.run(3 * time.Second)
	if enemy.brain.target != nil || enemy.distanceTo(400, 400) > arrivedPx {
		t.Fatal("it does not go home")
	}
	actIs(t, "at home", enemy, "")

	// Dead, and back to life with full stamina. Then it pauses again as it becomes engaged
	for _, isReset := range []bool{false, true} {
		room.put(hero, 440, 400)
		room.run(tick)
		actIs(t, "engaged again", enemy, ActGuard)
		room.setStamina(enemy, 10)
		if isReset {
			room.rules.Reset()
			room.settle(enemy, 400, 400)
		} else {
			enemy.health = 0
			room.run(tick)
			actIs(t, "dead", enemy, "")
			room.put(hero, 1100, 700)
			// So late that nothing has come back by itself when it lives again
			room.run(enemy.kind.Respawn - 5*tick)
			if !enemy.dead {
				t.Fatal("it is back too early")
			}
			room.setStamina(enemy, 10)
			for range 10 {
				if room.run(tick); !enemy.dead {
					break
				}
			}
		}
		staminaIs(t, "back to life", enemy, 100)
		actIs(t, "back to life", enemy, "")
		hero.health = 1 << 30
		room.put(hero, 440, 400)
		room.run(tick)
		backAt := room.clock.Now()
		room.untilSwing(enemy, SwingWindup)
		if waited := room.clock.Now().Sub(backAt); waited != 1500*time.Millisecond {
			t.Errorf("back to life (reset: %v) it attacks %v after it became engaged, want 1500 ms", isReset, waited)
		}
		room.untilSwing(enemy, "")
	}
}

// AC1.4: its script does not press an attack before its pause ends, which would strike at a hero who has left since.
func TestShieldbearer_HeroLeavesBeforePauseEnds_NoAttack(t *testing.T) {
	t.Parallel()
	room, hero, enemy := guarding(t, 40)
	room.run(1380 * time.Millisecond)
	room.put(hero, 600, 400)
	for range 50 {
		room.run(tick)
		if enemy.swing() != "" {
			t.Fatal("it attacks a hero out of its reach")
		}
	}
	actIs(t, "with a hero out of its reach", enemy, ActGuard)
}

// AC1.4: whoever controls it cannot skip the pause, nor lower its guard, and its attacks cost no stamina.
func TestShieldbearer_Controlled_KeepsPauseAndGuard(t *testing.T) {
	t.Parallel()
	room, enemy, _ := engaged(t, "S")
	var windups []time.Duration
	last := ""
	start := room.clock.Now().Add(tick)
	for i := range 300 {
		// The room refuses such an action of an enemy, and the enemy ignores the event
		enemy.Handle(room.rules.event(EventGuardInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataIsDown: i%2 == 0}), nil)
		room.key(enemy, "SPACE", true)
		room.look(enemy, math.Pi)
		room.run(tick)
		if swing := enemy.swing(); swing != last {
			if last = swing; swing == SwingWindup {
				windups = append(windups, room.clock.Now().Sub(start))
			}
		}
		if (enemy.act() == ActGuard) != (enemy.swing() == "") {
			t.Fatalf("in %q it is in %q", enemy.swing(), enemy.act())
		}
		staminaIs(t, "after an attack", enemy, 100)
	}
	if want := []time.Duration{1500 * time.Millisecond, 4300 * time.Millisecond}; !slices.Equal(windups, want) {
		t.Errorf("pressed all the time it attacks after %v, want %v", windups, want)
	}
}

// A blow from behind that it did not see coming does full damage, and it turns on who struck it.
func TestShieldbearer_StruckUnaware_TurnsAndGuards(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "S")
	enemy := room.enemy(0)
	room.settle(enemy, 400, 400)
	room.arm(hero, Bow)
	room.put(hero, 700, 400) // Out of its sight
	room.look(hero, math.Pi)
	room.strikeAhead(hero)
	for range 100 {
		if enemy.health < 100 {
			break
		}
		room.run(tick)
	}
	if enemy.health != 85 {
		t.Fatalf("a bolt leaves %d health, want 85", enemy.health)
	}
	room.run(tick)
	actIs(t, "struck", enemy, ActGuard)
}

// A hero that runs straight east from the south gate of the camp of the Vale meets a shieldbearer there, without a
// blow from anybody else. The browser tests go this way, also with a second hero that starts a little later.
func TestVale_ShieldbearerCanBeReachedAlone(t *testing.T) {
	t.Parallel()
	for _, start := range []place{{260, 355}, {235, 355}, {240, 365}, {260, 380}} {
		for _, late := range []time.Duration{0, 400 * time.Millisecond} {
			gameMap, err := maps.Load(MapVale)
			if err != nil {
				t.Fatal(err)
			}
			room := roomOn(t, engine.Options{}, gameMap)
			ann, ben := room.join("ann"), room.join("ben")
			room.put(ann, start.x, start.y)
			room.put(ben, start.x, start.y)
			i := slices.IndexFunc(room.rules.actors, func(a *Actor) bool { return a.GetID() == "enemy-66-14" })
			shieldbearer := room.rules.actors[i]
			runUntil := func(hero *Actor) {
				for end := room.Clock().Now().Add(10 * time.Second); hero.x < 1180; room.run(tick) {
					if room.Clock().Now().After(end) {
						t.Fatalf("from %v: a hero is stuck at %v, %v", start, hero.x, hero.y)
					}
				}
			}
			room.key(ann, "D", true)
			room.run(late)
			room.key(ben, "D", true)
			runUntil(ann)
			room.key(ann, "D", false)
			runUntil(ben)
			room.key(ben, "D", false)
			room.run(10 * time.Second)
			for _, a := range room.rules.actors {
				if a.brain != nil && a != shieldbearer && (a.brain.target != nil || a.stats.damage > 0) {
					t.Errorf("from %v, %v later: %s has done %d damage and is engaged: %v", start, late, a.GetID(), a.stats.damage, a.brain.target != nil)
				}
			}
			if shieldbearer.brain.target == nil || shieldbearer.stats.damage == 0 {
				t.Errorf("from %v: the shieldbearer has not found the heroes", start)
			}
		}
	}
}
