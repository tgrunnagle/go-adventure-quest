package quest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// seenPart is a part of an attack or a roll, or a stagger, as clients get it, with the sim time of the first tick that shows it.
type seenPart struct {
	name                   string
	endMs, partMs, sinceMs int64
}

// partOf returns what clients get now of what an actor does.
func (r *testRoom) partOf(a *Actor) seenPart {
	r.t.Helper()
	state := a.GetState()
	name := state[StateSwing].(string)
	if name == "" {
		name = state[StateAct].(string)
	}
	return seenPart{name, state[StateEndMs].(int64), state[StatePartMs].(int64), r.clock.Now().UnixMilli()}
}

// timelessState returns the state of an actor with the end of what it does counted from now, so that it can be compared with
// that in a room whose clock shows another time.
func (r *testRoom) timelessState(a *Actor) map[string]interface{} {
	state := a.GetState()
	if endMs := state[StateEndMs].(int64); endMs != 0 {
		state[StateEndMs] = endMs - r.clock.Now().UnixMilli()
	}
	return state
}

// partsOfNext lets time pass until an actor has done the next thing, and returns the parts of that and then the one in which it
// is free. Within a part the times must not change.
func (r *testRoom) partsOfNext(a *Actor) []seenPart {
	r.t.Helper()
	var parts []seenPart
	for range 2000 {
		r.run(tick)
		part := r.partOf(a)
		last := len(parts) - 1
		isFree := part.name == "" || part.name == ActGuard
		if isFree && (part.endMs != 0 || part.partMs != 0) {
			r.t.Fatalf("%s is free and has the times %+v", a.GetID(), part)
		}
		switch {
		case isFree && last < 0:
		case isFree:
			return append(parts, part)
		case last < 0 || parts[last].name != part.name:
			parts = append(parts, part)
		case part.endMs != parts[last].endMs || part.partMs != parts[last].partMs:
			r.t.Fatalf("the times of the %s of %s change from %+v to %+v", part.name, a.GetID(), parts[last], part)
		}
	}
	r.t.Fatalf("after 40 s %s has done %+v", a.GetID(), parts)
	return nil
}

