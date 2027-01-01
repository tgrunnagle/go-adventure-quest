package quest

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// wardenField returns a room with the Warden at (600, 400) on open ground, which is all its hall, and heroes that a blow
// does not kill, far from it.
func wardenField(t *testing.T, heroes ...string) (*testRoom, *Actor, []*Actor) {
	t.Helper()
	room := newTestRoom(t, engine.Options{}, with(with(empty(60, 40), 2, 2, '@'), 30, 20, 'K')...)
	warden := room.enemy(0)
	room.settle(warden, 600, 400)
	var joined []*Actor
	for _, id := range heroes {
		hero := room.join(id)
		hero.health = 1 << 30
		joined = append(joined, hero)
	}
	return room, warden, joined
}

// cryptWarden returns a room on the Crypt and its Warden.
func cryptWarden(t *testing.T, options engine.Options) (*testRoom, *Actor) {
	t.Helper()
	gameMap, err := maps.Load(MapCrypt)
	if err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, options, gameMap)
	i := slices.IndexFunc(room.rules.actors, func(a *Actor) bool { return a.kind == Warden })
	if i < 0 {
		t.Fatal("the Crypt has no Warden")
	}
	return room, room.rules.actors[i]
}

// AC1.2: which attack the Warden begins at a hero that stands so far from it, and when: 1200 ms after it became engaged,
// and after each attack, or 500 ms at half its health or less. It never does the same attack a fourth time if it could
// do the other one. no e2e because it needs exact ticks.
func TestWarden_Attacks(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond

	t.Run("by the distance", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			distance float64
			want     Mechanic // or "" if it walks nearer first
		}{{20, MechanicSweep}, {72, MechanicSweep}, {73, ""}, {119, ""}, {120, MechanicCharge}, {270, MechanicCharge}, {271, ""}, {500, ""}} {
			room, warden, heroes := wardenField(t, "ann")
			warden.attackFrom = time.Time{}
			room.put(heroes[0], 600+tt.distance, 400)
			warden.brain.target, warden.brain.wasEngaged = heroes[0], true // So that no pause begins
			room.run(tick)
			state, _ := warden.GetStateValue(StateAttack)
			if state != string(tt.want) || (warden.swing() == SwingWindup) != (tt.want != "") || (warden.dx > 0) != (tt.want == "") {
				t.Errorf("at a hero %v px away it is in %q of %q and walks at %v, want a wind-up of %q or to come nearer", tt.distance, warden.swing(), state, warden.dx, tt.want)
			}
		}
	})

	t.Run("no charge without a free way", func(t *testing.T) {
		t.Parallel()
		// The wall leaves the middle of the way free for a hero to be seen past, but not for the Warden
		rows := with(with(empty(60, 40), 2, 2, '@'), 30, 20, 'K')
		rows = with(rows, 35, 18, 'B')
		room := newTestRoom(t, engine.Options{}, rows...)
		warden, hero := room.enemy(0), room.join("ann")
		room.settle(warden, 600, 400)
		room.put(hero, 800, 400)
		warden.brain.target, warden.brain.wasEngaged = hero, true
		if room.rules.solids.Blocks(600, 400, 800, 400) {
			t.Fatal("the wall hides the hero")
		}
		if room.run(tick); warden.swing() != "" {
			t.Errorf("it begins a %s past the wall", warden.attack().Mechanic)
		}
	})

	// spans lets time pass until the Warden has been in so many parts of its attacks, "" for none, and returns how long it
	// was in each. Whenever it is in none, place says where everybody stands.
	type span struct {
		part string
		took time.Duration
	}
	spans := func(room *testRoom, warden *Actor, n int, place func()) ([]span, []*game_objects.GameEvent) {
		all := []span{{warden.swing(), 0}}
		var events []*game_objects.GameEvent
		for range 5000 {
			if warden.swing() == "" {
				place()
			}
			events = append(events, room.run(tick)...)
			if last := &all[len(all)-1]; last.part == warden.swing() {
				last.took += tick
			} else if all = append(all, span{warden.swing(), tick}); len(all) > n {
				return all[:n], events
			}
		}
		t.Fatalf("it has only been in %v", all)
		return nil, nil
	}

	t.Run("numbers and pauses", func(t *testing.T) {
		t.Parallel()
		sweep := []span{{SwingWindup, 600 * ms}, {SwingRecovery, 700 * ms}}
		// The blow of a charge falls in each tick of it, and its recovery begins in the one after the last
		charge := []span{{SwingWindup, 900 * ms}, {SwingStrike, 600 * ms}, {SwingRecovery, 1300 * ms}}
		for _, tt := range []struct {
			mechanic Mechanic
			distance float64
			health   int
			attack   []span
			pause    time.Duration
			damage   int
		}{
			{MechanicSweep, 60, 1000, sweep, 1200 * ms, 30},
			{MechanicSweep, 60, 501, sweep, 1200 * ms, 30},
			{MechanicSweep, 60, 500, sweep, 500 * ms, 30},
			{MechanicCharge, 200, 1000, charge, 1200 * ms, 40},
			{MechanicCharge, 200, 500, charge, 500 * ms, 40},
		} {
			room, warden, heroes := wardenField(t, "ann")
			hero := heroes[0]
			warden.health = tt.health
			before := hero.health
			got, events := spans(room, warden, 2*(1+len(tt.attack)), func() {
				room.put(warden, 600, 400)
				room.put(hero, 600+tt.distance, 400)
			})
			var want []span
			for range 2 {
				want = append(append(want, span{"", tt.pause}), tt.attack...)
			}
			if !slices.Equal(got, want) {
				t.Errorf("at health %d a hero %v px away meets %v, want %v", tt.health, tt.distance, got, want)
			}
			if hits := hitsBy(events, warden); len(hits) != 2 || before-hero.health != 2*tt.damage {
				t.Errorf("two times a %s: %d hits take %d health, want 2 of %d", tt.mechanic, len(hits), before-hero.health, tt.damage)
			}
		}
	})

	t.Run("changes after three", func(t *testing.T) {
		t.Parallel()
		const s, c = MechanicSweep, MechanicCharge
		for _, tt := range []struct {
			name      string
			distances []float64
			want      []Mechanic
		}{
			{"both possible, the nearer in reach", []float64{60, -200}, []Mechanic{s, s, s, c, s, s, s, c}},
			{"both possible, whoever came first", []float64{-200, 60}, []Mechanic{s, s, s, c, s, s, s, c}},
			{"only a sweep", []float64{60}, []Mechanic{s, s, s, s, s}},
			{"only a charge", []float64{200, -210}, []Mechanic{c, c, c, c, c}},
		} {
			room, warden, heroes := wardenField(t, []string{"ann", "ben"}[:len(tt.distances)]...)
			var got []Mechanic
			for range 5000 {
				if warden.swing() == "" {
					room.put(warden, 600, 400)
					for i, distance := range tt.distances {
						room.put(heroes[i], 600+distance, 400)
					}
				}
				before := warden.swing()
				if room.run(tick); before == "" && warden.swing() == SwingWindup {
					got = append(got, warden.attack().Mechanic)
				}
				if len(got) == len(tt.want) {
					break
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s: it does %v, want %v", tt.name, got, tt.want)
			}
		}
	})

	t.Run("a parry", func(t *testing.T) {
		t.Parallel()
		room, warden, heroes := wardenField(t, "ann")
		hero := heroes[0]
		room.put(hero, 660, 400)
		hero.aim, hero.dir = math.Pi, math.Pi
		room.untilSwing(warden, SwingWindup)
		room.run(500 * ms)
		room.pressGuardAnew(hero)
		if hows := met(room.run(120*ms), warden, hero); !slices.Equal(hows, []string{DefenceParry}) {
			t.Fatalf("the sweep is met by %v, want a parry", hows)
		}
		actIs(t, "after the parry", warden, ActStagger)
		if state, _ := warden.GetStateValue(StateAttack); state != "" {
			t.Errorf("a staggered Warden is in a %v", state)
		}
		staggered := time.Duration(0)
		for warden.act() == ActStagger {
			room.run(tick)
			staggered += tick
		}
		if staggered < 1480*ms || staggered > 1500*ms {
			t.Errorf("it is staggered for about %v, want 1.5 s", staggered)
		}
	})
}

