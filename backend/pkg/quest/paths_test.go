package quest

import (
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
)

// pocket returns a layout with walls around the cells from (19, 18) to (24, 22), which are open to the left
// only. The way out leads past the corners at x = 380, and the back wall is from x = 500 to 520.
func pocket() []string {
	rows := empty(60, 40)
	for x := 19; x <= 25; x++ {
		rows = with(with(rows, x, 17, 'B'), x, 23, 'B')
	}
	for y := 17; y <= 23; y++ {
		rows = with(rows, 25, y, 'B')
	}
	return rows
}

// raider returns the only marauder of a room, at a place that is its home from now on, and the hero at one
// that it has seen in the last tick. The hero never dies.
func raider(t *testing.T, rows []string, home, seenAt place) (*testRoom, *Actor, *Actor) {
	t.Helper()
	room, hero := field(t, rows, "M")
	enemy := room.enemy(0)
	hero.health = 1 << 30
	room.settle(enemy, home.x, home.y)
	room.put(hero, seenAt.x, seenAt.y)
	room.run(tick)
	if enemy.brain.target != hero {
		t.Fatalf("the marauder at %v does not see the hero at %v", home, seenAt)
	}
	return room, enemy, hero
}

// checkFree fails the test if an actor is in a wall.
func (r *testRoom) checkFree(a *Actor) {
	r.t.Helper()
	if r.rules.solids.Overlaps(a.x, a.y, a.kind.RadiusPx) {
		r.t.Fatalf("%s is in a wall at (%v, %v)", a.GetID(), a.x, a.y)
	}
}

// AC2.2
func TestMarauder_Pocket_GoesAround(t *testing.T) {
	t.Parallel()
	const radius = 14.0
	for _, tt := range []struct {
		home, hero place
		// corners are those of the walls that the shortest way touches
		corners []place
	}{
		{place{450, 390}, place{570, 390}, []place{{380, 360}, {380, 340}, {520, 340}}},
		{place{450, 390}, place{560, 350}, []place{{380, 360}, {380, 340}, {520, 340}}},
		{place{430, 430}, place{560, 440}, []place{{380, 460}, {380, 480}, {520, 480}}},
		{place{480, 440}, place{500, 520}, []place{{380, 460}, {380, 480}}},
	} {
		room, enemy, hero := raider(t, pocket(), tt.home, place{300, 410})
		room.settle(enemy, tt.home.x, tt.home.y)
		room.put(hero, tt.hero.x, tt.hero.y)
		if room.rules.sees(enemy, hero) {
			t.Fatalf("%+v: it sees the hero", tt)
		}

		// A string around circles of its radius at the corners: along the tangents and the arcs
		stops := append(append([]place{tt.home}, tt.corners...), tt.hero)
		way, turned := 0.0, 0.0
		for i := 1; i < len(stops); i++ {
			length := math.Hypot(stops[i].x-stops[i-1].x, stops[i].y-stops[i-1].y)
			if i == 1 || i == len(stops)-1 {
				turned += math.Asin(radius / length)
				length = math.Sqrt(length*length - radius*radius)
			}
			way += length
		}
		for i := 1; i < len(stops)-1; i++ {
			in := math.Atan2(stops[i].y-stops[i-1].y, stops[i].x-stops[i-1].x)
			out := math.Atan2(stops[i+1].y-stops[i].y, stops[i+1].x-stops[i].x)
			turned += math.Abs(math.Remainder(out-in, 2*math.Pi))
		}
		shortest := time.Duration((way + turned*radius - 44) / Marauder.SpeedPxPerSec * float64(time.Second))
		if shortest >= forgetAfter {
			t.Fatalf("%+v: the shortest way takes %v, longer than it remembers", tt, shortest)
		}

		took := time.Duration(0)
		for ; enemy.swing() == "" && took < 2*shortest; took += tick {
			room.run(tick)
			room.checkFree(enemy)
		}
		if took > shortest*13/10 || took < shortest*9/10 {
			t.Errorf("%+v: it attacks after %v, and the shortest way takes %v", tt, took, shortest)
		}
		if hits := hitsBy(room.untilSwing(enemy, SwingRecovery), enemy); len(hits) != 1 {
			t.Errorf("%+v: its first blow hits %d times, want once", tt, len(hits))
		}
	}
}

