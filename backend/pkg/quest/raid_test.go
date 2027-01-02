package quest

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine/types"
)

// raiders returns an open field with marauders at some places, which are their homes, and a hero at another
// one that never dies.
func raiders(t *testing.T, hero place, homes ...place) (*testRoom, *Actor, []*Actor) {
	t.Helper()
	cells := ""
	for range homes {
		cells += "M"
	}
	room, ann := field(t, empty(60, 40), cells)
	ann.health = 1 << 30
	room.put(ann, hero.x, hero.y)
	enemies := make([]*Actor, len(homes))
	for i, home := range homes {
		enemies[i] = room.enemy(i)
		room.settle(enemies[i], home.x, home.y)
	}
	return room, ann, enemies
}

// AC3.2: three share out the sides of a hero, and one alone comes straight.
func TestMarauder_Group_ComesFromAllSides(t *testing.T) {
	t.Parallel()
	for _, homes := range [][]place{
		{{380, 370}, {380, 400}, {380, 430}},
		{{840, 370}, {840, 400}, {840, 430}}, // Where the directions go from π to -π
		{{570, 180}, {600, 180}, {630, 180}},
		{{380, 400}, {410, 400}, {440, 400}}, // One behind the other
		{{450, 400}, {380, 400}, {360, 440}},
	} {
		room, hero, enemies := raiders(t, place{610, 400}, homes...)
		from := make(map[*Actor]float64)
		for range 5 * time.Second / tick {
			room.run(tick)
			for _, enemy := range enemies {
				if _, exists := from[enemy]; !exists && enemy.swing() == SwingWindup {
					from[enemy] = math.Atan2(enemy.y-hero.y, enemy.x-hero.x)
				}
			}
		}
		if len(from) != 3 {
			t.Errorf("from %v: only %d of 3 attack", homes, len(from))
		}
		for a, atA := range from {
			for b, atB := range from {
				if apart := math.Abs(math.Remainder(atA-atB, 2*math.Pi)); a != b && apart < math.Pi/3-1e-9 {
					t.Errorf("from %v: two attack from sides %v degrees apart", homes, apart*180/math.Pi)
				}
			}
		}
	}

	room, hero, enemies := raiders(t, place{610, 400}, place{400, 330})
	straight := math.Atan2(70, 210)
	took := time.Duration(0)
	for ; enemies[0].swing() == "" && took < 5*time.Second; took += tick {
		room.run(tick)
		if off := (enemies[0].x-400)*math.Sin(straight) - (enemies[0].y-330)*math.Cos(straight); math.Abs(off) > 1e-6 {
			t.Fatalf("one alone is %v px beside the straight way", off)
		}
	}
	want := time.Duration((math.Hypot(210, 70) - 44) / Marauder.SpeedPxPerSec * float64(time.Second))
	if took < want || took > want+3*tick || hero.x != 610 {
		t.Errorf("one alone attacks after %v, want about %v", took, want)
	}
}

// One whose side is in a wall does not wait for it.
func TestMarauder_SideInAWall_ComesFromAnotherOne(t *testing.T) {
	t.Parallel()
	rows := empty(60, 40)
	for x := 10; x < 50; x++ {
		rows = with(rows, x, 15, 'B') // Down to y = 320
	}
	room, hero := field(t, rows, "MMM")
	hero.health = 1 << 30
	room.put(hero, 600, 320+Hero.RadiusPx)
	attacked := make(map[*Actor]bool)
	for i := range 3 {
		room.settle(room.enemy(i), 560+40*float64(i), 500)
	}
	for range patience / tick {
		room.run(tick)
		for i := range 3 {
			attacked[room.enemy(i)] = attacked[room.enemy(i)] || room.enemy(i).swing() == SwingWindup
			room.checkFree(room.enemy(i))
		}
	}
	for enemy, has := range attacked {
		if !has {
			t.Errorf("%s has not attacked a hero at a wall for %v", enemy.GetID(), patience)
		}
	}
}

