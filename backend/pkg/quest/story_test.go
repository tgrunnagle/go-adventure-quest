package quest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
)

const (
	firstGoal = "Cross the Moor and end what stirs in the Crypt"
	oskGoal   = "Follow the bells into the Drowned Parish"
	lastGoal  = "Rest at the fire. The way on is not open yet"
)

// saves lets another zone of the world of a room have saved a document, as a change of it if isNew.
func (r *testRoom) saves(zone game_maps.MapType, document string, isNew bool) {
	r.savedZones = map[game_maps.MapType]json.RawMessage{zone: json.RawMessage(document)}
	if isNew {
		r.zonesRevision++
	}
}

const (
	fallenWarden = `{"version":11,"items":[],"bossesLeft":["warden"]}`
	nobodyFallen = `{"version":11,"items":[]}`
)

// AC1.3: as long as no zone has saved anything else, the rules do not read what the zones have saved, whatever heroes do:
// here that would tell them that nobody has fallen. TestWorld_SavedZones shows that the number stands still meanwhile. no
// e2e because a player does not notice it.
func TestFallen_ReadsOnlyChanges(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	hero := room.join("ann")
	room.join("ben")
	room.saves(MapCrypt, fallenWarden, true)
	if room.run(tick); !room.rules.hasFallen("warden") {
		t.Fatal("the rules do not know that the Warden has fallen in the Crypt")
	}
	room.saves(MapCrypt, nobodyFallen, false)
	for i := range 1000 {
		if i%100 == 0 {
			room.leave("ben")
			room.join("ben")
		}
		hero.gain(1)
		if room.run(tick); !room.rules.hasFallen("warden") {
			t.Fatalf("in tick %d the rules have read what the zones saved", i)
		}
		if changes := room.save(); changes.Zone != nil || len(changes.Heroes) == 0 {
			t.Fatalf("in tick %d the changes are %+v, want some of heroes only", i, changes)
		}
	}
	room.saves(MapCrypt, nobodyFallen, true)
	if room.run(tick); room.rules.hasFallen("warden") {
		t.Error("the rules have not read what a zone saved anew")
	}
	// Its own zone it knows better than what that saved last
	room.saves(room.gameMap.GetType(), fallenWarden, true)
	if room.run(time.Second); room.rules.hasFallen("warden") {
		t.Error("the rules have read what their own zone saved")
	}
}

// wantGoal fails the test unless the state of a hero has a goal.
func wantGoal(t *testing.T, when string, hero *Actor, want string) {
	t.Helper()
	if got, _ := hero.GetStateValue(StateGoal); got != want {
		t.Errorf("%s the goal of %s is %q, want %q", when, hero.GetID(), got, want)
	}
}

// AC2.2: a hero has the goal of the world from its first state on, however it comes into the zone, and only the end of a
// chapter changes it. no e2e because AC2.1 drives the path.
func TestStory_Goal(t *testing.T) {
	t.Parallel()
	room, warden := cryptWarden(t, engine.Options{})
	ann := room.join("ann")
	wantGoal(t, "at the join", ann, firstGoal)
	room.saves(MapVale, nobodyFallen, true)
	skeleton := room.enemy(0)
	room.rules.harm(ann, skeleton, skeleton.health, ann.x, ann.y)
	room.rules.harm(ann, warden, 500, ann.x, ann.y)
	ann.health = 0
	room.run(20 * time.Second)
	wantGoal(t, "after other deaths", ann, firstGoal)

	room.put(ann, 500, 1370) // In the hall, or the Warden would be unharmed again
	room.killBy(ann, warden)
	wantGoal(t, "in the tick in which the Warden falls", ann, oskGoal)
	room.leave("ann")
	wantGoal(t, "after the rejoin", room.join("ann"), oskGoal)
	room.run(time.Second)
	wantGoal(t, "after a second", room.rules.actors[len(room.rules.actors)-1], oskGoal)

	// In another zone, which has not ticked since the Warden fell in the Crypt
	field := newTestRoom(t, engine.Options{}, with(empty(20, 20), 5, 5, '@')...)
	dan := field.join("dan")
	field.run(tick)
	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	field.saves(MapCrypt, string(zone), true)
	ben := field.enter(engine.Join{PlayerID: "ben", Name: "ben", Username: "ben", Arrival: &engine.Arrival{}})
	wantGoal(t, "as he comes from another zone", ben, oskGoal)
	wantGoal(t, "before the next tick", dan, firstGoal)
	field.run(tick)
	wantGoal(t, "after the next tick", dan, oskGoal)

	// The fall of Mother Osk ends the chapter after it, in the Parish and in every other zone
	parish := parishRoom(t)
	parish.saves(MapCrypt, string(zone), true)
	cat, osk := parish.join("cat"), parish.enemyOf(Osk)
	wantGoal(t, "in the Parish", cat, oskGoal)
	parish.put(cat, osk.x-50, osk.y)
	events := parish.killBy(cat, osk)
	wantGoal(t, "in the tick in which Mother Osk falls", cat, lastGoal)
	if words := ofType(events, EventActorSpoke); len(words) != 1 || words[0].Data["objectID"] != osk.GetID() || words[0].Data["text"] != "They were only sleeping." {
		t.Errorf("as she falls Mother Osk says %+v", words)
	}
	parishZone, err := parish.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	field.savedZones = map[game_maps.MapType]json.RawMessage{MapCrypt: zone, MapParish: parishZone}
	field.zonesRevision++
	wantGoal(t, "before the next tick after that", dan, oskGoal)
	field.run(tick)
	wantGoal(t, "after the next tick after that", dan, lastGoal)
	wantGoal(t, "the other hero of that zone", ben, lastGoal)
}

