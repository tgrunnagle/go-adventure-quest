package quest

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
)

// An NPC in the cell with the middle (410, 410), to whose first line there are three answers.
const guideNPC = `[{"id": "guide", "name": "Guide", "look": "maren", "cell": {"x": 20, "y": 20}, "starts": [{"line": "hello"}], "lines": [
	{"id": "hello", "text": "Hello.", "choices": [{"text": "On", "to": "more"}, {"text": "Again", "to": "hello"}, {"text": "Bye"}]},
	{"id": "more", "text": "More.", "choices": [{"text": "Back", "to": "hello"}, {"text": "Bye"}]}]}]`

const guideID = "npc-guide"

// placeGuide puts the guide in a room.
func (r *testRoom) placeGuide() {
	r.t.Helper()
	entries, err := parseNPCs([]byte(guideNPC), r.gameMap)
	if err != nil {
		r.t.Fatal(err)
	}
	r.rules.placeNPCs(entries)
}

// guideRoom returns a room of 60 by 40 cells with the guide, a hero 60 px to the right of it, and the enemies of some
// cells far away.
func guideRoom(t *testing.T, rows []string, cells string) (*testRoom, *Actor) {
	t.Helper()
	room, hero := field(t, rows, cells)
	room.placeGuide()
	room.put(hero, 470, 410)
	return room, hero
}

func (r *testRoom) talk(hero *Actor, npcID string) {
	r.act(hero, types.Action{Type: "talk", Target: npcID})
}

func (r *testRoom) choose(hero *Actor, choiceID string) {
	r.act(hero, types.Action{Type: "choose", Target: choiceID})
}

// lineOf returns the text of the line that clients get of the conversation of a hero, or "" without one.
func lineOf(t testing.TB, hero *Actor) string {
	t.Helper()
	return talkOf(t, hero).Text
}

func talkOf(t testing.TB, hero *Actor) talkState {
	t.Helper()
	text, isText := "", false
	if value, exists := hero.GetStateValue(StateTalk); exists {
		text, isText = value.(string)
	}
	if !isText {
		t.Fatalf("%s has no text in %s", hero.GetID(), StateTalk)
	}
	var state talkState
	if text == "" {
		return state
	}
	if err := json.Unmarshal([]byte(text), &state); err != nil {
		t.Fatalf("%s talks in %q: %v", hero.GetID(), text, err)
	}
	return state
}

// shippedRoom returns a room on a shipped map.
func shippedRoom(t *testing.T, options engine.Options, mapType game_maps.MapType) *testRoom {
	t.Helper()
	gameMap, err := maps.Load(mapType)
	if err != nil {
		t.Fatal(err)
	}
	return roomOn(t, options, gameMap)
}

// around returns the places that a hero can walk to from the start of a map and that are within a distance of an NPC, with
// nothing between.
func around(room *testRoom, npc *NPC, distance float64) []place {
	var near []place
	for at := range walkable(room, anywhere) {
		if math.Hypot(at.x-npc.x, at.y-npc.y) <= distance && !room.rules.solids.Blocks(at.x, at.y, npc.x, npc.y) {
			near = append(near, at)
		}
	}
	return near
}

// AC1.1: a hero 60 px from Maren who talks has her first line with its choices, and each choice of each line of every NPC
// leads to the line that it names, or ends the conversation. no e2e because talk.spec.js has the main path.
func TestTalk_Branches(t *testing.T) {
	t.Parallel()
	for mapType, entries := range npcEntries {
		for i, entry := range entries {
			t.Run(entry.ID, func(t *testing.T) {
				t.Parallel()
				room := shippedRoom(t, engine.Options{}, mapType)
				npc, hero := room.rules.npcs[i], room.join("ann")
				if entry.ID == "maren" {
					room.put(hero, npc.x+60, npc.y)
				} else {
					at := around(room, npc, TalkPx)[0]
					room.put(hero, at.x, at.y)
				}
				lines := make(map[string]lineEntry)
				for _, line := range entry.Lines {
					lines[line.ID] = line
				}

				// meet makes some conditions hold, and no other that asks for a fact or the fall of a boss
				meet := func(conditions []condition) {
					hero.facts, room.rules.bossesLeft = nil, nil
					for _, c := range conditions {
						if c.Fact != "" {
							hero.facts = append(hero.facts, c.Fact)
						}
						if c.Fallen != "" {
							room.rules.bossesLeft = append(room.rules.bossesLeft, c.Fallen)
						}
					}
				}
				// shows fails the test unless the hero has a line with the choices of the file whose conditions hold
				shows := func(what string, line lineEntry) {
					t.Helper()
					var want []string
					for _, choice := range line.Choices {
						if room.rules.holdAll(choice.If, hero) {
							want = append(want, choice.Text)
						}
					}
					got := talkOf(t, hero)
					var texts []string
					for _, choice := range got.Choices {
						texts = append(texts, choice.Text)
					}
					if got.NPC != npc.GetID() || got.Text != line.Text || !slices.Equal(texts, want) {
						t.Fatalf("%s: the hero has %+v, want the line %q of %s with %q", what, got, line.ID, npc.GetID(), want)
					}
				}

				for _, start := range entry.Starts {
					meet(start.If)
					room.talk(hero, npc.GetID())
					room.run(tick)
					shows("at the start", lines[start.Line])
				}
				for _, line := range entry.Lines {
					for j, choice := range line.Choices {
						meet(choice.If)
						room.rules.say(hero, npc, line, nil)
						room.run(tick)
						shows("before "+choice.Text, line)
						room.choose(hero, fmt.Sprintf("%s.%s.%d", npc.GetID(), line.ID, j+1))
						room.run(tick)
						if choice.To == nil {
							if state, _ := hero.GetStateValue(StateTalk); state != "" {
								t.Errorf("after %q, which ends the conversation, the hero has %v", choice.Text, state)
							}
							continue
						}
						shows("after "+choice.Text, lines[*choice.To])
					}
				}
			})
		}
	}
}

