package quest

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// The limits of a line of a conversation: the characters of its text, its choices, the characters of each, and the bytes
// of all that in the state of a hero.
const (
	maxLineLength   = 240
	maxChoices      = 4
	maxChoiceLength = 80
	maxTalkBytes    = 1024
)

// NPC is somebody on a map who talks. It is no Actor, so nothing harms, targets, pushes or stops at it.
type NPC struct {
	*game_objects.BaseGameObject
	x, y float64
	// start is the line with which a conversation begins
	start *talkLine
}

// talkLine is a line of an NPC with the choices that lead on from it.
type talkLine struct {
	// state is what clients get of the line (see talkState)
	state   string
	choices []talkChoice
}

// talkChoice is an answer of a hero. to is nil if it ends the conversation.
type talkChoice struct {
	id string
	to *talkLine
}

// talkState is a line as clients get it. It goes out as a text with JSON, since states are compared.
type talkState struct {
	// NPC is the ID of the object
	NPC     string        `json:"npc"`
	Text    string        `json:"text"`
	Choices []choiceState `json:"choices"`
}

type choiceState struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// GetBoundingShape returns the place of the NPC. It is not solid.
func (n *NPC) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(n.x, n.y), 0)
}

// npcEntry is an NPC in the file of its map.
type npcEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Look names the picture that the client draws
	Look string `json:"look"`
	Cell struct {
		X int `json:"x"`
		Y int `json:"y"`
	} `json:"cell"`
	// Starts are the lines with which a conversation can begin. The first one does
	Starts []string    `json:"starts"`
	Lines  []lineEntry `json:"lines"`
}

type lineEntry struct {
	ID      string        `json:"id"`
	Text    string        `json:"text"`
	Choices []choiceEntry `json:"choices"`
}

type choiceEntry struct {
	Text string `json:"text"`
	// To is the line that it leads to. Without one it ends the conversation
	To *string `json:"to"`
}

//go:embed npcs
var npcFiles embed.FS

// npcEntries are the NPCs of each map that has a file of them.
var npcEntries = mustReadNPCs(npcFiles, maps)

func mustReadNPCs(files fs.FS, catalog *game_maps.Catalog) map[game_maps.MapType][]npcEntry {
	entries, err := readNPCs(files, catalog)
	if err != nil {
		panic(err) // The files are part of the build, and TestShippedNPCs reads them
	}
	return entries
}

// readNPCs reads the files in the directory npcs, each of which has the name of its map.
func readNPCs(files fs.FS, catalog *game_maps.Catalog) (map[game_maps.MapType][]npcEntry, error) {
	found, err := fs.Glob(files, "npcs/*.json")
	if err != nil {
		return nil, fmt.Errorf("list the files of the NPCs: %w", err)
	}
	all := make(map[game_maps.MapType][]npcEntry)
	for _, name := range found {
		file, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("read the NPCs: %w", err)
		}
		mapType := game_maps.MapType(strings.TrimSuffix(strings.TrimPrefix(name, "npcs/"), ".json"))
		gameMap, err := catalog.Load(mapType)
		if err != nil {
			return nil, fmt.Errorf("the NPCs of map %s: %w", mapType, err)
		}
		if all[mapType], err = parseNPCs(file, gameMap); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// parseNPCs reads the file with the NPCs of a map. An error names the map and the NPC it is about.
func parseNPCs(file []byte, gameMap game_maps.Map) ([]npcEntry, error) {
	var entries []npcEntry
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		return nil, fmt.Errorf("read the NPCs of map %s: %w", gameMap.GetType(), err)
	}
	ids := make(map[string]bool)
	for _, entry := range entries {
		err := entry.check(gameMap)
		if ids[entry.ID] {
			err = errors.New("there are two with this ID")
		}
		if err != nil {
			return nil, fmt.Errorf("map %s, NPC %q: %w", gameMap.GetType(), entry.ID, err)
		}
		ids[entry.ID] = true
	}
	return entries, nil
}

