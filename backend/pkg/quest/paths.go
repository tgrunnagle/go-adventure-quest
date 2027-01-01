package quest

import (
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine/geo"
)

const (
	// latticePx is how far apart the places are that a search goes over
	latticePx = 10
	// searchPx is how far from the home of an enemy that is no boss a search looks. It is more than LeashPx, so that there
	// is a way around a wall near the end of the leash
	searchPx = 600.0
	// searchEvery is how long an enemy keeps what a search found before it wants another one, and
	// searchesPerTick how many a room does in one tick
	searchEvery     = 250 * time.Millisecond
	searchesPerTick = 4
	// nearbyPlaces is how many places of the lattice to each side an enemy or its goal may be away from the
	// one where its way begins or ends
	nearbyPlaces = 2
	// grazePx is how much of itself an enemy may scrape along a corner on its way to the lattice: it slides
	// along
	grazePx = 2.0
	// straightCost and diagonalCost are the costs of a step on the lattice, about as 1 to the root of 2
	straightCost = 5
	diagonalCost = 7
)

// place is a place on the map.
type place struct{ x, y float64 }

// paths finds the ways of the script-only enemies of a room around its walls, on a lattice of places. Other
// enemies are not in the way.
type paths struct {
	columns, rows int
	// free says for each place of the lattice, row by row, whether an enemy of a radius has room there
	free map[float64][]bool
	// blocks are those of the map, walls these and the closed gates, and near the walls that the running search looks at
	blocks, walls, near []geo.Box
	// wishes are the searches that enemies ask for in this tick
	wishes []wish

	// Of one search: cost and from, the place before it, are valid for the places whose reached is the
	// number of the search. next has the places to go on from by their cost, modulo its length, which is
	// more than a step costs
	search  int
	reached []int
	cost    []int
	from    []int
	next    [diagonalCost + 1][]int
}

// wish is a search that an enemy asks for: of the way to a place, or of a firing place.
type wish struct {
	by      *Actor
	to      place
	forPost bool
}

// newPaths prepares the search for the ways of enemies, among the walls as they are now (see updatePaths).
func (r *rules) newPaths(enemies []*Actor) *paths {
	sizeX, sizeY := r.room.Map().GetSize()
	p := &paths{columns: sizeX/latticePx + 1, rows: sizeY/latticePx + 1, free: make(map[float64][]bool)}
	size := p.columns * p.rows
	p.reached, p.cost, p.from = make([]int, size), make([]int, size), make([]int, size)
	for _, enemy := range enemies {
		radius := enemy.kind.RadiusPx
		if p.free[radius] != nil {
			continue
		}
		free := make([]bool, size)
		for i := range free {
			at := p.at(i)
			free[i] = !r.solids.Overlaps(at.x, at.y, radius)
		}
		p.free[radius] = free
	}
	for _, block := range r.room.Map().GetOrderedObjects() {
		// Each is a rectangle of cells
		if shape, ok := block.GetBoundingShape().(*geo.Polygon); ok {
			p.blocks = append(p.blocks, shape.Bounds())
		}
	}
	p.walls = r.withClosedGates(p.blocks)
	return p
}

// withClosedGates returns the boxes of blocks and those of the gates that are closed now.
func (r *rules) withClosedGates(blocks []geo.Box) []geo.Box {
	walls := slices.Clone(blocks)
	for _, gate := range r.gates {
		if !gate.isOpen {
			walls = append(walls, gate.shape.Bounds())
		}
	}
	return walls
}

// updatePaths looks again at the walls and at which places are free at the gates, after some have opened or closed.
func (r *rules) updatePaths() {
	p := r.paths
	p.walls = r.withClosedGates(p.blocks)
	for radius, free := range p.free {
		for _, gate := range r.gates {
			near := gate.shape.Bounds().Grow(radius)
			for row := max(0, int(near.Top/latticePx)); row <= min(p.rows-1, int(near.Bottom/latticePx)); row++ {
				for column := max(0, int(near.Left/latticePx)); column <= min(p.columns-1, int(near.Right/latticePx)); column++ {
					i := row*p.columns + column
					at := p.at(i)
					free[i] = !r.solids.Overlaps(at.x, at.y, radius)
				}
			}
		}
	}
}

