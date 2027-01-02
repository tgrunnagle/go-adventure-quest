package quest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// talksTo lets a hero begin a conversation, and returns its first line.
func (r *testRoom) talksTo(hero *Actor, npcID string) string {
	r.t.Helper()
	r.talk(hero, npcID)
	r.run(tick)
	return lineOf(r.t, hero)
}

// says lets a hero make the choice with a text, without a tick.
func (r *testRoom) says(hero *Actor, text string) {
	r.t.Helper()
	choices := talkOf(r.t, hero).Choices
	i := slices.IndexFunc(choices, func(choice choiceState) bool { return choice.Text == text })
	if i < 0 {
		r.t.Fatalf("%s is not offered %q but %v", hero.GetID(), text, choices)
	}
	r.choose(hero, choices[i].ID)
}

// offered returns the texts of the choices that a hero has.
func offered(t *testing.T, hero *Actor) []string {
	t.Helper()
	var texts []string
	for _, choice := range talkOf(t, hero).Choices {
		texts = append(texts, choice.Text)
	}
	return texts
}

// guideWith returns a room with an NPC like the guide, with other starts and choices at its first line, and a hero beside it.
func guideWith(t *testing.T, starts, choices string) (*testRoom, *Actor) {
	t.Helper()
	room, hero := field(t, empty(60, 40), "")
	entries, err := parseNPCs([]byte(`[{"id": "guide", "name": "Guide", "look": "maren", "cell": {"x": 20, "y": 20}, "starts": [`+starts+`], "lines": [
		{"id": "hello", "text": "Hello.", "choices": [`+choices+`]}, {"id": "more", "text": "More.", "choices": [{"text": "Back", "to": "hello"}]}]}]`), room.gameMap)
	if err != nil {
		t.Fatal(err)
	}
	room.rules.placeNPCs(entries)
	room.put(hero, 470, 410)
	return room, hero
}

// AC1.1: all conditions of a list must hold, and each kind of them says what it has to. no e2e because it is about every
// combination.
func TestFacts_EachCondition(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		conditions string
		facts      []string
		hasFallen  bool
		want       bool
	}{
		{`{"fact": "a"}`, nil, false, false},
		{`{"fact": "a"}`, []string{"b", "a"}, false, true},
		{`{"notFact": "a"}`, []string{"b"}, false, true},
		{`{"notFact": "a"}`, []string{"a"}, false, false},
		{`{"fallen": "warden"}`, nil, false, false},
		{`{"fallen": "warden"}`, nil, true, true},
		{`{"notFallen": "warden"}`, nil, false, true},
		{`{"notFallen": "warden"}`, nil, true, false},
		{`{"fact": "a"}, {"fallen": "warden"}`, []string{"a"}, false, false},
		{`{"fact": "a"}, {"fallen": "warden"}`, nil, true, false},
		{`{"fact": "a"}, {"fallen": "warden"}`, []string{"a"}, true, true},
	} {
		t.Run(fmt.Sprintf("%s with %v and %v", tt.conditions, tt.facts, tt.hasFallen), func(t *testing.T) {
			t.Parallel()
			room, hero := guideWith(t, `{"line": "more", "if": [`+tt.conditions+`]}, {"line": "hello"}`, `{"text": "On", "if": [`+tt.conditions+`]}, {"text": "Bye"}`)
			hero.facts = tt.facts
			if tt.hasFallen {
				room.saves(MapCrypt, fallenWarden, true)
				room.run(tick)
			}
			start, choices := "Hello.", []string{"Bye"}
			if tt.want {
				start, choices = "More.", []string{"On", "Bye"}
			}
			if got := room.talksTo(hero, guideID); got != start {
				t.Errorf("the conversation begins with %q, want %q", got, start)
			}
			room.rules.say(hero, room.rules.npcs[0], room.rules.npcs[0].entry.line("hello"))
			room.run(tick)
			if got := offered(t, hero); !slices.Equal(got, choices) {
				t.Errorf("the hero is offered %q, want %q", got, choices)
			}
		})
	}
}

