package movement

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"strings"
	"testing"

	"go-ws-server/pkg/engine/geo"
)

const radius = 14.0

func rect(left, top, right, bottom float64) *geo.Polygon {
	return geo.NewPolygon([]*geo.Point{{X: left, Y: top}, {X: right, Y: top}, {X: right, Y: bottom}, {X: left, Y: bottom}})
}

func TestSlide_TableDriven(t *testing.T) {
	t.Parallel()
	// A wall of two blocks that meet at y = 100, and a pocket closed on three sides
	wall := NewSolids([]*geo.Polygon{rect(200, 0, 220, 100), rect(200, 100, 220, 300)})
	pocket := NewSolids([]*geo.Polygon{rect(100, 0, 200, 20), rect(100, 60, 200, 80), rect(180, 20, 200, 60)})
	tests := []struct {
		name         string
		solids       *Solids
		x, y         float64
		moveX, moveY float64
		wantX, wantY float64
	}{
		{"free", wall, 50, 50, 30, 40, 80, 90},
		{"head on into a wall", wall, 150, 50, 100, 0, 200 - radius, 50},
		{"along a wall, over the seam of its blocks", wall, 150, 50, 100, 100, 200 - radius, 150},
		{"flush with a wall and along it", wall, 200 - radius, 50, 0, 120, 200 - radius, 170},
		{"away from a wall", wall, 200 - radius, 50, -10, 0, 190 - radius, 50},
		{"a move longer than the wall is thick", wall, 150, 50, 5000, 0, 200 - radius, 50},
		{"into a pocket", pocket, 120, 40, 500, 0, 180 - radius, 40},
	}
	for _, tt := range tests {
		// Not parallel: the cases share their solids
		t.Run(tt.name, func(t *testing.T) {
			x, y := tt.solids.Slide(tt.x, tt.y, radius, tt.moveX, tt.moveY)
			if math.Hypot(x-tt.wantX, y-tt.wantY) > 0.01 {
				t.Errorf("Slide() = (%v, %v), want (%v, %v)", x, y, tt.wantX, tt.wantY)
			}
		})
	}
}

// Whatever way a body goes, it is never left in a solid, and never gets out of a closed room.
func TestSlide_RandomMoves_StayInTheRoom(t *testing.T) {
	t.Parallel()
	solids := NewSolids([]*geo.Polygon{
		rect(0, 0, 400, 20), rect(0, 280, 400, 300), rect(0, 20, 20, 280), rect(380, 20, 400, 280),
		rect(100, 100, 140, 120), rect(140, 120, 160, 200), rect(250, 60, 270, 80), rect(300, 200, 380, 220),
	})
	random := rand.New(rand.NewSource(2)) //nolint:gosec // G404: the test needs repeatable draws
	x, y := 60.0, 60.0
	travelled := 0.0
	for i := range 20000 {
		angle, length := random.Float64()*2*math.Pi, random.Float64()*60
		nextX, nextY := solids.Slide(x, y, radius, length*math.Cos(angle), length*math.Sin(angle))
		travelled += math.Hypot(nextX-x, nextY-y)
		x, y = nextX, nextY
		if solids.Overlaps(x, y, radius-0.001) {
			t.Fatalf("move %d ends in a solid at (%v, %v)", i, x, y)
		}
		if x < 20 || x > 380 || y < 20 || y > 280 {
			t.Fatalf("move %d leaves the room: (%v, %v)", i, x, y)
		}
	}
	if travelled < 100000 {
		t.Errorf("the body moved %v px only: it was stuck", travelled)
	}
}

func TestSlide_StartsInASolid_IsPushedOut(t *testing.T) {
	t.Parallel()
	solids := NewSolids([]*geo.Polygon{rect(100, 100, 200, 200)})
	for _, start := range [][2]float64{{110, 150}, {100, 150}, {150, 195}, {95, 95}} {
		x, y := solids.Slide(start[0], start[1], radius, 0, 0)
		if solids.Overlaps(x, y, radius) {
			t.Errorf("from %v the body is still in the solid, at (%v, %v)", start, x, y)
		}
	}
}

func TestBlocks_WallBetween(t *testing.T) {
	t.Parallel()
	solids := NewSolids([]*geo.Polygon{rect(100, 100, 120, 200)})
	if !solids.Blocks(50, 150, 170, 150) {
		t.Error("the wall does not block the line through it")
	}
	if solids.Blocks(50, 50, 170, 50) || solids.Blocks(50, 150, 90, 150) {
		t.Error("the wall blocks a line that does not meet it")
	}
}

// slideCases is the file of cases that the client's copy of Slide (frontend/public/Movement.js) is tested with too.
const slideCases = "testdata/slide_cases.json"

// slideCase is a circle that moves among solids, each a polygon as a list of points [x, y].
type slideCase struct {
	Name   string         `json:"name"`
	Solids [][][2]float64 `json:"solids"`
	Radius float64        `json:"radius"`
	From   [2]float64     `json:"from"`
	Move   [2]float64     `json:"move"`
	Want   [2]float64     `json:"want"`
}

func (c slideCase) slide() (x, y float64) {
	shapes := make([]*geo.Polygon, len(c.Solids))
	for i, corners := range c.Solids {
		points := make([]*geo.Point, len(corners))
		for j, corner := range corners {
			points[j] = geo.NewPoint(corner[0], corner[1])
		}
		shapes[i] = geo.NewPolygon(points)
	}
	return NewSolids(shapes).Slide(c.From[0], c.From[1], c.Radius, c.Move[0], c.Move[1])
}

// AC1.3: the cases that the client has to slide to the same places. After a change of Slide, write the new places
// into the file with UPDATE_SLIDE_CASES=1, and see that the client's copy still gives them.
func TestSlide_SharedCases(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile(slideCases)
	if err != nil {
		t.Fatal(err)
	}
	var cases []slideCase
	if err := json.Unmarshal(file, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 20 {
		t.Fatalf("the file has %d cases only", len(cases))
	}
	isUpdate := os.Getenv("UPDATE_SLIDE_CASES") != ""
	for i, c := range cases {
		x, y := c.slide()
		if isUpdate {
			cases[i].Want = [2]float64{x, y}
		} else if math.Hypot(x-c.Want[0], y-c.Want[1]) > 0.01 {
			t.Errorf("%s: Slide() = (%v, %v), want %v", c.Name, x, y, c.Want)
		}
	}
	if !isUpdate {
		return
	}
	lines := make([]string, len(cases))
	for i, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		lines[i] = "  " + string(line)
	}
	if err := os.WriteFile(slideCases, []byte("[\n"+strings.Join(lines, ",\n")+"\n]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}
