package quest

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// guard presses the button of the guard, or lets go of it.
func (r *testRoom) guard(hero *Actor, isDown bool) {
	r.act(hero, types.Action{Type: "guard", IsDown: isDown})
}

// actIs fails the test unless clients get this act of an actor.
func actIs(t *testing.T, what string, a *Actor, want string) {
	t.Helper()
	if act, _ := a.GetStateValue(StateAct); act != want {
		t.Errorf("%s: %s is in %q, want %q", what, a.GetID(), act, want)
	}
}

// met returns how a hero met each blow of an attacker with its guard, in their order.
func met(events []*game_objects.GameEvent, attacker, hero *Actor) []string {
	var hows []string
	for _, event := range ofType(events, EventActorDefended) {
		if event.Data["attackerID"] == attacker.GetID() && event.Data["objectID"] == hero.GetID() {
			hows = append(hows, event.Data["how"].(string))
		}
	}
	return hows
}

// facing returns a room in which an enemy that stays where it is attacks the hero to its right. The hero looks
// at it, and another hero stands behind the first one.
func facing(t *testing.T, cell string) (room *testRoom, hero, behind, enemy *Actor) {
	t.Helper()
	room, hero = field(t, empty(60, 40), cell)
	behind, enemy = room.join("ben"), room.enemy(0)
	enemy.kind.SpeedPxPerSec = 0
	room.settle(enemy, 400, 400)
	distance := 40.0
	if cell != "E" {
		distance = 150
	}
	room.put(hero, 400+distance, 400)
	room.put(behind, 400+distance+60, 400)
	room.look(hero, math.Pi)
	return room, hero, behind, enemy
}

// nextBlow lets time pass until the attack of the enemy that comes next is over, and returns the events of it.
func (r *testRoom) nextBlow(enemy *Actor) []*game_objects.GameEvent {
	r.t.Helper()
	r.put(enemy, 400, 400) // Where it charged from
	events := r.untilSwing(enemy, SwingWindup)
	events = append(events, r.untilSwing(enemy, SwingRecovery)...)
	for range 100 {
		if len(r.bolts()) == 0 {
			return events
		}
		events = append(events, r.run(tick)...)
	}
	r.t.Fatal("the bolt never ends")
	return nil
}

// AC1.2: what each blow costs, how many full stamina holds, and what the one that breaks the guard takes.
func TestGuard_CostAndBreak(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cell string
		// stamina is what is left after each blow that the guard holds, and wantLost the health that the next takes
		stamina  []float64
		wantLost int
	}{
		{"E", []float64{70, 40, 10}, 14},
		{"A", []float64{77.5, 55, 32.5, 10}, 9},
		{"R", []float64{47.5}, 4},
	} {
		room, hero, _, enemy := facing(t, tt.cell)
		room.guard(hero, true)
		for i, want := range tt.stamina {
			events := room.nextBlow(enemy)
			if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBlock}) || hero.health != 100 || hero.stamina() != want {
				t.Fatalf("%s: blow %d is met by %v and leaves %d health and %v stamina, want a block, 100 and %v",
					tt.cell, i+1, hows, hero.health, hero.stamina(), want)
			}
			for _, event := range ofType(events, EventActorHit) {
				if event.Data["objectID"] == hero.GetID() {
					t.Errorf("%s: the clients hear of a hit that was blocked", tt.cell)
				}
			}
			staminaIs(t, tt.cell, hero, int(math.Ceil(want)))
			actIs(t, tt.cell, hero, ActGuard)
		}
		dealt := enemy.stats.damage
		var defended, hit *game_objects.GameEvent
		for defended == nil {
			if enemy.swing() == SwingRecovery {
				room.put(enemy, 400, 400)
			}
			events := room.run(tick)
			if found := ofType(events, EventActorDefended); len(found) > 0 {
				defended = found[0]
				if hits := ofType(events, EventActorHit); len(hits) == 1 {
					hit = hits[0]
				}
			}
		}
		want := map[string]interface{}{"objectID": "ann", "attackerID": enemy.GetID(), "how": "break", "x": hero.x, "y": hero.y}
		if !reflect.DeepEqual(defended.Data, want) {
			t.Errorf("%s: the event %v, want %v", tt.cell, defended.Data, want)
		}
		if hit == nil || hit.Data["damage"] != tt.wantLost || hero.health != 100-tt.wantLost || enemy.stats.damage-dealt != tt.wantLost {
			t.Errorf("%s: the break leaves %d health with the hit %v, want %d lost", tt.cell, hero.health, hit, tt.wantLost)
		}
		staminaIs(t, tt.cell+" broke the guard", hero, 0)
		actIs(t, tt.cell+" broke the guard", hero, ActStagger)
		// Without the pause of 800 ms
		room.run(500 * time.Millisecond)
		staminaIs(t, tt.cell+", 500 ms later", hero, 20)
	}

	// Exactly what is left does not break it. With nothing left the next one does, and all of it gets through
	room, hero, _, enemy := facing(t, "E")
	room.setStamina(hero, 30)
	room.guard(hero, true)
	if hows := met(room.nextBlow(enemy), enemy, hero); !slices.Equal(hows, []string{DefenceBlock}) || hero.health != 100 {
		t.Errorf("a blow for all that is left is met by %v and leaves %d health", hows, hero.health)
	}
	staminaIs(t, "all of it is spent", hero, 0)
	actIs(t, "without stamina", hero, ActGuard)
	if hows := met(room.nextBlow(enemy), enemy, hero); !slices.Equal(hows, []string{DefenceBreak}) || hero.health != 80 {
		t.Errorf("a blow without stamina is met by %v and leaves %d health, want a break and 80", hows, hero.health)
	}
}

