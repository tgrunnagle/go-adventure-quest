package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

// talkGame is the quest in a Vale and a Moor without enemies, where the NPCs stand as in those of the game. Players start
// beside Maren in the one and beside the Peddler in the other, and the passage between the two is 100 px to the right. The
// only checkpoint is in the Vale, out of reach of the start.
func talkGame() worldGame {
	layout := func(width, height int, marks map[[2]int]byte) *fstest.MapFile {
		var rows []byte
		for y := range height {
			for x := range width {
				cell := byte('.')
				if mark, isMark := marks[[2]int{x, y}]; isMark {
					cell = mark
				} else if x == 0 || y == 0 || x == width-1 || y == height-1 {
					cell = 'B'
				}
				rows = append(rows, cell)
			}
			rows = append(rows, '\n')
		}
		return &fstest.MapFile{Data: rows}
	}
	metadata := func(name, prefix, other string, width, height, x, y int) *fstest.MapFile {
		return &fstest.MapFile{Data: fmt.Appendf(nil, `{"map_name": %[1]q, "order": 1, "layout_file": "%[1]s.txt", "theme": "vale", "view_size": {"x": %[4]d, "y": %[5]d},
			"screen_size": {"x": 20, "y": 10}, "spawn_indices": [{"x": %[6]d, "y": %[7]d}], "id_prefix": %[2]q, "passages": [
			{"id": %[3]q, "cell": {"x": %[8]d, "y": %[7]d}, "to": {"map": %[3]q, "passage": %[1]q}, "arrival": {"x": %[6]d, "y": %[7]d}}]}`,
			name, prefix, other, width, height, x, y, x+5)}
	}
	return worldGame{maps: game_maps.NewCatalog(fstest.MapFS{
		"vale.json": metadata("vale", "", "moor", 30, 20, 8, 9),
		"vale.txt":  layout(30, 20, map[[2]int]byte{{5, 12}: 'C'}),
		"moor.json": metadata("moor", "moor", "vale", 122, 75, 112, 59),
		"moor.txt":  layout(122, 75, nil),
	})}
}

const (
	maren   = "npc-maren"
	peddler = "npc-moor-peddler"
	cart    = "npc-moor-cart"
)

// talker is a player who talks.
type talker struct {
	*playerClient
	room *GameRoom
	id   string
}

// line returns the line that the hero has in the room now.
func (p talker) line() conversation {
	p.t.Helper()
	var talk conversation
	if text, _ := storedState(p.t, p.room, p.id, quest.StateTalk).(string); text != "" {
		if err := json.Unmarshal([]byte(text), &talk); err != nil {
			p.t.Fatal(err)
		}
	}
	return talk
}

// waitFor waits for a line that has a text.
func (p talker) waitFor(text string) {
	p.t.Helper()
	waitUntil(p.t, fmt.Sprintf("the hero has the line %q", text), func() bool { return strings.Contains(p.line().Text, text) })
}

// talksTo begins a conversation, whose first line has a text.
func (p talker) talksTo(npc, text string) {
	p.t.Helper()
	p.action(types.Action{Type: "talk", Target: npc})
	p.waitFor(text)
}

// says makes the choice with a text, after which the hero has a line with another, or none for "".
func (p talker) says(choice, next string) {
	p.t.Helper()
	line := p.line()
	for _, offered := range line.Choices {
		if offered.Text == choice {
			p.action(types.Action{Type: "choose", Target: offered.ID})
			if next == "" {
				roomState(p.t, p.room, p.id, quest.StateTalk, "")
			} else {
				p.waitFor(next)
			}
			return
		}
	}
	p.t.Fatalf("the hero is not offered %q but %+v", choice, line)
}

// wakesTalker joins a world, which wakes if it is asleep.
func (wt *worldTest) wakesTalker(created CreateGameHTTPResponse, name string) talker {
	wt.t.Helper()
	joined, room := wt.wakes(created, name)
	return talker{wt.connect(room, joined.PlayerID, joined.PlayerToken), room, joined.PlayerID}
}

// restart ends a server, which saves its worlds, and starts one on the same database.
func (wt *worldTest) restart(database string) *worldTest {
	wt.t.Helper()
	if !wt.server.Shutdown(wt.t.Context()) {
		wt.t.Fatal("not everything was saved")
	}
	return startWorldServer(wt.t, talkGame(), database)
}