// AC1.3: a choice whose condition no longer holds when it is made changes nothing, and the hero gets the line anew with what
// is offered now. One that was not offered as the line was shown does nothing either. no e2e because it is a race.
func TestFacts_ChoiceGone(t *testing.T) {
	t.Parallel()
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "He lives", "to": "more", "if": [{"notFallen": "warden"}], "note": "a"},
		{"text": "He fell", "to": "more", "if": [{"fallen": "warden"}]}, {"text": "Bye"}`)
	room.talksTo(hero, guideID)
	if got, want := offered(t, hero), []string{"He lives", "Bye"}; !slices.Equal(got, want) {
		t.Fatalf("at first the hero is offered %q, want %q", got, want)
	}
	room.choose(hero, guideID+".hello.2")
	room.run(tick)
	if got := lineOf(t, hero); got != "Hello." {
		t.Errorf("a choice that is not offered leads to %q", got)
	}

	room.saves(MapCrypt, fallenWarden, true)
	room.says(hero, "He lives")
	room.run(tick)
	if got, want := offered(t, hero), []string{"He fell", "Bye"}; lineOf(t, hero) != "Hello." || !slices.Equal(got, want) {
		t.Errorf("the hero has the line %q with %q, want the first one anew with %q", lineOf(t, hero), got, want)
	}
	if len(hero.facts) != 0 || hero.xp != 0 || len(room.rules.items) != 0 {
		t.Errorf("the hero has the facts %q and %d experience, and the room %d items, want nothing", hero.facts, hero.xp, len(room.rules.items))
	}
	room.says(hero, "He fell")
	room.run(tick)
	if got := lineOf(t, hero); got != "More." {
		t.Errorf("the choice that is offered now leads to %q", got)
	}
}

// Two files of NPCs, where one depends on what another map's notes.
const (
	smithFile = `[{"id": "smith", "name": "Smith", "look": "maren", "cell": {"x": 6, "y": 9}, "starts": [{"line": "again", "if": [{"fact": "seen"}, {"fallen": "warden"}]}, {"line": "hello"}],
		"lines": [{"id": "hello", "text": "Hello.", "choices": [{"text": "Bye", "if": [{"notFact": "seen"}]}]}, {"id": "again", "text": "Again.", "choices": []}]}]`
	seerFile = `[{"id": "seer", "name": "Seer", "look": "maren", "cell": {"x": 112, "y": 18}, "starts": [{"line": "hello"}],
		"lines": [{"id": "hello", "text": "Look.", "choices": [{"text": "I see", "to": "hello", "note": "seen"}]}]}]`
)

// refuses fails the test unless the files are refused once old is new in one of them, with a text, the map and the NPC.
func refuses(t *testing.T, old, new, mapAndNPC, want string) {
	t.Helper()
	files := [2]string{smithFile, seerFile}
	if n := strings.Count(files[0], old) + strings.Count(files[1], old); n != 1 {
		t.Fatalf("the good files have %q %d times", old, n)
	}
	for i := range files {
		files[i] = strings.Replace(files[i], old, new, 1)
	}
	_, err := readNPCs(fstest.MapFS{"npcs/vale.json": {Data: []byte(files[0])}, "npcs/moor.json": {Data: []byte(files[1])}}, maps)
	if err == nil {
		t.Fatal("the files are accepted")
	}
	for _, part := range []string{mapAndNPC, want} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("the error is %q, want it to have %q", err, part)
		}
	}
}

const (
	inSmith = `map vale, NPC "smith"`
	inSeer  = `map moor, NPC "seer"`
)

// AC1.4: files whose conditions have a fault are refused with the map and the NPC, and a fact can be from another map. no e2e
// because it is about files of the build.
func TestParseNPCs_Conditions(t *testing.T) {
	t.Parallel()
	if _, err := readNPCs(fstest.MapFS{"npcs/vale.json": {Data: []byte(smithFile)}, "npcs/moor.json": {Data: []byte(seerFile)}}, maps); err != nil {
		t.Fatalf("good files are refused: %v", err)
	}
	for name, tt := range map[string]struct{ old, new, want string }{
		"an unknown boss":             {`{"fallen": "warden"}`, `{"fallen": "king"}`, `"king"`},
		"an unknown boss, not fallen": {`{"fallen": "warden"}`, `{"notFallen": "king"}`, `"king"`},
		"an enemy that is no boss":    {`{"fallen": "warden"}`, `{"fallen": "skeleton"}`, `"skeleton"`},
		"a fact that nobody notes":    {`{"fact": "seen"}`, `{"fact": "heard"}`, `"heard"`},
		"the same at a choice":        {`{"notFact": "seen"}`, `{"notFact": "heard"}`, `"heard"`},
		"a condition at the last": {`{"line": "hello"}],
		"lines": [{"id": "hello", "text": "Hello."`, `{"line": "hello", "if": [{"fact": "seen"}]}],
		"lines": [{"id": "hello", "text": "Hello."`, "last of starts"},
		"an empty condition":   {`{"notFact": "seen"}`, `{}`, "one of fact"},
		"two in one condition": {`{"notFact": "seen"}`, `{"notFact": "seen", "fallen": "warden"}`, "one of fact"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refuses(t, tt.old, tt.new, inSmith, tt.want)
		})
	}
}
