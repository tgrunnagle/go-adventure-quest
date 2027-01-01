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

// field returns a room of 60 by 40 cells with the enemies of some cells far from its middle, and a
// hero at the bottom. The tests put them where they need them.
func field(t *testing.T, rows []string, cells string) (*testRoom, *Actor) {
	t.Helper()
	rows = with(rows, 30, len(rows)-2, '@')
	for i := range len(cells) {
		rows = with(rows, 2+3*i, 2, cells[i])
	}
	room := newTestRoom(t, engine.Options{}, rows...)
	return room, room.join("ann")
}

// settle puts an enemy at a place that is its home from now on.
func (r *testRoom) settle(enemy *Actor, x, y float64) {
	enemy.brain.homeX, enemy.brain.homeY = x, y
	r.put(enemy, x, y)
}

// untilSwing lets time pass until an actor is in a part of its attack, and returns the events of it.
func (r *testRoom) untilSwing(a *Actor, swing string) []*game_objects.GameEvent {
	r.t.Helper()
	var events []*game_objects.GameEvent
	for range 1000 {
		if a.swing() == swing {
			return events
		}
		events = append(events, r.run(tick)...)
	}
	r.t.Fatalf("%s never is in %q", a.GetID(), swing)
	return nil
}

// hitsBy returns the hits of an attacker.
func hitsBy(events []*game_objects.GameEvent, attacker *Actor) []*game_objects.GameEvent {
	return slices.DeleteFunc(ofType(events, EventActorHit), func(event *game_objects.GameEvent) bool {
		return event.Data["attackerID"] != attacker.GetID()
	})
}

// AC1.1: 600 ms of wind-up, then a bolt in the direction from when it began, which takes 15 health once.
func TestArcher_HeroInRange_ShootsWhereItAimed(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "A")
	archer := room.enemy(0)
	room.settle(archer, 400, 400)
	room.put(hero, 520, 490) // 150 px away
	aim := math.Atan2(90, 120)

	room.run(tick)
	if kind, _ := archer.GetStateValue(StateKind); archer.swing() != SwingWindup || kind != "archer" {
		t.Fatalf("an enemy of kind %v that sees a hero is in %q, want its wind-up", kind, archer.swing())
	}
	room.run(580 * time.Millisecond)
	if archer.swing() != SwingWindup || len(room.bolts()) != 0 {
		t.Fatalf("after 580 ms the archer is in %q with %d bolts, want still in its wind-up", archer.swing(), len(room.bolts()))
	}
	// The hero is elsewhere as the bolt leaves, and then back in its way, to stand there
	room.put(hero, 400, 600)
	room.run(tick)
	bolts := room.bolts()
	if len(bolts) != 1 {
		t.Fatalf("%d bolts after 600 ms, want 1", len(bolts))
	}
	room.put(hero, 520, 490)
	if x, _ := bolts[0].GetStateValue("x"); x != 400.0 {
		t.Errorf("the bolt starts at x = %v, want at the archer", x)
	}
	room.run(100 * time.Millisecond)
	x, _ := bolts[0].GetStateValue("x")
	y, _ := bolts[0].GetStateValue("y")
	if gone := math.Hypot(x.(float64)-400, y.(float64)-400); math.Abs(gone-32) > 0.01 || math.Abs(math.Atan2(y.(float64)-400, x.(float64)-400)-aim) > 1e-9 {
		t.Errorf("after 100 ms the bolt is at (%v, %v), want 32 px towards %v", x, y, aim)
	}
	if archer.dir != aim {
		t.Errorf("the archer looks to %v in its attack, want %v", archer.dir, aim)
	}

	// Until just before the next bolt can leave
	events := room.run(1300 * time.Millisecond)
	if hits := hitsBy(events, archer); len(hits) != 1 || hits[0].Data["damage"] != 15 || hero.health != 85 {
		t.Errorf("%d hits, health %d, want one hit of 15", len(hits), hero.health)
	}
	if len(room.bolts()) != 0 {
		t.Error("the bolt goes on after its hit")
	}
}