// at returns the place of the lattice with an index.
func (p *paths) at(i int) place {
	return place{float64(i % p.columns * latticePx), float64(i / p.columns * latticePx)}
}

// goTo returns the direction in which a script-only enemy goes to a place: straight there if isFree says
// that it has room to, or else on the way that its last search found. That is 0 while there is none.
func (r *rules) goTo(a *Actor, to place, isFree bool) (float64, float64) {
	b := a.brain
	if isFree {
		b.way = nil
		return a.towards(to.x, to.y)
	}
	r.askFor(wish{by: a, to: to})
	for len(b.way) > 0 && (a.distanceTo(b.way[0].x, b.way[0].y) <= arrivedPx || (len(b.way) > 1 && r.hasRoomTo(a, b.way[1]))) {
		b.way = b.way[1:]
	}
	if len(b.way) == 0 {
		return 0, 0
	}
	return a.towards(b.way[0].x, b.way[0].y)
}

// askFor asks for a search, unless the last one of the enemy was less than 250 ms ago or it has asked for
// another one in this tick.
func (r *rules) askFor(w wish) {
	p, searchedAt := r.paths, w.by.brain.searchedAt
	if !searchedAt.IsZero() && r.room.Clock().Now().Sub(searchedAt) < searchEvery {
		return
	}
	if last := len(p.wishes) - 1; last >= 0 && p.wishes[last].by == w.by {
		return // The enemies have their turns one after the other
	}
	p.wishes = append(p.wishes, w)
}

// hasRoomTo reports whether an actor can go straight to a place.
func (r *rules) hasRoomTo(a *Actor, to place) bool {
	_, _, free := r.travel(a.x, a.y, a.kind.RadiusPx, to.x-a.x, to.y-a.y)
	return free
}

// searchWays does the searches that enemies asked for in this tick, first for those whose last one is the
// longest ago. Those that it does not come to ask again.
func (r *rules) searchWays() {
	wishes := r.paths.wishes
	r.paths.wishes = wishes[:0]
	slices.SortStableFunc(wishes, func(a, b wish) int { return a.by.brain.searchedAt.Compare(b.by.brain.searchedAt) })
	for _, w := range wishes[:min(len(wishes), searchesPerTick)] {
		w.by.brain.searchedAt = r.room.Clock().Now()
		if w.forPost {
			r.findPost(w.by)
		} else {
			w.by.brain.way = r.findWay(w.by, w.to)
		}
	}
}

// findWay returns the corners of the shortest way of an enemy to a place, on the ground that its searches cover (see
// isInSearch), or nil if there is none. The last one is the place of the lattice nearest to the goal that has it in sight.
func (r *rules) findWay(a *Actor, to place) []place {
	start, goal := r.startOf(a), r.goalAt(a, to)
	if start < 0 || goal < 0 || r.paths.reach(a, start, func(i int) bool { return i == goal }) < 0 {
		return nil
	}
	return r.paths.corners(start, goal, a.kind.RadiusPx)
}

// startOf returns the index of the place of the lattice where the ways of an enemy begin, or -1.
func (r *rules) startOf(a *Actor) int {
	return r.paths.nearest(a, place{a.x, a.y}, func(at place) bool {
		_, _, free := r.travel(a.x, a.y, a.kind.RadiusPx-grazePx, at.x-a.x, at.y-a.y)
		return free
	})
}

// goalAt returns the index of the place of the lattice where the ways of an enemy to a place end, or -1.
func (r *rules) goalAt(a *Actor, to place) int {
	return r.paths.nearest(a, to, func(at place) bool { return !r.solids.Blocks(at.x, at.y, to.x, to.y) })
}

// corners returns the corners of the way that the last search found from one place of the lattice to another,
// both included, for an enemy of a radius.
func (p *paths) corners(start, goal int, radius float64) []place {
	way := []int{goal}
	for i := goal; i != start; {
		i = p.from[i]
		way = append(way, i)
	}
	slices.Reverse(way)

	// Leave out what is between two places with room to go straight
	corners := []place{p.at(start)}
	last := 0
	for i := 2; i < len(way); i++ {
		if !p.isLineFree(p.at(way[last]), p.at(way[i]), radius) {
			last = i - 1
			corners = append(corners, p.at(way[last]))
		}
	}
	return append(corners, p.at(goal))
}