// The hall of the Crypt in pixels, and the way into it, which is at the right of its upper edge.
const (
	hallLeft, hallTop, hallRight, hallBottom = 20.0, 940.0, 1100.0, 1780.0
	hallDoorX                                = 940.0
)

// checkInHall fails the test unless all of the Warden is in its hall.
func checkInHall(t *testing.T, warden *Actor) {
	t.Helper()
	const radius = 26 - 1e-6
	if warden.x-radius < hallLeft || warden.x+radius > hallRight || warden.y-radius < hallTop || warden.y+radius > hallBottom {
		t.Fatalf("the Warden is at (%v, %v), not all in its hall", warden.x, warden.y)
	}
}

// Bash staggers the Warden as any other enemy, in the wind-up of either attack and on its charge, and it then fights on.
func TestWarden_Bashed(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		mechanic Mechanic
		part     string
	}{
		"in a sweep":           {MechanicSweep, SwingWindup},
		"as it bends down":     {MechanicCharge, SwingWindup},
		"while it is charging": {MechanicCharge, SwingStrike},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room, warden, heroes := wardenField(t, "ann")
			hero := heroes[0]
			room.put(hero, 550, 400)
			room.look(hero, 0)
			room.master(hero, Sword)
			for i := range warden.kind.Boss.Attacks {
				if attack := &warden.kind.Boss.Attacks[i]; attack.Mechanic == tt.mechanic {
					warden.choose(attack)
				}
			}
			warden.begin(*warden.attack())
			warden.doing = tt.part
			bash := hero.use(levels.skill("bash"), hero.weapon()).attack
			room.rules.land(hero, warden, &bash, hero.x, hero.y)
			if warden.health != Warden.MaxHealth-bash.Damage {
				t.Fatalf("Bash leaves %d health", warden.health)
			}
			x, y := warden.x, warden.y
			for range int(600*ms/tick) - 1 {
				room.run(tick)
				actIs(t, "after Bash", warden, ActStagger)
				if state, _ := warden.GetStateValue(StateAttack); state != "" || warden.x != x || warden.y != y {
					t.Fatalf("in the stagger the Warden is in %q at (%v, %v)", state, warden.x, warden.y)
				}
			}
			if room.run(tick); warden.act() != "" {
				t.Error("the stagger lasts for more than 600 ms")
			}
			room.untilSwing(warden, SwingWindup)
		})
	}
}

