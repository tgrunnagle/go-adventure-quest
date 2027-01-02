package quest

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
)

func cryptRoom(t testing.TB) *testRoom {
	t.Helper()
	gameMap, err := maps.Load(MapCrypt)
	if err != nil {
		t.Fatal(err)
	}
	return roomOn(t, engine.Options{}, gameMap)
}

// sees tells whether an enemy sees a hero at a place, whichever way it looks.
func (r *testRoom) sees(a *Actor, at place) bool {
	return a.distanceTo(at.x, at.y) <= SightPx && !r.rules.solids.Blocks(a.x, a.y, at.x, at.y)
}

func anywhere(place) bool { return true }

// checkCrypt fails the test if the room is not as the Crypt has to be. Its first actors are its enemies.
func checkCrypt(t *testing.T, room *testRoom, enemies int) {
	t.Helper()
	sizeX, sizeY := room.gameMap.GetSize()
	screenX, screenY := room.gameMap.GetCanvasSize()
	if sizeX < 120*20 || sizeY < 90*20 || screenX != 800 || screenY != 600 {
		t.Errorf("the map has %dx%d px on a screen of %dx%d, want at least 2400x1800 on one of 800x600", sizeX, sizeY, screenX, screenY)
	}
	scriptOnly := 0
	for _, a := range room.rules.actors[:enemies] {
		if a.kind.ScriptOnly {
			scriptOnly++
		}
	}
	if enemies < 15 || enemies > 20 || scriptOnly < 5 {
		t.Errorf("%d enemies, %d of them marauders or hunters, want 15 to 20 with at least 5", enemies, scriptOnly)
	}
	if len(room.rules.checkpoints) != 2 || len(room.rules.gates) != 2 {
		t.Fatalf("%d fires and %d gates, want 2 and 2", len(room.rules.checkpoints), len(room.rules.gates))
	}
	// The first gate has a lever, and the second one the Warden
	if on := room.rules.gates[1]; on.GetID() != "gate-crypt-way-on" || on.boss != Warden.ID || on.lever != nil || on.isOpen {
		t.Errorf("the second gate is %+v, want the closed one of the Warden", on)
	}
	// Saved worlds have these IDs, which are those of the cells
	for _, id := range []string{"item-crypt-5-39", "item-crypt-69-85", "checkpoint-crypt-46-23", "checkpoint-crypt-42-40"} {
		if !slices.ContainsFunc(room.objects, func(object game_objects.GameObject) bool { return object.GetID() == id }) {
			t.Errorf("the Crypt has no %s any more", id)
		}
	}
	start := room.gameMap.GetRespawnLocations()[0]
	ways := waysFrom(room, place{start.X, start.Y}, anywhere)
	fires := []place{}
	for _, fire := range room.rules.checkpoints {
		fires = append(fires, place{fire.x, fire.y})
	}
	slices.SortFunc(fires, func(a, b place) int { return ways[a] - ways[b] })
	entrance, deep, gate := fires[0], fires[1], room.rules.gates[0]
	if ways[entrance]*10 > 200 {
		t.Errorf("the first fire is %d px from the start, want it at the entrance", ways[entrance]*10)
	}
	for _, at := range append([]place{{start.X, start.Y}}, fires...) {
		if ways[at] == 0 && at != (place{start.X, start.Y}) {
			t.Errorf("no hero can walk to (%v, %v) with the gate closed", at.x, at.y)
		}
		for _, a := range room.rules.actors[:enemies] {
			if room.sees(a, at) {
				t.Errorf("%s sees (%v, %v)", a.GetID(), at.x, at.y)
			}
		}
	}
	lever := place{gate.lever.X, gate.lever.Y}
	if ways[lever] == 0 {
		t.Error("no hero can walk to the lever with the gate closed")
	}
	checkCryptWays(t, room, room.rules.actors[:enemies], entrance, deep)
	checkBossHall(t, room, room.rules.actors[:enemies], entrance, deep, 50, 40)
}

