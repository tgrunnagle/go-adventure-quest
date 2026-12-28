package grid

import (
	"math/rand"
	"reflect"
	"testing"

	"go-ws-server/pkg/engine/geo"
)

// What the grid finds is what a look at every item finds, also after moves and removals.
func TestGrid_RandomItems_FindsWhatAScanFinds(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewSource(1)) //nolint:gosec // G404: the test needs repeatable draws
	randomBox := func(size float64) geo.Box {
		x, y := random.Float64()*1000-200, random.Float64()*1000-200
		return geo.Box{Left: x, Top: y, Right: x + random.Float64()*size, Bottom: y + random.Float64()*size}
	}
	g := New[int](64)
	boxes := make(map[int]geo.Box)
	const items = 200
	found := 0
	for round := range 2000 {
		item := random.Intn(items)
		if random.Intn(4) == 0 {
			g.Remove(item)
			delete(boxes, item)
		} else {
			box := randomBox(300)
			g.Set(item, box)
			boxes[item] = box
		}

		query := randomBox(200)
		want := make(map[int]bool)
		for other, box := range boxes {
			if box.Overlaps(query) {
				want[other] = true
			}
		}
		got := make(map[int]bool)
		near := g.Near(query)
		for _, other := range near {
			got[other] = true
		}
		if len(near) != len(got) || !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: Near(%v) = %v, want the items %v once each", round, query, near, want)
		}
		found += len(near)
	}
	if found == 0 {
		t.Error("no query found anything")
	}
}

func TestGrid_Near_OrderOfAdding(t *testing.T) {
	t.Parallel()
	g := New[string](10)
	for _, name := range []string{"c", "a", "b"} {
		g.Set(name, geo.BoxAround(5, 5, 1))
	}
	// A move, also to other cells and back, keeps the place in the order
	g.Set("c", geo.BoxAround(500, 5, 1))
	g.Set("c", geo.BoxAround(6, 5, 1))
	if got, want := g.Near(geo.BoxAround(5, 5, 30)), []string{"c", "a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Near() = %v, want %v", got, want)
	}
}

func TestGrid_AllRemoved_KeepsNoCells(t *testing.T) {
	t.Parallel()
	g := New[int](10)
	for i := range 20 {
		g.Set(i, geo.BoxAround(float64(i*7), 0, 25))
		g.Set(i, geo.BoxAround(0, float64(i*7), 25))
	}
	for i := range 20 {
		g.Remove(i)
	}
	if len(g.cells) != 0 || len(g.entries) != 0 {
		t.Errorf("an empty grid keeps %d cells and %d entries", len(g.cells), len(g.entries))
	}
}
