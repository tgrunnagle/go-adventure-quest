package quest

import (
	"bytes"
	_ "embed" // for story.json
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"go-ws-server/pkg/engine/game_objects"
)

// chapter is a step of the main quest, which ends as its boss falls.
type chapter struct {
	// Boss is the ID of a kind
	Boss string `json:"boss"`
	// Goal is what the page shows until then
	Goal string `json:"goal"`
	// LastWords are what the boss says as it falls for the first time
	LastWords string `json:"lastWords"`
}

// story is the main quest: its chapters in order, and the goal after the last one.
type story struct {
	Chapters []chapter `json:"chapters"`
	After    string    `json:"after"`
}

//go:embed story.json
var storyFile []byte

// mainQuest is the story of every world.
var mainQuest = mustParseStory(storyFile, enemyKinds)

func mustParseStory(file []byte, kinds []Kind) story {
	parsed, err := parseStory(file, kinds)
	if err != nil {
		panic(err) // The file is part of the build, and TestParseStory reads it
	}
	return parsed
}

// parseStory reads a data file with the story, whose bosses are of kinds. An error names the chapter it is about.
func parseStory(file []byte, kinds []Kind) (story, error) {
	var parsed story
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&parsed); err != nil {
		return story{}, fmt.Errorf("read the story: %w", err)
	}
	isBlank := func(text string) bool { return strings.TrimSpace(text) == "" }
	for i, c := range parsed.Chapters {
		wrong := func(why string) error {
			return fmt.Errorf("chapter %d of the story, with the boss %q: %s", i+1, c.Boss, why)
		}
		if !slices.ContainsFunc(kinds, func(kind Kind) bool { return kind.ID == c.Boss && kind.Boss != nil }) {
			return story{}, wrong("there is no such boss")
		}
		if slices.ContainsFunc(parsed.Chapters[:i], func(other chapter) bool { return other.Boss == c.Boss }) {
			return story{}, wrong("another chapter has it too")
		}
		if isBlank(c.Goal) || isBlank(c.LastWords) {
			return story{}, wrong("goal and lastWords must be given")
		}
	}
	if isBlank(parsed.After) {
		return story{}, errors.New("the story: after must be given")
	}
	return parsed, nil
}

// goal returns the goal of the first chapter whose boss has not fallen, or the one after the last chapter.
func (s story) goal(hasFallen func(boss string) bool) string {
	for _, c := range s.Chapters {
		if !hasFallen(c.Boss) {
			return c.Goal
		}
	}
	return s.After
}

// lastWords returns what a boss says as it falls, or "" for one without a chapter.
func (s story) lastWords(boss string) string {
	for _, c := range s.Chapters {
		if c.Boss == boss {
			return c.LastWords
		}
	}
	return ""
}

// goal returns the goal of the world, or "" in a training room.
func (r *rules) goal() string {
	if r.isTraining {
		return ""
	}
	return mainQuest.goal(r.hasFallen)
}

// speakLast returns the event with the last words of a boss, or nothing if it has none or the room is for training. It
// names no place, so that everybody in the zone gets it.
func (r *rules) speakLast(boss *Actor) []*game_objects.GameEvent {
	words := mainQuest.lastWords(boss.kind.ID)
	if r.isTraining || words == "" {
		return nil
	}
	return []*game_objects.GameEvent{r.event(EventActorSpoke, map[string]interface{}{"objectID": boss.GetID(), "text": words})}
}

// readFallen reads which bosses have fallen in the other zones of the world, if a zone has saved something else since it
// last did. What a zone saves of them, bossesLeft, is the only record of that. The room has that of its own zone itself.
func (r *rules) readFallen() {
	zones, revision := r.room.SavedZones()
	if revision == r.zonesRevision {
		return
	}
	r.zonesRevision = revision
	r.fallenElsewhere = nil
	for zone, document := range zones {
		if zone == r.room.Map().GetType() {
			continue
		}
		fallen, err := readBossesLeft(document)
		if err != nil {
			// Never: the rules of the zone made it, or CheckWorld has read it
			log.Printf("Room %s: the bosses that have fallen in a zone are not known: %v", r.room.RoomID(), err) //nolint:gosec // G706: the ID is the server's own, and the error quotes what the server saved
			continue
		}
		r.fallenElsewhere = append(r.fallenElsewhere, fallen...)
	}
}

// readBossesLeft reads the bossesLeft of a savedZone, and nothing else of it.
func readBossesLeft(document json.RawMessage) ([]string, error) {
	var zone struct {
		BossesLeft []string `json:"bossesLeft"`
	}
	if err := decodeSaved(document, &zone, readVersions...); err != nil {
		return nil, err
	}
	return zone.BossesLeft, nil
}

// hasFallen reports whether the boss of a kind has died at least once in the life of the world, also if it is back.
func (r *rules) hasFallen(boss string) bool {
	return slices.Contains(r.bossesLeft, boss) || slices.Contains(r.fallenElsewhere, boss)
}