// AC1.2: a bolt ends at the first hero, at a wall or at its range, and passes through enemies.
func TestBolt_EndsAtHeroWallOrRange(t *testing.T) {
	t.Parallel()
	open := empty(60, 40)
	wall := with(open, 35, 20, 'B') // From x = 700
	for _, tt := range []struct {
		name string
		rows []string
		// heroes and skeletons are where they stand on the bolt's way, which starts at x = 400
		heroes, skeletons []float64
		wantHit           int // The hero that is hit, or -1
		wantEnd           float64
	}{
		{"nobody", open, nil, nil, -1, 800},
		{"a hero", open, []float64{500}, nil, 0, 500 - 19},
		{"two heroes, the nearer one joined last", open, []float64{560, 500}, nil, 1, 500 - 19},
		{"two heroes in one place", open, []float64{500, 500}, nil, 0, 500 - 19},
		{"a hero behind an enemy", open, []float64{500}, []float64{450}, 0, 500 - 19},
		{"an enemy", open, nil, []float64{450}, -1, 800},
		{"a wall", wall, nil, nil, -1, 700 - 5},
		{"a hero behind a wall", wall, []float64{760}, nil, -1, 700 - 5},
		{"a hero before a wall", wall, []float64{680}, nil, 0, 680 - 19},
		{"a hero at the end of the range", open, []float64{818}, nil, 0, 818 - 19},
		{"a hero out of range", open, []float64{820}, nil, -1, 800},
		{"a hero behind the archer", open, []float64{385}, nil, -1, 800},
	} {
		room, first := field(t, tt.rows, "AEE")
		archer := room.enemy(slices.IndexFunc(room.rules.actors, func(a *Actor) bool { return a.kind.ID == "archer" }))
		for _, a := range room.rules.actors {
			a.kind.SpeedPxPerSec, a.kind.Attack.Damage = 0, 0
		}
		archer.kind.Attack.Damage = 15
		room.put(archer, 400, 410)
		archer.dir = 0
		heroes := []*Actor{first, room.join("ben")}
		for i, hero := range heroes {
			room.put(hero, 60, 700) // Out of everybody's sight
			if i < len(tt.heroes) {
				room.put(hero, tt.heroes[i], 410)
			}
		}
		for i, x := range tt.skeletons {
			room.put(room.enemy(i), x, 410)
		}
		room.apply(room.rules.loose(archer, archer.attack())[0])
		bolt := room.bolts()[0]
		var events []*game_objects.GameEvent
		var lastX float64
		for range 100 {
			// Only the bolt acts
			archer.doing, archer.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
			lastX = bolt.x
			raised := room.run(tick)
			events = append(events, raised...)
			if len(room.bolts()) == 0 {
				break
			}
		}
		if len(room.bolts()) != 0 {
			t.Errorf("%s: the bolt still flies", tt.name)
		}
		// One that hits stays where it was a tick before
		if tt.wantHit >= 0 && (lastX > tt.wantEnd+0.01 || lastX < tt.wantEnd-6.41) || tt.wantHit < 0 && math.Abs(bolt.x-tt.wantEnd) > 0.01 {
			t.Errorf("%s: the bolt ends after x = %v at %v, want %v", tt.name, lastX, bolt.x, tt.wantEnd)
		}
		for i, hero := range heroes {
			want := Hero.MaxHealth
			if i == tt.wantHit {
				want -= 15
			}
			if hero.health != want {
				t.Errorf("%s: hero %d has health %d, want %d", tt.name, i, hero.health, want)
			}
		}
		for i := range 2 {
			if room.enemy(i).health != Skeleton.MaxHealth {
				t.Errorf("%s: the bolt harmed an enemy", tt.name)
			}
		}
		if ends := ofType(events, game_objects.EventObjectDestroyed); len(ends) != 1 || ends[0].Data["objectID"] != bolt.GetID() {
			t.Errorf("%s: the clients hear of %d ends, want 1", tt.name, len(ends))
		}
	}

	// AC2.4 of the bolts that are drawn where they are: the arrow of a hero's bow, 5 px of it and 14 of the skeleton
	for _, tt := range []struct {
		name         string
		ahead, aside float64
		want         bool
	}{
		{"beside its way, touching it", 200, 18.9, true},
		{"on the other side, touching it", 200, -18.9, true},
		{"beside its way", 200, 19.1, false},
		{"on the other side", 200, -19.1, false},
		{"at the end of its 360 px", 378, 0, true},
		{"past the end", 380, 0, false},
	} {
		room, hero := field(t, open, "E")
		skeleton := room.enemy(0)
		skeleton.kind.SpeedPxPerSec = 0
		room.put(hero, 400, 410)
		room.put(skeleton, 400+tt.ahead, 410+tt.aside)
		hero.dir = 0
		bow := itemWeapon("bow").Primary
		room.apply(room.rules.loose(hero, &bow)[0])
		hits := ofType(room.run(time.Second), EventActorHit)
		if (len(hits) == 1) != tt.want || (skeleton.health < Skeleton.MaxHealth) != tt.want || len(room.bolts()) != 0 {
			t.Errorf("the arrow at a skeleton %s: %d hits, %d health left, want a hit: %v", tt.name, len(hits), skeleton.health, tt.want)
		}
	}
}