// AC2.3
func TestMarauder_LosesTarget_GoesHome(t *testing.T) {
	t.Parallel()
	home := place{450, 410}
	rows := pocket()
	// A closed box, to be out of sight in
	for x := 40; x <= 44; x++ {
		for y := 18; y <= 22; y++ {
			if x == 40 || x == 44 || y == 18 || y == 22 {
				rows = with(rows, x, y, 'B')
			}
		}
	}
	box := place{850, 410}
	for _, tt := range []struct {
		name string
		lose func(room *testRoom, hero *Actor)
		// after is how long it keeps its target
		after time.Duration
	}{
		{"unseen", func(room *testRoom, hero *Actor) { room.put(hero, box.x, box.y) }, forgetAfter},
		{"too far away", func(room *testRoom, hero *Actor) { room.put(hero, home.x+LeashPx+1, home.y) }, tick},
		{"dead", func(_ *testRoom, hero *Actor) { hero.health = 0 }, tick},
		{"gone", func(room *testRoom, hero *Actor) { room.rules.PlayerLeft(hero.GetID()) }, tick},
	} {
		room, enemy, hero := raider(t, rows, home, place{300, 410})
		room.settle(enemy, home.x, home.y)
		room.put(hero, 570, 410)
		room.untilSwing(enemy, SwingWindup)
		tt.lose(room, hero)
		if tt.name == "dead" {
			room.run(tick) // In which the hero dies
		}
		if tt.after > tick {
			if room.run(tt.after - tick); enemy.brain.target != hero {
				t.Errorf("%s: it gives up before %v", tt.name, tt.after)
			}
			room.run(tick)
		} else {
			// It looks up from its attack at the end of it
			room.untilSwing(enemy, "")
			room.run(tick)
		}
		if enemy.brain.target != nil {
			t.Errorf("%s: it still has its target", tt.name)
		}
		if room.rules.hasRoomTo(enemy, home) {
			t.Fatalf("%s: at (%v, %v) no wall is between it and its home, so the test shows nothing", tt.name, enemy.x, enemy.y)
		}
		for range 6 * time.Second / tick {
			room.run(tick)
			room.checkFree(enemy)
		}
		if enemy.distanceTo(home.x, home.y) > arrivedPx {
			t.Errorf("%s: it is at (%v, %v), want back at its home", tt.name, enemy.x, enemy.y)
		}
	}
}

// AC2.4
func TestMarauder_NoWay_StandsStill(t *testing.T) {
	t.Parallel()
	// The hero is in a closed room, whose left wall has a gap of 20 px at y = 400
	rows := empty(60, 40)
	for x := 25; x <= 40; x++ {
		rows = with(with(rows, x, 14, 'B'), x, 26, 'B')
	}
	for y := 14; y <= 26; y++ {
		rows = with(rows, 40, y, 'B')
		if y != 20 {
			rows = with(rows, 25, y, 'B')
		}
	}
	room, enemy, hero := raider(t, rows, place{400, 410}, place{600, 410})
	for i := range 2 * forgetAfter / tick {
		// To and fro, in sight
		hero.y = 410 + float64(i%5)
		room.rules.place(hero)
		room.run(tick)
		if enemy.x != 400 || enemy.y != 410 || enemy.swing() != "" {
			t.Fatalf("after tick %d it is at (%v, %v) in %q, want still at its place", i, enemy.x, enemy.y, enemy.swing())
		}
		if want := math.Atan2(hero.y-410, 200); enemy.dir != want {
			t.Fatalf("after tick %d it looks to %v, want to the hero at %v", i, enemy.dir, want)
		}
	}
	if enemy.brain.target != hero {
		t.Fatal("it gives up a hero that it sees")
	}
	room.put(hero, 600, 500)
	if room.run(forgetAfter - tick); enemy.brain.target != hero || enemy.x != 400 {
		t.Errorf("it is at x = %v with the target %v, want waiting for 3 s", enemy.x, enemy.brain.target)
	}
	if room.run(tick); enemy.brain.target != nil {
		t.Error("it has not given up after 3 s")
	}
}

