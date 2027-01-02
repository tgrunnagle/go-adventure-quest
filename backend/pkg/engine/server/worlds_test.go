package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store"
	"go-ws-server/pkg/store/storetest"
)

// worldGame is the quest on a map of one screen without enemies: a longsword and a bow lie within reach of
// the start, and a checkpoint further to the right.
type worldGame struct {
	quest.Quest
	maps *game_maps.Catalog
	// ticks, unless nil, counts the ticks of each room by its ID
	ticks *sync.Map
}

const (
	worldSword = "item-4-4"
	worldBow   = "item-4-6"
)

func newWorldGame(mapName string) worldGame { return worldGameWith(mapName, "B..................B") }

// worldGameWith is newWorldGame with another row above that of the longsword.
func worldGameWith(mapName, row string) worldGame {
	rows := make([]string, 10)
	for y := range rows {
		rows[y] = "B..................B"
		if y == 0 || y == len(rows)-1 {
			rows[y] = strings.Repeat("B", 20)
		}
	}
	rows[2] = row
	rows[4] = "B...L..............B"
	rows[5] = "B.............C....B"
	rows[6] = "B...W..............B"
	return worldGame{maps: game_maps.NewCatalog(fstest.MapFS{
		mapName + ".json": {Data: []byte(`{"map_name": "Yard", "layout_file": "yard.txt", "view_size": {"x": 20, "y": 10},
			"screen_size": {"x": 20, "y": 10}, "spawn_indices": [{"x": 4, "y": 5}]}`)},
		"yard.txt": {Data: []byte(strings.Join(rows, "\n"))},
	})}
}

func (g worldGame) Maps() *game_maps.Catalog { return g.maps }

func (g worldGame) NewRuleset(room engine.Room) engine.Ruleset {
	rules := g.Quest.NewRuleset(room)
	if g.ticks == nil {
		return rules
	}
	counted, _ := g.ticks.LoadOrStore(room.RoomID(), new(atomic.Int64))
	return countingRules{SavedRuleset: rules.(engine.SavedRuleset), ticks: counted.(*atomic.Int64)}
}

type countingRules struct {
	engine.SavedRuleset
	ticks *atomic.Int64
}

func (r countingRules) AfterTick(objects []game_objects.GameObject) engine.TickResult {
	r.ticks.Add(1)
	return r.SavedRuleset.AfterTick(objects)
}

// worldTest is a server with a database.
type worldTest struct {
	*siemTest
	store *store.Store
}

func startWorldServer(t *testing.T, game engine.Game, databaseURL string, opts ...ServerOption) *worldTest {
	t.Helper()
	worlds, err := store.Open(t.Context(), databaseURL, store.OpenTimeout)
	if err != nil {
		t.Fatal(err)
	}
	st := newGameSIEMTest(t, game, append([]ServerOption{WithWorldStore(worlds)}, opts...)...)
	t.Cleanup(func() {
		for _, id := range st.server.roomManager.GetGameRoomIDs() {
			st.server.roomManager.RemoveGameRoom(id)
		}
		st.server.worlds.stop()
		worlds.Close()
	})
	return &worldTest{siemTest: st, store: worlds}
}

var worldRequest = CreateGameHTTPRequest{PlayerName: "ann", RoomName: "old name", MapType: "yard"}

// action sends an action of a player.
func (c *playerClient) action(action types.Action) {
	c.t.Helper()
	c.send("Action", action)
}

// walk lets the hero of a player walk near to a place, first along x, and stop there. On a busy machine the hero goes on
// for a while before the key-up arrives, so it goes back if that was too far, and lets go earlier by as much. No passage
// may be shortly behind the place, on either way: the hero would be gone.
func (c *playerClient) walk(room *GameRoom, playerID string, x, y float64) {
	c.t.Helper()
	// Half of what the hero may be beside a passage that it goes to next
	const nearPx = quest.PassageTouchPx / 2
	for _, way := range []struct {
		axis, speed, back, forth string
		to                       float64
	}{{constants.StateX, constants.StateDx, "A", "D", x}, {constants.StateY, constants.StateDy, "W", "S", y}} {
		at := func() float64 { return storedFloat(c.t, room, playerID, way.axis) }
		// How far the hero went on the last time after it was to stop
		drift := 0.0
		for tries := 0; math.Abs(at()-way.to) > nearPx; tries++ {
			if tries == 10 {
				c.t.Fatalf("the hero is at %s = %v, want it near %v", way.axis, at(), way.to)
			}
			key, direction, from := way.back, -1.0, at()
			if from < way.to {
				key, direction = way.forth, 1
			}
			// Both are how far it is from where it starts
			gone := func() float64 { return (at() - from) * direction }
			enough := max(0, math.Abs(way.to-from)-drift)
			c.key(key, true)
			waitUntil(c.t, "the hero has walked", func() bool { return gone() >= enough })
			c.key(key, false)
			roomState(c.t, room, playerID, way.speed, 0.0)
			drift = max(0, gone()-enough)
		}
	}
}

// sleep makes everybody leave a room and removes it.
func (wt *worldTest) sleep(room *GameRoom) {
	wt.t.Helper()
	leaveAll(room)
	wt.server.removeInactiveRooms()
	if _, exists := wt.server.GetRoom(room.ID); exists {
		wt.t.Fatal("the room that everybody has left is still there")
	}
}