// AC1.3: 225 px in a straight line or up to a wall, 35 health from each hero in the way, once.
func TestBrute_Charge_HitsEachHeroOnceAndStopsAtWalls(t *testing.T) {
	t.Parallel()
	open := empty(60, 40)
	wall := open
	for y := 10; y < 30; y++ {
		wall = with(wall, 30, y, 'B') // From x = 600
	}
	for _, tt := range []struct {
		name string
		rows []string
		// The hero that the brute goes for stands at (targetX, targetY), the brute at (400, 400)
		targetX, targetY float64
		others           [][2]float64
		skeleton         bool
		wantHits         []int
		wantPx           float64
	}{
		{"one hero", open, 550, 400, nil, false, []int{1}, 225},
		{"three heroes in a row and one beside", open, 480, 400, [][2]float64{{540, 410}, {640, 390}, {540, 440}}, false, []int{1, 1, 1, 0}, 225},
		{"a slanting way", open, 490, 520, nil, false, []int{1}, 225},
		{"past the end of the charge", open, 590, 400, [][2]float64{{662, 400}}, false, []int{1, 0}, 225},
		{"another enemy in its way", open, 550, 400, nil, true, []int{1}, 225},
		{"a wall ahead", wall, 550, 400, nil, false, []int{1}, 600 - 22 - 400},
		{"a wall ahead, at a slant", wall, 520, 480, nil, false, []int{1}, (600 - 22 - 400) / math.Cos(math.Atan2(80, 120))},
	} {
		room, target := field(t, tt.rows, "RE")
		skeleton, brute := room.enemy(0), room.enemy(1)
		skeleton.kind.SpeedPxPerSec, skeleton.kind.Attack.Damage = 0, 0
		heroes := []*Actor{target}
		for i := range tt.others {
			heroes = append(heroes, room.join(fmt.Sprintf("hero-%d", i)))
		}
		room.put(target, tt.targetX, tt.targetY)
		for i, at := range tt.others {
			room.put(heroes[i+1], at[0], at[1])
		}
		room.settle(brute, 400, 400)
		if tt.skeleton {
			room.settle(skeleton, 480, 405)
		}
		room.run(tick)
		if brute.swing() != SwingWindup {
			t.Fatalf("%s: the brute is in %q, want its wind-up", tt.name, brute.swing())
		}
		dir := brute.dir
		if want := math.Atan2(tt.targetY-400, tt.targetX-400); dir != want {
			t.Errorf("%s: the brute looks to %v, want %v", tt.name, dir, want)
		}
		began := room.clock.Now()
		// Whoever moves now does not turn it
		mover := room.join("mover")
		room.put(mover, 400, 330)

		var events []*game_objects.GameEvent
		var lasted time.Duration
		for brute.swing() != "" {
			swing := brute.swing()
			events = append(events, room.run(tick)...)
			if brute.dir != dir && brute.swing() != "" {
				t.Fatalf("%s: the brute turns to %v in %q", tt.name, brute.dir, brute.swing())
			}
			if swing == SwingWindup && brute.swing() == SwingStrike {
				if windup := room.clock.Now().Sub(began); windup != 800*time.Millisecond {
					t.Errorf("%s: a wind-up of %v, want 800 ms", tt.name, windup)
				}
			}
			if brute.swing() == SwingStrike {
				lasted += tick
				if state, _ := brute.GetStateValue(StateSwing); state != "strike" {
					t.Errorf("%s: the state says %v in the charge", tt.name, state)
				}
				if offLine := (brute.x-400)*math.Sin(dir) - (brute.y-400)*math.Cos(dir); math.Abs(offLine) > 1e-6 {
					t.Errorf("%s: the charge is %v px off its line", tt.name, offLine)
				}
				// Clients go on moving it by its velocity, so it has none in the tick in which it arrives
				speed := 450.0
				if brute.distanceTo(400, 400) > tt.wantPx-0.01 {
					speed = 0
				}
				dx, _ := brute.GetStateValue("dx")
				dy, _ := brute.GetStateValue("dy")
				if math.Hypot(dx.(float64)-speed*math.Cos(dir), dy.(float64)-speed*math.Sin(dir)) > 1e-6 {
					t.Errorf("%s: after %v px the velocity is (%v, %v), want %v px/s", tt.name, brute.distanceTo(400, 400), dx, dy, speed)
				}
			}
			// The next attack begins in the tick in which this one ends
			if swing == SwingRecovery && brute.swing() != SwingRecovery {
				break
			}
		}
		if gone := brute.distanceTo(400, 400); math.Abs(gone-tt.wantPx) > 0.01 {
			t.Errorf("%s: a charge of %v px, want %v", tt.name, gone, tt.wantPx)
		}
		if tt.wantPx == 225 && lasted != 500*time.Millisecond {
			t.Errorf("%s: the charge takes %v, want 500 ms", tt.name, lasted)
		}
		for i, hero := range heroes {
			hits := slices.DeleteFunc(hitsBy(events, brute), func(event *game_objects.GameEvent) bool { return event.Data["objectID"] != hero.GetID() })
			if len(hits) != tt.wantHits[i] || hero.health != Hero.MaxHealth-35*tt.wantHits[i] {
				t.Errorf("%s: hero %d took %d hits and has health %d, want %d hits of 35", tt.name, i, len(hits), hero.health, tt.wantHits[i])
			}
		}
		if mover.health != Hero.MaxHealth {
			t.Errorf("%s: the charge harmed a hero beside its way", tt.name)
		}
	}
}

