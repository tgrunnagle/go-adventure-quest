package quest

import (
	"encoding/json"
	"fmt"
	stdmaps "maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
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

// AC1.1: Ilse speaks of the Warden as alive until he has fallen, and then asks about him. Two heroes who answer differently
// get different greetings from then on. no e2e because it takes the fall of the Warden.
func TestFacts_Conditions(t *testing.T) {
	t.Parallel()
	const ilse = "npc-ilse"
	room := shippedRoom(t, engine.Options{}, MapVale)
	i := slices.IndexFunc(room.rules.npcs, func(n *NPC) bool { return n.GetID() == ilse })
	ann, ben := room.join("ann"), room.join("ben")
	for _, hero := range []*Actor{ann, ben} {
		room.put(hero, room.rules.npcs[i].x+40, room.rules.npcs[i].y-20)
	}

	before := room.talksTo(ann, ilse)
	room.says(ann, "What do you know of the Warden?")
	room.run(tick)
	if got := lineOf(t, ann); !strings.Contains(got, "He stands down there in the Crypt") {
		t.Errorf("before the fall Ilse says %q of the Warden, want that he stands there", got)
	}

	room.saves(MapCrypt, fallenWarden, true)
	for _, hero := range []*Actor{ann, ben} {
		if got := room.talksTo(hero, ilse); got == before || !strings.Contains(got, "Did he speak") {
			t.Fatalf("after the fall Ilse begins with %q, want her question", got)
		}
	}
	room.says(ann, `"Then you hold it." That was all.`)
	room.says(ben, "He spoke of you. He said he was proud.")
	room.run(tick)
	if ann.xp != 150 || ben.xp != 150 {
		t.Errorf("the heroes have %d and %d experience, want 150 for the end of the story either way", ann.xp, ben.xp)
	}
	if got := lineOf(t, ann); !strings.Contains(got, "That's all he ever said to me, too.") {
		t.Errorf("Ilse answers the truth with %q", got)
	}
	for range 2 {
		for hero, want := range map[*Actor]string{ann: "The one who tells me how it was", ben: "were those his words?"} {
			if got := room.talksTo(hero, ilse); !strings.Contains(got, want) {
				t.Errorf("Ilse greets %s with %q, want one with %q", hero.GetID(), got, want)
			}
		}
	}
	if ann.xp != 150 || ben.xp != 150 {
		t.Errorf("after the greetings the heroes have %d and %d experience", ann.xp, ben.xp)
	}
}

// Maren, the Hanged Man, Dace and Sir Aldous greet a hero by whether they have met it, and after the fall of the Warden everybody with the
// same line. no e2e because it takes the fall of the Warden.
func TestFacts_Greetings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		mapType          game_maps.MapType
		npcID, fact      string
		hello, met, fell string
	}{
		{MapVale, "npc-maren", "maren-met", "hello", "returned", "after"},
		{MapMoor, "npc-moor-hanged-man", "hanged-man-met", "hello", "returned", "after"},
		{MapVale, "npc-dace", "dace-met", "hello", "returned", "after"},
		{MapCrypt, "npc-crypt-aldous", "aldous-met", "hello", "returned", "after"},
	} {
		t.Run(tt.npcID, func(t *testing.T) {
			t.Parallel()
			room := shippedRoom(t, engine.Options{}, tt.mapType)
			npc := room.rules.npcs[slices.IndexFunc(room.rules.npcs, func(n *NPC) bool { return n.GetID() == tt.npcID })]
			hero, other := room.join("ann"), room.join("ben")
			at := around(room, npc, TalkPx)[0]
			greets := func(what string, hero *Actor, lineID string) {
				t.Helper()
				room.put(hero, at.x, at.y)
				if got, want := room.talksTo(hero, tt.npcID), npc.entry.line(lineID).Text; got != want {
					t.Errorf("%s is greeted with %q, want %q", what, got, want)
				}
			}
			greets("a new hero", hero, tt.hello)
			room.choose(hero, talkOf(t, hero).Choices[0].ID)
			room.run(tick)
			if !slices.Equal(hero.facts, []string{tt.fact}) {
				t.Fatalf("after the first talk the hero has the facts %q, want %s", hero.facts, tt.fact)
			}
			greets("a hero that it has met", hero, tt.met)
			if tt.mapType == MapCrypt {
				room.rules.bossesLeft = []string{"warden"} // A room knows by itself who has fallen in its own zone
			} else {
				room.saves(MapCrypt, fallenWarden, true)
			}
			greets("the same hero after the fall", hero, tt.fell)
			greets("a new hero after the fall", other, tt.fell)
		})
	}
}

