package quest

import (
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// challenger gives a hero the last level, ranks of Challenge, points on Constitution, and full health and stamina.
func (r *testRoom) challenger(hero *Actor, points, rank int) {
	r.t.Helper()
	hero.xp = levels.most()
	r.raise(hero, "con", points)
	setRanks(hero, map[string]int{"challenge": rank})
	hero.health = hero.numbers().maxHealth
	hero.staminaLeft = float64(hero.numbers().maxStamina)
}

// taunts lets a hero use Challenge, and returns the events until its wind-up has ended.
func (r *testRoom) taunts(hero *Actor) []*game_objects.GameEvent {
	r.t.Helper()
	r.use(hero, "challenge")
	events := r.run(tick)
	if atk, _ := hero.GetStateValue(StateUsedSkill); atk != "challenge" {
		r.t.Fatalf("after the press the hero uses %q", atk)
	}
	return append(events, r.untilSwing(hero, SwingRecovery)...)
}

// nameOf returns the ID of an actor, or none.
func nameOf(a *Actor) string {
	if a == nil {
		return "nobody"
	}
	return a.GetID()
}

// tauntedIn returns the IDs of the enemies that a hero has taunted.
func tauntedIn(events []*game_objects.GameEvent, hero *Actor) []string {
	var ids []string
	for _, event := range ofType(events, EventActorTaunted) {
		if event.Data["attackerID"] == hero.GetID() {
			ids = append(ids, event.Data["objectID"].(string))
		}
	}
	return ids
}

// AC1.2: what Challenge heals, costs and needs at each rank and by the Constitution, up to full health, and that it
// taunts at full health too. no e2e because rank 5 takes many minutes of play; the browser test is that of AC1.1.
func TestChallenge_Heal(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		points   int
		heals    [5]int // By rank
		cooldown time.Duration
		stamina  float64
	}{
		{0, [5]int{20, 25, 30, 35, 40}, 30 * time.Second, 30},
		{1, [5]int{20, 25, 30, 35, 40}, 29850 * ms, 29.925},
		{10, [5]int{25, 30, 35, 40, 45}, 28500 * ms, 29.25},
		{57, [5]int{48, 53, 58, 63, 68}, 21450 * ms, 25.725},
	} {
		for i, heal := range tt.heals {
			room, hero := field(t, empty(60, 40), "")
			room.challenger(hero, tt.points, i+1)
			hero.health = 10
			stamina := hero.stamina()
			room.use(hero, "challenge")
			room.run(tick)
			began := room.clock.Now()
			if spent := stamina - hero.stamina(); math.Abs(spent-tt.stamina) > 1e-9 {
				t.Errorf("%d points, rank %d: it costs %v stamina, want %v", tt.points, i+1, spent, tt.stamina)
			}
			if cooldown := hero.cooldowns[levels.skill("challenge")].Sub(began); cooldown != tt.cooldown {
				t.Errorf("%d points, rank %d: the cooldown is %v, want %v", tt.points, i+1, cooldown, tt.cooldown)
			}
			if room.run(300*ms - tick); hero.health != 10 {
				t.Errorf("%d points, rank %d: %d health in the wind-up, want 10", tt.points, i+1, hero.health)
			}
			if room.run(tick); hero.health != 10+heal {
				t.Errorf("%d points, rank %d: %d health, want %d", tt.points, i+1, hero.health, 10+heal)
			}
			if room.run(280 * ms); hero.swing() != SwingRecovery {
				t.Errorf("%d points, rank %d: the recovery is over before 300 ms", tt.points, i+1)
			}
			if room.run(tick); hero.swing() != "" || hero.health != 10+heal {
				t.Errorf("%d points, rank %d: after 600 ms it is in %q with %d health", tt.points, i+1, hero.swing(), hero.health)
			}
		}
	}

	for name, tt := range map[string]struct{ vigor, health, want int }{
		"5 missing":             {0, 95, 100},
		"full":                  {0, 100, 100},
		"with Vigor":            {1, 100, 108},
		"with Vigor, enough":    {1, 80, 100},
		"with Vigor, all ranks": {5, 139, 140},
	} {
		room, hero := field(t, empty(60, 40), "E")
		room.challenger(hero, 0, 1)
		hero.ranks[levels.skill("vigor")] = tt.vigor
		hero.health = tt.health
		enemy := room.enemy(0)
		room.settle(enemy, hero.x+200, hero.y)
		enemy.stagger(time.Hour)
		events := room.taunts(hero)
		if hero.health != tt.want {
			t.Errorf("%s: %d health, want %d", name, hero.health, tt.want)
		}
		if ids := tauntedIn(events, hero); !slices.Equal(ids, []string{enemy.GetID()}) {
			t.Errorf("%s: it taunts %v, want the enemy, once", name, ids)
		}
	}
}

