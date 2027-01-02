package quest

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// skillRange is the damage of a skill with a weapon, at several ranks and points.
type skillRange struct {
	id   string
	want [4]DamageRange
}

// activeSkills are the four, each with its weapon and the attribute of its tree.
var activeSkills = []struct {
	id, attribute, first, passive string
	weapon                        *Weapon
	windup, recovery              time.Duration
	// ranges are what it does with the weapons of the data file, in the columns of TestActiveSkills_Numbers
	ranges []skillRange
}{
	{"bash", "str", "", "edge", Sword, 300 * ms, 400 * ms, []skillRange{
		{"sword", [4]DamageRange{{33, 42}, {36, 46}, {55, 70}, {108, 138}}},
		{"longsword", [4]DamageRange{{51, 84}, {56, 92}, {85, 140}, {167, 276}}},
		{"greatsword", [4]DamageRange{{75, 135}, {83, 149}, {125, 225}, {246, 443}}},
	}},
	{"whirl", "str", "bash", "edge", Sword, 220 * ms, 380 * ms, []skillRange{
		{"sword", [4]DamageRange{{25, 32}, {28, 35}, {39, 49}, {85, 108}}},
		{"longsword", [4]DamageRange{{39, 64}, {43, 71}, {60, 98}, {131, 215}}},
		{"greatsword", [4]DamageRange{{58, 104}, {63, 114}, {88, 158}, {192, 346}}},
	}},
	{"heavy", "dex", "", "flight", Bow, 500 * ms, 400 * ms, []skillRange{{"bow", [4]DamageRange{{24, 36}, {26, 40}, {38, 58}, {76, 113}}}}},
	{"volley", "dex", "heavy", "flight", Bow, 300 * ms, 400 * ms, []skillRange{{"bow", [4]DamageRange{{9, 13}, {10, 14}, {14, 20}, {30, 44}}}}},
}

// use sends one press of an active skill.
func (r *testRoom) use(hero *Actor, skill string) {
	r.act(hero, types.Action{Type: "skill", Target: skill})
}

// setRanks gives a hero ranks without what they need, as some sums are only for checking.
func setRanks(hero *Actor, ranks map[string]int) {
	hero.ranks = make([]int, len(levels.skills))
	for id, rank := range ranks {
		if id == "" {
			continue // The first skill of a tree has none before it
		}
		hero.ranks[levels.skill(id)] = rank
	}
}

// master gives a hero the last level, all four skills and 20 of both attributes that they need, and a weapon.
func (r *testRoom) master(hero *Actor, weapon *Weapon) {
	r.t.Helper()
	hero.xp = levels.most()
	r.raise(hero, "str", 10)
	r.raise(hero, "dex", 10)
	for _, skill := range activeSkills {
		r.learn(hero, skill.id, 1)
	}
	if weapon != Sword {
		r.arm(hero, weapon)
	}
	r.run(tick)
	if got := hero.skillsText(); got != "bash:1,whirl:1,heavy:1,volley:1" {
		r.t.Fatalf("a master has the skills %q", got)
	}
}

// against returns a hero that masters all skills, to the right of an enemy of a kind that it looks at. The enemy does
// nothing by itself, and its blow does no harm.
func against(t *testing.T, cell string, weapon *Weapon, distance float64) (*testRoom, *Actor, *Actor) {
	t.Helper()
	room, hero := field(t, empty(80, 60), cell)
	enemy := room.enemy(0)
	enemy.kind.Attack.Damage = 0
	room.settle(enemy, 600, 600)
	room.put(hero, 600+distance, 600)
	room.look(hero, math.Pi)
	enemy.stagger(time.Hour)
	room.master(hero, weapon)
	return room, hero, enemy
}

func millisText(ms int64) string { return strconv.FormatInt(ms, 10) }

// atkIs fails the test unless clients get that a hero is in the attack of a skill.
func atkIs(t *testing.T, what string, hero *Actor, want string) {
	t.Helper()
	if atk, _ := hero.GetStateValue(StateUsedSkill); atk != want {
		t.Errorf("%s: the hero uses %q, want %q", what, atk, want)
	}
}