// Sir Aldous asks what happened to the Warden once, whatever the hero answers. no e2e because it takes the fall of the Warden.
func TestFacts_AldousAsksOnce(t *testing.T) {
	t.Parallel()
	const aldous = "npc-crypt-aldous"
	room := shippedRoom(t, engine.Options{}, MapCrypt)
	room.rules.bossesLeft = []string{"warden"}
	npc := room.rules.npcs[slices.IndexFunc(room.rules.npcs, func(n *NPC) bool { return n.GetID() == aldous })]
	at := around(room, npc, TalkPx)[0]
	for i, choice := range npc.entry.line("after").Choices {
		hero := room.join(fmt.Sprintf("hero-%d", i))
		room.put(hero, at.x, at.y)
		if got, want := room.talksTo(hero, aldous), npc.entry.line("after").Text; got != want {
			t.Errorf("a new hero is greeted with %q, want %q", got, want)
		}
		room.says(hero, choice.Text)
		room.run(tick)
		if got, want := room.talksTo(hero, aldous), npc.entry.line("told").Text; got != want {
			t.Errorf("after the answer %q the hero is greeted with %q, want %q", choice.Text, got, want)
		}
	}
}

// facts returns those that the NPC depends on or notes.
func (e npcEntry) facts() map[string]bool {
	all := make(map[string]bool)
	for _, c := range e.conditions() {
		all[c.Fact+c.NotFact] = true
	}
	for _, line := range e.Lines {
		for _, choice := range line.Choices {
			all[choice.Note] = true
		}
	}
	delete(all, "") // Of conditions about a boss, and of choices without a note
	return all
}

// sharingFacts returns the NPCs of the game by their IDs, in groups: no NPC depends on a fact that one of another group notes.
// A walk through the conversations goes through every combination of facts, so one through all NPCs at once would take far
// too long, while one through a group meets the same lines.
func sharingFacts() []map[string]npcEntry {
	type group struct {
		npcs  map[string]npcEntry
		facts map[string]bool
	}
	var groups []group
	for _, entries := range npcEntries {
		for _, entry := range entries {
			joined := group{map[string]npcEntry{entry.ID: entry}, entry.facts()}
			var others []group
			for _, other := range groups {
				isApart := true
				for fact := range other.facts {
					isApart = isApart && !joined.facts[fact]
				}
				if isApart {
					others = append(others, other)
					continue
				}
				stdmaps.Copy(joined.npcs, other.npcs)
				stdmaps.Copy(joined.facts, other.facts)
			}
			groups = append(others, joined)
		}
	}
	all := make([]map[string]npcEntry, 0, len(groups))
	for _, group := range groups {
		all = append(all, group.npcs)
	}
	return all
}

// Every line of the game is met by some hero that only talks, before or after the fall of the Warden. The walk goes on from
// each start by each choice that is offered, with the facts that the choices before gave, also those of other maps.
func TestShippedNPCs_EachLineIsMet(t *testing.T) {
	t.Parallel()
	for _, npcs := range sharingFacts() {
		checkEachLineIsMet(t, npcs)
	}
}

