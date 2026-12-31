package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/login/logintest"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"

	"github.com/gorilla/websocket"
)

// accountWorldTest is a server with a database that requires login.
type accountWorldTest struct {
	*worldTest
	login *loginTest
}

func startAccountWorldServer(t *testing.T, provider *logintest.Provider, databaseURL string) *accountWorldTest {
	t.Helper()
	return startAccountWorldServerOf(t, newWorldGame("yard"), provider, databaseURL)
}

func startAccountWorldServerOf(t *testing.T, game engine.Game, provider *logintest.Provider, databaseURL string) *accountWorldTest {
	t.Helper()
	clock := simclock.NewManualClock()
	provider.SetClock(clock.Now)
	wt := startWorldServer(t, game, databaseURL, WithTrainingStepAPI(false), withProvider(t, provider, clock))
	return &accountWorldTest{worldTest: wt, login: &loginTest{siemTest: wt.siemTest, provider: provider, clock: clock}}
}

// createWorldAs creates a world as an account, whose player it returns.
func (at *accountWorldTest) createWorldAs(subject, name string) (*GameRoom, *accountPlayer) {
	at.t.Helper()
	access := at.login.provider.Token(subject, name, nil)
	created := peerRequest{http.MethodPost, "/api/createGame", `{"roomName": "room", "mapType": "yard"}`, as(access, "")}.do(at.t, at.http.URL)
	player := playerFrom(at.t, created, access)
	return mustRoom(at.t, at.server, created.body["roomId"].(string)), player
}

// joinWorldAs joins the world of a room, which may be gone, as an account.
func (at *accountWorldTest) joinWorldAs(world *GameRoom, subject, name string) (*GameRoom, *accountPlayer) {
	at.t.Helper()
	access := at.login.provider.Token(subject, name, nil)
	joined := joinAs(world, access, "").do(at.t, at.http.URL)
	player := playerFrom(at.t, joined, access)
	return mustRoom(at.t, at.server, joined.body["roomId"].(string)), player
}

// takeSwordAndCheckpoint lets a new hero equip the longsword and touch the checkpoint, whose ID it returns.
func takeSwordAndCheckpoint(c *playerClient, room *GameRoom, playerID string) string {
	c.t.Helper()
	c.walk(room, playerID, 90, 80)
	c.action(types.Action{Type: "pickup"})
	roomState(c.t, room, worldSword, quest.StateOwner, playerID)
	c.action(types.Action{Type: "equip", Target: worldSword})
	roomState(c.t, room, playerID, quest.StateEquipped, worldSword)
	c.key("D", true)
	waitUntil(c.t, "the hero touches the checkpoint", func() bool {
		return storedState(c.t, room, playerID, quest.StateCheckpoint) != ""
	})
	c.key("D", false)
	return storedState(c.t, room, playerID, quest.StateCheckpoint).(string)
}

// checkHero checks what the hero of a player has: the longsword in hand and a checkpoint, or neither with "".
func checkHero(t *testing.T, room *GameRoom, playerID, name, checkpoint string) {
	t.Helper()
	sword := ""
	if checkpoint != "" {
		sword = worldSword
	}
	hero := roomObject(t, room, playerID).GetState()
	if hero[constants.StateName] != name || hero[quest.StateEquipped] != sword || hero[quest.StateCheckpoint] != checkpoint {
		t.Errorf("the hero %v has %v in hand and the checkpoint %v, want %q with %q and %q",
			hero[constants.StateName], hero[quest.StateEquipped], hero[quest.StateCheckpoint], name, sword, checkpoint)
	}
	if owns := roomItems(t, room)[worldSword][quest.StateOwner] == playerID; owns != (checkpoint != "") {
		t.Errorf("whether the hero of %s holds the longsword is %v", name, owns)
	}
}

// firstVersion is the state of a world as a server from before accounts saved it: ann holds the longsword, has it in
// hand and has a checkpoint, and ben only holds the bow.
const firstVersion = `{"version":1,"items":[
	{"id":"item-4-4","kind":"longsword","x":90,"y":90,"holder":"ANN"},{"id":"item-4-6","kind":"bow","x":90,"y":130,"holder":"BEN"}],
	"heroes":{"ANN":{"checkpoint":"checkpoint-14-5","equipped":"item-4-4"}}}`