// AC1.3: what each skill does, costs and needs, by the attribute of its tree and by no other. no e2e because these ranks
// take many minutes of play; the browser test is that of AC1.1.
func TestActiveSkills_Numbers(t *testing.T) {
	t.Parallel()
	points := []int{0, 10, 57}
	// By the points on the attribute: reach of a sweep or range of a bolt, cooldown and stamina
	type of struct {
		length   float64
		cooldown time.Duration
		stamina  float64
	}
	numbers := map[string][]of{
		"bash":   {{34, 4 * time.Second, 25}, {34, 3800 * ms, 24.375}, {34, 2860 * ms, 21.4375}},
		"whirl":  {{40, 6 * time.Second, 35}, {45, 5700 * ms, 34.125}, {68.5, 4290 * ms, 30.0125}},
		"heavy":  {{420, 4 * time.Second, 25}, {440, 3800 * ms, 24.375}, {534, 2860 * ms, 21.4375}},
		"volley": {{360, 6 * time.Second, 28}, {380, 5700 * ms, 27.3}, {474, 4290 * ms, 24.01}},
	}
	// The columns of the table: points, rank, rank of the first skill for the second, and rank of the passive one
	columns := []struct{ points, rank, first, passive int }{{0, 1, 1, 0}, {10, 1, 1, 0}, {0, 5, 1, 0}, {57, 5, 5, 5}}
	damages := map[string][]int{
		"bash": {38, 41, 63, 123}, "whirl": {29, 32, 44, 96}, "heavy": {30, 33, 48, 95}, "volley": {11, 12, 17, 37},
	}
	uses := func(skill, attribute, first, passive string, weapon *Weapon, spent, rank, firstRank, passiveRank int) (*testRoom, *Actor, float64) {
		t.Helper()
		room, hero := aloneAt(t, 20)
		if weapon != Sword {
			room.arm(hero, weapon)
		}
		room.raise(hero, attribute, spent)
		ranks := map[string]int{skill: rank, passive: passiveRank}
		if first != "" {
			ranks[first] = firstRank
		}
		setRanks(hero, ranks)
		hero.staminaLeft = float64(hero.numbers().maxStamina)
		before := hero.stamina()
		room.use(hero, skill)
		room.run(tick)
		if hero.swing() != SwingWindup {
			t.Fatalf("%s: the hero is in %q", skill, hero.swing())
		}
		return room, hero, before - hero.stamina()
	}
	for _, skill := range activeSkills {
		for i, column := range columns {
			_, hero, _ := uses(skill.id, skill.attribute, skill.first, skill.passive, skill.weapon, column.points, column.rank, column.first, column.passive)
			if got, want := hero.attack().Damage, damages[skill.id][i]; got != want {
				t.Errorf("%s, column %d: %d damage, want %d", skill.id, i+1, got, want)
			}
		}
		for i, column := range columns {
			for _, weapon := range skill.ranges {
				for want, draw := range map[int]func(int) int{weapon.want[i].Min: drawsLeast, weapon.want[i].Max: drawsMost} {
					room, hero := aloneAt(t, 20)
					room.arm(hero, realWeapons[weapon.id])
					room.raise(hero, skill.attribute, column.points)
					setRanks(hero, map[string]int{skill.first: column.first, skill.id: column.rank, skill.passive: column.passive})
					hero.intn = draw
					room.use(hero, skill.id)
					if room.run(tick); hero.attack().Damage != want {
						t.Errorf("%s with a %s, column %d: %d damage, want %d", skill.id, weapon.id, i+1, hero.attack().Damage, want)
					}
				}
			}
		}
		for i, spent := range points {
			want := numbers[skill.id][i]
			check := func(attribute string, spent int, want of, damage int) {
				t.Helper()
				room, hero, cost := uses(skill.id, attribute, skill.first, skill.passive, skill.weapon, spent, 1, 1, 0)
				began, attack := room.clock.Now(), hero.attack()
				length := attack.ReachPx
				if skill.weapon == Bow {
					length = attack.BoltRangePx
				}
				cooldown := hero.cooldowns[levels.skill(skill.id)].Sub(began)
				if math.Abs(length-want.length) > 1e-9 || cooldown != want.cooldown || math.Abs(cost-want.stamina) > 1e-9 || attack.Damage != damage {
					t.Errorf("%s with %d %s: %v px, %v, %v stamina and %d damage, want %+v and %d",
						skill.id, 10+spent, attribute, length, cooldown, cost, attack.Damage, want, damage)
				}
				if attack.Windup != skill.windup || attack.Recovery != skill.recovery {
					t.Errorf("%s takes %v and %v", skill.id, attack.Windup, attack.Recovery)
				}
				// A point moved in the cooldown does not change its end, nor is more paid before the end of the attack
				paid := hero.stamina()
				room.act(hero, types.Action{Type: "resetAttributes"})
				room.raise(hero, skill.attribute, 30)
				least := min(paid, float64(hero.numbers().maxStamina))
				room.run(skill.windup + skill.recovery)
				if hero.swing() != "" || hero.stamina() < least {
					t.Errorf("%s: after it the hero is in %q with %v stamina, want %v or more", skill.id, hero.swing(), hero.stamina(), least)
				}
				if got := hero.cooldowns[levels.skill(skill.id)].Sub(began); got != want.cooldown {
					t.Errorf("%s: with moved points the cooldown is %v, want %v", skill.id, got, want.cooldown)
				}
			}
			own := damages[skill.id][0]
			if spent > 0 {
				_, hero, _ := uses(skill.id, skill.attribute, skill.first, skill.passive, skill.weapon, spent, 1, 1, 0)
				own = hero.attack().Damage
			}
			check(skill.attribute, spent, want, own)
			for _, other := range []string{"str", "dex", "con"} {
				if other != skill.attribute {
					check(other, spent, numbers[skill.id][0], damages[skill.id][0])
				}
			}
		}
	}

	// A plain strike costs what it did, whatever the attributes are
	room, hero := aloneAt(t, 20)
	room.raise(hero, "str", 57)
	room.strikeAhead(hero)
	room.run(tick)
	staminaIs(t, "a strike with 67 Strength", hero, 85)

	// And the numbers are those of what happens: the last pixel of the reach, and of the range
	for _, tt := range []struct {
		skill   string
		weapon  *Weapon
		reachPx float64 // With 20 of the attribute, from the middle of the hero to that of a skeleton
		damage  int
	}{{"bash", Sword, 14 + 34 + 14, 41}, {"whirl", Sword, 14 + 45 + 14, 32}, {"heavy", Bow, 440 + 8 + 14, 33}, {"volley", Bow, 380 + 5 + 14, 12}} {
		for off, want := range map[float64]int{-0.5: tt.damage, 0.5: 0} {
			room, hero, enemy := against(t, "E", tt.weapon, tt.reachPx+off)
			room.use(hero, tt.skill)
			events := room.run(1500 * ms)
			if lost := Skeleton.MaxHealth - enemy.health; lost != want || len(hitsBy(events, hero)) != min(want, 1) {
				t.Errorf("%s from %v px: %d damage in %d hits, want %d", tt.skill, tt.reachPx+off, lost, len(hitsBy(events, hero)), want)
			}
		}
	}
}

