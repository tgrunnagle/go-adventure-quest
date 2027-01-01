package quest

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

const ms = time.Millisecond

// lateInput is an input of a player who did it at a seen time, and that arrives a delay later, but not before the
// input sent before it.
type lateInput struct {
	seen   time.Time
	delay  time.Duration
	action types.Action
}

var (
	guardDown = types.Action{Type: "guard", IsDown: true}
	guardUp   = types.Action{Type: "guard"}
	dodgeAway = types.Action{Type: "dodge"}
	strikeKey = types.Action{Type: "key", Key: "SPACE", IsDown: true}
	lookLeft  = types.Action{Type: "direction", Direction: math.Pi}
)

// actSeen sends an action with a seen time, in milliseconds.
func (r *testRoom) actSeen(hero *Actor, action types.Action, seenMs float64) {
	r.t.Helper()
	action.SeenMs = &seenMs
	r.act(hero, action)
}

// runLate lets time pass, as run does, in which the inputs of a hero arrive, also between two ticks.
func (r *testRoom) runLate(d time.Duration, hero *Actor, inputs ...lateInput) []*game_objects.GameEvent {
	r.t.Helper()
	var events []*game_objects.GameEvent
	for range d / tick {
		next := r.clock.Now().Add(tick)
		for len(inputs) > 0 && !inputs[0].seen.Add(inputs[0].delay).After(next) {
			r.clock.Advance(inputs[0].seen.Add(inputs[0].delay).Sub(r.clock.Now()))
			r.actSeen(hero, inputs[0].action, float64(inputs[0].seen.UnixNano())/1e6)
			inputs = inputs[1:]
		}
		r.clock.Advance(next.Sub(r.clock.Now()))
		raised := r.rules.AfterTick(r.objects).Events
		for _, event := range raised {
			r.apply(event)
		}
		events = append(events, raised...)
	}
	return events
}

// noteDelayOf gives a hero an input that came with a delay, so that its hold is a tick longer than that.
func (r *testRoom) noteDelayOf(hero *Actor, delay time.Duration) {
	r.t.Helper()
	r.actSeen(hero, lookLeft, float64((r.clock.Now().Add(-delay)).UnixMilli()))
}

// staged returns the room of facing with an enemy that does nothing by itself: fall lets its blows fall.
func staged(t *testing.T, cell string) (room *testRoom, hero, behind, enemy *Actor) {
	t.Helper()
	room, hero, behind, enemy = facing(t, cell)
	room.run(tick)
	enemy.doing, enemy.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
	return room, hero, behind, enemy
}

// fall lets a blow of an enemy fall on a hero now, just after a tick.
func (r *testRoom) fall(enemy, hero *Actor) []*game_objects.GameEvent {
	return r.rules.land(enemy, hero, &enemy.kind.Attack, enemy.x, enemy.y)
}

// AC1.2: whatever the delay, a guard parries the blows of the 160 ms from its press by seen time. With 300 ms it
// counts as pressed 200 ms before it arrived, so only presses at least 100 ms before the blow are in time.
func TestSeen_ParryWindow(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		falls := time.Duration(blowTick(t, cell)+1) * tick
		for _, delay := range []time.Duration{0, 50 * ms, 100 * ms, 150 * ms, 200 * ms, 300 * ms} {
			// By how much the press counts as later than it was, and until when before the blow it is in time
			moved := max(0, delay-200*ms)
			for before := -30 * ms; before <= 320*ms; before += 10 * ms {
				room, hero, _, enemy := facing(t, cell)
				blowAt := room.clock.Now().Add(falls)
				room.noteDelayOf(hero, delay)
				events := room.runLate(falls+240*ms, hero, lateInput{blowAt.Add(-before), delay, guardDown})
				want, wantHealth := []string{DefenceParry}, 100
				switch {
				case before < moved:
					want, wantHealth = nil, 100-enemy.kind.Attack.Damage
				case before-moved > 160*ms:
					want = []string{DefenceBlock}
				}
				if hows := met(events, enemy, hero); !slices.Equal(hows, want) || hero.health != wantHealth {
					t.Errorf("%s, delay %v, pressed %v before the blow: met by %v with %d health left, want %v and %d",
						cell, delay, before, hows, hero.health, want, wantHealth)
				}
			}
		}
	}
}

// The i-frames of a roll run for 300 ms from its press too, but the roll itself from its arrival and in full. For the
// i-frames the hero rolls on the spot, since a roll that leaves the reach of the blow is a step out of its way.
func TestSeen_RollWindow(t *testing.T) {
	t.Parallel()
	for _, delay := range []time.Duration{0, 70 * ms, 150 * ms, 200 * ms} {
		for before := -20 * ms; before <= 340*ms; before += 10 * ms {
			room, hero, _, enemy := staged(t, "E")
			hero.kind.Roll.SpeedPxPerSec = 0
			room.noteDelayOf(hero, delay)
			blowAt := room.clock.Now().Add(600 * ms)
			press := lateInput{blowAt.Add(-before), delay, dodgeAway}
			room.runLate(600*ms, hero, press)
			room.fall(enemy, hero)
			if left := press.seen.Add(delay); left.After(room.clock.Now()) {
				room.runLate(240*ms, hero, press)
			} else {
				room.run(240 * ms)
			}
			if isHurt, want := hero.health < 100, before < 0 || before >= 300*ms; isHurt != want {
				t.Errorf("delay %v, pressed %v before the blow: hurt = %v, want %v", delay, before, isHurt, want)
			}
		}
		room, hero := alone(t)
		room.run(tick)
		x := hero.x
		room.runLate(time.Second, hero, lateInput{room.clock.Now(), delay, dodgeAway})
		if moved := hero.x - x; math.Abs(moved-108) > 0.01 {
			t.Errorf("delay %v: the roll goes %v px, want 108", delay, moved)
		}
	}
}