// check returns an error if the NPC could not stand on a map, or a conversation with it would go wrong.
func (e npcEntry) check(gameMap game_maps.Map) error {
	if e.ID == "" || e.Name == "" || e.Look == "" {
		return errors.New("id, name and look must be given")
	}
	sizeX, sizeY := gameMap.GetSize()
	if x, y := e.place(); x < 0 || y < 0 || x >= float64(sizeX) || y >= float64(sizeY) {
		return fmt.Errorf("the cell %d, %d is not on the map", e.Cell.X, e.Cell.Y)
	}
	if slices.ContainsFunc(gameMap.GetMarks('B'), func(block game_maps.Mark) bool {
		return block.Column == e.Cell.X && block.Row == e.Cell.Y
	}) {
		return fmt.Errorf("the cell %d, %d is in a block", e.Cell.X, e.Cell.Y)
	}

	lines := make(map[string]lineEntry)
	for _, line := range e.Lines {
		if _, exists := lines[line.ID]; exists || line.ID == "" {
			return fmt.Errorf("line %q: each line must have an ID of its own", line.ID)
		}
		if err := line.check(); err != nil {
			return fmt.Errorf("line %q: %w", line.ID, err)
		}
		if size := len(e.talkState(gameMap, line)); size > maxTalkBytes {
			return fmt.Errorf("line %q: with its choices it has %d bytes, and %d is the most", line.ID, size, maxTalkBytes)
		}
		lines[line.ID] = line
	}
	return e.checkWays(lines)
}

// checkWays returns an error if a start or a choice leads to a line that there is not, or nothing leads to one.
func (e npcEntry) checkWays(lines map[string]lineEntry) error {
	if len(e.Starts) == 0 {
		return errors.New("starts must have a line")
	}
	isReached := make(map[string]bool)
	for next := slices.Clone(e.Starts); len(next) > 0; next = next[1:] {
		line, exists := lines[next[0]]
		if !exists {
			return fmt.Errorf("there is no line %q, to which a start or a choice leads", next[0])
		}
		if isReached[line.ID] {
			continue
		}
		isReached[line.ID] = true
		for _, choice := range line.Choices {
			if choice.To != nil {
				next = append(next, *choice.To)
			}
		}
	}
	for _, line := range e.Lines {
		if !isReached[line.ID] {
			return fmt.Errorf("line %q: nothing leads to it", line.ID)
		}
	}
	return nil
}

func (l lineEntry) check() error {
	if err := checkText("text", l.Text, maxLineLength); err != nil {
		return err
	}
	if len(l.Choices) > maxChoices {
		return fmt.Errorf("it has %d choices, and %d is the most", len(l.Choices), maxChoices)
	}
	for i, choice := range l.Choices {
		if err := checkText(fmt.Sprintf("choice %d", i+1), choice.Text, maxChoiceLength); err != nil {
			return err
		}
	}
	return nil
}

func checkText(what, text string, most int) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("the %s is empty", what)
	}
	if length := utf8.RuneCountInString(text); length > most {
		return fmt.Errorf("the %s has %d characters, and %d is the most", what, length, most)
	}
	return nil
}

// place returns the middle of the cell of the NPC.
func (e npcEntry) place() (x, y float64) {
	return (float64(e.Cell.X) + 0.5) * constants.BlockSizeUnitPixels, (float64(e.Cell.Y) + 0.5) * constants.BlockSizeUnitPixels
}

// objectID returns the ID of the NPC in a room with a map. No two maps of a world give the same.
func (e npcEntry) objectID(gameMap game_maps.Map) string {
	return "npc-" + gameMap.GetIDPrefix() + e.ID
}

// choiceID returns the ID of a choice, which names the NPC and the line that it belongs to.
func (e npcEntry) choiceID(gameMap game_maps.Map, line lineEntry, i int) string {
	return fmt.Sprintf("%s.%s.%d", e.objectID(gameMap), line.ID, i+1)
}