// checkEachLineIsMet fails the test for each line of the NPCs that no hero can meet that talks only to them.
func checkEachLineIsMet(t *testing.T, npcs map[string]npcEntry) {
	t.Helper()
	room, hero := field(t, empty(60, 40), "")
	type at struct {
		npcID, lineID, facts string
		hasFallen            bool
	}
	met, isSeen := make(map[string]bool), make(map[at]bool)
	// A place without an NPC is a hero in no conversation
	next := []at{{}, {hasFallen: true}}
	for len(next) > 0 {
		now := next[0]
		next = next[1:]
		if isSeen[now] {
			continue
		}
		isSeen[now] = true
		hero.facts, room.rules.bossesLeft = strings.Fields(now.facts), nil
		if now.hasFallen {
			room.rules.bossesLeft = []string{"warden"}
		}
		if now.npcID == "" {
			for id, entry := range npcs {
				start := slices.IndexFunc(entry.Starts, func(start startEntry) bool { return room.rules.holdAll(start.If, hero) })
				next = append(next, at{id, entry.Starts[start].Line, now.facts, now.hasFallen})
			}
			continue
		}
		met[now.npcID+"."+now.lineID] = true
		for _, choice := range npcs[now.npcID].line(now.lineID).Choices {
			if !room.rules.holdAll(choice.If, hero) {
				continue
			}
			facts := strings.Fields(now.facts)
			if choice.Note != "" && !slices.Contains(facts, choice.Note) {
				facts = append(facts, choice.Note)
				slices.Sort(facts)
			}
			then := at{facts: strings.Join(facts, " "), hasFallen: now.hasFallen}
			next = append(next, then, at{facts: then.facts, hasFallen: true})
			if choice.To != nil {
				then.npcID, then.lineID = now.npcID, *choice.To
				next = append(next, then)
			}
		}
	}
	for id, entry := range npcs {
		for _, line := range entry.Lines {
			if !met[id+"."+line.ID] {
				t.Errorf("no hero can meet the line %q of %s", line.ID, id)
			}
		}
	}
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
			room.rules.say(hero, room.rules.npcs[0], room.rules.npcs[0].entry.line("hello"), nil)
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
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "He lives", "to": "more", "if": [{"notFallen": "warden"}], "note": "a", "reward": {"xp": 9, "weapon": "bow"}},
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

// AC2.3: choosing twice before the next tick gives one reward, and so does choosing again later. A hero at level 20 gets the
// weapon and no more experience. no e2e because it needs exact ticks.
func TestReward_Once(t *testing.T) {
	t.Parallel()
	const choices = `{"text": "Give", "to": "hello", "note": "a", "reward": {"xp": 150, "weapon": "longsword"}}, {"text": "Bye", "to": "more"}`
	for name, tt := range map[string]struct {
		xp, want int
		got      *gotState
	}{
		"a new hero":    {0, 150, &gotState{XP: 150, Weapon: "longsword"}},
		"near the last": {levels.most() - 10, levels.most(), &gotState{XP: 10, Weapon: "longsword"}},
		"at level 20":   {levels.most(), levels.most(), &gotState{Weapon: "longsword"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room, hero := guideWith(t, `{"line": "hello"}`, choices)
			hero.xp = tt.xp
			room.talksTo(hero, guideID)
			room.save()
			room.says(hero, "Give")
			room.says(hero, "Give")
			room.run(tick)
			if got := talkOf(t, hero).Got; !reflect.DeepEqual(got, tt.got) {
				t.Errorf("the next line says that the hero got %+v, want %+v", got, tt.got)
			}

			// Fact and reward are in one document
			var saved savedHero
			if err := json.Unmarshal(room.save().Heroes[hero.owner()], &saved); err != nil {
				t.Fatal(err)
			}
			items := []heldItem{{ID: "item-a-ann", Kind: "longsword"}}
			if saved.XP != tt.want || !slices.Equal(saved.Facts, []string{"a"}) || !slices.Equal(saved.Items, items) || saved.Equipped != "" {
				t.Errorf("the hero is saved as %+v, want %d experience, the fact and the longsword, which is not equipped", saved, tt.want)
			}

			room.says(hero, "Give")
			room.run(tick)
			if got := talkOf(t, hero).Got; got != nil || hero.xp != tt.want || len(room.rules.items) != 1 || len(hero.facts) != 1 {
				t.Errorf("the second time the hero got %+v, and has %d experience, %d items and the facts %q", got, hero.xp, len(room.rules.items), hero.facts)
			}
		})
	}
}