// AC1.2: a conversation begins only for a living hero within 60 px with nothing between, and ends in the tick in which
// the hero is harmed, dies or is farther than 90 px away. no e2e because it needs exact places.
func TestTalk_BeginsAndEnds(t *testing.T) {
	t.Parallel()
	beside := with(empty(60, 40), 22, 20, 'B')
	for _, tt := range []struct {
		name   string
		rows   []string
		x      float64
		isDead bool
		target string
		want   string
	}{
		{"from 60 px", empty(60, 40), 470, false, guideID, "Hello."},
		{"from 61 px", empty(60, 40), 471, false, guideID, ""},
		{"through a wall", beside, 470, false, guideID, ""},
		{"as a dead hero", empty(60, 40), 470, true, guideID, ""},
		{"to an unknown ID", empty(60, 40), 470, false, "npc-nobody", ""},
		{"to itself", empty(60, 40), 470, false, "ann", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, hero := guideRoom(t, tt.rows, "")
			room.put(hero, tt.x, 410)
			if tt.isDead {
				hero.die()
			}
			room.talk(hero, tt.target)
			room.run(tick)
			if got := lineOf(t, hero); got != tt.want {
				t.Errorf("the hero has the line %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("through a closed gate", func(t *testing.T) {
		t.Parallel()
		for _, isOpen := range []bool{false, true} {
			room := gateRoom(t, engine.Options{}, gateRows(), gapGate)
			entries, err := parseNPCs([]byte(strings.Replace(guideNPC, `{"x": 20, "y": 20}`, `{"x": 18, "y": 10}`, 1)), room.gameMap)
			if err != nil {
				t.Fatal(err)
			}
			room.rules.placeNPCs(entries)
			if isOpen {
				room.openAll()
			}
			hero := room.join("ann")
			// Not at the lever, which is at (450, 210)
			hero.x, hero.y = 424, 188
			room.talk(hero, guideID)
			room.rules.converse(hero)
			if got := hero.talk != nil; got != isOpen {
				t.Errorf("with the gate open: %v, the conversation begins: %v", isOpen, got)
			}
		}
	})

	for name, tt := range map[string]struct {
		change func(room *testRoom, hero *Actor)
		want   string
	}{
		"nothing happens": {func(*testRoom, *Actor) {}, "Hello."},
		"90 px away":      {func(room *testRoom, hero *Actor) { room.put(hero, 500, 410) }, "Hello."},
		"91 px away":      {func(room *testRoom, hero *Actor) { room.put(hero, 501, 410) }, ""},
		"harmed": {func(room *testRoom, hero *Actor) {
			room.rules.harm(room.enemy(0), hero, 1, 500, 410)
		}, ""},
		"dead":          {func(_ *testRoom, hero *Actor) { hero.die() }, ""},
		"the end":       {func(room *testRoom, hero *Actor) { room.talk(hero, "") }, ""},
		"reset":         {func(room *testRoom, _ *Actor) { room.rules.Reset() }, ""},
		"begun anew":    {func(room *testRoom, hero *Actor) { room.talk(hero, guideID) }, "Hello."},
		"an unknown ID": {func(room *testRoom, hero *Actor) { room.talk(hero, "npc-nobody") }, "Hello."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room, hero := guideRoom(t, empty(60, 40), "E")
			room.talk(hero, guideID)
			if room.run(tick); lineOf(t, hero) != "Hello." {
				t.Fatal("the conversation does not begin")
			}
			tt.change(room, hero)
			room.run(tick)
			if got := lineOf(t, hero); got != tt.want {
				t.Errorf("after one tick the hero has the line %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("in another zone", func(t *testing.T) {
		t.Parallel()
		// The guide is 40 px from the east passage, so the hero still talks as it goes through
		room := passageRoom(t)
		entries, err := parseNPCs([]byte(strings.Replace(guideNPC, `{"x": 20, "y": 20}`, `{"x": 23, "y": 10}`, 1)), room.gameMap)
		if err != nil {
			t.Fatal(err)
		}
		room.rules.placeNPCs(entries)
		hero := room.join("ann")
		room.put(hero, 470, 250)
		room.talk(hero, guideID)
		room.run(tick)
		room.put(hero, 510, 210)
		gone := room.departures()
		if len(gone) != 1 || lineOf(t, hero) != "Hello." {
			t.Fatalf("the departures are %+v with the line %q, want the hero to leave as it talks", gone, lineOf(t, hero))
		}
		room.leave("ann")

		next := passageRoom(t)
		next.saved = room.saved
		came := next.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Passage: "west", Luggage: gone[0].Luggage}})
		for _, when := range []string{"as it arrives", "a tick later"} {
			if got := lineOf(t, came); got != "" {
				t.Errorf("%s the hero still has the line %q", when, got)
			}
			next.run(tick)
		}
	})
}

// AC1.3: a choice counts only for the line that it belongs to, and only heroes talk. no e2e because the page sends no
// such choice.
func TestTalk_Refused(t *testing.T) {
	t.Parallel()
	room, hero := guideRoom(t, empty(60, 40), "E")
	on, bye := guideID+".hello.1", guideID+".more.2"

	room.choose(hero, on)
	room.run(tick)
	if got := lineOf(t, hero); got != "" {
		t.Errorf("a choice without a conversation begins one with the line %q", got)
	}

	room.talk(hero, guideID)
	room.run(tick)
	before, _ := hero.GetStateValue(StateTalk)
	for _, id := range []string{bye, "", guideID, guideID + ".hello.4", guideID + ".hello.0"} {
		room.choose(hero, id)
		room.run(tick)
		if state, _ := hero.GetStateValue(StateTalk); state != before {
			t.Errorf("the choice %q leads from the first line to %v", id, state)
		}
	}

	// The second press of a key that answered the line comes too late to answer the next one
	room.choose(hero, on)
	room.choose(hero, on)
	room.run(tick)
	if got := lineOf(t, hero); got != "More." {
		t.Errorf("after a choice that was sent twice the hero has the line %q, want the next one", got)
	}

	enemy := room.enemy(0)
	for _, action := range []types.Action{{Type: "talk", Target: guideID}, {Type: "talk"}, {Type: "choose", Target: on}} {
		if event, err := room.rules.ParseAction(enemy.GetID(), action); err == nil {
			t.Errorf("an enemy may %s: %v", action.Type, event)
		}
	}
}

// AC1.5: whatever an actor does, it does the same with an NPC in its way as without one, and a room for training has
// none. no e2e because it needs exact places.
func TestNPC_IsNoActor(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		cell string
		// begin puts the actors on two sides of the NPC at (410, 410), so that one comes to the other through it
		begin func(room *testRoom, hero *Actor)
		// passes is whether that has happened
		passes func(room *testRoom, hero *Actor) bool
	}{
		"hero": {"", func(room *testRoom, hero *Actor) {
			room.put(hero, 340, 410)
			room.key(hero, "D", true)
		}, func(_ *testRoom, hero *Actor) bool { return hero.x > 450 }},
		"enemy": {string(Skeleton.Cell), func(room *testRoom, hero *Actor) {
			room.settle(room.enemy(0), 500, 410)
			room.put(hero, 340, 410)
		}, func(room *testRoom, _ *Actor) bool { return room.enemy(0).x < 400 }},
		"bolt": {string(Archer.Cell), func(room *testRoom, hero *Actor) {
			archer := room.enemy(0)
			room.settle(archer, 560, 410)
			room.put(hero, 340, 410)
		}, func(_ *testRoom, hero *Actor) bool { return hero.health < Hero.MaxHealth }},
		"charge": {string(Brute.Cell), func(room *testRoom, hero *Actor) {
			brute := room.enemy(0)
			room.settle(brute, 480, 410)
			room.put(hero, 340, 410)
			brute.dir = math.Pi
			brute.pressAttack()
		}, func(room *testRoom, hero *Actor) bool {
			return hero.health < Hero.MaxHealth && room.enemy(0).x < 410
		}},
		"sweep": {string(Skeleton.Cell), func(room *testRoom, hero *Actor) {
			enemy := room.enemy(0)
			enemy.kind.SpeedPxPerSec = 0
			room.settle(enemy, 436, 410)
			room.put(hero, 384, 410)
			room.act(hero, types.Action{Type: "click", X: enemy.x, Y: enemy.y, IsDown: true})
		}, func(room *testRoom, _ *Actor) bool {
			return room.enemy(0).health < room.enemy(0).kind.MaxHealth
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// play returns where everybody is, and how well, after each tick
			play := func(hasNPC bool) (course []string, passed bool) {
				room, hero := field(t, empty(60, 40), tt.cell)
				if hasNPC {
					room.placeGuide()
				}
				tt.begin(room, hero)
				for range 2 * time.Second / tick {
					room.run(tick)
					moment := ""
					for _, a := range room.rules.actors {
						moment += fmt.Sprintf("%s %v %v %v %d %s; ", a.GetID(), a.x, a.y, a.dir, a.health, a.swing())
					}
					course = append(course, moment+fmt.Sprint(len(room.bolts())))
					passed = passed || tt.passes(room, hero)
				}
				return course, passed
			}
			with, passed := play(true)
			without, _ := play(false)
			if !passed {
				t.Error("nothing comes past the NPC")
			}
			if i := slices.IndexFunc(with, func(moment string) bool { return !slices.Contains(without, moment) }); i >= 0 || !slices.Equal(with, without) {
				t.Errorf("the game goes on in another way with an NPC, first in tick %d", i)
			}
		})
	}

	// A stepped room is one for training
	for _, mapType := range []game_maps.MapType{MapVale, MapMoor} {
		for _, isTraining := range []bool{false, true} {
			found := 0
			for _, object := range shippedRoom(t, engine.Options{Training: isTraining}, mapType).objects {
				if object.GetObjectType() == ObjectTypeNPC {
					found++
				}
			}
			if want := len(npcEntries[mapType]); (isTraining && found != 0) || (!isTraining && found != want) {
				t.Errorf("%s with training: %v has %d NPCs, want all %d and none for training", mapType, isTraining, found, want)
			}
		}
	}
}