const (
	marenHello = "Back on your feet, then."
	marenAgain = "You again."
)

// AC1.2: a hero has its facts after an exit, in another zone and after a restart, also one that has nothing else. Worlds of
// each older version open with heroes without facts, and all else of them stays. no e2e because the browser tests share one
// server.
func TestWorld_KeepsFacts(t *testing.T) {
	t.Parallel()
	t.Run("exit, zone and restart", func(t *testing.T) {
		t.Parallel()
		database := storetest.NewDatabase(t)
		wt := startWorldServer(t, talkGame(), database)
		created, _ := wt.create(CreateGameHTTPRequest{PlayerName: "ben", RoomName: "talk", MapType: "vale"})
		ann := wt.wakesTalker(created, "ann")
		ann.talksTo(maren, marenHello)
		ann.says("I have to go.", "")
		ann.exit()

		ann = wt.wakesTalker(created, "ann")
		ann.talksTo(maren, marenAgain)
		vale, moor := ann.room, zone(t, ann.room, "moor")
		ann.walk(vale, ann.id, 180, 190)
		ann.goThrough("D", ann.id, moor)
		ann.room = moor
		ann.walk(moor, ann.id, 2230, 1320)
		ann.talksTo(cart, "A cart lies on its side")
		ann.says("Look under the cloth.", "Pots, all of them cracked")
		ann.talksTo(cart, "The cart is where it was.")
		ann.walk(moor, ann.id, 2250, 1190)
		ann.goThrough("D", ann.id, vale)
		ann.room = vale
		ann.walk(vale, ann.id, 180, 190)
		ann.talksTo(maren, marenAgain)

		second := wt.restart(database)
		if document := second.document(created.RoomCode); !strings.Contains(document, `"username:ANN":{"version":14,"facts":["maren-met","cart-found"]}`) {
			t.Errorf("the world is saved as %s, want ann with her facts and nothing else", document)
		}
		for name, line := range map[string]string{"ann": marenAgain, "cat": marenHello} {
			hero := second.wakesTalker(created, name)
			hero.walk(hero.room, hero.id, 160, 190)
			hero.talksTo(maren, line)
		}
	})

	for version := 1; version <= 13; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			// What each version has is that of the ones before it, and more
			hero := `"checkpoint":"checkpoint-5-12"`
			xp, level, attributes, skills, bar := 0, 1, "", "", ",,,"
			if version >= 4 {
				hero += `,"xp":160`
				xp, level = 160, 3
			}
			if version >= 5 {
				hero += `,"attributes":{"str":2}`
				attributes = "str:2"
			}
			if version >= 6 {
				hero += `,"skills":{"bash":1}`
				skills, bar = "bash:1", "bash,,,"
			}
			if version >= 10 {
				hero += `,"slots":["","","bash",""]`
				bar = ",,bash,"
			}
			if version >= 13 {
				hero += `,"fires":[{"zone":"vale","id":"checkpoint-5-12"}]`
			}
			var state string
			switch version {
			case 1:
				state = `"version":1,"state":{"version":1,"items":[{"id":"item-1-1","kind":"bow","x":90,"y":90,"holder":"ANN"}],"heroes":{"ANN":{"checkpoint":"checkpoint-5-12","equipped":"item-1-1"}}}`
			case 2:
				state = `"version":1,"state":{"version":2,"items":[{"id":"item-1-1","kind":"bow","x":90,"y":90,"holder":{"username":"ANN"}}],"heroes":[{"username":"ANN","checkpoint":"checkpoint-5-12","equipped":"item-1-1"}]}`
			default:
				state = fmt.Sprintf(`"version":2,"zones":{"vale":{"version":%[1]d,"items":[]}},"heroes":{"username:ANN":{"version":%[1]d,"zone":"vale",%[2]s,"items":[{"id":"item-1-1","kind":"bow"}],"equipped":"item-1-1"}}`, version, hero)
			}
			database := storetest.NewDatabase(t)
			wt := startWorldServer(t, talkGame(), database)
			created, room := wt.create(CreateGameHTTPRequest{PlayerName: "ann", RoomName: "talk", MapType: "vale"})
			wt.sleep(room)
			storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = '{"name":"old name","password":"%s","map":"vale","scriptedEnemies":true,%s}'`, created.RoomPassword, state))

			ann := wt.wakesTalker(created, "ann")
			hasLevel(t, ann.room, ann.id, level, xp)
			hasAttributes(t, ann.room, ann.id, attributes)
			roomState(t, ann.room, ann.id, quest.StateSkills, skills)
			roomState(t, ann.room, ann.id, quest.StateBar, bar)
			roomState(t, ann.room, ann.id, quest.StateEquipped, "item-1-1")
			roomState(t, ann.room, ann.id, quest.StateCheckpoint, "checkpoint-5-12")
			roomState(t, ann.room, ann.id, quest.StateFires, "checkpoint-5-12")
			ann.walk(ann.room, ann.id, 160, 190)
			ann.talksTo(maren, marenHello)
		})
	}
}

// AC2.2: two heroes each get the longsword of the Peddler, once. The world with both is saved and opens again, also after one
// was dropped and picked up by the other. no e2e because it needs a restart.
func TestWorld_RewardWeapons(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	wt := startWorldServer(t, talkGame(), database)
	created, _ := wt.create(CreateGameHTTPRequest{PlayerName: "cat", RoomName: "talk", MapType: "moor"})
	swords := make(map[string]string)
	// holds fails the test unless the longswords of both are with these heroes, and there is no other item
	holds := func(room *GameRoom, want map[string]string) {
		t.Helper()
		items := roomItems(t, room)
		for name, owner := range want {
			if item := items[swords[name]]; item == nil || item[quest.StateOwner] != owner || item[quest.StateKind] != "longsword" {
				t.Errorf("the longsword of %s is %v, want it with %s", name, item, owner)
			}
		}
		if len(items) != len(want) {
			t.Errorf("the room has the items %v, want %d", items, len(want))
		}
	}

	heroes := make(map[string]talker)
	for _, name := range []string{"ann", "ben"} {
		hero := wt.wakesTalker(created, name)
		heroes[name] = hero
		hero.walk(hero.room, hero.id, 2230, 1320)
		hero.talksTo(cart, "A cart lies on its side")
		hero.says("Look under the cloth.", "Pots, all of them cracked")
		hero.walk(hero.room, hero.id, 2230, 1190)
		hero.talksTo(peddler, "Welcome, welcome!")
		hero.says("What happened to your cart?", "Brutes!")
		hero.says("I have found your cart.", "You found it!")
		hasLevel(t, hero.room, hero.id, 3, 170)
		if got := hero.line().Got; got.XP != 150 || got.Weapon != "longsword" {
			t.Errorf("the line says that %s got %+v", name, got)
		}
		swords[name] = "item-cart-told-" + hero.id
	}
	holds(heroes["ann"].room, map[string]string{"ann": heroes["ann"].id, "ben": heroes["ben"].id})

	wt = wt.restart(database)
	ann, ben := wt.wakesTalker(created, "ann"), wt.wakesTalker(created, "ben")
	holds(ann.room, map[string]string{"ann": ann.id, "ben": ben.id})
	ann.walk(ann.room, ann.id, 2230, 1190)
	ann.talksTo(peddler, "My friend! No more swords")
	hasLevel(t, ann.room, ann.id, 3, 170)
	ann.action(types.Action{Type: "drop", Target: swords["ann"]})
	roomState(t, ann.room, swords["ann"], quest.StateOwner, "")
	ben.walk(ben.room, ben.id, storedFloat(t, ann.room, swords["ann"], constants.StateX), storedFloat(t, ann.room, swords["ann"], constants.StateY))
	ben.action(types.Action{Type: "pickup"})
	roomState(t, ann.room, swords["ann"], quest.StateOwner, ben.id)

	wt = wt.restart(database)
	ann, ben = wt.wakesTalker(created, "ann"), wt.wakesTalker(created, "ben")
	holds(ann.room, map[string]string{"ann": ben.id, "ben": ben.id})
	for _, hero := range []talker{ann, ben} {
		hero.walk(hero.room, hero.id, 2230, 1190)
		hero.talksTo(peddler, "My friend! No more swords")
		hasLevel(t, hero.room, hero.id, 3, 170)
	}
	holds(ann.room, map[string]string{"ann": ben.id, "ben": ben.id})
}