// AC1.3: an enemy is taunted within the reach by the Constitution, unless a wall hides it, it is dead, or its home is too
// far from the hero. no e2e because it needs exact places.
func TestChallenge_WhoIsTaunted(t *testing.T) {
	t.Parallel()
	walled := empty(80, 60)
	for y := range 58 {
		walled = with(walled, 42, y+1, 'B')
	}
	const x, y = 1200.0, 900.0
	for name, tt := range map[string]struct {
		points   int
		distance float64
		home     float64 // How far it is from the hero, or 0 for where the enemy is
		rows     []string
		isDead   bool
		want     bool
	}{
		"10 Con":              {distance: 259.5, want: true},
		"10 Con, beyond":      {distance: 260.5},
		"20 Con":              {points: 10, distance: 279.5, want: true},
		"20 Con, beyond":      {points: 10, distance: 280.5},
		"67 Con":              {points: 57, distance: 370, want: true},
		"67 Con, just so far": {points: 57, distance: 373.5, want: true},
		"67 Con, beyond":      {points: 57, distance: 374.5},
		"home near enough":    {points: 57, distance: 200, home: 519.5, want: true},
		"home too far away":   {points: 57, distance: 200, home: 520.5},
		"behind a wall":       {points: 57, distance: 200, rows: walled},
		"dead":                {points: 57, distance: 200, isDead: true},
	} {
		rows := tt.rows
		if rows == nil {
			rows = empty(80, 60)
		}
		room, hero := field(t, rows, "E")
		enemy := room.enemy(0)
		room.put(hero, x, y)
		if tt.rows != nil {
			room.put(hero, 42.5*constants.BlockSizeUnitPixels-100, y)
		}
		room.settle(enemy, hero.x+max(tt.home, tt.distance), hero.y)
		room.put(enemy, hero.x+tt.distance, hero.y)
		enemy.stagger(time.Hour)
		if tt.isDead {
			enemy.health = 0
		}
		room.challenger(hero, tt.points, 1)
		room.run(tick)
		if enemy.dead != tt.isDead {
			t.Fatalf("%s: the enemy is dead: %v", name, enemy.dead)
		}
		got := tauntedIn(room.taunts(hero), hero)
		if (len(got) == 1) != tt.want || (enemy.brain.target == hero) != tt.want || enemy.isTaunted() != tt.want {
			t.Errorf("%s: it taunts %v, and the enemy is after %v, want taunted: %v", name, got, nameOf(enemy.brain.target), tt.want)
		}
	}

	// From where it does not see the hero it comes and strikes
	room, hero := field(t, empty(80, 60), "E")
	enemy := room.enemy(0)
	room.put(hero, x, y)
	room.settle(enemy, x+370, y)
	room.challenger(hero, 57, 1)
	if room.run(time.Second); enemy.brain.target != nil || enemy.x != x+370 {
		t.Fatalf("before the taunt the enemy is after %v, at %v", nameOf(enemy.brain.target), enemy.x)
	}
	events := room.taunts(hero)
	if event := ofType(events, EventActorTaunted); len(event) != 1 || event[0].Data["x"] != x+370 || event[0].Data["y"] != y {
		t.Errorf("the events of the taunt are %+v", event)
	}
	if events := room.run(6 * time.Second); len(hitsBy(events, enemy)) == 0 {
		t.Errorf("it is at (%v, %v), and has not hit the hero", enemy.x, enemy.y)
	}
}

