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
	x, y  float64
	entry npcEntry
}

// talkState is a line as clients get it. It goes out as a text with JSON, since states are compared.
type talkState struct {
	// NPC is the ID of the object
	NPC     string        `json:"npc"`
	Text    string        `json:"text"`
	Choices []choiceState `json:"choices"`
	// Got is what the choice that led to the line gave the hero, or nil for nothing
	Got *gotState `json:"got,omitempty"`
}

type choiceState struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// gotState is what a hero got: the experience by which it has grown, and the ID of a weapon.
type gotState struct {
	XP     int    `json:"xp,omitempty"`
	Weapon string `json:"weapon,omitempty"`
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
	// Starts are the lines with which a conversation can begin. The first one whose conditions hold does
	Starts []startEntry `json:"starts"`
	Lines  []lineEntry  `json:"lines"`
}

type startEntry struct {
	Line string      `json:"line"`
	If   []condition `json:"if"`
}

// condition is what has to be so for a start or a choice. Just one of its fields is set.
type condition struct {
	// Fact is one that the hero has, and NotFact one that it does not have
	Fact    string `json:"fact"`
	NotFact string `json:"notFact"`
	// Fallen is a boss that has died in the life of the world, and NotFallen one that has not
	Fallen    string `json:"fallen"`
	NotFallen string `json:"notFallen"`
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
	// If are the conditions under which it is offered
	If []condition `json:"if"`
	// Note is the fact that the hero has from then on, if any
	Note string `json:"note"`
	// Reward is what a hero gets who does not have that fact yet
	Reward *rewardEntry `json:"reward"`
}

type rewardEntry struct {
	// XP is nil if it gives no experience
	XP *int `json:"xp"`
	// Weapon is the ID of a weapon that can be an item, or empty
	Weapon string `json:"weapon"`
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
	return all, checkFacts(all)
}

// checkFacts returns an error if a condition is about a fact that no choice of any map notes.
func checkFacts(all map[game_maps.MapType][]npcEntry) error {
	isNoted := make(map[string]bool)
	for _, entries := range all {
		for _, entry := range entries {
			for _, line := range entry.Lines {
				for _, choice := range line.Choices {
					isNoted[choice.Note] = true
				}
			}
		}
	}
	for mapType, entries := range all {
		for _, entry := range entries {
			for _, c := range entry.conditions() {
				if fact := c.Fact + c.NotFact; fact != "" && !isNoted[fact] {
					return fmt.Errorf("map %s, NPC %q: a condition is about the fact %q, which no choice notes", mapType, entry.ID, fact)
				}
			}
		}
	}
	return nil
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
		for _, got := range e.gotAt(line) {
			if size := len(e.talkState(gameMap, line, line.allChoices(), got)); size > maxTalkBytes {
				return fmt.Errorf("line %q: with its choices it has %d bytes, and %d is the most", line.ID, size, maxTalkBytes)
			}
		}
		lines[line.ID] = line
	}
	for _, c := range e.conditions() {
		if err := c.check(); err != nil {
			return err
		}
	}
	return e.checkWays(lines)
}

// conditions returns those of all starts and choices of the NPC.
func (e npcEntry) conditions() []condition {
	var all []condition
	for _, start := range e.Starts {
		all = append(all, start.If...)
	}
	for _, line := range e.Lines {
		for _, choice := range line.Choices {
			all = append(all, choice.If...)
		}
	}
	return all
}

// gotAt returns what a hero can have got as it comes to a line: nothing, or the reward of a choice that leads there.
func (e npcEntry) gotAt(line lineEntry) []*gotState {
	all := []*gotState{nil}
	for _, from := range e.Lines {
		for _, choice := range from.Choices {
			if choice.Reward != nil && choice.To != nil && *choice.To == line.ID {
				got := &gotState{Weapon: choice.Reward.Weapon}
				if choice.Reward.XP != nil {
					got.XP = *choice.Reward.XP
				}
				all = append(all, got)
			}
		}
	}
	return all
}

