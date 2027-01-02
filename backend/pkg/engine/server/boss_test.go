package server

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

const (
	cryptWarden = "enemy-crypt-27-68"
	greatsword  = "item-of-" + cryptWarden
)

// partyWorld puts the world of testdata/world_crypt_without_boss.json in a new database. The version before the Warden
// wrote it: its four heroes, ann, ben, cat and dan, are at the last level, come to life at the fire deep in the Crypt, and
// strike hard. The gate there is open.
func partyWorld(t *testing.T) (database string, saved CreateGameHTTPResponse) {
	t.Helper()
	document, err := os.ReadFile("testdata/world_crypt_without_boss.json")
	if err != nil {
		t.Fatal(err)
	}
	database = storetest.NewDatabase(t)
	startWorldServer(t, quest.Quest{}, database) // Makes the tables
	storetest.Exec(t, database, fmt.Sprintf(`INSERT INTO worlds (code, revision, document) VALUES ('PARTY', 7, '%s')`, document))
	return database, CreateGameHTTPResponse{RoomCode: "PARTY", RoomPassword: "RD5GEDEQ"}
}

// drain reads and drops what a connection gets, so that nothing else can read it.
func (c *playerClient) drain() {
	go func() {
		for {
			if _, _, err := c.ws.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

// againstWarden returns which keys a hero holds or lets go of to get to the Warden in its hall, and whether it strikes.
func againstWarden(hero, warden map[string]any) (keys map[string]bool, strikes bool) {
	x, y := hero[constants.StateX].(float64), hero[constants.StateY].(float64)
	wardenX, wardenY := warden[constants.StateX].(float64), warden[constants.StateY].(float64)
	toX, toY := wardenX, wardenY
	if y < 960 {
		// Through the door of the hall, which is from x = 900 to 980
		if toX, toY = 940, y; math.Abs(x-940) < 20 {
			toY = 1000
		}
	}
	return map[string]bool{"A": x > toX+15, "D": x < toX-15, "W": y > toY+15, "S": y < toY-15}, math.Hypot(wardenX-x, wardenY-y) < 70
}

// killWarden lets ben, cat and dan join a world and kill the Warden in its hall, with its room running as always. Whoever
// dies comes back from the fire.
func (wt *worldTest) killWarden(saved CreateGameHTTPResponse) *GameRoom {
	wt.t.Helper()
	type fighter struct {
		*playerClient
		id   string
		held map[string]bool
	}
	var crypt *GameRoom
	var fighters []*fighter
	for _, name := range []string{"ben", "cat", "dan"} {
		joined, room := wt.wakes(saved, name)
		if room.Map().GetType() != quest.MapCrypt {
			wt.t.Fatalf("%s is on the map %s, want at its fire in the Crypt", name, room.Map().GetType())
		}
		client := wt.connect(room, joined.PlayerID, joined.PlayerToken)
		client.drain()
		crypt, fighters = room, append(fighters, &fighter{client, joined.PlayerID, make(map[string]bool)})
	}
	state := func(id string) map[string]any { return roomObject(wt.t, crypt, id).GetState() }
	if warden := state(cryptWarden); warden[constants.StateHealth] != 1000 || warden[constants.StateDead] != false {
		wt.t.Fatalf("the Warden has health %v and is dead: %v, want 1000 and alive", warden[constants.StateHealth], warden[constants.StateDead])
	}
	for until := time.Now().Add(90 * time.Second); time.Now().Before(until); time.Sleep(40 * time.Millisecond) {
		warden := state(cryptWarden)
		if warden[constants.StateDead] == true {
			for _, f := range fighters {
				for key, isDown := range f.held {
					if isDown {
						f.key(key, false)
					}
				}
			}
			return crypt
		}
		wardenX, wardenY := warden[constants.StateX].(float64), warden[constants.StateY].(float64)
		for _, f := range fighters {
			keys, strikes := againstWarden(state(f.id), warden)
			for key, isDown := range keys {
				if f.held[key] != isDown {
					f.key(key, isDown)
					f.held[key] = isDown
				}
			}
			if strikes {
				f.action(types.Action{Type: "click", X: wardenX, Y: wardenY, IsDown: true})
			}
		}
	}
	wt.t.Fatalf("the Warden has %v health after 90 s", state(cryptWarden)[constants.StateHealth])
	return nil
}

// greatswords returns the maps of a world with a greatsword on them or in the hands of a hero there.
func greatswords(t *testing.T, w *world) []string {
	t.Helper()
	var found []string
	for _, zone := range w.zones {
		for id, item := range roomItems(t, zone) {
			if item[quest.StateKind] == "greatsword" {
				found = append(found, string(zone.Map().GetType())+" "+id)
			}
		}
	}
	return found
}

// checkSavedSword fails the test unless the document of the world says once that the Warden has left its item, and has one.
func (wt *worldTest) checkSavedSword(saved CreateGameHTTPResponse) {
	wt.t.Helper()
	if !wt.server.worlds.flush(wt.t.Context(), saved.RoomCode) {
		wt.t.Fatal("the world was not saved")
	}
	document := wt.document(saved.RoomCode)
	if marks, swords := strings.Count(document, `"bossesLeft":["warden"]`), strings.Count(document, `"kind":"greatsword"`); marks != 1 || swords != 1 {
		wt.t.Errorf("the world is saved with %d marks and %d greatswords, want one of both: %s", marks, swords, document)
	}
}

// AC2.2: after a restart of the server the Warden is back, unharmed, and its greatsword is where a hero has dropped it, in
// the Moor. Killed again, it leaves no other. no e2e because the browser tests share one server.
func TestWorld_BossComesBack(t *testing.T) {
	t.Parallel()
	database, saved := partyWorld(t)
	first := startWorldServer(t, quest.Quest{}, database)
	crypt := first.killWarden(saved)
	joined, _ := first.wakes(saved, "ann")
	ann := first.connect(crypt, joined.PlayerID, joined.PlayerToken)
	sword := roomItems(t, crypt)[greatsword]
	if sword == nil || sword[quest.StateOwner] != "" {
		t.Fatalf("the greatsword is %v, want it on the ground of the Crypt", sword)
	}

	// Into the hall, and with the greatsword past the open gate to the Moor
	ann.walk(crypt, joined.PlayerID, 940, 980)
	ann.walk(crypt, joined.PlayerID, sword[constants.StateX].(float64), sword[constants.StateY].(float64))
	ann.action(types.Action{Type: "pickup"})
	roomState(t, crypt, greatsword, quest.StateOwner, joined.PlayerID)
	ann.walk(crypt, joined.PlayerID, 940, 780)
	ann.walk(crypt, joined.PlayerID, 930, 390)
	moor := zone(t, crypt, quest.MapMoor)
	ann.goThrough("A", joined.PlayerID, moor)
	ann.action(types.Action{Type: "drop", Target: greatsword})
	roomState(t, moor, greatsword, quest.StateOwner, "")
	lies := roomItems(t, moor)[greatsword]
	if !first.server.Shutdown(t.Context()) {
		t.Fatal("the first server could not save its worlds")
	}

	second := startWorldServer(t, quest.Quest{}, database)
	woken := second.killWarden(saved)
	if got := greatswords(t, woken.world); len(got) != 1 || got[0] != "moor "+greatsword {
		t.Errorf("after the second death the world has %v, want the one greatsword in the Moor", got)
	}
	again := roomItems(t, zone(t, woken, quest.MapMoor))[greatsword]
	if again[constants.StateX] != lies[constants.StateX] || again[constants.StateY] != lies[constants.StateY] {
		t.Errorf("the greatsword lies at %v, %v, want where it was dropped, at %v, %v", again[constants.StateX], again[constants.StateY], lies[constants.StateX], lies[constants.StateY])
	}
	second.checkSavedSword(saved)
}

// AC2.5: a world that the version before the Warden wrote has the Warden, all else as it was, and one greatsword after its
// death, also once it has slept. no e2e because it needs an older world.
func TestWorld_CryptWithoutBoss(t *testing.T) {
	t.Parallel()
	database, saved := partyWorld(t)
	wt := startWorldServer(t, quest.Quest{}, database)
	_, crypt := wt.wakes(saved, "ann")
	if got := greatswords(t, crypt.world); len(got) != 0 {
		t.Errorf("the older world wakes with %v", got)
	}
	items := roomItems(t, crypt)
	if len(items) != 2 || items["item-crypt-69-85"] == nil || items["item-crypt-5-39"] == nil {
		t.Errorf("the Crypt has the items %v, want its longsword and its bow", items)
	}
	roomState(t, crypt, "gate-crypt-way-back", quest.StateOpen, true)
	wt.killWarden(saved)
	if got := greatswords(t, crypt.world); len(got) != 1 || got[0] != "crypt "+greatsword {
		t.Errorf("after the death the world has %v, want one greatsword in the Crypt", got)
	}
	wt.checkSavedSword(saved)

	wt.sleep(crypt)
	_, woken := wt.wakes(saved, "ann")
	if warden := roomObject(t, woken, cryptWarden).GetState(); warden[constants.StateDead] != false || warden[constants.StateHealth] != 1000 {
		t.Errorf("after the sleep the Warden is %v, want it alive with all its health", warden)
	}
	if got := greatswords(t, woken.world); len(got) != 1 {
		t.Errorf("after the sleep the world has %v, want one greatsword", got)
	}
}