// AC1.4: an enemy of any kind goes for the hero that has taunted it, although another one is nearer all the time, until
// that one dies, leaves or is too far away. Another taunt takes the enemy over. no e2e because it is a table of variations of
// AC1.1.
func TestChallenge_EveryKind(t *testing.T) {
	t.Parallel()
	ends := map[string]func(room *testRoom, ann, ben *Actor){
		"dies":       func(_ *testRoom, _, ben *Actor) { ben.health = 0 },
		"leaves":     func(room *testRoom, _, ben *Actor) { room.leave(ben.GetID()) },
		"is lost":    func(room *testRoom, _, ben *Actor) { room.put(ben, 900, 900+LeashPx+1) },
		"is outdone": func(room *testRoom, ann, _ *Actor) { room.taunts(ann) },
	}
	kinds := 0
	for _, kind := range enemyKinds {
		if kind.Boss != nil {
			continue // See TestChallenge_Warden
		}
		kinds++
		for how, end := range ends {
			t.Run(kind.ID+" "+how, func(t *testing.T) {
				t.Parallel()
				room, ann := field(t, empty(80, 60), string(kind.Cell))
				ben, enemy := room.join("ben"), room.enemy(0)
				room.challenger(ann, 0, 1)
				room.challenger(ben, 0, 1)
				room.settle(enemy, 900, 900)
				room.put(ben, 900, 1140)
				// beside keeps Ann right behind the enemy, as seen from Ben, and both alive
				beside := func() {
					awayX, awayY := unit(enemy.x-ben.x, enemy.y-ben.y)
					room.put(ann, enemy.x+40*awayX, enemy.y+40*awayY)
					ann.health, ben.health = 1<<30, 1<<30
				}
				for range 5 {
					beside()
					room.run(tick)
				}
				if enemy.brain.target != ann {
					t.Fatalf("it is after %v at first, want Ann", nameOf(enemy.brain.target))
				}
				room.taunts(ben)
				hits := 0
				for i := range 400 { // 8 s
					beside()
					events := room.run(tick)
					if enemy.brain.target != ben {
						t.Fatalf("%d ticks after the taunt it is after %v, want Ben", i, nameOf(enemy.brain.target))
					}
					for _, hit := range hitsBy(events, enemy) {
						if hit.Data["objectID"] == ben.GetID() {
							hits++
						}
					}
				}
				if hits == 0 {
					t.Error("it never hits Ben")
				}

				end(room, ann, ben)
				for i := 0; enemy.brain.target != ann; i++ {
					if i == 200 {
						t.Fatalf("4 s later it is after %v, want Ann", nameOf(enemy.brain.target))
					}
					ann.health = 1 << 30
					room.put(ann, enemy.x-40, enemy.y)
					room.run(tick)
				}
			})
		}
	}
	if kinds != 6 {
		t.Errorf("%d kinds are tried, want 6", kinds)
	}
}

// An attack that an enemy has begun goes on where it aims, and its next one is at the hero that taunted it.
func TestChallenge_AttackUnderWay(t *testing.T) {
	t.Parallel()
	room, ann := field(t, empty(60, 40), "E")
	ben, enemy := room.join("ben"), room.enemy(0)
	room.challenger(ben, 0, 1)
	room.settle(enemy, 600, 400)
	room.put(ann, 560, 400)
	room.put(ben, 640, 400)
	enemy.brain.target = ann
	room.use(ben, "challenge")
	room.untilSwing(enemy, SwingWindup)
	room.untilSwing(ben, SwingRecovery)
	if enemy.swing() != SwingWindup || enemy.brain.target != ben {
		t.Fatalf("the enemy is in %q and after %v, want it in its wind-up after Ben", enemy.swing(), nameOf(enemy.brain.target))
	}
	targets := []any{}
	for range 100 {
		for _, hit := range hitsBy(room.run(tick), enemy) {
			targets = append(targets, hit.Data["objectID"])
		}
	}
	if !slices.Equal(targets, []any{ann.GetID(), ben.GetID()}) {
		t.Errorf("it hits %v, want Ann and then Ben", targets)
	}
}

