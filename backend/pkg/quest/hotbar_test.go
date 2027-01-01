package quest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
)

// assign puts a skill in a slot of a hero, or empties it.
func (r *testRoom) assign(hero *Actor, skill string, slot int) {
	r.act(hero, types.Action{Type: "assign", Target: skill, Slot: slot})
}

// barIs fails the test unless clients get, with the next tick, that a hero has these skills in its slots.
func barIs(t *testing.T, what string, room *testRoom, hero *Actor, want string) {
	t.Helper()
	room.run(tick)
	if bar, _ := hero.GetStateValue(StateBar); bar != want {
		t.Errorf("%s: the slots have %q, want %q", what, bar, want)
	}
}

// fiveActive returns a hero that has learned the five active skills one after another, by which the last one is in no slot.
func fiveActive(t *testing.T) (*testRoom, *Actor) {
	t.Helper()
	room, hero := aloneAt(t, 20)
	room.raise(hero, "str", 10)
	room.raise(hero, "dex", 10)
	for _, skill := range []string{"bash", "whirl", "heavy", "volley", "challenge"} {
		room.learn(hero, skill, 1)
	}
	barIs(t, "five skills learned", room, hero, "bash,whirl,heavy,volley")
	return room, hero
}

// AC2.3: the first four active skills fill the slots, and the fifth is in none until its player puts it in one, in place of
// what was there. Two that are in slots change places. no e2e because five skills take many minutes of play; the browser
// test is that of AC2.1.
func TestHotbar_Assign(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		act  func(room *testRoom, hero *Actor)
		want string
	}{
		"the fifth in slot 2": {func(room *testRoom, hero *Actor) { room.assign(hero, "challenge", 2) }, "bash,challenge,heavy,volley"},
		"two change places":   {func(room *testRoom, hero *Actor) { room.assign(hero, "volley", 1) }, "volley,whirl,heavy,bash"},
		"where it is":         {func(room *testRoom, hero *Actor) { room.assign(hero, "whirl", 2) }, "bash,whirl,heavy,volley"},
		"emptied":             {func(room *testRoom, hero *Actor) { room.assign(hero, "", 3) }, "bash,whirl,,volley"},
		"with an empty one": {func(room *testRoom, hero *Actor) {
			room.assign(hero, "", 3)
			room.assign(hero, "bash", 3)
		}, ",whirl,bash,volley"},
		"out and in again": {func(room *testRoom, hero *Actor) {
			room.assign(hero, "challenge", 2)
			room.assign(hero, "whirl", 4)
		}, "bash,challenge,heavy,whirl"},
		"when dead": {func(room *testRoom, hero *Actor) {
			hero.health = 0
			room.run(tick)
			room.assign(hero, "challenge", 1)
		}, "challenge,whirl,heavy,volley"},
		"without a rank": {func(room *testRoom, hero *Actor) {
			room.unlearn(hero, "challenge", 1)
			room.assign(hero, "challenge", 1)
		}, "bash,whirl,heavy,volley"},
		"a second rank": {func(room *testRoom, hero *Actor) {
			room.assign(hero, "", 1)
			room.learn(hero, "bash", 1)
		}, ",whirl,heavy,volley"},
		"a passive one": {func(room *testRoom, hero *Actor) {
			room.assign(hero, "", 1)
			room.learn(hero, "vigor", 1)
		}, ",whirl,heavy,volley"},
	} {
		room, hero := fiveActive(t)
		tt.act(room, hero)
		barIs(t, name, room, hero, tt.want)
	}
}

// A skill that loses its last rank keeps its slot, which shows as empty and is free for another skill.
func TestHotbar_LastRank(t *testing.T) {
	t.Parallel()
	room, hero := fiveActive(t)
	room.assign(hero, "bash", 3)
	barIs(t, "moved", room, hero, "heavy,whirl,bash,volley")
	room.act(hero, types.Action{Type: "resetSkills"})
	barIs(t, "all taken back", room, hero, ",,,")
	room.learn(hero, "volley", 1) // Which needs Heavy Shot
	room.learn(hero, "bash", 1)
	barIs(t, "learned anew", room, hero, ",,bash,")
	room.learn(hero, "challenge", 1)
	barIs(t, "one without a slot", room, hero, "challenge,,bash,")
	room.learn(hero, "heavy", 1)
	barIs(t, "one whose slot was taken", room, hero, "challenge,heavy,bash,")

	// One that is moved to a slot that is kept for another changes places with that one
	room.assign(hero, "heavy", 4)
	barIs(t, "moved to a free slot", room, hero, "challenge,,bash,heavy")
	room.learn(hero, "volley", 1)
	barIs(t, "the one that the slot was kept for", room, hero, "challenge,volley,bash,heavy")
}

