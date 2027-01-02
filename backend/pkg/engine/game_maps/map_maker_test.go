package game_maps

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/geo"
)

// layout joins rows into layout text, one row per line.
func layout(rows ...string) string {
	return strings.Join(rows, "\n")
}

// rectFromPoints checks that points form an axis-aligned rectangle in the order
// top-left, top-right, bottom-right, bottom-left, with every coordinate a
// multiple of BlockSizeUnitPixels, and returns that rectangle in cell coordinates.
func rectFromPoints(t *testing.T, points []*geo.Point) mergedRect {
	t.Helper()
	if len(points) != 4 {
		t.Fatalf("block has %d points, want 4", len(points))
	}
	blockSize := constants.BlockSizeUnitPixels
	for _, p := range points {
		if math.Mod(p.X, blockSize) != 0 || math.Mod(p.Y, blockSize) != 0 {
			t.Fatalf("point (%v,%v) is not a multiple of %v", p.X, p.Y, blockSize)
		}
	}
	topLeft, topRight, bottomRight, bottomLeft := points[0], points[1], points[2], points[3]
	if topLeft.Y != topRight.Y || topRight.X != bottomRight.X ||
		bottomRight.Y != bottomLeft.Y || bottomLeft.X != topLeft.X {
		t.Fatalf("points %s do not form an axis-aligned rectangle", formatPoints(points))
	}
	if topLeft.X >= topRight.X || topLeft.Y >= bottomLeft.Y {
		t.Fatalf("points %s are not ordered top-left, top-right, bottom-right, bottom-left with positive size", formatPoints(points))
	}
	return mergedRect{
		X:      int(topLeft.X / blockSize),
		Y:      int(topLeft.Y / blockSize),
		Width:  int((topRight.X - topLeft.X) / blockSize),
		Height: int((bottomLeft.Y - topLeft.Y) / blockSize),
	}
}

func formatPoints(points []*geo.Point) string {
	parts := make([]string, len(points))
	for i, p := range points {
		parts[i] = "(" + formatFloat(p.X) + "," + formatFloat(p.Y) + ")"
	}
	return strings.Join(parts, " ")
}

func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// assertCoverage checks that every block cell of grid lies inside exactly one
// of rects and that no empty cell lies inside any.
func assertCoverage(t *testing.T, grid [][]bool, rects []mergedRect) {
	t.Helper()
	counts := make(map[[2]int]int)
	for _, r := range rects {
		for y := r.Y; y < r.Y+r.Height; y++ {
			for x := r.X; x < r.X+r.Width; x++ {
				if y >= len(grid) || x >= len(grid[y]) || !grid[y][x] {
					t.Errorf("rectangle %+v covers empty cell (%d,%d)", r, x, y)
				}
				counts[[2]int{x, y}]++
			}
		}
	}
	for y := range grid {
		for x := range grid[y] {
			if !grid[y][x] {
				continue
			}
			if n := counts[[2]int{x, y}]; n != 1 {
				t.Errorf("block cell (%d,%d) lies inside %d rectangles, want 1", x, y, n)
			}
		}
	}
}