// AC1.3: with delays that change, every defence counts that was in time and that took no longer than the hold.
func TestSeen_Jitter(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewSource(1)) //nolint:gosec // G404: the test needs repeatable draws
	counted := map[string]int{}
	for i := range 600 {
		room, hero, _, enemy := staged(t, "E")
		delay := func() time.Duration { return time.Duration(random.Intn(181)) * ms }
		start := room.clock.Now()
		var inputs []lateInput
		longest, arrived := time.Duration(0), start
		send := func(at time.Duration, wait time.Duration, action types.Action) time.Duration {
			seen := start.Add(at)
			// One connection: nothing overtakes what was sent before it
			if arrives := seen.Add(wait); arrives.After(arrived) {
				arrived = arrives
			}
			wait = arrived.Sub(seen)
			inputs = append(inputs, lateInput{seen, wait, action})
			return wait
		}
		for j := range 10 {
			longest = max(longest, send(time.Duration(200+j*50)*ms, delay(), lookLeft))
		}
		hold := min(longest+tick, 200*ms)
		// The blow falls at 1200 ms
		before := time.Duration(1+random.Intn(150)) * ms
		action, want := guardDown, []string{DefenceParry}
		if i%2 == 1 {
			action, want = dodgeAway, nil
		}
		took := send(1200*ms-before, delay(), action)
		if i%4 == 0 {
			// Only a tap: the button comes up soon after, often before the blow is settled
			send(1200*ms-before+time.Duration(random.Intn(40))*ms, 200*ms, guardUp)
		}
		inWait := func(from, to time.Duration) []lateInput {
			return slices.DeleteFunc(slices.Clone(inputs), func(in lateInput) bool {
				arrives := in.seen.Add(in.delay).Sub(start)
				return arrives <= from || arrives > to
			})
		}
		room.runLate(1200*ms, hero, inWait(0, 1200*ms)...)
		if arrives := inputs[10].seen.Add(took).Sub(start); arrives <= 1200*ms {
			hold = min(max(longest, took)+tick, 200*ms)
		}
		if got := hero.hold(); got != hold {
			t.Fatalf("try %d: the hold is %v, want %v", i, got, hold)
		}
		events := room.fall(enemy, hero)
		events = append(events, room.runLate(240*ms, hero, inWait(1200*ms, 1440*ms)...)...)
		if took > hold {
			counted["too late"]++
			continue
		}
		counted[action.Type]++
		if hows := met(events, enemy, hero); !slices.Equal(hows, want) || hero.health != 100 {
			t.Errorf("try %d: a %s %v before the blow that took %v, with a hold of %v: met by %v with %d health left, want %v and 100",
				i, action.Type, before, took, hold, hows, hero.health, want)
		}
	}
	if counted["guard"] < 100 || counted["dodge"] < 100 || counted["too late"] == 0 {
		t.Errorf("the tries were %v, want many of each defence", counted)
	}

	// After 30 s without an input
	room, hero, _, enemy := staged(t, "E")
	for range 12 {
		room.noteDelayOf(hero, 150*ms)
		room.run(tick)
	}
	room.run(30 * time.Second)
	if got := hero.hold(); got != 170*ms {
		t.Errorf("after 30 s the hold is %v, want 170 ms", got)
	}
	press := lateInput{room.clock.Now().Add(-10 * ms), 150 * ms, guardDown}
	events := append(room.fall(enemy, hero), room.runLate(200*ms, hero, press)...)
	if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceParry}) {
		t.Errorf("after 30 s the first guard meets the blow with %v, want a parry", hows)
	}
}

// The hold is a tick longer than the longest delay of the last ten inputs and of those of the last 5 s.
func TestHold_LongestDelay(t *testing.T) {
	t.Parallel()
	room, hero := alone(t)
	is := func(what string, want time.Duration) {
		t.Helper()
		if got := hero.hold(); got != want {
			t.Errorf("%s: the hold is %v, want %v", what, got, want)
		}
	}
	is("before the first input", 0)
	room.key(hero, "W", true)
	is("without a seen time", 0)
	room.noteDelayOf(hero, 0)
	is("without a delay", tick)
	room.noteDelayOf(hero, 100*ms)
	is("after a longer delay", 120*ms)
	for range 50 {
		room.noteDelayOf(hero, 40*ms)
	}
	room.run(5 * time.Second)
	is("5 s later", 120*ms)
	room.run(tick)
	is("more than 5 s later", 60*ms)
	room.noteDelayOf(hero, 190*ms)
	is("near the end", 200*ms)
	room.run(10 * time.Second)
	for range 9 {
		room.noteDelayOf(hero, 10*ms)
	}
	is("among the last ten", 200*ms)
	room.noteDelayOf(hero, 10*ms)
	is("ten inputs later", 30*ms)
}

// AC1.4: a held blow is settled once, whatever became of its attacker, and dropped with its hero or a reset.
func TestHold_SettledOnceOrDropped(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		// meanwhile happens while the blow is held
		meanwhile func(room *testRoom, hero, enemy *Actor)
		isDropped bool
	}{
		{"nothing", func(*testRoom, *Actor, *Actor) {}, false},
		{"its attacker died", func(_ *testRoom, _, enemy *Actor) { enemy.health = 0 }, false},
		{"its attacker was staggered", func(_ *testRoom, _, enemy *Actor) { enemy.stagger(time.Hour) }, false},
		{"the hero left", func(room *testRoom, hero, _ *Actor) { room.rules.PlayerLeft(hero.GetID()) }, true},
		{"the hero died", func(_ *testRoom, hero, _ *Actor) { hero.health = 0 }, true},
		{"a reset", func(room *testRoom, _, _ *Actor) { room.rules.Reset() }, true},
	} {
		for _, isGuarded := range []bool{false, true} {
			room, hero, _, enemy := staged(t, "E")
			hero.kind.Respawn = tick
			room.noteDelayOf(hero, 150*ms)
			if isGuarded {
				room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
			}
			room.run(tick)
			events := room.fall(enemy, hero)
			events = append(events, room.run(80*ms)...)
			if len(events) > 0 || len(hero.unsettled) != 1 {
				t.Fatalf("%s: %d events and %d held blows after 80 ms, want none and 1", tt.name, len(events), len(hero.unsettled))
			}
			tt.meanwhile(room, hero, enemy)
			events = room.run(time.Second)
			hits, hows := len(hitsBy(events, enemy)), met(events, enemy, hero)
			wantHits, wantHows := 1, []string(nil)
			if isGuarded {
				wantHits, wantHows = 0, []string{DefenceParry}
			}
			if tt.isDropped {
				wantHits, wantHows = 0, nil
			}
			if hits != wantHits || !slices.Equal(hows, wantHows) {
				t.Errorf("%s, guarded = %v: %d hits and met by %v, want %d and %v", tt.name, isGuarded, hits, hows, wantHits, wantHows)
			}
			if enemy.dead && enemy.act() != "" {
				t.Errorf("%s: a dead enemy is in %q", tt.name, enemy.act())
			}
		}
	}
}

