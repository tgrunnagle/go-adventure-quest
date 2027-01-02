package quest

import (
	"math"
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Longer than the bolt of a hunter flies
const hunterBoltFlies = 1300 * time.Millisecond

// hunted returns a room with a hunter at a place that is its home, and a hero at another one that never dies.
// The keys of the hero have been down for a while.
func hunted(t *testing.T, rows []string, home, hero place, keys string) (*testRoom, *Actor, *Actor) {
	t.Helper()
	room, ann := field(t, rows, "H")
	hunter := room.enemy(0)
	room.settle(hunter, home.x, home.y)
	ann.health = 1 << 30
	room.press(ann, keys, true)
	// Out of its sight, so that it begins only now
	room.put(ann, 60, 700)
	room.run(5 * tick)
	room.put(ann, hero.x, hero.y)
	return room, hunter, ann
}

func (r *testRoom) press(hero *Actor, keys string, isDown bool) {
	for _, key := range keys {
		r.key(hero, string(key), isDown)
	}
}

// hurry lets a hunter with a target not wait for a firing place any more.
func (r *testRoom) hurry(hunter, target *Actor) {
	hunter.brain.pursue(target)
	hunter.brain.seenAt = r.clock.Now()
	hunter.brain.waitsSince = r.clock.Now().Add(-hurryAfter)
}

// AC1.1
func TestHunter_WalkingHero_IsHit(t *testing.T) {
	t.Parallel()
	for _, distance := range []float64{140, 200, 240} {
		for _, tt := range []struct {
			offX, offY float64
			key        string
		}{
			{1, 0, "W"}, {1, 0, "S"}, {-1, 0, "W"}, {-1, 0, "S"}, {0, 1, "A"}, {0, 1, "D"}, {0, -1, "A"}, {0, -1, "D"},
		} {
			room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{600 + distance*tt.offX, 500 + distance*tt.offY}, tt.key)
			room.run(tick)
			if hunter.swing() != SwingWindup || hunter.x != 600 || hunter.y != 500 {
				t.Fatalf("%v px, %+v: it is in %q at (%v, %v), want its wind-up at once", distance, tt, hunter.swing(), hunter.x, hunter.y)
			}
			if hits := hitsBy(room.run(Hunter.Attack.Windup+hunterBoltFlies), hunter); len(hits) != 1 || hits[0].Data["objectID"] != hero.GetID() || hits[0].Data["damage"] != 15 {
				t.Errorf("%v px, %+v: %d hits, want one of 15", distance, tt, len(hits))
			}
		}
	}
}

// AC1.2: from any distance at which it can begin a shot, also from nearer than its firing places.
func TestTelegraph_HeroChangesItsWay_IsNotHit(t *testing.T) {
	t.Parallel()
	for _, distance := range []float64{28, 40, 60, 100, 140, 170, 200, 240} {
		for _, tt := range []struct {
			name          string
			before, after string
			isHit         bool
		}{
			{"stops", "W", "", false},
			{"turns back", "W", "S", false},
			{"stands and walks up", "", "W", false},
			{"stands and walks down", "", "S", false},
			{"walks on", "W", "W", true},
			{"stands", "", "", true},
		} {
			room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{600 + distance, 500}, tt.before)
			if distance < Hunter.Attack.KeepAwayPx {
				room.hurry(hunter, hero)
			}
			if room.run(tick); hunter.swing() != SwingWindup {
				t.Fatalf("%s at %v px: it is in %q, want its wind-up", tt.name, distance, hunter.swing())
			}
			room.press(hero, tt.before, false)
			room.press(hero, tt.after, true)
			hits := hitsBy(room.run(Hunter.Attack.Windup+hunterBoltFlies), hunter)
			if (len(hits) == 1) != tt.isHit || len(hits) > 1 {
				t.Errorf("%s at %v px: %d hits, want one: %v", tt.name, distance, len(hits), tt.isHit)
			}
		}
	}
}