// A reward of experience alone gives a hero at level 20 nothing, so the next line does not say that it got something.
func TestReward_NothingToGain(t *testing.T) {
	t.Parallel()
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "Give", "to": "more", "note": "a", "reward": {"xp": 150}}`)
	hero.xp = levels.most()
	room.talksTo(hero, guideID)
	room.says(hero, "Give")
	room.run(tick)
	if got := talkOf(t, hero); got.Text != "More." || got.Got != nil || !slices.Equal(hero.facts, []string{"a"}) {
		t.Errorf("the hero has the line %+v and the facts %q, want the next line without what it got, and the fact", got, hero.facts)
	}
}

// A choice that comes after the player has left the conversation, in the same tick, gives nothing.
func TestReward_AfterLeaving(t *testing.T) {
	t.Parallel()
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "Give", "to": "more", "note": "a", "reward": {"xp": 5}}`)
	room.talksTo(hero, guideID)
	room.act(hero, types.Action{Type: "talk"})
	room.says(hero, "Give")
	room.run(tick)
	if got := lineOf(t, hero); got != "" || hero.xp != 0 || len(hero.facts) != 0 {
		t.Errorf("the hero has the line %q, %d experience and the facts %q, want nothing", got, hero.xp, hero.facts)
	}
}

// A player that answers and leaves the conversation in one tick has what the choice gives, and the conversation ends.
func TestReward_ThenLeave(t *testing.T) {
	t.Parallel()
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "Give", "to": "more", "note": "a", "reward": {"xp": 5}}`)
	room.talksTo(hero, guideID)
	room.says(hero, "Give")
	room.act(hero, types.Action{Type: "talk"})
	room.run(tick)
	if got := lineOf(t, hero); got != "" || hero.xp != 5 || !slices.Equal(hero.facts, []string{"a"}) {
		t.Errorf("the hero has the line %q, %d experience and the facts %q, want none, 5 and the one", got, hero.xp, hero.facts)
	}
}

// A reset takes the facts and the rewards, so that a hero can get them again.
func TestReward_Reset(t *testing.T) {
	t.Parallel()
	room, hero := guideWith(t, `{"line": "hello"}`, `{"text": "Give", "to": "more", "note": "a", "reward": {"weapon": "longsword"}}`)
	for i := range 2 {
		room.put(hero, 470, 410)
		room.talksTo(hero, guideID)
		room.says(hero, "Give")
		room.run(tick)
		item := room.item("item-a-ann")
		if item.holder != hero || len(hero.facts) != 1 {
			t.Fatalf("time %d: the longsword is not with the hero, which has the facts %q", i+1, hero.facts)
		}
		room.rules.Reset()
		if len(room.rules.items) != 0 || room.inRoom(item) || len(hero.facts) != 0 {
			t.Fatalf("after reset %d there are %d items, and the hero has the facts %q", i+1, len(room.rules.items), hero.facts)
		}
	}
}

// A hero of the version from before facts has its fires and its slots, and no fact. Once it has one, all three are saved
// together and there again, and a hero from before fires were kept has its checkpoint as the only one.
func TestLoad_FiresAndFacts(t *testing.T) {
	t.Parallel()
	const before = `"zone":"test","checkpoint":"` + westFire + `","fires":[{"zone":"home","id":"` + homeFire + `"},{"zone":"test","id":"` + westFire + `"}],"xp":160,"skills":{"bash":1},"slots":["","","bash",""]`
	room := travelRoom(t, false, nil)
	ann := engine.Owner{Username: "ann"}
	room.saved[ann] = json.RawMessage(`{"version":13,` + before + `}`)
	hero := room.join("ann")
	if got := hero.firesText(); got != homeFire+","+westFire || len(hero.facts) != 0 {
		t.Errorf("the hero opens with the fires %q and the facts %q, want both fires and no fact", got, hero.facts)
	}
	barIs(t, "opened", room, hero, ",,bash,")

	hero.facts, hero.hasChanged = []string{"a"}, true
	room.save()
	if got, want := string(room.saved[ann]), `{"version":14,`+before+`,"facts":["a"]}`; got != want {
		t.Errorf("the hero is saved as\n%s\nwant\n%s", got, want)
	}
	again := travelRoom(t, false, nil)
	again.saved[ann] = room.saved[ann]
	again.saved[engine.Owner{Username: "ben"}] = json.RawMessage(`{"version":12,"zone":"test","checkpoint":"` + eastFire + `"}`)
	hero = again.join("ann")
	if got := hero.firesText(); got != homeFire+","+westFire || !slices.Equal(hero.facts, []string{"a"}) {
		t.Errorf("opened again the hero has the fires %q and the facts %q", got, hero.facts)
	}
	barIs(t, "opened again", again, hero, ",,bash,")
	if ben := again.join("ben"); ben.firesText() != eastFire || len(ben.facts) != 0 {
		t.Errorf("the hero of version 12 has the fires %q and the facts %q, want its checkpoint and none", ben.firesText(), ben.facts)
	}
}

// Two files of NPCs, where one depends on what another map's notes.
const (
	smithFile = `[{"id": "smith", "name": "Smith", "look": "maren", "cell": {"x": 6, "y": 9}, "starts": [{"line": "again", "if": [{"fact": "seen"}, {"fallen": "warden"}]}, {"line": "hello"}],
		"lines": [{"id": "hello", "text": "Hello.", "choices": [{"text": "Bye", "if": [{"notFact": "seen"}]}]}, {"id": "again", "text": "Again.", "choices": []}]}]`
	seerFile = `[{"id": "seer", "name": "Seer", "look": "maren", "cell": {"x": 112, "y": 18}, "starts": [{"line": "hello"}],
		"lines": [{"id": "hello", "text": "Look.", "choices": [{"text": "I see", "to": "hello", "note": "seen", "reward": {"xp": 1, "weapon": "longsword"}}]}]}]`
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

// AC2.4: a reward that a hero could not get, or get again, is refused. no e2e because it is about files of the build.
func TestParseNPCs_Rewards(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ old, new, want string }{
		"without a note":           {`"note": "seen", `, ``, "needs a note"},
		"an unknown weapon":        {`"weapon": "longsword"`, `"weapon": "wand"`, `"wand"`},
		"a weapon that is no item": {`"weapon": "longsword"`, `"weapon": "sword"`, `"sword"`},
		"no experience":            {`"xp": 1`, `"xp": 0`, "0 experience"},
		"less than none":           {`"xp": 1`, `"xp": -5`, "-5 experience"},
		"nothing":                  {`"xp": 1, "weapon": "longsword"`, ``, "xp or weapon"},
		"without a next line":      {`"to": "hello", `, ``, "needs a to"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refuses(t, tt.old, tt.new, inSeer, tt.want)
		})
	}
	t.Run("too many bytes", func(t *testing.T) {
		t.Parallel()
		// Without the reward the line has just as many bytes as it may have
		file := strings.NewReplacer(`"Look."`, `"`+strings.Repeat("語", 240)+`"`, `"I see"`, `"`+strings.Repeat("語", 70)+strings.Repeat("x", 8)+`"`).Replace(seerFile)
		for reward, want := range map[string]bool{`"xp": 1, "weapon": "longsword"`: false, "": true} {
			file := file
			if reward == "" {
				file = strings.Replace(file, `, "reward": {"xp": 1, "weapon": "longsword"}`, "", 1)
			}
			_, err := readNPCs(fstest.MapFS{"npcs/moor.json": {Data: []byte(file)}}, maps)
			if (err == nil) != want || !want && !strings.Contains(err.Error(), "bytes") {
				t.Errorf("with the reward {%s} the error is %v", reward, err)
			}
		}
	})
}