// AC1.3: once per charge, so a second charge hits the same hero again.
func TestBrute_SecondCharge_HitsTheSameHeroAgain(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "R")
	brute := room.enemy(0)
	room.settle(brute, 400, 400)
	room.put(hero, 550, 400)
	for charge := 1; charge <= 2; charge++ {
		room.untilSwing(brute, SwingStrike)
		room.untilSwing(brute, SwingRecovery)
		if want := Hero.MaxHealth - 35*charge; hero.health != want {
			t.Errorf("the hero has health %d after charge %d, want %d", hero.health, charge, want)
		}
	}
}

// AC1.4: who walks aside from the start of a wind-up on is hit by nothing, from anywhere it can start.
func TestTelegraph_HeroWalksAside_IsNotHit(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cell      string
		distances []float64
	}{
		// An archer nearer than 140 px shoots only with a wall behind it
		{"A", []float64{1, 20, 28, 40, 60, 80, 100, 120, 139, 140, 160, 180, 200, 220}},
		{"R", []float64{1, 20, 36, 50, 80, 110, 140, 170, 200}},
	} {
		for _, distance := range tt.distances {
			for _, key := range []string{"W", "S"} {
				for _, walks := range []bool{true, false} {
					name := fmt.Sprintf("%s from %v px, key %s, walks %v", tt.cell, distance, key, walks)
					rows := empty(60, 40)
					for y := 10; y < 30; y++ {
						rows = with(rows, 19, y, 'B') // Up to x = 400
					}
					room, hero := field(t, rows, tt.cell)
					enemy := room.enemy(0)
					x := 400 + enemy.kind.RadiusPx
					room.settle(enemy, x, 400)
					room.put(hero, x+distance, 400)
					room.run(tick)
					if enemy.swing() != SwingWindup {
						t.Fatalf("%s: the enemy is in %q, want its wind-up", name, enemy.swing())
					}
					room.key(hero, key, walks)
					attack := enemy.kind.Attack
					flight := time.Duration(0)
					if attack.Mechanic == MechanicShot {
						flight = time.Duration(attack.BoltRangePx / attack.BoltSpeedPxPerSec * float64(time.Second))
					}
					// To the end of this attack, before a second one hits
					events := room.run(attack.Windup + max(attack.ChargeTime, flight) + 2*tick)
					if hits := len(hitsBy(events, enemy)); walks && hits != 0 || !walks && hits != 1 {
						t.Errorf("%s: %d hits", name, hits)
					}
				}
			}
		}
	}

	// AC3.5 of the sweeps that hit every body that they touch: also from so near that the bodies touch, a hero that walks
	// straight aside from 180 ms after the start of a skeleton's wind-up on is out of the way in time. One that walks only
	// from 300 ms on, or not before the blow, is not
	for _, key := range []string{"W", "S"} {
		for after, want := range map[time.Duration]int{180 * ms: 0, 300 * ms: 1, time.Second: 1} {
			room, hero := field(t, empty(60, 40), "E")
			enemy := room.enemy(0)
			room.settle(enemy, 400, 400)
			room.put(hero, 428, 400)
			room.run(tick)
			if enemy.swing() != SwingWindup {
				t.Fatalf("it is in %q, want its wind-up", enemy.swing())
			}
			var events []*game_objects.GameEvent
			for at := time.Duration(0); at < enemy.kind.Attack.Windup+2*tick; at += tick {
				if at == after {
					room.key(hero, key, true)
				}
				events = append(events, room.run(tick)...)
			}
			if hits := len(hitsBy(events, enemy)); hits != want {
				t.Errorf("key %s after %v: %d hits, want %d", key, after, hits, want)
			}
		}
	}
}