// checkCryptWays fails the test if the way between the fires, or that to an item, is not as it has to be.
func checkCryptWays(t *testing.T, room *testRoom, enemies []*Actor, entrance, deep place) {
	t.Helper()
	// An enemy is on the way if whoever wants to pass it unseen does not get to the deep fire
	passed := 0
	for _, a := range enemies {
		if !walkableFrom(room, entrance, func(at place) bool { return !room.sees(a, at) })[deep] {
			passed++
		}
	}
	if passed < 6 {
		t.Errorf("the way to the deep fire passes %d enemies, want at least 6", passed)
	}
	closed := waysFrom(room, entrance, anywhere)
	room.rules.setGates(func(*Gate) bool { return true })
	opened := waysFrom(room, entrance, anywhere)
	room.rules.setGates(func(*Gate) bool { return false })
	if opened[deep] == 0 || opened[deep]*3 > closed[deep] {
		t.Errorf("the way to the deep fire is %d px through the gate and %d px without it, want at most a third", opened[deep]*10, closed[deep]*10)
	}

	// The first hall is what the way comes to first: whoever does not get past its enemies gets to no item
	hall := map[string]bool{"enemy-crypt-69-23": true, "enemy-crypt-81-24": true}
	first := walkableFrom(room, entrance, func(at place) bool {
		return !slices.ContainsFunc(enemies, func(a *Actor) bool { return hall[a.GetID()] && room.sees(a, at) })
	})
	for _, item := range room.rules.items {
		if first[place{item.x, item.y}] {
			t.Errorf("%s is not beyond the first hall", item.GetID())
		}
	}
}

// checkBossHall fails the test unless the hall of the map is free ground of at least so many cells, further from the first
// fire than the deep one, with a boss in it, which no other enemy sees.
func checkBossHall(t *testing.T, room *testRoom, enemies []*Actor, entrance, deep place, columns, rows float64) {
	t.Helper()
	hall := room.gameMap.GetHall()
	if hall == nil || hall.Right-hall.Left < columns*20 || hall.Bottom-hall.Top < rows*20 {
		t.Fatalf("the hall is %v, want one of at least %vx%v cells", hall, columns, rows)
	}
	bosses := 0
	for _, a := range enemies {
		if a.kind.Boss == nil {
			continue
		}
		bosses++
		if x, y := room.rules.keepInHall(a, a.x, a.y); x != a.x || y != a.y {
			t.Errorf("%s at (%v, %v) is not in the hall", a.GetID(), a.x, a.y)
		}
	}
	if bosses != 1 {
		t.Errorf("%d bosses, want 1", bosses)
	}
	enemies = slices.DeleteFunc(slices.Clone(enemies), func(a *Actor) bool { return a.kind.Boss != nil })
	closed := waysFrom(room, entrance, anywhere)
	isOpen := func(x, y float64) bool {
		return !room.rules.solids.Overlaps(x, y, 1) && !slices.ContainsFunc(enemies, func(a *Actor) bool { return room.sees(a, place{x, y}) })
	}
	for y := hall.Top + 10; y < hall.Bottom; y += 20 {
		for x := hall.Left + 10; x < hall.Right; x += 20 {
			if !isOpen(x, y) {
				t.Fatalf("(%v, %v) in the hall is not free, or another enemy sees it", x, y)
			}
		}
	}
	middle := place{(hall.Left + hall.Right) / 2, (hall.Top + hall.Bottom) / 2}
	if closed[middle] <= closed[deep] {
		t.Errorf("the hall is %d px from the first fire, and the second one %d", closed[middle]*10, closed[deep]*10)
	}
}

