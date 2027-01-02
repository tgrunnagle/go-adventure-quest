package quest

import (
	"math"
	"testing"
	"time"

	"go-ws-server/pkg/engine/types"
)

// realWeaponsInOrder are the IDs of the weapons in realWeapons.
var realWeaponsInOrder = []string{"sword", "longsword", "greatsword", "mace", "bow"}

// drawsLeast and drawsMost are random sources that always give the one end of a range.
func drawsLeast(int) int  { return 0 }
func drawsMost(n int) int { return n - 1 }

// AC1.1: what a strike with each weapon does, as the table says and as it happens. no e2e because it needs exact ticks.
func TestWeapon_Numbers(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		weapon           string
		damage           DamageRange
		windup, recovery time.Duration
		length, halfArc  float64 // The length is the reach of a sweep or the range of a bolt
		stamina          int
	}{
		{"sword", DamageRange{22, 28}, 140 * ms, 260 * ms, 34, 1.05, 15},
		{"longsword", DamageRange{34, 56}, 240 * ms, 460 * ms, 46, 1.05, 26},
		{"greatsword", DamageRange{50, 90}, 350 * ms, 650 * ms, 60, 1.3, 38},
		{"mace", DamageRange{70, 100}, 420 * ms, 780 * ms, 50, 1.2, 46},
		{"bow", DamageRange{12, 18}, 250 * ms, 350 * ms, 360, 0, 12},
	} {
		weapon := realWeapons[tt.weapon]
		// strike lets a hero strike an enemy at a distance and an angle from where it looks, and returns how long the wind-up
		// and the whole attack take, in ticks, what it costs and what the enemy loses
		strike := func(distance, angle float64, draw func(int) int) (windup, all time.Duration, cost, lost int) {
			room, hero := field(t, empty(80, 60), "E")
			enemy := room.enemy(0)
			enemy.kind.Attack.Damage = 0
			room.settle(enemy, 600, 600)
			enemy.stagger(time.Hour)
			room.put(hero, 600+distance, 600)
			room.look(hero, math.Pi+angle)
			room.arm(hero, weapon)
			hero.intn = draw
			room.strikeAhead(hero)
			room.run(tick)
			if hero.swing() != SwingWindup {
				t.Fatalf("%s: the hero is in %q", tt.weapon, hero.swing())
			}
			cost = 100 - hero.shownStamina()
			for ; hero.swing() == SwingWindup; windup += tick {
				room.run(tick)
			}
			for all = windup; hero.swing() == SwingRecovery; all += tick {
				room.run(tick)
			}
			room.run(time.Second)
			return windup, all, cost, Skeleton.MaxHealth - enemy.health
		}
		// The first tick at or after the end
		ticks := func(d time.Duration) time.Duration { return (d + tick - 1).Truncate(tick) }
		for want, draw := range map[int]func(int) int{tt.damage.Min: drawsLeast, tt.damage.Max: drawsMost} {
			windup, all, cost, lost := strike(40, 0, draw)
			if windup != ticks(tt.windup) || all != ticks(tt.windup+tt.recovery) || cost != tt.stamina || lost != want {
				t.Errorf("%s: %v of wind-up, %v in all, %d stamina and %d damage, want %v, %v, %d and %d",
					tt.weapon, windup, all, cost, lost, ticks(tt.windup), ticks(tt.windup+tt.recovery), tt.stamina, want)
			}
		}
		if weapon.Primary.Windup != tt.windup || weapon.Primary.Recovery != tt.recovery || weapon.Damage != tt.damage {
			t.Errorf("%s: %+v", tt.weapon, weapon)
		}
		// The last pixel: 14 px to the edge of the hero, or 5 px of the bolt, and 14 px of the skeleton
		edge := 28.0
		if tt.weapon == "bow" {
			edge = 19
		}
		for off, isHit := range map[float64]bool{-0.5: true, 0.5: false} {
			if _, _, _, lost := strike(tt.length+edge+off, 0, drawsLeast); (lost > 0) != isHit {
				t.Errorf("%s: %d damage at %v px past its length of %v px, want a hit: %v", tt.weapon, lost, off, tt.length, isHit)
			}
			if tt.halfArc == 0 {
				continue
			}
			// 40 px away a skeleton covers asin(14/40) to each side
			for _, side := range []float64{-1, 1} {
				angle := tt.halfArc + math.Asin(14.0/40) + off/25
				if _, _, _, lost := strike(40, side*angle, drawsLeast); (lost > 0) != isHit {
					t.Errorf("%s: %d damage at %v rad, want a hit: %v", tt.weapon, lost, side*angle, isHit)
				}
			}
		}
	}
}