// AC1.3: the Warden stays in its hall, also in a charge, and has no target once nobody alive is there. For 5 s it stays as
// it is, and then it is at its place with full health. no e2e because it needs exact times.
func TestWarden_StaysInItsHall(t *testing.T) {
	t.Parallel()
	isEngaged := func(warden *Actor) bool { state, _ := warden.GetStateValue(StateEngaged); return state == true }
	// fighting returns a room in which the Warden has lost health and gone after a hero, who is in the hall by now
	fighting := func(t *testing.T) (*testRoom, *Actor, *Actor) {
		room, warden := cryptWarden(t, engine.Options{})
		hero := room.join("ann")
		hero.health = 1 << 30
		if room.run(tick); isEngaged(warden) {
			t.Fatal("it has a target before anybody is in its hall")
		}
		room.put(hero, hallDoorX, hallTop+10)
		for range 250 {
			room.run(tick)
			checkInHall(t, warden)
		}
		if !isEngaged(warden) || warden.distanceTo(warden.brain.homeX, warden.brain.homeY) < 100 {
			t.Fatalf("it is at (%v, %v) after 5 s, and after nobody", warden.x, warden.y)
		}
		warden.health = 700
		return room, warden, hero
	}
	isAtHome := func(warden *Actor) bool {
		return warden.x == 550 && warden.y == 1370 && warden.health == 1000
	}

	t.Run("follows nobody out", func(t *testing.T) {
		t.Parallel()
		room, warden, hero := fighting(t)
		// Just outside, where a sweep and a charge would find it
		attacks := map[string]bool{}
		for i := range 1000 {
			y := hallTop + 10
			if i%200 >= 100 {
				y = hallTop - 10
			}
			room.put(hero, hallDoorX, y)
			room.run(tick)
			checkInHall(t, warden)
			if isEngaged(warden) != (y > hallTop) {
				t.Fatalf("with the hero at %v it has a target: %v", y, isEngaged(warden))
			}
			if state, _ := warden.GetStateValue(StateAttack); state != "" {
				attacks[state.(string)] = true
			}
		}
		if len(attacks) == 0 {
			t.Error("it never attacks at the door")
		}
	})

	t.Run("a charge ends at the edge", func(t *testing.T) {
		t.Parallel()
		room, warden, hero := fighting(t)
		room.put(warden, hallDoorX, hallTop+200)
		room.put(hero, hallDoorX, hallTop+20)
		warden.stop()
		warden.attackFrom = time.Time{}
		room.run(tick)
		if state, _ := warden.GetStateValue(StateAttack); state != string(MechanicCharge) {
			t.Fatalf("it is in a %v, want a charge", state)
		}
		for warden.swing() != SwingRecovery {
			room.run(tick)
			checkInHall(t, warden)
		}
		if warden.y != hallTop+26 {
			t.Errorf("the charge ends at %v, want it at the edge of the hall", warden.y)
		}
	})

	for _, tt := range []struct {
		name  string
		leave func(room *testRoom, hero *Actor)
	}{
		{"left", func(room *testRoom, hero *Actor) { room.put(hero, hallDoorX, hallTop-60) }},
		{"dead", func(_ *testRoom, hero *Actor) { hero.kind.Respawn = time.Hour; hero.die() }},
		{"gone", func(room *testRoom, hero *Actor) { room.rules.PlayerLeft(hero.GetID()) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, warden, hero := fighting(t)
			tt.leave(room, hero)
			room.run(5*time.Second - tick)
			if isEngaged(warden) || warden.health != 700 || isAtHome(warden) {
				t.Fatalf("shortly before 5 s it is at (%v, %v) with health %d", warden.x, warden.y, warden.health)
			}
			if room.run(2 * tick); !isAtHome(warden) {
				t.Errorf("after 5 s it is at (%v, %v) with health %d, want at (550, 1370) with 1000", warden.x, warden.y, warden.health)
			}
			// Nor does what comes from outside wear it down
			warden.health = 300
			if room.run(tick); !isAtHome(warden) {
				t.Errorf("hurt in its empty hall it has health %d in the next tick, want 1000", warden.health)
			}
		})
	}

	t.Run("back after 4 s", func(t *testing.T) {
		t.Parallel()
		room, warden, hero := fighting(t)
		room.put(hero, hallDoorX, hallTop-60)
		room.run(2 * time.Second) // It ends what it was doing
		x, y := warden.x, warden.y
		room.run(2 * time.Second)
		room.put(hero, hallDoorX, hallTop+10)
		if room.run(tick); warden.health != 700 || !isEngaged(warden) || math.Hypot(warden.x-x, warden.y-y) > 2 {
			t.Errorf("after 4 s it is at (%v, %v) with health %d, want at (%v, %v) with 700", warden.x, warden.y, warden.health, x, y)
		}
		// And the 5 s begin anew
		room.put(hero, hallDoorX, hallTop-60)
		if room.run(4900 * time.Millisecond); warden.health != 700 {
			t.Errorf("4.9 s after the hero has left again it has health %d, want 700", warden.health)
		}
	})

	t.Run("struck from outside", func(t *testing.T) {
		t.Parallel()
		room, warden := cryptWarden(t, engine.Options{})
		hero := room.join("ann")
		room.put(hero, hallDoorX, hallTop-60)
		room.apply(room.rules.loose(hero, &Bow.Primary)[0])
		bolt := room.bolts()[0]
		bolt.x, bolt.y, bolt.leftPx = warden.x, warden.y+40, 100
		bolt.dx, bolt.dy = 0, -420
		if events := room.run(5 * tick); len(hitsBy(events, hero)) != 1 || isEngaged(warden) || warden.x != 550 || warden.y != 1370 {
			t.Errorf("struck %d times it is at (%v, %v) and has a target: %v", len(hitsBy(events, hero)), warden.x, warden.y, isEngaged(warden))
		}
	})
}