// AC1.3
func TestHunter_HeroAtAWall_IsHit(t *testing.T) {
	t.Parallel()
	open := empty(60, 50)
	below, beside := open, open
	for x := 10; x < 50; x++ {
		below = with(below, x, 28, 'B') // From y = 560
	}
	for y := 10; y < 40; y++ {
		beside = with(beside, 42, y, 'B') // From x = 840
	}
	short := open
	for x := 36; x < 41; x++ {
		short = with(short, x, 28, 'B') // From x = 720 to 820
	}
	for _, tt := range []struct {
		name   string
		rows   []string
		hero   place
		keys   string
		stopsX float64 // Where the hero is at the end, or 0 for anywhere
		stopsY float64
	}{
		{"stands still", open, place{780, 500}, "", 780, 500},
		{"stands at the wall", below, place{780, 546}, "", 780, 546},
		{"head-on", below, place{780, 500}, "S", 780, 546},
		{"already at the wall", below, place{780, 546}, "S", 780, 546},
		{"head-on, behind it", beside, place{780, 500}, "D", 826, 500},
		{"at an angle", below, place{740, 510}, "SA", 0, 546},
		{"at an angle, the other way", below, place{740, 510}, "SD", 0, 546},
		{"along the wall", below, place{740, 546}, "SD", 0, 546},
		{"at an angle to one beside", beside, place{800, 480}, "SD", 826, 0},
		{"around the end of the wall", short, place{745, 530}, "SA", 0, 0},
	} {
		room, hunter, hero := hunted(t, tt.rows, place{600, 500}, tt.hero, tt.keys)
		if room.run(tick); hunter.swing() != SwingWindup {
			t.Fatalf("%s: it is in %q, want its wind-up", tt.name, hunter.swing())
		}
		var hits int
		for range (Hunter.Attack.Windup + hunterBoltFlies) / tick {
			if hits += len(hitsBy(room.run(tick), hunter)); hits > 0 {
				break
			}
		}
		if hits != 1 {
			t.Errorf("%s: it misses the hero, which is at (%v, %v)", tt.name, hero.x, hero.y)
		}
		if (tt.stopsX != 0 && math.Abs(hero.x-tt.stopsX) > 0.01) || (tt.stopsY != 0 && math.Abs(hero.y-tt.stopsY) > 0.01) {
			t.Errorf("%s: the hero is at (%v, %v), want (%v, %v): the test shows something else", tt.name, hero.x, hero.y, tt.stopsX, tt.stopsY)
		}
	}
}

// One that will be behind a corner is shot at where it is.
func TestHunter_NoWayToWhereTheHeroWillBe_AimsAtTheHero(t *testing.T) {
	t.Parallel()
	rows := empty(60, 50)
	for y := 27; y < 40; y++ {
		rows = with(rows, 34, y, 'B') // From x = 680 to 700 and y = 540 down
	}
	room, hunter, _ := hunted(t, rows, place{600, 500}, place{780, 500}, "S")
	if room.run(tick); hunter.swing() != SwingWindup || hunter.dir != 0 {
		t.Errorf("it is in %q and looks to %v, want its wind-up at the hero, to 0", hunter.swing(), hunter.dir)
	}
	room, hunter, _ = hunted(t, empty(60, 50), place{600, 500}, place{780, 500}, "S")
	if room.run(tick); hunter.swing() != SwingWindup || hunter.dir < 0.5 {
		t.Errorf("without the wall it is in %q and looks to %v, want ahead of the hero", hunter.swing(), hunter.dir)
	}
}

// A hero stands still in its attack, whatever keys it holds.
func TestHunter_HeroAttacks_AimsAtTheHero(t *testing.T) {
	t.Parallel()
	for _, attacks := range []bool{true, false} {
		room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{780, 500}, "S")
		if attacks {
			hero.doing, hero.doingUntil = SwingWindup, room.clock.Now().Add(Sword.Primary.Windup)
		}
		if room.run(tick); hunter.swing() != SwingWindup || (hunter.dir == 0) != attacks {
			t.Errorf("hero attacks %v: it is in %q and looks to %v, want its wind-up, at the hero: %v", attacks, hunter.swing(), hunter.dir, attacks)
		}
	}
}

