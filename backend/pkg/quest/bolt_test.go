package quest

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/types"
)

// clickAt clicks on a place, at a height of the enemy there, or on none for nil.
func (r *testRoom) clickAt(hero *Actor, x, y float64, height *float64) {
	r.t.Helper()
	r.act(hero, types.Action{Type: "click", X: x, Y: y, IsDown: true, Height: height})
}

// heightOf returns how high a bolt is drawn.
func heightOf(t testing.TB, bolt *Bolt) float64 {
	t.Helper()
	z, _ := bolt.GetStateValue(StateZ)
	height, ok := z.(float64)
	if !ok {
		t.Fatalf("the bolt has the height %v", z)
	}
	return height
}

// newHeights runs the room and returns the heights of the bolts that were not there before, in their order.
func (r *testRoom) newHeights(d time.Duration, known map[string]bool) []float64 {
	r.t.Helper()
	var heights []float64
	for range d / tick {
		r.run(tick)
		for _, bolt := range r.bolts() {
			if !known[bolt.GetID()] {
				known[bolt.GetID()] = true
				heights = append(heights, heightOf(r.t, bolt))
			}
		}
	}
	return heights
}

// AC2.2: the height of a bolt changes neither its way nor whom it hits nor where it ends. no e2e because it needs exact
// ticks; the browser test is that of AC1.1 in isometric.spec.js.
func TestBolt_Height_ChangesNoHit(t *testing.T) {
	t.Parallel()
	open := empty(80, 60)
	for _, tt := range []struct {
		name    string
		rows    []string
		enemyX  float64
		wantHit bool
		wantEnd float64 // For one that hits nobody
	}{
		{"an enemy", open, 600, true, 0},
		{"a wall", with(open, 35, 30, 'B'), 900, false, 700 - 5},
		{"the end of its range", open, 900, false, 400 + 360},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var first []string
			for _, height := range []float64{4, 18, 32} {
				room, hero := field(t, tt.rows, "E")
				enemy := room.enemy(0)
				room.settle(enemy, tt.enemyX, 610)
				enemy.stagger(time.Hour)
				room.put(hero, 400, 610)
				room.arm(hero, Bow)
				room.run(tick)
				room.clickAt(hero, 600, 610, &height)
				var ticks []string
				var bolt *Bolt
				for range 100 {
					room.run(tick)
					at := "none"
					if bolts := room.bolts(); len(bolts) > 0 {
						bolt = bolts[0]
						if got := heightOf(t, bolt); got != height {
							t.Fatalf("the bolt is drawn at %v, want %v", got, height)
						}
						at = fmt.Sprint(bolt.x, bolt.y, bolt.dx, bolt.dy)
					}
					ticks = append(ticks, fmt.Sprint(at, " ", enemy.health))
				}
				if bolt == nil || len(room.bolts()) != 0 {
					t.Fatal("no bolt flew and ended")
				}
				if isHit := enemy.health < Skeleton.MaxHealth; isHit != tt.wantHit {
					t.Errorf("at %v: the enemy is hit = %v, want %v", height, isHit, tt.wantHit)
				}
				if !tt.wantHit && math.Abs(bolt.x-tt.wantEnd) > 0.01 {
					t.Errorf("at %v: the bolt ends at %v, want %v", height, bolt.x, tt.wantEnd)
				}
				if first == nil {
					first = ticks
				} else if !slices.Equal(first, ticks) {
					t.Errorf("at %v the bolt does not fly and hit as at 4:\n%v\n%v", height, ticks, first)
				}
			}
		})
	}
}

// AC2.4: each bolt has the height of its own press, also if the next press comes before it is shot. no e2e because it
// needs exact ticks; the browser test is that of AC1.1 in isometric.spec.js.
func TestBolt_Height_IsThatOfItsPress(t *testing.T) {
	t.Parallel()
	// The real bow is busy for so long that it forgets a press in its wind-up
	quick := *Bow
	quick.Primary.Recovery = 40 * time.Millisecond
	head, feet := 30.0, 6.0
	armed := func(t *testing.T, weapon *Weapon) (*testRoom, *Actor) {
		t.Helper()
		room, hero, _ := against(t, "E", Bow, 200)
		if weapon != Bow {
			room.arm(hero, weapon)
			room.run(tick)
		}
		return room, hero
	}
	for _, tt := range []struct {
		name   string
		weapon *Weapon
		after  time.Duration // From the first click to the second
	}{
		{"in the wind-up", &quick, 100 * time.Millisecond},
		{"in the recovery", Bow, 400 * time.Millisecond},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, hero := armed(t, tt.weapon)
			known := make(map[string]bool)
			room.clickAt(hero, 600, 600, &head)
			heights := room.newHeights(tt.after, known)
			room.clickAt(hero, 600, 600, &feet)
			heights = append(heights, room.newHeights(time.Second, known)...)
			// The next one without a height has none of the last
			room.clickAt(hero, 600, 600, nil)
			heights = append(heights, room.newHeights(time.Second, known)...)
			room.key(hero, "SPACE", true)
			heights = append(heights, room.newHeights(time.Second, known)...)
			if want := []float64{head, feet, 18, 18}; !slices.Equal(heights, want) {
				t.Errorf("the arrows fly at %v, want %v", heights, want)
			}
		})
	}

	for skill, bolts := range map[string]int{"heavy": 1, "volley": 3, "firebolt": 1} {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			room, hero := armed(t, Bow)
			setRanks(hero, map[string]int{skill: 1})
			known := make(map[string]bool)
			room.act(hero, types.Action{Type: "skill", Target: skill, Height: &head})
			heights := room.newHeights(100*time.Millisecond, known)
			room.clickAt(hero, 600, 600, &feet)
			heights = append(heights, room.newHeights(time.Second, known)...)
			if want := slices.Repeat([]float64{head}, bolts); !slices.Equal(heights, want) {
				t.Errorf("the arrows fly at %v, want %v", heights, want)
			}
		})
	}
}

// The height of a skill has the limits that a click has (TestQuest_ClickHeight_IsLimited).
func TestBolt_Height_OfSkillIsLimited(t *testing.T) {
	t.Parallel()
	for height, want := range map[float64]float64{-5: 4, 0: 4, 1000: 32} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			t.Parallel()
			room, hero, _ := against(t, "E", Bow, 200)
			room.act(hero, types.Action{Type: "skill", Target: "heavy", Height: &height})
			if heights := room.newHeights(time.Second, make(map[string]bool)); !slices.Equal(heights, []float64{want}) {
				t.Errorf("the arrows fly at %v, want one at %v", heights, want)
			}
		})
	}
}

// The bolts of enemies fly at the middle of a body, also if the input of a controlled one has a height.
func TestBolt_Height_OfEnemies(t *testing.T) {
	t.Parallel()
	room, hero, archer := engaged(t, "A")
	height := 30.0
	room.clickAt(archer, hero.x, hero.y, &height)
	heights := room.newHeights(2*time.Second, make(map[string]bool))
	if len(heights) == 0 || slices.ContainsFunc(heights, func(z float64) bool { return z != 18 }) {
		t.Errorf("the bolts of an archer fly at %v, want 18", heights)
	}
}
