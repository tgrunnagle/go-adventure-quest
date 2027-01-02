package quest

import (
	"math"
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// slowIs fails the test unless clients get that the slow of an enemy ends at a time, or that it has none for a zero one.
func slowIs(t *testing.T, what string, enemy *Actor, until time.Time) {
	t.Helper()
	want := int64(0)
	if !until.IsZero() {
		want = until.UnixMilli()
	}
	if slow, _ := enemy.GetStateValue(StateSlow); slow != want {
		t.Errorf("%s: the state says %v, want %v", what, slow, want)
	}
}

// castAt lets a hero use a spell towards an actor and lets time pass until that one is slow, or for 2 s. It returns the
// events of it.
func (r *testRoom) castAt(hero, at *Actor, spell string) []*game_objects.GameEvent {
	r.t.Helper()
	r.look(hero, math.Atan2(at.y-hero.y, at.x-hero.x))
	hero.cooldowns = nil
	hero.setMana(100)
	r.use(hero, spell)
	var events []*game_objects.GameEvent
	before := at.slowUntil
	for i := 0; i < 100 && at.slowUntil.Equal(before); i++ {
		events = append(events, r.run(tick)...)
	}
	return events
}

// stepsAre fails the test unless an enemy goes at so many px/s in each of some ticks. before is what comes before each.
func (r *testRoom) stepsAre(what string, enemy *Actor, ticks int, speed float64, before func()) {
	r.t.Helper()
	for i := range ticks {
		before()
		x, y := enemy.x, enemy.y
		r.run(tick)
		if got := enemy.distanceTo(x, y) / tick.Seconds(); math.Abs(got-speed) > 1e-6 {
			r.t.Fatalf("%s: in tick %d of %d it goes at %v px/s, want %v", what, i+1, ticks, got, speed)
		}
	}
}

// AC1.2: every kind walks at half its speed for exactly the time of the slow, and attacks as ever. The boss of the Crypt
// is no exception. no e2e because it needs exact ticks; the browser test is that of AC1.1.
func TestSlow_EveryKind(t *testing.T) {
	t.Parallel()
	for _, kind := range enemyKinds {
		t.Run(kind.ID, func(t *testing.T) {
			t.Parallel()
			t.Run("walks", func(t *testing.T) { checkSlowWalk(t, kind) })
			t.Run("attacks", func(t *testing.T) { checkSlowAttacks(t, kind) })
			if !kind.ScriptOnly {
				t.Run("controlled", func(t *testing.T) { checkSlowControlled(t, kind) })
			}
		})
	}
	// What only some kinds do
	t.Run("under a guard", checkSlowGuard)
	for _, cell := range []string{"M", "H"} {
		t.Run("around a wall, "+cell, func(t *testing.T) { checkSlowAroundWall(t, cell) })
	}
	t.Run("right to a firing place", checkSlowToPost)
}

// checkSlowWalk hits an enemy of a kind with Ice Bolt, and checks how fast it walks until the slow is over and after that.
func checkSlowWalk(t *testing.T, kind Kind) {
	t.Helper()
	for _, tt := range []struct {
		chill int
		lasts time.Duration
	}{{0, 2 * time.Second}, {1, 2400 * ms}, {5, 4 * time.Second}} {
		room, hero := field(t, empty(80, 60), string(kind.Cell))
		hero.health, hero.xp = 1<<30, levels.most()
		room.learn(hero, "icebolt", 1)
		room.learn(hero, "chill", tt.chill)
		enemy := room.enemy(0)
		if kind.Boss != nil {
			enemy.kind.Guard = Guard{} // It sees the hero from anywhere. Under a guard see checkSlowGuard
		}
		room.settle(enemy, 1200, 600)
		room.put(hero, 850, 600) // Out of its sight, so that it has no guard up
		room.castAt(hero, enemy, "icebolt")
		until := room.clock.Now().Add(tt.lasts)
		if !enemy.slowUntil.Equal(until) || enemy.health != kind.MaxHealth-20 {
			t.Fatalf("%s: an Ice Bolt leaves %d health and a slow until %v, want %v", kind.ID, enemy.health, enemy.slowUntil, until)
		}
		slowIs(t, kind.ID+" as it is hit", enemy, until)

		// On its way home, or for a boss to a hero, which is as far away
		enemy.brain.homeX, enemy.brain.homeY = 100, 600
		room.put(hero, 100, 600)
		enemy.brain.pursue(nil)
		enemy.stop()
		ticks := int(tt.lasts / tick)
		room.stepsAre(kind.ID+" while it is slow", enemy, ticks-1, kind.SpeedPxPerSec/2, func() {})
		slowIs(t, kind.ID+" a tick before the end", enemy, until)
		room.stepsAre(kind.ID+" in the last tick", enemy, 1, kind.SpeedPxPerSec/2, func() {})
		slowIs(t, kind.ID+" at the end", enemy, time.Time{})
		room.stepsAre(kind.ID+" afterwards", enemy, 20, kind.SpeedPxPerSec, func() {})
	}
}

// checkSlowAttacks checks that each attack of a kind is the same when it is slow, tick by tick, and so is the pause after it.
func checkSlowAttacks(t *testing.T, kind Kind) {
	t.Helper()
	attacks := []Attack{kind.Attack}
	if kind.Boss != nil {
		attacks = kind.Boss.Attacks
	}
	for _, attack := range attacks {
		type moment struct {
			swing       string
			x, y        float64
			end, attack time.Time
		}
		trace := func(isSlow bool) []moment {
			room, _ := field(t, empty(80, 60), string(kind.Cell))
			enemy := room.enemy(0)
			room.settle(enemy, 400, 300)
			if isSlow {
				enemy.slow(time.Hour)
			}
			if kind.Boss != nil {
				enemy.choose(&attack)
			}
			enemy.dir = 0
			enemy.begin(attack)
			var all []moment
			for enemy.swing() != "" {
				room.run(tick)
				all = append(all, moment{enemy.swing(), enemy.x, enemy.y, enemy.doingUntil, enemy.attackFrom})
			}
			return all
		}
		slow, usual := trace(true), trace(false)
		if !reflect.DeepEqual(slow, usual) {
			t.Errorf("%s: a slow changes its %s:\n%v\nwant\n%v", kind.ID, attack.Mechanic, slow, usual)
		}
		went := slow[len(slow)-2].x - 400
		if want := attack.ChargePx(); math.Abs(went-want) > 1e-6 || time.Duration(len(slow))*tick < attack.Windup+attack.Recovery {
			t.Errorf("%s: its %s takes %d ticks and goes %v px, want %v", kind.ID, attack.Mechanic, len(slow), went, want)
		}
	}
}

// checkSlowControlled checks how fast a controlled enemy of a kind walks while it is slow and after that.
func checkSlowControlled(t *testing.T, kind Kind) {
	t.Helper()
	room, enemy, hero := engaged(t, string(kind.Cell))
	room.key(enemy, "D", true)
	enemy.slow(2 * time.Second)
	stay := func() {
		room.look(enemy, 1) // An input now and then keeps it controlled, and a hero in sight engaged
		room.put(hero, enemy.x-200, enemy.y)
	}
	room.stepsAre(kind.ID+", controlled", enemy, 100, kind.SpeedPxPerSec/2, stay)
	room.stepsAre(kind.ID+", controlled, afterwards", enemy, 20, kind.SpeedPxPerSec, stay)
}

// checkSlowGuard checks how fast a slow shieldbearer walks with its guard up.
func checkSlowGuard(t *testing.T) {
	room, hero := field(t, empty(60, 40), "S")
	enemy := room.enemy(0)
	enemy.kind.Guard.SpeedPxPerSec = 60 // Not that without a guard
	room.settle(enemy, 400, 400)
	room.put(hero, 650, 400)
	room.run(tick)
	enemy.slow(2 * time.Second)
	room.stepsAre("with its guard up", enemy, 100, 30, func() { actIs(t, "slow", enemy, ActGuard) })
	room.stepsAre("afterwards", enemy, 20, 60, func() { actIs(t, "afterwards", enemy, ActGuard) })
}

// checkSlowAroundWall checks that a slow enemy of a script-only kind finds its way around a wall at half its speed.
func checkSlowAroundWall(t *testing.T, cell string) {
	t.Helper()
	room, hero := field(t, pocket(), cell)
	enemy := room.enemy(0)
	hero.health = 1 << 30
	room.settle(enemy, 450, 390)
	room.put(hero, 300, 410)
	room.run(tick)
	enemy.stop()
	room.put(hero, 570, 390) // Behind the wall
	for i := 0; len(enemy.brain.way) == 0; i++ {
		if i > 100 {
			t.Fatalf("%s: it has no way", enemy.kind.ID)
		}
		room.run(tick)
	}
	speed := enemy.kind.SpeedPxPerSec
	enemy.slow(2 * time.Second)
	went, turned := 0.0, 0.0
	for range 100 {
		x, y, dir := enemy.x, enemy.y, enemy.dir
		enemy.brain.seenAt = room.clock.Now() // It does not forget the hero on the longer way
		room.run(tick)
		room.checkFree(enemy)
		step := enemy.distanceTo(x, y)
		if step > speed/2*tick.Seconds()+0.1 { // A corner can push it aside
			t.Fatalf("%s: it goes %v px in a tick", enemy.kind.ID, step)
		}
		went += step
		turned += math.Abs(math.Remainder(enemy.dir-dir, 2*math.Pi))
	}
	if went < 0.95*speed || turned == 0 {
		t.Errorf("%s: it goes %v px in 2 s and turns by %v, want about %v px around a corner", enemy.kind.ID, went, turned, speed)
	}
}

// checkSlowToPost checks that a slow hunter stops right at its firing place.
func checkSlowToPost(t *testing.T) {
	room, _ := field(t, empty(60, 40), "H")
	hunter := room.enemy(0)
	room.settle(hunter, 400, 400)
	hunter.slow(time.Minute)
	hunter.brain.post, hunter.brain.hasPost = place{430.5, 400}, true
	ticks := 0
	for ; ticks < 100; ticks++ {
		x, y := room.rules.goToPost(hunter, tick.Seconds())
		if x == 0 && y == 0 {
			break
		}
		room.rules.move(hunter, x, y, tick.Seconds())
	}
	if want := int(math.Ceil(30.5 / (Hunter.SpeedPxPerSec / 2 * tick.Seconds()))); ticks != want || hunter.x != 430.5 {
		t.Errorf("it is at x = %v after %d ticks, want 430.5 after %d", hunter.x, ticks, want)
	}
}

// AC1.3: what does not slow, and what ends a slow. no e2e because it needs exact ticks.
func TestSlow_WhenNot(t *testing.T) {
	t.Parallel()
	caster := func(hero *Actor, room *testRoom, chill int) {
		hero.xp = levels.most()
		room.learn(hero, "icebolt", 1)
		room.learn(hero, "chill", chill)
	}

	t.Run("a guard", func(t *testing.T) {
		t.Parallel()
		room, hero, enemy := guarding(t, 150)
		caster(hero, room, 0)
		events := room.castAt(hero, enemy, "icebolt")
		if hows := met(events, hero, enemy); len(hows) != 1 || hows[0] != DefenceBlock || enemy.health != 100 || !enemy.slowUntil.IsZero() {
			t.Errorf("a guard meets it by %v, with %d health and a slow until %v", hows, enemy.health, enemy.slowUntil)
		}
		slowIs(t, "after a block", enemy, time.Time{})

		// One that breaks the guard does harm, and slows
		for range 10 {
			enemy.staminaLeft, enemy.staminaBackFrom = 15, room.clock.Now().Add(time.Hour)
			if events = room.castAt(hero, enemy, "icebolt"); !enemy.slowUntil.IsZero() {
				break
			}
		}
		if hows := met(events, hero, enemy); len(hows) != 1 || hows[0] != DefenceBreak || enemy.health != 90 {
			t.Errorf("a broken guard: %v, with %d health", hows, enemy.health)
		}
		slowIs(t, "after a broken guard", enemy, room.clock.Now().Add(2*time.Second))
	})

	// still returns an enemy that does nothing, and a hero that casts at it
	still := func(t *testing.T, chill int) (*testRoom, *Actor, *Actor) {
		t.Helper()
		room, hero := field(t, empty(60, 40), "E")
		caster(hero, room, chill)
		enemy := room.enemy(0)
		room.settle(enemy, 600, 400)
		room.put(hero, 400, 400)
		room.look(hero, 0)
		enemy.stagger(time.Hour)
		return room, hero, enemy
	}

	t.Run("the dead", func(t *testing.T) {
		t.Parallel()
		for _, wasSlow := range []bool{false, true} {
			room, hero, enemy := still(t, 0)
			if wasSlow {
				room.castAt(hero, enemy, "icebolt")
				slowIs(t, "before its death", enemy, room.clock.Now().Add(2*time.Second))
			}
			enemy.health = 20
			hero.cooldowns = nil
			room.use(hero, "icebolt")
			for range 60 {
				room.run(tick)
				if enemy.dead {
					break
				}
			}
			if !enemy.dead || !enemy.slowUntil.IsZero() {
				t.Errorf("dead: %v, with a slow until %v", enemy.dead, enemy.slowUntil)
			}
			slowIs(t, "dead", enemy, time.Time{})
			room.run(Skeleton.Respawn)
			if enemy.dead || enemy.isSlow() {
				t.Errorf("back to life: %v, and slow: %v", !enemy.dead, enemy.isSlow())
			}
		}
	})

	t.Run("a shorter one", func(t *testing.T) {
		t.Parallel()
		room, hero, enemy := still(t, 5)
		room.castAt(hero, enemy, "icebolt")
		until := room.clock.Now().Add(4 * time.Second)
		slowIs(t, "the first", enemy, until)
		room.act(hero, types.Action{Type: "resetSkills"})
		room.learn(hero, "icebolt", 1)
		enemy.brain.target = nil
		// Each takes 300 ms and its flight, so the first ends before the long one, and the last after it
		shorter, longer := 0, 0
		for range 4 {
			health := enemy.health
			hero.cooldowns = nil
			room.use(hero, "icebolt")
			for i := 0; enemy.health == health && i < 100; i++ {
				room.run(tick)
			}
			if own := room.clock.Now().Add(2 * time.Second); own.Before(until) {
				shorter++
				slowIs(t, "a slow that ends before the first", enemy, until)
			} else {
				longer++
				slowIs(t, "a slow that ends later", enemy, own)
			}
		}
		if shorter == 0 || longer == 0 {
			t.Errorf("%d shorter and %d longer slows, want both", shorter, longer)
		}
	})

	t.Run("a reset", func(t *testing.T) {
		t.Parallel()
		room, hero, enemy := still(t, 0)
		room.castAt(hero, enemy, "icebolt")
		room.rules.Reset()
		slowIs(t, "after a reset", enemy, time.Time{})
		if enemy.isSlow() {
			t.Error("it is slow after a reset")
		}
	})

	t.Run("a hero", func(t *testing.T) {
		t.Parallel()
		_, hero, _ := still(t, 0)
		hero.slow(time.Second)
		if _, has := hero.GetStateValue(StateSlow); has || hero.isSlow() || hero.speed() != Hero.SpeedPxPerSec {
			t.Errorf("a hero can be slow: %v px/s", hero.speed())
		}
	})
}

// AC1.4: whom a Frost Nova harms and slows. no e2e because 20 Intelligence takes level 5; the browser test is that of AC1.1.
func TestNova_AllAround(t *testing.T) {
	t.Parallel()
	// A wall from x 660 to 680, to the right of the hero at (600, 600)
	rows := empty(80, 60)
	for y := 26; y < 34; y++ {
		rows = with(rows, 33, y, 'B')
	}
	room, hero := field(t, rows, "EEEEEEE")
	hero.xp = levels.most()
	room.raise(hero, "int", 10)
	room.learn(hero, "icebolt", 1)
	room.learn(hero, "nova", 1)
	room.put(hero, 600, 600)
	room.look(hero, 0)
	ally := room.join("ben")
	room.put(ally, 600, 640)
	// The edge of its reach is 114 px from its middle, and that of a skeleton 14 from its own
	const in, out = 127.9, 128.1
	places := []struct {
		at      place
		reached bool
	}{
		{place{600 - in, 600}, true}, {place{600, 600 - in}, true}, {place{600 - in*math.Sqrt2/2, 600 + in*math.Sqrt2/2}, true},
		{place{600 + 20, 600 - 20}, true}, {place{600 - out*math.Sqrt2/2, 600 - out*math.Sqrt2/2}, false},
		{place{590, 660}, true}, {place{700, 600}, false}, // Behind the wall
	}
	for i, p := range places {
		room.settle(room.enemy(i), p.at.x, p.at.y)
		room.enemy(i).stagger(time.Hour)
	}
	room.use(hero, "nova")
	events := room.run(380 * ms) // To the end of its wind-up
	until := room.clock.Now().Add(2 * time.Second)
	events = append(events, room.run(time.Second)...)
	hits := hitsBy(events, hero)
	for i, p := range places {
		enemy, want, slow := room.enemy(i), 0, time.Time{}
		if p.reached {
			want, slow = 19, until
		}
		count := 0
		for _, hit := range hits {
			if hit.Data["objectID"] == enemy.GetID() {
				count++
			}
		}
		if lost := enemy.kind.MaxHealth - enemy.health; lost != want || count != min(want, 1) {
			t.Errorf("the enemy at %v loses %d health in %d hits, want %d", p.at, lost, count, want)
		}
		slowIs(t, "an enemy around it", enemy, slow)
	}
	if ally.health != Hero.MaxHealth || hero.health != Hero.MaxHealth {
		t.Errorf("the heroes have %d and %d health", hero.health, ally.health)
	}
}

// A new room knows of no slow, as it is not saved, and an enemy that was never slow has the state 0.
func TestSlow_State(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(20, 20), 5, 5, '@'), 10, 10, 'E')...)
	room.run(tick)
	slowIs(t, "a new enemy", room.enemy(0), time.Time{})
}