// AC1.4
func TestHunter_HeroWalksAway_NoWastedShot(t *testing.T) {
	t.Parallel()
	for _, distance := range []float64{110, 140, 180} {
		room, hunter, hero := hunted(t, empty(90, 40), place{400, 400}, place{400 + distance, 400}, "D")
		if distance < Hunter.Attack.KeepAwayPx {
			room.hurry(hunter, hero) // Else it would first go away from the hero
		}
		for i := range 1500 * time.Millisecond / tick {
			before := hunter.x
			if room.run(tick); hunter.swing() != "" {
				t.Fatalf("from %v px it begins a shot after %d ticks", distance, i)
			}
			// To the hero, or to a firing place nearer to it
			if hunter.x <= before {
				t.Fatalf("from %v px it goes from x = %v to %v, want after the hero", distance, before, hunter.x)
			}
		}
		if gone := hunter.x - 400; gone < 0.95*Hunter.SpeedPxPerSec*1.5 {
			t.Errorf("from %v px it goes %v px after the hero in 1.5 s", distance, gone)
		}
		room.key(hero, "D", false)
		took := time.Duration(0)
		for ; hunter.swing() == "" && took < 3*time.Second; took += tick {
			room.run(tick)
		}
		if took > time.Second {
			t.Errorf("from %v px it shoots %v after the hero stops", distance, took)
		}
		if hits := hitsBy(room.run(Hunter.Attack.Windup+hunterBoltFlies), hunter); len(hits) != 1 {
			t.Errorf("from %v px: %d hits after the hero stops, want 1", distance, len(hits))
		}
	}
}

// Every shot at a hero that stands still is from a firing place, 60 px or more from the last one, and hits.
func TestHunter_StandingHero_IsShotFromSeveralPlaces(t *testing.T) {
	t.Parallel()
	room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{800, 500}, "")
	var last place
	for shot := range 6 {
		began := room.clock.Now()
		room.untilSwing(hunter, SwingWindup)
		at := place{hunter.x, hunter.y}
		if distance := hunter.distanceTo(hero.x, hero.y); distance < 140-1e-6 || distance > 240+1e-6 {
			t.Errorf("shot %d is from %v px", shot, distance)
		}
		if shot > 0 {
			if moved := math.Hypot(at.x-last.x, at.y-last.y); moved < 60-1e-6 {
				t.Errorf("shot %d is from %v px beside the one before", shot, moved)
			}
			// It takes a place that is near: the lattice has one within 10 px or so of 60 px
			if took := room.clock.Now().Sub(began); took > 750*time.Millisecond {
				t.Errorf("shot %d is %v after the recovery, want the shortest walk", shot, took)
			}
		}
		last = at
		events := room.untilSwing(hunter, SwingRecovery)
		if events = append(events, room.untilSwing(hunter, "")...); len(hitsBy(events, hunter)) != 1 {
			t.Errorf("shot %d hits %d times, want once", shot, len(hitsBy(events, hunter)))
		}
	}
}

// AC2.2
func TestHunter_Cornered_GetsOut(t *testing.T) {
	t.Parallel()
	const corner = 20 + 14.0 // The walls are up to 20 px
	rows := empty(60, 50)
	for i := range 60 {
		rows = with(rows, i, 0, 'B')
	}
	for i := range 50 {
		rows = with(rows, 0, i, 'B')
	}
	for _, degrees := range []float64{0, 20, 45, 70, 90} {
		x, y := math.Cos(degrees*math.Pi/180), math.Sin(degrees*math.Pi/180)
		room, hunter, hero := hunted(t, rows, place{corner, corner}, place{corner + 80*x, corner + 80*y}, "")
		for took := time.Duration(0); hunter.swing() == "" && took < 5*time.Second; took += tick {
			room.run(tick)
			room.checkFree(hunter)
		}
		if hunter.swing() == "" {
			t.Fatalf("hero at %v degrees: it does not shoot", degrees)
		}
		if distance := hunter.distanceTo(hero.x, hero.y); distance < 140-1e-6 {
			t.Errorf("hero at %v degrees: the next shot is from %v px, want 140 or more", degrees, distance)
		}
		if hits := hitsBy(room.run(Hunter.Attack.Windup+hunterBoltFlies), hunter); len(hits) != 1 {
			t.Errorf("hero at %v degrees: %d hits, want 1", degrees, len(hits))
		}
	}
}

