package quest

import (
	"math"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine/types"
)

// dodge sends a press of the roll in a direction.
func (r *testRoom) dodge(hero *Actor, direction float64) {
	r.act(hero, types.Action{Type: "dodge", Direction: direction})
}

// attacked lets an enemy attack once towards a hero that stands in its way, with another hero behind that one.
// The first hero rolls on the spot after rollAt ticks, or never if that is negative, and the one behind never
// rolls. It returns the ticks after which the first hero is hit, and those after which the one behind is.
func attacked(t *testing.T, cell string, rollAt int) (hits, hitsBehind []int) {
	t.Helper()
	room, hero := field(t, empty(60, 40), cell)
	behind, enemy := room.join("ben"), room.enemy(0)
	enemy.kind.SpeedPxPerSec = 0
	room.settle(enemy, 400, 400)
	distance := 40.0
	if cell != "E" {
		distance = 150
	}
	room.put(hero, 400+distance, 400)
	room.put(behind, 400+distance+60, 400)
	// On the spot, so that the attack reaches it at the same time as without the roll
	hero.kind.Roll.SpeedPxPerSec = 0
	health := hero.health
	for i := range 150 {
		if i == rollAt {
			room.dodge(hero, 0)
		}
		for _, hit := range hitsBy(room.run(tick), enemy) {
			if hit.Data["objectID"] == hero.GetID() {
				hits = append(hits, i)
			} else {
				hitsBehind = append(hitsBehind, i)
			}
		}
		if i == rollAt && hero.act() != ActRoll {
			t.Fatalf("%s: the hero does not roll", cell)
		}
		if enemy.swing() == SwingRecovery {
			enemy.doingUntil = room.clock.Now().Add(time.Hour) // It attacks only once
		}
	}
	if lost := health - hero.health; lost != len(hits)*enemy.kind.Attack.Damage {
		t.Errorf("%s: %d hits took %d health", cell, len(hits), lost)
	}
	return hits, hitsBehind
}

// AC2.2: a sweep, a bolt and a charge that come in the first 300 ms of a roll do no harm, and full harm
// after that, also while the hero still moves.
func TestRoll_IFrames(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		without, _ := attacked(t, cell, -1)
		if len(without) != 1 {
			t.Fatalf("%s: hits after the ticks %v without a roll, want one", cell, without)
		}
		for _, tt := range []struct {
			// into is how long the roll has run as the attack comes
			into     time.Duration
			wantHits int
		}{
			{0, 0}, {tick, 0}, {260 * time.Millisecond, 0}, {280 * time.Millisecond, 0},
			{300 * time.Millisecond, 1}, {320 * time.Millisecond, 1}, {380 * time.Millisecond, 1},
			{400 * time.Millisecond, 1}, {460 * time.Millisecond, 1},
		} {
			hits, _ := attacked(t, cell, without[0]-int(tt.into/tick))
			if len(hits) != tt.wantHits || (len(hits) == 1 && hits[0] != without[0]) {
				t.Errorf("%s, %v into the roll: hits after the ticks %v, want %d after %d", cell, tt.into, hits, tt.wantHits, without[0])
			}
		}
	}
}

// AC2.3: a charge and a bolt that first touch a hero at the end of its i-frames do not hurt it after them,
// though they touch it still, and go on to the next hero.
func TestRoll_AttackSettlesOnce(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"A", "R"} {
		without, behindWithout := attacked(t, cell, -1)
		if (len(behindWithout) == 0) != (cell == "A") {
			t.Fatalf("%s: the hero behind is hit after the ticks %v", cell, behindWithout)
		}
		// In its last tick
		last := int(Hero.Roll.IFrames/tick) - 1
		if hits, behind := attacked(t, cell, without[0]-last); len(hits) != 0 || len(behind) != 1 {
			t.Errorf("%s: %d hits on the hero that rolls and %d on the one behind, want 0 and 1", cell, len(hits), len(behind))
		}
		// The attack touches the hero in more than one tick, so it is not over by itself
		if hits, _ := attacked(t, cell, without[0]-last-1); len(hits) != 1 {
			t.Errorf("%s: %d hits after the i-frames, want 1", cell, len(hits))
		}
	}
}

