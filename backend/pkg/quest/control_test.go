package quest

import (
	"math"
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

// look sends an actor the input that turns it.
func (r *testRoom) look(a *Actor, direction float64) {
	r.act(a, types.Action{Type: "direction", Direction: direction})
}

// engaged returns a room with one enemy of a kind that has the hero as its target, 200 px to its
// left, and has not begun an attack. Its home is where it stands. The hero never dies.
func engaged(t *testing.T, cell string) (*testRoom, *Actor, *Actor) {
	t.Helper()
	room, hero := field(t, empty(60, 40), cell)
	enemy := room.enemy(0)
	hero.health = 1 << 30
	room.settle(enemy, 600, 400)
	room.put(hero, 400, 400)
	enemy.brain.target = hero
	return room, enemy, hero
}

// An engaged enemy goes where its inputs say, at the speed of its kind, and looks there too.
func TestControlledEnemy_Engaged_FollowsInputs(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		room, enemy, hero := engaged(t, cell)
		if !room.rules.Controls(enemy) || !room.rules.Controls(hero) || room.rules.Controls(newCheckpoint("test", "c", 0, 0)) {
			t.Error("a step can control something else than heroes and enemies")
		}
		room.key(enemy, "D", true)
		room.look(enemy, 1)
		room.run(400 * time.Millisecond)
		if walked, want := enemy.x-600, 0.4*enemy.kind.SpeedPxPerSec; math.Abs(walked-want) > 0.01 || enemy.y != 400 {
			t.Errorf("%s: walked %v px to the right, want %v", enemy.kind.ID, walked, want)
		}
		if enemy.dir != 1 || enemy.swing() != "" {
			t.Errorf("%s: looks to %v in %q, want 1 and no attack of its script", enemy.kind.ID, enemy.dir, enemy.swing())
		}
		if state, _ := enemy.GetStateValue(StateEngaged); state != true {
			t.Errorf("%s: the state says engaged = %v", enemy.kind.ID, state)
		}
		if state, _ := enemy.GetStateValue(StateControlled); state != true {
			t.Errorf("%s: the state says controlled = %v while inputs move it", enemy.kind.ID, state)
		}
		room.run(controlFor)
		if state, _ := enemy.GetStateValue(StateControlled); state != false {
			t.Errorf("%s: the state says controlled = %v without inputs", enemy.kind.ID, state)
		}
		if _, exists := hero.GetStateValue(StateEngaged); exists {
			t.Error("a hero has the state key of enemies")
		}
	}
}

// AC1.2
func TestControlledEnemy_Attack_KeepsTelegraph(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		room, enemy, _ := engaged(t, cell)
		attack := enemy.kind.Attack
		room.look(enemy, 1)
		room.key(enemy, "SPACE", true)
		room.run(tick)
		lasted := make(map[string]time.Duration)
		for enemy.swing() != "" {
			lasted[enemy.swing()] += tick
			if enemy.dir != 1 {
				t.Fatalf("%s: turned to %v in its %s", enemy.kind.ID, enemy.dir, enemy.swing())
			}
			x, y := enemy.x, enemy.y
			// Everything that could cut it short, but no press late enough to begin the next one
			room.look(enemy, 2)
			room.key(enemy, "D", lasted[enemy.swing()]%(2*tick) == 0)
			room.key(enemy, "SPACE", lasted[SwingRecovery] == 0)
			before := enemy.swing()
			room.run(tick)
			if before != SwingStrike && enemy.swing() == before && (enemy.x != x || enemy.y != y) {
				t.Fatalf("%s: walks in its %s", enemy.kind.ID, before)
			}
			if lasted[SwingWindup] > 10*time.Second {
				t.Fatalf("%s: the wind-up never ends", enemy.kind.ID)
			}
		}
		// Each part ends with the first tick at or after its end
		ticks := func(d time.Duration) time.Duration { return (d + tick - 1) / tick * tick }
		recovery := ticks(attack.Windup+attack.Recovery) - ticks(attack.Windup)
		if lasted[SwingWindup] != ticks(attack.Windup) || lasted[SwingRecovery] != recovery {
			t.Errorf("%s: %v, want a wind-up of %v and a recovery of %v", enemy.kind.ID, lasted, attack.Windup, attack.Recovery)
		}
		if enemy.dir != 2 {
			t.Errorf("%s: after its attack it looks to %v, want 2 as its input says", enemy.kind.ID, enemy.dir)
		}
	}
}

