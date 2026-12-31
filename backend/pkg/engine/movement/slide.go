// Package movement moves round bodies among solids, seen from above.
package movement

import (
	"math"

	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/grid"
)

const (
	// maxPushOuts bounds the push-outs of one step (a corner needs one per solid).
	maxPushOuts = 8
	// slopPx is how deep in a solid still counts as only touching it.
	slopPx = 1e-6
)

// Solids are the solid shapes of a room, found by place. They are not safe for concurrent use, not even
// to look something up.
type Solids struct {
	grid *grid.Grid[*geo.Polygon]
}

// NewSolids returns the solids with these shapes.
func NewSolids(shapes []*geo.Polygon) *Solids {
	const cellPx = 100
	s := &Solids{grid: grid.New[*geo.Polygon](cellPx)}
	for _, shape := range shapes {
		s.Add(shape)
	}
	return s
}

// Add puts another solid with a shape among them.
func (s *Solids) Add(shape *geo.Polygon) {
	s.grid.Set(shape, shape.Bounds())
}

// Remove takes the solid with a shape out, if it is there.
func (s *Solids) Remove(shape *geo.Polygon) {
	s.grid.Remove(shape)
}

// Slide moves a circle of a radius from (x, y) by (moveX, moveY) and returns where it ends. It goes in
// steps shorter than its radius, so it cannot pass through a solid, and slides along what it runs
// into. One that starts in a solid is pushed out of it.
func (s *Solids) Slide(x, y, radius, moveX, moveY float64) (float64, float64) {
	steps := max(1, int(math.Ceil(math.Hypot(moveX, moveY)/(radius/2))))
	stepX, stepY := moveX/float64(steps), moveY/float64(steps)
	for range steps {
		nextX, nextY, free := s.pushOut(x+stepX, y+stepY, radius)
		if !free && !s.Overlaps(x, y, radius) {
			// Nowhere to go: stay at the last free place
			return x, y
		}
		x, y = nextX, nextY
	}
	return x, y
}

// Overlaps reports whether a circle reaches into a solid.
func (s *Solids) Overlaps(x, y, radius float64) bool {
	_, _, depth := s.deepest(x, y, radius)
	return depth > slopPx
}

// Blocks reports whether a solid is between two points.
func (s *Solids) Blocks(fromX, fromY, toX, toY float64) bool {
	line := geo.NewLine(geo.NewPoint(fromX, fromY), geo.NewPoint(toX, toY))
	box := geo.Box{Left: min(fromX, toX), Top: min(fromY, toY), Right: max(fromX, toX), Bottom: max(fromY, toY)}
	for _, solid := range s.grid.Near(box) {
		if hit, _ := line.CollidesWith(solid); hit {
			return true
		}
	}
	return false
}

// pushOut moves a circle out of the solids it reaches into, deepest first, and reports whether it is
// then free of all of them.
func (s *Solids) pushOut(x, y, radius float64) (float64, float64, bool) {
	for range maxPushOuts {
		normX, normY, depth := s.deepest(x, y, radius)
		if depth <= slopPx {
			return x, y, true
		}
		x += normX * depth
		y += normY * depth
	}
	return x, y, !s.Overlaps(x, y, radius)
}

// deepest returns the direction out of the solid that a circle reaches into deepest, and how deep. The
// depth is 0 for a circle that touches none.
func (s *Solids) deepest(x, y, radius float64) (normX, normY, depth float64) {
	center := geo.NewPoint(x, y)
	for _, solid := range s.grid.Near(geo.BoxAround(x, y, radius)) {
		nearest := solid.NearestBoundaryPoint(center)
		offX, offY := x-nearest.X, y-nearest.Y
		distance := math.Hypot(offX, offY)
		inside := solid.Contains(center)
		solidDepth := radius - distance
		if inside {
			// The way out is through the nearest point of the edge
			solidDepth = radius + distance
			offX, offY = -offX, -offY
		}
		if solidDepth <= depth {
			continue
		}
		depth = solidDepth
		if distance < slopPx {
			// On the edge itself no direction is given: away from the middle of the solid
			middle := solid.GetCenter()
			offX, offY = x-middle.X, y-middle.Y
			distance = max(math.Hypot(offX, offY), slopPx)
		}
		normX, normY = offX/distance, offY/distance
	}
	return normX, normY, depth
}