// partsAre fails the test unless parts have these names and lengths, and each but a charge ends as the next one begins, to
// within a tick.
func partsAre(t *testing.T, what string, parts []seenPart, want ...string) {
	t.Helper()
	var got []string
	for i, part := range parts[:len(parts)-1] {
		got = append(got, fmt.Sprintf("%s:%d", part.name, part.partMs))
		if part.name == SwingStrike {
			if part.endMs != 0 {
				t.Errorf("%s: a charge ends at %d, want 0", what, part.endMs)
			}
			continue
		}
		if late := parts[i+1].sinceMs - part.endMs; late < 0 || late > tick.Milliseconds() {
			t.Errorf("%s: the next part after the %s begins %d ms after its end", what, part.name, late)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s: the parts are %v, want %v", what, got, want)
	}
}

// AC1.1, and AC1.2 for a charge: each part of every attack and of a roll has the time of the data files, and ends as the next
// one begins. no e2e because it needs exact ticks.
func TestParts_Times(t *testing.T) {
	t.Parallel()
	for cell, want := range map[string][]string{
		"E": {"windup:450", "recovery:650"}, "A": {"windup:600", "recovery:900"}, "M": {"windup:400", "recovery:500"},
		"R": {"windup:800", "strike:0", "recovery:1200"}, "H": {"windup:600", "recovery:700"}, "S": {"windup:500", "recovery:800"},
	} {
		room, enemy, _ := engaged(t, cell)
		partsAre(t, enemy.kind.ID, room.partsOfNext(enemy), want...)
	}
	for _, tt := range []struct {
		distance float64
		want     []string
	}{{60, []string{"windup:600", "recovery:700"}}, {200, []string{"windup:900", "strike:0", "recovery:1300"}}} {
		room, warden, heroes := wardenField(t, "ann")
		room.put(heroes[0], warden.x+tt.distance, warden.y)
		partsAre(t, fmt.Sprintf("the Warden at %v px", tt.distance), room.partsOfNext(warden), tt.want...)
	}
	for _, tt := range []struct {
		distance float64
		want     []string
	}{{60, []string{"windup:800", "recovery:1200"}}, {150, []string{"windup:800", "strike:0", "recovery:1200"}}} {
		room, osk, hero := oskField(t)
		room.put(hero, osk.x+tt.distance, osk.y)
		partsAre(t, fmt.Sprintf("Mother Osk at %v px", tt.distance), room.partsOfNext(osk), tt.want...)
	}

	room, hero := aloneAt(t, levels.LastLevel)
	setRanks(hero, map[string]int{
		"bash": 1, "whirl": 1, "heavy": 1, "volley": 1, "challenge": 1, "firebolt": 1, "fireball": 1, "icebolt": 1, "nova": 1, "lightning": 1, "chain": 1,
	})
	// Of each weapon the strike, and of each skill with it, as "<skill>:<wind-up>:<recovery>"
	spells := " firebolt:300:300 fireball:450:400 icebolt:300:300 nova:350:400 lightning:350:300 chain:400:400"
	for _, tt := range []struct {
		weapon *Weapon
		want   string
	}{
		{Sword, ":140:260 bash:300:400 whirl:220:380 challenge:300:300" + spells},
		{Longsword, ":240:460 bash:400:600 whirl:320:580 challenge:300:300" + spells},
		{Greatsword, ":350:650 bash:510:790 whirl:430:770 challenge:300:300" + spells},
		{Mace, ":420:780 bash:580:920 whirl:500:900 challenge:300:300" + spells},
		{Bow, ":250:350 heavy:500:400 volley:300:400 challenge:300:300" + spells},
	} {
		if tt.weapon != Sword {
			room.armAnew(hero, tt.weapon)
		}
		for _, entry := range strings.Fields(tt.want) {
			numbers := strings.Split(entry, ":")
			room.run(time.Minute) // All cooldowns are over, and it has all its stamina and mana
			if numbers[0] == "" {
				room.strikeAhead(hero)
			} else {
				room.use(hero, numbers[0])
			}
			partsAre(t, fmt.Sprintf("%q with a %s", numbers[0], tt.weapon.ID), room.partsOfNext(hero), "windup:"+numbers[1], "recovery:"+numbers[2])
		}
	}
	room.run(time.Minute)
	room.dodge(hero, 0)
	partsAre(t, "a roll", room.partsOfNext(hero), "roll:400", "recover:250")
}

// AC1.2: a charge has no times, and a stagger only its end, also after Bash makes it longer, in which the enemy stays in the
// same act, and after a guard that breaks late. no e2e because it needs exact ticks.
func TestParts_ChargeAndStagger(t *testing.T) {
	t.Parallel()
	timesAre := func(what string, got seenPart, name string, endsAt time.Time) {
		t.Helper()
		var endMs int64
		if !endsAt.IsZero() {
			endMs = endsAt.UnixMilli()
		}
		if got.name != name || got.endMs != endMs || got.partMs != 0 {
			t.Errorf("%s: the actor is in %+v, want %q until %d and no length", what, got, name, endMs)
		}
	}
	room, brute, _ := engaged(t, "R")
	room.untilSwing(brute, SwingStrike)
	for brute.swing() == SwingStrike {
		timesAre("a charge", room.partOf(brute), SwingStrike, time.Time{})
		room.run(tick)
	}

	room, hero, enemy := against(t, "E", Sword, 40)
	room.use(hero, "bash")
	room.run(300 * ms)
	enemy.stagger(200 * ms)
	first := room.clock.Now().Add(200 * ms)
	enemy.publish(nil)
	timesAre("before Bash", room.partOf(enemy), ActStagger, first)
	room.run(tick) // In which the blow falls
	timesAre("after Bash", room.partOf(enemy), ActStagger, room.clock.Now().Add(600*ms))

	room, hero, _, enemy = staged(t, "E")
	room.noteDelayOf(hero, 130*ms)
	room.setStamina(hero, 10)
	room.actSeen(hero, guardDown, float64(room.clock.Now().UnixMilli()))
	room.run(300 * ms) // Too long for a parry
	room.fall(enemy, hero)
	fellAt := room.clock.Now()
	room.run(140 * ms)
	actIs(t, "before the blow is settled", hero, ActGuard)
	room.run(tick)
	timesAre("a guard that breaks late", room.partOf(hero), ActStagger, fellAt.Add(800*ms))
}

// AC1.3: neither a level that a hero gains by its own blow nor points that it moves and a skill that it learns in the
// wind-up change the times of the attack that runs. no e2e because it needs exact ticks.
func TestParts_KeptInAnAttack(t *testing.T) {
	t.Parallel()
	room, hero, enemy := against(t, "E", Sword, 40)
	hero.xp = levels.start(levels.LastLevel) - 1
	enemy.health = 1
	room.run(tick)
	timesText := func() any { return hero.GetState()[StateTimes] }
	before := timesText()
	room.use(hero, "bash")
	room.run(tick)
	windup := room.partOf(hero)
	room.lower(hero, "dex", 1)
	room.raise(hero, "str", 1)
	room.learn(hero, "challenge", 1)
	room.run(tick)
	if got := room.partOf(hero); windup.partMs != 300 || got.name != SwingWindup || got.endMs != windup.endMs || got.partMs != windup.partMs {
		t.Errorf("after the points the hero is in %+v, want as before in %+v of 300 ms", got, windup)
	}
	if timesText() == before {
		t.Error("the points do not change the times of the next attack, so the test shows nothing")
	}
	room.untilSwing(hero, SwingRecovery)
	if level := hero.GetState()[StateLevel]; level != levels.LastLevel {
		t.Fatalf("after the blow the hero has level %v, want %d", level, levels.LastLevel)
	}
	for hero.swing() == SwingRecovery {
		if got := room.partOf(hero); got.endMs != windup.endMs+400 || got.partMs != 400 {
			t.Errorf("after the level the hero is in %+v, want 400 ms until %d", got, windup.endMs+400)
		}
		room.run(tick)
	}
}