// AC1.4 of the weapons: a skill with an attack set takes what the weapon in hand has more than its set, and the others
// take nothing. no e2e because it needs exact ticks and pixels.
func TestActiveSkills_FollowWeapon(t *testing.T) {
	t.Parallel()
	type numbers struct {
		windup, recovery time.Duration
		length, halfArc  float64 // The length is the reach of a sweep or the range of a bolt
	}
	for _, tt := range []struct {
		skill     string
		weapon    *Weapon
		want      numbers
		perPoint  float64
		cooldown  time.Duration
		cooldown5 time.Duration // With 5 points on the attribute of the tree, 1% less for each
	}{
		{"bash", Sword, numbers{300 * ms, 400 * ms, 34, 1.05}, 0, 4 * time.Second, 3900 * ms},
		{"bash", Longsword, numbers{400 * ms, 600 * ms, 46, 1.05}, 0, 4 * time.Second, 3900 * ms},
		{"bash", Greatsword, numbers{510 * ms, 790 * ms, 60, 1.3}, 0, 4 * time.Second, 3900 * ms},
		{"bash", Mace, numbers{580 * ms, 920 * ms, 50, 1.2}, 0, 4 * time.Second, 3900 * ms},
		{"whirl", Sword, numbers{220 * ms, 380 * ms, 40, math.Pi}, 0.5, 6 * time.Second, 5850 * ms},
		{"whirl", Longsword, numbers{320 * ms, 580 * ms, 52, math.Pi}, 0.5, 6 * time.Second, 5850 * ms},
		{"whirl", Greatsword, numbers{430 * ms, 770 * ms, 66, math.Pi}, 0.5, 6 * time.Second, 5850 * ms},
		{"heavy", Bow, numbers{500 * ms, 400 * ms, 420, 0}, 2, 4 * time.Second, 3900 * ms},
		{"volley", Bow, numbers{300 * ms, 400 * ms, 360, 0}, 2, 6 * time.Second, 5850 * ms},
	} {
		for _, points := range []int{0, 5} {
			room, hero := aloneAt(t, 20)
			if tt.weapon != Sword {
				room.arm(hero, tt.weapon)
			}
			for _, attribute := range []string{"str", "dex"} {
				room.raise(hero, attribute, points)
			}
			setRanks(hero, map[string]int{tt.skill: 1})
			room.use(hero, tt.skill)
			room.run(tick)
			attack := hero.attack()
			got := numbers{attack.Windup, attack.Recovery, attack.ReachPx + attack.BoltRangePx, attack.HalfArcRad}
			want := tt.want
			want.length += float64(points) * tt.perPoint
			if got.windup != want.windup || got.recovery != want.recovery || math.Abs(got.length-want.length) > 1e-9 || math.Abs(got.halfArc-want.halfArc) > 1e-9 {
				t.Errorf("%s with a %s and %d points: %+v, want %+v", tt.skill, tt.weapon.ID, points, got, want)
			}
			cooldown := tt.cooldown
			if points > 0 {
				cooldown = tt.cooldown5
			}
			if left := hero.cooldowns[levels.skill(tt.skill)].Sub(room.clock.Now()); left != cooldown {
				t.Errorf("%s with a %s and %d points: a cooldown of %v, want %v", tt.skill, tt.weapon.ID, points, left, cooldown)
			}
		}
	}

	// A skill that works with any weapon is the same with each of them
	for i, skill := range levels.skills {
		if skill.Active == nil || skill.Active.AttackSet != "" {
			continue
		}
		_, hero := aloneAt(t, 20)
		with := hero.use(i, Sword).attack
		for _, weapon := range heroWeapons {
			if got := hero.use(i, weapon).attack; got != with {
				t.Errorf("%s with a %s: %+v, and with a sword %+v", skill.ID, weapon.ID, got, with)
			}
		}
	}

	// And the numbers are those of what happens: the blow falls at the end of the wind-up, up to the last pixel
	for _, tt := range []struct {
		skill   string
		weapon  *Weapon
		windup  time.Duration
		reachPx float64 // With 20 Strength
	}{{"bash", Longsword, 400 * ms, 46}, {"bash", Greatsword, 510 * ms, 60}, {"whirl", Longsword, 320 * ms, 57}, {"whirl", Greatsword, 430 * ms, 71}} {
		for off, isHit := range map[float64]bool{-0.5: true, 0.5: false} {
			room, hero, enemy := against(t, "E", tt.weapon, 14+tt.reachPx+14+off)
			room.use(hero, tt.skill)
			room.run(tt.windup.Truncate(tick)) // It begins at the end of the first tick
			if enemy.health != Skeleton.MaxHealth {
				t.Errorf("%s with a %s strikes before %v", tt.skill, tt.weapon.ID, tt.windup)
			}
			room.run(2 * tick)
			if (enemy.health < Skeleton.MaxHealth) != isHit {
				t.Errorf("%s with a %s from %v px: health %d, want a hit: %v", tt.skill, tt.weapon.ID, tt.reachPx+off, enemy.health, isHit)
			}
		}
	}
}

// Whatever weapon a skill works with leaves it times and a length above 0, as the file could take too much away.
func TestActiveSkills_EveryWeaponLeavesNumbers(t *testing.T) {
	t.Parallel()
	_, hero := alone(t)
	for i, skill := range levels.skills {
		for _, weapon := range heroWeapons {
			if skill.Active == nil || !skill.Active.worksWith(weapon) {
				continue
			}
			attack := hero.use(i, weapon).attack
			if attack.Windup <= 0 || attack.Recovery <= 0 ||
				(attack.Mechanic == MechanicSweep && (attack.ReachPx <= 0 || attack.HalfArcRad <= 0)) || (attack.Mechanic == MechanicShot && attack.BoltRangePx <= 0) {
				t.Errorf("%s with a %s: %+v", skill.ID, weapon.ID, attack)
			}
		}
	}
}

