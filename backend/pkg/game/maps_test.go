package game

import (
	"errors"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/simclock"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Helpers of the tests that play on maps. Those of the map parser have their own in engine/game_maps.

// layout joins rows into layout text, one row per line.
func layout(rows ...string) string {
	return strings.Join(rows, "\n")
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

// blockPoints returns the points of every block in the map, in build order.
func blockPoints(t *testing.T, m *game_maps.BaseMap) [][]*geo.Point {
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
	data, err := os.ReadFile(path) //nolint:gosec // G304: test helper; callers pass the game's layout files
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

// loadMap loads the map of a metadata file, failing the test on error.
func loadMap(t *testing.T, path string) *game_maps.BaseMap {
	t.Helper()
	name := strings.TrimSuffix(filepath.Base(path), ".json")
	m, err := game_maps.NewCatalog(os.DirFS(filepath.Dir(path))).Load(game_maps.MapType(name))
	if err != nil {
		t.Fatalf("Load(%s): %v", path, err)
	}
	return m
}

// testMaps are the shipped map and two with more blocks, which only tests use.
var testMaps = []struct {
	dir, file string
}{
	{dir: "maps", file: "default.json"},
	{dir: "../engine/game_maps/testdata", file: "hourglass.json"},
	{dir: "../engine/game_maps/testdata", file: "tower_1.json"},
}

// A theme that the client does not know is drawn as its default one, so a typo
// in a map's file would go unnoticed
func TestShippedMaps_ThemeIsKnownToClient(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("../../../frontend"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("the game client is not next to the backend")
	}
	client, err := os.ReadFile("../../../frontend/public/RoomThemes.js")
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range metadata {
		if md.Theme == "" || !strings.Contains(string(client), "\n    "+md.Theme+": {") {
			t.Errorf("map %q has theme %q, which is not a key of ROOM_THEMES", md.MapName, md.Theme)
		}
	}
}

func TestShippedMaps_SpawnsAreClearAndAboveGround(t *testing.T) {
	t.Parallel()

	for _, tt := range testMaps {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			m := loadMap(t, filepath.Join(tt.dir, tt.file))
			blocks := blockPoints(t, m)
			for _, spawn := range m.GetRespawnLocations() {
				hasGround := false
				for _, points := range blocks {
					topLeft, bottomRight := points[0], points[2]
					// Distance from the spawn to the nearest point of the block
					dx := math.Max(0, math.Max(topLeft.X-spawn.X, spawn.X-bottomRight.X))
					dy := math.Max(0, math.Max(topLeft.Y-spawn.Y, spawn.Y-bottomRight.Y))
					if math.Hypot(dx, dy) < PlayerRadius {
						t.Errorf("a player spawning at (%v,%v) overlaps the block at (%v,%v)", spawn.X, spawn.Y, topLeft.X, topLeft.Y)
					}
					if dx == 0 && topLeft.Y > spawn.Y {
						hasGround = true
					}
				}
				if !hasGround {
					t.Errorf("no block below spawn (%v,%v)", spawn.X, spawn.Y)
				}
			}
		})
	}
}

// A player leaving one edge of the view reappears at the opposite one, and a block on an edge is
// solid past it up to the wrap line. A block on only one of two opposite edges would stop that
// wrap and leave a ledge out of sight.
func TestShippedLayouts_OppositeEdgesMatch(t *testing.T) {
	t.Parallel()

	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range metadata {
		t.Run(md.MapName, func(t *testing.T) {
			t.Parallel()
			// A layout larger than the view would put blocks in the wrap area, which
			// ViewLayout crops away
			grid := readLayoutGrid(t, filepath.Join("maps", md.LayoutFile))
			if len(grid) != md.ViewSize.Y {
				t.Fatalf("layout has %d rows, want %d", len(grid), md.ViewSize.Y)
			}
			for y, row := range grid {
				if len(row) != md.ViewSize.X {
					t.Fatalf("row %d has %d cells, want %d", y, len(row), md.ViewSize.X)
				}
			}
			rows, err := maps.ViewLayout(md)
			if err != nil {
				t.Fatal(err)
			}
			last, lastRow := md.ViewSize.X-1, md.ViewSize.Y-1
			check := func(x, y, oppositeX, oppositeY int) {
				t.Helper()
				cell, opposite := rows[y][x], rows[oppositeY][oppositeX]
				if (cell == 'B') != (opposite == 'B') {
					t.Errorf("column %d of row %d and column %d of row %d are on opposite edges, but only one is a block",
						x, y, oppositeX, oppositeY)
				}
			}
			for y := range md.ViewSize.Y {
				check(0, y, last, y)
			}
			for x := range md.ViewSize.X {
				check(x, 0, x, lastRow)
			}
		})
	}
}

func TestMap_ConcaveCorner_PlayerStopsAtWallAndFloor(t *testing.T) {
	t.Parallel()

	// A floor (row 2) meets a wall (column 4 or 0) in a concave corner. The
	// floor's top is y=40. The player (radius 20) starts 1 px inside both, falling
	// at the speed one 20 ms tick of gravity gives it and moving into the wall. It
	// must end up flush with both.
	tests := []struct {
		name   string
		rows   []string
		startX float64
		wantX  float64
		dir    float64
	}{
		{
			// The wall's left side is x=80.
			name:   "wall on the right",
			rows:   []string{"....B", "....B", "BBBBB"},
			startX: 61.0,
			wantX:  60.0,
			dir:    1,
		},
		{
			// The wall's right side is x=20.
			name:   "wall on the left",
			rows:   []string{"B....", "B....", "BBBBB"},
			startX: 39.0,
			wantX:  40.0,
			dir:    -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := loadMap(t, writeMap(t, layout(tt.rows...)))
			if got := len(blockPoints(t, m)); got != 2 {
				t.Fatalf("got %d blocks, want 2 (wall and floor)", got)
			}

			const startY, wantY = 21.0, 20.0
			clock := simclock.NewManualClock()
			player := NewPlayerGameObject(
				"player-1",
				"Player 1",
				func() (float64, float64) { return tt.startX, startY },
				func(x, y float64) (float64, float64) { return x, y },
				clock,
			)
			tick := 20 * time.Millisecond
			player.SetState(constants.StateDx, tt.dir*PlayerSpeedXMetersPerSec*constants.PxPerMeter)
			player.SetState(constants.StateDy, tick.Seconds()*PlayerGravityMetersPerSec2*constants.PxPerMeter)

			clock.Advance(tick)
			roomObjects := append(append([]game_objects.GameObject(nil), m.GetOrderedObjects()...), player)
			player.Handle(game_objects.NewGameEvent("room-1", game_objects.EventGameTick, nil, 1, nil), roomObjects)

			stateFloat := func(key string) float64 {
				t.Helper()
				value, ok := player.GetStateValue(key)
				if !ok {
					t.Fatalf("player has no %q state", key)
				}
				return value.(float64)
			}
			if x := stateFloat(constants.StateX); math.Abs(x-tt.wantX) > 1e-6 {
				t.Errorf("x = %v, want %v (stopped at the wall)", x, tt.wantX)
			}
			if dx := stateFloat(constants.StateDx); dx != 0 {
				t.Errorf("dx = %v, want 0 (stopped at the wall)", dx)
			}
			if dy := stateFloat(constants.StateDy); dy != 0 {
				t.Errorf("dy = %v, want 0 (landed on the floor)", dy)
			}
			if y := stateFloat(constants.StateY); math.Abs(y-wantY) > 1e-6 {
				t.Errorf("y = %v, want %v (held on the floor)", y, wantY)
			}
		})
	}
}

