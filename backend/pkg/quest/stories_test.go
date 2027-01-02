package quest

import (
	stdmaps "maps"
	"slices"
	"strings"
	"testing"
)

// storiesRoom returns a room with the NPCs of all maps, each where nobody else is near, and a hero.
func storiesRoom(t *testing.T) (*testRoom, *Actor) {
	t.Helper()
	room, hero := field(t, empty(60, 40), "")
	for _, entries := range npcEntries {
		for _, entry := range entries {
			i := len(room.rules.npcs)
			entry.Cell.X, entry.Cell.Y = 5+10*(i%5), 5+10*(i/5)
			room.rules.placeNPCs([]npcEntry{entry})
		}
	}
	return room, hero
}

// greets lets a hero go to an NPC and begin to talk, and returns the ID of the line with which that begins.
func (r *testRoom) greets(hero *Actor, id string) string {
	r.t.Helper()
	npc := r.rules.npcs[slices.IndexFunc(r.rules.npcs, func(n *NPC) bool { return n.entry.ID == id })]
	r.put(hero, npc.x, npc.y)
	if r.talksTo(hero, npc.GetID()) == "" {
		r.t.Fatalf("%s says nothing", id)
	}
	return hero.talk.line.ID
}

// wayTo returns the choices, by their places in their lines, by which a hero gets from the start of a conversation to the one
// that notes a fact, without noting any other on the way. ok is false if it is not offered anywhere.
func (r *testRoom) wayTo(hero *Actor, entry npcEntry, lineID, fact string) (way []int, ok bool) {
	type step struct {
		lineID string
		way    []int
	}
	isSeen := map[string]bool{lineID: true}
	for next := []step{{lineID: lineID}}; len(next) > 0; next = next[1:] {
		for i, choice := range entry.line(next[0].lineID).Choices {
			if !r.rules.holdAll(choice.If, hero) {
				continue
			}
			to := append(slices.Clone(next[0].way), i)
			if choice.Note == fact {
				return to, true
			}
			if choice.To != nil && !isSeen[*choice.To] && (choice.Note == "" || slices.Contains(hero.facts, choice.Note)) {
				isSeen[*choice.To] = true
				next = append(next, step{*choice.To, to})
			}
		}
	}
	return nil, false
}

// gets lets a hero talk to an NPC until it makes the choice that notes a fact, and returns the experience that the next line
// says it got. ok is false if no choice of the conversation notes it.
func (r *testRoom) gets(hero *Actor, id, fact string) (xp int, ok bool) {
	r.t.Helper()
	r.greets(hero, id)
	entry := hero.talk.with.entry
	way, ok := r.wayTo(hero, entry, hero.talk.line.ID, fact)
	for _, i := range way {
		r.choose(hero, entry.choiceID(r.gameMap, hero.talk.line, i))
		r.run(tick)
	}
	if got := talkOf(r.t, hero).Got; ok && got != nil {
		xp = got.XP
	}
	return xp, ok
}

// orders returns all orders of some things.
func orders(things []string) [][]string {
	if len(things) == 0 {
		return [][]string{nil}
	}
	var all [][]string
	for i, first := range things {
		for _, rest := range orders(slices.Delete(slices.Clone(things), i, i+1)) {
			all = append(all, append([]string{first}, rest...))
		}
	}
	return all
}

// storyStep is a step of a story of Lastlight: the choice of an NPC that notes a fact, for some experience.
type storyStep struct {
	npc, fact string
	xp        int
	// needs are the facts without which it is not offered
	needs []string
}

var storySteps = map[string]storyStep{
	"meet Pell":   {npc: "pell", fact: "pell-met"},
	"horse":       {npc: "horse", fact: "pell-vale", xp: 20},
	"doll":        {npc: "doll", fact: "pell-moor", xp: 20},
	"whistle":     {npc: "whistle", fact: "pell-crypt", xp: 20},
	"tell Pell":   {npc: "pell", fact: "pell-done", xp: 150, needs: []string{"pell-vale", "pell-moor", "pell-crypt"}},
	"inscription": {npc: "inscription", fact: "name-read"},
	"tell Tobb":   {npc: "tobb", fact: "name-told", xp: 150, needs: []string{"name-read"}},
}

// storyEnds are the facts that end the stories, by the NPC that notes them.
var storyEnds = map[string]string{"pell": "pell-done", "tobb": "name-told"}