// mergeCellsCases are the layouts both merge tests run: the table test checks
// the exact rectangles, and the coverage test checks the partition property.
var mergeCellsCases = []struct {
	name      string
	layout    string
	wantRects []mergedRect
	// wantCorners, when set, are the pixel corners of each rectangle in order
	wantCorners [][]*geo.Point
}{
	{
		name:      "2x2 square",
		layout:    layout("BB", "BB"),
		wantRects: []mergedRect{{X: 0, Y: 0, Width: 2, Height: 2}},
		wantCorners: [][]*geo.Point{
			{{X: 0, Y: 0}, {X: 40, Y: 0}, {X: 40, Y: 40}, {X: 0, Y: 40}},
		},
	},
	{
		name:      "row of 5",
		layout:    layout("BBBBB"),
		wantRects: []mergedRect{{X: 0, Y: 0, Width: 5, Height: 1}},
	},
	{
		name:   "L of 3",
		layout: layout("B.", "BB"),
		wantRects: []mergedRect{
			{X: 0, Y: 0, Width: 1, Height: 2},
			{X: 1, Y: 1, Width: 1, Height: 1},
		},
	},
	{
		name:   "diagonal pair",
		layout: layout("B.", ".B"),
		wantRects: []mergedRect{
			{X: 0, Y: 0, Width: 1, Height: 1},
			{X: 1, Y: 1, Width: 1, Height: 1},
		},
	},
	{
		name:   "3x3 ring",
		layout: layout("BBB", "B.B", "BBB"),
		wantRects: []mergedRect{
			{X: 0, Y: 0, Width: 3, Height: 1},
			{X: 0, Y: 1, Width: 1, Height: 2},
			{X: 2, Y: 1, Width: 1, Height: 2},
			{X: 1, Y: 2, Width: 1, Height: 1},
		},
	},
	{
		name:      "empty layout",
		layout:    layout("...", "..."),
		wantRects: []mergedRect{},
	},
	{
		name:   "rows of unequal length",
		layout: layout("BBB", "B", "BB", "....B", "BB.BB"),
		wantRects: []mergedRect{
			{X: 0, Y: 0, Width: 3, Height: 1},
			{X: 0, Y: 1, Width: 1, Height: 2},
			{X: 1, Y: 2, Width: 1, Height: 1},
			{X: 4, Y: 3, Width: 1, Height: 2},
			{X: 0, Y: 4, Width: 2, Height: 1},
			{X: 3, Y: 4, Width: 1, Height: 1},
		},
	},
	{
		name:   "spaces are empty",
		layout: layout("B B", "BBB"),
		wantRects: []mergedRect{
			{X: 0, Y: 0, Width: 1, Height: 2},
			{X: 2, Y: 0, Width: 1, Height: 2},
			{X: 1, Y: 1, Width: 1, Height: 1},
		},
	},
}

func TestMergeCells_TableDriven(t *testing.T) {
	t.Parallel()

	for _, tt := range mergeCellsCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := mergeCells(parseLayout(tt.layout))
			if !reflect.DeepEqual(got, tt.wantRects) {
				t.Errorf("mergeCells() = %+v, want %+v", got, tt.wantRects)
			}
			if tt.wantCorners == nil {
				return
			}
			if len(got) != len(tt.wantCorners) {
				t.Fatalf("got %d rectangles, want %d with corners", len(got), len(tt.wantCorners))
			}
			for i, r := range got {
				if corners := rectCorners(r); !reflect.DeepEqual(corners, tt.wantCorners[i]) {
					t.Errorf("rectCorners(%+v) = %s, want %s", r, formatPoints(corners), formatPoints(tt.wantCorners[i]))
				}
			}
		})
	}
}

func TestMergeCells_CoverageMatchesGrid(t *testing.T) {
	t.Parallel()

	layouts := make(map[string]string, len(mergeCellsCases))
	for _, tc := range mergeCellsCases {
		layouts[tc.name] = tc.layout
	}
	shipped, err := filepath.Glob(filepath.Join("../../quest/maps", "*_layout.txt"))
	if err != nil {
		t.Fatalf("glob shipped layouts: %v", err)
	}
	if len(shipped) == 0 {
		t.Fatal("found no shipped layouts under quest/maps/")
	}
	for _, path := range shipped {
		data, err := os.ReadFile(path) //nolint:gosec // G304: path is a layout file globbed from the game's maps
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		layouts["shipped "+filepath.Base(path)] = string(data)
	}

	for name, text := range layouts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			grid := parseLayout(text)
			rects := mergeCells(grid)
			assertCoverage(t, grid, rects)
			for _, r := range rects {
				if got := rectFromPoints(t, rectCorners(r)); got != r {
					t.Errorf("rectCorners(%+v) describes %+v", r, got)
				}
			}
		})
	}
}

// writeMap writes a map metadata file and its layout into a temp directory and
// returns the metadata file's path.
func writeMap(t *testing.T, layoutText string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "layout.txt"), []byte(layoutText), 0o600); err != nil {
		t.Fatalf("write layout: %v", err)
	}
	metadata := `{
  "map_name": "test",
  "layout_file": "layout.txt",
  "origin_index": {"x": 0, "y": 0},
  "spawn_indices": [{"x": 0, "y": 0}],
  "view_size": {"x": 10, "y": 10}
}`
	path := filepath.Join(dir, "map.json")
	if err := os.WriteFile(path, []byte(metadata), 0o600); err != nil {
		t.Fatalf("write metadata: %v", err)
	}
	return path
}

// loadMap loads the map of a metadata file, failing the test on error.
func loadMap(t *testing.T, path string) *BaseMap {
	t.Helper()
	name := strings.TrimSuffix(filepath.Base(path), ".json")
	m, err := NewCatalog(os.DirFS(filepath.Dir(path))).Load(MapType(name))
	if err != nil {
		t.Fatalf("Load(%s): %v", path, err)
	}
	return m
}