// One that cannot get to its side of a hero attacks from where it is, after 3.5 s near the hero.
func TestMarauder_KeptFromItsSide_AttacksAfterItsPatience(t *testing.T) {
	t.Parallel()
	room, _, enemies := raiders(t, place{600, 400}, place{500, 400}, place{700, 400})
	enemy := enemies[0]
	room.run(2 * tick)
	if !enemy.brain.hasSide {
		t.Fatal("it has no side")
	}
	for near := 2 * tick; enemy.swing() == ""; near += tick {
		if near > patience+5*tick {
			t.Fatalf("it has not attacked after %v", near)
		}
		// Within its reach, and always 2 rad from its side, which is more than strikeWithinRad
		at := enemy.brain.side + 2
		room.put(enemy, 600+40*math.Cos(at), 400+40*math.Sin(at))
		room.run(tick)
		if enemy.swing() != "" && near < patience-2*tick {
			t.Fatalf("it attacks after %v, want not before %v", near, patience)
		}
	}
}

// AC3.3
func TestMarauder_MovingHero_StillAttacks(t *testing.T) {
	t.Parallel()
	const radius = 50.0
	for _, turns := range []float64{1, -1} {
		for start := range 8 {
			name := fmt.Sprintf("turns %v from %d/8", turns, start)
			room, hero, enemies := raiders(t, place{600, 400}, place{420, 370}, place{420, 400}, place{420, 430})
			near, attacks := make(map[*Actor]time.Duration), make(map[*Actor]time.Duration)
			angle := float64(start) * math.Pi / 4
			for now := time.Duration(0); now < 12*time.Second; now += tick {
				angle += turns * Hero.SpeedPxPerSec * tick.Seconds() / radius
				room.put(hero, 600+radius*math.Cos(angle), 400+radius*math.Sin(angle))
				room.run(tick)
				for _, enemy := range enemies {
					if _, exists := near[enemy]; !exists && enemy.distanceTo(hero.x, hero.y) <= 100 {
						near[enemy] = now
					}
					if _, exists := attacks[enemy]; !exists && enemy.swing() == SwingWindup {
						attacks[enemy] = now
					}
				}
			}
			for _, enemy := range enemies {
				at, attacked := attacks[enemy]
				if after := at - near[enemy]; !attacked || after > 6*time.Second {
					t.Errorf("%s: %s attacks: %v, %v after it was near", name, enemy.GetID(), attacked, after)
				}
			}
		}
	}
}

// AC3.4
func TestMarauder_StepsBack(t *testing.T) {
	t.Parallel()
	room, hero, enemies := raiders(t, place{600, 400}, place{450, 420})
	enemy := enemies[0]
	for attack := range 4 {
		room.untilSwing(enemy, SwingRecovery)
		room.untilSwing(enemy, "")
		farthest, back := 0.0, 0
		for range 1000 {
			before := enemy.distanceTo(hero.x, hero.y)
			room.run(tick)
			if enemy.swing() != "" {
				break
			}
			if now := enemy.distanceTo(hero.x, hero.y); now > before {
				farthest = now
				back++
				if off := math.Remainder(enemy.dir-math.Atan2(hero.y-enemy.y, hero.x-enemy.x), 2*math.Pi); math.Abs(off) > 1e-6 {
					t.Fatalf("after attack %d it looks %v beside the hero", attack, off)
				}
			}
		}
		if farthest <= 62 || time.Duration(back)*tick != 700*time.Millisecond {
			t.Errorf("after attack %d it goes back for %v to %v px, want 700 ms and more than 62", attack, time.Duration(back)*tick, farthest)
		}
	}

	// With a wall behind it, up to x = 400
	rows := empty(60, 40)
	for y := 10; y < 30; y++ {
		rows = with(rows, 19, y, 'B')
	}
	for _, y := range []float64{400, 420} {
		room, hero = field(t, rows, "M")
		hero.health = 1 << 30
		enemy = room.enemy(0)
		room.settle(enemy, 416, 400)
		room.put(hero, 416+36, y)
		room.untilSwing(enemy, SwingRecovery)
		room.untilSwing(enemy, "")
		waited := time.Duration(0)
		for ; enemy.swing() == "" && waited < time.Second; waited += tick {
			room.run(tick)
		}
		if waited >= 200*time.Millisecond {
			t.Errorf("hero at y = %v: with a wall behind it it attacks after %v, want well before 700 ms", y, waited)
		}
	}
}