// AC1.4: Bash staggers whom it harms, and Whirl and Volley reach several. no e2e because it needs exact ticks; the
// browser test of AC1.1 shows a stagger.
func TestActiveSkills_WhatTheyDo(t *testing.T) {
	t.Parallel()
	kinds := map[string]Kind{"E": Skeleton, "A": Archer, "R": Brute, "M": Marauder, "H": Hunter, "S": Shieldbearer}
	for cell, kind := range kinds {
		t.Run("Bash ends the wind-up of a "+kind.ID, func(t *testing.T) {
			t.Parallel()
			room, hero := field(t, empty(80, 60), cell)
			enemy := room.enemy(0)
			room.settle(enemy, 600, 600)
			room.put(hero, 600+kind.RadiusPx+30, 600)
			room.look(hero, math.Pi)
			room.master(hero, Sword)
			enemy.guardUp, enemy.kind.Guard = false, Guard{} // Else that of a shieldbearer stops the blow
			enemy.doing = ""
			hero.health = 1 << 30
			room.run(tick)
			enemy.dir = 0
			enemy.begin(enemy.kind.Attack)
			enemy.doingUntil = room.clock.Now().Add(400 * ms) // After the blow of Bash
			room.use(hero, "bash")
			room.run(tick + 280*ms)
			if enemy.swing() != SwingWindup || enemy.health != kind.MaxHealth {
				t.Fatalf("before the blow the enemy is in %q with %d health", enemy.swing(), enemy.health)
			}
			room.run(tick)
			x, y, health := enemy.x, enemy.y, hero.health
			if enemy.health != kind.MaxHealth-41 {
				t.Fatalf("Bash leaves %d health of %d", enemy.health, kind.MaxHealth)
			}
			for range 30 {
				actIs(t, "after Bash", enemy, ActStagger)
				if enemy.swing() != "" || enemy.x != x || enemy.y != y {
					t.Fatalf("a staggered enemy is in %q at (%v, %v)", enemy.swing(), enemy.x, enemy.y)
				}
				room.run(tick)
			}
			if enemy.act() == ActStagger {
				t.Error("the stagger lasts for more than 600 ms")
			}
			if hero.health != health || len(room.bolts()) != 0 {
				t.Error("the attack of the enemy goes on")
			}
		})
	}

	t.Run("a marauder comes on", func(t *testing.T) {
		t.Parallel()
		for _, isAttacking := range []bool{false, true} {
			room, hero := field(t, empty(80, 60), "M")
			enemy := room.enemy(0)
			room.settle(enemy, 600, 600)
			room.put(hero, 760, 600)
			room.look(hero, math.Pi)
			room.master(hero, Sword)
			if isAttacking {
				room.put(hero, enemy.x+40, 600)
				room.untilSwing(enemy, SwingWindup)
				room.run(tick)
			} else {
				room.run(100 * ms)
				room.put(hero, enemy.x+61, 600)
			}
			if (enemy.swing() != "") != isAttacking || enemy.brain.target != hero {
				t.Fatalf("the marauder is in %q", enemy.swing())
			}
			room.rules.land(hero, enemy, &Attack{Mechanic: MechanicSweep, Damage: 1, Stagger: 600 * ms, ReachPx: 100, HalfArcRad: math.Pi}, hero.x, hero.y)
			room.put(hero, enemy.x+150, 600)
			before := enemy.x
			if room.run(600*ms - tick); enemy.x != before || enemy.act() != ActStagger {
				t.Fatalf("in its stagger the marauder is in %q", enemy.act())
			}
			room.run(3 * tick)
			if isBack := enemy.x < before; enemy.x == before || isBack != isAttacking {
				t.Errorf("struck in an attack %v: the marauder goes from %v to %v", isAttacking, before, enemy.x)
			}
		}
	})

	t.Run("in the stagger of a parry", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct{ left, want time.Duration }{
			{1500 * ms, 1500 * ms}, {620 * ms, 620 * ms}, {600 * ms, 600 * ms}, {580 * ms, 600 * ms}, {tick, 600 * ms},
		} {
			room, hero, enemy := against(t, "E", Sword, 40)
			room.use(hero, "bash")
			room.run(300 * ms)
			enemy.stagger(tt.left + tick) // Until so long after the blow, which falls in the next tick
			room.run(tick)
			if left := enemy.doingUntil.Sub(room.clock.Now()); enemy.health != Skeleton.MaxHealth-41 || left != tt.want {
				t.Errorf("with %v left the stagger lasts %v from the blow on, want %v", tt.left, left, tt.want)
			}
		}
	})

	t.Run("no other attack staggers", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			skill  string
			weapon *Weapon
		}{{"", Sword}, {"whirl", Sword}, {"heavy", Bow}, {"volley", Bow}} {
			room, hero, enemy := against(t, "R", tt.weapon, 60)
			enemy.doing, enemy.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
			if tt.skill == "" {
				room.strikeAhead(hero)
			} else {
				room.use(hero, tt.skill)
			}
			if room.run(700 * ms); enemy.health == Brute.MaxHealth || enemy.act() == ActStagger {
				t.Errorf("%q leaves %d health and the enemy in %q", tt.skill, enemy.health, enemy.act())
			}
		}
	})

	t.Run("not whom it kills", func(t *testing.T) {
		t.Parallel()
		room, hero, enemy := against(t, "E", Sword, 40)
		enemy.health = 41
		room.use(hero, "bash")
		if room.run(320 * ms); !enemy.dead || enemy.act() != "" {
			t.Errorf("the enemy is dead: %v, in %q", enemy.dead, enemy.act())
		}
	})

	t.Run("a guard stops it", func(t *testing.T) {
		t.Parallel()
		room, hero, enemy := guarding(t, 40)
		room.master(hero, Sword)
		enemy.attackFrom = room.clock.Now().Add(time.Hour)
		room.use(hero, "bash")
		events := room.run(320 * ms)
		if hows := met(events, hero, enemy); !slices.Equal(hows, []string{DefenceBlock}) || enemy.health != 100 {
			t.Errorf("met by %v with %d health left", hows, enemy.health)
		}
		actIs(t, "after a block", enemy, ActGuard)
	})

	t.Run("a roll evades it", func(t *testing.T) {
		t.Parallel()
		// Only heroes roll, so the blow is one of an enemy
		room, hero, _, enemy := staged(t, "E")
		enemy.kind.Attack.Stagger = 600 * ms
		room.dodge(hero, math.Pi)
		room.run(tick)
		if room.fall(enemy, hero); hero.health != 100 || hero.act() != ActRoll {
			t.Errorf("a blow that a roll evades leaves %d health and the hero in %q", hero.health, hero.act())
		}
	})

	t.Run("Whirl harms all around", func(t *testing.T) {
		t.Parallel()
		room, hero := field(t, empty(80, 60), "EEEEE")
		room.put(hero, 600, 600)
		room.master(hero, Sword)
		for i := range 5 {
			enemy := room.enemy(i)
			angle := 2 * math.Pi * float64(i) / 5
			room.settle(enemy, 600+60*math.Cos(angle), 600+60*math.Sin(angle))
			enemy.stagger(time.Hour)
		}
		room.use(hero, "whirl")
		room.run(tick)
		atkIs(t, "in the wind-up", hero, "whirl")
		events := room.run(800 * ms)
		atkIs(t, "after it", hero, "")
		if hits := hitsBy(events, hero); len(hits) != 5 {
			t.Errorf("Whirl hits %d times, want 5", len(hits))
		}
		for i := range 5 {
			if enemy := room.enemy(i); enemy.health != Skeleton.MaxHealth-32 {
				t.Errorf("enemy %d has %d health", i, enemy.health)
			}
		}
	})

	t.Run("Volley", func(t *testing.T) {
		t.Parallel()
		room, hero := field(t, empty(80, 60), "EEE")
		room.put(hero, 800, 600)
		room.look(hero, math.Pi)
		room.master(hero, Bow)
		dirs := []float64{math.Pi - 0.2, math.Pi, math.Pi + 0.2}
		for i, dir := range dirs {
			enemy := room.enemy(i)
			room.settle(enemy, 800+250*math.Cos(dir), 600+250*math.Sin(dir))
			enemy.stagger(time.Hour)
		}
		room.use(hero, "volley")
		room.run(tick + 300*ms)
		bolts := room.bolts()
		if len(bolts) != 3 {
			t.Fatalf("%d bolts fly, want 3", len(bolts))
		}
		for i, bolt := range bolts {
			dir, _ := bolt.GetStateValue("dir")
			if off := math.Remainder(math.Atan2(bolt.dy, bolt.dx)-dirs[i], 2*math.Pi); math.Abs(off) > 1e-9 || math.Abs(dir.(float64)-dirs[i]) > 1e-9 {
				t.Errorf("bolt %d flies %v beside its way, and shows %v", i, off, dir)
			}
		}
		room.run(time.Second)
		for i := range 3 {
			if enemy := room.enemy(i); enemy.health != Skeleton.MaxHealth-12 {
				t.Errorf("enemy %d has %d health, want 12 less", i, enemy.health)
			}
		}

		// One enemy near the hero can take all three
		room, hero, enemy := against(t, "E", Bow, 40)
		room.use(hero, "volley")
		if room.run(time.Second); enemy.health != Skeleton.MaxHealth-36 {
			t.Errorf("an enemy in front of the hero has %d health, want 36 less", enemy.health)
		}
	})
}