// AC1.3: no e2e because it needs a world of an older version.
func TestWorld_HeroFindsItsAccount(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	open := startWorldServer(t, newWorldGame("yard"), database)
	created, world := open.create(worldRequest)
	open.sleep(world)
	saved := `{"version":1,"name":"old name","password":"` + created.RoomPassword + `","map":"yard","scriptedEnemies":false,"state":` + firstVersion + `}`
	storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = '%s'`, saved))
	// It still opens without login, as nobody has an account
	back, room := open.wakes(created, "Ann")
	checkHero(t, room, back.PlayerID, "Ann", "checkpoint-14-5")
	open.sleep(room)

	const rounds = 8
	at := startAccountWorldServer(t, logintest.NewProvider(t), database)
	for round := range rounds {
		// Each round has the old world again
		storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = '%s'`, saved))

		// Two accounts of the name wake the world at once
		subjects := [2]string{"ann-1", "ann-2"}
		var requests [2]peerRequest
		for i, subject := range subjects {
			requests[i] = joinAs(world, at.login.provider.Token(subject, "ann", nil), "")
		}
		var answers [2]peerResponse
		runConcurrently(2, func(i int) { answers[i] = requests[i].do(t, at.http.URL) })
		var ids [2]string
		for i, answer := range answers {
			ids[i] = playerFrom(t, answer, "").ID
			room = mustRoom(t, at.server, answer.body["roomId"].(string))
		}
		first := 0
		if roomItems(t, room)[worldSword][quest.StateOwner] == ids[1] {
			first = 1
		}
		checkHero(t, room, ids[first], "ann", "checkpoint-14-5")
		checkHero(t, room, ids[1-first], "ann", "")
		// The bow is put away with ben, and each item is there once
		if items := roomItems(t, room); len(items) != 1 {
			t.Errorf("round %d: the room has the items %v, want only the longsword", round, items)
		}

		// From then on the hero is that account's: no other gets it, also while its player is away and in a later room
		at.sleep(room)
		room, second := at.joinWorldAs(world, subjects[1-first], "ann")
		checkHero(t, room, second.ID, "ann", "")
		_, third := at.joinWorldAs(world, "ann-3", "ann")
		checkHero(t, room, third.ID, "ann", "")
		_, owner := at.joinWorldAs(world, subjects[first], "ann")
		checkHero(t, room, owner.ID, "ann", "checkpoint-14-5")
		// A hero that only held an item finds its account too
		_, ben := at.joinWorldAs(world, "ben-1", " Ben ")
		if items := roomItems(t, room); len(items) != 2 || items[worldBow][quest.StateOwner] != ben.ID {
			t.Errorf("round %d: the room has the items %v, want ben's bow and the longsword", round, items)
		}
		at.sleep(room)
	}
}

// AC1.4: no e2e because names.spec.js shows the refusal on the page.
func TestWorld_AccountPlaysAlready(t *testing.T) {
	t.Parallel()
	at := startAccountWorldServer(t, logintest.NewProvider(t), storetest.NewDatabase(t))
	room, ann := at.createWorldAs("ann-id", "ann")
	at.login.connectAs(room, ann)
	for _, name := range []string{"ann", "anna"} {
		joinAs(room, at.login.provider.Token("ann-id", name, nil), "").do(t, at.http.URL).
			checkError(t, http.StatusConflict, "ann is playing in this game")
	}
	if !hasConnection(room, ann.ID) || room.GetPlayerCount() != 1 {
		t.Errorf("%d players after the refused joins, want ann with her connection", room.GetPlayerCount())
	}

	// Another account of the name plays beside it, also after a rename to it
	_, other := at.joinWorldAs(room, "other-id", "ann")
	at.login.connectAs(room, other)
	_, renamed := at.joinWorldAs(room, "ben-id", "ben")
	at.login.connectAs(room, renamed).disconnect(room, renamed.ID)
	_, renamed = at.joinWorldAs(room, "ben-id", "ann")
	at.login.connectAs(room, renamed)
	if heroes := objectsOfType(room, quest.ObjectTypeHero); len(heroes) != 3 {
		t.Errorf("%d heroes, want those of 3 accounts", len(heroes))
	}
}