// AC2.4: a roll goes 108 px in its direction in 400 ms and then stands for 250 ms, whatever keys are held.
// Walls stop it or let it slide along, and enemies are not in its way.
func TestRoll_DirectionsAndWalls(t *testing.T) {
	t.Parallel()
	const side = 108 * math.Sqrt2 / 2
	open, wall := empty(60, 40), empty(60, 40)
	for y := 10; y < 30; y++ {
		wall = with(wall, 35, y, 'B') // From x = 700
	}
	for _, tt := range []struct {
		name         string
		rows         []string
		x, direction float64
		held         string
		enemyAt      float64
		wantX, wantY float64
	}{
		{"right", open, 600, 0, "", 0, 108, 0},
		{"down", open, 600, math.Pi / 2, "", 0, 0, 108},
		{"left", open, 600, math.Pi, "", 0, -108, 0},
		{"up", open, 600, -math.Pi / 2, "", 0, 0, -108},
		{"up as a whole turn less", open, 600, 3 * math.Pi / 2, "", 0, 0, -108},
		{"down and right", open, 600, math.Pi / 4, "", 0, side, side},
		{"up and left", open, 600, -3 * math.Pi / 4, "", 0, -side, -side},
		{"left with a key held to the right", open, 600, math.Pi, "D", 0, -108, 0},
		{"into a wall", wall, 660, 0, "", 0, 700 - 14 - 660, 0},
		{"along a wall", wall, 660, math.Pi / 4, "", 0, 700 - 14 - 660, side},
		{"through an enemy", open, 600, 0, "", 650, 108, 0},
	} {
		room, hero := field(t, tt.rows, "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		if tt.enemyAt > 0 {
			room.settle(enemy, tt.enemyAt, 400)
		}
		room.put(hero, tt.x, 400)
		room.press(hero, tt.held, true)
		at := func(what string, wantX, wantY float64) {
			t.Helper()
			if math.Abs(hero.x-tt.x-wantX) > 0.01 || math.Abs(hero.y-400-wantY) > 0.01 {
				t.Errorf("%s: %s the hero has gone (%v, %v), want (%v, %v)", tt.name, what, hero.x-tt.x, hero.y-400, wantX, wantY)
			}
		}
		room.dodge(hero, tt.direction)
		room.run(tick)
		if tt.rows[20][35] != 'B' {
			at("after a tick", tt.wantX/20, tt.wantY/20)
			if dx, _ := hero.GetStateValue("dx"); math.Abs(dx.(float64)-270*math.Cos(tt.direction)) > 0.01 {
				t.Errorf("%s: dx = %v", tt.name, dx)
			}
		}
		staminaIs(t, tt.name, hero, 75)
		room.run(380 * time.Millisecond)
		at("in 400 ms", tt.wantX, tt.wantY)
		if act, _ := hero.GetStateValue(StateAct); act != ActRoll {
			t.Errorf("%s: after 380 ms the hero is in %q", tt.name, act)
		}
		for range 13 { // From 400 to 640 ms
			room.run(tick)
			at("in its recovery", tt.wantX, tt.wantY)
			if act, _ := hero.GetStateValue(StateAct); act != ActRecover || hero.dx != 0 || hero.dy != 0 {
				t.Errorf("%s: in its recovery the hero is in %q and moves by (%v, %v)", tt.name, act, hero.dx, hero.dy)
			}
		}
		room.run(tick)
		if act, _ := hero.GetStateValue(StateAct); act != "" || (hero.dx != 0) != (tt.held != "") {
			t.Errorf("%s: after 660 ms the hero is in %q and moves by %v", tt.name, act, hero.dx)
		}
	}
}