// AC3.5 of the marauder: who walks straight away from the start of a wind-up on is not hit, from anywhere it
// can start, and who stands still is.
func TestTelegraph_HeroWalksAway_IsNotHit(t *testing.T) {
	t.Parallel()
	for distance := 1.0; distance <= 44; distance++ {
		for _, walks := range []bool{true, false} {
			room, hero := field(t, empty(60, 40), "M")
			enemy := room.enemy(0)
			room.settle(enemy, 400, 400)
			room.put(hero, 400+distance, 400)
			room.run(tick)
			if enemy.swing() != SwingWindup {
				t.Fatalf("from %v px it is in %q, want its wind-up", distance, enemy.swing())
			}
			room.key(hero, "D", walks)
			events := room.run(enemy.kind.Attack.Windup + 2*tick)
			if hits := len(hitsBy(events, enemy)); walks && hits != 0 || !walks && (hits != 1 || hero.health != Hero.MaxHealth-15) {
				t.Errorf("from %v px, walks away %v: %d hits, health %d", distance, walks, hits, hero.health)
			}
		}
	}
}

// AC1.5: a bolt outlives its archer, and who dies of it has died by that archer.
func TestBolt_ArcherDead_StillHarms(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "A")
	archer := room.enemy(0)
	room.settle(archer, 400, 400)
	room.put(hero, 600, 400)
	hero.health = 10
	room.untilSwing(archer, SwingRecovery)
	archer.health = 0
	room.run(tick)
	if !archer.dead || len(room.bolts()) != 1 || hero.dead {
		t.Fatalf("archer dead: %v, %d bolts, hero dead: %v; want a dead archer with its bolt in flight", archer.dead, len(room.bolts()), hero.dead)
	}
	events := room.run(time.Second)
	died := ofType(events, EventActorDied)
	if len(died) != 1 || died[0].Data["objectID"] != "ann" || !slices.Equal(died[0].Data["killerIDs"].([]string), []string{archer.GetID()}) {
		t.Fatalf("deaths %v, want that of ann by %s", died, archer.GetID())
	}
	if !hero.dead || len(room.bolts()) != 0 {
		t.Error("the bolt did not kill the hero and end")
	}
}