// AC2.3
func TestHunter_WallInItsWay_FindsAPlace(t *testing.T) {
	t.Parallel()
	block := with(empty(60, 40), 25, 19, 'B') // From x = 500 to 520 and y = 380 to 400
	wall := empty(60, 40)
	for y := 10; y < 24; y++ {
		wall = with(wall, 25, y, 'B') // From x = 500 to 520 and y = 200 to 480
	}
	for _, tt := range []struct {
		name       string
		rows       []string
		home, hero place
		// isHidden is whether it does not see the hero from its home
		isHidden bool
	}{
		{"out of a pocket", pocket(), place{450, 390}, place{570, 390}, true},
		{"out of a pocket, up", pocket(), place{450, 430}, place{500, 300}, true},
		{"around a long wall", wall, place{440, 400}, place{580, 400}, true},
		{"around a long wall, near its end", wall, place{440, 460}, place{600, 440}, true},
		// The line between them is free, but the bolt is wider
		{"past a corner", block, place{390, 403}, place{545, 403}, false},
		{"past a corner, farther", block, place{390, 403}, place{600, 403}, false},
		{"past a corner, at a slant", block, place{380, 392}, place{545, 407}, false},
		{"only just past a corner", block, place{387, 395}, place{545, 409}, false},
		{"only just past a corner, steeper", block, place{380, 389}, place{545, 411}, false},
	} {
		room, hunter, hero := hunted(t, tt.rows, tt.home, tt.hero, "")
		if room.rules.sees(hunter, hero) == tt.isHidden {
			t.Fatalf("%s: it sees the hero: %v", tt.name, !tt.isHidden)
		}
		hunter.brain.pursue(hero)
		hunter.brain.seenAt = room.clock.Now()
		for shot := range 3 {
			took := time.Duration(0)
			for ; hunter.swing() == "" && took < 5*time.Second; took += tick {
				room.run(tick)
				room.checkFree(hunter)
			}
			if hunter.swing() == "" {
				t.Fatalf("%s: it does not shoot", tt.name)
			}
			if shot == 0 && hunter.distanceTo(tt.home.x, tt.home.y) < 1 {
				t.Errorf("%s: it shoots from where the wall is in the way", tt.name)
			}
			// The first shots can be from firing places that it comes to on its way. This one is from right where
			// it goes to: a few pixels off, a wall could be in the way of its bolt
			if off := hunter.distanceTo(hunter.brain.post.x, hunter.brain.post.y); shot == 2 && off > therePx {
				t.Errorf("%s: it shoots from %v px beside its firing place", tt.name, off)
			}
			events := append(room.untilSwing(hunter, SwingRecovery), room.untilSwing(hunter, "")...)
			if len(hitsBy(events, hunter)) != 1 {
				t.Errorf("%s: shot %d from (%v, %v) ends at a wall", tt.name, shot, hunter.x, hunter.y)
			}
		}
	}
}

// Also when it need not wait for a firing place any more, it does not shoot at a wall, and goes on to a firing
// place and not to the hero.
func TestHunter_WallInItsWay_HurriesNoShot(t *testing.T) {
	t.Parallel()
	block := with(empty(60, 40), 25, 19, 'B') // From x = 500 to 520 and y = 380 to 400
	room, hunter, hero := hunted(t, block, place{390, 403}, place{545, 403}, "")
	if !room.rules.sees(hunter, hero) {
		t.Fatal("it does not see the hero")
	}
	room.hurry(hunter, hero)
	if room.run(tick); hunter.swing() != "" || !hunter.brain.hasPost {
		t.Errorf("it is in %q, with a firing place: %v, want on its way to one", hunter.swing(), hunter.brain.hasPost)
	}
}

// AC2.4: not before 2.5 s after its recovery, and then at once.
func TestHunter_Chased_StillShoots(t *testing.T) {
	t.Parallel()
	const beside = 60.0
	room, hunter, hero := hunted(t, empty(200, 200), place{2000, 2000}, place{2000 - beside, 2000}, "")
	room.untilSwing(hunter, SwingWindup)
	for shot := range 4 {
		room.untilSwing(hunter, SwingRecovery)
		room.untilSwing(hunter, "")
		// It is not about the leash
		hunter.brain.homeX, hunter.brain.homeY = hunter.x, hunter.y
		took := time.Duration(0)
		for ; hunter.swing() == ""; took += tick {
			if took > 3500*time.Millisecond {
				t.Fatalf("shot %d is not within 3.5 s of the recovery", shot)
			}
			// The hero comes after it, from where it was
			offX, offY := unit(hero.x-hunter.x, hero.y-hunter.y)
			room.put(hero, hunter.x+beside*offX, hunter.y+beside*offY)
			room.run(tick)
		}
		if took < hurryAfter || took > hurryAfter+2*tick {
			t.Errorf("shot %d is %v after the recovery, want 2.5 s", shot, took)
		}
	}
}