// AC1.3
func TestControlledEnemy_NotEngaged_FollowsScript(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	room.settle(enemy, 600, 400)
	room.put(enemy, 700, 400)
	step := func() {
		room.key(enemy, "D", true)
		room.look(enemy, 1)
		room.key(enemy, "SPACE", true)
		room.run(200 * time.Millisecond)
	}
	for range 10 {
		step()
	}
	if enemy.distanceTo(600, 400) > arrivedPx || enemy.swing() != "" {
		t.Errorf("without a target it is at (%v, %v) in %q, want back at its home", enemy.x, enemy.y, enemy.swing())
	}
	if state, _ := enemy.GetStateValue(StateEngaged); state != false {
		t.Errorf("the state says engaged = %v", state)
	}
	if state, _ := enemy.GetStateValue(StateControlled); state != false {
		t.Errorf("the state says controlled = %v of an enemy that is not engaged", state)
	}

	room.put(hero, 400, 400)
	x := enemy.x
	step()
	if enemy.swing() != SwingWindup || enemy.dir != 1 || enemy.x != x {
		t.Errorf("once engaged it is in %q and looks to %v, want the attack of its inputs", enemy.swing(), enemy.dir)
	}
	room.key(enemy, "SPACE", false)
	for enemy.swing() != "" {
		room.look(enemy, 1)
		room.run(tick)
	}
	x = enemy.x
	room.key(enemy, "D", true)
	if room.run(200 * time.Millisecond); enemy.x < x+0.19*Skeleton.SpeedPxPerSec {
		t.Errorf("once engaged it walks %v px, want to the right as its key says", enemy.x-x)
	}
}

// AC1.4
func TestControlledEnemy_InputStops_FollowsScript(t *testing.T) {
	t.Parallel()
	room, enemy, _ := engaged(t, "E")
	room.key(enemy, "D", true)
	room.run(controlFor - tick)
	if x := enemy.x; x <= 600 || enemy.dir != math.Pi/2 {
		t.Fatalf("480 ms after its input it is at x = %v and looks to %v, want still on its way", x, enemy.dir)
	}
	x := enemy.x
	if room.run(tick); enemy.x >= x || len(enemy.held) != 0 {
		t.Error("500 ms after its input it does not go to the hero, as its script does")
	}

	// In an attack: the script takes over after its end, and the direction is that of its beginning
	room, enemy, hero := engaged(t, "E")
	room.look(enemy, 1)
	room.key(enemy, "SPACE", true)
	room.run(tick)
	for passed := time.Duration(0); passed < Skeleton.Attack.Windup+Skeleton.Attack.Recovery; passed += tick {
		if enemy.swing() == "" || enemy.dir != 1 {
			t.Fatalf("%v into the attack it is in %q and looks to %v", passed, enemy.swing(), enemy.dir)
		}
		room.run(tick)
	}
	x = enemy.x
	if room.run(tick); enemy.x >= x || enemy.brain.target != hero {
		t.Error("after the attack it does not go to the hero, as its script does")
	}
}

// The rules drop the target of a controlled enemy when it dies, leaves, is too far from the enemy's
// home, or has been out of sight for 3 s, and not where the enemy last saw it, as the script does.
func TestControlledEnemy_LosesTarget(t *testing.T) {
	t.Parallel()
	run := func(room *testRoom, enemy *Actor, d time.Duration) {
		for range d / tick {
			room.look(enemy, 1)
			room.run(tick)
		}
	}
	for name, lose := range map[string]func(room *testRoom, hero *Actor){
		"dies":        func(_ *testRoom, hero *Actor) { hero.health = 0 },
		"leaves":      func(room *testRoom, _ *Actor) { room.rules.PlayerLeft("ann", false) },
		"is too far":  func(room *testRoom, hero *Actor) { room.put(hero, 600-LeashPx-1, 400) },
		"is at leash": nil,
	} {
		room, enemy, hero := engaged(t, "E")
		run(room, enemy, time.Second)
		if lose == nil {
			room.put(hero, 600-LeashPx+1, 400)
			if run(room, enemy, time.Second); enemy.brain.target == nil {
				t.Errorf("%s: it has lost its target", name)
			}
			continue
		}
		lose(room, hero)
		if run(room, enemy, 2*tick); enemy.brain.target != nil {
			t.Errorf("%s: it still has its target", name)
		}
	}

	room, enemy, hero := engaged(t, "E")
	run(room, enemy, time.Second)
	room.put(hero, 600-SightPx-1, 400)
	enemy.brain.seenX, enemy.brain.seenY = enemy.x, enemy.y // Where the script gives up at once
	if run(room, enemy, forgetAfter-tick); enemy.brain.target != hero {
		t.Error("it has forgotten a hero that it saw less than 3 s ago")
	}
	if run(room, enemy, tick); enemy.brain.target != nil {
		t.Error("it still knows a hero that it has not seen for 3 s")
	}
}