// document returns what the database has of a world.
func (wt *worldTest) document(code string) string {
	wt.t.Helper()
	document, revision, err := wt.store.Load(wt.t.Context(), code)
	if err != nil {
		wt.t.Fatal(err)
	}
	return fmt.Sprintf("%d %s", revision, document)
}

// roomItems returns the states of the items in the room, by ID. Each must be there once.
func roomItems(t *testing.T, room *GameRoom) map[string]map[string]any {
	t.Helper()
	items := make(map[string]map[string]any)
	for _, item := range objectsOfType(room, quest.ObjectTypeItem) {
		if items[item.GetID()] != nil {
			t.Errorf("%s is in the room twice", item.GetID())
		}
		items[item.GetID()] = item.GetState()
	}
	return items
}

func (wt *worldTest) wakes(created CreateGameHTTPResponse, name string) (JoinGameHTTPResponse, *GameRoom) {
	wt.t.Helper()
	joined := decodeJoin(wt.t, wt.joinAs(created, name, false))
	room := mustRoom(wt.t, wt.server, joined.RoomID)
	return joined, room
}

// roomState waits until a room with a tick loop has a value in the state of an object.
func roomState(t *testing.T, room *GameRoom, id, key string, want any) {
	t.Helper()
	waitUntil(t, fmt.Sprintf("%s has %s = %v", id, key, want), func() bool {
		object, exists := room.ObjectManager.GetObject(id)
		if !exists || object == nil {
			return false
		}
		got, _ := object.GetStateValue(key)
		return got == want
	})
}

// AC1.1: a world outlasts its room and its server, with its name, its items and what its heroes have.
// no e2e because the browser tests share one server; login.spec.js shows that a player gets its items back.
func TestWorld_SleepsAndWakes(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, newWorldGame("yard"), database)
	created, room := first.create(worldRequest)
	if len(created.RoomPassword) != 8 {
		t.Errorf("the world has the password %q, want 8 characters", created.RoomPassword)
	}
	ann := first.connect(room, created.PlayerID, created.PlayerToken)
	joined := joinRoom(t, first.server, created, "Ben", false)
	ben := first.connect(room, joined.PlayerID, joined.PlayerToken)

	// Ann takes the bow away from its place and drops it, and Ben takes the longsword to the checkpoint
	ann.walk(room, created.PlayerID, 90, 145)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, room, worldBow, quest.StateOwner, created.PlayerID)
	ann.walk(room, created.PlayerID, 190, 145)
	ann.action(types.Action{Type: "drop", Target: worldBow})
	roomState(t, room, worldBow, quest.StateOwner, "")

	ben.walk(room, joined.PlayerID, 90, 80)
	ben.action(types.Action{Type: "pickup"})
	roomState(t, room, worldSword, quest.StateOwner, joined.PlayerID)
	ben.action(types.Action{Type: "equip", Target: worldSword})
	roomState(t, room, joined.PlayerID, quest.StateEquipped, worldSword)
	ben.key("D", true)
	waitUntil(t, "ben touches the checkpoint", func() bool {
		return storedState(t, room, joined.PlayerID, quest.StateCheckpoint) != ""
	})
	checkpoint := storedState(t, room, joined.PlayerID, quest.StateCheckpoint)
	if status, message := first.doRaw(http.MethodPut, "/api/rooms/"+room.ID+"/settings", created.PlayerToken, []byte(`{"roomName": "new name"}`)); status != http.StatusOK {
		t.Fatalf("rename: %d %s", status, message)
	}
	bow := roomItems(t, room)[worldBow]
	ann.exit()
	ben.exit()
	first.server.removeInactiveRooms()
	if _, exists := first.server.GetRoom(room.ID); exists {
		t.Fatal("the room that both have left is still there")
	}

	second := startWorldServer(t, newWorldGame("yard"), database)
	back, woken := second.wakes(created, " ben ")
	if woken.ID == room.ID || back.RoomCode != created.RoomCode || woken.RoomName() != "new name" || woken.Password != created.RoomPassword {
		t.Errorf("the world woke as %+v with the name %q, want another room with its code, password and new name", back, woken.RoomName())
	}
	hero := roomObject(t, woken, back.PlayerID).GetState()
	if hero[quest.StateEquipped] != worldSword || hero[quest.StateCheckpoint] != checkpoint {
		t.Errorf("ben has %v in hand and the checkpoint %v, want %s and %v", hero[quest.StateEquipped], hero[quest.StateCheckpoint], worldSword, checkpoint)
	}
	// The checkpoint is in the middle of its cell, 14 to the right and 5 down
	if x, y := hero[constants.StateX].(float64), hero[constants.StateY].(float64); x < 250 || x > 330 || y < 70 || y > 150 {
		t.Errorf("ben is at %v, %v, want at the checkpoint", x, y)
	}
	items := roomItems(t, woken)
	if len(items) != 2 || items[worldSword][quest.StateOwner] != back.PlayerID || !reflect.DeepEqual(items[worldBow], bow) {
		t.Errorf("the world has the items %v, want ben's longsword and the bow as it was: %v", items, bow)
	}
	second.assertEvents(t,
		siemEvent{"adventure_quest.room.created", map[string]any{"room.id": woken.ID, "room.mode": "free_play", "room.map": "yard"}},
		siemEvent{"adventure_quest.player.joined", map[string]any{"room.id": woken.ID, "room.mode": "free_play", "player.id": back.PlayerID, "role": "player"}},
	)
	// Who was the game master is not saved: the first to connect is it
	second.connect(woken, back.PlayerID, back.PlayerToken)
	waitUntil(t, "ben is the game master", func() bool { return woken.GameMasterID() == back.PlayerID })
}

