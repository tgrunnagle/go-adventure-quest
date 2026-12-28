package geo

// Box is an axis-aligned rectangle, its sides included.
type Box struct {
	Left, Top, Right, Bottom float64
}

// BoxAround returns the box whose sides are reach away from (x, y).
func BoxAround(x, y, reach float64) Box {
	return Box{Left: x - reach, Top: y - reach, Right: x + reach, Bottom: y + reach}
}

// Contains reports whether (x, y) is in the box.
func (b Box) Contains(x, y float64) bool {
	return x >= b.Left && x <= b.Right && y >= b.Top && y <= b.Bottom
}

// Overlaps reports whether the boxes have a point in common.
func (b Box) Overlaps(other Box) bool {
	return b.Left <= other.Right && other.Left <= b.Right && b.Top <= other.Bottom && other.Top <= b.Bottom
}

// Grow returns the box with each side moved out by margin.
func (b Box) Grow(margin float64) Box {
	return Box{Left: b.Left - margin, Top: b.Top - margin, Right: b.Right + margin, Bottom: b.Bottom + margin}
}

// Bounds returns the smallest box around the polygon.
func (p *Polygon) Bounds() Box {
	box := Box{Left: p.Points[0].X, Top: p.Points[0].Y, Right: p.Points[0].X, Bottom: p.Points[0].Y}
	for _, point := range p.Points[1:] {
		box.Left, box.Right = min(box.Left, point.X), max(box.Right, point.X)
		box.Top, box.Bottom = min(box.Top, point.Y), max(box.Bottom, point.Y)
	}
	return box
}