// blockPoints returns the points of every block in the map, in build order.
func blockPoints(t *testing.T, m *BaseMap) [][]*geo.Point {
	t.Helper()
	var blocks [][]*geo.Point
	for _, obj := range m.GetOrderedObjects() {
		if obj.GetObjectType() != constants.ObjectTypeBlock {
			continue
		}
		points, ok := obj.GetStateValue(constants.StatePoints)
		if !ok {
			t.Fatalf("block %s has no points", obj.GetID())
		}
		blocks = append(blocks, points.([]*geo.Point))
	}
	return blocks
}

// readLayoutGrid reads a layout file into a block grid, independently of
// parseLayout: one row per non-blank line, 'B' is a block, anything else is empty.
func readLayoutGrid(t *testing.T, path string) [][]bool {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: test helper; callers pass layout files of the game or from testdata
	if err != nil {
		t.Fatalf("read layout %s: %v", path, err)
	}
	var grid [][]bool
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		row := make([]bool, len(line))
		for i := range line {
			row[i] = line[i] == 'B'
		}
		grid = append(grid, row)
	}
	return grid
}

func TestCatalogLoad_SingleCell_OneBlockMatchesCellCorners(t *testing.T) {
	t.Parallel()

	m := loadMap(t, writeMap(t, layout("....", "....", "....", "..B.")))

	blocks := blockPoints(t, m)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	want := []*geo.Point{{X: 40, Y: 60}, {X: 60, Y: 60}, {X: 60, Y: 80}, {X: 40, Y: 80}}
	if !reflect.DeepEqual(blocks[0], want) {
		t.Errorf("block points = %s, want %s", formatPoints(blocks[0]), formatPoints(want))
	}
}

func TestCatalogLoad_SameLayout_DeterministicBlockOrder(t *testing.T) {
	t.Parallel()

	path := filepath.Join("testdata", "tower_1.json")
	first := blockPoints(t, loadMap(t, path))
	second := blockPoints(t, loadMap(t, path))

	if len(first) < 2 {
		t.Fatalf("got %d blocks, want several to compare order", len(first))
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("block points differ between loads of %s", path)
	}
}

func TestCatalogLoad_TestMaps_BlockIDsStableAndUnique(t *testing.T) {
	t.Parallel()

	for _, tt := range testMaps {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			ids := func() []string {
				var ids []string
				for _, object := range loadMap(t, filepath.Join(tt.dir, tt.file)).GetOrderedObjects() {
					ids = append(ids, object.GetID())
				}
				return ids
			}
			first, second := ids(), ids()
			if !reflect.DeepEqual(first, second) {
				t.Errorf("block IDs of two loads differ: %v and %v", first, second)
			}
			seen := make(map[string]bool)
			for _, id := range first {
				if seen[id] {
					t.Errorf("block ID %s is given twice", id)
				}
				seen[id] = true
			}
			if len(first) != tt.wantBlocks {
				t.Errorf("got %d block IDs, want %d", len(first), tt.wantBlocks)
			}
		})
	}
}

func TestCatalogLoad_BlockID_NamesTopLeftCell(t *testing.T) {
	t.Parallel()

	objects := loadMap(t, writeMap(t, layout("....", "..BB", "..BB", "...."))).GetOrderedObjects()
	if len(objects) != 1 || objects[0].GetID() != "block-2-1" {
		t.Errorf("objects = %v, want one with ID block-2-1", objects)
	}
}

// testMaps are a shipped map and two with more blocks, which only tests use.
var testMaps = []struct {
	dir, file  string
	wantBlocks int
}{
	{dir: "../../quest/maps", file: "arena.json", wantBlocks: 12},
	{dir: "testdata", file: "hourglass.json", wantBlocks: 18},
	{dir: "testdata", file: "tower_1.json", wantBlocks: 19},
}

func TestCatalogLoad_TestMaps_MergedBlockCounts(t *testing.T) {
	t.Parallel()

	for _, tt := range testMaps {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			m := loadMap(t, filepath.Join(tt.dir, tt.file))
			if got := len(blockPoints(t, m)); got != tt.wantBlocks {
				t.Errorf("got %d blocks, want %d", got, tt.wantBlocks)
			}
		})
	}
}