// AC2.2: a new server on the same database does not know the players of the old one, but its worlds.
// no e2e because the browser tests share one server; worlds.spec.js shows what the page does after the refusal.
func TestWorld_RestartedServer_JoinAgain(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, newWorldGame("yard"), database)
	created, room := first.create(worldRequest)
	ann := first.connect(room, created.PlayerID, created.PlayerToken)
	ann.walk(room, created.PlayerID, 90, 145)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, room, worldBow, quest.StateOwner, created.PlayerID)
	ann.walk(room, created.PlayerID, 90, 110)
	ann.key("D", true)
	waitUntil(t, "ann touches the checkpoint", func() bool {
		return storedState(t, room, created.PlayerID, quest.StateCheckpoint) != ""
	})
	ann.key("D", false)
	checkpoint := storedState(t, room, created.PlayerID, quest.StateCheckpoint)
	if !first.server.Shutdown(t.Context()) {
		t.Fatal("the first server could not save its worlds")
	}

	second := startWorldServer(t, newWorldGame("yard"), database)
	page := dial(t, second.http.URL+"/ws?roomId="+created.RoomID)
	page.send("RejoinGame", types.RejoinGameRequest{RoomID: created.RoomID, PlayerID: created.PlayerID, PlayerToken: created.PlayerToken})
	if response := page.rejoinResponse(); response.Success || response.Error != "Room not found" {
		t.Errorf("the rejoin was answered with %+v, want the refusal Room not found", response)
	}

	back, woken := second.wakes(created, "ann")
	if !back.Saved || back.RoomName != worldRequest.RoomName || back.MapType != worldRequest.MapType {
		t.Errorf("the join was answered with %+v, want the saved world with its name and map", back)
	}
	second.connect(woken, back.PlayerID, back.PlayerToken)
	roomState(t, woken, worldBow, quest.StateOwner, back.PlayerID)
	hero := roomObject(t, woken, back.PlayerID).GetState()
	if hero[quest.StateCheckpoint] != checkpoint {
		t.Errorf("ann has the checkpoint %v, want %v", hero[quest.StateCheckpoint], checkpoint)
	}
	// The checkpoint is in the middle of its cell, 14 to the right and 5 down
	if x, y := hero[constants.StateX].(float64), hero[constants.StateY].(float64); x < 250 || x > 330 || y < 70 || y > 150 {
		t.Errorf("ann is at %v, %v, want at the checkpoint", x, y)
	}
}

// The answers say whether a room is that of a world.
func TestWorld_Saved_InAnswers(t *testing.T) {
	t.Parallel()
	saving := startWorldServer(t, quest.Quest{}, storetest.NewDatabase(t)).siemTest
	training := freePlayRequest
	training.TrainingMode = true
	for _, tt := range []struct {
		name string
		st   *siemTest
		req  CreateGameHTTPRequest
		want bool
	}{
		{"a world", saving, freePlayRequest, true},
		{"a training room", saving, training, false},
		{"a room without a database", newSIEMTest(t), freePlayRequest, false},
	} {
		created, _ := tt.st.create(tt.req)
		joined := joinRoom(t, tt.st.server, created, "second", tt.req.TrainingMode)
		if created.Saved != tt.want || joined.Saved != tt.want {
			t.Errorf("%s: the create says saved %v and the join %v, want %v", tt.name, created.Saved, joined.Saved, tt.want)
		}
	}
}

// Whether models may play its enemies is a part of a world, but not what the enemies did.
func TestWorld_KeepsWhoPlaysItsEnemies(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, quest.Quest{}, storetest.NewDatabase(t))
	for _, scripted := range []bool{false, true} {
		request := freePlayRequest
		request.MapType, request.ScriptedEnemies = string(quest.MapArena), scripted
		created, room := wt.create(request)
		if room.trainedEnemies == scripted {
			t.Fatalf("a new room with scriptedEnemies %v has trainedEnemies %v", scripted, room.trainedEnemies)
		}
		wt.sleep(room)
		if _, woken := wt.wakes(created, "first"); woken.trainedEnemies == scripted {
			t.Errorf("the woken world with scriptedEnemies %v has trainedEnemies %v", scripted, woken.trainedEnemies)
		}
	}
}