func (c condition) check() error {
	given := slices.DeleteFunc([]string{c.Fact, c.NotFact, c.Fallen, c.NotFallen}, func(id string) bool { return id == "" })
	if len(given) != 1 {
		return errors.New("a condition must have one of fact, notFact, fallen and notFallen")
	}
	if boss := c.Fallen + c.NotFallen; boss != "" && !slices.ContainsFunc(enemyKinds, func(kind Kind) bool { return kind.ID == boss && kind.Boss != nil }) {
		return fmt.Errorf("a condition is about the boss %q, which there is not", boss)
	}
	return nil
}

// checkReward returns an error if a hero could not get the reward, could get it more than once, or would not be told of it.
func (c choiceEntry) checkReward() error {
	reward := c.Reward
	switch {
	case reward == nil:
		return nil
	case c.Note == "":
		return errors.New("a reward needs a note, so that each hero gets it once")
	case c.To == nil:
		return errors.New("a reward needs a to, as the next line says what the hero got")
	case reward.XP == nil && reward.Weapon == "":
		return errors.New("a reward must have xp or weapon")
	case reward.XP != nil && *reward.XP < 1:
		return fmt.Errorf("a reward of %d experience, and 1 is the least", *reward.XP)
	case reward.Weapon != "" && savedKind(reward.Weapon) == nil:
		return fmt.Errorf("a reward is the weapon %q, which is no item", reward.Weapon)
	}
	return nil
}