// talkState returns what clients get of a line.
func (e npcEntry) talkState(gameMap game_maps.Map, line lineEntry) string {
	state := talkState{NPC: e.objectID(gameMap), Text: line.Text, Choices: []choiceState{}}
	for i, choice := range line.Choices {
		state.Choices = append(state.Choices, choiceState{ID: e.choiceID(gameMap, line, i), Text: choice.Text})
	}
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(state); err != nil {
		panic(err) // It has nothing but texts, which can all be encoded
	}
	return strings.TrimSpace(text.String())
}

// newNPC returns the NPC of an entry that check has accepted.
func newNPC(entry npcEntry, gameMap game_maps.Map) *NPC {
	id := entry.objectID(gameMap)
	n := &NPC{BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeNPC)}
	n.x, n.y = entry.place()
	n.SetStates(map[string]interface{}{
		constants.StateID: id, constants.StateX: n.x, constants.StateY: n.y, constants.StateName: entry.Name, StateLook: entry.Look,
	})
	lines := make(map[string]*talkLine)
	for _, line := range entry.Lines {
		lines[line.ID] = &talkLine{state: entry.talkState(gameMap, line)}
	}
	for _, line := range entry.Lines {
		for i, choice := range line.Choices {
			answer := talkChoice{id: entry.choiceID(gameMap, line, i)}
			if choice.To != nil {
				answer.to = lines[*choice.To]
			}
			lines[line.ID].choices = append(lines[line.ID].choices, answer)
		}
	}
	n.start = lines[entry.Starts[0]]
	return n
}

// placeNPCs puts NPCs of the map in the room. A training room, which every stepped room is, has none.
func (r *rules) placeNPCs(entries []npcEntry) {
	if r.isTraining {
		return
	}
	for _, entry := range entries {
		npc := newNPC(entry, r.room.Map())
		r.npcs = append(r.npcs, npc)
		r.room.AddObject(npc)
	}
}

// conversation is what a hero is in that talks to an NPC.
type conversation struct {
	with *NPC
	line *talkLine
}

// noteTalk notes with whom a hero wants to talk, which begins with the next tick, or for nobody ends its conversation.
func (a *Actor) noteTalk(npcID string) {
	a.talksTo = npcID
	if npcID == "" {
		a.talk = nil
	}
}

// answer goes on with the conversation by the choice with an ID. That of another line, such as that of a press that comes
// late, changes nothing.
func (a *Actor) answer(id string) {
	if a.talk == nil {
		return
	}
	i := slices.IndexFunc(a.talk.line.choices, func(choice talkChoice) bool { return choice.id == id })
	if i < 0 {
		return
	}
	if to := a.talk.line.choices[i].to; to != nil {
		a.talk.line = to
	} else {
		a.talk = nil
	}
}

// endTalk ends the conversation of a hero, and one that is about to begin.
func (a *Actor) endTalk() {
	a.talk, a.talksTo = nil, ""
}

// talkText returns what clients get of the conversation of a hero (see talkState), or "" without one.
func (a *Actor) talkText() string {
	if a.talk == nil {
		return ""
	}
	return a.talk.line.state
}

// converse begins the conversation that a hero asked for, if it is near enough to the NPC with nothing between them, and
// ends the one of a hero that has gone away.
func (r *rules) converse(hero *Actor) {
	wanted := hero.talksTo
	hero.talksTo = ""
	if i := slices.IndexFunc(r.npcs, func(n *NPC) bool { return n.GetID() == wanted }); i >= 0 {
		npc := r.npcs[i]
		if hero.distanceTo(npc.x, npc.y) <= TalkPx && !r.solids.Blocks(hero.x, hero.y, npc.x, npc.y) {
			hero.talk = &conversation{with: npc, line: npc.start}
		}
	}
	if hero.talk != nil && hero.distanceTo(hero.talk.with.x, hero.talk.with.y) > TalkEndPx {
		hero.talk = nil
	}
}