// nearest returns the index of the free place of the lattice that is nearest to a place, among those within
// reach of the enemy's searches that fit, or -1.
func (p *paths) nearest(a *Actor, to place, fits func(at place) bool) int {
	free := p.free[a.kind.RadiusPx]
	column, row := int(math.Round(to.x/latticePx)), int(math.Round(to.y/latticePx))
	found, distance := -1, math.Inf(1)
	for y := max(0, row-nearbyPlaces); y <= min(p.rows-1, row+nearbyPlaces); y++ {
		for x := max(0, column-nearbyPlaces); x <= min(p.columns-1, column+nearbyPlaces); x++ {
			i := y*p.columns + x
			at := p.at(i)
			away := math.Hypot(at.x-to.x, at.y-to.y)
			if away < distance && free[i] && a.brain.isInSearch(at) && fits(at) {
				found, distance = i, away
			}
		}
	}
	return found
}

// isInSearch reports whether the searches of an enemy cover a place: up to searchPx from its home, or for a boss all of its
// hall, which it never leaves.
func (b *brain) isInSearch(at place) bool {
	if b.within != nil {
		return b.within.Contains(at.x, at.y)
	}
	x, y := at.x-b.homeX, at.y-b.homeY
	return x*x+y*y <= searchPx*searchPx
}

// reach goes over the lattice from one place, in the order of the cost to get there, until it comes to
// one that is a goal, and returns its index, or -1 if there is none. Then from leads back.
//
// It does not look at what is between two neighbours. The walls are of cells of 20 px, so the narrowest
// gaps between them are 20 and 28.3 px wide, and what has room on both sides of one, a step apart, fits
// through or slides along its corner.
func (p *paths) reach(a *Actor, start int, isGoal func(i int) bool) int {
	free := p.free[a.kind.RadiusPx]
	p.search++
	for i := range p.next {
		p.next[i] = p.next[i][:0]
	}
	p.reached[start], p.cost[start] = p.search, 0
	p.next[0] = append(p.next[0], start)
	for cost, empty := 0, 0; empty < len(p.next); cost++ {
		places := p.next[cost%len(p.next)]
		p.next[cost%len(p.next)] = places[:0]
		empty++
		for _, i := range places {
			if p.cost[i] != cost {
				continue // It was reached for less since
			}
			if isGoal(i) {
				return i
			}
			empty = 0
			column, row := i%p.columns, i/p.columns
			for y := max(0, row-1); y <= min(p.rows-1, row+1); y++ {
				for x := max(0, column-1); x <= min(p.columns-1, column+1); x++ {
					to, step := y*p.columns+x, straightCost
					if x != column && y != row {
						step = diagonalCost
					}
					if !free[to] || (p.reached[to] == p.search && p.cost[to] <= cost+step) || !a.brain.isInSearch(p.at(to)) {
						continue
					}
					p.reached[to], p.cost[to], p.from[to] = p.search, cost+step, i
					slot := (cost + step) % len(p.next)
					p.next[slot] = append(p.next[slot], to)
				}
			}
		}
	}
	return -1
}

// isLineFree reports whether something of a radius can go straight from one place of the lattice to
// another, which it can where the places around its way are free.
func (p *paths) isLineFree(from, to place, radius float64) bool {
	free := p.free[radius]
	steps := math.Ceil(math.Hypot(to.x-from.x, to.y-from.y) / (latticePx / 2))
	for i := range int(steps) {
		x := (from.x + (to.x-from.x)*float64(i)/steps) / latticePx
		y := (from.y + (to.y-from.y)*float64(i)/steps) / latticePx
		for _, row := range []float64{math.Floor(y), math.Ceil(y)} {
			for _, column := range []float64{math.Floor(x), math.Ceil(x)} {
				if !free[int(row)*p.columns+int(column)] {
					return false
				}
			}
		}
	}
	return true
}