// The Warden gets to a hero at any wall of its hall, in a corner and in the door, from wherever it stands. no e2e because
// it needs many places. Without the other enemies, as it must not slow down the throughput test that runs beside it.
func TestWarden_ReachesAllOfItsHall(t *testing.T) {
	t.Parallel()
	const radius = 14 // Of a hero
	heroes := []place{{34, 1766}, {hallDoorX - 26, hallTop + 1}, {hallDoorX, hallTop + 1}, {hallDoorX + 26, hallTop + 1}}
	for x := hallLeft + radius; x <= hallRight-radius; x += 351 {
		heroes = append(heroes, place{x, hallTop + radius}, place{x, hallBottom - radius})
	}
	for y := hallTop + radius; y <= hallBottom-radius; y += 406 {
		heroes = append(heroes, place{hallLeft + radius, y}, place{hallRight - radius, y})
	}
	for _, from := range []place{{340, 1754}, {1074, 966}, {46, 1400}} {
		room, warden := cryptWarden(t, engine.Options{})
		room.rules.actors = []*Actor{warden}
		hero := room.join("ann")
		hero.health = 1 << 30
		for _, at := range heroes {
			room.rules.restore(warden)
			room.put(warden, from.x, from.y)
			room.put(hero, at.x, at.y)
			// The longest way takes it 16 s
			for i := 0; warden.swing() == ""; i++ {
				if i == 1000 {
					t.Errorf("from %v it does not get to a hero at %v, but to (%v, %v)", from, at, warden.x, warden.y)
					break
				}
				room.run(tick)
				checkInHall(t, warden)
			}
		}
	}
}