// A press of the attack that waits for an enemy to be free is dropped as a hero taunts it.
func TestChallenge_PressThatWaits(t *testing.T) {
	t.Parallel()
	room, enemy, hero := engaged(t, "E") // Too far away for its script to strike
	room.challenger(hero, 0, 1)
	room.look(enemy, 0)
	room.use(hero, "challenge")
	room.run(280 * time.Millisecond)
	enemy.doing, enemy.doingUntil = SwingRecovery, room.clock.Now().Add(100*time.Millisecond)
	room.key(enemy, "SPACE", true)
	if room.run(tick); enemy.pressed == nil || enemy.isTaunted() {
		t.Fatalf("before the taunt the press waits: %v, and the enemy is taunted: %v", enemy.pressed != nil, enemy.isTaunted())
	}
	if room.run(tick); enemy.pressed != nil || !enemy.isTaunted() {
		t.Fatalf("after the taunt the press waits: %v, and the enemy is taunted: %v", enemy.pressed != nil, enemy.isTaunted())
	}
	for range 10 {
		if room.run(tick); enemy.swing() == SwingWindup {
			t.Fatal("the press from before the taunt starts an attack")
		}
	}
	if enemy.swing() != "" {
		t.Errorf("it is still in %q, want it free", enemy.swing())
	}
}

// AC1.5: inputs neither move an enemy for 6 s after a taunt nor make it attack, and do again after that. The test in the
// server package does it through a controller.
func TestChallenge_InputsOfAnEnemy(t *testing.T) {
	t.Parallel()
	room, enemy, hero := engaged(t, "E")
	room.challenger(hero, 0, 1)
	hero.health = 1 << 30
	room.key(enemy, "D", true)
	room.taunts(hero)
	hero.health = 1 << 30
	x, until := enemy.x, room.clock.Now().Add(6*time.Second)
	for range 20 { // Until it is near the hero
		room.look(enemy, 0)
		room.key(enemy, "SPACE", true)
		room.run(tick)
		if state, _ := enemy.GetStateValue(StateControlled); state != false || enemy.swing() != "" || enemy.dir == 0 {
			t.Fatalf("it is controlled: %v, in %q and looks to %v, want what its script does", state, enemy.swing(), enemy.dir)
		}
	}
	if enemy.x >= x {
		t.Errorf("it walks from %v to %v, want it to come to the hero", x, enemy.x)
	}
	for room.clock.Now().Before(until.Add(time.Second)) {
		room.look(enemy, 0)
		room.run(tick)
		state, _ := enemy.GetStateValue(StateControlled)
		if want := !room.clock.Now().Before(until); state != want {
			t.Fatalf("%v from the end of the taunt it is controlled: %v", room.clock.Now().Sub(until), state)
		}
	}
	if enemy.dir != 0 || enemy.brain.target != hero {
		t.Errorf("after the taunt it looks to %v, and is after %v", enemy.dir, nameOf(enemy.brain.target))
	}
}