func TestReset_EndsControl(t *testing.T) {
	t.Parallel()
	room, enemy, hero := engaged(t, "E")
	room.key(enemy, "D", true)
	room.run(tick)
	room.rules.Reset()
	room.settle(enemy, 600, 400)
	room.put(hero, 400, 400)
	if room.run(5 * tick); enemy.x >= 600 {
		t.Error("an input from before the reset still controls the enemy")
	}
}

// AC1.5: with one skeleton controlled, the others play tick by tick as they do without it.
func TestControlledEnemy_OthersFollowScript(t *testing.T) {
	t.Parallel()
	const ticks = 500
	played := func(control bool) (others, controlled []map[string]interface{}) {
		room, hero := field(t, empty(60, 40), "EEAR")
		var enemies []*Actor
		for i := range 4 {
			enemies = append(enemies, room.enemy(i))
			enemies[i].health = 1 << 30
		}
		hero.health = 1 << 30
		room.put(hero, 600, 400)
		// Far enough apart not to push each other
		room.settle(enemies[0], 600, 180)
		room.settle(enemies[1], 400, 400)
		room.settle(enemies[2], 600, 600)
		room.settle(enemies[3], 820, 400)
		for i := range ticks {
			if control {
				room.key(enemies[0], "W", true)
				room.look(enemies[0], float64(i%6))
			}
			room.run(tick)
			for _, enemy := range enemies[1:] {
				others = append(others, enemy.GetState())
			}
			controlled = append(controlled, enemies[0].GetState())
		}
		return others, controlled
	}
	others, scripted := played(false)
	beside, controlled := played(true)
	if reflect.DeepEqual(scripted, controlled) {
		t.Fatal("the controlled enemy follows its script, so the test shows nothing")
	}
	attacks := make(map[any]bool)
	for i := range others {
		if !reflect.DeepEqual(others[i], beside[i]) {
			t.Fatalf("beside a controlled enemy another one is %v after tick %d, want %v", beside[i], i/3, others[i])
		}
		if others[i][StateSwing] == SwingRecovery {
			attacks[others[i][StateKind]] = true
		}
	}
	if len(attacks) != 3 {
		t.Errorf("only %v attack, want one of each kind", attacks)
	}
}

// Enemies have the statistics of heroes: the kills of heroes that they harmed, their deaths, the
// damage they did.
func TestStats_OfEnemies(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(with(empty(40, 40), 20, 20, 'E'), 2, 2, 'A'), 22, 20, '@')...)
	enemy, archer, hero := room.enemy(0), room.enemy(1), room.join("ann")
	for range 1000 {
		if hero.dead {
			break
		}
		room.run(tick)
	}
	enemy.health = 0
	room.run(tick)
	stats := room.rules.Stats()
	if got, want := stats[enemy.GetID()], (engine.Stats{"kills": 1, "deaths": 1, "damage": float64(Hero.MaxHealth)}); !reflect.DeepEqual(got, want) {
		t.Errorf("the statistics of the enemy are %v, want %v", got, want)
	}
	if got, want := stats[archer.GetID()], (engine.Stats{"kills": 0, "deaths": 0, "damage": 0}); !reflect.DeepEqual(got, want) {
		t.Errorf("the statistics of one that did nothing are %v, want %v", got, want)
	}
	room.rules.Reset()
	if got := room.rules.Stats()[enemy.GetID()]; got["kills"]+got["deaths"]+got["damage"] != 0 {
		t.Errorf("after a reset the statistics are %v", got)
	}
}