// cryptWay is a way from the start of the Crypt to its lever, which test/e2e/quest.js has too (CRYPT_WAY, and CRYPT_LEVER
// for its end). A runner is at a place of it once it is within cryptWayPx on both axes, and in the browser it passes
// within cryptLeverPx of the end. The way goes along the axes, clear of the pillars: one that turns late must not end up
// behind a pillar.
var cryptWay = []place{
	{930, 500}, {1230, 500}, {1230, 640}, {1700, 640}, {1700, 500}, {1890, 500}, {1890, 990},
	{1700, 990}, {1700, 780}, {1100, 780}, {870, 730},
}

// Both are the withinPx of runToLever() in test/e2e/quest.js, on the way and at its end.
const (
	cryptWayPx   = 30.0
	cryptLeverPx = 20.0
)

// AC1.1: the browser test runs along the way to the lever, once. Here it is shown that a hero gets there alive, also one
// whose player sees where it is, and so turns, up to 400 ms late, as on a busy machine.
func TestCrypt_WayToTheLever(t *testing.T) {
	t.Parallel()
	end, wayBack := cryptWay[len(cryptWay)-1], cryptRoom(t).rules.gates[0]
	if furthest := math.Hypot(math.Abs(end.x-wayBack.lever.X)+cryptLeverPx, math.Abs(end.y-wayBack.lever.Y)+cryptLeverPx); furthest > LeverTouchPx {
		t.Errorf("who passes within %v px of the end can be %v px from the lever", cryptLeverPx, furthest)
	}
	for late := time.Duration(0); late <= 400*time.Millisecond; late += tick {
		room := cryptRoom(t)
		hero, gate, began := room.join("ann"), room.rules.gates[0], room.clock.Now()
		var was []place
		left := cryptWay
		for !gate.isOpen {
			was = append(was, place{hero.x, hero.y})
			seen := was[max(0, len(was)-1-int(late/tick))]
			for len(left) > 1 && math.Abs(left[0].x-seen.x) <= cryptWayPx && math.Abs(left[0].y-seen.y) <= cryptWayPx {
				left = left[1:]
			}
			room.key(hero, "A", left[0].x < seen.x-10)
			room.key(hero, "D", left[0].x > seen.x+10)
			room.key(hero, "W", left[0].y < seen.y-10)
			room.key(hero, "S", left[0].y > seen.y+10)
			room.run(tick)
			if hero.dead || room.clock.Now().Sub(began) > time.Minute {
				t.Errorf("%v late, on the way to %v the hero is at (%v, %v), dead: %v", late, left[0], hero.x, hero.y, hero.dead)
				break
			}
		}
	}
}

// AC2.4: benchmarkCrypt measures the slowest tick of the Crypt with all its enemies but the Warden, which keeps to its
// hall, after four heroes. The heroes run
// around in the south-east hall, and the enemies begin around them, with the pillars of the hall between some. It
// reports how many enemies had a target in the tick in which the fewest had one.
func benchmarkCrypt(b *testing.B) {
	const ticks = int(4 * time.Second / tick)
	took := make([][]time.Duration, ticks)
	room := cryptRoom(b)
	enemies := slices.DeleteFunc(slices.Clone(room.rules.actors), func(a *Actor) bool { return a.kind.Boss != nil })
	heroes := []*Actor{room.join("ann"), room.join("ben"), room.join("cat"), room.join("dan")}
	fewest := len(enemies)
	for b.Loop() {
		room.rules.Reset()
		for i := range ticks {
			for j, hero := range heroes {
				hero.health = 1 << 30
				angle := float64(i)/8 + float64(j)*math.Pi/2
				room.put(hero, 2170+30*math.Cos(angle), 1240+30*math.Sin(angle))
			}
			if i == 0 {
				for j, a := range enemies {
					angle := 2 * math.Pi * float64(j) / float64(len(enemies))
					x, y := room.rules.solids.Slide(2170+220*math.Cos(angle), 1240+220*math.Sin(angle), a.kind.RadiusPx, 0, 0)
					a.brain.homeX, a.brain.homeY = x, y
					room.put(a, x, y)
					a.brain.pursue(heroes[j%len(heroes)])
					a.brain.seenX, a.brain.seenY, a.brain.seenAt = 2170, 1240, room.clock.Now()
				}
			}
			room.clock.Advance(tick)
			began := time.Now()
			raised := room.rules.AfterTick(room.objects).Events
			took[i] = append(took[i], time.Since(began))
			for _, event := range raised {
				room.apply(event)
			}
			engaged := 0
			for _, a := range enemies {
				if a.brain.target != nil {
					engaged++
				}
			}
			fewest = min(fewest, engaged)
		}
	}
	reportSlowest(b, took)
	b.ReportMetric(float64(fewest), "enemies-after-heroes")
}