// AC1.6: a hero that staggers or dies before the end of the wind-up, also in the tick of it, is not healed and taunts
// nobody, and its cooldown runs. A blow that waits for the seen time of its hero is settled after the heal. no e2e because
// it needs exact ticks.
func TestChallenge_Interrupted(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, room *testRoom, hero *Actor, events []*game_objects.GameEvent, wantHealth int) {
		t.Helper()
		if got := tauntedIn(events, hero); len(got) != 0 || hero.health != wantHealth {
			t.Errorf("it taunts %v and has %d health, want nobody and %d", got, hero.health, wantHealth)
		}
		if !room.clock.Now().Before(hero.cooldowns[levels.skill("challenge")]) {
			t.Error("the cooldown does not run")
		}
	}

	t.Run("staggers in the wind-up", func(t *testing.T) {
		t.Parallel()
		room, hero, _, _ := staged(t, "E")
		room.challenger(hero, 0, 1)
		hero.health = 50
		room.use(hero, "challenge")
		events := room.run(200 * ms)
		atkIs(t, "in the wind-up", hero, "challenge")
		hero.stagger(300 * ms)
		check(t, room, hero, append(events, room.run(time.Second)...), 50)
	})

	t.Run("its guard breaks in the last tick", func(t *testing.T) {
		t.Parallel()
		room, hero, _, enemy := staged(t, "E")
		room.challenger(hero, 0, 1)
		room.noteDelayOf(hero, 80*ms)
		room.guard(hero, true)
		room.run(300 * ms)
		room.setStamina(hero, 10)
		room.fall(enemy, hero) // Settled 100 ms later
		room.actSeen(hero, skillOf("challenge"), float64(room.clock.Now().UnixMilli()))
		room.run(tick)
		atkIs(t, "while the blow waits", hero, "challenge")
		hero.doingUntil = room.clock.Now().Add(80 * ms)
		events := room.run(80 * ms)
		actIs(t, "after the blow", hero, ActStagger)
		check(t, room, hero, events, 86)
	})

	t.Run("dies in the last tick", func(t *testing.T) {
		t.Parallel()
		room, hero, _, enemy := staged(t, "E")
		room.challenger(hero, 0, 1)
		hero.health = 20
		room.use(hero, "challenge")
		room.run(tick)
		enemy.doing, enemy.doingUntil, enemy.dir = SwingWindup, hero.doingUntil, 0
		if room.run(280 * ms); hero.health != 20 || hero.swing() != SwingWindup {
			t.Fatalf("a tick before the end it has %d health, in %q", hero.health, hero.swing())
		}
		check(t, room, hero, room.run(tick), 0)
		if !hero.dead {
			t.Error("the hero lives")
		}
	})

	t.Run("a blow waits", func(t *testing.T) {
		t.Parallel()
		room, hero, _, enemy := staged(t, "E")
		room.challenger(hero, 0, 1)
		hero.health = 10
		room.noteDelayOf(hero, 150*ms)
		room.use(hero, "challenge")
		room.run(280 * ms)
		room.fall(enemy, hero)
		if room.run(2 * tick); hero.swing() != SwingRecovery || hero.health != 30 || len(hero.unsettled) != 1 {
			t.Errorf("after the wind-up it is in %q with %d health, and %d blows wait; want 30, and one", hero.swing(), hero.health, len(hero.unsettled))
		}
		if room.run(200 * ms); hero.health != 10 || hero.dead {
			t.Errorf("after the blow it has %d health, want 10", hero.health)
		}
	})
}