// AC1.5: the guard of a shieldbearer blocks each skill for 1.5 stamina for each point of its damage. no e2e because it
// needs exact numbers.
func TestActiveSkills_AgainstAGuard(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		skill    string
		weapon   *Weapon
		distance float64
		blows    int
		damage   int
	}{{"bash", Sword, 40, 1, 41}, {"whirl", Sword, 40, 1, 32}, {"heavy", Bow, 100, 1, 33}, {"volley", Bow, 40, 3, 12}} {
		room, hero, enemy := guarding(t, tt.distance)
		room.master(hero, tt.weapon)
		enemy.attackFrom = room.clock.Now().Add(time.Hour)
		room.use(hero, tt.skill)
		var events []*game_objects.GameEvent
		for range 40 {
			if events = append(events, room.run(tick)...); len(met(events, hero, enemy)) == tt.blows {
				break
			}
		}
		want := 100 - 1.5*float64(tt.damage*tt.blows)
		if hows := met(events, hero, enemy); len(hows) != tt.blows || slices.ContainsFunc(hows, func(how string) bool { return how != DefenceBlock }) {
			t.Errorf("%s is met by %v, want %d blocks", tt.skill, hows, tt.blows)
		}
		if enemy.health != 100 || math.Abs(enemy.stamina()-want) > 1e-9 {
			t.Errorf("%s leaves %d health and %v stamina, want 100 and %v", tt.skill, enemy.health, enemy.stamina(), want)
		}
	}
}