// AC1.5: no e2e because the deployment has one setting.
func TestWorld_NeedsLogin(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	at := startAccountWorldServer(t, logintest.NewProvider(t), database)
	room, ann := at.createWorldAs("ann-id", "ann")
	takeSwordAndCheckpoint(at.login.connectAs(room, ann), room, ann.ID)
	at.sleep(room)
	created := CreateGameHTTPResponse{RoomCode: room.RoomCode, RoomPassword: room.Password}

	open := startWorldServer(t, newWorldGame("yard"), database)
	saved := open.document(room.RoomCode)
	for _, name := range []string{"ann", "somebody"} {
		assertRefused(t, open.joinAs(created, name, false), http.StatusConflict,
			"This world cannot be opened: its heroes belong to accounts, and this server has no login")
	}
	if !open.server.worlds.flush(t.Context(), "") {
		t.Fatal("what waited was not written")
	}
	if got := open.document(room.RoomCode); got != saved {
		t.Errorf("the refused joins changed the world from %s to %s", saved, got)
	}
	if rooms := open.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 {
		t.Errorf("the refused joins left the rooms %v", rooms)
	}
	other, otherRoom := open.create(worldRequest)
	open.sleep(otherRoom)
	open.wakes(other, "ann")

	// With login it opens as before
	again := startAccountWorldServer(t, at.login.provider, database)
	woken, back := again.joinWorldAs(room, "ann-id", "ann")
	checkHero(t, woken, back.ID, "ann", "checkpoint-14-5")
}

// AC1.6: no e2e because the realm allows no change of usernames.
func TestWorld_AccountRenamed(t *testing.T) {
	t.Parallel()
	at := startAccountWorldServer(t, logintest.NewProvider(t), storetest.NewDatabase(t))
	room, ann := at.createWorldAs("ann-id", "ann")
	client := at.login.connectAs(room, ann)
	checkpoint := takeSwordAndCheckpoint(client, room, ann.ID)

	// While the room is there, also for who takes the place of a player without a connection
	client.disconnect(room, ann.ID)
	same, renamed := at.joinWorldAs(room, "ann-id", "anna")
	if same != room || room.GetPlayerCount() != 1 {
		t.Fatalf("%d players, want one in the same room", room.GetPlayerCount())
	}
	checkHero(t, room, renamed.ID, "anna", checkpoint)
	at.sleep(room)
	if document := at.document(room.RoomCode); !strings.Contains(document, `"username":"ANNA"`) || strings.Contains(document, `"username":"ANN"`) {
		t.Errorf("the world is saved as %s, want the last name of the hero", document)
	}

	woken, again := at.joinWorldAs(room, "ann-id", "Cleo")
	checkHero(t, woken, again.ID, "Cleo", checkpoint)
	// Who has the old name now does not get it
	for _, name := range []string{"ann", "anna"} {
		_, other := at.joinWorldAs(room, "other-"+name, name)
		checkHero(t, woken, other.ID, name, "")
	}
}

// AC1.7: no e2e because the browser tests share one deployment.
func TestWorld_IssuerChanged(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	before, after := logintest.NewProvider(t), logintest.NewProvider(t)
	if before.Issuer() == after.Issuer() {
		t.Fatal("the provider has not moved")
	}
	first := startAccountWorldServer(t, before, database)
	room, ann := first.createWorldAs("ann-id", "ann")
	checkpoint := takeSwordAndCheckpoint(first.login.connectAs(room, ann), room, ann.ID)
	if !first.server.Shutdown(t.Context()) {
		t.Fatal("the first server could not save its worlds")
	}

	second := startAccountWorldServer(t, after, database)
	checkLoginRefused(t, joinAs(room, before.Token("ann-id", "ann", nil), "").do(t, second.http.URL), http.StatusUnauthorized, "login_required")
	woken, back := second.joinWorldAs(room, "ann-id", "ann")
	checkHero(t, woken, back.ID, "ann", checkpoint)
}