// Without a firing place it goes towards the hero, and shoots from there after 2.5 s.
func TestHunter_NoFiringPlace_ComesToTheHero(t *testing.T) {
	t.Parallel()
	// A closed room of 120 by 100 px, too small to be 140 px away anywhere
	rows := empty(60, 40)
	for x := 20; x <= 27; x++ {
		for y := 18; y <= 24; y++ {
			if x == 20 || x == 27 || y == 18 || y == 24 {
				rows = with(rows, x, y, 'B')
			}
		}
	}
	room, hunter, hero := hunted(t, rows, place{436, 396}, place{526, 396}, "")
	room.run(500 * time.Millisecond)
	if near := hunter.distanceTo(hero.x, hero.y); hunter.brain.hasPost || near > 40 {
		t.Errorf("after 0.5 s it is %v px from the hero, with a firing place: %v, want on its way there without", near, hunter.brain.hasPost)
	}
	room.run(1900 * time.Millisecond)
	if hunter.swing() != "" || hunter.distanceTo(hero.x, hero.y) > 28 {
		t.Errorf("after 2.4 s it is in %q, %v px from the hero, want waiting next to it", hunter.swing(), hunter.distanceTo(hero.x, hero.y))
	}
	if room.run(200 * time.Millisecond); hunter.swing() != SwingWindup {
		t.Errorf("after 2.6 s it is in %q, want its wind-up", hunter.swing())
	}
}

// Without a firing place it also finds its way around a wall to the hero.
func TestHunter_NoFiringPlaceBehindAWall_FindsItsWay(t *testing.T) {
	t.Parallel()
	// A closed room of 120 by 120 px, too small to be 140 px away anywhere, with a wall from the top to 40 px
	// above the bottom between the two
	rows := empty(60, 40)
	for x := 20; x <= 27; x++ {
		for y := 18; y <= 25; y++ {
			if x == 20 || x == 27 || y == 18 || y == 25 || (x == 23 && y < 23) {
				rows = with(rows, x, y, 'B')
			}
		}
	}
	const wallEndsX = 480
	room, hunter, hero := hunted(t, rows, place{440, 394}, place{510, 394}, "")
	if room.rules.sees(hunter, hero) {
		t.Fatal("it sees the hero")
	}
	hunter.brain.pursue(hero)
	hunter.brain.seenAt = room.clock.Now()
	for took := time.Duration(0); hunter.x < wallEndsX+hunter.kind.RadiusPx; took += tick {
		if took > 2*time.Second {
			t.Fatalf("after %v it is at (%v, %v), want on the hero's side of the wall", took, hunter.x, hunter.y)
		}
		room.run(tick)
		room.checkFree(hunter)
		if hunter.brain.hasPost {
			t.Fatalf("it has the firing place %v", hunter.brain.post)
		}
	}
}

// It keeps its firing place while that is one, and looks for another one when it is none any more.
func TestHunter_FiringPlace_IsKept(t *testing.T) {
	t.Parallel()
	room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{690, 500}, "")
	room.run(2 * tick)
	post, searchedAt := hunter.brain.post, hunter.brain.searchedAt
	if !hunter.brain.hasPost {
		t.Fatal("it has no firing place")
	}
	// It would find another one from here
	room.put(hero, 690, 530)
	room.run(20 * tick)
	if hunter.brain.post != post || hunter.brain.searchedAt != searchedAt || hunter.swing() != "" {
		t.Errorf("it searches again at %v and has the place %v, want still %v", hunter.brain.searchedAt, hunter.brain.post, post)
	}
	room.put(hero, post.x+100, post.y)
	room.run(2 * tick)
	if distance := math.Hypot(hunter.brain.post.x-hero.x, hunter.brain.post.y-hero.y); hunter.brain.post == post || distance < 140 {
		t.Errorf("the hero is at its firing place, and it still goes %v px near to it", distance)
	}
}

