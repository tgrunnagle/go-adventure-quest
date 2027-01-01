package quest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// AC2.1: the times of a hero change in the tick of whatever changes them, also while it stands still, and nothing else
// changes them. They are those that the rules then use. no e2e because it needs exact ticks.
func TestTimes_FollowTheHero(t *testing.T) {
	t.Parallel()
	const sword, longsword, bow = "sword:140:260", "longsword:140:260", "bow:250:350"
	room, hero := aloneAt(t, levels.LastLevel)
	timesAre := func(what string, isChange bool, want ...string) {
		t.Helper()
		before, _ := hero.GetStateValue(StateTimes)
		room.clock.Advance(tick)
		updated := room.rules.AfterTick(room.objects).Updated
		got, _ := hero.GetStateValue(StateTimes)
		if got != strings.Join(want, ",") {
			t.Errorf("%s: the times are\n%v, want\n%s", what, got, strings.Join(want, ","))
		}
		if isChange != (got != before) {
			t.Errorf("%s: the times have changed = %v, want %v", what, got != before, isChange)
		}
		if isChange && !slices.ContainsFunc(updated, func(object game_objects.GameObject) bool { return object.GetID() == hero.GetID() }) {
			t.Errorf("%s: nobody is told of it in that tick", what)
		}
	}
	timesAre("a new hero", false, sword)
	room.lay("b", Bow, hero.x, hero.y)
	room.pickup(hero)
	timesAre("a pickup", true, sword, bow)
	for i, isChange := range []bool{true, false} {
		room.lay(fmt.Sprintf("l%d", i), Longsword, hero.x, hero.y)
		room.pickup(hero)
		timesAre("a longsword, and another one", isChange, sword, longsword, bow)
	}
	room.learn(hero, "bash", 1)
	timesAre("Bash", true, sword, "sword+bash:300:400:4000", longsword, "longsword+bash:300:400:4000", bow)
	room.raise(hero, "str", 3)
	timesAre("three points on Strength", true, sword, "sword+bash:300:400:3940", longsword, "longsword+bash:300:400:3940", bow)
	room.learn(hero, "vigor", 1)
	timesAre("a passive skill", false, sword, "sword+bash:300:400:3940", longsword, "longsword+bash:300:400:3940", bow)
	room.learn(hero, "heavy", 1)
	room.learn(hero, "challenge", 1)
	all := []string{
		sword, "sword+bash:300:400:3940", "sword+challenge:300:300:30000",
		longsword, "longsword+bash:300:400:3940", "longsword+challenge:300:300:30000",
		bow, "bow+heavy:500:400:4000", "bow+challenge:300:300:30000",
	}
	timesAre("skills for a bow and for any weapon", true, all...)

	room.key(hero, "D", true)
	timesAre("a walk", false, all...)
	room.key(hero, "D", false)
	room.equip(hero, "l0")
	timesAre("an equip", false, all...)

	// What the rules do, in the order of the text
	for _, weapon := range []string{"", "l0", "b"} {
		for _, entry := range all {
			kind, skill, _ := strings.Cut(strings.Split(entry, ":")[0], "+")
			room.equip(hero, weapon)
			room.run(time.Minute) // All cooldowns are over, and it has all its stamina
			if hero.weapon().ID != kind {
				continue
			}
			if skill == "" {
				room.strikeAhead(hero)
			} else {
				room.use(hero, skill)
			}
			timesAre("an attack", false, all...)
			windup := hero.doingUntil.Sub(room.clock.Now())
			got := fmt.Sprintf("%s:%d:%d", strings.Split(entry, ":")[0], windup.Milliseconds(), hero.attack().Recovery.Milliseconds())
			if skill != "" {
				got += fmt.Sprintf(":%d", hero.cooldowns[levels.skill(skill)].Sub(room.clock.Now()).Milliseconds())
			}
			if got != entry {
				t.Errorf("the rules do %s, and the times say %s", got, entry)
			}
		}
	}

	room.run(time.Minute)
	room.unlearn(hero, "bash", 1)
	timesAre("Bash taken back", true, sword, "sword+challenge:300:300:30000", longsword, "longsword+challenge:300:300:30000",
		bow, "bow+heavy:500:400:4000", "bow+challenge:300:300:30000")
	room.drop(hero, "l0")
	timesAre("one of two longswords dropped", false, sword, "sword+challenge:300:300:30000", longsword, "longsword+challenge:300:300:30000",
		bow, "bow+heavy:500:400:4000", "bow+challenge:300:300:30000")
	room.drop(hero, "b")
	timesAre("the bow in hand dropped", true, sword, "sword+challenge:300:300:30000", longsword, "longsword+challenge:300:300:30000")
	room.rules.Reset()
	timesAre("a tick after a reset", false, sword)
}