// A roll ends where it should also with ticks of uneven length.
func TestRoll_UnevenTicks_SameWay(t *testing.T) {
	t.Parallel()
	for _, step := range []time.Duration{7 * time.Millisecond, 33 * time.Millisecond, 90 * time.Millisecond} {
		room, hero := alone(t)
		room.run(step)
		x := hero.x
		room.dodge(hero, 0)
		for range time.Second / step {
			room.clock.Advance(step)
			room.rules.AfterTick(room.objects)
		}
		if math.Abs(hero.x-x-108) > 0.01 || hero.act() != "" {
			t.Errorf("in ticks of %v the hero rolls %v px and is in %q, want 108", step, hero.x-x, hero.act())
		}
	}
}

// AC2.5: in a roll a hero neither attacks, turns, changes its weapon nor rolls again, and in an attack it does
// not roll. What was pressed in the last 250 ms comes at the end, the newer of a roll and an attack, and an
// action with an item comes whenever it was pressed.
func TestRoll_OneThingAtATime(t *testing.T) {
	t.Parallel()
	attack := func(room *testRoom, hero *Actor) { room.strikeAhead(hero) }
	roll := func(room *testRoom, hero *Actor) { room.dodge(hero, math.Pi) }
	rollBack := func(room *testRoom, hero *Actor) { room.dodge(hero, 0) }
	both := func(first, second func(*testRoom, *Actor)) func(*testRoom, *Actor) {
		return func(room *testRoom, hero *Actor) { first(room, hero); second(room, hero) }
	}
	const rolls, strikes = 660 * time.Millisecond, 400 * time.Millisecond
	for _, tt := range []struct {
		name  string
		first func(*testRoom, *Actor)
		lasts time.Duration
		press func(*testRoom, *Actor)
		early time.Duration
		want  string // What the hero is in as soon as the first is over
	}{
		{"an attack late in a roll", roll, rolls, attack, 240 * time.Millisecond, SwingWindup},
		{"an attack early in a roll", roll, rolls, attack, 260 * time.Millisecond, ""},
		{"a roll late in a roll", roll, rolls, roll, 240 * time.Millisecond, ActRoll},
		{"a roll early in a roll", roll, rolls, roll, 260 * time.Millisecond, ""},
		{"a roll late in an attack", attack, strikes, roll, 240 * time.Millisecond, ActRoll},
		{"a roll early in an attack", attack, strikes, roll, 260 * time.Millisecond, ""},
		{"a roll and then an attack in a roll", roll, rolls, both(roll, attack), 100 * time.Millisecond, SwingWindup},
		{"an attack and then a roll in a roll", roll, rolls, both(attack, roll), 100 * time.Millisecond, ActRoll},
		{"an attack and then a roll in an attack", attack, strikes, both(attack, roll), 100 * time.Millisecond, ActRoll},
		{"an attack while a roll moves", roll, rolls, attack, 560 * time.Millisecond, ""},
		{"a roll while a roll moves", roll, rolls, rollBack, 560 * time.Millisecond, ""},
	} {
		room, hero := alone(t)
		tt.first(room, hero)
		room.run(tick)
		busy := hero.doing
		if busy != ActRoll && busy != SwingWindup {
			t.Fatalf("%s: the hero is in %q after the first press", tt.name, busy)
		}
		room.run(tt.lasts - tt.early)
		before, stamina, dx := hero.doing, hero.staminaLeft, hero.dx
		tt.press(room, hero)
		room.run(tick)
		if before == ActRoll && (hero.doing != ActRoll || hero.dx != dx) {
			t.Errorf("%s: the hero is in %q and moves by %v, want its roll by %v to go on", tt.name, hero.doing, hero.dx, dx)
		}
		for ; hero.doingUntil.After(room.clock.Now()) && hero.pressed != nil; room.run(tick) {
			if hero.staminaLeft != stamina {
				t.Fatalf("%s: paid for before it begins", tt.name)
			}
		}
		if before == "" {
			t.Fatalf("%s: the press came after the end", tt.name)
		}
		for i := 0; tt.want == "" && i < 40; i++ {
			if hero.staminaLeft != stamina {
				t.Fatalf("%s: a press that was forgotten takes effect", tt.name)
			}
			room.run(tick)
		}
		if hero.doing != tt.want {
			t.Errorf("%s: then the hero is in %q, want %q", tt.name, hero.doing, tt.want)
		}
	}

	// The direction and the weapon stay to the end
	room, hero := alone(t)
	bow := room.arm(hero, Bow)
	room.equip(hero, "")
	room.run(tick)
	if hero.weapon() != Sword {
		t.Fatalf("the hero fights with the %s", hero.weapon().ID)
	}
	room.look(hero, 1)
	room.dodge(hero, 0)
	room.run(tick)
	room.look(hero, 2)
	room.equip(hero, bow.GetID())
	for range 32 {
		if room.run(tick); hero.act() == "" || hero.dir != 1 || hero.weapon() != Sword {
			t.Fatalf("in %q the hero looks to %v and has the %s, want 1 and the sword", hero.act(), hero.dir, hero.weapon().ID)
		}
	}
	if room.run(tick); hero.act() != "" || hero.dir != 2 || hero.weapon() != Bow {
		t.Errorf("after the roll the hero is in %q, looks to %v and has the %s, want 2 and the bow", hero.act(), hero.dir, hero.weapon().ID)
	}
}