// The Warden fights only the hero that has taunted it for 6 s, as long as that one is in its hall, and the nearest again
// after that. A hero outside the hall does not taunt it, and it never leaves the hall for one. no e2e because it needs
// exact places.
func TestChallenge_Warden(t *testing.T) {
	t.Parallel()
	t.Run("the one that taunts, for 6 s", func(t *testing.T) {
		t.Parallel()
		room, warden, heroes := wardenField(t, "ann", "ben")
		ann, ben := heroes[0], heroes[1]
		room.challenger(ben, 0, 1)
		beside := func() {
			awayX, awayY := unit(warden.x-ben.x, warden.y-ben.y)
			room.put(ann, warden.x+45*awayX, warden.y+45*awayY)
			ann.health, ben.health = 1<<30, 1<<30
		}
		room.put(ben, 600, 640)
		beside()
		if room.run(tick); warden.brain.target != ann {
			t.Fatalf("it is after %v at first, want the nearest", nameOf(warden.brain.target))
		}
		if got := tauntedIn(room.taunts(ben), ben); len(got) != 1 {
			t.Fatalf("Ben taunts %v, want the Warden", got)
		}
		until := room.clock.Now().Add(6 * time.Second)
		for room.clock.Now().Before(until.Add(-tick)) {
			beside()
			if room.run(tick); warden.brain.target != ben {
				t.Fatalf("%v before the end it is after %v, want Ben", until.Sub(room.clock.Now()), nameOf(warden.brain.target))
			}
		}
		for i := 0; warden.brain.target != ann; i++ {
			if i == 200 {
				t.Fatal("4 s later it is still after Ben")
			}
			beside()
			room.put(ben, warden.x+100, warden.y)
			room.run(tick)
		}
	})

	t.Run("the one that taunts dies", func(t *testing.T) {
		t.Parallel()
		room, warden, heroes := wardenField(t, "ann", "ben", "cat")
		ann, ben, cat := heroes[0], heroes[1], heroes[2]
		room.challenger(ben, 0, 1)
		stand := func(near, far *Actor) {
			room.put(warden, 600, 400) // A charge would take them all out of the field
			room.put(near, warden.x, warden.y+45)
			room.put(far, warden.x, warden.y+150)
			near.health, far.health = 1<<30, 1<<30
		}
		room.put(ben, 600, 640)
		stand(ann, cat)
		if got := tauntedIn(room.taunts(ben), ben); len(got) != 1 {
			t.Fatalf("Ben taunts %v, want the Warden", got)
		}
		until := warden.brain.tauntedUntil
		ben.health = 0
		stand(ann, cat)
		if room.run(2 * tick); warden.brain.target != ann { // He dies in the first tick
			t.Fatalf("after Ben's death it is after %v, want Ann, the nearest", nameOf(warden.brain.target))
		}
		// Cat is the nearest from now on. The Warden turns to her once it is free, and not only as the 6 s end
		for warden.brain.target != cat {
			if !room.clock.Now().Before(until) {
				t.Fatal("the taunt of the dead hero holds the Warden to Ann")
			}
			stand(cat, ann)
			room.run(tick)
		}
	})

	t.Run("from outside its hall", func(t *testing.T) {
		t.Parallel()
		room, warden := cryptWarden(t, engine.Options{})
		ann, ben := room.join("ann"), room.join("ben")
		ann.health = 1 << 30
		room.challenger(ben, 57, 1)
		room.put(ann, hallDoorX, hallTop+100)
		room.put(ben, hallDoorX, hallTop-60)
		room.put(warden, hallDoorX, hallTop+200)
		if got := tauntedIn(room.taunts(ben), ben); slices.Contains(got, warden.GetID()) || warden.brain.target != ann {
			t.Errorf("Ben taunts %v from outside, and the Warden is after %v", got, nameOf(warden.brain.target))
		}

		// One that taunts it inside and then goes out is lost at once
		room.run(time.Second) // The recovery
		ben.cooldowns = nil
		// Further from where the Warden stands at first than others follow a hero
		room.put(ben, hallDoorX, hallTop+20)
		room.taunts(ben)
		if warden.brain.target != ben || !warden.isTaunted() {
			t.Fatalf("taunted in the hall, the Warden is after %v", nameOf(warden.brain.target))
		}
		room.put(ben, hallDoorX, hallTop-60)
		for range 200 {
			room.run(tick)
			checkInHall(t, warden)
		}
		if warden.brain.target != ann {
			t.Errorf("with Ben outside, the Warden is after %v, want Ann", nameOf(warden.brain.target))
		}
	})
}

// A reset and a new life end what a taunt did to an enemy.
func TestReset_EndsTaunt(t *testing.T) {
	t.Parallel()
	for name, act := range map[string]func(room *testRoom, enemy *Actor){
		"reset":    func(room *testRoom, _ *Actor) { room.rules.Reset() },
		"new life": func(_ *testRoom, enemy *Actor) { enemy.live(enemy.x, enemy.y) },
	} {
		room, enemy, hero := engaged(t, "E")
		room.challenger(hero, 0, 1)
		if room.taunts(hero); !enemy.isTaunted() {
			t.Fatalf("%s: the enemy is not taunted", name)
		}
		if act(room, enemy); enemy.isTaunted() {
			t.Errorf("%s: the enemy is still taunted", name)
		}
	}
}

// Challenge works with any weapon, without a target, and not before its cooldown is over.
func TestChallenge_AnyWeapon(t *testing.T) {
	t.Parallel()
	for _, weapon := range []*Weapon{Sword, Longsword, Bow, Greatsword} {
		room, hero := aloneAt(t, 2)
		if weapon != Sword {
			room.arm(hero, weapon)
		}
		room.act(hero, types.Action{Type: "learn", Target: "challenge"})
		room.run(tick)
		skillsAre(t, weapon.ID, hero, "challenge:1")
		room.taunts(hero)
		room.run(29 * time.Second)
		room.use(hero, "challenge")
		room.run(tick)
		atkIs(t, weapon.ID+" in the cooldown", hero, "")
		room.run(time.Second)
		room.use(hero, "challenge")
		room.run(tick)
		atkIs(t, weapon.ID+" after the cooldown", hero, "challenge")
	}
}
