package server

import (
	"encoding/json"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// conversation is what a client gets of the one that a hero is in.
type conversation struct {
	NPC     string `json:"npc"`
	Text    string `json:"text"`
	Choices []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"choices"`
	Got struct {
		XP     int    `json:"xp"`
		Weapon string `json:"weapon"`
	} `json:"got"`
}

// talkWhere reads a connection up to an update in which the talk of a hero has changed to one that meets a condition.
func (c *playerClient) talkWhere(what, playerID string, condition func(conversation) bool) conversation {
	c.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		update, _ := c.nextGameState(time.Until(deadline))
		text, isText := update.ObjectStates[playerID][quest.StateTalk].(string)
		if !isText {
			continue
		}
		var talk conversation
		if text != "" {
			if err := json.Unmarshal([]byte(text), &talk); err != nil {
				c.t.Fatalf("%s talks in %q: %v", playerID, text, err)
			}
		}
		if condition(talk) {
			return talk
		}
	}
	c.t.Fatalf("%s: %s never gets it", what, playerID)
	return conversation{}
}

// AC1.4: two heroes talk to one NPC at different lines. Each player gets the lines of its own hero, the room goes on
// meanwhile, and after the end there is nothing more. no e2e because the page shows no line of another hero, which
// talk.spec.js checks.
func TestTalk_TwoHeroes(t *testing.T) {
	t.Parallel()
	const maren = "npc-maren"
	st := newGameSIEMTest(t, quest.Quest{})
	created, room := st.create(CreateGameHTTPRequest{PlayerName: "ann", RoomName: "talk", MapType: string(quest.MapVale)})
	joined := joinRoom(t, st.server, created, "ben", false)
	annID, benID := created.PlayerID, joined.PlayerID
	ann, ben := st.connect(room, annID, created.PlayerToken), st.connect(room, benID, joined.PlayerToken)
	x, y := storedFloat(t, room, maren, constants.StateX), storedFloat(t, room, maren, constants.StateY)
	ann.walk(room, annID, x+40, y)
	ben.walk(room, benID, x+40, y)

	isLine := func(conversation) bool { return true }
	begins := func(talk conversation) bool { return talk.Text != "" }
	ann.action(types.Action{Type: "talk", Target: maren})
	first := ann.talkWhere("the first line", annID, begins)
	ben.action(types.Action{Type: "talk", Target: maren})
	if other := ben.talkWhere("the first line", benID, begins); first.NPC != maren || other.Text != first.Text || len(first.Choices) < 2 {
		t.Fatalf("the conversations begin with %+v and %+v, want the first line of Maren in both", first, other)
	}

	// Each goes on by another choice
	isNext := func(talk conversation) bool { return talk.Text != first.Text }
	ann.action(types.Action{Type: "choose", Target: first.Choices[0].ID})
	annNext := ann.talkWhere("the next line", annID, isNext)
	ben.action(types.Action{Type: "choose", Target: first.Choices[1].ID})
	benNext := ben.talkWhere("the next line", benID, isNext)
	if annNext.Text == "" || benNext.Text == "" || annNext.Text == benNext.Text {
		t.Errorf("the heroes have the lines %q and %q, want two different ones", annNext.Text, benNext.Text)
	}
	if text := storedState(t, room, annID, quest.StateTalk).(string); text == "" || text == storedState(t, room, benID, quest.StateTalk).(string) {
		t.Errorf("the choice of one hero changed the line of the other to %q", text)
	}

	// The room ticks on, and a hero can move while it talks
	from := storedFloat(t, room, benID, constants.StateY)
	ben.key("S", true)
	waitUntil(t, "the hero walks while it talks", func() bool { return storedFloat(t, room, benID, constants.StateY) > from+5 })
	ben.key("S", false)
	roomState(t, room, benID, constants.StateDy, 0.0)
	if storedState(t, room, annID, quest.StateTalk) == "" {
		t.Error("the other hero's conversation ended")
	}

	ann.action(types.Action{Type: "talk"})
	if talk := ann.talkWhere("the end", annID, isLine); talk.Text != "" {
		t.Errorf("after the end the hero has the line %q", talk.Text)
	}
	roomState(t, room, annID, quest.StateTalk, "")
}
