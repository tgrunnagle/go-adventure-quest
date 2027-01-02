package quest

import (
	"math"
	"slices"
	"testing"

	"go-ws-server/pkg/engine"
)

func parishRoom(t testing.TB) *testRoom {
	t.Helper()
	gameMap, err := maps.Load(MapParish)
	if err != nil {
		t.Fatal(err)
	}
	return roomOn(t, engine.Options{}, gameMap)
}

// checkParish fails the test if the room is not as the Drowned Parish has to be. Its first actors are its enemies.
func checkParish(t *testing.T, room *testRoom, enemies int) {
	t.Helper()
	sizeX, sizeY := room.gameMap.GetSize()
	if screenX, screenY := room.gameMap.GetCanvasSize(); sizeX != 120*20 || sizeY != 90*20 || screenX != 800 || screenY != 600 {
		t.Errorf("the map has %dx%d px on a screen of %dx%d, want 2400x1800 on one of 800x600", sizeX, sizeY, screenX, screenY)
	}
	if theme := room.gameMap.GetTheme(); theme != "parish" {
		t.Errorf("the theme is %q, want parish", theme)
	}
	shieldbearers := 0
	for _, a := range room.rules.actors[:enemies] {
		if a.kind.ID == Shieldbearer.ID {
			shieldbearers++
		}
	}
	// The other maps have up to 2
	if enemies < 18 || enemies > 20 || shieldbearers < 4 {
		t.Errorf("%d enemies, %d of them shieldbearers, want 18 to 20 with at least 4", enemies, shieldbearers)
	}
	if len(room.rules.checkpoints) != 2 || len(room.rules.gates) != 0 {
		t.Fatalf("%d fires and %d gates, want 2 and none", len(room.rules.checkpoints), len(room.rules.gates))
	}

	start := room.gameMap.GetRespawnLocations()[0]
	from := place{start.X, start.Y}
	ways := waysFrom(room, from, anywhere)
	fires := []place{}
	for _, fire := range room.rules.checkpoints {
		fires = append(fires, place{fire.x, fire.y})
	}
	slices.SortFunc(fires, func(a, b place) int { return ways[a] - ways[b] })
	entrance, deep := fires[0], fires[1]
	if math.Hypot(entrance.x-from.x, entrance.y-from.y) > SightPx || room.rules.solids.Blocks(from.x, from.y, entrance.x, entrance.y) {
		t.Errorf("the fire at %v is not in sight of who arrives at %v", entrance, from)
	}
	for _, at := range append([]place{from}, fires...) {
		for _, a := range room.rules.actors[:enemies] {
			if room.sees(a, at) {
				t.Errorf("%s sees (%v, %v)", a.GetID(), at.x, at.y)
			}
		}
	}
	checkBossHall(t, room, room.rules.actors[:enemies], entrance, deep, 45, 30)

	// The way from the start to where it gets into the hall, which the second fire is close to
	hall := room.rules.hall()
	isInHall := func(at place) bool { return hall.Contains(at.x, at.y) }
	var door place
	for at, steps := range ways {
		if isInHall(at) && (door == place{} || steps < ways[door]) {
			door = at
		}
	}
	back := waysFrom(room, door, anywhere)
	if ways[door] == 0 || back[deep] == 0 || back[deep]*10 > 300 {
		t.Fatalf("the hall is %d px from the start, and %d px from the second fire, want at most 300", ways[door]*10, back[deep]*10)
	}
	// Whoever goes there has to cross a causeway on which there is no room to step aside
	if wide := walkableFrom(room, from, func(at place) bool { return !room.rules.solids.Overlaps(at.x, at.y, 40) }); wide[door] {
		t.Error("the way to the hall is never narrower than 80 px")
	}

	// detour is how much longer the way to the hall is past a place
	detour := func(at place) int { return (ways[at] + back[at] - ways[door]) * 10 }
	type thing struct {
		id string
		at place
	}
	var things []thing
	for _, item := range room.rules.items {
		things = append(things, thing{item.GetID(), place{item.x, item.y}})
		if off := detour(place{item.x, item.y}); off < 600 {
			t.Errorf("%s is %d px off the way, want at least 600", item.GetID(), off)
		}
	}
	for _, a := range room.rules.actors[:enemies] {
		things = append(things, thing{a.GetID(), place{a.x, a.y}})
	}
	var off []place // In each place off the way the first thing
	for _, a := range things {
		if detour(a.at) >= 600 && !slices.ContainsFunc(off, func(b place) bool { return math.Hypot(a.at.x-b.x, a.at.y-b.y) < 700 }) {
			off = append(off, a.at)
		}
	}
	if len(off) < 3 {
		t.Errorf("there is something at %v off the way, want it in at least 3 places", off)
	}
	checkDeadEnds(t, ways, func(at place) bool {
		return isInHall(at) || math.Hypot(at.x-entrance.x, at.y-entrance.y) < 400 || slices.ContainsFunc(things, func(a thing) bool {
			return math.Hypot(at.x-a.at.x, at.y-a.at.y) < 300
		})
	})
}

// checkDeadEnds fails the test if somewhere on the map the ways from the start end without anything there: at a place
// from which every step within 200 px leads back.
func checkDeadEnds(t *testing.T, ways map[place]int, hasSomething func(at place) bool) {
	t.Helper()
	ends := 0
	for at, steps := range ways {
		isEnd := true
		for dx := -200.0; dx <= 200 && isEnd; dx += 10 {
			for dy := -200.0; dy <= 200 && isEnd; dy += 10 {
				isEnd = ways[place{at.x + dx, at.y + dy}] <= steps
			}
		}
		if !isEnd {
			continue
		}
		ends++
		if !hasSomething(at) {
			t.Errorf("there is nothing at the dead end at %v", at)
		}
	}
	if ends < 3 {
		t.Errorf("%d dead ends, so the test shows little", ends)
	}
}
