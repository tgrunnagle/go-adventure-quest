package quest

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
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

// cryptWithPassages is cryptRoom with the passages that it has in a world.
func cryptWithPassages(t *testing.T) *testRoom {
	t.Helper()
	room := cryptRoom(t)
	room.passages, room.first = room.gameMap.GetPassages(), MapVale
	room.objects, room.rules = nil, nil
	room.rules = Quest{}.NewRuleset(room).(*rules)
	return room
}

// toParish returns the passage of the Crypt to the Parish.
func toParish(t *testing.T, room *testRoom) game_maps.Passage {
	t.Helper()
	i := slices.IndexFunc(room.passages, func(passage game_maps.Passage) bool { return passage.ToMap == MapParish })
	if i < 0 {
		t.Fatal("the Crypt has no passage to the Parish")
	}
	return room.passages[i]
}

// walksToParish lets a hero walk from the middle of the lower edge of the hall of the Crypt to the south for 3 s and
// then to the passage, and returns whether it leaves for the Parish.
func walksToParish(t *testing.T, room *testRoom, hero *Actor) bool {
	t.Helper()
	passage, hall := toParish(t, room), room.rules.hall()
	gate := room.rules.gates[1].shape.GetCenter()
	hero.health = 1 << 30
	room.put(hero, gate.X, hall.Bottom-40)
	for _, leg := range []struct {
		key     string
		arrived func() bool
	}{
		{"S", func() bool { return hero.y >= passage.Center.Y }},
		{"D", func() bool { return hero.x >= passage.Center.X }},
	} {
		room.key(hero, leg.key, true)
		for range 3 * time.Second / tick {
			for _, left := range room.departures() {
				if left.PlayerID == hero.GetID() && left.To == MapParish && left.Passage == "crypt" {
					return true
				}
			}
			if leg.arrived() {
				break
			}
		}
		room.key(hero, leg.key, false)
	}
	return false
}

// AC1.2: as long as the Warden has not fallen no hero gets from the Crypt into the Parish, also with the gate of the lever
// open, and from his fall on every hero does, also once he is back. no e2e because it takes the whole fight, which
// boss.spec.js has; zones.spec.js walks through the passage.
func TestShippedMaps_WayToParish(t *testing.T) {
	t.Parallel()
	room := cryptWithPassages(t)
	passage := toParish(t, room)
	ann, ben := room.join("ann"), room.join("ben")
	room.openAll() // Only those with a lever
	canWalk := func() bool {
		return walkable(room, anywhere)[place{passage.Center.X, passage.Center.Y}]
	}
	if canWalk() {
		t.Error("before the fall of the Warden there is a way to the Parish")
	}
	warden := room.enemyOf(Warden)
	room.rules.harm(ann, warden, 900, ann.x, ann.y)
	if walksToParish(t, room, ann) {
		t.Error("before the fall of the Warden ann gets to the Parish")
	}
	if room.killBy(ann, warden); !canWalk() {
		t.Fatal("after the fall of the Warden there is no way to the Parish")
	}
	for _, hero := range []*Actor{ann, ben, room.join("cat")} {
		if !walksToParish(t, room, hero) {
			t.Errorf("after the fall of the Warden %s ends at (%v, %v)", hero.GetID(), hero.x, hero.y)
		}
	}
	if room.rules.restore(warden); !canWalk() {
		t.Error("with the Warden back there is no way to the Parish")
	}
}

// AC1.2: a world from before there was a Parish, in which the Warden has fallen, has the gate open as it wakes, and one in
// which he has not has it closed. TestStory_WorldBeforeParish has the other zones of such a world. no e2e because it needs an older world.
func TestLoad_OldWorldWithParish(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		document string
		isOpen   bool
	}{
		"fallen":                     {`{"version":14,"items":[],"bossesLeft":["warden"]}`, true},
		"fallen, in an older format": {`{"version":11,"items":[],"openGates":["gate-crypt-way-back"],"bossesLeft":["warden"]}`, true},
		"not fallen":                 {`{"version":14,"items":[],"openGates":["gate-crypt-way-back"]}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := &engine.WorldState{Zones: map[game_maps.MapType]json.RawMessage{MapCrypt: json.RawMessage(tt.document)}}
			if err := (Quest{}).CheckWorld(maps, state); err != nil {
				t.Fatal(err)
			}
			room := cryptWithPassages(t)
			if err := room.rules.Load(json.RawMessage(tt.document)); err != nil {
				t.Fatal(err)
			}
			if warden := room.enemyOf(Warden); warden.dead || warden.health != Warden.MaxHealth {
				t.Errorf("the Warden has %d health, want him back", warden.health)
			}
			for _, id := range []string{"ann", "ben"} {
				if got := walksToParish(t, room, room.join(id)); got != tt.isOpen {
					t.Errorf("%s gets to the Parish: %v, want %v", id, got, tt.isOpen)
				}
			}
		})
	}
}
