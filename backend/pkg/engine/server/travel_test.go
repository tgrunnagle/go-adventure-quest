package server

import (
	"encoding/json"
	"math"
	"runtime"
	"slices"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// travellers returns a world with two heroes in the yard who stand beside its fire and have touched that of the field. The
// yard ticks only when the test lets it.
func travellers(t *testing.T, st *siemTest) (yard, field *GameRoom, ids [2]string) {
	t.Helper()
	created, yard := st.create(zonesRequest)
	field = zone(t, yard, "field")
	yard.world.lock.Lock()
	for _, name := range []string{"BEN", "CAT"} {
		yard.world.state.Heroes[engine.Owner{Username: name}] = json.RawMessage(`{"version": 13, "zone": "yard", "checkpoint": "` + yardFire + `",
			"fires": [{"zone": "field", "id": "` + fieldFire + `"}, {"zone": "yard", "id": "` + yardFire + `"}]}`)
	}
	yard.world.lock.Unlock()
	for i, name := range []string{"ben", "cat"} {
		ids[i] = joinRoom(t, st.server, created, name, false).PlayerID
		if got := storedState(t, yard, ids[i], quest.StateFires); got != fieldFire+","+yardFire {
			t.Fatalf("%s has the fires %v", name, got)
		}
	}
	yard.StopTickLoop()
	return yard, field, ids
}

// AC1.5: two heroes that travel to one fire in the same tick stand beside each other there. One whom the room does not let
// go at first arrives all the same, and one that travels while the world closes is in exactly one zone afterwards. no e2e
// because it is about single ticks and locks.
func TestTravel_Together(t *testing.T) {
	t.Parallel()
	travel := func(t *testing.T, yard *GameRoom, id string) {
		t.Helper()
		applyEvent(yard, actionEvent(t, yard, id, types.Action{Type: "travel", Target: fieldFire}))
	}
	arrives := func(t *testing.T, yard, field *GameRoom, id string) (x, y float64) {
		t.Helper()
		roomState(t, field, id, constants.StateDead, false)
		if got := roomsOf(t, yard.world, id); !slices.Equal(got, []game_maps.MapType{"field"}) {
			t.Errorf("the hero is in %v, want the field alone", got)
		}
		roomState(t, field, id, quest.StateCheckpoint, fieldFire)
		x, y = storedFloat(t, field, id, constants.StateX), storedFloat(t, field, id, constants.StateY)
		if far := math.Hypot(x-410, y-110); far > 2*quest.SpawnSpacingPx {
			t.Errorf("the hero arrives at (%v, %v), %v px from the fire", x, y, far)
		}
		return x, y
	}

	t.Run("in the same tick", func(t *testing.T) {
		t.Parallel()
		yard, field, ids := travellers(t, startZones(t))
		for _, id := range ids {
			travel(t, yard, id)
		}
		applyEvent(yard, roomTick(yard))
		for _, id := range ids {
			if _, inYard := yard.GetPlayer(id); inYard {
				t.Errorf("%s is in the yard after the tick", id)
			}
		}
		benX, benY := arrives(t, yard, field, ids[0])
		catX, catY := arrives(t, yard, field, ids[1])
		if apart := math.Hypot(benX-catX, benY-catY); apart < 2*quest.Hero.RadiusPx {
			t.Errorf("they stand at (%v, %v) and (%v, %v), in each other", benX, benY, catX, catY)
		}
	})

	t.Run("not let go at first", func(t *testing.T) {
		t.Parallel()
		yard, field, ids := travellers(t, startZones(t))
		w := yard.world
		w.lock.Lock()
		w.closing = make(chan struct{})
		w.lock.Unlock()
		travel(t, yard, ids[0])
		for range 5 {
			applyEvent(yard, roomTick(yard))
			if got := roomsOf(t, w, ids[0]); !slices.Equal(got, []game_maps.MapType{"yard"}) {
				t.Fatalf("while the world closes the hero is in %v, want the yard", got)
			}
		}
		// The world stays open after all
		w.lock.Lock()
		close(w.closing)
		w.closing = nil
		w.lock.Unlock()
		applyEvent(yard, roomTick(yard))
		arrives(t, yard, field, ids[0])
	})

	t.Run("while the world closes", func(t *testing.T) {
		t.Parallel()
		st := startZones(t)
		stayed := 0
		closedIn := make(map[game_maps.MapType]int)
		for round := range 60 {
			yard, field, ids := travellers(t, st)
			w := yard.world
			revision, _ := w.saveLast()
			mark := &worldMark{revision: revision, arrivals: w.arrivalCount()}
			isClosed := false
			runConcurrently(2, func(i int) {
				// One of the two begins later, by another time in each round
				if i == round%2 {
					for range round * 20 {
						runtime.Gosched()
					}
				}
				if i == 0 {
					isClosed = w.close(mark)
					return
				}
				travel(t, yard, ids[0])
				applyEvent(yard, roomTick(yard))
			})
			if !isClosed {
				stayed++
				applyEvent(yard, roomTick(yard)) // It was not let go in the first one, or has gone
				arrives(t, yard, field, ids[0])
				continue
			}
			got := roomsOf(t, w, ids[0])
			if len(got) != 1 {
				t.Fatalf("after the world has closed the hero is in %v, want one zone", got)
			}
			closedIn[got[0]]++
			// One that the room has not let go is in the yard, and may be saved with the fire that it chose already
			if saved := (quest.Quest{}).HeroZone(w.state.Heroes[engine.Owner{Username: "BEN"}]); saved != "field" && saved != got[0] {
				t.Errorf("the hero is saved in the zone %q, and is in %v", saved, got)
			}
		}
		if closedIn["yard"] == 0 || closedIn["field"] == 0 {
			t.Errorf("the world stayed open %d times, and closed with the hero in %v, want it to close at both moments", stayed, closedIn)
		}
	})
}