// AC1.2: every whole number of the range comes and no other one, and their mean is that of the range. no e2e because it takes 1000 attacks.
func TestWeapon_DamageRange(t *testing.T) {
	t.Parallel()
	for _, id := range realWeaponsInOrder {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			weapon := realWeapons[id]
			room, hero := field(t, empty(60, 40), "E")
			enemy := room.enemy(0)
			enemy.kind.Attack.Damage = 0
			room.settle(enemy, 400, 400)
			enemy.stagger(100 * time.Hour)
			room.put(hero, 440, 400)
			room.look(hero, math.Pi)
			room.arm(hero, weapon)
			const attacks = 1000
			came, sum := make(map[int]int), 0
			for range attacks {
				room.setStamina(hero, 100)
				enemy.health = Skeleton.MaxHealth
				room.strikeAhead(hero)
				room.run(weapon.Primary.Windup + weapon.Primary.Recovery + 2*tick)
				lost := Skeleton.MaxHealth - enemy.health
				came[lost]++
				sum += lost
			}
			for damage := weapon.Damage.Min; damage <= weapon.Damage.Max; damage++ {
				if came[damage] == 0 {
					t.Errorf("no attack does %d damage", damage)
				}
			}
			if count := weapon.Damage.Max - weapon.Damage.Min + 1; len(came) != count {
				t.Errorf("the attacks do %d different damages, want the %d of the range %+v: %v", len(came), count, weapon.Damage, came)
			}
			middle := float64(weapon.Damage.Min+weapon.Damage.Max) / 2
			if mean := float64(sum) / attacks; math.Abs(mean-middle) > 0.05*middle {
				t.Errorf("the mean is %v, want %v or 5%% off", mean, middle)
			}
		})
	}
}

// AC1.3: an attack has one damage, from the start of its wind-up on, and percentages count for what was drawn. no e2e because
// it needs exact ticks.
func TestWeapon_DamageDrawnOnce(t *testing.T) {
	t.Parallel()
	differ := make(map[int]bool)
	for seed := range int64(20) {
		room, hero := field(t, empty(60, 40), "EE")
		room.random.Seed(seed)
		for i := range 2 {
			enemy := room.enemy(i)
			enemy.kind.Attack.Damage = 0
			room.settle(enemy, 400, 380+40*float64(i))
			enemy.stagger(time.Hour)
		}
		room.put(hero, 440, 400)
		room.look(hero, math.Pi)
		room.arm(hero, realWeapons["greatsword"])
		hero.xp = levels.most()
		room.strikeAhead(hero)
		room.run(tick)
		drawn := hero.attack().Damage
		room.act(hero, types.Action{Type: "raise", Target: "str"})
		room.run(time.Second)
		for i := range 2 {
			if lost := Skeleton.MaxHealth - room.enemy(i).health; lost != drawn {
				t.Errorf("enemy %d loses %d, want the %d drawn as the wind-up began", i, lost, drawn)
			}
		}
		differ[drawn] = true
	}
	if len(differ) < 2 {
		t.Errorf("all attacks draw %v", differ)
	}

	// 10 points of Strength and 5 ranks of Sharp Edge are 50% more
	for want, draw := range map[int]func(int) int{33: drawsLeast, 42: drawsMost} {
		room, hero := aloneAt(t, 20)
		room.raise(hero, "str", 10)
		room.learn(hero, "edge", 5)
		room.arm(hero, realWeapons["sword"])
		hero.intn = draw
		room.strikeAhead(hero)
		if room.run(tick); hero.attack().Damage != want {
			t.Errorf("a strike with 20 Strength and Sharp Edge 5 does %d, want %d", hero.attack().Damage, want)
		}
	}
}

// Only an attack with a weapon draws: neither one that cannot begin, nor a spell, Challenge, a roll or a look at what would begin.
func TestWeapon_OnlyAttacksDraw(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		what  string
		do    func(room *testRoom, hero *Actor)
		draws int
	}{
		{"a strike", func(room *testRoom, hero *Actor) { room.strikeAhead(hero) }, 1},
		{"Bash", func(room *testRoom, hero *Actor) { room.use(hero, "bash") }, 1},
		{"a strike without stamina", func(room *testRoom, hero *Actor) { room.setStamina(hero, 0); room.strikeAhead(hero) }, 0},
		{"Volley with a sword", func(room *testRoom, hero *Actor) { room.use(hero, "volley") }, 0},
		{"a spell", func(room *testRoom, hero *Actor) { room.use(hero, "firebolt") }, 0},
		{"Challenge", func(room *testRoom, hero *Actor) { room.use(hero, "challenge") }, 0},
		{"a roll", func(room *testRoom, hero *Actor) { room.dodge(hero, 1) }, 0},
	} {
		room, hero := aloneAt(t, 20)
		setRanks(hero, map[string]int{"bash": 1, "volley": 1, "firebolt": 1, "challenge": 1})
		draws := 0
		hero.intn = func(int) int { draws++; return 0 }
		tt.do(room, hero)
		if room.run(200 * ms); draws != tt.draws {
			t.Errorf("%s draws %d times, want %d", tt.what, draws, tt.draws)
		}
	}
}