// A roll that waits, for the end of an attack or for stamina, keeps the direction from when it was pressed,
// and one without stamina is forgotten after 250 ms.
func TestRoll_Waits_KeepsDirection(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	room.setStamina(hero, 0)
	room.run(Hero.Stamina.Pause - 300*time.Millisecond)
	room.dodge(hero, math.Pi)
	room.run(320 * time.Millisecond)
	if hero.act() != "" {
		t.Fatal("a roll that was pressed 320 ms ago without stamina begins")
	}
	room.setStamina(hero, 0)
	room.run(Hero.Stamina.Pause - 100*time.Millisecond)
	room.dodge(hero, math.Pi)
	room.look(hero, 0)
	room.key(hero, "S", true)
	x, y := hero.x, 0.0
	for range 6 {
		y = hero.y
		room.run(tick)
	}
	if hero.act() != ActRoll || hero.x >= x || hero.y != y {
		t.Errorf("the hero is in %q and goes from (%v, %v) to (%v, %v), want a roll to the left", hero.act(), x, y, hero.x, hero.y)
	}
	staminaIs(t, "a roll with the last bit", hero, 0)
}

// AC2.6: a dead hero and a spectator do not roll. One that names an enemy is refused, and the enemy goes on
// with its script.
func TestDodge_Refused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	room.settle(enemy, 400, 400)
	room.put(hero, 560, 400)
	room.run(200 * time.Millisecond)
	if enemy.brain.target != hero {
		t.Fatal("the enemy does not chase the hero")
	}
	if event, err := room.rules.ParseAction(enemy.GetID(), types.Action{Type: "dodge"}); err == nil || !strings.HasPrefix(err.Error(), "Invalid action") {
		t.Errorf("a dodge of an enemy gives %v, %v, want an invalid action", event, err)
	}
	x := enemy.x
	if room.run(200 * time.Millisecond); enemy.brain.controlled || enemy.x <= x || enemy.act() != "" {
		t.Errorf("after it the enemy is controlled = %v, in %q and at %v, want it to go on from %v", enemy.brain.controlled, enemy.act(), enemy.x, x)
	}
	if act, exists := enemy.GetStateValue(StateAct); exists {
		t.Errorf("an enemy has the state act: %v", act)
	}

	hero.health = 0
	room.run(tick)
	x = hero.x
	room.dodge(hero, 0)
	if room.run(tick); hero.act() != "" || hero.pressed != nil || hero.x != x {
		t.Error("a dead hero rolls")
	}

	// The room has no hero of a spectator, so nobody takes the event
	room.leave("ann")
	event, err := room.rules.ParseAction("ann", types.Action{Type: "dodge"})
	if err != nil {
		t.Fatal(err)
	}
	room.apply(event)
	if room.run(tick); room.rules.Stats()["ann"] != nil || enemy.act() != "" {
		t.Error("the dodge of a spectator does something")
	}
	back := room.rejoin("ann")
	if room.run(tick); !back.dead || back.act() != "" {
		t.Error("one that comes back rolls")
	}
}