func TestShippedMaps_ViewLayout_MatchesLayoutFile(t *testing.T) {
	t.Parallel()
	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range metadata {
		t.Run(md.MapName, func(t *testing.T) {
			t.Parallel()
			rows, err := maps.ViewLayout(md)
			if err != nil {
				t.Fatal(err)
			}
			grid := readLayoutGrid(t, filepath.Join("maps", md.LayoutFile))
			if len(rows) != md.ViewSize.Y {
				t.Fatalf("got %d rows, want %d", len(rows), md.ViewSize.Y)
			}
			for y, row := range rows {
				if len(row) != md.ViewSize.X {
					t.Fatalf("row %d has %d cells, want %d", y, len(row), md.ViewSize.X)
				}
				for x := range row {
					if want := grid[y][x]; (row[x] == 'B') != want {
						t.Errorf("cell (%d, %d) = %q, want block %v", x, y, row[x], want)
					}
				}
			}
		})
	}
}

// A player that falls straight down from a spawn location lands on a block.
func TestShippedMaps_FallFromSpawnLandsOnBlock(t *testing.T) {
	t.Parallel()

	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range metadata {
		t.Run(md.MapName, func(t *testing.T) {
			t.Parallel()
			m, err := maps.Load(md.MapType)
			if err != nil {
				t.Fatal(err)
			}
			for _, spawn := range m.GetRespawnLocations() {
				// The top of the first block under the player's circle
				landY := math.Inf(1)
				for _, points := range blockPoints(t, m) {
					topLeft, bottomRight := points[0], points[2]
					if topLeft.X < spawn.X+PlayerRadius && bottomRight.X > spawn.X-PlayerRadius && topLeft.Y >= spawn.Y {
						landY = math.Min(landY, topLeft.Y)
					}
				}
				if math.IsInf(landY, 1) {
					t.Errorf("nothing under spawn (%v,%v)", spawn.X, spawn.Y)
				}
			}
		})
	}
}
