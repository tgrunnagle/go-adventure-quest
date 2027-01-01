package game_maps

import (
	"fmt"
	"slices"
	"strings"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// cellBlock is the character of a block in a layout. Any other character is open space, which a game
// may give a meaning (see Map.GetMarks).
const cellBlock = 'B'

// layoutRows returns the rows of layout text, each trimmed. Blank lines are skipped, and rows may
// differ in length.
func layoutRows(layout string) []string {
	lines := strings.Split(strings.TrimSpace(layout), "\n")
	rows := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); len(line) > 0 {
			rows = append(rows, line)
		}
	}
	return rows
}

// parseLayout turns layout text into a grid of cells, true where the cell is
// a block ('B'). Blank lines are skipped, and rows may differ in length.
func parseLayout(layout string) [][]bool {
	rows := layoutRows(layout)
	grid := make([][]bool, 0, len(rows))
	for _, row := range rows {
		gridRow := make([]bool, len(row))
		for x := range len(row) {
			gridRow[x] = row[x] == cellBlock
		}
		grid = append(grid, gridRow)
	}
	return grid
}

// mergedRect is an axis-aligned rectangle of block cells, in cell coordinates.
// X and Y are the column and row of its top-left cell.
type mergedRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// mergeCells partitions the block cells of grid into merged rectangles with a
// greedy row-major scan. At the first block cell not yet covered, the scan
// extends right while cells are blocks and uncovered, then extends that run
// down while every cell of the next row's span is a block and uncovered.
// Rectangles are returned in scan order. A position past the end of a row is
// empty.
func mergeCells(grid [][]bool) []mergedRect {
	covered := make([][]bool, len(grid))
	for y := range grid {
		covered[y] = make([]bool, len(grid[y]))
	}
	open := func(x, y int) bool {
		return y < len(grid) && x < len(grid[y]) && grid[y][x] && !covered[y][x]
	}
	spanOpen := func(x, y, width int) bool {
		for dx := 0; dx < width; dx++ {
			if !open(x+dx, y) {
				return false
			}
		}
		return true
	}

	rects := make([]mergedRect, 0)
	for y := range grid {
		for x := range grid[y] {
			if !open(x, y) {
				continue
			}
			width := 1
			for open(x+width, y) {
				width++
			}
			height := 1
			for spanOpen(x, y+height, width) {
				height++
			}
			for cy := y; cy < y+height; cy++ {
				for cx := x; cx < x+width; cx++ {
					covered[cy][cx] = true
				}
			}
			rects = append(rects, mergedRect{X: x, Y: y, Width: width, Height: height})
		}
	}
	return rects
}

// blockID returns the ID of the block that a merged rectangle becomes. It comes from the cell of the
// rectangle's top-left corner, which no other rectangle has, so every load of a map gives a block
// the same ID, and saved state can refer to it.
func blockID(r mergedRect) string {
	return fmt.Sprintf("block-%d-%d", r.X, r.Y)
}

// rectCorners returns the pixel corner points of a merged rectangle:
// top-left, top-right, bottom-right, bottom-left.
func rectCorners(r mergedRect) []*geo.Point {
	blockSize := constants.BlockSizeUnitPixels
	left := float64(r.X) * blockSize
	top := float64(r.Y) * blockSize
	right := float64(r.X+r.Width) * blockSize
	bottom := float64(r.Y+r.Height) * blockSize
	return []*geo.Point{
		{X: left, Y: top},
		{X: right, Y: top},
		{X: right, Y: bottom},
		{X: left, Y: bottom},
	}
}