// AC1.6: a file with a fault is refused with the map and the NPC. no e2e because the files are part of the build.
func TestParseNPCs(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 5, 5, '@'), 7, 8, 'B')...)
	if _, err := parseNPCs([]byte(guideNPC), room.gameMap); err != nil {
		t.Fatalf("a good file is refused: %v", err)
	}
	// As long as they may be, in characters that are longer than a byte
	longest := strings.NewReplacer(`"Hello."`, `"`+strings.Repeat("é", 240)+`"`, `"On"`, `"`+strings.Repeat("é", 80)+`"`).Replace(guideNPC)
	if _, err := parseNPCs([]byte(longest), room.gameMap); err != nil {
		t.Errorf("a file with the longest texts is refused: %v", err)
	}

	choices := func(n int, text string) string {
		return strings.Repeat(`{"text": "`+text+`"}, `, n-1) + `{"text": "` + text + `"}`
	}
	for name, tt := range map[string]struct{ old, new, want string }{
		"a start that does not exist":  {`"starts": [{"line": "hello"}]`, `"starts": [{"line": "hello", "if": [{"fallen": "warden"}]}, {"line": "nowhere"}]`, `no line "nowhere"`},
		"no start":                     {`"starts": [{"line": "hello"}]`, `"starts": []`, "starts"},
		"a to that does not exist":     {`"to": "more"`, `"to": "nowhere"`, `no line "nowhere"`},
		"an empty to":                  {`"to": "more"`, `"to": ""`, `no line ""`},
		"a line nothing leads to":      {`"to": "more"`, `"to": "hello"`, `line "more": nothing leads to it`},
		"a line too long":              {`"Hello."`, `"` + strings.Repeat("x", 241) + `"`, "241 characters"},
		"an empty line":                {`"Hello."`, `" "`, "the text is empty"},
		"a choice too long":            {`"On"`, `"` + strings.Repeat("x", 81) + `"`, "81 characters"},
		"an empty choice":              {`"On"`, `""`, "choice 1 is empty"},
		"five choices":                 {`{"text": "Back", "to": "hello"}, {"text": "Bye"}`, choices(5, "No"), "5 choices"},
		"too many bytes":               {`{"text": "Back", "to": "hello"}, {"text": "Bye"}`, choices(4, strings.Repeat("語", 80)), "bytes"},
		"two lines with one ID":        {`{"id": "more"`, `{"id": "hello"`, `line "hello"`},
		"a line without an ID":         {`{"id": "more"`, `{"id": ""`, `line ""`},
		"a cell in a block":            {`{"x": 20, "y": 20}`, `{"x": 7, "y": 8}`, "in a block"},
		"a cell that is not on a map":  {`{"x": 20, "y": 20}`, `{"x": 40, "y": 8}`, "not on the map"},
		"a cell left of the map":       {`{"x": 20, "y": 20}`, `{"x": -1, "y": 8}`, "not on the map"},
		"no name":                      {`"name": "Guide"`, `"name": ""`, "name"},
		"no look":                      {`"look": "maren"`, `"look": ""`, "look"},
		"two NPCs with one ID":         {`[{"id": "guide"`, strings.TrimSuffix(guideNPC, "]") + `, {"id": "guide"`, "two with this ID"},
		"a key that a file never has":  {`"look": "maren"`, `"look": "maren", "mood": "sad"`, `"mood"`},
		"something that is not a list": {guideNPC, `{}`, "cannot unmarshal"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if strings.Count(guideNPC, tt.old) != 1 {
				t.Fatalf("the good file has %q %d times", tt.old, strings.Count(guideNPC, tt.old))
			}
			_, err := parseNPCs([]byte(strings.Replace(guideNPC, tt.old, tt.new, 1)), room.gameMap)
			if err == nil {
				t.Fatal("the file is accepted")
			}
			wants := []string{"map test", tt.want}
			if tt.want != `"mood"` && tt.want != "cannot unmarshal" { // No entry has been read by then
				wants = append(wants, `NPC "guide"`)
			}
			for _, want := range wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the error is %q, want it to have %q", err, want)
				}
			}
		})
	}

	if _, err := readNPCs(fstest.MapFS{"npcs/nowhere.json": {Data: []byte("[]")}}, maps); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("for the file of a map that does not exist the error is %v", err)
	}
}