// AC1.6: a reset in the middle of attacks leaves no bolt and no charge, and everybody at home.
func TestReset_MidAttack_RemovesBolts(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "AR")
	archer, brute := room.enemy(0), room.enemy(1)
	startX, startY := hero.x, hero.y
	homes := [][2]float64{{400, 500}, {600, 400}}
	room.settle(archer, homes[0][0], homes[0][1])
	room.settle(brute, homes[1][0], homes[1][1])
	room.put(hero, 600, 550)
	hero.health = 1 << 20
	room.run(840 * time.Millisecond)
	if brute.swing() != SwingStrike || brute.y == homes[1][1] || len(room.bolts()) != 1 {
		t.Fatalf("the brute is in %q with %d bolts in flight, want a charge and a bolt", brute.swing(), len(room.bolts()))
	}
	room.rules.Reset()
	if len(room.bolts()) != 0 || len(room.rules.bolts) != 0 {
		t.Error("the reset left a bolt")
	}
	for i, enemy := range []*Actor{archer, brute} {
		state := enemy.GetState()
		if enemy.x != homes[i][0] || enemy.y != homes[i][1] || state["sw"] != "" || state["dx"] != 0.0 || state["dy"] != 0.0 {
			t.Errorf("after the reset %s has the state %v, want still at home", enemy.GetID(), state)
		}
	}
	if hero.x != startX || hero.y != startY || hero.health != Hero.MaxHealth {
		t.Error("the reset did not put the hero back")
	}
	if events := room.run(time.Second); len(events) != 0 || brute.x != homes[1][0] || brute.y != homes[1][1] {
		t.Errorf("%d events after the reset, the brute at (%v, %v): an attack went on", len(events), brute.x, brute.y)
	}
}

// An archer goes nearer than 220 px, not nearer than 140 px, and shoots from there.
func TestArcher_KeepsItsDistance(t *testing.T) {
	t.Parallel()
	for _, distance := range []float64{60, 100, 180, 250} {
		room, hero := field(t, empty(60, 40), "A")
		archer := room.enemy(0)
		room.settle(archer, 600, 400)
		room.put(hero, 600+distance, 400)
		room.untilSwing(archer, SwingWindup)
		want := min(max(distance, 140), 220)
		if now := archer.distanceTo(hero.x, hero.y); math.Abs(now-want) > Archer.SpeedPxPerSec*tick.Seconds() {
			t.Errorf("from %v px the archer shoots at %v px, want %v", distance, now, want)
		}
	}
}