// AC2.3: a boss says its last words the first time that it falls in the life of the world, to everybody in the zone, and
// never again. In a training room it says nothing, and nobody has a goal. no e2e because it takes a second fight.
func TestStory_LastWordsOnce(t *testing.T) {
	t.Parallel()
	spoken := func(events []*game_objects.GameEvent) []*game_objects.GameEvent {
		return ofType(events, EventActorSpoke)
	}
	room, warden := cryptWarden(t, engine.Options{})
	hero := room.join("ann")
	events := room.killBy(hero, warden)
	words := spoken(events)
	if len(words) != 1 || words[0].Data["objectID"] != warden.GetID() || words[0].Data["text"] != "Then you hold it." || len(words[0].Data) != 2 {
		t.Fatalf("the Warden says %+v, want its last words once, and no place", words)
	}
	if !room.rules.IsPublicEvent(EventActorSpoke) {
		t.Error("clients do not get the words")
	}
	if death := ofType(events, EventActorDied); slices.Index(events, death[0]) > slices.Index(events, words[0]) {
		t.Error("the Warden speaks before it dies")
	}

	zone, err := room.rules.SaveZone()
	if err != nil {
		t.Fatal(err)
	}
	room, warden = cryptWarden(t, engine.Options{})
	if err := room.rules.Load(zone); err != nil {
		t.Fatal(err)
	}
	if words := spoken(room.killBy(room.join("ann"), warden)); len(words) != 0 {
		t.Errorf("at its second death the Warden says %+v", words)
	}

	// Nor does one that has fallen in another zone
	room, warden = cryptWarden(t, engine.Options{})
	room.saves(MapVale, fallenWarden, true)
	if words := spoken(room.killBy(room.join("ann"), warden)); len(words) != 0 {
		t.Errorf("after its death in another zone the Warden says %+v", words)
	}

	room, warden = cryptWarden(t, engine.Options{Training: true})
	hero = room.join("ann")
	for range 2 {
		if words := spoken(room.killBy(hero, warden)); len(words) != 0 {
			t.Errorf("in a training room the Warden says %+v", words)
		}
		if goal, exists := hero.GetStateValue(StateGoal); exists {
			t.Errorf("in a training room a hero has the goal %q", goal)
		}
		room.rules.Reset()
	}
}

// AC2.4: a story that cannot be played is refused, and the goal goes from chapter to chapter in the order of the file, over
// those whose boss has fallen already. no e2e because it is about a file of the build.
func TestParseStory(t *testing.T) {
	t.Parallel()
	if _, err := parseStory(storyFile, enemyKinds); err != nil {
		t.Errorf("the story of the build: %v", err)
	}
	kinds := []Kind{{ID: "one", Boss: &Boss{}}, {ID: "two", Boss: &Boss{}}, {ID: "rat"}}
	const one, two = `{"boss": "one", "goal": "First", "lastWords": "Oh"}`, `{"boss": "two", "goal": "Second", "lastWords": "Ah"}`
	parse := func(after string, chapters ...string) (story, error) {
		return parseStory([]byte(`{"chapters": [`+strings.Join(chapters, ",")+`], "after": "`+after+`"}`), kinds)
	}
	parsed, err := parse("Last", one, two)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		fallen []string
		want   string
	}{{nil, "First"}, {[]string{"one"}, "Second"}, {[]string{"two"}, "First"}, {[]string{"two", "one"}, "Last"}} {
		if got := parsed.goal(func(boss string) bool { return slices.Contains(tt.fallen, boss) }); got != tt.want {
			t.Errorf("after the fall of %v the goal is %q, want %q", tt.fallen, got, tt.want)
		}
	}
	for name, tt := range map[string]struct {
		after    string
		chapters []string
		want     string
	}{
		"unknown boss":     {"Last", []string{`{"boss": "three", "goal": "First", "lastWords": "Oh"}`}, "no such boss"},
		"no boss":          {"Last", []string{one, `{"boss": "rat", "goal": "Second", "lastWords": "Ah"}`}, "no such boss"},
		"one boss twice":   {"Last", []string{one, two, one}, "another chapter"},
		"empty goal":       {"Last", []string{`{"boss": "one", "goal": " ", "lastWords": "Oh"}`}, "goal"},
		"empty last words": {"Last", []string{`{"boss": "one", "goal": "First"}`}, "lastWords"},
		"nothing after":    {"", []string{one}, "after"},
		"a field too many": {"Last", []string{`{"boss": "one", "goal": "First", "lastWords": "Oh", "gaol": "x"}`}, "gaol"},
	} {
		if _, err := parse(tt.after, tt.chapters...); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: the error is %v, want one with %q", name, err, tt.want)
		}
	}
}