// A search covers 600 px around the home of the enemy, and not a way that leads farther.
func TestPath_FarWay_IsNotTaken(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		// The wall between the two is open below this row, and has a gap of 20 px where they see each other
		lastRow int
		goes    bool
	}{
		{44, true},  // The way leads past y = 900, 490 px below
		{53, false}, // Past y = 1080, 670 px below
	} {
		rows := empty(60, 60)
		for y := 0; y <= tt.lastRow; y++ {
			if y != 20 {
				rows = with(rows, 22, y, 'B')
			}
		}
		home := place{400, 410}
		room, enemy, hero := raider(t, rows, home, place{560, 410})
		room.run(2 * time.Second)
		if enemy.brain.target != hero {
			t.Fatalf("open below row %d: it does not see the hero", tt.lastRow)
		}
		if goes := enemy.distanceTo(home.x, home.y) > 100; goes != tt.goes || (!goes && enemy.distanceTo(home.x, home.y) != 0) {
			t.Errorf("open below row %d: it is at (%v, %v), want on its way: %v", tt.lastRow, enemy.x, enemy.y, tt.goes)
		}
	}
}

// besieged returns a room with 15 marauders that all see a hero and have no room to go straight to it. It
// stands among rocks with gaps of 20 px between them, all around or, if isOpen, with a wide one on one side.
func besieged(t testing.TB, isOpen bool) (*testRoom, *Actor) {
	t.Helper()
	const size, middle = 75, 37
	rows := with(empty(size, size), middle, middle, '@')
	for i := -3; i <= 3; i++ {
		if i%2 != 0 {
			rows = with(with(rows, middle+i, middle-3, 'B'), middle+i, middle+3, 'B')
			rows = with(rows, middle-3, middle+i, 'B')
			if !isOpen {
				rows = with(rows, middle+3, middle+i, 'B')
			}
		}
	}
	probe := newTestRoom(t, engine.Options{}, with(rows, 0, 0, 'M')...)
	hero, scout := probe.join("ann"), probe.enemy(0)
	probe.put(hero, middle*20+10, middle*20+10)
	marauders := 0
	for y := middle - 12; y <= middle+12; y += 2 {
		for x := middle - 12; x <= middle+12; x += 2 {
			probe.put(scout, float64(x*20+10), float64(y*20+10))
			if marauders < 15 && probe.rules.sees(scout, hero) && scout.distanceTo(hero.x, hero.y) > 120 &&
				!probe.rules.isWayFree(scout, scout.x, scout.y, hero, &scout.kind.Attack, scout.kind.RadiusPx) {
				rows = with(rows, x, y, 'M')
				marauders++
			}
		}
	}
	if marauders != 15 {
		t.Fatalf("only %d places see the hero", marauders)
	}
	room := newTestRoom(t, engine.Options{}, rows...)
	hero = room.join("ann")
	hero.health = 1 << 30
	room.put(hero, middle*20+10, middle*20+10)
	return room, hero
}

// AC2.5
func TestPath_SearchesAreRare(t *testing.T) {
	t.Parallel()
	for _, isOpen := range []bool{false, true} {
		room, hero := besieged(t, isOpen)
		last := make(map[*Actor]time.Time)
		total := 0
		for i := range 5 * time.Second / tick {
			room.run(tick)
			searches := 0
			for j := range 15 {
				enemy := room.enemy(j)
				if i == 0 && enemy.brain.target != hero {
					t.Fatalf("open %v: %s does not see the hero at once", isOpen, enemy.GetID())
				}
				at := enemy.brain.searchedAt
				if at != last[enemy] {
					searches++
					if since := at.Sub(last[enemy]); !last[enemy].IsZero() && since < 250*time.Millisecond {
						t.Fatalf("open %v: %s searches again after %v", isOpen, enemy.GetID(), since)
					}
					last[enemy] = at
				}
				if !isOpen && len(enemy.brain.way) != 0 {
					t.Fatalf("%s has found a way", enemy.GetID())
				}
			}
			if searches > 4 {
				t.Fatalf("open %v: %d searches in tick %d", isOpen, searches, i)
			}
			total += searches
		}
		// Some have room to go straight before it is their turn. Without a way they all go on asking
		if isOpen && len(last) < 10 {
			t.Errorf("only %d marauders have searched for the way there is", len(last))
		}
		if !isOpen && (len(last) != 15 || total < 15*5*3) {
			t.Errorf("%d searches by %d marauders in 5 s, want about 4 a second by each of 15", total, len(last))
		}
	}

	// AC2.6 of the hunter
	for _, hasPlaces := range []bool{false, true} {
		room, hero := surrounded(t, hasPlaces)
		last := make(map[*Actor]time.Time)
		total, found := 0, 0
		for i := range int(5 * time.Second / tick) {
			room.chase(hero, i)
			for _, event := range room.rules.AfterTick(room.objects).Events {
				room.apply(event)
			}
			searches := 0
			for j := range 15 {
				hunter := room.enemy(j)
				at := hunter.brain.searchedAt
				if at.Equal(last[hunter]) {
					continue
				}
				searches++
				if since := at.Sub(last[hunter]); !last[hunter].IsZero() && since < 250*time.Millisecond {
					t.Fatalf("places %v: %s searches again after %v", hasPlaces, hunter.GetID(), since)
				}
				last[hunter] = at
				if hunter.brain.hasPost {
					found++
				}
			}
			if searches > 4 {
				t.Fatalf("places %v: %d searches in tick %d", hasPlaces, searches, i)
			}
			total += searches
		}
		if len(last) != 15 || (hasPlaces && found < 15) || (!hasPlaces && (found != 0 || total < 15*5*3)) {
			t.Errorf("places %v: %d searches by %d hunters find %d firing places", hasPlaces, total, len(last), found)
		}
	}

	room := newTestRoom(t, engine.Options{}, with(with(with(empty(40, 40), 20, 20, 'E'), 5, 5, 'A'), 25, 20, '@')...)
	room.join("ann")
	if room.run(time.Second); room.rules.paths != nil || room.rules.raiders != nil {
		t.Error("a room without a script-only enemy has prepared its paths")
	}
}