// AC3.6: what one does about a hero ends with its death, and with a reset, after which the game is as new.
func TestMarauder_Reset_ForgetsAll(t *testing.T) {
	t.Parallel()
	forgotten := func(b *brain) bool {
		return b.target == nil && len(b.way) == 0 && !b.hasSide && b.near == 0 && !b.hasAttacked && b.backUntil.IsZero()
	}
	// The hero, which never dies, is at a place all the time
	play := func(room *testRoom, ticks int, at place) []map[string]interface{} {
		var states []map[string]interface{}
		for range ticks {
			hero := room.rules.actors[len(room.rules.actors)-1]
			hero.health = 1 << 30
			room.put(hero, at.x, at.y)
			room.run(tick)
			for i := range 2 {
				states = append(states, room.timelessState(room.enemy(i)))
			}
		}
		return states
	}
	fresh := func() *testRoom {
		room, _ := field(t, pocket(), "MM")
		room.settle(room.enemy(0), 450, 390)
		room.settle(room.enemy(1), 450, 430)
		for i := range 2 {
			room.enemy(i).live(room.enemy(i).x, room.enemy(i).y)
		}
		return room
	}
	inFront, behind := place{300, 410}, place{570, 410}
	for _, tt := range []struct {
		name  string
		until func(b *brain, now time.Time) bool
	}{
		{"on its way", func(b *brain, _ time.Time) bool { return len(b.way) > 0 }},
		{"with a side", func(b *brain, _ time.Time) bool { return b.hasSide }},
		{"in its attack", func(b *brain, _ time.Time) bool { return b.hasAttacked }},
		{"stepping back", func(b *brain, now time.Time) bool { return now.Before(b.backUntil) }},
	} {
		for _, end := range []string{"death", "reset"} {
			name := tt.name + ", " + end
			room := fresh()
			enemy := room.enemy(0)
			play(room, 2, inFront)
			for i := 0; !tt.until(enemy.brain, room.clock.Now()); i++ {
				if i > 500 {
					t.Fatalf("%s: it never is", name)
				}
				play(room, 1, behind)
			}
			if end == "death" {
				enemy.health = 0
				if room.run(tick); !enemy.dead || !forgotten(enemy.brain) {
					t.Errorf("%s: it still has %+v", name, enemy.brain)
				}
				room.put(room.rules.actors[2], 60, 700)
				if room.run(Marauder.Respawn + 2*tick); enemy.dead || !forgotten(enemy.brain) || enemy.x != 450 || enemy.y != 390 {
					t.Errorf("%s: back to life at (%v, %v) it has %+v", name, enemy.x, enemy.y, enemy.brain)
				}
				continue
			}
			room.rules.Reset()
			if !forgotten(enemy.brain) {
				t.Errorf("%s: it still has %+v", name, enemy.brain)
			}
			game := func(room *testRoom) []map[string]interface{} {
				return append(play(room, 2, inFront), play(room, 300, behind)...)
			}
			if !reflect.DeepEqual(game(room), game(fresh())) {
				t.Errorf("%s: the game after it is another one than that of a new room", name)
			}
		}
	}
}

// A marauder follows no inputs, even if some reach it.
func TestMarauder_Inputs_DoNothing(t *testing.T) {
	t.Parallel()
	played := func(sends bool) []map[string]interface{} {
		room, _, enemies := raiders(t, place{600, 400}, place{400, 400})
		var states []map[string]interface{}
		for range 200 {
			if sends {
				room.key(enemies[0], "W", true)
				room.act(enemies[0], types.Action{Type: "direction", Direction: 2})
			}
			room.run(tick)
			states = append(states, enemies[0].GetState())
		}
		if room.rules.Controls(enemies[0]) || !room.rules.Controls(room.rules.actors[1]) {
			t.Error("a marauder can be controlled, or a hero cannot")
		}
		return states
	}
	if !reflect.DeepEqual(played(true), played(false)) {
		t.Error("inputs change what a marauder does")
	}
}

// Struck from out of its sight, it goes to where the hero is, and not to where the bolt came from.
func TestMarauder_StruckFromAfar_GoesToTheHero(t *testing.T) {
	t.Parallel()
	room, hero, enemies := raiders(t, place{700, 400}, place{400, 400})
	room.run(tick)
	room.rules.harm(hero, enemies[0], 1, 700, 400)
	room.put(hero, 700, 600)
	room.run(time.Second)
	if enemies[0].brain.target != hero || enemies[0].y < 440 {
		t.Errorf("it is at (%v, %v), want on its way to the hero at (700, 600)", enemies[0].x, enemies[0].y)
	}
}