// buildGates returns the gates that metadata describes, on a layout with these rows.
func buildGates(metadata *MapMetadata, layout []string) ([]Gate, error) {
	isOpen := func(cell LayoutIndex) bool {
		return cell.Y >= 0 && cell.Y < len(layout) && cell.X >= 0 && cell.X < len(layout[cell.Y]) && layout[cell.Y][cell.X] != cellBlock
	}
	var gates []Gate
	for i, gate := range metadata.Gates {
		wrong := func(why string) error {
			return fmt.Errorf("gate %q of map %s: %s", gate.ID, metadata.MapType, why)
		}
		if gate.ID == "" || slices.ContainsFunc(metadata.Gates[:i], func(other GateMetadata) bool { return other.ID == gate.ID }) {
			return nil, wrong("its ID is empty or that of another gate")
		}
		if len(gate.Cells) == 0 {
			return nil, wrong("it has no cells")
		}
		first, last := gate.Cells[0], gate.Cells[0]
		seen := make(map[LayoutIndex]bool)
		for _, cell := range gate.Cells {
			if !isOpen(cell) {
				return nil, wrong(fmt.Sprintf("its cell %v is no open one of the layout", cell))
			}
			seen[cell] = true
			first = LayoutIndex{X: min(first.X, cell.X), Y: min(first.Y, cell.Y)}
			last = LayoutIndex{X: max(last.X, cell.X), Y: max(last.Y, cell.Y)}
		}
		width, height := last.X-first.X+1, last.Y-first.Y+1
		if len(seen) != width*height {
			return nil, wrong("its cells do not fill a rectangle")
		}
		if (gate.Lever == nil) == (gate.Boss == "") {
			return nil, wrong("it must have either a lever or a boss")
		}
		built := Gate{ID: gate.ID, Corners: rectCorners(mergedRect{X: first.X, Y: first.Y, Width: width, Height: height}), Boss: gate.Boss}
		if gate.Lever != nil {
			if !isOpen(*gate.Lever) || seen[*gate.Lever] {
				return nil, wrong("its lever is in a block, in the gate or off the layout")
			}
			lever := cellCenter(gate.Lever.X, gate.Lever.Y)
			built.Lever = &lever
		}
		gates = append(gates, built)
	}
	return gates, nil
}

// buildHall returns the hall that metadata describes, on a layout with these rows, or nil if it has none.
func buildHall(metadata *MapMetadata, layout []string) (*geo.Box, error) {
	hall := metadata.Hall
	if hall == nil {
		return nil, nil
	}
	isOnMap := hall.X >= 0 && hall.Y >= 0 && hall.Width > 0 && hall.Height > 0 && hall.Y+hall.Height <= len(layout)
	for y := hall.Y; isOnMap && y < hall.Y+hall.Height; y++ {
		isOnMap = hall.X+hall.Width <= len(layout[y])
	}
	if !isOnMap {
		return nil, fmt.Errorf("the hall %+v of map %s is empty or not all on its layout", *hall, metadata.MapType)
	}
	box := geo.NewPolygon(rectCorners(mergedRect{X: hall.X, Y: hall.Y, Width: hall.Width, Height: hall.Height})).Bounds()
	return &box, nil
}

// buildMap returns the map that metadata describes, with the blocks of its layout.
func buildMap(metadata *MapMetadata, layout string) *BaseMap {
	objects := make([]game_objects.GameObject, 0)
	grid := parseLayout(layout)

	// Create one block per merged rectangle of 'B' cells, in scan order
	for _, rect := range mergeCells(grid) {
		objects = append(objects, game_objects.NewBlockGameObject(blockID(rect), rectCorners(rect)))
	}

	// Convert spawn locations to pixel coordinates
	spawnLocations := make([]*Coords, len(metadata.SpawnLocations))
	for i, spawn := range metadata.SpawnLocations {
		spawnLocations[i] = &Coords{
			X: float64(spawn.X-metadata.Origin.X) * float64(constants.BlockSizeUnitPixels),
			Y: float64(spawn.Y-metadata.Origin.Y) * float64(constants.BlockSizeUnitPixels),
		}
	}

	// Convert origin to pixel coordinates
	originCoords := &Coords{
		X: float64(metadata.Origin.X) * float64(constants.BlockSizeUnitPixels),
		Y: float64(metadata.Origin.Y) * float64(constants.BlockSizeUnitPixels),
	}

	canvasSizeX, canvasSizeY := metadata.CanvasSizePx()
	built := NewBaseMap(metadata.MapName, metadata.Theme, objects, spawnLocations, int32(canvasSizeX), int32(canvasSizeY), originCoords) //nolint:gosec // G115: the sizes come from the game's own files
	sizeX, sizeY := metadata.SizePx()
	built.SizeX, built.SizeY = int32(sizeX), int32(sizeY) //nolint:gosec // G115: the sizes come from the game's own files
	built.layout = layoutRows(layout)
	built.Type = metadata.MapType
	if metadata.IDPrefix != "" {
		built.IDPrefix = metadata.IDPrefix + "-"
	}
	return built
}