// AC1.6: when a skill cannot begin, nothing is paid. no e2e because it needs exact ticks.
func TestActiveSkills_CannotBegin(t *testing.T) {
	t.Parallel()
	for _, skill := range activeSkills {
		other := Bow
		if skill.weapon == Bow {
			other = Sword
		}
		for name, tt := range map[string]struct {
			prepare func(room *testRoom, hero *Actor)
			begins  bool
		}{
			"ready":          {func(*testRoom, *Actor) {}, true},
			"1 stamina":      {func(room *testRoom, hero *Actor) { room.setStamina(hero, 1) }, true},
			"0 stamina":      {func(room *testRoom, hero *Actor) { room.setStamina(hero, 0) }, false},
			"no rank":        {func(_ *testRoom, hero *Actor) { clear(hero.ranks) }, false},
			"another weapon": {func(room *testRoom, hero *Actor) { hero.equipped = nil; room.armAnew(hero, other) }, false},
			"dead":           {func(room *testRoom, hero *Actor) { hero.health = 0; room.run(tick) }, false},
			"in its cooldown": {func(room *testRoom, hero *Actor) {
				room.use(hero, skill.id)
				room.run(2 * time.Second)
			}, false},
		} {
			room, hero := alone(t)
			room.master(hero, skill.weapon)
			tt.prepare(room, hero)
			stamina, cooldowns := hero.stamina(), hero.cooldownsText()
			room.use(hero, skill.id)
			began := false
			for range 10 {
				room.run(tick)
				began = began || hero.swing() != ""
			}
			if began != tt.begins {
				t.Errorf("%s, %s: it begins: %v", skill.id, name, began)
			}
			if !tt.begins && (hero.stamina() < stamina || hero.cooldownsText() != cooldowns) {
				t.Errorf("%s, %s: %v of %v stamina is left, and the cooldowns are %q", skill.id, name, hero.stamina(), stamina, hero.cooldownsText())
			}
			if name == "1 stamina" && hero.stamina() != 0 {
				t.Errorf("%s: it takes the last bit of stamina, not all but %v", skill.id, hero.stamina())
			}
		}
	}

	// The weapon at the start counts, also if it changes after the press
	for _, tt := range []struct {
		name   string
		first  *Weapon
		skill  string
		after  time.Duration
		begins bool
	}{
		{name: "to the bow after the press of a skill for it", first: Sword, skill: "heavy", after: 100 * ms, begins: true},
		{name: "to the bow after the press of one for a sword", first: Sword, skill: "bash", after: 0, begins: false},
		{name: "to the sword after the press of a skill for it", first: Bow, skill: "bash", after: 200 * ms, begins: true},
		{name: "too late", first: Bow, skill: "bash", after: 260 * ms, begins: false},
	} {
		room, hero := alone(t)
		room.master(hero, Bow)
		bow, to := hero.equipped, ""
		if tt.first == Sword {
			hero.equipped, to = nil, bow.GetID()
		}
		room.use(hero, tt.skill)
		room.run(tt.after)
		if hero.swing() != "" {
			t.Fatalf("%s: it begins before the change", tt.name)
		}
		room.equip(hero, to)
		room.run(2 * tick)
		if begins := hero.swing() == SwingWindup; begins != tt.begins {
			t.Errorf("%s: it begins: %v", tt.name, begins)
		}
	}

	// Of several presses the newest counts, but one of a skill that is not learned is none
	room, hero := alone(t)
	hero.xp = levels.start(2)
	room.learn(hero, "bash", 1)
	room.strikeAhead(hero)
	room.use(hero, "bash")
	room.run(tick)
	atkIs(t, "a strike and then Bash", hero, "bash")
	room.run(500 * ms)
	room.strikeAhead(hero)
	room.use(hero, "heavy")
	room.run(300 * ms)
	if atkIs(t, "a strike and then a skill without a rank", hero, ""); hero.swing() == "" {
		t.Error("the press of a skill without a rank takes the place of a strike")
	}
}

// armAnew arms a hero that may hold an item of armOf already.
func (r *testRoom) armAnew(hero *Actor, weapon *Weapon) {
	item := r.lay("another-item-of-"+hero.GetID(), weapon, hero.x, hero.y)
	item.giveTo(hero)
	hero.equipped = item
}

// AC1.7: Bash and a blow that is still in its hold. no e2e because it needs exact ticks.
func TestActiveSkills_HeldBlow(t *testing.T) {
	t.Parallel()
	bashes := func(stamina float64) (*testRoom, *Actor, *Actor, []*game_objects.GameEvent) {
		room, hero, _, enemy := staged(t, "E")
		room.master(hero, Sword)
		hero.health = 100
		room.noteDelayOf(hero, 80*ms)
		room.guard(hero, true)
		room.run(300 * ms)
		room.setStamina(hero, stamina)
		room.fall(enemy, hero)
		room.actSeen(hero, skillOf("bash"), float64(room.clock.Now().UnixMilli()))
		room.run(tick)
		atkIs(t, "while the blow waits", hero, "bash")
		if len(hero.unsettled) != 1 {
			t.Fatalf("%d blows wait", len(hero.unsettled))
		}
		return room, hero, enemy, room.run(200 * ms)
	}
	// The blow costs 30, and Bash 24.375
	room, hero, enemy, events := bashes(35)
	if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBlock}) || hero.health != 100 || hero.stamina() != 0 {
		t.Errorf("met by %v with %d health and %v stamina left, want a block, 100 and 0", hows, hero.health, hero.stamina())
	}
	atkIs(t, "after the block", hero, "bash")
	if room.run(200 * ms); enemy.health != Skeleton.MaxHealth-41 {
		t.Errorf("Bash leaves %d health", enemy.health)
	}

	// 10 are missing 13.3 of the damage
	room, hero, enemy, events = bashes(10)
	if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBreak}) || hero.health != 86 || hero.stamina() > 5 {
		t.Errorf("met by %v with %d health and %v stamina left, want a break and 86", hows, hero.health, hero.stamina())
	}
	actIs(t, "after the break", hero, ActStagger)
	atkIs(t, "after the break", hero, "")
	room.run(time.Second)
	if !hero.clock.Now().Before(hero.cooldowns[levels.skill("bash")]) || enemy.health != Skeleton.MaxHealth {
		t.Errorf("after the break the cooldown is over, or the enemy has %d health", enemy.health)
	}
	room.use(hero, "bash")
	room.run(tick)
	atkIs(t, "in the cooldown", hero, "")
}

// AC1.8: nothing changes a skill from its wind-up on. no e2e because it needs exact ticks.
func TestActiveSkills_FixedAtTheWindup(t *testing.T) {
	t.Parallel()
	for _, skill := range activeSkills {
		room, hero, enemy := against(t, "R", skill.weapon, 60)
		held := hero.equipped
		if held == nil {
			held = room.lay("longsword-of-ann", Longsword, hero.x, hero.y)
			held.giveTo(hero)
		}
		room.use(hero, skill.id)
		room.run(tick)
		before := *hero.attack()
		room.act(hero, types.Action{Type: "resetSkills"})
		room.act(hero, types.Action{Type: "resetAttributes"})
		skillsBefore := hero.skillsText()
		room.learn(hero, skill.passive, 5)
		to, want := "", Sword
		if skill.weapon == Sword {
			to, want = held.GetID(), Longsword
		}
		room.equip(hero, to)
		room.run(skill.windup - tick)
		atkIs(t, "after unlearn", hero, skill.id)
		if *hero.attack() != before || hero.swing() != SwingWindup || skillsBefore != "" || hero.weapon() != skill.weapon {
			t.Errorf("%s: at the end of the wind-up it is %+v in %q, want %+v", skill.id, *hero.attack(), hero.swing(), before)
		}
		room.run(tick)
		if hero.swing() != SwingRecovery || hero.weapon() != skill.weapon {
			t.Errorf("%s: after the wind-up the hero is in %q with the %s", skill.id, hero.swing(), hero.weapon().ID)
		}
		if room.run(skill.recovery + tick); hero.weapon() != want {
			t.Errorf("%s: after it the hero has the %s", skill.id, hero.weapon().ID)
		}
		blows := max(1, before.Bolts)
		if enemy.health != Brute.MaxHealth-blows*before.Damage {
			t.Errorf("%s: %d health, want %d blows of %d", skill.id, enemy.health, blows, before.Damage)
		}
	}
}