// AC1.6: every NPC of the game stands where a hero can walk up to it, unseen by any enemy at home, and has enough to
// say. no e2e because it checks every place.
func TestShippedNPCs(t *testing.T) {
	t.Parallel()
	shipped, err := readNPCs(npcFiles, maps)
	if err != nil {
		t.Fatal(err)
	}
	names, objectIDs := make(map[game_maps.MapType][]string), make(map[string]bool)
	for mapType, entries := range shipped {
		room := shippedRoom(t, engine.Options{}, mapType)
		for i, entry := range entries {
			npc := room.rules.npcs[i]
			names[mapType] = append(names[mapType], entry.Name)
			if objectIDs[npc.GetID()] {
				t.Errorf("there are two NPCs %s in the world", npc.GetID())
			}
			objectIDs[npc.GetID()] = true
			for key, want := range map[string]any{
				constants.StateID: npc.GetID(), constants.StateX: npc.x, constants.StateY: npc.y, constants.StateName: entry.Name, StateLook: entry.Look,
			} {
				if got, _ := npc.GetStateValue(key); got != want {
					t.Errorf("%s has %s = %v, want %v", entry.Name, key, got, want)
				}
			}
			if len(around(room, npc, TalkPx)) == 0 {
				t.Errorf("no hero can walk to within %v px of %s", TalkPx, entry.Name)
			}
			// A hero may go as far as this while it talks
			for _, at := range around(room, npc, TalkEndPx) {
				for _, a := range room.rules.actors {
					if room.sees(a, at) {
						t.Errorf("%s sees a hero at (%v, %v) who talks to %s", a.GetID(), at.x, at.y, entry.Name)
					}
				}
			}
			if entry.Look == "cart" {
				continue // Nobody who talks
			}
			start := slices.IndexFunc(entry.Lines, func(line lineEntry) bool { return line.ID == entry.Starts[0].Line })
			if len(entry.Lines) < 6 || len(entry.Lines[start].Choices) < 2 {
				t.Errorf("%s has %d lines and %d choices at the start, want at least 6 and 2", entry.Name, len(entry.Lines), len(entry.Lines[start].Choices))
			}
		}
	}
	if want := (map[game_maps.MapType][]string{
		MapVale:  {"Maren", "Tobb", "Ilse", "Pell", "Dace"},
		MapMoor:  {"The Hanged Man", "The Peddler with No Cart", "A Broken Cart"},
		MapCrypt: {"Sir Aldous"},
	}); !reflect.DeepEqual(names, want) {
		t.Errorf("the game has the NPCs %v, want %v", names, want)
	}
}