// AC1.3: however joins and the cleanup meet, a world has at most one room, and everybody who was let in is in it.
// That a removed room saves nothing is in TestWorld_RemovedRoom_SavesNothing. no e2e because it is a race.
func TestWorld_WakesOnce(t *testing.T) {
	t.Parallel()
	const rounds, joins = 40, 10
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, room := wt.create(worldRequest)
	// wokenInRace counts the rounds with a race in which the cleanup was first. Either may be, each time
	wokenInRace := 0
	for round := range rounds {
		// Asleep, in a room that is closed and removed only while they join, or just left by everybody, so that
		// they race with the cleanup
		isRace := false
		var removal sync.WaitGroup
		switch round % 4 {
		case 0, 2:
			wt.sleep(room)
		case 1:
			leaveAll(room)
			if _, saved := room.world.saveLast(); !saved || !room.world.close(nil) {
				t.Fatalf("round %d: the room was not saved and closed", round)
			}
			closed := room.ID
			removal.Go(func() {
				time.Sleep(2 * time.Millisecond)
				wt.server.roomManager.RemoveGameRoom(closed)
			})
		default:
			isRace = true
			leaveAll(room)
		}
		stop, cleaned := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(cleaned)
			for {
				select {
				case <-stop:
					return
				default:
					wt.server.removeInactiveRooms()
					if rooms := len(wt.server.roomManager.GetGameRoomIDs()); rooms > 1 {
						t.Errorf("round %d: the world has %d rooms", round, rooms)
					}
				}
			}
		}()
		if isRace {
			// How long the cleanup is ahead differs, so that each of the two can be first
			time.Sleep(time.Duration(round%8) * time.Millisecond)
		}
		var answers [joins]*httptest.ResponseRecorder
		runConcurrently(joins, func(i int) {
			time.Sleep(time.Duration(i%3) * time.Millisecond)
			answers[i] = wt.joinAs(created, fmt.Sprintf("player %d", i), false)
		})
		close(stop)
		<-cleaned
		removal.Wait()

		before := room
		for _, answer := range answers {
			joined := decodeJoin(t, answer)
			room = mustRoom(t, wt.server, joined.RoomID)
			if _, inRoom := room.GetPlayer(joined.PlayerID); !inRoom {
				t.Fatalf("round %d: %s was let in, and is not in the room", round, joined.PlayerID)
			}
		}
		if got := room.GetPlayerCount(); got != joins {
			t.Fatalf("round %d: %d players in the room, want %d", round, got, joins)
		}
		if room == before {
			if !isRace {
				t.Fatalf("round %d: they joined a room that was closed", round)
			}
			continue
		}
		if isRace {
			wokenInRace++
		}
		if err := before.AddPlayer("late", &ConnectedPlayer{ID: "late", Name: "late"}); err == nil {
			t.Fatal("a removed room let somebody in")
		}
	}
	t.Logf("the cleanup was first in %d of %d races", wokenInRace, rounds/4)
}

// AC1.3: what still happens in a removed room, with a hero that could change it, does not reach the world, which
// has woken in another room. no e2e because it is a race.
func TestWorld_RemovedRoom_SavesNothing(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, removed := wt.create(worldRequest)
	revision := func() int64 {
		removed.world.lock.Lock()
		defer removed.world.lock.Unlock()
		return removed.world.revision
	}
	act := func(action types.Action) {
		applyEvent(removed, actionEvent(t, removed, created.PlayerID, action))
		applyEvent(removed, roomTick(removed))
	}
	first := revision()
	act(types.Action{Type: "pickup"})
	if owner := storedState(t, removed, worldSword, quest.StateOwner); owner != created.PlayerID || revision() == first {
		t.Fatalf("the longsword is of %q in revision %d, want ann's in a new revision", owner, revision())
	}
	last, saved := removed.world.saveLast()
	if !saved || !removed.world.close(nil) {
		t.Fatal("the room was not saved and closed")
	}
	wt.server.roomManager.RemoveGameRoom(removed.ID)
	if _, woken := wt.wakes(created, "ann"); woken == removed {
		t.Fatal("the world is still in the removed room")
	}
	document := wt.document(created.RoomCode)

	act(types.Action{Type: "drop", Target: worldSword})
	if got := revision(); got != last {
		t.Errorf("the removed room made revision %d, want still %d", got, last)
	}
	if owner := storedState(t, removed, worldSword, quest.StateOwner); owner != created.PlayerID {
		t.Errorf("in the removed room the longsword is of %q, want still ann", owner)
	}
	if !wt.server.worlds.flush(t.Context(), created.RoomCode) {
		t.Fatal("the world was not written")
	}
	if got := wt.document(created.RoomCode); got != document {
		t.Errorf("after a drop in the removed room the database has %s, want %s", got, document)
	}
}

// AC1.4: no e2e because the page does not show whether a world is awake.
func TestWorld_WrongPassword_StaysAsleep(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, room := wt.create(worldRequest)
	wt.sleep(room)
	saved := wt.document(created.RoomCode)
	wt.take()

	wrong := created
	wrong.RoomPassword = "WRONG"
	assertRefused(t, wt.joinAs(wrong, "ann", false), http.StatusForbidden, errWrongRoomPassword.Error())
	if rooms := wt.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 || wt.document(created.RoomCode) != saved {
		t.Errorf("after a wrong password there are the rooms %v and the document %s, want none and %s", rooms, wt.document(created.RoomCode), saved)
	}
	// Neither letter case matters, as for a room
	right := created
	right.RoomCode, right.RoomPassword = strings.ToLower(created.RoomCode), strings.ToLower(created.RoomPassword)
	if _, woken := wt.wakes(right, "ann"); woken.RoomCode != created.RoomCode {
		t.Errorf("the world woke with the code %q, want %q", woken.RoomCode, created.RoomCode)
	}
	unknown := created
	unknown.RoomCode = "ZZZZZ"
	assertRefused(t, wt.joinAs(unknown, "ann", false), http.StatusNotFound, "Room not found")
}