// AC1.3: the guard covers 1.2 rad to each side. A bolt that it stops ends, and a charge goes on.
func TestGuard_ArcAndMechanics(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		for _, tt := range []struct {
			off       float64
			isCovered bool
		}{{0, true}, {1.19, true}, {-1.19, true}, {1.21, false}, {-1.21, false}, {math.Pi, false}} {
			room, hero, behind, enemy := facing(t, cell)
			room.look(hero, math.Pi+tt.off)
			room.guard(hero, true)
			events := room.nextBlow(enemy)
			wantHealth, wantMet := Hero.MaxHealth-enemy.kind.Attack.Damage, []string(nil)
			if tt.isCovered {
				wantHealth, wantMet = Hero.MaxHealth, []string{DefenceBlock}
			} else {
				staminaIs(t, cell, hero, 100)
			}
			if hows := met(events, enemy, hero); hero.health != wantHealth || !slices.Equal(hows, wantMet) {
				t.Errorf("%s from %v rad: %d health and met by %v, want %d and %v", cell, tt.off, hero.health, hows, wantHealth, wantMet)
			}
			// Only a charge gets to the one behind, and as far as without a guard
			if isHurt := behind.health < Hero.MaxHealth; isHurt != (cell == "R") {
				t.Errorf("%s from %v rad: the hero behind has %d health", cell, tt.off, behind.health)
			}
			if gone := enemy.distanceTo(400, 400); cell == "R" && math.Abs(gone-225) > 0.01 {
				t.Errorf("the charge goes %v px, want 225", gone)
			}
		}
	}

	// A bolt comes from where it was shot, wherever its shooter is by now
	room, hero, _, archer := facing(t, "A")
	room.guard(hero, true)
	room.untilSwing(archer, SwingWindup)
	room.untilSwing(archer, SwingRecovery)
	room.put(archer, 900, 400)
	if hows := met(room.run(time.Second), archer, hero); !slices.Equal(hows, []string{DefenceBlock}) {
		t.Errorf("a bolt whose shooter has moved is met by %v, want a block", hows)
	}
}

// broken returns a room in which a blow has just broken the guard of the hero, whose button is still held. The
// enemy does nothing any more.
func broken(t *testing.T) (*testRoom, *Actor, *Actor) {
	t.Helper()
	room, hero, _, enemy := facing(t, "E")
	room.setStamina(hero, 10)
	room.guard(hero, true)
	room.nextBlow(enemy)
	actIs(t, "after the blow", hero, ActStagger)
	enemy.doingUntil = room.clock.Now().Add(time.Hour)
	return room, hero, enemy
}