func TestCatalogLoad_TestMaps_SolidAreaUnchanged(t *testing.T) {
	t.Parallel()

	for _, tt := range testMaps {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			m := loadMap(t, filepath.Join(tt.dir, tt.file))
			layoutName := strings.TrimSuffix(tt.file, ".json") + "_layout.txt"
			grid := readLayoutGrid(t, filepath.Join(tt.dir, layoutName))

			var rects []mergedRect
			for _, points := range blockPoints(t, m) {
				rects = append(rects, rectFromPoints(t, points))
			}
			assertCoverage(t, grid, rects)
		})
	}
}

// The view starts at the origin, and past the layout's edge it is open space
func TestViewLayout_OriginAndSize_CropsAndPads(t *testing.T) {
	t.Parallel()
	// Row 13 of the layout starts with "B.......BBBBB", and row 14 has no block there. Row 29, the
	// last, ends in blocks
	md := &MapMetadata{
		LayoutFile: "tower_1_layout.txt",
		Origin:     LayoutIndex{X: 6, Y: 13},
		ViewSize:   ViewSize{X: 4, Y: 2},
	}
	catalog := NewCatalog(os.DirFS("testdata"))
	rows, err := catalog.ViewLayout(md)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"..BB", "...."}; !reflect.DeepEqual(rows, want) {
		t.Errorf("got %q, want %q", rows, want)
	}

	md.Origin = LayoutIndex{X: 38, Y: 29}
	rows, err = catalog.ViewLayout(md)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"BB..", "...."}; !reflect.DeepEqual(rows, want) {
		t.Errorf("past the edge: got %q, want %q", rows, want)
	}
}

// Any character of a layout that is not a block is open space in its view
func TestViewLayout_OtherCharacters_OpenSpace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "layout.txt"), []byte(layout("x.B?C", "BBxBC")), 0o600); err != nil {
		t.Fatal(err)
	}
	md := &MapMetadata{LayoutFile: "layout.txt", ViewSize: ViewSize{X: 5, Y: 2}}
	rows, err := NewCatalog(os.DirFS(dir)).ViewLayout(md)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"..B..", "BB.B."}; !reflect.DeepEqual(rows, want) {
		t.Errorf("got %q, want %q", rows, want)
	}
}

// A map with a screen size is larger than the canvas, which shows a part of it.
func TestCatalogLoad_ScreenSize_MapLargerThanCanvas(t *testing.T) {
	t.Parallel()
	load := func(extra string) (*BaseMap, *MapMetadata) {
		catalog := NewCatalog(fstest.MapFS{
			"big.json": {Data: []byte(`{"map_name": "Big", "layout_file": "big.txt", "view_size": {"x": 50, "y": 40}` + extra + `}`)},
			"big.txt":  {Data: []byte("BB\n.E\nE.")},
		})
		m, err := catalog.Load("big")
		if err != nil {
			t.Fatal(err)
		}
		metadata, err := catalog.Metadata()
		if err != nil {
			t.Fatal(err)
		}
		return m, metadata[0]
	}

	for _, tt := range []struct {
		name, extra  string
		wantX, wantY int
	}{
		{"with a screen size", `, "screen_size": {"x": 20, "y": 15}`, 400, 300},
		{"without one", "", 1000, 800},
	} {
		m, md := load(tt.extra)
		if x, y := m.GetSize(); x != 1000 || y != 800 {
			t.Errorf("%s: map size = %d, %d, want 1000, 800", tt.name, x, y)
		}
		if x, y := m.GetCanvasSize(); x != tt.wantX || y != tt.wantY {
			t.Errorf("%s: canvas size = %d, %d, want %d, %d", tt.name, x, y, tt.wantX, tt.wantY)
		}
		if x, y := md.CanvasSizePx(); x != tt.wantX || y != tt.wantY {
			t.Errorf("%s: canvas size of the metadata = %d, %d, want %d, %d", tt.name, x, y, tt.wantX, tt.wantY)
		}
	}
}

// The maps come by their order, and those of the same order by name.
func TestCatalogMetadata_Order(t *testing.T) {
	t.Parallel()
	catalog := NewCatalog(fstest.MapFS{
		"a.json": {Data: []byte(`{"order": 2}`)},
		"b.json": {Data: []byte(`{"order": 1}`)},
		"c.json": {Data: []byte(`{"order": 2}`)},
		"d.json": {Data: []byte(`{}`)},
	})
	names, err := catalog.Names()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"d", "b", "a", "c"}; !slices.Equal(names, want) {
		t.Errorf("the maps come as %v, want %v", names, want)
	}
}