// A skill that starts from under the guard has its own times too, though the guard goes down only after that.
func TestActiveSkills_FromTheGuard(t *testing.T) {
	t.Parallel()
	for _, skill := range activeSkills {
		room, hero, _ := against(t, "R", skill.weapon, 60)
		room.guard(hero, true)
		if room.run(tick); !hero.guardUp {
			t.Fatalf("%s: the guard is not up", skill.id)
		}
		room.use(hero, skill.id)
		room.run(tick)
		if hero.guardUp || hero.doingUntil.Sub(room.clock.Now()) != skill.windup {
			t.Errorf("%s: the wind-up lasts %v with the guard up: %v, want %v without it", skill.id, hero.doingUntil.Sub(room.clock.Now()), hero.guardUp, skill.windup)
		}
		room.run(skill.windup - tick)
		atkIs(t, "at the end of the wind-up", hero, skill.id)
		if hero.swing() != SwingWindup {
			t.Errorf("%s: the hero is in %q before the blow", skill.id, hero.swing())
		}
		if room.run(tick); hero.swing() != SwingRecovery {
			t.Errorf("%s: the hero is in %q after the blow", skill.id, hero.swing())
		}
	}
}

// AC1.9: when a skill can start again. no e2e because it needs exact ticks; the browser test of AC2.1 shows it on the
// page.
func TestActiveSkills_Cooldown(t *testing.T) {
	t.Parallel()
	const cooldown = 3800 * ms // Of Bash with 20 Strength
	// begun lets the hero start Bash, and returns when that was
	begun := func(t *testing.T) (*testRoom, *Actor, time.Time) {
		t.Helper()
		room, hero := alone(t)
		room.master(hero, Sword)
		room.use(hero, "bash")
		room.run(tick)
		atkIs(t, "at the start", hero, "bash")
		return room, hero, room.clock.Now()
	}
	// startsAtTheEnd presses Bash in each tick until it starts, which has to be as the cooldown ends
	startsAtTheEnd := func(t *testing.T, room *testRoom, hero *Actor, began time.Time) {
		t.Helper()
		for range 400 {
			room.use(hero, "bash")
			if room.run(tick); hero.usedSkill() != "" {
				break
			}
		}
		if after := room.clock.Now().Sub(began); after != cooldown {
			t.Errorf("Bash starts again after %v, want %v", after, cooldown)
		}
	}

	t.Run("exactly, and another one before", func(t *testing.T) {
		t.Parallel()
		room, hero, began := begun(t)
		cd, _ := hero.GetStateValue(StateCooldowns)
		if want := "bash:" + millisText(began.Add(cooldown).UnixMilli()); cd != want {
			t.Errorf("clients get the cooldowns %q, want %q", cd, want)
		}
		room.use(hero, "whirl")
		room.run(700 * ms) // It waits, but not that long
		atkIs(t, "a press at the start of the attack", hero, "")
		room.use(hero, "whirl")
		room.run(tick)
		atkIs(t, "after Bash", hero, "whirl")
		both, _ := hero.GetStateValue(StateCooldowns)
		if want := cd.(string) + ",whirl:" + millisText(room.clock.Now().Add(5700*ms).UnixMilli()); both != want {
			t.Errorf("clients get the cooldowns %q, want %q", both, want)
		}
		room.run(600 * ms)
		startsAtTheEnd(t, room, hero, began)
	})

	t.Run("a press waits 250 ms", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			early time.Duration
			want  string
		}{{240 * ms, "bash"}, {260 * ms, ""}} {
			room, hero, _ := begun(t)
			room.run(cooldown - tt.early)
			action := skillOf("bash")
			action.N = 7
			room.act(hero, action)
			room.run(tick)
			if wait, _ := hero.GetStateValue(StateWait); (wait == types.InputNumber(7)) != (tt.want != "") {
				t.Errorf("%v before the end clients get that %v waits", tt.early, wait)
			}
			room.run(tt.early - tick)
			atkIs(t, "at the end", hero, tt.want)
			room.run(tick)
			atkIs(t, "after it", hero, tt.want)
		}
	})

	for name, does := range map[string]func(room *testRoom, hero *Actor) *Actor{
		"death": func(room *testRoom, hero *Actor) *Actor {
			hero.health = 0
			room.run(tick)
			hero.diedAt = hero.diedAt.Add(-Hero.Respawn) // It comes back at once
			room.run(tick)
			return hero
		},
		"a stagger": func(room *testRoom, hero *Actor) *Actor {
			hero.stagger(800 * ms)
			room.run(800 * ms)
			return hero
		},
		"unlearn and learn": func(room *testRoom, hero *Actor) *Actor {
			room.run(700 * ms) // Until Bash is over
			room.act(hero, types.Action{Type: "resetSkills"})
			room.act(hero, types.Action{Type: "resetAttributes"})
			room.run(tick)
			room.learn(hero, "bash", 1)
			return hero
		},
		"a leave and a join": func(room *testRoom, hero *Actor) *Actor {
			room.leave("ann")
			room.run(time.Second)
			return room.rejoin("ann")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room, hero, began := begun(t)
			before, _ := hero.GetStateValue(StateCooldowns)
			hero = does(room, hero)
			room.run(tick)
			if after, _ := hero.GetStateValue(StateCooldowns); hero.dead || after != before || before == "" {
				t.Errorf("the hero is dead: %v, with the cooldowns %q, want %q", hero.dead, after, before)
			}
			startsAtTheEnd(t, room, hero, began)
		})
	}

	t.Run("a reset ends it", func(t *testing.T) {
		t.Parallel()
		room, hero, _ := begun(t)
		away := room.join("ben")
		room.master(away, Sword)
		room.use(away, "bash")
		room.run(tick)
		room.leave("ben")
		room.rules.Reset()
		clear(room.saved)
		clear(room.keepsakes)
		for _, a := range []*Actor{hero, room.rejoin("ben")} {
			room.master(a, Sword)
			if cd, _ := a.GetStateValue(StateCooldowns); cd != "" {
				t.Errorf("after a reset %s has the cooldowns %q", a.GetID(), cd)
			}
			room.use(a, "bash")
			room.run(tick)
			atkIs(t, "after a reset", a, "bash")
		}
	})

	t.Run("the world keeps it for as long as the longest runs", func(t *testing.T) {
		t.Parallel()
		room, _, _ := begun(t)
		room.leave("ann")
		if keepsake := room.keepsakes[engine.Owner{Username: "ann"}]; keepsake == nil || keepsake.For != cooldown {
			t.Errorf("ann leaves %+v behind, want %v", keepsake, cooldown)
		}
		room.join("ben")
		if room.leave("ben"); room.keepsakes[engine.Owner{Username: "ben"}] != nil {
			t.Error("ben, who used no skill, leaves something behind")
		}
	})

	// It is no part of what is saved
	t.Run("it is not saved", func(t *testing.T) {
		t.Parallel()
		room, _, _ := begun(t)
		room.leave("ann")
		for owner, document := range room.saved {
			var saved map[string]any
			if err := json.Unmarshal(document, &saved); err != nil {
				t.Fatal(err)
			}
			for key := range saved {
				if !slices.Contains([]string{"version", "username", "xp", "attributes", "skills", "slots", "items", "equipped"}, key) {
					t.Errorf("%v is saved with %q", owner, key)
				}
			}
		}
	})
}