// What a hero leaves with and what a reset takes.
func TestHotbar_LeaveAndReset(t *testing.T) {
	t.Parallel()
	room, hero := fiveActive(t)
	room.run(tick)
	room.save()
	room.assign(hero, "challenge", 1)
	if !room.save().IsEmpty() {
		t.Error("the slots are saved before the next tick")
	}
	if room.run(tick); room.save().IsEmpty() {
		t.Error("nothing to save after a slot has changed")
	}
	room.assign(hero, "challenge", 1)
	if room.run(tick); !room.save().IsEmpty() {
		t.Error("something to save after nothing has changed")
	}
	room.unlearn(hero, "challenge", 1)
	room.assign(hero, "whirl", 4) // Without a tick after it
	room.leave("ann")
	back := room.rejoin("ann")
	barIs(t, "back again", room, back, ",volley,heavy,whirl")
	room.learn(back, "challenge", 1)
	barIs(t, "the kept slot", room, back, "challenge,volley,heavy,whirl")

	room.rules.Reset()
	barIs(t, "after the reset", room, back, ",,,")
	back.xp = levels.start(2)
	room.learn(back, "bash", 1)
	barIs(t, "learned after the reset", room, back, "bash,,,")
}

// A refused action does not say what was sent, and an event that names an enemy does nothing. The ways in are those of
// AC2.4.
func TestHotbar_ParseRefused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	for _, tt := range []struct {
		id, target string
		slot       int
	}{
		{hero.GetID(), "bash", 0}, {hero.GetID(), "bash", 5}, {hero.GetID(), "bash", -1}, {hero.GetID(), "", 0},
		{hero.GetID(), "luck<script>", 1}, {hero.GetID(), "BASH", 1}, {hero.GetID(), "vigor", 1},
		{enemy.GetID(), "bash", 1}, {enemy.GetID(), "", 1},
	} {
		_, err := room.rules.ParseAction(tt.id, types.Action{Type: "assign", Target: tt.target, Slot: tt.slot})
		if err == nil || !strings.HasPrefix(err.Error(), "Invalid action") || tt.target != "" && strings.Contains(err.Error(), tt.target) {
			t.Errorf("%q in slot %d for %s: the error is %v", tt.target, tt.slot, tt.id, err)
		}
	}
	enemy.Handle(room.rules.event(EventAssignInput, map[string]interface{}{dataPlayerID: enemy.GetID(), dataTarget: "bash", dataSlot: 1}), nil)
	if _, has := enemy.GetStateValue(StateBar); has || enemy.slots != (hotbar{}) || enemy.brain.controlled {
		t.Error("a slot does something for an enemy")
	}
}

// AC2.6: a saved slot with a skill that this server does not know as an active one is empty, and a skill that is in two
// slots stays in the first. The world opens, with all else. no e2e because no page can make such a world.
func TestLoad_Hotbar(t *testing.T) {
	t.Parallel()
	const skills = `{"bash": 1, "whirl": 1, "heavy": 1}`
	for _, tt := range []struct {
		version int
		slots   string // As it is in the document, or empty for none
		want    string
	}{
		{10, `["heavy", "", "bash", "whirl"]`, "heavy,,bash,whirl"},
		{10, `["heavy", "fireball", "vigor", "bash"]`, "heavy,,,bash"},
		{10, `["heavy", "bash", "heavy", "bash"]`, "heavy,bash,,"},
		{10, `["volley", "bash"]`, ",bash,,"}, // Volley has no rank
		{10, `["", "", "", "", "bash"]`, ",,,"},
		{10, ``, ",,,"},
		{9, ``, "bash,whirl,heavy,"},
		{8, ``, "bash,whirl,heavy,"},
		{9, `["heavy"]`, "bash,whirl,heavy,"},
	} {
		what := fmt.Sprintf("version %d with %s", tt.version, tt.slots)
		slots := ""
		if tt.slots != "" {
			slots = `, "slots": ` + tt.slots
		}
		room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
		owner := engine.Owner{Username: "ANN"}
		room.saved[owner] = json.RawMessage(fmt.Sprintf(`{"version": %d, "xp": 53200, "attributes": {"str": 10}, "skills": %s%s}`, tt.version, skills, slots))
		if err := (Quest{}).CheckWorld(Quest{}.Maps(), &engine.WorldState{Heroes: room.saved}); err != nil {
			t.Errorf("%s: the world is refused: %v", what, err)
		}
		hero := room.enter(engine.Join{PlayerID: "1", Name: "ann", Username: "ANN"})
		barIs(t, what, room, hero, tt.want)
		skillsAre(t, what, hero, "bash:1,whirl:1,heavy:1")
	}

	// Five learned skills in the order of the file, the last of which is in no slot
	saved, err := readHero(json.RawMessage(`{"version": 9, "xp": 53200, "attributes": {"str": 10, "dex": 10},
		"skills": {"challenge": 1, "volley": 1, "heavy": 1, "whirl": 1, "bash": 1}}`))
	if err != nil || !slices.Equal(saved.Slots, []string{"bash", "whirl", "heavy", "volley"}) {
		t.Errorf("five skills of an older version: %+v, %v", saved, err)
	}
	// Skills that do not fit are taken back, so that there is nothing to put in the slots
	saved, err = readHero(json.RawMessage(`{"version": 9, "xp": 40, "skills": {"bash": 1, "heavy": 1}}`))
	if err != nil || saved.Skills != nil || saved.Slots != nil {
		t.Errorf("skills that do not fit: %+v, %v", saved, err)
	}
}