// AC1.5: blows on a hero are settled in the order in which they fell, also when the hold gets shorter meanwhile.
func TestHold_Order(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "EA")
	first, second := room.enemy(0), room.enemy(1)
	for i, enemy := range []*Actor{first, second} {
		room.settle(enemy, 400, 390+20*float64(i))
		enemy.doing, enemy.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
	}
	room.put(hero, 440, 400)
	first.dir, second.dir = 0, 0
	room.look(hero, math.Pi)
	room.noteDelayOf(hero, 150*ms)
	for range 10 {
		room.noteDelayOf(hero, 0)
	}
	room.run(5 * time.Second)
	room.fall(first, hero)
	room.run(tick) // From here on only the short delays count
	room.fall(second, hero)
	if got := hero.unsettled[0].due.Sub(hero.unsettled[1].due); got != 0 || hero.hold() != tick {
		t.Fatalf("the second blow is due %v before the first, with a hold of %v; want together, and %v", got, hero.hold(), tick)
	}
	if events := room.run(140 * ms); len(events) != 0 {
		t.Errorf("a blow is settled before the hold of the first: %v", events)
	}
	var by []any
	for _, hit := range ofType(room.run(100*ms), EventActorHit) {
		by = append(by, hit.Data["attackerID"])
	}
	if !slices.Equal(by, []any{first.GetID(), second.GetID()}) {
		t.Errorf("the hits are by %v, want the first and then the second", by)
	}

	// Pressed between two blows, but it arrives when the first is settled
	room, hero, _, enemy := staged(t, "E")
	room.noteDelayOf(hero, 150*ms)
	room.fall(enemy, hero)
	press := lateInput{room.clock.Now().Add(80 * ms), 150 * ms, guardDown}
	events := room.runLate(100*ms, hero, press)
	events = append(events, room.fall(enemy, hero)...)
	events = append(events, room.runLate(100*ms, hero)...)
	if hero.health != 80 || hero.guardHeld {
		t.Fatalf("the hero has %d health and holds its guard = %v, want 80 and not yet", hero.health, hero.guardHeld)
	}
	events = append(events, room.runLate(100*ms, hero, press)...)
	if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceParry}) || hero.health != 80 {
		t.Errorf("the second blow is met by %v and leaves %d health, want a parry and 80", hows, hero.health)
	}
}

// AC1.6: a guard that breaks 150 ms after the blow fell ends what the hero has begun meanwhile, and the stagger
// lasts 650 ms more.
func TestHold_BreakEndsWhatBegan(t *testing.T) {
	t.Parallel()
	for name, action := range map[string]types.Action{"attack": strikeKey, "roll": rollTo(math.Pi)} { // Not out of the reach of the blow
		room, hero, _, enemy := staged(t, "E")
		room.noteDelayOf(hero, 130*ms)
		room.setStamina(hero, 10)
		room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
		room.run(300 * ms) // Too long for a parry
		room.fall(enemy, hero)
		room.runLate(100*ms, hero, lateInput{room.clock.Now().Add(ms), 50 * ms, action})
		if hero.doing != SwingWindup && hero.doing != ActRoll {
			t.Fatalf("%s: the hero is in %q, so the test shows nothing", name, hero.doing)
		}
		if events := room.run(40 * ms); len(events) != 0 {
			t.Fatalf("%s: settled too early: %v", name, events)
		}
		events := room.run(tick) // To 160 ms: the first tick from 150 ms on
		if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBreak}) || hero.health != 86 {
			t.Fatalf("%s: met by %v with %d health left, want a break and 86", name, hows, hero.health)
		}
		staminaIs(t, name, hero, 0)
		x, health := hero.x, enemy.health
		for i := range 31 { // To 780 ms after the blow
			actIs(t, fmt.Sprintf("%s, tick %d of the stagger", name, i), hero, ActStagger)
			room.run(tick)
		}
		actIs(t, name, hero, ActStagger)
		room.run(tick)
		actIs(t, name+", 800 ms after the blow", hero, "")
		if hero.x != x || enemy.health != health {
			t.Errorf("%s: the hero moved %v px in its stagger, and the enemy lost %d health", name, hero.x-x, health-enemy.health)
		}
		// From when the blow was settled, without the pause
		if got := hero.stamina(); math.Abs(got-40*0.64) > 0.01 {
			t.Errorf("%s: %v stamina 640 ms after the blow was settled, want 25.6", name, got)
		}
	}

	// A blow that the hero has struck meanwhile stays
	room, hero, _, enemy := staged(t, "E")
	room.noteDelayOf(hero, 180*ms)
	room.setStamina(hero, 10)
	room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
	room.run(300 * ms)
	room.fall(enemy, hero)
	room.actSeen(hero, strikeKey, float64(room.clock.Now().UnixMilli()))
	room.run(200 * ms)
	actIs(t, "after the break", hero, ActStagger)
	if enemy.health != Skeleton.MaxHealth-Sword.Primary.Damage {
		t.Errorf("the enemy has %d health, want one blow less than %d", enemy.health, Skeleton.MaxHealth)
	}

	// A defence begun after the blow does not count against the next one, since the hero was staggered then
	room, hero, _, enemy = staged(t, "E")
	hero.kind.Roll.SpeedPxPerSec = 0 // It stays in the reach of the blows
	room.noteDelayOf(hero, 180*ms)
	room.setStamina(hero, 10)
	room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
	room.run(300 * ms)
	room.fall(enemy, hero)
	room.run(tick)
	room.actSeen(hero, dodgeAway, float64(room.clock.Now().UnixMilli()))
	room.run(tick)
	room.fall(enemy, hero)
	if room.run(300 * ms); hero.health != 66 {
		t.Errorf("the hero has %d health after a break and a blow in its stagger, want 66", hero.health)
	}
}