// AC1.5: a zone that was saved before there were gates opens with its items as they were and all gates closed. no e2e
// because it needs an older world.
func TestLoad_WithoutGates(t *testing.T) {
	t.Parallel()
	const items = `"items": [{"id": "item-crypt-5-39", "kind": "bow", "x": 1000, "y": 500}, {"id": "item-13-13", "kind": "longsword", "x": 1040, "y": 500}]`
	split := func(version int) json.RawMessage {
		world, err := Quest{}.SplitWorld(MapCrypt, fmt.Appendf(nil, `{"version": %d, %s}`, version, items))
		if err != nil {
			t.Fatal(err)
		}
		return world.Zones[MapCrypt]
	}
	for name, document := range map[string]json.RawMessage{
		"format 1": split(1), "format 2": split(2),
		"format 3": json.RawMessage(`{"version": 3, ` + items + `}`), "format 4": json.RawMessage(`{"version": 4, ` + items + `}`),
		"format 5": json.RawMessage(`{"version": 5, ` + items + `}`), "format 6": json.RawMessage(`{"version": 6, ` + items + `}`),
		"format 7": json.RawMessage(`{"version": 7, ` + items + `}`), "format 8": json.RawMessage(`{"version": 8, ` + items + `}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := &engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{MapCrypt: document}}
			if err := (Quest{}).CheckWorld(maps, state); err != nil {
				t.Fatal(err)
			}
			room := cryptRoom(t)
			if err := room.rules.Load(document); err != nil {
				t.Fatal(err)
			}
			for _, gate := range room.rules.gates {
				if gate.isOpen || !room.rules.solids.Overlaps(930, 670, 5) {
					t.Errorf("%s is open", gate.GetID())
				}
			}
			zone, err := room.rules.SaveZone()
			if err != nil {
				t.Fatal(err)
			}
			const want = `{"version":14,"items":[{"id":"item-crypt-5-39","kind":"bow","x":1000,"y":500},{"id":"item-13-13","kind":"longsword","x":1040,"y":500}]}`
			if string(zone) != want {
				t.Errorf("the zone is\n%s\nwant\n%s", zone, want)
			}
		})
	}
}

// An open gate is open in a room that loads what was saved, here by the version before there were bosses. An ID that the
// map does not have is left out.
func TestLoad_OpenGates(t *testing.T) {
	t.Parallel()
	const document = `{"version":8,"items":[],"openGates":["gate-crypt-gone","gate-crypt-way-back"]}`
	if err := (Quest{}).CheckWorld(maps, &engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{MapCrypt: json.RawMessage(document)}}); err != nil {
		t.Fatal(err)
	}
	room := cryptRoom(t)
	if err := room.rules.Load(json.RawMessage(document)); err != nil {
		t.Fatal(err)
	}
	if state, _ := room.rules.gates[0].GetStateValue(StateOpen); state != true || room.rules.solids.Overlaps(930, 670, 5) {
		t.Errorf("the state of the gate says %v, want it open", state)
	}
	zone, err := room.rules.SaveZone()
	if want := `{"version":14,"items":[],"openGates":["gate-crypt-way-back"]}`; err != nil || string(zone) != want {
		t.Errorf("the zone is\n%s, %v\nwant\n%s", zone, err, want)
	}
}