// A player in the hall gets the state of the Warden wherever that is, and one outside only what its screen shows.
func TestWarden_StateInAllOfItsHall(t *testing.T) {
	t.Parallel()
	room, _ := cryptWarden(t, engine.Options{})
	hero := room.join("ann")
	for _, at := range []place{{30, 950}, {1090, 1770}, {hallDoorX, 945}} {
		room.put(hero, at.x, at.y)
		area := room.rules.ViewArea("ann")
		for _, corner := range []place{{hallLeft, hallTop}, {hallRight, hallTop}, {hallLeft, hallBottom}, {hallRight, hallBottom}} {
			if !area.Contains(corner.x, corner.y) {
				t.Errorf("a hero at %v is not sent what is at %v", at, corner)
			}
		}
		if !area.Contains(at.x-700, at.y-700) || !area.Contains(at.x+700, at.y+700) {
			t.Errorf("a hero at %v is sent %+v, which its screen shows more than", at, *area)
		}
	}
	room.put(hero, hallDoorX, hallTop-10)
	if area := room.rules.ViewArea("ann"); area.Contains(hallLeft, hallBottom) || area.Bottom > hallTop+710 {
		t.Errorf("a hero outside the hall is sent %+v", *area)
	}
}

// AC1.5: no input moves the Warden, which is no object that an input can name, nor makes it attack. no e2e because no page
// can send one.
func TestControl_Warden(t *testing.T) {
	t.Parallel()
	room, warden, _ := wardenField(t)
	if room.rules.Controls(warden) {
		t.Error("the rules let inputs control the Warden")
	}
	for _, action := range []types.Action{
		{Type: "key", Key: "D", IsDown: true}, {Type: "direction", Direction: 1}, {Type: "key", Key: "SPACE", IsDown: true},
		{Type: "click", X: 700, Y: 400, IsDown: true},
	} {
		event, err := room.rules.ParseAction(warden.GetID(), action)
		if err != nil {
			t.Fatalf("%+v: %v", action, err)
		}
		dir := warden.dir
		warden.Handle(event, room.objects)
		room.run(100 * time.Millisecond)
		if warden.x != 600 || warden.y != 400 || warden.dir != dir || warden.swing() != "" || warden.act() != "" || warden.brain.controlled {
			t.Errorf("%+v moves the Warden: it is at (%v, %v), looks to %v and does %q", action, warden.x, warden.y, warden.dir, warden.doing)
		}
	}
}