// AC3.1: the blows of a hero kill one, which counts as a kill of the hero.
func TestHunter_Struck_Dies(t *testing.T) {
	t.Parallel()
	room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{560, 500}, "")
	hunter.kind.SpeedPxPerSec = 0
	var events []*game_objects.GameEvent
	for want := Hunter.MaxHealth - Sword.Damage.Min; want >= 0; want -= Sword.Damage.Min {
		events = append(events, room.attack(hero, hunter)...)
		if hunter.health != want {
			t.Fatalf("a blow leaves %d health, want %d", hunter.health, want)
		}
	}
	died := ofType(events, EventActorDied)
	if !hunter.dead || len(died) != 1 || !reflect.DeepEqual(died[0].Data["killerIDs"], []string{"ann"}) {
		t.Errorf("dead: %v, with the deaths %v, want one by ann", hunter.dead, died)
	}
	if kills := room.rules.Stats()["ann"]["kills"]; kills != 1 {
		t.Errorf("ann has %v kills, want 1", kills)
	}
}

// AC2.5: what one does about a hero ends with its death, and with a reset, after which the game is as new.
func TestHunter_Reset_ForgetsAll(t *testing.T) {
	t.Parallel()
	forgotten := func(b *brain) bool {
		return b.target == nil && len(b.way) == 0 && !b.hasPost && !b.hasShot && b.waitsSince.IsZero()
	}
	home, inFront, behind := place{450, 390}, place{300, 410}, place{570, 410}
	play := func(room *testRoom, ticks int, at place) []map[string]interface{} {
		var states []map[string]interface{}
		for range ticks {
			hero := room.rules.actors[len(room.rules.actors)-1]
			hero.health = 1 << 30
			room.put(hero, at.x, at.y)
			room.run(tick)
			states = append(states, room.timelessState(room.enemy(0)))
		}
		return states
	}
	fresh := func() *testRoom {
		room, _ := field(t, pocket(), "H")
		room.settle(room.enemy(0), home.x, home.y)
		return room
	}
	for _, tt := range []struct {
		name  string
		until func(a *Actor) bool
	}{
		{"on its way", func(a *Actor) bool { return len(a.brain.way) > 0 && a.brain.hasPost }},
		{"in its wind-up", func(a *Actor) bool { return a.swing() == SwingWindup }},
		{"on its way after a shot", func(a *Actor) bool { return a.swing() == "" && a.brain.hasShot && a.brain.hasPost }},
	} {
		for _, end := range []string{"death", "reset"} {
			name := tt.name + ", " + end
			room := fresh()
			hunter := room.enemy(0)
			play(room, 1, inFront)
			hunter.doing, hunter.brain.hasShot = "", false
			for i := 0; !tt.until(hunter); i++ {
				if i > 500 {
					t.Fatalf("%s: it never is", name)
				}
				play(room, 1, behind)
			}
			if end == "death" {
				hunter.health = 0
				if room.run(tick); !hunter.dead || !forgotten(hunter.brain) {
					t.Errorf("%s: it still has %+v", name, hunter.brain)
				}
				room.put(room.rules.actors[1], 60, 700)
				if room.run(Hunter.Respawn + 2*tick); hunter.dead || !forgotten(hunter.brain) || hunter.x != home.x || hunter.y != home.y {
					t.Errorf("%s: back to life at (%v, %v) it has %+v", name, hunter.x, hunter.y, hunter.brain)
				}
				continue
			}
			room.rules.Reset()
			if !forgotten(hunter.brain) {
				t.Errorf("%s: it still has %+v", name, hunter.brain)
			}
			game := func(room *testRoom) []map[string]interface{} {
				return append(play(room, 2, inFront), play(room, 300, behind)...)
			}
			if !reflect.DeepEqual(game(room), game(fresh())) {
				t.Errorf("%s: the game after it is another one than that of a new room", name)
			}
		}
	}
}

// AC3.4: a hunter takes no side of a hero from the marauders.
func TestHunter_BesideMarauders_TakesNoSide(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 50), "HMM")
	hero.health = 1 << 30
	marauders := []*Actor{room.enemy(0), room.enemy(1)}
	hunter := room.enemy(2)
	room.settle(marauders[0], 500, 480)
	room.settle(marauders[1], 500, 520)
	room.settle(hunter, 700, 340)
	room.put(hero, 640, 500)
	room.run(2 * tick)
	if hunter.brain.target != hero || hunter.brain.hasSide {
		t.Errorf("the hunter has the target %v and a side: %v", hunter.brain.target, hunter.brain.hasSide)
	}
	if apart := math.Abs(math.Remainder(marauders[0].brain.side-marauders[1].brain.side, 2*math.Pi)); math.Abs(apart-math.Pi) > 1e-9 {
		t.Errorf("the marauders have sides %v apart, want opposite ones", apart)
	}
}