// What a hero spends on a move after a blow does not break the guard that held it.
func TestHold_StaminaSpentAfterTheBlow(t *testing.T) {
	t.Parallel()
	room, hero, _, enemy := staged(t, "E")
	room.noteDelayOf(hero, 150*ms)
	room.setStamina(hero, 35)
	room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
	room.run(300 * ms)
	room.fall(enemy, hero)
	room.actSeen(hero, strikeKey, float64(room.clock.Now().UnixMilli()))
	events := room.run(200 * ms)
	if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBlock}) || hero.health != 100 || hero.stamina() != 0 {
		t.Errorf("met by %v with %d health and %v stamina left, want a block, 100 and 0", hows, hero.health, hero.stamina())
	}

	// Nor does it count for two blows: they cost the same as if each had been settled as it fell
	for _, delay := range []time.Duration{0, 150 * ms} {
		room, hero, _, enemy := staged(t, "E")
		hero.kind.Roll.SpeedPxPerSec = 0 // It stays in the reach of the blows
		if delay > 0 {
			room.noteDelayOf(hero, delay)
		}
		room.setStamina(hero, 35)
		room.guard(hero, true)
		room.run(300 * ms)
		events := append(room.fall(enemy, hero), room.fall(enemy, hero)...)
		room.dodge(hero, 0)
		events = append(events, room.run(200*ms)...)
		if hows := met(events, enemy, hero); !slices.Equal(hows, []string{DefenceBlock, DefenceBreak}) || hero.health != 83 {
			t.Errorf("delay %v: two blows are met by %v and leave %d health, want a block, a break and 83", delay, hows, hero.health)
		}
	}
}

// Neither i-frames nor a guard begin before the hero was free for them, but the time of a parry runs from the press.
func TestSeen_NotBeforeFree(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		action types.Action
		// pressed and blow are how long after the hero is free the press was and the blow falls
		pressed, blow time.Duration
		wantHealth    int
		want          []string
	}{
		{"guard, a blow before", guardDown, -60 * ms, -tick, 80, nil},
		{"guard, a blow as it is up", guardDown, -60 * ms, 0, 100, []string{DefenceParry}},
		{"guard, the last blow to parry", guardDown, -60 * ms, 100 * ms, 100, []string{DefenceParry}},
		{"guard, a blow after that", guardDown, -60 * ms, 120 * ms, 100, []string{DefenceBlock}},
		{"roll, a blow before", dodgeAway, -60 * ms, -tick, 80, nil},
		{"roll, a blow as it begins", dodgeAway, -60 * ms, 0, 100, nil},
		{"roll, the last i-frames", dodgeAway, -60 * ms, 280 * ms, 100, nil},
		{"roll, a blow after them", dodgeAway, -60 * ms, 300 * ms, 80, nil},
	} {
		room, hero, _, enemy := staged(t, "E")
		hero.kind.Roll.SpeedPxPerSec = 0 // It stays in the reach of the blow
		room.noteDelayOf(hero, 150*ms)
		// The enemy is out of the reach of this attack, which ends 420 ms from now
		room.look(hero, 0)
		room.strikeAhead(hero)
		free := room.clock.Now().Add(420 * ms)
		press := lateInput{free.Add(tt.pressed), 150 * ms, tt.action}
		room.runLate(420*ms+tt.blow, hero, press)
		hero.dir, hero.aim = math.Pi, math.Pi
		room.fall(enemy, hero)
		var events []*game_objects.GameEvent
		if press.seen.Add(press.delay).After(room.clock.Now()) {
			events = room.runLate(240*ms, hero, press)
		} else {
			events = room.run(240 * ms)
		}
		if hows := met(events, enemy, hero); !slices.Equal(hows, tt.want) || hero.health != tt.wantHealth {
			t.Errorf("%s: met by %v with %d health left, want %v and %d", tt.name, hows, hero.health, tt.want, tt.wantHealth)
		}
	}
}

// Inputs that arrive together, with no tick between them, each count: the later one does not take away the
// defence before it.
func TestSeen_ArriveTogether(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		inputs []types.Action
		want   []string
	}{
		"a tap of the guard":       {[]types.Action{guardDown, guardUp}, []string{DefenceParry}},
		"a roll and then a strike": {[]types.Action{dodgeAway, strikeKey}, nil},
	} {
		room, hero, _, enemy := staged(t, "E")
		room.noteDelayOf(hero, 150*ms)
		fellAt := room.clock.Now()
		room.fall(enemy, hero)
		room.run(100 * ms)
		for _, action := range tt.inputs {
			room.actSeen(hero, action, float64(fellAt.Add(-20*ms).UnixMilli()))
		}
		events := room.run(tick)
		if tt.want == nil {
			actIs(t, name, hero, ActRoll)
		}
		events = append(events, room.run(180*ms)...)
		if hows := met(events, enemy, hero); !slices.Equal(hows, tt.want) || hero.health != 100 {
			t.Errorf("%s: met by %v with %d health left, want %v and 100", name, hows, hero.health, tt.want)
		}
	}
}

// A guard that a client sends again counts from its arrival, whatever its seen time.
func TestSeen_RepeatedGuard(t *testing.T) {
	t.Parallel()
	room, hero, _, enemy := staged(t, "E")
	room.noteDelayOf(hero, 150*ms)
	fellAt := room.clock.Now()
	room.fall(enemy, hero)
	room.run(100 * ms)
	repeated := guardDown
	repeated.IsRepeat = true
	room.actSeen(hero, repeated, float64(fellAt.Add(-20*ms).UnixMilli()))
	events := room.run(200 * ms)
	if hows := met(events, enemy, hero); len(hows) != 0 || hero.health != 80 {
		t.Errorf("met by %v with %d health left, want no defence and 80", hows, hero.health)
	}
	actIs(t, "after it", hero, ActGuard)
}