// killBy lets the Warden die in the next tick, by a hero.
func (r *testRoom) killBy(hero, warden *Actor) []*game_objects.GameEvent {
	r.t.Helper()
	r.rules.harm(hero, warden, warden.health, hero.x, hero.y)
	events := r.run(tick)
	if !warden.dead {
		r.t.Fatal("the Warden lives on")
	}
	return events
}

// AC2.3: every document of the world has a greatsword if and only if it says that the Warden has left it: at its death, in
// any hand, on any ground, and after the world has slept, when the Warden dies again. no e2e because it reads each
// document.
func TestSave_BossAndItsItem(t *testing.T) {
	t.Parallel()
	world := engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{}}
	room, warden := cryptWarden(t, engine.Options{})
	ann, ben := room.join("ann"), room.join("ben")
	// check reads the world as the server saves it after a tick
	check := func(what string, want int) {
		t.Helper()
		changes := room.save()
		if changes.Zone != nil {
			world.Zones[MapCrypt] = changes.Zone
		}
		world.Heroes = room.saved
		document, err := json.Marshal(world)
		if err != nil {
			t.Fatal(err)
		}
		marks, swords := strings.Count(string(document), `"bossesLeft":["warden"]`), strings.Count(string(document), `"kind":"greatsword"`)
		if marks != want || swords != want {
			t.Errorf("%s: the document has %d marks and %d greatswords, want %d of both:\n%s", what, marks, swords, want, document)
		}
		if err := (Quest{}).CheckWorld(maps, &world); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	sword := func() *Item {
		t.Helper()
		var found *Item
		for _, item := range room.rules.items {
			if item.weapon == Greatsword {
				if found != nil {
					t.Fatal("the room has two greatswords")
				}
				found = item
			}
		}
		return found
	}

	room.run(tick)
	room.rules.zoneChanged = true
	check("before the fight", 0)
	room.put(ann, 500, 1370)
	room.put(ben, 500, 1300)
	room.rules.harm(ben, warden, 999, ben.x, ben.y)
	room.run(tick)
	check("shortly before its death", 0)
	x, y := warden.x, warden.y
	room.killBy(ann, warden)
	check("at its death", 1)
	if item := sword(); item == nil || item.x != x || item.y != y || item.holder != nil {
		t.Fatalf("the greatsword is %+v, want it where the Warden died, at (%v, %v)", item, x, y)
	}
	if !slices.ContainsFunc(room.objects, func(object game_objects.GameObject) bool { return object == sword() }) {
		t.Error("the room does not have the greatsword")
	}
	xp := ann.xp
	if xp != 500 || ben.xp != 500 {
		t.Errorf("ann has %d experience and ben %d, want 500 each", ann.xp, ben.xp)
	}

	id := sword().GetID()
	room.put(ann, x+10, y)
	room.act(ann, types.Action{Type: "pickup"})
	room.run(tick)
	check("picked up", 1)
	room.act(ann, types.Action{Type: "equip", Target: id})
	room.run(tick)
	if check("in hand", 1); ann.weapon() != Greatsword || ann.numbers().damage != 50 {
		t.Errorf("ann strikes with a %s", ann.weapon().ID)
	}
	room.act(ann, types.Action{Type: "drop", Target: id})
	room.run(tick)
	check("dropped", 1)
	room.act(ann, types.Action{Type: "pickup"})
	room.run(tick)
	room.rules.PlayerLeft("ann")
	check("with a hero that has left", 1)

	// The world sleeps and wakes
	slept := world
	saved := room.saved
	room, warden = cryptWarden(t, engine.Options{})
	if err := room.rules.Load(slept.Zones[MapCrypt]); err != nil {
		t.Fatal(err)
	}
	room.saved = saved
	ann = room.join("ann")
	if warden.dead || warden.health != 1000 || sword() == nil || sword().holder != ann {
		t.Fatalf("after the sleep the Warden has health %d, and the greatsword is %+v", warden.health, sword())
	}
	check("after the sleep", 1)
	room.killBy(ann, warden)
	room.rules.zoneChanged = true
	check("at its second death", 1)
	if ann.xp != xp {
		t.Errorf("the second death gives %d experience, want none", ann.xp-xp)
	}
	if ann.stats.kills != 1 {
		t.Errorf("ann has %d kills, want 1", ann.stats.kills)
	}
}