// What is left of a cooldown goes along into another zone, whose clock is another one, also with a dead hero.
func TestPassage_KeepsCooldowns(t *testing.T) {
	t.Parallel()
	for _, isDead := range []bool{false, true} {
		room := passageRoom(t)
		hero := room.join("ann")
		room.master(hero, Sword)
		room.use(hero, "bash")
		room.run(time.Second)
		if hero.health = 100; isDead {
			hero.health = 0
			room.run(tick)
		}
		left := hero.cooldowns[levels.skill("bash")].Sub(room.clock.Now())
		had := hero.pack()
		room.leave("ann")
		next := passageRoom(t)
		next.saved = room.saved
		next.clock.Advance(time.Hour)
		came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Passage: "west", Luggage: had}})
		if got := came.cooldowns[levels.skill("bash")].Sub(next.clock.Now()); got != left || left <= 0 || len(came.cooldowns) != 1 {
			t.Errorf("dead %v: %v is left after the passage, want %v", isDead, got, left)
		}
	}
}

// Refused actions do not say what was sent, and an event that names an enemy does nothing. The ways in are those of
// AC1.10.
func TestActiveSkills_ParseRefused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	for _, target := range []string{"", "luck<script>", "BASH", "edge", "vigor", "str"} {
		_, err := room.rules.ParseAction(hero.GetID(), types.Action{Type: "skill", Target: target})
		if err == nil || !strings.HasPrefix(err.Error(), "Invalid action") || target != "" && strings.Contains(err.Error(), target) {
			t.Errorf("skill %q: the error is %v", target, err)
		}
	}
	if _, err := room.rules.ParseAction(enemy.GetID(), types.Action{Type: "skill", Target: "bash"}); err == nil || !strings.HasPrefix(err.Error(), "Invalid action") {
		t.Errorf("for an enemy: the error is %v", err)
	}
	enemy.Handle(room.rules.event(EventUseSkillInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataTarget: "bash"}), nil)
	if enemy.pressed != nil || enemy.brain.controlled {
		t.Error("the press of a skill does something for an enemy")
	}
	for _, key := range []string{StateUsedSkill, StateCooldowns} {
		if _, has := enemy.GetStateValue(key); has {
			t.Errorf("an enemy has the state %s", key)
		}
	}
}

// AC1.11: a world of the version before active skills opens with all that it had, and is saved in the new version. no e2e because it
// needs an older world.
func TestLoad_BeforeActiveSkills(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	room = loadedRoom(t, room.gameMap, `{"Zones": {"test": {"version": 7, "items": [{"id": "item-1-1", "kind": "bow", "x": 30, "y": 30}]}}, "Heroes": {
		"username:ANN": {"version": 7, "xp": 805, "attributes": {"str": 2, "con": 10}, "skills": {"edge": 1, "vigor": 1, "bulwark": 2}}}}`)
	if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
		t.Errorf("the world is refused: %v", err)
	}
	if len(room.rules.items) != 1 {
		t.Errorf("the zone has %d items", len(room.rules.items))
	}
	hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
	room.run(tick)
	attributesAre(t, "opened", hero, "str:2,con:10")
	skillsAre(t, "opened", hero, "edge:1,vigor:1,bulwark:2")
	room.act(hero, types.Action{Type: "resetSkills"})
	room.learn(hero, "bash", 2)
	room.run(tick)
	room.save()
	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	for what, document := range map[string]json.RawMessage{"zone": zone, "hero": room.saved[engine.Owner{Username: "ANN"}]} {
		if version, err := versionOf(document); err != nil || version != savedVersion {
			t.Errorf("the %s is saved as %s, want version %d", what, document, savedVersion)
		}
	}
	saved, err := readHero(room.saved[engine.Owner{Username: "ANN"}])
	if err != nil || !reflect.DeepEqual(saved.Skills, savedPoints{"bash": 2}) {
		t.Errorf("saved are %+v, %v", saved, err)
	}
}