// The 500 ms between two presses that can parry are measured in seen times.
func TestSeen_NoMashing(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		apart, firstDelay, secondDelay time.Duration
		want                           string
	}{{500 * ms, 180 * ms, 60 * ms, DefenceParry}, {480 * ms, 20 * ms, 180 * ms, DefenceBlock}} {
		room, hero, _, enemy := staged(t, "E")
		room.noteDelayOf(hero, 180*ms)
		start := room.clock.Now()
		second := start.Add(tt.apart)
		room.runLate(tt.apart+tick, hero, lateInput{start, tt.firstDelay, guardDown}, lateInput{start.Add(100 * ms), 180 * ms, guardUp})
		room.fall(enemy, hero)
		events := room.runLate(240*ms, hero, lateInput{second, tt.secondDelay, guardDown})
		if hows := met(events, enemy, hero); !slices.Equal(hows, []string{tt.want}) {
			t.Errorf("presses %v apart: the blow is met by %v, want %s", tt.apart, hows, tt.want)
		}
	}
}

// A guard covers where the hero looks when the blow is settled, and the blow comes from where it came from.
func TestHold_TurnsArriveLate(t *testing.T) {
	t.Parallel()
	for _, isTurned := range []bool{false, true} {
		room, hero, _, enemy := staged(t, "E")
		room.noteDelayOf(hero, 150*ms)
		room.look(hero, 0)
		room.guard(hero, true)
		room.run(300 * ms)
		room.fall(enemy, hero)
		room.put(enemy, 900, 400)
		room.run(100 * ms)
		if isTurned {
			room.look(hero, math.Pi)
		}
		events := room.run(100 * ms)
		if hows := met(events, enemy, hero); (len(hows) == 1) != isTurned {
			t.Errorf("turned to the blow = %v: met by %v", isTurned, hows)
		}
	}
}

// AC1.7: a held bolt waits where it touched the hero and hurts nobody else. Then it hurts one hero, or none if it
// was blocked or parried, or flies on if the hero rolled.
func TestHold_Bolt(t *testing.T) {
	t.Parallel()
	falls := time.Duration(blowTick(t, "A")+1) * tick
	for _, tt := range []struct {
		name string
		// before is how long before it touches the hero that one presses, if it does
		action     *types.Action
		before     time.Duration
		meanwhile  func(room *testRoom, hero *Actor)
		want       []string
		wantHealth int
		fliesOn    bool
	}{
		{"nothing", nil, 0, nil, nil, 85, false},
		{"block", &guardDown, 300 * ms, nil, []string{DefenceBlock}, 100, false},
		{"parry", &guardDown, 50 * ms, nil, []string{DefenceParry}, 100, false},
		{"roll", &dodgeAway, 50 * ms, nil, nil, 100, true},
		{"the hero leaves", nil, 0, func(room *testRoom, hero *Actor) { room.rules.PlayerLeft(hero.GetID()) }, nil, 100, true},
	} {
		room, hero, behind, archer := facing(t, "A")
		// On the spot, and the one behind in the way of a bolt that flies on
		hero.kind.Roll.SpeedPxPerSec = 0
		room.noteDelayOf(hero, 150*ms)
		var inputs []lateInput
		if tt.action != nil {
			inputs = append(inputs, lateInput{room.clock.Now().Add(falls - tt.before), 150 * ms, *tt.action})
		}
		var events []*game_objects.GameEvent
		run := func(d time.Duration) {
			now, next := room.clock.Now(), room.clock.Now().Add(d)
			in := slices.DeleteFunc(slices.Clone(inputs), func(in lateInput) bool {
				return !in.seen.Add(in.delay).After(now) || in.seen.Add(in.delay).After(next)
			})
			events = append(events, room.runLate(d, hero, in...)...)
		}
		run(falls)
		bolt := room.bolts()[0]
		x := bolt.x
		if touching := hero.x - x - bolt.attack.BoltRadiusPx - hero.kind.RadiusPx; math.Abs(touching) > 0.01 {
			t.Fatalf("%s: the bolt stops %v px before the hero", tt.name, touching)
		}
		// Somebody else in its place is not hurt by it
		behindX := behind.x
		room.put(behind, x, 400)
		for range 7 {
			run(tick)
			if dx, _ := bolt.GetStateValue("dx"); bolt.x != x || dx != 0.0 || behind.health != 100 || hero.health != 100 {
				t.Fatalf("%s: a held bolt is at %v with the speed %v, and the heroes have %d and %d health", tt.name, bolt.x-x, dx, hero.health, behind.health)
			}
		}
		room.put(behind, behindX, 400)
		if tt.meanwhile != nil {
			tt.meanwhile(room, hero)
		}
		run(3 * tick)
		if isGone := len(room.bolts()) == 0; isGone == tt.fliesOn {
			t.Errorf("%s: after the hold the bolt is gone = %v", tt.name, isGone)
		}
		if dx, _ := bolt.GetStateValue("dx"); tt.fliesOn && (bolt.x <= x || dx != 320.0) {
			t.Errorf("%s: the bolt has moved %v px and has the speed %v", tt.name, bolt.x-x, dx)
		}
		archer.doing, archer.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
		run(time.Second)
		if hows := met(events, archer, hero); !slices.Equal(hows, tt.want) || hero.health != tt.wantHealth {
			t.Errorf("%s: met by %v with %d health left, want %v and %d", tt.name, hows, hero.health, tt.want, tt.wantHealth)
		}
		if isHurt := behind.health < 100; isHurt != tt.fliesOn {
			t.Errorf("%s: the hero behind has %d health", tt.name, behind.health)
		}
	}
}