// AC1.4: a staggered hero can do nothing for 800 ms, and then everything, but its guard needs a new press.
func TestStagger_NothingWorks(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		press func(*testRoom, *Actor)
		works func(*Actor) bool
	}{
		{"walk", func(room *testRoom, hero *Actor) { room.key(hero, "D", true) }, func(hero *Actor) bool { return hero.dx > 0 }},
		{"turn", func(room *testRoom, hero *Actor) { room.look(hero, 1) }, func(hero *Actor) bool { return hero.dir == 1 }},
		{"attack", (*testRoom).strikeAhead, func(hero *Actor) bool { return hero.swing() == SwingWindup }},
		{"roll", func(room *testRoom, hero *Actor) { room.dodge(hero, 0) }, func(hero *Actor) bool { return hero.act() == ActRoll }},
		{"guard anew", func(room *testRoom, hero *Actor) { room.guard(hero, false); room.guard(hero, true) },
			func(hero *Actor) bool { return hero.act() == ActGuard }},
		{"drop its bow", func(room *testRoom, hero *Actor) { room.drop(hero, "bow") }, func(hero *Actor) bool { return hero.equipped == nil }},
	} {
		room, hero, _ := broken(t)
		hero.equipped = room.lay("bow", Bow, hero.x, hero.y)
		hero.equipped.giveTo(hero)
		x, y, dir := hero.x, hero.y, hero.dir
		for since := time.Duration(0); since < 780*time.Millisecond; since += tick {
			tt.press(room, hero)
			room.run(tick)
			actIs(t, tt.name, hero, ActStagger)
			if hero.x != x || hero.y != y || hero.dir != dir || hero.dx != 0 || hero.swing() != "" || hero.equipped == nil {
				t.Fatalf("%s: works %v into the stagger", tt.name, since)
			}
		}
		if room.run(tick); !tt.works(hero) {
			t.Errorf("%s: does not work after 800 ms, the hero is in %q", tt.name, hero.doing)
		}
	}

	room, hero, enemy := broken(t)
	health := hero.health
	room.run(400 * time.Millisecond)
	enemy.doingUntil = room.clock.Now()
	room.untilSwing(enemy, SwingWindup)
	enemy.doingUntil = room.clock.Now().Add(100 * time.Millisecond)
	if events := room.run(100 * time.Millisecond); hero.health != health-20 || len(met(events, enemy, hero)) != 0 {
		t.Errorf("a blow at a staggered hero leaves %d of %d health", hero.health, health)
	}
	enemy.doingUntil = room.clock.Now().Add(time.Hour)
	// Its button is held all the time
	for range 100 {
		if room.run(tick); hero.act() == ActGuard {
			t.Fatal("the guard is up again without a new press")
		}
	}
	actIs(t, "2 s later", hero, "")
	// Nor does a client raise it that has lost its connection and not heard of the break
	hero.Handle(room.rules.ReleaseInput(hero.GetID()), nil)
	repeat := types.Action{Type: "guard", IsDown: true, IsRepeat: true}
	room.act(hero, repeat)
	room.run(tick)
	actIs(t, "after a repeat", hero, "")
	room.guard(hero, false)
	room.act(hero, repeat)
	room.run(tick)
	actIs(t, "after a repeat of a new press", hero, ActGuard)
	room.guard(hero, false)
	room.guard(hero, true)
	room.run(tick)
	actIs(t, "after a new press", hero, ActGuard)
}

// AC1.5: the second of two blows in one tick finds what the first has left, in the order in which the attackers
// came to the room, also if one is a bolt.
func TestGuard_TwoBlowsInOneTick(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, cells string
		wantLost    int
	}{
		{"two skeletons", "EE", 14},
		// The bolt costs 22.5, and it is the skeleton that came first
		{"a skeleton and a bolt", "EA", 9},
	} {
		room, hero := field(t, empty(60, 40), tt.cells)
		first, second := room.enemy(0), room.enemy(1)
		for i, enemy := range []*Actor{first, second} {
			enemy.kind.SpeedPxPerSec = 0
			room.settle(enemy, 400, 390+20*float64(i))
		}
		room.put(hero, 440, 400)
		room.look(hero, math.Pi)
		room.setStamina(hero, 40)
		room.guard(hero, true)
		room.run(tick)
		// Up to the tick before the blow
		for room.clock.Now().Add(tick).Before(first.doingUntil) {
			room.run(tick)
		}
		if second.kind.ID == Archer.ID {
			second.doing, second.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
			second.dir = 0
			room.apply(room.rules.loose(second, &second.kind.Attack)[0])
			room.bolts()[0].x = hero.x - 20
		}
		events := room.run(tick)
		defended := ofType(events, EventActorDefended)
		if len(defended) != 2 || !slices.Equal(met(events, first, hero), []string{DefenceBlock}) ||
			!slices.Equal(met(events, second, hero), []string{DefenceBreak}) || defended[0].Data["attackerID"] != first.GetID() {
			t.Errorf("%s: met by %v and %v, want a block and then a break", tt.name, met(events, first, hero), met(events, second, hero))
		}
		if hero.health != 100-tt.wantLost {
			t.Errorf("%s: %d health, want %d lost", tt.name, hero.health, tt.wantLost)
		}
	}
}