// AC1.5: no e2e because the draw is random.
func TestRoomCode_NotOfSleepingWorld(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, newWorldGame("yard"), database)
	drawCodes(first.server, "AAAA")
	_, room := first.create(worldRequest)
	first.sleep(room)

	training := worldRequest
	training.TrainingMode = true
	stepped := training
	stepped.Stepped = true
	// On the server that made it, and on the next one
	for name, wt := range map[string]*worldTest{"same server": first, "next server": startWorldServer(t, newWorldGame("yard"), database)} {
		for i, request := range []CreateGameHTTPRequest{worldRequest, training, stepped} {
			if name == "same server" && i == 0 {
				continue // The database belongs to the next server, so no world can be made here
			}
			free := fmt.Sprintf("%c%d", strings.ToUpper(name)[0], i)
			drawn := drawCodes(wt.server, "AAAA", "AAAA", free)
			if created, _ := wt.create(request); created.RoomCode != free || *drawn != 3 {
				t.Errorf("%s: room %d has the code %q after %d draws, want %q after 3", name, i, created.RoomCode, *drawn, free)
			}
			if password := len(mustRoomByCode(t, wt.server, free).Password); (password == 8) != (i == 0) || (password == 4) != (i > 0) {
				t.Errorf("%s: room %d has a password of %d characters, want 8 for a world and else 4", name, i, password)
			}
		}
	}
}

func mustRoomByCode(t *testing.T, s *Server, code string) *GameRoom {
	t.Helper()
	room, exists := s.roomManager.GetGameRoomByCode(code)
	if !exists {
		t.Fatalf("no room has the code %s", code)
	}
	return room
}

// AC1.6: a world that the server does not know how to open stays as it is. no e2e because it needs another map.
func TestWorld_CannotOpen_StaysSaved(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, newWorldGame("yard"), database)
	created, room := first.create(worldRequest)
	ann := first.connect(room, created.PlayerID, created.PlayerToken)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, room, worldSword, quest.StateOwner, created.PlayerID)
	ann.exit()
	first.server.removeInactiveRooms()
	saved := first.document(created.RoomCode)

	refused := func(wt *worldTest, reason string) {
		t.Helper()
		before := wt.document(created.RoomCode)
		assertRefused(t, wt.joinAs(created, "ann", false), http.StatusConflict, "This world cannot be opened: "+reason)
		if after := wt.document(created.RoomCode); after != before {
			t.Errorf("a refused join changed the world from %s to %s", before, after)
		}
		if rooms := wt.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 {
			t.Errorf("a refused join left the rooms %v", rooms)
		}
	}
	refused(startWorldServer(t, newWorldGame("other"), database), `this server does not have its map "yard"`)

	wt := startWorldServer(t, newWorldGame("yard"), database)
	replace := func(from, to string) {
		t.Helper()
		storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = replace(document::text, '%s', '%s')::json`, from, to))
	}
	replace(`"kind":"bow"`, `"kind":"wand"`)
	refused(wt, `this server does not know its item "wand"`)
	replace(`"kind":"wand"`, `"kind":"bow"`)
	replace(`{"version":2,"name"`, `{"version":3,"name"`)
	refused(wt, "it is saved in the unknown format 3")
	// The reason is only for who knows the password
	wrong := created
	wrong.RoomPassword = "WRONG"
	assertRefused(t, wt.joinAs(wrong, "ann", false), http.StatusForbidden, errWrongRoomPassword.Error())
	replace(`"password":`, `"secret":`)
	for _, password := range []string{created.RoomPassword, "WRONG"} {
		unreadable := created
		unreadable.RoomPassword = password
		assertRefused(t, wt.joinAs(unreadable, "ann", false), http.StatusConflict, "This world cannot be opened")
	}
	replace(`"secret":`, `"password":`)
	replace(`{"version":3,"name"`, `{"version":2,"name"`)

	if got := wt.document(created.RoomCode); got != saved {
		t.Fatalf("the test left the document %s, want %s", got, saved)
	}
	back, woken := wt.wakes(created, "ann")
	items := roomItems(t, woken)
	if len(items) != 2 || items[worldSword][quest.StateOwner] != back.PlayerID || items[worldBow][quest.StateOwner] != "" {
		t.Errorf("the world woke with the items %v, want ann's longsword and the bow", items)
	}
}

// A saved world with a zone that no passage leads to is refused, so that what lies there is not lost.
func TestWorld_CannotOpen_ZoneNobodyReaches(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	wt := startWorldServer(t, zonesGame(), database)
	created, yard := wt.create(zonesRequest)
	yard.RemovePlayer(created.PlayerID)
	wt.server.removeInactiveRooms()
	saved := wt.document(created.RoomCode)
	rename := func(from, to string) {
		t.Helper()
		storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = replace(document::text, '"%s":', '"%s":')::json`, from, to))
	}
	rename("field", "island")
	before := wt.document(created.RoomCode)
	if before == saved {
		t.Fatalf("the document %s has no field", saved)
	}
	assertRefused(t, wt.joinAs(created, "Ann", false), http.StatusConflict, `This world cannot be opened: no way leads to its map "island" any more`)
	if after := wt.document(created.RoomCode); after != before {
		t.Errorf("a refused join changed the world from %s to %s", before, after)
	}
	if rooms := wt.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 {
		t.Errorf("a refused join left the rooms %v", rooms)
	}
	rename("island", "field")
	wt.wakes(created, "Ann")
}

// AC1.7: no e2e because the page offers no reset.
func TestWorld_Reset_Refused(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, room := wt.create(worldRequest)
	ann := wt.connect(room, created.PlayerID, created.PlayerToken)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, room, worldSword, quest.StateOwner, created.PlayerID)
	if status, message := wt.doRaw(http.MethodPost, "/api/rooms/"+room.ID+"/reset", created.PlayerToken, nil); status != http.StatusConflict || message != "A world cannot be reset" {
		t.Errorf("a reset got %d %q, want 409 and that a world cannot be reset", status, message)
	}
	if status, _ := wt.doRaw(http.MethodPost, "/api/rooms/"+room.ID+"/reset", "wrong", nil); status == http.StatusConflict {
		t.Error("a reset with a wrong token learns that the room is a world")
	}
	applyEvent(room, roomTick(room))
	if owner := storedState(t, room, worldSword, quest.StateOwner); owner != created.PlayerID {
		t.Errorf("after the refused reset the longsword is of %q, want ann", owner)
	}

	training := worldRequest
	training.TrainingMode = true
	createdTraining, trainingRoom := wt.create(training)
	if status, message := wt.doRaw(http.MethodPost, "/api/rooms/"+trainingRoom.ID+"/reset", createdTraining.PlayerToken, nil); status != http.StatusOK {
		t.Errorf("a reset of a training room got %d %q", status, message)
	}
}