func TestGetMarks_CellsOfTheCharacter(t *testing.T) {
	t.Parallel()
	m := loadMap(t, writeMap(t, layout("BE..", "", "..C.", "E..E")))
	want := []Mark{
		{Column: 1, Row: 0, Center: Coords{X: 30, Y: 10}},
		{Column: 0, Row: 2, Center: Coords{X: 10, Y: 50}},
		{Column: 3, Row: 2, Center: Coords{X: 70, Y: 50}},
	}
	if got := m.GetMarks('E'); !reflect.DeepEqual(got, want) {
		t.Errorf("GetMarks('E') = %v, want %v", got, want)
	}
	if got := m.GetMarks('Z'); len(got) != 0 {
		t.Errorf("GetMarks('Z') = %v, want none", got)
	}
}

// passageCatalog has three maps in a row, of which the last leads nowhere but back, and one apart.
func passageCatalog(cPassages string) *Catalog {
	metadata := func(order int, passages string) *fstest.MapFile {
		return &fstest.MapFile{Data: fmt.Appendf(nil, `{"map_name": "Map %d", "order": %d, "layout_file": "a.txt", "view_size": {"x": 4, "y": 3},
			"id_prefix": "", "passages": [%s]}`, order, order, passages)}
	}
	return NewCatalog(fstest.MapFS{
		"a.txt":  {Data: []byte("BBBB\nB..B\nBBBB\n")},
		"a.json": metadata(2, `{"id": "ab", "cell": {"x": 1, "y": 1}, "to": {"map": "b", "passage": "ba"}, "arrival": {"x": 2, "y": 1}}`),
		"b.json": metadata(1, `{"id": "ba", "to": {"map": "a", "passage": "ab"}}, {"id": "bc", "to": {"map": "c", "passage": "cb"}}`),
		"c.json": metadata(3, cPassages),
		"d.json": metadata(4, ""),
	})
}

func TestCatalog_Zones(t *testing.T) {
	t.Parallel()
	catalog := passageCatalog(`{"id": "cb", "to": {"map": "b", "passage": "bc"}}`)
	for first, want := range map[MapType][]MapType{"a": {"a", "b", "c"}, "b": {"b", "a", "c"}, "c": {"c", "b", "a"}, "d": {"d"}} {
		got, err := catalog.Zones(first)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("the zones from %s are %v, %v, want %v", first, got, err, want)
		}
	}
	if first, err := catalog.First(); err != nil || first != "b" {
		t.Errorf("the first map is %q, %v, want b", first, err)
	}
	loaded, err := catalog.Load("a")
	if err != nil {
		t.Fatal(err)
	}
	want := Passage{ID: "ab", Center: Coords{30, 30}, Arrival: Coords{50, 30}, ToMap: "b", ToPassage: "ba", ToName: "Map 1"}
	if got := loaded.GetPassages(); len(got) != 1 || got[0] != want {
		t.Errorf("the passages are %+v, want %+v", got, want)
	}
}

func TestCatalog_Load_PassageToNowhere(t *testing.T) {
	t.Parallel()
	if _, err := passageCatalog("").Load("b"); err == nil || !strings.Contains(err.Error(), `"cb"`) {
		t.Errorf("a passage to one that the other map does not have gives the error %v", err)
	}
	if _, err := passageCatalog(`{"id": "cb", "to": {"map": "x", "passage": "y"}}`).Load("c"); err == nil || !strings.Contains(err.Error(), "map c") {
		t.Errorf("a passage to a map that does not exist gives the error %v", err)
	}
}