// AC1.8: who rolls away in the last 250 ms of the stagger gets away from the next blow of a skeleton.
func TestGuardBreak_CanEscape(t *testing.T) {
	t.Parallel()
	// after returns how much health the next blow takes, if the hero rolls away so long after the break
	after := func(pressedAt time.Duration) int {
		room, hero := field(t, empty(60, 40), "E")
		skeleton := room.enemy(0)
		room.settle(skeleton, 400, 400)
		room.put(hero, 440, 400)
		room.look(hero, math.Pi)
		room.setStamina(hero, 10)
		room.guard(hero, true)
		room.untilSwing(skeleton, SwingRecovery)
		actIs(t, "after the blow", hero, ActStagger)
		health, fell, last := hero.health, false, SwingRecovery
		for since := time.Duration(0); !fell; since += tick {
			if since == pressedAt {
				room.dodge(hero, 0)
			}
			room.run(tick)
			fell = last == SwingWindup && skeleton.swing() != SwingWindup
			last = skeleton.swing()
		}
		return health - hero.health
	}
	if lost := after(-1); lost != 20 {
		t.Fatalf("without a roll the next blow takes %d health, want 20", lost)
	}
	for pressedAt := 560 * time.Millisecond; pressedAt <= 800*time.Millisecond; pressedAt += tick {
		if lost := after(pressedAt); lost != 0 {
			t.Errorf("a roll pressed %v after the break: the next blow takes %d health", pressedAt, lost)
		}
	}
}

// The guard is up while its button is held and the hero does nothing else, and it slows the hero down.
func TestGuard_UpWhileHeld(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	room.guard(hero, true)
	room.key(hero, "D", true)
	x := hero.x
	for i := range 50 {
		room.look(hero, float64(i)/100)
		room.run(tick)
		actIs(t, "with the button held", hero, ActGuard)
		if hero.dir != float64(i)/100 {
			t.Fatal("the hero does not turn under its guard")
		}
	}
	if dx, _ := hero.GetStateValue("dx"); math.Abs(hero.x-x-85) > 0.01 || dx != 85.0 {
		t.Errorf("in 1 s under its guard the hero goes %v px at %v px/s, want 85", hero.x-x, dx)
	}
	room.guard(hero, false)
	room.run(tick)
	actIs(t, "let go", hero, "")
	if hero.dx != 170 {
		t.Errorf("without its guard the hero walks at %v px/s", hero.dx)
	}
	room.key(hero, "D", false)

	for name, press := range map[string]func(){
		"attack": func() { room.strikeAhead(hero) }, "roll": func() { room.dodge(hero, 0) },
	} {
		room.guard(hero, true)
		room.run(tick)
		press()
		for since := time.Duration(0); ; since += tick {
			if room.run(tick); hero.doing == "" {
				if since < 380*time.Millisecond {
					t.Errorf("%s: over after %v", name, since)
				}
				break
			}
			if hero.guardUp {
				t.Fatalf("the guard is up in an %s", name)
			}
		}
		actIs(t, "after the "+name, hero, ActGuard)
		room.guard(hero, false)
		room.run(tick)
	}

	// An action with an item takes effect at once, and a press of the guard leaves it alone
	bow := room.lay("bow", Bow, hero.x, hero.y)
	room.guard(hero, true)
	room.pickup(hero)
	room.guard(hero, false)
	room.guard(hero, true)
	if room.run(tick); bow.holder != hero || hero.act() != ActGuard {
		t.Error("the hero does not pick up a bow under its guard")
	}

	// It comes up again after a death, if the button is held all the time, but one pressed while dead does nothing
	hero.health = 0
	room.run(tick)
	actIs(t, "dead", hero, "")
	room.run(Hero.Respawn + tick)
	actIs(t, "alive again", hero, ActGuard)
	hero.health = 0
	room.guard(hero, false)
	room.run(tick)
	room.guard(hero, true)
	room.run(Hero.Respawn + tick)
	actIs(t, "pressed while it was dead", hero, "")

	// Nor does the server hold it for a player without a connection, or after a reset
	for name, end := range map[string]func(){
		"the connection is lost": func() { hero.Handle(room.rules.ReleaseInput(hero.GetID()), nil) }, "a reset": func() { room.rules.Reset() },
	} {
		room.guard(hero, true)
		room.run(tick)
		actIs(t, "before "+name, hero, ActGuard)
		end()
		room.run(tick)
		actIs(t, name, hero, "")
	}
}