// AC2.4: a dead Warden stays dead as long as the rooms of its world run, whether somebody is in the Crypt or not: longer than
// other enemies. no e2e because of its length.
func TestWarden_StaysDeadWhileAwake(t *testing.T) {
	t.Parallel()
	room, warden := cryptWarden(t, engine.Options{})
	hero := room.join("ann")
	hero.health = 1 << 30
	other := room.enemy(0)
	room.killBy(hero, warden)
	room.rules.harm(hero, other, other.health, hero.x, hero.y)
	room.run(tick)
	for i, away := range []bool{false, true} {
		if away {
			room.rules.PlayerLeft("ann")
		}
		room.run(50 * time.Second)
		if state, _ := warden.GetStateValue("dead"); state != true || !warden.dead {
			t.Fatalf("after %d s the Warden is back", 50*(i+1))
		}
		if other.dead {
			t.Fatalf("%s is still dead after 50 s", other.GetID())
		}
	}
}

// A training room brings the Warden back like any enemy, without another greatsword. Its reset takes that away, also from
// a hero, and the next death leaves it again.
func TestReset_Warden(t *testing.T) {
	t.Parallel()
	room, warden := cryptWarden(t, engine.Options{Training: true})
	hero := room.join("ann")
	hero.health = 1 << 30
	swords := func() int {
		n := 0
		for _, object := range room.objects {
			if item, ok := object.(*Item); ok && item.weapon == Greatsword {
				n++
			}
		}
		return n
	}
	for range 2 {
		room.put(hero, 540, 1370)
		room.killBy(hero, warden)
		if swords() != 1 {
			t.Fatalf("%d greatswords after the death, want 1", swords())
		}
		room.act(hero, types.Action{Type: "pickup"})
		room.run(45 * time.Second)
		if warden.dead || warden.health != 1000 {
			t.Fatalf("after 45 s it is dead: %v, with health %d", warden.dead, warden.health)
		}
		if room.killBy(hero, warden); swords() != 1 {
			t.Fatalf("%d greatswords after the second death, want 1", swords())
		}
		if hero.heldBy(room) != 1 {
			t.Fatal("the hero does not hold the greatsword")
		}
		room.rules.Reset()
		if warden.dead || warden.health != 1000 || swords() != 0 || hero.heldBy(room) != 0 {
			t.Errorf("after the reset the Warden has health %d and there are %d greatswords, want 1000 and none", warden.health, swords())
		}
		hero.health = 1 << 30
	}
}

// heldBy returns how many items the hero holds.
func (a *Actor) heldBy(room *testRoom) int {
	n := 0
	for _, item := range room.rules.items {
		if item.holder == a {
			n++
		}
	}
	return n
}