// AC1.9: no e2e because it reads what the server sends. Not parallel: it reads the log of the process.
func TestWorld_AccountNotShown(t *testing.T) {
	logged := captureLog(t)
	database := storetest.NewDatabase(t)
	provider := logintest.NewProvider(t)
	at := startAccountWorldServer(t, provider, database)
	var shown []string
	show := func(what string, answer peerResponse) peerResponse {
		shown = append(shown, fmt.Sprint(what, answer.header, answer.body))
		return answer
	}
	const annID, benID = "subject-of-ann", "subject-of-ben"
	annToken, benToken := provider.Token(annID, "ann", nil), provider.Token(benID, "ann", nil)

	answer := show("create", peerRequest{http.MethodPost, "/api/createGame", `{"roomName": "room", "mapType": "yard"}`, as(annToken, "")}.do(t, at.http.URL))
	ann := playerFrom(t, answer, annToken)
	room := mustRoom(t, at.server, answer.body["roomId"].(string))
	client := at.login.connectAs(room, ann)
	checkpoint := takeSwordAndCheckpoint(client, room, ann.ID)
	show("join of who plays", joinAs(room, annToken, "").do(t, at.http.URL)).checkError(t, http.StatusConflict, "ann is playing in this game")
	ben := playerFrom(t, show("join", joinAs(room, benToken, "").do(t, at.http.URL)), benToken)
	state := peerRequest{method: http.MethodGet, path: "/api/rooms/" + room.ID + "/state", header: as(benToken, ben.Token)}
	show("state", state.do(t, at.http.URL))

	// Everything that ben's connection gets, up to an update without ann, who has left
	watcher := dial(t, at.http.URL+"/ws")
	watcher.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: ben.ID, PlayerToken: ben.Token, AccessToken: benToken})
	client.exit()
	updates := 0
	for gone := false; !gone; {
		kind, message, err := watcher.ws.ReadMessage()
		if err != nil || kind != websocket.TextMessage {
			t.Fatalf("reading what ben gets: message of type %d, %v", kind, err)
		}
		shown = append(shown, string(message))
		var update struct {
			Type    string           `json:"type"`
			Payload types.GameUpdate `json:"payload"`
		}
		if json.Unmarshal(message, &update) != nil || update.Type != "GameState" {
			continue
		}
		updates++
		_, isThere := update.Payload.ObjectStates[ann.ID]
		gone = update.Payload.FullUpdate && !isThere
	}
	if updates == 0 {
		t.Error("no update was read")
	}
	at.sleep(room)
	if document := at.document(room.RoomCode); !strings.Contains(document, annID) {
		t.Fatalf("the world is saved as %s, without the account of its hero", document)
	}
	answer = show("wake", joinAs(room, annToken, "").do(t, at.http.URL))
	woken := mustRoom(t, at.server, answer.body["roomId"].(string))
	checkHero(t, woken, playerFrom(t, answer, annToken).ID, "ann", checkpoint)
	at.sleep(woken)

	// Nor why a world cannot be opened, by a server without login or one that does not know it
	open := startWorldServer(t, newWorldGame("yard"), database)
	created := CreateGameHTTPResponse{RoomCode: room.RoomCode, RoomPassword: room.Password}
	shown = append(shown, open.joinAs(created, "ann", false).Body.String())
	storetest.Exec(t, database, `UPDATE worlds SET document = replace(document::text, '"id":"item-4-4"', '"id":"item-0-0"')::json`)
	last := startAccountWorldServer(t, provider, database)
	if answer := show("broken", joinAs(room, annToken, "").do(t, last.http.URL)); answer.status != http.StatusConflict {
		t.Errorf("a world whose hero has a missing item in hand: got %d %v, want 409", answer.status, answer.body)
	}

	events := 0
	for _, st := range []*siemTest{at.siemTest, open.siemTest, last.siemTest} {
		for _, record := range st.take() {
			events++
			shown = append(shown, fmt.Sprint(record.EventName(), record.Body(), recordAttributes(&record)))
		}
	}
	if events == 0 || !strings.Contains(logged(), room.ID) {
		t.Errorf("%d events and the log %q, which is too little to show anything", events, logged())
	}
	for _, text := range append(shown, logged()) {
		for _, subject := range []string{annID, benID} {
			if strings.Contains(text, subject) {
				t.Errorf("the account %s is in %s", subject, text)
			}
		}
	}
}

