// Package grid finds what is near a place without looking at everything in a room.
package grid

import (
	"math"
	"slices"

	"go-ws-server/pkg/engine/geo"
)

// Grid holds items by the box each one takes up, in square cells of one size. It is not safe for
// concurrent use.
type Grid[T comparable] struct {
	cellPx  float64
	cells   map[cell][]*entry[T]
	entries map[T]*entry[T]
	added   int
	queries int
}

type cell struct{ x, y int }

type entry[T comparable] struct {
	item T
	box  geo.Box
	// order is the number of the item among all that were added
	order int
	// query is the last query that has seen the entry, which can be in several cells
	query int
}

// New returns an empty grid with cells of cellPx by cellPx. Cells about as large as the usual query
// are a good size.
func New[T comparable](cellPx float64) *Grid[T] {
	return &Grid[T]{cellPx: cellPx, cells: make(map[cell][]*entry[T]), entries: make(map[T]*entry[T])}
}

// Set puts an item at box, or moves it there if the grid has it.
func (g *Grid[T]) Set(item T, box geo.Box) {
	e, exists := g.entries[item]
	if !exists {
		g.added++
		e = &entry[T]{item: item, order: g.added}
		g.entries[item] = e
	} else {
		oldFrom, oldTo := g.span(e.box)
		if from, to := g.span(box); from == oldFrom && to == oldTo {
			e.box = box
			return
		}
		g.takeOut(e)
	}
	e.box = box
	g.eachCell(box, func(c cell) { g.cells[c] = append(g.cells[c], e) })
}

// Remove takes an item out of the grid, if it is there.
func (g *Grid[T]) Remove(item T) {
	if e, exists := g.entries[item]; exists {
		g.takeOut(e)
		delete(g.entries, item)
	}
}

// Near returns the items whose boxes overlap box, in the order they were added, so that equal rooms
// get equal answers.
func (g *Grid[T]) Near(box geo.Box) []T {
	g.queries++
	var found []*entry[T]
	g.eachCell(box, func(c cell) {
		for _, e := range g.cells[c] {
			if e.query != g.queries && e.box.Overlaps(box) {
				found = append(found, e)
			}
			e.query = g.queries
		}
	})
	slices.SortFunc(found, func(a, b *entry[T]) int { return a.order - b.order })
	items := make([]T, len(found))
	for i, e := range found {
		items[i] = e.item
	}
	return items
}

func (g *Grid[T]) takeOut(e *entry[T]) {
	g.eachCell(e.box, func(c cell) {
		g.cells[c] = slices.DeleteFunc(g.cells[c], func(other *entry[T]) bool { return other == e })
		if len(g.cells[c]) == 0 {
			delete(g.cells, c)
		}
	})
}

// span returns the first and the last cell of a box, on both axes.
func (g *Grid[T]) span(box geo.Box) (from, to cell) {
	index := func(v float64) int { return int(math.Floor(v / g.cellPx)) }
	return cell{index(box.Left), index(box.Top)}, cell{index(box.Right), index(box.Bottom)}
}

func (g *Grid[T]) eachCell(box geo.Box, visit func(cell)) {
	from, to := g.span(box)
	for y := from.y; y <= to.y; y++ {
		for x := from.x; x <= to.x; x++ {
			visit(cell{x, y})
		}
	}
}