// A woken world counts for the limits of the client that woke it. no e2e because browser tests have no limits.
func TestWorld_WakesWithinTheLimits(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t), WithClientLimits(0))
	request := func(handler http.HandlerFunc, body any, client string) *httptest.ResponseRecorder {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(encoded))
		r.RemoteAddr = client + ":1"
		rr := httptest.NewRecorder()
		handler(rr, r)
		return rr
	}
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(request(wt.server.HandleCreateGame, worldRequest, "203.0.113.1").Body.Bytes(), &created); err != nil || !created.Success {
		t.Fatalf("create: %+v, %v", created, err)
	}
	wt.sleep(mustRoom(t, wt.server, created.RoomID))
	for range MaxOpenRoomsPerClient {
		wt.server.roomManager.AddGameRoom(newRoomWithCode(t, newName("room"), withCreator(wt.server.limits.clientOf(&http.Request{RemoteAddr: "203.0.113.2:1"}))))
	}
	join := JoinGameHTTPRequest{PlayerName: "ann", RoomCode: created.RoomCode, RoomPassword: created.RoomPassword}
	assertRefused(t, request(wt.server.HandleJoinGame, join, "203.0.113.2"), http.StatusTooManyRequests, tooManyOpenRoomsMessage)
	assertStatus(t, request(wt.server.HandleJoinGame, join, "203.0.113.3"), http.StatusOK)
	// Awake it can be joined by everybody
	join.PlayerName = "ben"
	assertStatus(t, request(wt.server.HandleJoinGame, join, "203.0.113.2"), http.StatusOK)

	wt.sleep(mustRoomByCode(t, wt.server, created.RoomCode))
	wt.server.trainingStepAPIEnabled = false
	for len(wt.server.roomManager.GetGameRoomIDs()) < MaxRooms {
		wt.server.roomManager.AddGameRoom(newRoomWithCode(t, newName("room")))
	}
	assertRefused(t, request(wt.server.HandleJoinGame, join, "203.0.113.3"), http.StatusServiceUnavailable, serverFullMessage)
}

// A create whose write the database gets only after the answer leaves no world.
func TestWorld_CreateTooSlow_LeavesNothing(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	proxy := storetest.NewProxy(t, database)
	wt := startWorldServer(t, newWorldGame("yard"), proxy.URL)
	// Prepares the statement, so that the late write is a single message
	_, room := wt.create(worldRequest)
	wt.sleep(room)
	drawCodes(wt.server, "SLOW")
	held, release := proxy.Hold()
	began := time.Now()
	rr := doJSON(t, wt.server.HandleCreateGame, http.MethodPost, "/api/createGame", worldRequest, nil)
	assertRefused(t, rr, http.StatusServiceUnavailable, "The game cannot be saved now, try again later")
	if took := time.Since(began); took < DATABASE_TIMEOUT || took > DATABASE_TIMEOUT+time.Second {
		t.Errorf("the create was refused after %v, want %v", took, DATABASE_TIMEOUT)
	}
	if rooms := wt.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 || held() == 0 {
		t.Errorf("rooms %v, %d bytes held back, want no room and some", rooms, held())
	}
	if !wt.server.worlds.flush(t.Context(), "SLOW") {
		t.Fatal("the world was not deleted")
	}
	release()
	if got := wt.document("SLOW"); got != "0 " {
		t.Errorf("the late write made the world %s", got)
	}
}