// What passes a wall nearer than a distance, also at its corners and with an end beside it.
func TestPassesNear(t *testing.T) {
	t.Parallel()
	wall := geo.Box{Left: 100, Top: 100, Right: 140, Bottom: 120}
	for _, tt := range []struct {
		from, to place
		want     bool
	}{
		{place{50, 110}, place{200, 110}, true},      // Through
		{place{120, 0}, place{120, 300}, true},       // Through, upright
		{place{110, 105}, place{130, 115}, true},     // Inside
		{place{50, 94}, place{200, 94}, false},       // Beside
		{place{50, 96}, place{200, 96}, true},        // Beside, nearer
		{place{50, 110}, place{94, 110}, false},      // Ends before it
		{place{50, 110}, place{96, 110}, true},       // Ends nearer
		{place{88, 100}, place{100, 88}, false},      // Past a corner, 8.5 px away
		{place{92, 100}, place{100, 92}, false},      // 5.7 px away
		{place{94, 100}, place{100, 94}, true},       // 4.2 px away
		{place{96.2, 96.2}, place{50, 50}, false},    // Ends 5.4 px from a corner, in the box around the wall
		{place{96.6, 96.6}, place{50, 50}, true},     // 4.8 px
		{place{96.6, 96.6}, place{96.6, 96.6}, true}, // No way at all
	} {
		if passesNear(tt.from, tt.to, 5, wall) != tt.want || passesNear(tt.to, tt.from, 5, wall) != tt.want {
			t.Errorf("from %v to %v passes near: %v, want %v", tt.from, tt.to, !tt.want, tt.want)
		}
	}
}

// surrounded returns a room with 15 hunters after a hero that is behind rocks. Their bolts fit between the
// rocks, or there is no gap: then they have no firing place, and no way to the hero.
func surrounded(t testing.TB, hasPlaces bool) (*testRoom, *Actor) {
	t.Helper()
	const size, middle = 75, 37
	rows := with(empty(size, size), middle, middle, '@')
	for i := -3; i <= 3; i++ {
		if i%2 != 0 || !hasPlaces {
			rows = with(with(rows, middle+i, middle-3, 'B'), middle+i, middle+3, 'B')
			rows = with(with(rows, middle-3, middle+i, 'B'), middle+3, middle+i, 'B')
		}
	}
	for i := range 15 {
		angle := 2 * math.Pi * float64(i) / 15
		rows = with(rows, middle+int(math.Round(12*math.Cos(angle))), middle+int(math.Round(12*math.Sin(angle))), 'H')
	}
	room := newTestRoom(t, engine.Options{}, rows...)
	return room, room.join("ann")
}

// chase plays a tick in which all hunters of surrounded are after the hero, which goes to and fro.
func (r *testRoom) chase(hero *Actor, i int) {
	for _, a := range r.rules.actors {
		if a.brain != nil {
			if a.brain.target != hero {
				a.brain.pursue(hero)
			}
			a.brain.seenAt = r.clock.Now()
		}
	}
	hero.health = 1 << 30
	r.put(hero, 750+25*math.Sin(float64(i)/8), 750+25*math.Cos(float64(i)/8))
	r.clock.Advance(tick)
}

// AC2.6 of the hunter: BenchmarkTick measures the slowest tick, as for marauders.
func benchmarkSurrounded(b *testing.B, hasPlaces bool) {
	const ticks = int(2 * time.Second / tick)
	took := make([][]time.Duration, ticks)
	room, hero := surrounded(b, hasPlaces)
	for b.Loop() {
		room.rules.Reset()
		for i := range ticks {
			room.chase(hero, i)
			began := time.Now()
			raised := room.rules.AfterTick(room.objects).Events
			took[i] = append(took[i], time.Since(began))
			for _, event := range raised {
				room.apply(event)
			}
		}
	}
	reportSlowest(b, took)
}