// A bolt that was held flies no further than one that touched nobody.
func TestHold_BoltRange(t *testing.T) {
	t.Parallel()
	falls := time.Duration(blowTick(t, "A")+1) * tick
	endsAt := func(isInWay bool) float64 {
		room, hero, behind, archer := facing(t, "A")
		hero.kind.Roll.SpeedPxPerSec = 0
		room.put(behind, 400, 700)
		room.noteDelayOf(hero, 150*ms)
		press := lateInput{room.clock.Now().Add(falls - 50*ms), 150 * ms, dodgeAway}
		var bolt *Bolt
		for elapsed := time.Duration(0); elapsed < 3*time.Second; elapsed += tick {
			var inputs []lateInput
			if arrives := press.seen.Add(press.delay); arrives.After(room.clock.Now()) && !arrives.After(room.clock.Now().Add(tick)) {
				inputs = append(inputs, press)
			}
			room.runLate(tick, hero, inputs...)
			if bolts := room.bolts(); bolt == nil && len(bolts) > 0 {
				bolt = bolts[0]
				archer.doing, archer.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
				if !isInWay {
					room.put(hero, 400, 600)
				}
			}
		}
		if bolt == nil || len(room.bolts()) != 0 || hero.health != 100 {
			t.Fatalf("in the way = %v: the bolt has not flown past the hero to its end", isInWay)
		}
		return bolt.x
	}
	if past, free := endsAt(true), endsAt(false); math.Abs(past-free) > 0.01 {
		t.Errorf("a bolt that was held ends at x = %v, and one that touched nobody at %v", past, free)
	}
}

// A parried charge ends where it is by the time that is settled, and what it did to others on the way stays.
func TestHold_Charge(t *testing.T) {
	t.Parallel()
	falls := time.Duration(blowTick(t, "R")+1) * tick
	room, hero, behind, brute := facing(t, "R")
	room.noteDelayOf(hero, 150*ms)
	press := lateInput{room.clock.Now().Add(falls - 50*ms), 150 * ms, guardDown}
	room.runLate(falls, hero)
	x := brute.x
	events := room.runLate(180*ms, hero, press)
	if hows := met(events, brute, hero); !slices.Equal(hows, []string{DefenceParry}) || hero.health != 100 {
		t.Fatalf("met by %v with %d health left, want a parry", hows, hero.health)
	}
	actIs(t, "parried", brute, ActStagger)
	if moved := brute.x - x; moved < 50 || moved > 90 {
		t.Errorf("the brute went %v px on, want more than 50 and at most 90", moved)
	}
	if behind.health != 100-Brute.Attack.Damage {
		t.Errorf("the hero behind has %d health, want it hit", behind.health)
	}
	stopped := brute.x
	if room.run(500 * ms); brute.x != stopped {
		t.Error("the charge goes on after the parry")
	}
}

// AC1.8: a sweep on two heroes is settled for each after its own hold.
func TestHold_EachHeroItsOwn(t *testing.T) {
	t.Parallel()
	falls := blowTick(t, "E") + 1
	room, hero, near, enemy := facing(t, "E")
	room.put(near, 440, 410)
	room.noteDelayOf(hero, 150*ms)
	room.noteDelayOf(near, 40*ms)
	hurtAt := map[any]int{}
	for i := range falls + 12 {
		for _, hit := range hitsBy(room.run(tick), enemy) {
			hurtAt[hit.Data["objectID"]] = i + 1 - falls
		}
	}
	// 170 ms take 9 ticks, and 60 ms take 3
	if want := map[any]int{hero.GetID(): 9, near.GetID(): 3}; !reflect.DeepEqual(hurtAt, want) {
		t.Errorf("the heroes are hurt %v ticks after the blow, want %v", hurtAt, want)
	}
}

// AC1.9: in a training room, which every stepped room is, inputs with a seen time give the same game as without,
// tick by tick. In another room they do not, so the inputs of this test can tell.
func TestSeen_IgnoredInTraining(t *testing.T) {
	t.Parallel()
	play := func(options engine.Options, isSeen bool) [][]map[string]interface{} {
		gameMap, err := maps.Load(MapArena)
		if err != nil {
			t.Fatal(err)
		}
		room := roomOn(t, options, gameMap)
		hero := room.join("ann")
		script := rand.New(rand.NewSource(1)) //nolint:gosec // G404: the test needs repeatable draws
		var all [][]map[string]interface{}
		for range 2000 {
			for _, a := range room.rules.actors {
				a.health = max(a.health, 50) // They fight all the time
			}
			actions := []types.Action{
				{Type: "key", Key: moveKeys[script.Intn(4)], IsDown: script.Intn(2) == 0}, {Type: "direction", Direction: script.Float64() * 6},
				strikeKey, dodgeAway, guardDown, guardUp,
			}
			if i := script.Intn(30); i < len(actions) {
				action := actions[i]
				if isSeen {
					room.actSeen(hero, action, float64(room.clock.Now().UnixMilli()-150))
				} else {
					room.act(hero, action)
				}
			}
			room.run(tick)
			var states []map[string]interface{}
			for _, object := range room.objects {
				states = append(states, object.GetState())
			}
			all = append(all, states)
		}
		return all
	}
	for _, tt := range []struct {
		options  engine.Options
		wantSame bool
	}{{engine.Options{Training: true}, true}, {engine.Options{}, false}} {
		without, with := play(tt.options, false), play(tt.options, true)
		if isSame := reflect.DeepEqual(without, with); isSame != tt.wantSame {
			t.Errorf("training = %v: the game is the same with seen times = %v, want %v", tt.options.Training, isSame, tt.wantSame)
		}
	}
}