// Stamina does not come back while the guard is up, and then goes on where it was: the time under the guard counts
// as part of the pause. Without any the guard does not go up.
func TestGuard_Stamina(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	room.setStamina(hero, 20)
	room.run(900 * time.Millisecond)
	staminaIs(t, "before the guard", hero, 24)
	room.guard(hero, true)
	room.run(2 * time.Second)
	// It came up in the first tick of that
	staminaIs(t, "under the guard", hero, 25)
	room.guard(hero, false)
	room.run(520 * time.Millisecond)
	staminaIs(t, "500 ms after the guard", hero, 45)

	room.setStamina(hero, 20)
	room.guard(hero, true)
	room.run(400 * time.Millisecond)
	room.guard(hero, false)
	room.run(400 * time.Millisecond)
	staminaIs(t, "at the end of the pause", hero, 20)
	room.run(100 * time.Millisecond)
	staminaIs(t, "after the pause", hero, 24)

	room.setStamina(hero, 0)
	room.guard(hero, true)
	room.run(Hero.Stamina.Pause)
	actIs(t, "without stamina", hero, "")
	room.run(tick)
	actIs(t, "with the first of it", hero, ActGuard)
}

// The hunter shoots at where a hero will be: one under its guard walks at half its speed, and a staggered one
// stands.
func TestHunter_LeadsGuardAndStagger(t *testing.T) {
	t.Parallel()
	for _, isStaggered := range []bool{false, true} {
		room, hunter, hero := hunted(t, empty(60, 40), place{600, 400}, place{600, 600}, "D")
		if isStaggered {
			hero.stagger(time.Hour)
		} else {
			// Up before the hunter sees the hero
			room.put(hero, 60, 700)
			room.guard(hero, true)
			room.run(tick)
			room.put(hero, 600, 600)
		}
		room.untilSwing(hunter, SwingWindup)
		room.untilSwing(hunter, SwingRecovery)
		if hits := hitsBy(room.run(1500*time.Millisecond), hunter); len(hits) != 1 {
			// The hero looks down, away from the bolt, so its guard does not stop it
			t.Errorf("staggered = %v: %d hits, want 1", isStaggered, len(hits))
		}
	}
}

// A guard that names an enemy is refused, and the enemy goes on with its script. That of a player that left does nothing.
func TestGuard_Refused(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(60, 40), 20, 20, 'E'), 28, 20, '@')...)
	hero, enemy := room.join("ann"), room.enemy(0)
	room.run(200 * time.Millisecond)
	if event, err := room.rules.ParseAction(enemy.GetID(), types.Action{Type: "guard", IsDown: true}); err == nil || !strings.HasPrefix(err.Error(), "Invalid action") {
		t.Errorf("a guard of an enemy gives %v, %v, want an invalid action", event, err)
	}
	// Nor does an event do anything that names one
	enemy.Handle(room.rules.event(EventGuardInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataIsDown: true}), nil)
	x := enemy.x
	if room.run(200 * time.Millisecond); enemy.brain.controlled || enemy.x <= x || enemy.act() != "" || enemy.brain.target != hero {
		t.Errorf("after it the enemy is controlled = %v, in %q and at %v, want it to go on from %v", enemy.brain.controlled, enemy.act(), enemy.x, x)
	}

	room.leave("ann")
	event, err := room.rules.ParseAction("ann", types.Action{Type: "guard", IsDown: true})
	if err != nil {
		t.Fatal(err)
	}
	room.apply(event)
	back := room.rejoin("ann")
	room.run(tick)
	actIs(t, "a hero that comes back", back, "")
}