// walkStories lets a new hero do the steps in an order, and adds to open the lines with which Pell and Tobb greet it while
// their story is open. It returns false if a step is not offered yet, as what it needs comes later in the order.
func walkStories(t *testing.T, room *testRoom, hero *Actor, order []string, open map[string]bool) bool {
	t.Helper()
	room.rules.Reset()
	xp := 0
	for _, name := range order {
		step := storySteps[name]
		lacks := func(fact string) bool { return !slices.Contains(hero.facts, fact) }
		if name == "meet Pell" && slices.ContainsFunc(hero.facts, func(fact string) bool { return strings.HasPrefix(fact, "pell-") }) {
			// Pell knows of the thing at once, and greets nobody as a stranger who has found one
			if got := room.greets(hero, "pell"); got == "hello" || got == "returned" {
				t.Fatalf("%v: Pell greets who has found something with the line %s", order, got)
			}
			continue
		}
		got, isOffered := room.gets(hero, step.npc, step.fact)
		if want := !slices.ContainsFunc(step.needs, lacks); isOffered != want {
			t.Fatalf("%v: with the facts %q, %q is offered: %v, want %v", order, hero.facts, name, isOffered, want)
		}
		if !isOffered {
			return false
		}
		if xp += step.xp; got != step.xp || hero.xp != xp {
			t.Fatalf("%v: %q gives %d experience, and the hero has %d, want %d and %d", order, name, got, hero.xp, step.xp, xp)
		}
		for id, end := range storyEnds {
			if lacks(end) {
				open[id+"."+room.greets(hero, id)] = true
			}
		}
	}
	return true
}

// AC1.2 of #126: whatever the order in which a hero does the steps of both stories, each step gives what it has to, once, and
// both NPCs greet it in another way from then on. In some orders it finds things before it has talked to Pell, or reads the
// inscription before it has talked to Tobb. no e2e because it crosses three zones.
func TestShippedStories(t *testing.T) {
	t.Parallel()
	room, hero := storiesRoom(t)
	names := slices.Sorted(stdmaps.Keys(storySteps))
	open := make(map[string]bool)
	for id := range storyEnds {
		open[id+"."+room.greets(hero, id)] = true
	}
	walked := 0
	for _, order := range orders(names) {
		if !walkStories(t, room, hero, order, open) {
			continue
		}
		walked++
		for id := range storyEnds {
			if line := room.greets(hero, id); open[id+"."+line] {
				t.Fatalf("%v: at the end %s begins with the line %s, as while the story was open", order, id, line)
			}
		}
		for name, step := range storySteps {
			if room.gets(hero, step.npc, step.fact); hero.xp != 3*20+2*150 {
				t.Fatalf("%v: after %q once more the hero has %d experience, want 360", order, name, hero.xp)
			}
		}
	}
	// In one of four orders Pell is told after all three things are found, and in half of those Tobb after the name is read
	if want := len(orders(names)) / 4 / 2; walked != want {
		t.Errorf("%d orders end both stories, want %d", walked, want)
	}
}

// AC1.2 of #126: Pell greets a hero by just the things that it has found, whether they have met or not. no e2e because it
// crosses three zones.
func TestShippedStories_PellKnows(t *testing.T) {
	t.Parallel()
	room, hero := storiesRoom(t)
	for _, tt := range []struct {
		found []string
		want  string
	}{
		{[]string{"pell-vale"}, "horse"},
		{[]string{"pell-moor"}, "doll"},
		{[]string{"pell-crypt"}, "whistle"},
		{[]string{"pell-vale", "pell-moor"}, "horse-doll"},
		{[]string{"pell-vale", "pell-crypt"}, "horse-whistle"},
		{[]string{"pell-moor", "pell-crypt"}, "doll-whistle"},
		{[]string{"pell-vale", "pell-moor", "pell-crypt"}, "all"},
	} {
		for _, met := range [][]string{nil, {"pell-met"}} {
			hero.facts = slices.Concat(met, tt.found)
			if got := room.greets(hero, "pell"); got != tt.want {
				t.Errorf("with the facts %q Pell greets with the line %s, want %s", hero.facts, got, tt.want)
			}
		}
	}
	for want, facts := range map[string][]string{"hello": nil, "returned": {"pell-met"}} {
		hero.facts = facts
		if got := room.greets(hero, "pell"); got != want {
			t.Errorf("with the facts %q Pell greets with the line %s, want %s", facts, got, want)
		}
	}
}