// checkWays returns an error if a start or a choice leads to a line that there is not, or nothing leads to one.
func (e npcEntry) checkWays(lines map[string]lineEntry) error {
	if len(e.Starts) == 0 {
		return errors.New("starts must have a line")
	}
	if len(e.Starts[len(e.Starts)-1].If) > 0 {
		return errors.New("the last of starts must have no condition")
	}
	isReached := make(map[string]bool)
	var next []string
	for _, start := range e.Starts {
		next = append(next, start.Line)
	}
	for ; len(next) > 0; next = next[1:] {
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
		if err := choice.checkReward(); err != nil {
			return fmt.Errorf("choice %d: %w", i+1, err)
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

// allChoices returns the places of all choices of the line.
func (l lineEntry) allChoices() []int {
	all := make([]int, len(l.Choices))
	for i := range all {
		all[i] = i
	}
	return all
}

// talkState returns what clients get of a line with the choices at some places, for a hero that got something on the way.
func (e npcEntry) talkState(gameMap game_maps.Map, line lineEntry, offered []int, got *gotState) string {
	state := talkState{NPC: e.objectID(gameMap), Text: line.Text, Choices: []choiceState{}, Got: got}
	for _, i := range offered {
		state.Choices = append(state.Choices, choiceState{ID: e.choiceID(gameMap, line, i), Text: line.Choices[i].Text})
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
	n := &NPC{BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeNPC), entry: entry}
	n.x, n.y = entry.place()
	n.SetStates(map[string]interface{}{
		constants.StateID: id, constants.StateX: n.x, constants.StateY: n.y, constants.StateName: entry.Name, StateLook: entry.Look,
	})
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
	line lineEntry
	// offered are the places of the choices whose conditions held as the line was shown, and ids their IDs
	offered []int
	ids     []string
	// state is what clients get of it (see talkState)
	state string
}

// line returns the line with an ID, which check has found.
func (e npcEntry) line(id string) lineEntry {
	return e.Lines[slices.IndexFunc(e.Lines, func(line lineEntry) bool { return line.ID == id })]
}

// holdAll reports whether all of some conditions hold for a hero now.
func (r *rules) holdAll(conditions []condition, hero *Actor) bool {
	return !slices.ContainsFunc(conditions, func(c condition) bool {
		switch {
		case c.Fact != "":
			return !slices.Contains(hero.facts, c.Fact)
		case c.NotFact != "":
			return slices.Contains(hero.facts, c.NotFact)
		case c.Fallen != "":
			return !r.hasFallen(c.Fallen)
		default:
			return r.hasFallen(c.NotFallen)
		}
	})
}

// say shows a hero a line of an NPC with the choices that are offered now, and what it got on the way there, if anything.
func (r *rules) say(hero *Actor, npc *NPC, line lineEntry, got *gotState) {
	said := &conversation{with: npc, line: line}
	for i, choice := range line.Choices {
		if r.holdAll(choice.If, hero) {
			said.offered = append(said.offered, i)
			said.ids = append(said.ids, npc.entry.choiceID(r.room.Map(), line, i))
		}
	}
	said.state = npc.entry.talkState(r.room.Map(), line, said.offered, got)
	hero.talk = said
}

// noteTalk notes with whom a hero wants to talk, or for nobody that it leaves its conversation. Both wait for the next
// tick, after what it has answered before.
func (a *Actor) noteTalk(npcID string) {
	a.talksTo = npcID
	a.leavesTalk = a.leavesTalk || npcID == ""
}

// answer notes the choice with an ID for the next tick, if the hero was offered it. That of another line, such as that of
// a press that comes late, changes nothing, and nor does a second one before the tick.
func (a *Actor) answer(id string) {
	if a.talk != nil && a.answered == "" && !a.leavesTalk && slices.Contains(a.talk.ids, id) {
		a.answered = id
	}
}

// goOn goes on with the conversation of a hero by the choice that it has made, if any, with all that this gives it. If its
// conditions do not hold any more, the hero gets the line anew instead.
func (r *rules) goOn(hero *Actor) {
	answered := hero.answered
	hero.answered = ""
	if hero.talk == nil || answered == "" {
		return
	}
	npc, line := hero.talk.with, hero.talk.line
	choice := line.Choices[hero.talk.offered[slices.Index(hero.talk.ids, answered)]]
	if !r.holdAll(choice.If, hero) {
		r.say(hero, npc, line, nil)
		return
	}
	got := r.note(hero, choice)
	if choice.To == nil {
		hero.talk = nil
		return
	}
	r.say(hero, npc, npc.entry.line(*choice.To), got)
}

// note gives a hero the fact of a choice, and its reward if the fact is new. It returns what the hero got, or nil for nothing.
// All of it is in the next document of the hero, or nothing.
func (r *rules) note(hero *Actor, choice choiceEntry) *gotState {
	if choice.Note == "" || slices.Contains(hero.facts, choice.Note) {
		return nil
	}
	hero.facts = append(hero.facts, choice.Note)
	hero.hasChanged = true
	if choice.Reward == nil {
		return nil
	}
	got := gotState{Weapon: choice.Reward.Weapon}
	if choice.Reward.XP != nil {
		before := hero.xp
		hero.gain(*choice.Reward.XP)
		got.XP = hero.xp - before
	}
	if got.Weapon != "" {
		// Nobody else has the ID of the player, and it gets the fact once
		item := newItem(fmt.Sprintf("item-%s-%s", choice.Note, hero.GetID()), savedKind(got.Weapon), hero.x, hero.y)
		item.giveTo(hero)
		r.items = append(r.items, item)
		r.room.AddObject(item)
	}
	if got == (gotState{}) {
		return nil
	}
	return &got
}

// endTalk ends the conversation of a hero, and one that is about to begin.
func (a *Actor) endTalk() {
	a.talk, a.talksTo, a.answered, a.leavesTalk = nil, "", "", false
}

// talkText returns what clients get of the conversation of a hero (see talkState), or "" without one.
func (a *Actor) talkText() string {
	if a.talk == nil {
		return ""
	}
	return a.talk.state
}

// converse goes on with the conversation of a hero by what its player has done since the last tick. It begins the one that
// the hero asked for, if it is near enough to the NPC with nothing between them, and ends the one of a hero that has gone away.
func (r *rules) converse(hero *Actor) {
	r.goOn(hero)
	if hero.leavesTalk {
		hero.talk, hero.leavesTalk = nil, false
	}
	wanted := hero.talksTo
	hero.talksTo = ""
	if i := slices.IndexFunc(r.npcs, func(n *NPC) bool { return n.GetID() == wanted }); i >= 0 {
		npc := r.npcs[i]
		if hero.distanceTo(npc.x, npc.y) <= TalkPx && !r.solids.Blocks(hero.x, hero.y, npc.x, npc.y) {
			start := slices.IndexFunc(npc.entry.Starts, func(start startEntry) bool { return r.holdAll(start.If, hero) })
			r.say(hero, npc, npc.entry.line(npc.entry.Starts[start].Line), nil)
		}
	}
	if hero.talk != nil && hero.distanceTo(hero.talk.with.x, hero.talk.with.y) > TalkEndPx {
		hero.talk = nil
	}
}