// AC1.10: a seen time that cannot be is no error, and counts as one from 200 ms ago to now.
func TestSeen_Invalid(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		seenMs func(nowMs float64) float64
		// isNow is whether it counts as now, and else as 200 ms ago
		isNow bool
	}{
		"in the future":   {func(nowMs float64) float64 { return nowMs + 1000 }, true},
		"huge":            {func(float64) float64 { return math.MaxFloat64 }, true},
		"infinite":        {func(float64) float64 { return math.Inf(1) }, true},
		"not a number":    {func(float64) float64 { return math.NaN() }, true},
		"negative":        {func(float64) float64 { return -5 }, false},
		"minus huge":      {func(float64) float64 { return -math.MaxFloat64 }, false},
		"minus infinite":  {func(float64) float64 { return math.Inf(-1) }, false},
		"long ago":        {func(nowMs float64) float64 { return nowMs - 201 }, false},
		"as long as goes": {func(nowMs float64) float64 { return nowMs - 200 }, false},
	} {
		// The press arrives so long after the blow
		for _, after := range []time.Duration{tick, 180 * ms} {
			room, hero, _, enemy := staged(t, "E")
			room.run(300 * ms)
			room.noteDelayOf(hero, 200*ms)
			events := room.fall(enemy, hero)
			events = append(events, room.run(after)...)
			room.actSeen(hero, guardDown, tt.seenMs(float64(room.clock.Now().UnixMilli())))
			if hold := hero.hold(); hold != 200*ms {
				t.Errorf("%s: the hold is %v, want 200 ms", name, hold)
			}
			events = append(events, room.run(220*ms-after)...)
			want, wantHealth := []string(nil), 80
			if !tt.isNow {
				// Pressed up to 180 ms before the blow: too early to parry, or in time
				want, wantHealth = []string{DefenceBlock}, 100
				if after > 40*ms {
					want = []string{DefenceParry}
				}
			}
			if hows := met(events, enemy, hero); !slices.Equal(hows, want) || hero.health != wantHealth {
				t.Errorf("%s, %v after the blow: met by %v with %d health left, want %v and %d", name, after, hows, hero.health, want, wantHealth)
			}
		}
	}
}

// AC2.2: a held blow does not hurt a hero that has left its reach or its lane by the end of the hold, and one that has
// come into it since is not hurt either. Both go by the attacker as it was when the blow fell.
func TestHold_StepAside(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cell, name string
		// offX and offY are how far the hero is from where it was touched when the blow is settled
		offX, offY float64
		isHurt     bool
	}{
		// The club reaches 28 px between two circles of 14 px, and 0.8 rad to each side. The hero is 40 px away
		{"E", "it stands", 0, 0, true},
		{"E", "it steps back, still in reach", 15.9, 0, true},
		{"E", "it steps back, out of reach", 16.1, 0, false},
		{"E", "it steps aside, still in the arc", 0, 39, true},
		{"E", "it steps aside, with its side still in the arc", -10, 35, true},
		{"E", "it steps to the other side, with its side still in the arc", -10, -35, true},
		{"E", "it steps aside, out of the arc", -30, 40, false},
		{"E", "it steps to the other side, out of the arc", -30, -40, false},
		{"E", "it steps past the enemy", -60, 0, false},
		// 5 px of the bolt and 14 of the hero
		{"A", "it stands", 0, 0, true},
		{"A", "it steps aside, still in the lane", 0, 18.9, true},
		{"A", "it steps aside, out of the lane", 0, 19.1, false},
		{"A", "it steps to the other side", 0, -19.1, false},
		{"A", "it flees straight ahead", 90, 0, true},
		// 22 px of the brute and 14 of the hero
		{"R", "it stands", 0, 0, true},
		{"R", "it steps aside, still in the lane", 0, 35.9, true},
		{"R", "it steps aside, out of the lane", 0, 36.1, false},
		{"R", "it steps to the other side", 0, -36.1, false},
		{"R", "it flees straight ahead", 90, 0, true},
	} {
		what := tt.cell + ", " + tt.name
		falls := time.Duration(blowTick(t, tt.cell)+1) * tick
		room, hero, _, enemy := facing(t, tt.cell)
		room.noteDelayOf(hero, 150*ms)
		// One that is beside the way of the blow, and steps into it during the hold
		late := room.join("cat")
		room.put(late, 400, 600)
		events := room.run(falls)
		if len(hero.unsettled) != 1 {
			t.Fatalf("%s: %d blows are held, want 1", what, len(hero.unsettled))
		}
		hold := hero.unsettled[0]
		wayY := hero.y
		room.put(hero, hero.x+tt.offX, hero.y+tt.offY)
		// Into the reach of the sweep, or into the lane, where the bolt or the brute has come by already
		switch tt.cell {
		case "E":
			room.put(late, 430, 400)
		case "A":
			room.put(late, room.bolts()[0].x-25, wayY)
		case "R":
			room.put(late, enemy.x-50, wayY)
		}
		// Where the attacker is and looks by now does not count
		if tt.cell != "R" {
			enemy.brain.homeX, enemy.dir = 700, math.Pi/2
			room.put(enemy, 700, 600)
		}
		for !room.clock.Now().After(hold.due) {
			events = append(events, room.run(tick)...)
		}
		if isHurt := len(hitsBy(events, enemy)) > 0 && hero.health < 100; isHurt != tt.isHurt {
			t.Errorf("%s: hurt = %v, want %v", what, isHurt, tt.isHurt)
		}
		if late.health != 100 {
			t.Errorf("%s: it hurts one that came into its way after it fell", what)
		}
		if tt.cell == "A" {
			if isFlying := len(room.bolts()) == 1 && !room.bolts()[0].isHeld; isFlying == tt.isHurt {
				t.Errorf("%s: the bolt flies on = %v", what, isFlying)
			}
		}
	}

	// A wall between them is out of reach too
	rows := with(empty(60, 40), 22, 21, 'B')
	room, hero := field(t, rows, "E")
	enemy := room.enemy(0)
	enemy.doing, enemy.doingUntil, enemy.dir = SwingRecovery, room.clock.Now().Add(time.Hour), 0
	room.put(enemy, 410, 410)
	room.put(hero, 450, 410)
	room.noteDelayOf(hero, 150*ms)
	room.fall(enemy, hero)
	room.put(hero, 442, 440)
	if room.run(200 * ms); hero.health != 100 {
		t.Errorf("behind a wall the hero has %d health left, want 100", hero.health)
	}

	// A bolt that flies on can still hit the next one
	room, hero, behind, archer := facing(t, "A")
	room.noteDelayOf(hero, 150*ms)
	room.run(time.Duration(blowTick(t, "A")+1) * tick)
	room.put(hero, hero.x, hero.y+30)
	archer.doing, archer.doingUntil = SwingRecovery, room.clock.Now().Add(time.Hour)
	if room.run(time.Second); hero.health != 100 || behind.health == 100 {
		t.Errorf("the hero that stepped aside has %d health, and the one behind it %d; want only that hurt", hero.health, behind.health)
	}
}