// A hero that hugs a wall is charged at and hit too, by a brute at the same wall or away from it.
func TestBrute_HeroBesideAWall_IsHit(t *testing.T) {
	t.Parallel()
	rows := empty(60, 40)
	for x := 10; x < 50; x++ {
		rows = with(rows, x, 15, 'B') // Down to y = 320
	}
	for _, tt := range []struct{ bruteY, heroX float64 }{
		{320 + 22, 560}, {320 + 22, 430}, {340 + 22, 560}, {320 + 22, 415}, {450, 520},
	} {
		room, hero := field(t, rows, "R")
		brute := room.enemy(0)
		room.settle(brute, 400, tt.bruteY)
		room.put(hero, tt.heroX, 320+Hero.RadiusPx)
		room.run(tick)
		if brute.swing() != SwingWindup {
			t.Errorf("brute at y = %v, hero at x = %v: the brute is in %q, want its wind-up", tt.bruteY, tt.heroX, brute.swing())
			continue
		}
		room.untilSwing(brute, SwingStrike)
		room.untilSwing(brute, SwingRecovery)
		if hero.health != Hero.MaxHealth-35 {
			t.Errorf("brute at y = %v, hero at x = %v: the hero has health %d after the charge", tt.bruteY, tt.heroX, hero.health)
		}
	}
}

// A brute walks nearer than 200 px, and does not charge at a corner that its target looks around.
func TestBrute_WallInItsWay_DoesNotCharge(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "R")
	brute := room.enemy(0)
	room.settle(brute, 400, 400)
	room.put(hero, 640, 400)
	room.untilSwing(brute, SwingWindup)
	if now := brute.distanceTo(hero.x, hero.y); now > 200 || now < 200-Brute.SpeedPxPerSec*tick.Seconds() {
		t.Errorf("the brute charges from %v px, want 200", now)
	}

	// The line between them passes the block, which ends at y = 400, but the brute is wider
	room, hero = field(t, with(empty(60, 40), 25, 19, 'B'), "R")
	brute = room.enemy(0)
	room.settle(brute, 400, 405)
	room.put(hero, 580, 405)
	room.run(tick)
	if brute.swing() != "" || brute.x <= 400 {
		t.Errorf("the brute is in %q at x = %v, want on its way past the corner", brute.swing(), brute.x)
	}
	room.untilSwing(brute, SwingStrike)
	room.untilSwing(brute, SwingRecovery)
	if hero.health != Hero.MaxHealth-35 {
		t.Errorf("the hero has health %d: the brute ran into the corner", hero.health)
	}
}

// An archer does not shoot at a corner that its target looks around. It goes on, nearer than it keeps
// away from a target that it can hit, until its bolt has room.
func TestArcher_CornerInItsWay_GoesOnUntilItCanHit(t *testing.T) {
	t.Parallel()
	// The line between them passes the block, which is from x = 500 to 520 and ends at y = 400, but the
	// bolt is wider
	rows := with(empty(60, 40), 25, 19, 'B')
	for _, tt := range []struct{ x, y, heroX, heroY float64 }{
		{390, 403, 545, 403},
		{390, 403, 600, 403},
		// A step back puts the corner in the way again
		{420, 400, 620, 403},
		{441, 402, 560, 403},
		{380, 392, 545, 407},
		{387, 389, 545, 409},
		// The bolt only just touches the corner
		{387, 395, 545, 409},
		{380, 389, 545, 411},
		{380, 395, 591, 409},
	} {
		room, hero := field(t, rows, "A")
		archer := room.enemy(0)
		room.settle(archer, tt.x, tt.y)
		room.put(hero, tt.heroX, tt.heroY)
		room.run(tick)
		if archer.swing() != "" || archer.x <= tt.x {
			t.Errorf("%+v: the archer is in %q at x = %v, want on its way past the corner", tt, archer.swing(), archer.x)
		}
		for range 400 {
			if archer.swing() == SwingRecovery {
				break
			}
			room.run(tick)
		}
		if archer.swing() != SwingRecovery {
			t.Errorf("%+v: the archer at (%v, %v) never shoots", tt, archer.x, archer.y)
			continue
		}
		if hits := hitsBy(room.run(500*time.Millisecond), archer); len(hits) != 1 || hero.health != Hero.MaxHealth-15 {
			t.Errorf("%+v: %d hits, health %d: the first bolt ended at the corner", tt, len(hits), hero.health)
		}
	}
}