// A world that the version before zones wrote with login opens with the heroes of accounts and those of none, each with
// what it had, and a hero of an account can go to the Moor. A server without login refuses it.
// testdata/world_format_1_accounts.json is such a document. no e2e because it needs an older world.
func TestWorld_OpensFormat1WithAccounts(t *testing.T) {
	t.Parallel()
	document, err := os.ReadFile("testdata/world_format_1_accounts.json")
	if err != nil {
		t.Fatal(err)
	}
	database := storetest.NewDatabase(t)
	// The first server makes the tables, and the others find the world at their start
	startWorldServer(t, quest.Quest{}, database)
	storetest.Exec(t, database, fmt.Sprintf(`INSERT INTO worlds (code, revision, document) VALUES ('OLDER', 7, '%s')`, document))
	created := CreateGameHTTPResponse{RoomCode: "OLDER", RoomPassword: "FP3UU30N"}
	open := startWorldServer(t, quest.Quest{}, database)
	assertRefused(t, open.joinAs(created, "ann", false), http.StatusConflict,
		"This world cannot be opened: its heroes belong to accounts, and this server has no login")

	provider, clock := logintest.NewProvider(t), simclock.NewManualClock()
	provider.SetClock(clock.Now)
	wt := startWorldServer(t, quest.Quest{}, database, WithTrainingStepAPI(false), withProvider(t, provider, clock))
	at := &accountWorldTest{worldTest: wt, login: &loginTest{siemTest: wt.siemTest, provider: provider, clock: clock}}
	world := &GameRoom{RoomCode: "OLDER", Password: "FP3UU30N"}
	vale, other := at.joinWorldAs(world, "other-id", "ann")
	if equipped := storedState(t, vale, other.ID, quest.StateEquipped); equipped != "" {
		t.Errorf("another account of the name has %v in hand, want nothing", equipped)
	}
	_, ann := at.joinWorldAs(world, "ann-id", "Anna")
	_, ben := at.joinWorldAs(world, "ben-id", "ben")
	roomState(t, vale, ann.ID, quest.StateCheckpoint, "checkpoint-8-8")
	roomState(t, vale, ann.ID, quest.StateEquipped, "item-16-13")
	items := roomItems(t, vale)
	if len(items) != 4 || items["item-16-13"][quest.StateOwner] != ann.ID || items["item-11-13"][quest.StateOwner] != ben.ID {
		t.Errorf("the Vale has the items %v, want its four with the longsword of ann and the bow of ben", items)
	}

	moor := zone(t, vale, quest.MapMoor)
	client := at.login.connectAs(vale, ann)
	client.key("S", true)
	waitUntil(t, "ann is beside the passage", func() bool { return storedFloat(t, vale, ann.ID, constants.StateY) > 262 })
	client.key("S", false)
	client.goThrough("A", ann.ID, moor)
	roomState(t, moor, ann.ID, quest.StateEquipped, "item-16-13")
	client.exit()
	at.sleep(vale)
	var after worldDocument
	if err := json.Unmarshal([]byte(strings.SplitN(at.document("OLDER"), " ", 2)[1]), &after); err != nil {
		t.Fatal(err)
	}
	_, hasAnn := after.Heroes[engine.Owner{Account: "ann-id"}]
	_, hasBen := after.Heroes[engine.Owner{Account: "ben-id"}]
	if after.Version != 2 || len(after.Zones) != 3 || len(after.Heroes) != 2 || !hasAnn || !hasBen {
		t.Errorf("the world is saved as %+v, want format 2 with all three zones, ann and ben", after)
	}
}

// An account plays once in all zones of a world, and its hero comes back to the zone of its checkpoint, also under
// another name.
func TestWorld_AccountInAnotherZone(t *testing.T) {
	t.Parallel()
	provider, clock := logintest.NewProvider(t), simclock.NewManualClock()
	provider.SetClock(clock.Now)
	st := newGameSIEMTest(t, zonesGame(), WithTrainingStepAPI(false), withProvider(t, provider, clock))
	lt := &loginTest{siemTest: st, provider: provider, clock: clock}
	removeRooms(t, lt.server)
	access := provider.Token("ann-id", "ann", nil)
	created := peerRequest{http.MethodPost, "/api/createGame", `{"roomName": "room"}`, as(access, "")}.do(t, lt.http.URL)
	ann := playerFrom(t, created, access)
	yard := mustRoom(t, lt.server, created.body["roomId"].(string))
	field := zone(t, yard, "field")
	client := lt.connectAs(yard, ann)
	client.goThrough("D", ann.ID, field)
	client.walk(field, ann.ID, 410, 110)
	roomState(t, field, ann.ID, quest.StateCheckpoint, fieldFire)

	join := func(subject, name string) peerResponse {
		return joinAs(yard, provider.Token(subject, name, nil), "").do(t, lt.http.URL)
	}
	join("ann-id", "anna").checkError(t, http.StatusConflict, "ann is playing in this game")
	if other := join("other-id", "ann"); other.body["roomId"] != yard.ID {
		t.Errorf("another account of the name comes to %v, want the yard", other.body)
	}
	client.exit()
	if back := join("ann-id", "anna"); back.body["roomId"] != field.ID {
		t.Errorf("the renamed account comes back to %v, want the field", back.body)
	}
}