// AC2.2: the lane of a bolt or a charge goes the way that this flies, also across the map.
func TestHold_StepAside_Diagonal(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cell string
		// asidePx is how far the hero steps from the middle of the lane
		asidePx float64
		isHurt  bool
	}{
		{"A", 0, true}, {"A", 18.9, true}, {"A", -18.9, true}, {"A", 19.1, false}, {"A", -19.1, false},
		{"R", 0, true}, {"R", 35.9, true}, {"R", -35.9, true}, {"R", 36.1, false}, {"R", -36.1, false},
	} {
		for _, dir := range []float64{math.Pi / 4, -math.Pi / 3, 3 * math.Pi / 4} {
			room, hero := field(t, empty(60, 40), tt.cell)
			enemy := room.enemy(0)
			enemy.doing, enemy.doingUntil, enemy.dir = SwingRecovery, room.clock.Now().Add(time.Hour), dir
			room.put(enemy, 600, 400)
			room.put(hero, 600+60*math.Cos(dir), 400+60*math.Sin(dir))
			room.noteDelayOf(hero, 150*ms)
			room.fall(enemy, hero)
			// On along the lane too, which does not count
			room.put(hero, 600+100*math.Cos(dir)-tt.asidePx*math.Sin(dir), 400+100*math.Sin(dir)+tt.asidePx*math.Cos(dir))
			if room.run(200 * ms); (hero.health < 100) != tt.isHurt {
				t.Errorf("%s at %.2f rad, %.1f px aside: hurt = %v, want %v", tt.cell, dir, tt.asidePx, !tt.isHurt, tt.isHurt)
			}
		}
	}
}

// AC2.4: without a hold a blow is settled as it falls, so a step after that changes nothing.
func TestNoHold_StepAside(t *testing.T) {
	t.Parallel()
	for _, cell := range []string{"E", "A", "R"} {
		room, hero := field(t, empty(60, 40), cell)
		enemy := room.enemy(0)
		enemy.doing, enemy.doingUntil, enemy.dir = SwingRecovery, room.clock.Now().Add(time.Hour), 0
		room.put(enemy, 400, 400)
		room.put(hero, 440, 400)
		events := room.fall(enemy, hero)
		if want := 100 - enemy.kind.Attack.Damage; hero.health != want || len(hitsBy(events, enemy)) != 1 || len(hero.unsettled) != 0 {
			t.Errorf("%s: as the blow falls the hero has %d health and %d held blows, want %d and none", cell, hero.health, len(hero.unsettled), want)
		}
		room.put(hero, 440, 600)
		health := hero.health
		if room.run(300 * ms); hero.health != health {
			t.Errorf("%s: after a step aside the hero has %d health, want still %d", cell, hero.health, health)
		}
	}
}

// AC2.3: a roll, a parry, a step and a block are looked at in this order. A step back under the guard takes nothing from
// a parry, and out of the way of the blow it saves the stamina of a block.
func TestHold_OrderOfDefences(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		// guardFor is how long before the charge touches the hero its guard is pressed, and walks whether it backs away
		// meanwhile. aside is how far it steps to the side after that
		guardFor time.Duration
		walks    bool
		aside    float64
		want     []string
		cost     float64
	}{
		{"parry, it stands", 100 * ms, false, 0, []string{DefenceParry}, 0},
		{"parry, it walks backwards", 100 * ms, true, 0, []string{DefenceParry}, 0},
		{"parry, it steps aside", 100 * ms, true, 60, []string{DefenceParry}, 0},
		{"block, it stands", 400 * ms, false, 0, []string{DefenceBlock}, 52.5},
		{"block, it walks backwards", 400 * ms, true, 0, []string{DefenceBlock}, 52.5},
		{"block, it steps aside", 400 * ms, true, 60, nil, 0},
	} {
		room, hero, _, brute := facing(t, "R")
		room.noteDelayOf(hero, 150*ms)
		// One that walks is touched some ticks later
		room.run(time.Duration(blowTick(t, "R")+1)*tick - tt.guardFor)
		if tt.walks {
			room.key(hero, "D", true)
		}
		room.guard(hero, true)
		var events []*game_objects.GameEvent
		for range 50 {
			if len(hero.unsettled) > 0 {
				break
			}
			events = append(events, room.run(tick)...)
		}
		if len(hero.unsettled) != 1 {
			t.Fatalf("%s: %d blows are held, want 1", tt.name, len(hero.unsettled))
		}
		x := hero.x
		room.put(hero, hero.x, hero.y+tt.aside)
		events = append(events, room.run(200*ms)...)
		if tt.walks && hero.x <= x {
			t.Fatalf("%s: the hero does not walk", tt.name)
		}
		if hows := met(events, brute, hero); !slices.Equal(hows, tt.want) || hero.health != 100 {
			t.Errorf("%s: met by %v with %d health left, want %v and 100", tt.name, hows, hero.health, tt.want)
		}
		if spent := 100 - hero.stamina(); math.Abs(spent-tt.cost) > 0.01 {
			t.Errorf("%s: it costs %v stamina, want %v", tt.name, spent, tt.cost)
		}
	}

	// A roll comes before a parry
	room, hero, _, enemy := staged(t, "E")
	hero.kind.Roll.SpeedPxPerSec = 0
	room.noteDelayOf(hero, 150*ms)
	room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
	room.run(tick)
	room.actSeen(hero, dodgeAway, float64(room.clock.Now().UnixMilli()))
	room.fall(enemy, hero)
	if hows := met(room.run(200*ms), enemy, hero); len(hows) != 0 || hero.health != 100 {
		t.Errorf("a blow in a roll is met by %v and leaves %d health, want no defence and 100", hows, hero.health)
	}
}