// An enemy that asks for a firing place and then for a way in the same tick gets one search, the first.
func TestPath_AsksTwice_SearchesOnce(t *testing.T) {
	t.Parallel()
	room, hunter, hero := hunted(t, empty(60, 50), place{600, 500}, place{690, 500}, "")
	hunter.brain.pursue(hero)
	hunter.brain.searchedAt = time.Time{}
	room.rules.askFor(wish{by: hunter, forPost: true})
	room.rules.askFor(wish{by: hunter, to: place{hero.x, hero.y}})
	if wishes := room.rules.paths.wishes; len(wishes) != 1 || wishes[0].by != hunter || !wishes[0].forPost {
		t.Errorf("it has the wishes %+v, want only that for a firing place", wishes)
	}
}

// With more marauders than there are searches for, everyone still gets a turn.
func TestPath_ManyAsk_LongestWaitFirst(t *testing.T) {
	t.Parallel()
	room, _ := besieged(t, false)
	enemies := make([]*Actor, 15)
	for i := range enemies {
		enemies[i] = room.enemy(i)
	}
	// Everyone asks in every tick
	for i := range 8 {
		for _, enemy := range enemies {
			room.rules.paths.wishes = append(room.rules.paths.wishes, wish{by: enemy, to: place{100, 100}})
		}
		room.clock.Advance(tick)
		room.rules.searchWays()
		if served := len(slices.DeleteFunc(slices.Clone(enemies), func(a *Actor) bool { return a.brain.searchedAt.IsZero() })); served != min(15, 4*(i+1)) {
			t.Fatalf("after tick %d %d of 15 have had a turn", i, served)
		}
	}
}

// benchmarkSiege plays 2 s with 15 marauders that all need a way, which there is or is not (AC2.6). Every run
// plays the same game, so a tick has the same work in each: slowest-tick is the longest of the ticks by their
// median over the runs, and slowest-of-all the longest single one, which has what else the machine did in it.
func benchmarkSiege(b *testing.B, isOpen bool) {
	const ticks = int(2 * time.Second / tick)
	took := make([][]time.Duration, ticks)
	room, hero := besieged(b, isOpen)
	x, y := hero.x, hero.y
	for b.Loop() {
		room.rules.Reset()
		room.put(hero, x, y)
		hero.health = 1 << 30
		for i := range ticks {
			room.clock.Advance(tick)
			began := time.Now()
			room.rules.AfterTick(room.objects)
			took[i] = append(took[i], time.Since(began))
		}
	}
	reportSlowest(b, took)
}

// reportSlowest reports the slowest tick, given how long each took in every run.
func reportSlowest(b *testing.B, took [][]time.Duration) {
	median, longest := time.Duration(0), time.Duration(0)
	for _, times := range took {
		slices.Sort(times)
		median, longest = max(median, times[len(times)/2]), max(longest, times[len(times)-1])
	}
	b.ReportMetric(float64(median.Microseconds())/1000, "ms/slowest-tick")
	b.ReportMetric(float64(longest.Microseconds())/1000, "ms/slowest-of-all")
}