// AC2.2: the database is gone for 10 s. no e2e because the browser tests share one deployment. Not parallel:
// it reads the log and counts ticks.
func TestStore_DatabaseGone(t *testing.T) {
	const outage = 10 * time.Second
	database := storetest.NewDatabase(t)
	proxy := storetest.NewProxy(t, database)
	game := newWorldGame("yard")
	game.ticks = new(sync.Map)
	wt := startWorldServer(t, game, proxy.URL)
	created, played := wt.create(worldRequest)
	ann := wt.connect(played, created.PlayerID, created.PlayerToken)
	leftCreated, left := wt.create(worldRequest)
	bob := wt.connect(left, leftCreated.PlayerID, leftCreated.PlayerToken)
	asleepCreated, asleep := wt.create(worldRequest)
	wt.sleep(asleep)
	training := worldRequest
	training.TrainingMode = true
	trainingCreated, trainingRoom := wt.create(training)
	wt.connect(trainingRoom, trainingCreated.PlayerID, trainingCreated.PlayerToken).readOn()

	var logged lockedBuffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	rooms := []*GameRoom{played, left, trainingRoom}
	ticks := func(room *GameRoom) int64 {
		count, _ := game.ticks.Load(room.ID)
		return count.(*atomic.Int64).Load()
	}
	before := make(map[*GameRoom]int64)
	for _, room := range rooms {
		before[room] = ticks(room)
	}
	proxy.Cut()
	gone := time.Now()

	ann.action(types.Action{Type: "pickup"})
	roomState(t, played, worldSword, quest.StateOwner, created.PlayerID)
	bob.action(types.Action{Type: "pickup"})
	roomState(t, left, worldSword, quest.StateOwner, leftCreated.PlayerID)
	bob.exit()
	drawCodes(wt.server, "GONE")
	for _, refused := range []func() *httptest.ResponseRecorder{
		func() *httptest.ResponseRecorder {
			return doJSON(t, wt.server.HandleCreateGame, http.MethodPost, "/api/createGame", worldRequest, nil)
		},
		func() *httptest.ResponseRecorder { return wt.joinAs(asleepCreated, "ann", false) },
	} {
		began := time.Now()
		rr := refused()
		if took := time.Since(began); rr.Code != http.StatusServiceUnavailable || took > DATABASE_TIMEOUT+time.Second {
			t.Errorf("without the database: %d %s after %v, want 503 within %v", rr.Code, rr.Body, took, DATABASE_TIMEOUT)
		}
	}
	// The cleanup finds the room that everybody has left, and has to keep it
	for time.Since(gone) < outage {
		wt.server.removeInactiveRooms()
	}
	if got := len(wt.server.roomManager.GetGameRoomIDs()); got != len(rooms) {
		t.Errorf("%d rooms after the outage, want the %d from before", got, len(rooms))
	}
	seconds := time.Since(gone).Seconds()
	for i, room := range rooms {
		perSecond := float64(ticks(room)-before[room]) / seconds
		if want := float64(time.Second / testTickInterval); perSecond < 0.9*want || perSecond > 1.1*want {
			t.Errorf("room %d had %.1f ticks a second without the database, want %.0f", i, perSecond, want)
		}
	}
	bobAgain, same := wt.wakes(leftCreated, "ann")
	if same != left || roomItems(t, same)[worldSword][quest.StateOwner] != bobAgain.PlayerID {
		t.Error("the room that everybody had left during the outage was not joined with its items")
	}
	proxy.Restore()

	if !wt.server.worlds.flush(t.Context(), "") {
		t.Fatal("not everything was saved after the outage")
	}
	for _, code := range []string{created.RoomCode, leftCreated.RoomCode} {
		if document := wt.document(code); !strings.Contains(document, `"heroes":{"username:ANN":{"version":14,"items":[{"id":"item-4-4"`) {
			t.Errorf("the database has %s, want the longsword held by ann", document)
		}
	}
	if document := wt.document("GONE"); document != "0 " {
		t.Errorf("the refused create left %s", document)
	}
	wt.wakes(asleepCreated, "ann")
	if text := logged.String(); strings.Count(text, "The database cannot be used now") != 1 || strings.Contains(text, "127.0.0.1") || strings.Contains(text, "postgres") {
		t.Errorf("the log of the outage is\n%s\nwant one line about the database, without its address", text)
	}
}

type lockedBuffer struct {
	lock   sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.buffer.Write(p)
}

func (b *lockedBuffer) String() string {
	b.lock.Lock()
	defer b.lock.Unlock()
	return b.buffer.String()
}