// The gates of a map have the corners of their cells and the middle of the cell of their lever. AC3.3: one that opens as a
// boss falls has that in place of the lever, and never both or neither.
func TestBuildGates(t *testing.T) {
	t.Parallel()
	gates := func(gates string) ([]Gate, error) {
		m, err := NewCatalog(fstest.MapFS{
			"hall.json": {Data: []byte(`{"layout_file": "hall.txt", "view_size": {"x": 6, "y": 3}, "spawn_indices": [{"x": 1, "y": 1}], "gates": [` + gates + `]}`)},
			"hall.txt":  {Data: []byte(layout("......", "BB..BB", "......"))},
		}).Load("hall")
		if err != nil {
			return nil, err
		}
		return m.GetGates(), nil
	}
	got, err := gates(`{"id": "a", "cells": [{"x": 3, "y": 1}, {"x": 2, "y": 1}], "lever": {"x": 1, "y": 2}}, {"id": "b", "cells": [{"x": 0, "y": 0}], "boss": "warden"}`)
	want := []Gate{
		{ID: "a", Corners: []*geo.Point{{X: 40, Y: 20}, {X: 80, Y: 20}, {X: 80, Y: 40}, {X: 40, Y: 40}}, Lever: &Coords{X: 30, Y: 50}},
		{ID: "b", Corners: []*geo.Point{{X: 0, Y: 0}, {X: 20, Y: 0}, {X: 20, Y: 20}, {X: 0, Y: 20}}, Boss: "warden"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the gates are %+v, %v, want %+v", got, err, want)
	}
	for name, tt := range map[string]struct{ gates, want string }{
		"no ID":          {`{"cells": [{"x": 2, "y": 1}], "lever": {"x": 1, "y": 0}}`, "ID"},
		"one ID twice":   {`{"id": "a", "cells": [{"x": 2, "y": 1}], "lever": {"x": 1, "y": 0}}, {"id": "a", "cells": [{"x": 3, "y": 1}], "lever": {"x": 1, "y": 0}}`, "ID"},
		"no cells":       {`{"id": "a", "lever": {"x": 1, "y": 0}}`, "no cells"},
		"in a block":     {`{"id": "a", "cells": [{"x": 1, "y": 1}], "lever": {"x": 1, "y": 0}}`, "no open one"},
		"off the layout": {`{"id": "a", "cells": [{"x": 6, "y": 0}], "lever": {"x": 1, "y": 0}}`, "no open one"},
		"no rectangle":   {`{"id": "a", "cells": [{"x": 2, "y": 1}, {"x": 3, "y": 1}, {"x": 2, "y": 0}], "lever": {"x": 1, "y": 0}}`, "rectangle"},
		"lever in block": {`{"id": "a", "cells": [{"x": 2, "y": 1}], "lever": {"x": 1, "y": 1}}`, "lever"},
		"lever and boss": {`{"id": "a", "cells": [{"x": 2, "y": 1}], "lever": {"x": 1, "y": 0}, "boss": "warden"}`, "either a lever or a boss"},
		"neither":        {`{"id": "a", "cells": [{"x": 2, "y": 1}]}`, "either a lever or a boss"},
		"lever in gate":  {`{"id": "a", "cells": [{"x": 2, "y": 1}], "lever": {"x": 2, "y": 1}}`, "lever"},
	} {
		if _, err := gates(tt.gates); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: the error is %v, want one with %q", name, err, tt.want)
		}
	}
}

// The hall of a map is the box of its cells, which must all be on the layout.
func TestCatalogLoad_Hall(t *testing.T) {
	t.Parallel()
	hall := func(hall string) (*geo.Box, error) {
		m, err := NewCatalog(fstest.MapFS{
			"hall.json": {Data: []byte(`{"layout_file": "hall.txt", "view_size": {"x": 6, "y": 3}, "spawn_indices": [{"x": 1, "y": 1}]` + hall + `}`)},
			"hall.txt":  {Data: []byte(layout("......", "BB..BB", "......"))},
		}).Load("hall")
		if err != nil {
			return nil, err
		}
		return m.GetHall(), nil
	}
	if got, err := hall(``); err != nil || got != nil {
		t.Errorf("a map without a hall has %v, %v", got, err)
	}
	want := geo.Box{Left: 20, Top: 20, Right: 120, Bottom: 60}
	if got, err := hall(`, "hall": {"x": 1, "y": 1, "width": 5, "height": 2}`); err != nil || got == nil || *got != want {
		t.Errorf("the hall is %v, %v, want %v", got, err, want)
	}
	for name, metadata := range map[string]string{
		"no size":         `{"x": 1, "y": 1}`,
		"too wide":        `{"x": 1, "y": 1, "width": 6, "height": 2}`,
		"too high":        `{"x": 1, "y": 1, "width": 5, "height": 3}`,
		"left of the map": `{"x": -1, "y": 1, "width": 5, "height": 2}`,
	} {
		if _, err := hall(`, "hall": ` + metadata); err == nil || !strings.Contains(err.Error(), "hall") {
			t.Errorf("%s: the error is %v, want one about the hall", name, err)
		}
	}
}