// After Shutdown nothing changes any more, and everything from before is saved.
func TestWorld_Shutdown_SavesEverything(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	wt := startWorldServer(t, newWorldGame("yard"), database)
	var created []CreateGameHTTPResponse
	for range 20 {
		c, room := wt.create(worldRequest)
		created = append(created, c)
		applyEvent(room, actionEvent(t, room, c.PlayerID, types.Action{Type: "pickup"}))
		applyEvent(room, roomTick(room))
	}
	if !wt.server.Shutdown(t.Context()) {
		t.Fatal("not everything was saved")
	}
	for _, c := range created {
		if document := wt.document(c.RoomCode); !strings.Contains(document, `"heroes":{"username:ANN":{"version":14,"items":[{"id":"item-4-4"`) {
			t.Errorf("after the shutdown the database has %s, want the longsword held by ann", document)
		}
		room := mustRoom(t, wt.server, c.RoomID)
		applyEvent(room, actionEvent(t, room, c.PlayerID, types.Action{Type: "drop", Target: worldSword}))
		applyEvent(room, roomTick(room))
		if owner := storedState(t, room, worldSword, quest.StateOwner); owner != c.PlayerID {
			t.Errorf("a room changed after the shutdown: the longsword is of %q", owner)
		}
	}
	// Nothing would write a delete of its world any more
	drawCodes(wt.server, "LATE")
	rr := doJSON(t, wt.server.HandleCreateGame, http.MethodPost, "/api/createGame", worldRequest, nil)
	assertStatus(t, rr, http.StatusServiceUnavailable)
	if document := wt.document("LATE"); document != "0 " {
		t.Errorf("a create after the shutdown left the world %s", document)
	}
	if ids := wt.server.roomManager.GetGameRoomIDs(); len(ids) != len(created) || slices.Contains(ids, "") {
		t.Errorf("%d rooms, want no new one after the shutdown", len(ids))
	}
}

// slowStore holds one call of Save or Load back until the test releases it.
type slowStore struct {
	engine.WorldStore
	// saves and loads say which of the calls to come is held back: 1 for the next one
	saves, loads     atomic.Int32
	entered, release chan struct{}
}

func newSlowStore(t *testing.T) *slowStore {
	t.Helper()
	worlds, err := store.Open(t.Context(), storetest.NewDatabase(t), store.OpenTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(worlds.Close)
	return &slowStore{WorldStore: worlds, entered: make(chan struct{}), release: make(chan struct{})}
}

func (s *slowStore) count(calls *atomic.Int32) {
	if calls.Add(-1) == 0 {
		close(s.entered)
		<-s.release
	}
}

func (s *slowStore) Load(ctx context.Context, code string) ([]byte, int64, error) {
	s.count(&s.loads)
	return s.WorldStore.Load(ctx, code)
}

// shutdownDuring makes a request that the store holds back, shuts the server down meanwhile and then lets the
// store go on. It returns the answer, and whether the shutdown has written everything.
func (s *slowStore) shutdownDuring(t *testing.T, server *Server, request func() *httptest.ResponseRecorder) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	await := func(what string, done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting until %s", what)
		}
	}
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- request() }()
	await("the store is asked", s.entered)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ended := make(chan bool, 1)
	go func() { ended <- server.Shutdown(ctx) }()
	await("the shutdown has begun", server.roomManager.stopping)
	select {
	case <-ended:
		t.Error("the shutdown did not wait for the request")
		ended <- false
	case <-time.After(100 * time.Millisecond):
	}
	close(s.release)
	return <-answered, <-ended
}

func (s *slowStore) Save(ctx context.Context, code string, revision int64, document []byte) (bool, error) {
	s.count(&s.saves)
	return s.WorldStore.Save(ctx, code, revision, document)
}

// A create that is under way at a shutdown is refused, and its world, which was just saved, is deleted.
func TestWorld_Shutdown_DuringACreate(t *testing.T) {
	t.Parallel()
	slow := newSlowStore(t)
	st := newGameSIEMTest(t, newWorldGame("yard"), WithWorldStore(slow))
	drawCodes(st.server, "LATE")
	slow.saves.Store(1)
	answer, saved := slow.shutdownDuring(t, st.server, func() *httptest.ResponseRecorder {
		return doJSON(t, st.server.HandleCreateGame, http.MethodPost, "/api/createGame", worldRequest, nil)
	})
	assertStatus(t, answer, http.StatusServiceUnavailable)
	if !saved {
		t.Error("the shutdown did not write everything")
	}
	document, _, err := slow.WorldStore.Load(t.Context(), "LATE")
	if err != nil || document != nil {
		t.Errorf("the refused create left the world %s, %v", document, err)
	}
}

// A join that is waking a world at a shutdown is refused, and the world stays asleep as it was.
func TestWorld_Shutdown_DuringAWake(t *testing.T) {
	t.Parallel()
	slow := newSlowStore(t)
	st := newGameSIEMTest(t, newWorldGame("yard"), WithWorldStore(slow))
	created, room := st.create(worldRequest)
	(&worldTest{siemTest: st}).sleep(room)
	before, revision, err := slow.WorldStore.Load(t.Context(), created.RoomCode)
	if err != nil || before == nil {
		t.Fatalf("the world is saved as %s, %v", before, err)
	}
	// The first one checks the password, and the second one follows once the place for the room is kept
	slow.loads.Store(2)
	answer, saved := slow.shutdownDuring(t, st.server, func() *httptest.ResponseRecorder {
		return st.joinAs(created, "ann", false)
	})
	assertRefused(t, answer, http.StatusServiceUnavailable, "This world cannot be opened now, try again later")
	if !saved {
		t.Error("the shutdown did not end with everything written")
	}
	if ids := st.server.roomManager.GetGameRoomIDs(); len(ids) != 0 {
		t.Errorf("the refused join left the rooms %v", ids)
	}
	after, afterRevision, err := slow.WorldStore.Load(t.Context(), created.RoomCode)
	if err != nil || !bytes.Equal(after, before) || afterRevision != revision {
		t.Errorf("the refused join changed the world from %s to %s, %v", before, after, err)
	}
}
