package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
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
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"

	"github.com/gorilla/websocket"
)

// zoneFiles are three maps of 30x10 cells. In the yard, where worlds begin, a longsword and a bow lie within reach of
// the start at (90, 110). To the right of it, at (410, 110), is the gate to the field, and below that, at (410, 170), the
// way to the den, in which three archers see who comes. Whoever comes through a passage stands 60 px to the right of it. Apart
// from them is the island, with nothing.
func zoneFiles(hasPassages bool) fstest.MapFS {
	rows := func(marks map[[2]int]byte) []byte {
		var layout []byte
		for y := range 10 {
			for x := range 30 {
				cell := byte('.')
				if mark, isMark := marks[[2]int{x, y}]; isMark {
					cell = mark
				} else if x == 0 || y == 0 || x == 29 || y == 9 {
					cell = 'B'
				}
				layout = append(layout, cell)
			}
			layout = append(layout, '\n')
		}
		return layout
	}
	metadata := func(order int, name, prefix, passages string) *fstest.MapFile {
		if !hasPassages {
			passages = ""
		}
		return &fstest.MapFile{Data: fmt.Appendf(nil, `{"map_name": "The %[1]s", "order": %[2]d, "layout_file": "%[1]s.txt", "theme": "%[1]s",
			"view_size": {"x": 30, "y": 10}, "screen_size": {"x": 20, "y": 10}, "spawn_indices": [{"x": 4, "y": 5}], "id_prefix": "%[3]s", "passages": [%[4]s]}`,
			name, order, prefix, passages)}
	}
	passage := func(id string, x, y int, to, toID string) string {
		return fmt.Sprintf(`{"id": %q, "cell": {"x": %d, "y": %d}, "to": {"map": %q, "passage": %q}, "arrival": {"x": %d, "y": %d}}`, id, x, y, to, toID, x+3, y)
	}
	return fstest.MapFS{
		"yard.json":   metadata(1, "yard", "", passage("gate", 20, 5, "field", "back")+","+passage("cave", 20, 8, "den", "out")),
		"yard.txt":    {Data: rows(map[[2]int]byte{{4, 4}: 'L', {4, 6}: 'W', {14, 2}: 'C'})},
		"field.json":  metadata(2, "field", "field", passage("back", 6, 5, "yard", "gate")),
		"field.txt":   {Data: rows(map[[2]int]byte{{20, 5}: 'C', {20, 7}: 'W'})},
		"den.json":    metadata(3, "den", "den", passage("out", 6, 5, "yard", "cave")),
		"den.txt":     {Data: rows(map[[2]int]byte{{18, 3}: 'A', {18, 5}: 'A', {18, 7}: 'A'})},
		"island.json": metadata(4, "island", "", ""),
		"island.txt":  {Data: rows(nil)},
	}
}

func zonesGame() worldGame { return worldGame{maps: game_maps.NewCatalog(zoneFiles(true))} }

const fieldFire = "checkpoint-field-20-5"

var zonesRequest = CreateGameHTTPRequest{PlayerName: "Ann", RoomName: "zones"}

func startZones(t *testing.T, opts ...ServerOption) *siemTest {
	t.Helper()
	st := newGameSIEMTest(t, zonesGame(), opts...)
	removeRooms(t, st.server)
	return st
}

// zone returns the room of a world on a map.
func zone(t *testing.T, room *GameRoom, mapType game_maps.MapType) *GameRoom {
	t.Helper()
	found := room.world.zoneOn(mapType)
	if found == nil {
		t.Fatalf("the world has no zone on %s", mapType)
	}
	return found
}

// movesTo reads a connection up to the message that its player is in another room, and returns it. It fails after a
// minute, as a hero that misses its passage would else hold up all tests until their time is out.
func (c *playerClient) movesTo(room *GameRoom) types.RejoinGameResponse {
	c.t.Helper()
	_ = c.ws.SetReadDeadline(time.Now().Add(time.Minute))
	defer func() { _ = c.ws.SetReadDeadline(time.Time{}) }()
	response := c.rejoinResponse()
	if !response.Success || response.RoomID != room.ID {
		c.t.Fatalf("the client is told of room %s, %v, want %s", response.RoomID, response.Error, room.ID)
	}
	return response
}

// goThrough walks through the passage that a key leads to, into another room, and stands still there.
func (c *playerClient) goThrough(key, playerID string, to *GameRoom) types.RejoinGameResponse {
	c.t.Helper()
	c.key(key, true)
	response := c.movesTo(to)
	c.key(key, false)
	roomState(c.t, to, playerID, constants.StateDx, 0.0)
	return response
}

// walkPastTheGate walks from the start of the yard past the gate to where whoever comes through it sees the hero, but
// has its place for itself.
func (c *playerClient) walkPastTheGate(yard *GameRoom, playerID string) {
	c.t.Helper()
	c.walk(yard, playerID, 100, 50)
	c.walk(yard, playerID, 530, 50)
}

// pace lets the hero of a connection walk to and fro until the test ends, so that each update of its room has it.
// Nothing else can use the connection then.
func (c *playerClient) pace() {
	c.t.Helper()
	stop, stopped := make(chan struct{}), make(chan struct{})
	key := func(key string, isDown bool) {
		_ = c.ws.WriteJSON(types.Message{Type: "Key", Payload: json.RawMessage(fmt.Sprintf(`{"key": %q, "isDown": %v}`, key, isDown))})
	}
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			way := []string{"A", "D"}[i%2]
			key(way, true)
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
			}
			key(way, false)
		}
	}()
	go func() {
		for {
			if _, _, err := c.ws.ReadMessage(); err != nil {
				return
			}
		}
	}()
	c.t.Cleanup(func() {
		close(stop)
		<-stopped
	})
}

// roomsOf returns the maps of the rooms of a world in which a player is, with an object if it plays.
func roomsOf(t *testing.T, w *world, playerID string) []game_maps.MapType {
	t.Helper()
	var found []game_maps.MapType
	for _, zone := range w.zones {
		zone.simLock.Lock()
		_, hasObject := zone.ObjectManager.GetObject(playerID)
		player, inRoom := zone.GetPlayer(playerID)
		if inRoom {
			found = append(found, zone.Map().GetType())
		}
		if hasObject != (inRoom && !player.IsSpectator) {
			t.Errorf("in the %s, %s is a player: %v, and has a hero: %v", zone.Map().GetType(), playerID, inRoom, hasObject)
		}
		zone.simLock.Unlock()
	}
	return found
}

// AC1.1, on the server: a hero goes through a passage and back with all that it has. Its page hears of it, and the others
// in each zone see it come and go. zones.spec.js shows with pages that
// they come and go.
func TestZones_ThereAndBack(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.createKeepingEvents(zonesRequest)
	field := zone(t, yard, "field")
	made := make(map[any]any)
	for _, event := range st.takeEvents(t) {
		if event.name == "adventure_quest.room.created" {
			made[event.attributes["room.id"]] = event.attributes["room.map"]
		}
	}
	if want := map[any]any{yard.ID: "yard", field.ID: "field", zone(t, yard, "den").ID: "den"}; !reflect.DeepEqual(made, want) {
		t.Errorf("the rooms %v were reported, want %v", made, want)
	}
	if yard.Map().GetType() != "yard" || len(yard.world.zones) != 3 {
		t.Fatalf("the world begins on %s with %d zones", yard.Map().GetType(), len(yard.world.zones))
	}
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	st.takeEvents(t)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, yard, "item-4-4", quest.StateOwner, created.PlayerID)

	message := ann.goThrough("D", created.PlayerID, field)
	want := types.RejoinGameResponse{
		Success: true, RoomID: field.ID, RoomName: "zones", RoomCode: created.RoomCode, RoomPassword: created.RoomPassword,
		PlayerName: "Ann", PlayerID: created.PlayerID, MapTheme: "field", Game: "quest", MapSizeX: 600, MapSizeY: 200, Zone: "field", ZoneName: "The field",
	}
	// The page goes on predicting its hero in the new zone
	if message.Moves == nil {
		t.Error("the message has no moves")
	}
	if message.Moves = nil; message != want {
		t.Errorf("the message is %+v, want %+v", message, want)
	}
	update := ann.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool { return update.ObjectStates[created.PlayerID] != nil })
	if update.ObjectStates[fieldFire] == nil && update.ObjectStates["passage-back"] == nil {
		t.Errorf("the full update after it has the objects %v, want those of the field", update.ObjectStates)
	}
	if state := update.ObjectStates["passage-back"]; state["name"] != "The yard" {
		t.Errorf("the passage back is %v, want one named after the yard", state)
	}
	if got := storedState(t, field, "item-4-4", quest.StateOwner); got != created.PlayerID {
		t.Errorf("in the field the longsword is of %v, want ann", got)
	}
	ben.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool {
		_, hero := update.ObjectStates[created.PlayerID]
		_, item := update.ObjectStates["item-4-4"]
		return !hero && !item && update.ObjectStates[joined.PlayerID] != nil
	})
	st.assertEvents(t, siemEvent{"adventure_quest.player.moved", map[string]any{
		"room.id": yard.ID, "to_room.id": field.ID, "room.mode": "free_play", "player.id": created.PlayerID,
	}})
	if master := yard.GameMasterID(); master != joined.PlayerID {
		t.Errorf("the game master of the yard is %q, want ben", master)
	}
	if master := field.GameMasterID(); master != created.PlayerID {
		t.Errorf("the game master of the field is %q, want ann, who is the first there", master)
	}

	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)
	ann.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool { return update.ObjectStates[joined.PlayerID] != nil })
	ann.goThrough("A", created.PlayerID, yard)
	if got := roomsOf(t, yard.world, created.PlayerID); !slices.Equal(got, []game_maps.MapType{"yard"}) {
		t.Errorf("ann is in %v, want the yard alone", got)
	}
	if got := storedState(t, yard, "item-4-4", quest.StateOwner); got != created.PlayerID {
		t.Errorf("back in the yard the longsword is of %v, want ann", got)
	}
}

// The attribute points and the skills of a hero go with it through a passage and back.
func TestZones_KeepPoints(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	yard.world.lock.Lock()
	yard.world.state.Heroes[engine.Owner{Username: "BEN"}] = json.RawMessage(`{"version": 6, "xp": 40}`)
	yard.world.lock.Unlock()
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)

	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.action(types.Action{Type: "raise", Target: "str"})
	ben.action(types.Action{Type: "learn", Target: "vigor"})
	ben.goThrough("D", joined.PlayerID, field)
	roomState(t, field, joined.PlayerID, quest.StateAttributes, "str:1")
	roomState(t, field, joined.PlayerID, quest.StateSkills, "vigor:1")
	ben.action(types.Action{Type: "raise", Target: "con"})
	ben.goThrough("A", joined.PlayerID, yard)
	roomState(t, yard, joined.PlayerID, quest.StateAttributes, "str:1,con:1")
	roomState(t, yard, joined.PlayerID, quest.StateSkills, "vigor:1")
	roomState(t, yard, joined.PlayerID, quest.StateMaxHealth, 110)
}

// AC1.9 of the active skills: a cooldown goes on over a leave and a join that brings the hero into another zone than the
// one that it left, and over a passage before that. no e2e because it needs the times of the server.
func TestZones_KeepCooldowns(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	yard.world.lock.Lock()
	yard.world.state.Heroes[engine.Owner{Username: "BEN"}] = json.RawMessage(`{"version": 9, "xp": 160, "skills": {"bash": 1}}`)
	yard.world.lock.Unlock()
	// The end of the cooldown on the clock of a zone, less its time now
	left := func(room *GameRoom, playerID string) time.Duration {
		t.Helper()
		var endMs int64
		cooldowns, _ := storedState(t, room, playerID, quest.StateCooldowns).(string)
		if _, err := fmt.Sscanf(cooldowns, "bash:%d", &endMs); err != nil {
			t.Fatalf("in the %s the hero has the cooldowns %q", room.Map().GetType(), cooldowns)
		}
		return time.UnixMilli(endMs).Sub(room.clock.Now())
	}
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)
	ben.action(types.Action{Type: "skill", Target: "bash"})
	waitUntil(t, "ben uses Bash", func() bool { return storedState(t, field, joined.PlayerID, quest.StateCooldowns) != "" })

	before, at := left(field, joined.PlayerID), time.Now()
	ben.exit()
	back := joinRoom(t, st.server, created, "ben", false)
	if back.RoomID != yard.ID {
		t.Fatal("ben does not come back to the yard")
	}
	after := left(yard, back.PlayerID)
	if off := before - time.Since(at) - after; after <= 0 || off < -100*time.Millisecond || off > 100*time.Millisecond {
		t.Errorf("back in the yard %v of the cooldown is left, after %v in the field %v ago", after, before, time.Since(at))
	}
}

// AC1.9 of the active skills: the time that a player was away counts for its cooldown. no e2e because it needs a clock
// that the test moves.
func TestWorld_CooldownWhileAway(t *testing.T) {
	t.Parallel()
	room, clock := newClockRoom(t, zonesGame(), "island", nil)
	room.world.lock.Lock()
	room.world.state.Heroes[engine.Owner{Username: "CAT"}] = json.RawMessage(`{"version": 9, "xp": 160, "skills": {"bash": 1}}`)
	room.world.lock.Unlock()
	addPlayer(t, room, "cat")
	applyEvent(room, actionEvent(t, room, "cat", types.Action{Type: "skill", Target: "bash"}))
	tickRoom(room, clock)
	before := storedState(t, room, "cat", quest.StateCooldowns)
	if want := fmt.Sprintf("bash:%d", clock.Now().Add(4*time.Second).UnixMilli()); before != want {
		t.Fatalf("the hero has the cooldowns %q, want %q", before, want)
	}
	if !room.RemovePlayer("cat") {
		t.Fatal("cat did not leave")
	}
	clock.Advance(2 * time.Second)
	addPlayer(t, room, "cat")
	if after := storedState(t, room, "cat", quest.StateCooldowns); after != before {
		t.Errorf("after 2 s away the hero has the cooldowns %q, want %q", after, before)
	}
}

// What a player leaves behind goes to its next join, once, and is forgotten when it does not count any more.
func TestWorld_Keepsake(t *testing.T) {
	t.Parallel()
	room, clock := newClockRoom(t, zonesGame(), "island", nil)
	w := room.world
	ann, ben := engine.Owner{Username: "ANN"}, engine.Owner{Username: "BEN"}
	keepsake := &engine.Keepsake{What: "x", For: 4 * time.Second}
	w.keep(ann, keepsake)
	clock.Advance(3 * time.Second)
	if got, ago := w.takeKeepsake(ann); got != keepsake || ago != 3*time.Second {
		t.Errorf("ann gets %v of %v ago", got, ago)
	}
	if got, _ := w.takeKeepsake(ann); got != nil {
		t.Errorf("ann gets %v again", got)
	}
	w.keep(ann, keepsake)
	clock.Advance(4 * time.Second)
	if got, _ := w.takeKeepsake(ann); got != nil {
		t.Errorf("ann gets %v when it does not count any more", got)
	}
	w.keep(ann, keepsake)
	clock.Advance(4 * time.Second)
	if w.keep(ben, nil); len(w.keepsakes) != 0 {
		t.Errorf("the world keeps %v", w.keepsakes)
	}
	w.keep(ann, keepsake)
	if w.forgetHeroes(); len(w.keepsakes) != 0 {
		t.Errorf("after a reset the world keeps %v", w.keepsakes)
	}
}

// What the zones have saved has a number that grows when a zone saves something else, also without a database, and not with
// what heroes have or with the same again. Whoever reads it gets a copy.
func TestWorld_SavedZones(t *testing.T) {
	t.Parallel()
	room, _ := newClockRoom(t, zonesGame(), "yard", nil, withZones())
	field := zone(t, room, "field")
	zones, first := field.SavedZones()
	if len(zones) != 3 || zones["yard"] == nil || zones["field"] == nil || zones["den"] == nil {
		t.Fatalf("a new world has the saved zones %v, want all three", zones)
	}
	revision := func(changes engine.Changes) int64 {
		room.world.noteChanges("den", changes)
		_, revision := field.SavedZones()
		return revision
	}
	hero := map[engine.Owner]json.RawMessage{{Username: "ANN"}: json.RawMessage(`{}`)}
	if got := revision(engine.Changes{Heroes: hero}); got != first {
		t.Errorf("with a hero the number goes from %d to %d", first, got)
	}
	if got := revision(engine.Changes{Zone: slices.Clone(zones["den"])}); got != first {
		t.Errorf("with the same zone again the number goes from %d to %d", first, got)
	}
	if got := revision(engine.Changes{Zone: json.RawMessage(`{"version":11}`)}); got <= first {
		t.Errorf("with another zone the number goes from %d to %d", first, got)
	}
	delete(zones, "den")
	if again, _ := room.SavedZones(); string(again["den"]) != `{"version":11}` {
		t.Errorf("the den has saved %s", again["den"])
	}
	training, _ := newClockRoom(t, zonesGame(), "yard", &TrainingOptions{Enabled: true})
	if zones, revision := training.SavedZones(); len(zones) != 0 || revision != 0 {
		t.Errorf("a training room has the saved zones %v of number %d, want none", zones, revision)
	}
}

// AC1.3: a key that is let go while the hero is on its way does not go on moving it, and one that is held moves it
// again once the page has sent it again. connection.test.mjs shows that the page sends it.
func TestZones_KeyLetGoOnTheWay(t *testing.T) {
	t.Parallel()
	for _, letGo := range []bool{true, false} {
		st := startZones(t)
		created, yard := st.create(zonesRequest)
		field := zone(t, yard, "field")
		ann := st.connect(yard, created.PlayerID, created.PlayerToken)
		// Nobody can arrive while the test holds this
		field.simLock.Lock()
		ann.key("D", true)
		waitUntil(t, "ann is on her way", func() bool {
			at, settled := yard.world.zoneNow(created.PlayerID)
			return at == nil && settled != nil
		})
		if got := yard.world.memberCount(); got != 1 {
			t.Errorf("%d are in the world while ann is on her way, want 1", got)
		}
		// None of this counts, and none of it gets an error
		if letGo {
			ann.key("D", false)
		} else {
			ann.key("W", true)
		}
		ann.action(types.Action{Type: "pickup"})
		// The answer to this shows that the server has read all of it while she is on her way
		if response := ann.rejoin(yard, &ConnectedPlayer{ID: created.PlayerID, Token: "wrong"}); response.Success {
			t.Error("a wrong token is good")
		}
		field.simLock.Unlock()
		ann.movesTo(field)
		if !letGo {
			ann.key("D", true)
		}
		at := storedFloat(t, field, created.PlayerID, constants.StateX)
		y := storedFloat(t, field, created.PlayerID, constants.StateY)
		if letGo {
			seq := fullUpdate(field).Seq
			waitUntil(t, "time has passed", func() bool { return fullUpdate(field).Seq > seq+20 })
			if x := storedFloat(t, field, created.PlayerID, constants.StateX); x != at {
				t.Errorf("the hero walks on from %v to %v with a key that was let go", at, x)
			}
			continue
		}
		roomState(t, field, created.PlayerID, constants.StateDx, quest.Hero.SpeedPxPerSec)
		waitUntil(t, "the hero walks on", func() bool { return storedFloat(t, field, created.PlayerID, constants.StateX) > at+20 })
		if got := storedFloat(t, field, created.PlayerID, constants.StateY); got != y {
			t.Errorf("the hero is at y = %v, want %v: a key that was pressed on the way counts", got, y)
		}
	}
}

// hurtInDen lets a player go into the den, where the archer hits it, and back. It returns the health that is left.
func hurtInDen(t *testing.T, st *siemTest, yard *GameRoom, client *playerClient, playerID string) int {
	t.Helper()
	den := zone(t, yard, "den")
	health := func(room *GameRoom) int { return storedState(t, room, playerID, constants.StateHealth).(int) }
	client.walk(yard, playerID, 200, 160)
	client.goThrough("D", playerID, den)
	waitUntil(t, "an archer has hit", func() bool { return health(den) < quest.Hero.MaxHealth })
	client.goThrough("A", playerID, yard)
	client.walk(yard, playerID, 510, 110)
	left := health(yard)
	if left <= 0 || left >= quest.Hero.MaxHealth {
		t.Fatalf("the hero comes back with health %d, want some lost", left)
	}
	return left
}

// AC1.6: a connection that is cut at any moment of a passage comes back to the same hero with its health, by the ID of
// either room. After the message of the new room nothing comes from the old one. Who does not come back leaves after 60 s.
// no e2e because the moments are too short for a page.
func TestZones_ConnectionCut(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	// Cat walks to and fro in the yard, so each update of it has her
	catJoined := joinRoom(t, st.server, created, "Cat", false)
	cat := st.connect(yard, catJoined.PlayerID, catJoined.PlayerToken)
	cat.walkPastTheGate(yard, catJoined.PlayerID)
	cat.pace()

	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	health := hurtInDen(t, st, yard, ann, created.PlayerID)
	player := &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}
	random := rand.New(rand.NewSource(1)) //nolint:gosec // G404: the test needs repeatable draws
	at, other := yard, field              // From the arrival on each side the way back is to the left
	// Comes back by the ID of either room, and then is in one room as before
	comeBack := func(what string) *GameRoom {
		t.Helper()
		asked := []*GameRoom{yard, field}[random.Intn(2)]
		ann = dial(t, st.http.URL+"/ws")
		response := ann.rejoin(asked, player)
		if !response.Success || response.PlayerID != created.PlayerID {
			t.Fatalf("%s: the rejoin got %+v", what, response)
		}
		// The server lets go of the key of the lost connection after its answer, and until then the hero may go through
		// the passage. The refusal of a wrong token shows that the server is done with the rejoin.
		ann.send("RejoinGame", types.RejoinGameRequest{RoomID: asked.ID, PlayerID: player.ID, PlayerToken: "wrong"})
		for next := ann.rejoinResponse(); next.Success; next = ann.rejoinResponse() {
			response = next
		}
		var now *GameRoom
		waitUntil(t, "ann is in a room", func() bool {
			now, _ = yard.world.zoneNow(created.PlayerID)
			return now != nil
		})
		if now.ID != response.RoomID {
			response = ann.movesTo(now)
		}
		in := yard
		if response.RoomID == field.ID {
			in = field
		}
		if response.RoomID != in.ID {
			t.Fatalf("%s: the player is in an unknown room %s", what, response.RoomID)
		}
		if got := roomsOf(t, yard.world, created.PlayerID); !slices.Equal(got, []game_maps.MapType{in.Map().GetType()}) {
			t.Fatalf("%s: the player is in %v, and was told of the %s", what, got, in.Map().GetType())
		}
		if got := storedState(t, in, created.PlayerID, constants.StateHealth); got != health {
			t.Fatalf("%s: the hero has health %v, want %d", what, got, health)
		}
		roomState(t, in, created.PlayerID, constants.StateDx, 0.0)
		return in
	}
	lost := func() {
		_ = ann.ws.Close()
		waitUntil(t, "the connection is lost", func() bool {
			st.server.serverLock.Lock()
			defer st.server.serverLock.Unlock()
			return !st.server.isConnectedLocked(yard.world, created.PlayerID)
		})
	}
	onHerWay := func() bool {
		in, settled := yard.world.zoneNow(created.PlayerID)
		return in == nil && settled != nil
	}

	// Each phase of the passage, there and back: before it, on the way, and after the message of the new room
	for range 2 {
		lost()
		if in := comeBack("before"); in != at {
			t.Fatalf("cut before the passage, the player is in the %s", in.Map().GetType())
		}
		other.simLock.Lock()
		ann.key("A", true)
		waitUntil(t, "ann is on her way", onHerWay)
		lost()
		other.simLock.Unlock()
		if in := comeBack("on the way"); in != other {
			t.Fatalf("cut on the way, the player is in the %s", in.Map().GetType())
		}
		at, other = other, at
	}
	for range 2 {
		ann.key("A", true)
		ann.movesTo(other)
		lost()
		if in := comeBack("after the message"); in != other {
			t.Fatalf("cut after the message, the player is in the %s", in.Map().GetType())
		}
		at, other = other, at
	}

	// And at random moments
	for round := range 40 {
		// From somewhere on the way to shortly after the arrival
		x := storedFloat(t, at, created.PlayerID, constants.StateX)
		passage := 410.0
		if at == field {
			passage = 130
		}
		way := max(0, max(x-passage, passage-x)-quest.PassageTouchPx)
		reaches := time.Duration(way / quest.Hero.SpeedPxPerSec * float64(time.Second))
		cut := time.Now().Add(max(0, reaches+time.Duration(random.Intn(120)-60)*time.Millisecond))
		ann.key("A", true)
		// All that comes until the cut, and the order of it
		_ = ann.ws.SetReadDeadline(cut)
		told := at
		for {
			var msg types.Message
			if err := ann.ws.ReadJSON(&msg); err != nil {
				break
			}
			switch msg.Type {
			case "RejoinGameResponse":
				var response types.RejoinGameResponse
				if err := json.Unmarshal(msg.Payload, &response); err != nil || response.RoomID != other.ID {
					t.Fatalf("round %d: the message is %s, want one of the other room", round, msg.Payload)
				}
				told = other
			case "GameState":
				var update types.GameUpdate
				if err := json.Unmarshal(msg.Payload, &update); err != nil {
					t.Fatal(err)
				}
				if _, hasCat := update.ObjectStates[catJoined.PlayerID]; hasCat && told == field {
					t.Fatalf("round %d: an update of the yard comes after the message of the field", round)
				}
				if _, hasFire := update.ObjectStates[fieldFire]; hasFire && told == yard {
					t.Fatalf("round %d: an update of the field comes before its message or after that of the yard", round)
				}
			}
		}
		_ = ann.ws.Close()

		if in := comeBack(fmt.Sprintf("round %d", round)); in == other {
			at, other = other, at
		}
	}

	// Cut for good, and lost on the way: the minute begins with the arrival at the latest, and then the name is free
	other.simLock.Lock()
	ann.key("A", true)
	waitUntil(t, "ann is on her way", onHerWay)
	lost()
	other.simLock.Unlock()
	waitUntil(t, "ann has arrived", func() bool { return len(roomsOf(t, yard.world, created.PlayerID)) == 1 })
	later := func(d time.Duration) {
		began := time.Now()
		yard.world.lock.Lock()
		yard.world.now = func() time.Time { return began.Add(d) }
		yard.world.lock.Unlock()
		st.server.checkLostPlayers()
	}
	later(LOST_PLAYER_TIMEOUT - 5*time.Second)
	if got := roomsOf(t, yard.world, created.PlayerID); len(got) != 1 {
		t.Fatalf("before 60 s ann is in %v, want one room", got)
	}
	later(LOST_PLAYER_TIMEOUT + time.Second)
	if got := roomsOf(t, yard.world, created.PlayerID); len(got) != 0 || yard.world.isMember(created.PlayerID) {
		t.Errorf("after 60 s ann is still in %v", got)
	}
	if rr := st.joinAs(created, "ann", false); rr.Code != http.StatusOK {
		t.Errorf("the name is not free: %d %s", rr.Code, rr.Body)
	}
}

// AC1.6: after the message of the new room no update of the old one comes, in either direction. In each zone somebody walks
// to and fro, so that every update of it has something that is only there. no e2e because the page does not tell the
// updates apart.
func TestZones_NoUpdateOfTheOldRoom(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	stays := make(map[*GameRoom]string)
	for name, room := range map[string]*GameRoom{"Cat": yard, "Dan": field} {
		joined := joinRoom(t, st.server, created, name, false)
		client := st.connect(yard, joined.PlayerID, joined.PlayerToken)
		if room == field {
			client.walk(yard, joined.PlayerID, 200, 110)
			client.goThrough("D", joined.PlayerID, field)
			// Off the row of ann, who would be pushed past the passage if she bumped into him
			client.walk(field, joined.PlayerID, 300, 50)
		} else {
			client.walkPastTheGate(yard, joined.PlayerID)
		}
		client.pace()
		stays[room] = joined.PlayerID
	}
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	key := "D"
	for round := range 6 {
		from, to := yard, field
		if round%2 == 1 {
			from, to = field, yard
		}
		ann.key(key, true)
		ann.movesTo(to)
		ann.key(key, false)
		key = "A" // From the arrival on each side the way back is to the left
		_ = ann.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		for seen := 0; seen < 25; {
			var msg types.Message
			if err := ann.ws.ReadJSON(&msg); err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
			if msg.Type != "GameState" {
				continue
			}
			var update types.GameUpdate
			if err := json.Unmarshal(msg.Payload, &update); err != nil {
				t.Fatal(err)
			}
			if _, isOld := update.ObjectStates[stays[from]]; isOld {
				t.Fatalf("round %d: an update of the %s comes after the message of the %s", round, from.Map().GetType(), to.Map().GetType())
			}
			if _, isNew := update.ObjectStates[stays[to]]; isNew {
				seen++
			}
		}
		_ = ann.ws.SetReadDeadline(time.Time{})
	}
}

// AC1.7: a rejoin with a wrong token, or to a world that the player is not in, is refused as in a world of one room, also
// while the player is on its way, for whom it does not wait then. no e2e because a page has the right token.
func TestZones_RejoinRefused(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	otherCreated, elsewhere := st.create(CreateGameHTTPRequest{PlayerName: "Ben", RoomName: "other"})
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)

	refused := func(what string) {
		t.Helper()
		for name, tt := range map[string]struct {
			room          *GameRoom
			player, token string
			want          error
		}{
			"wrong token":         {yard, created.PlayerID, "wrong", errInvalidPlayerToken},
			"no token":            {field, created.PlayerID, "", errInvalidPlayerToken},
			"token of another":    {field, created.PlayerID, otherCreated.PlayerToken, errInvalidPlayerToken},
			"another world":       {elsewhere, created.PlayerID, created.PlayerToken, errPlayerNotFound},
			"zone of another":     {zone(t, elsewhere, "field"), created.PlayerID, created.PlayerToken, errPlayerNotFound},
			"nobody":              {field, "nobody", created.PlayerToken, errPlayerNotFound},
			"a player from there": {field, otherCreated.PlayerID, otherCreated.PlayerToken, errPlayerNotFound},
		} {
			client := dial(t, st.http.URL+"/ws")
			_ = client.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
			got := client.rejoin(tt.room, &ConnectedPlayer{ID: tt.player, Token: tt.token})
			if want := (types.RejoinGameResponse{Error: tt.want.Error()}); got != want {
				t.Errorf("%s, %s: the answer is %+v, want %+v", what, name, got, want)
			}
		}
	}
	refused("in the yard")
	field.simLock.Lock()
	ann.key("D", true)
	waitUntil(t, "ann is on her way", func() bool {
		at, settled := yard.world.zoneNow(created.PlayerID)
		return at == nil && settled != nil
	})
	refused("on the way")
	// The right one waits, and gets the room of the arrival
	waiting := dial(t, st.http.URL+"/ws")
	waiting.send("RejoinGame", types.RejoinGameRequest{RoomID: yard.ID, PlayerID: created.PlayerID, PlayerToken: created.PlayerToken})
	field.simLock.Unlock()
	waiting.movesTo(field)
	refused("in the field")

	// Over HTTP the token is good for the zone that the player is in
	for room, want := range map[*GameRoom]int{field: http.StatusOK, yard: http.StatusForbidden} {
		status, _ := st.do(siemRequest{http.MethodGet, "/api/rooms/" + room.ID + "/state", map[string]string{"X-Player-Token": created.PlayerToken}, nil})
		if status != want {
			t.Errorf("the state of the %s has status %d, want %d", room.Map().GetType(), status, want)
		}
	}
}

// An exit on the way counts after the arrival.
func TestZones_ExitOnTheWay(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	field.simLock.Lock()
	ann.key("D", true)
	waitUntil(t, "ann is on her way", func() bool {
		at, settled := yard.world.zoneNow(created.PlayerID)
		return at == nil && settled != nil
	})
	ann.send("ExitGame", types.ExitGameRequest{})
	field.simLock.Unlock()
	waitUntil(t, "ann has left the world", func() bool { return !yard.world.isMember(created.PlayerID) })
	if got := roomsOf(t, yard.world, created.PlayerID); len(got) != 0 {
		t.Errorf("ann is still in %v", got)
	}
}

// A hero that dies in one zone comes back at its checkpoint in another, and one without a checkpoint at the start of
// the first zone.
func TestZones_TheDeadReturn(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	den, field := zone(t, yard, "den"), zone(t, yard, "field")
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	for _, touches := range []bool{false, true} {
		want, near, x, key := yard, 90.0, 200.0, "D"
		if touches {
			want, near, x, key = field, 410, 510, "A"
			ann.goThrough("D", created.PlayerID, field)
			ann.walk(field, created.PlayerID, 410, 110)
			roomState(t, field, created.PlayerID, quest.StateCheckpoint, fieldFire)
			ann.goThrough("A", created.PlayerID, yard)
		}
		ann.walk(yard, created.PlayerID, x, 160)
		ann.goThrough(key, created.PlayerID, den)
		ann.movesTo(want)
		if isDead(t, want, created.PlayerID) || storedState(t, want, created.PlayerID, constants.StateHealth) != quest.Hero.MaxHealth {
			t.Errorf("with a checkpoint: %v: the hero does not come back alive and unhurt", touches)
		}
		if x := storedFloat(t, want, created.PlayerID, constants.StateX); x < near-50 || x > near+50 {
			t.Errorf("with a checkpoint: %v: the hero comes back at x = %v, want near %v", touches, x, near)
		}
		deaths := map[bool]float64{false: 1, true: 2}[touches]
		if got := want.Stats()[created.PlayerID]["deaths"]; got != deaths {
			t.Errorf("with a checkpoint: %v: %v deaths are counted, want %v", touches, got, deaths)
		}
	}
}

// AC1.8: a training room and a stepped room are one zone, and play on a map with passages as on one without, also with a
// hero on a passage. no e2e because no page shows such a room.
func TestPassage_TrainingRoom(t *testing.T) {
	t.Parallel()
	play := func(hasPassages bool) []map[string]map[string]any {
		server := NewServer(worldGame{maps: game_maps.NewCatalog(zoneFiles(hasPassages))}, WithTrainingStepAPI(true))
		created := createSteppedRoomOn(t, server, "yard", new(int64))
		room := mustRoom(t, server, created.RoomID)
		if len(room.world.zones) != 1 || len(room.Passages()) != 0 {
			t.Fatalf("a stepped room has %d zones and %d passages", len(room.world.zones), len(room.Passages()))
		}
		// The ID is another one in each room
		var states []map[string]map[string]any
		touched := 0
		pressKey(t, room, created.PlayerID, "D")
		for range 150 {
			room.stepClock.Advance(DefaultTickInterval)
			result := applyEvent(room, roomTick(room))
			if len(result.Departures) != 0 {
				t.Fatalf("a hero is to leave a stepped room: %+v", result.Departures)
			}
			state := room.GetAllGameObjectStates()
			hero := state[created.PlayerID]
			delete(state, created.PlayerID)
			delete(hero, constants.StateID)
			state["ann"] = hero
			states = append(states, state)
			if x := hero[constants.StateX].(float64); x > 390 && x < 430 {
				touched++
			}
		}
		if touched < 5 {
			t.Fatalf("the hero was at the passage for %d ticks", touched)
		}
		return states
	}
	with, without := play(true), play(false)
	for i := range with {
		if !reflect.DeepEqual(with[i], without[i]) {
			t.Fatalf("tick %d: with passages the states are\n%v\nand without\n%v", i, with[i], without[i])
		}
	}
	st := startZones(t)
	if _, room := st.create(CreateGameHTTPRequest{PlayerName: "ann", RoomName: "r", MapType: "yard", TrainingMode: true}); len(room.world.zones) != 1 || len(room.Passages()) != 0 {
		t.Errorf("a training room has %d zones and %d passages", len(room.world.zones), len(room.Passages()))
	}
}

// AC2.4: a world has one list of who is in it. no e2e because it is about races and 17 players.
func TestZones_OneRoster(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	den := zone(t, yard, "den")
	field := zone(t, yard, "field")
	first := joinRoom(t, st.server, created, "Ben", false)
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, yard, "item-4-4", quest.StateOwner, created.PlayerID)
	ann.goThrough("D", created.PlayerID, field)

	// Connected in the field, her name is taken for whoever comes to the yard
	assertRefused(t, st.joinAs(created, " ANN ", false), http.StatusConflict, "Ann is playing in this game")

	// Without a connection her place is taken by one of five who come at once, with what she had
	ann.disconnect(field, created.PlayerID)
	answers := make([]*httptest.ResponseRecorder, 5)
	runConcurrently(len(answers), func(i int) { answers[i] = st.joinAs(created, "ann", false) })
	var won []JoinGameHTTPResponse
	for _, answer := range answers {
		if answer.Code == http.StatusOK {
			won = append(won, decodeJoin(t, answer))
		} else if answer.Code != http.StatusConflict {
			t.Errorf("a join got %d %s", answer.Code, answer.Body)
		}
	}
	if len(won) != 1 {
		t.Fatalf("%d of 5 joins at once got the name, want 1", len(won))
	}
	if won[0].RoomID != yard.ID {
		t.Errorf("without a checkpoint she comes back to room %s, want the yard", won[0].RoomID)
	}
	if got := storedState(t, yard, "item-4-4", quest.StateOwner); got != won[0].PlayerID {
		t.Errorf("the longsword is of %v, want hers", got)
	}
	if got := roomsOf(t, yard.world, created.PlayerID); len(got) != 0 {
		t.Errorf("the hero before is still in %v", got)
	}
	if _, err := field.claimConnection(created.PlayerID, created.PlayerToken, ""); !errors.Is(err, errPlayerNotFound) {
		t.Errorf("the token before gets %v", err)
	}
	gone := dial(t, st.http.URL+"/ws")
	if response := gone.rejoin(field, &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}); response.Success {
		t.Error("the token before is still good")
	}
	if objects := objectsOfType(field, quest.ObjectTypeHero); len(objects) != 0 {
		t.Errorf("%d heroes are in the field", len(objects))
	}

	// 16 in all zones together. One of them is in the field, and one on the way to the den
	for i := yard.world.memberCount(); i < MaxRoomPlayers; i++ {
		joinRoom(t, st.server, created, fmt.Sprintf("p%d", i), false)
	}
	ben := st.connect(yard, first.PlayerID, first.PlayerToken)
	again := st.connect(yard, won[0].PlayerID, won[0].PlayerToken)
	again.walk(yard, won[0].PlayerID, 200, 110)
	again.goThrough("D", won[0].PlayerID, field)
	ben.walk(yard, first.PlayerID, 200, 160)
	den.simLock.Lock()
	ben.key("D", true)
	waitUntil(t, "ben is on his way", func() bool {
		at, settled := yard.world.zoneNow(first.PlayerID)
		return at == nil && settled != nil
	})
	assertRefused(t, st.joinAs(created, "one too many", false), http.StatusConflict, roomFullMessage)
	assertRefused(t, st.joinAs(created, "ben", false), http.StatusConflict, "Ben is playing in this game")
	den.simLock.Unlock()
	ben.movesTo(den)
	assertRefused(t, st.joinAs(created, "one too many", false), http.StatusConflict, roomFullMessage)
}

// A player that exits on one connection is gone from its other one too, which goes on seeing the zone.
func TestZones_ExitWithTwoConnections(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	joined := joinRoom(t, st.server, created, "Ben", false)
	st.connect(yard, joined.PlayerID, joined.PlayerToken)
	other := st.connect(yard, created.PlayerID, created.PlayerToken)
	st.connect(yard, created.PlayerID, created.PlayerToken).exit()
	other.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool {
		return update.ObjectStates[joined.PlayerID] != nil && update.ObjectStates[created.PlayerID] == nil
	})
}

// Those in the zone that a hero was in see it go when somebody takes its name and comes into another zone.
func TestZones_TakenFromAnotherZone(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	ann.goThrough("D", created.PlayerID, field)
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)

	ann.disconnect(field, created.PlayerID)
	again := joinRoom(t, st.server, created, "Ann", false)
	if again.RoomID != yard.ID {
		t.Fatalf("ann comes back to room %s, want the yard", again.RoomID)
	}
	ben.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool {
		return update.ObjectStates[joined.PlayerID] != nil && update.ObjectStates[created.PlayerID] == nil
	})
}

// Somebody can take the place of a player that has lost its connection and is on its way, and then the hero is there
// once.
func TestZones_TakenOverOnTheWay(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	w := yard.world
	// The creator never connects, and its 10 s are over
	w.lock.Lock()
	w.members[created.PlayerID].player.lostConnectionAt = time.Now().Add(-NAME_CONNECT_TIMEOUT)
	w.lock.Unlock()
	pickUp := actionEvent(t, yard, created.PlayerID, types.Action{Type: "pickup"})
	applyEvent(yard, pickUp)
	roomState(t, yard, "item-4-4", quest.StateOwner, created.PlayerID)

	// Nobody can arrive while the test holds this
	field.simLock.Lock()
	pressKey(t, yard, created.PlayerID, "D")
	var settled <-chan struct{}
	waitUntil(t, "ann is on her way", func() bool {
		var at *GameRoom
		at, settled = w.zoneNow(created.PlayerID)
		return at == nil && settled != nil
	})
	joined := make(chan *httptest.ResponseRecorder, 1)
	go func() { joined <- st.joinAs(created, "ann", false) }()
	waitUntil(t, "her place is taken", func() bool { return !w.isMember(created.PlayerID) })
	field.simLock.Unlock()

	next := decodeJoin(t, <-joined)
	<-settled // The way of the hero before has ended too
	if got := roomsOf(t, w, created.PlayerID); len(got) != 0 {
		t.Errorf("the hero before is in %v", got)
	}
	if got := roomsOf(t, w, next.PlayerID); !slices.Equal(got, []game_maps.MapType{"yard"}) {
		t.Errorf("the hero is in %v, want the yard", got)
	}
	roomState(t, yard, "item-4-4", quest.StateOwner, next.PlayerID)
	if _, inField := roomItems(t, field)["item-4-4"]; inField {
		t.Error("the longsword is in the field too")
	}
}

// Who joins comes into the zone of its checkpoint, and into the first one before it has one.
func TestZones_JoinWhere(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	ann.goThrough("D", created.PlayerID, field)
	ann.walk(field, created.PlayerID, 410, 110)
	roomState(t, field, created.PlayerID, quest.StateCheckpoint, fieldFire)
	ann.goThrough("A", created.PlayerID, yard)
	ann.exit()
	back := joinRoom(t, st.server, created, "ann", false)
	if back.RoomID != field.ID {
		t.Error("ann does not come back to the zone of her checkpoint")
	}
	if x := storedFloat(t, field, back.PlayerID, constants.StateX); x < 360 || x > 460 {
		t.Errorf("ann comes back at x = %v, want at the fire", x)
	}
	if joined := joinRoom(t, st.server, created, "new", false); joined.RoomID != yard.ID {
		t.Error("a new hero does not begin in the yard")
	}
}

// AC2.6: a world counts as one room for the limits, whatever zones it has. no e2e because it takes 50 worlds.
func TestZones_WithinTheLimits(t *testing.T) {
	t.Parallel()
	st := startZones(t, WithClientLimits(1), WithTrainingStepAPI(false))
	clock := simclock.NewManualClock()
	st.server.limits.now = clock.Now
	request := func(client string) *httptest.ResponseRecorder {
		return doJSON(t, st.http.Config.Handler.ServeHTTP, http.MethodPost, "/api/createGame", zonesRequest, map[string]string{"X-Forwarded-For": client})
	}
	var first *httptest.ResponseRecorder
	for i := range MaxOpenRoomsPerClient {
		rr := request("192.0.2.1")
		if rr.Code != http.StatusOK {
			t.Fatalf("world %d of a client got %d %s", i+1, rr.Code, rr.Body)
		}
		clock.Advance(time.Minute) // Past the limit of how often
		first = cmp.Or(first, rr)
	}
	if rr := request("192.0.2.1"); rr.Code != http.StatusTooManyRequests {
		t.Errorf("world %d of a client got %d %s, want it refused", MaxOpenRoomsPerClient+1, rr.Code, rr.Body)
	}
	// Going through a passage opens nothing that the limits stop, and frees nothing
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(first.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	yard, _ := st.server.roomManager.GetGameRoom(created.RoomID)
	field := zone(t, yard, "field")
	st.connect(yard, created.PlayerID, created.PlayerToken).goThrough("D", created.PlayerID, field)
	if got := roomsOf(t, yard.world, created.PlayerID); !slices.Equal(got, []game_maps.MapType{"field"}) {
		t.Errorf("with %d worlds of its client the hero is in %v, want the field", MaxOpenRoomsPerClient, got)
	}
	clock.Advance(time.Minute)
	if rr := request("192.0.2.1"); rr.Code != http.StatusTooManyRequests {
		t.Errorf("after a passage world %d of a client got %d %s, want it refused", MaxOpenRoomsPerClient+1, rr.Code, rr.Body)
	}
	for i := MaxOpenRoomsPerClient; i < MaxRooms; i++ {
		if rr := request(fmt.Sprintf("198.51.100.%d", i)); rr.Code != http.StatusOK {
			t.Fatalf("world %d of the server got %d %s", i+1, rr.Code, rr.Body)
		}
	}
	if got := len(st.server.roomManager.GetGameRoomIDs()); got != 3*MaxRooms {
		t.Errorf("the server has %d rooms, want %d worlds of 3", got, MaxRooms)
	}
	if rr := request("203.0.113.1"); rr.Code != http.StatusServiceUnavailable {
		t.Errorf("world %d of the server got %d, want it refused", MaxRooms+1, rr.Code)
	}
}

// A name that the game master of one zone gives the world is that of every zone, and each zone has a game master of its
// own. zones.spec.js has it with two pages.
func TestZones_Rename(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	joined := joinRoom(t, st.server, created, "Ben", false)
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)
	if changed, err := yard.rename(joined.PlayerID, "stolen"); changed || err == nil {
		t.Error("the game master of the field renames the world from the yard")
	}
	status, body := st.do(siemRequest{http.MethodPut, "/api/rooms/" + field.ID + "/settings", map[string]string{"X-Player-Token": joined.PlayerToken}, map[string]string{"roomName": "New name"}})
	if status != http.StatusOK {
		t.Fatalf("the rename got %d %s", status, body)
	}
	for _, client := range []*playerClient{ann, ben} {
		client.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool {
			return update.Settings != nil && update.Settings.RoomName == "New name"
		})
	}
}

// A reset puts back on the map what a hero who is away has, and forgets its weapon and its checkpoint, so its name comes
// back with nothing. A world of several zones is not reset, so this one has no passages.
func TestReset_ForgetsTheAway(t *testing.T) {
	t.Parallel()
	st := newGameSIEMTest(t, worldGame{maps: game_maps.NewCatalog(zoneFiles(false))})
	created, yard := st.create(zonesRequest)
	const sword = "item-4-4"
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, yard, sword, quest.StateOwner, created.PlayerID)
	ann.walk(yard, created.PlayerID, 290, 110)
	ann.walk(yard, created.PlayerID, 290, 50)
	roomState(t, yard, created.PlayerID, quest.StateCheckpoint, yardFire)
	ann.action(types.Action{Type: "equip", Target: sword})
	roomState(t, yard, created.PlayerID, quest.StateEquipped, sword)
	ann.exit()

	yard.Reset()
	again := joinRoom(t, st.server, created, "Ann", false)
	if got := storedState(t, yard, sword, quest.StateOwner); got != "" {
		t.Errorf("after the reset the longsword is of %q, want nobody", got)
	}
	if got := storedState(t, yard, again.PlayerID, quest.StateEquipped); got != "" {
		t.Errorf("after the reset ann holds %q, want nothing", got)
	}
	if got := storedState(t, yard, again.PlayerID, quest.StateCheckpoint); got != "" {
		t.Errorf("after the reset ann has the checkpoint %q, want none", got)
	}
	if items := roomItems(t, yard); len(items) != 2 {
		t.Errorf("after the reset the items are %v, want the two of the map", items)
	}
}

// A world of several zones is not reset over HTTP, with or without a database.
func TestZones_ResetRefused(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	status, message := st.do(siemRequest{http.MethodPost, "/api/rooms/" + yard.ID + "/reset", map[string]string{"X-Player-Token": created.PlayerToken}, nil})
	if status != http.StatusConflict || message != "A world cannot be reset" {
		t.Errorf("the reset got %d %q", status, message)
	}
}

// AC2.1: a world sleeps and wakes with all of its zones, on another server: what lies on the ground of each, and what
// each hero has with the zone of its checkpoint. no e2e because the browser tests share one server.
func TestWorld_ZonesSleepAndWake(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, zonesGame(), database)
	created, yard := first.create(zonesRequest)
	field := zone(t, yard, "field")
	const sword, bow, fieldBow = "item-4-4", "item-4-6", "item-field-20-7"
	ann := first.connect(yard, created.PlayerID, created.PlayerToken)
	// Ann drops the bow of the yard in the field, brings that of the field to the yard, and touches the fire of the yard
	// with the longsword in hand
	for _, id := range []string{sword, bow} {
		ann.action(types.Action{Type: "pickup"})
		roomState(t, yard, id, quest.StateOwner, created.PlayerID)
	}
	ann.goThrough("D", created.PlayerID, field)
	ann.walk(field, created.PlayerID, 300, 110)
	ann.action(types.Action{Type: "drop", Target: bow})
	roomState(t, field, bow, quest.StateOwner, "")
	ann.walk(field, created.PlayerID, 410, 145)
	ann.action(types.Action{Type: "pickup"})
	roomState(t, field, fieldBow, quest.StateOwner, created.PlayerID)
	ann.walk(field, created.PlayerID, 200, 110)
	ann.goThrough("A", created.PlayerID, yard)
	ann.action(types.Action{Type: "drop", Target: fieldBow})
	roomState(t, yard, fieldBow, quest.StateOwner, "")
	ann.walk(yard, created.PlayerID, 470, 50)
	ann.walk(yard, created.PlayerID, 300, 50)
	ann.action(types.Action{Type: "equip", Target: sword})
	roomState(t, yard, created.PlayerID, quest.StateEquipped, sword)
	roomState(t, yard, created.PlayerID, quest.StateCheckpoint, yardFire)
	lies := func(room *GameRoom, id string) [2]float64 {
		return [2]float64{storedFloat(t, room, id, constants.StateX), storedFloat(t, room, id, constants.StateY)}
	}
	bowAt, fieldBowAt := lies(field, bow), lies(yard, fieldBow)

	// The zones close together, when nobody is in any
	joined := joinRoom(t, first.server, created, "Ben", false)
	ann.exit()
	first.server.removeInactiveRooms()
	if _, exists := first.server.GetRoom(field.ID); !exists {
		t.Fatal("the field is gone while ben is in the yard")
	}
	yard.RemovePlayer(joined.PlayerID)
	first.server.removeInactiveRooms()
	if rooms := first.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 {
		t.Fatalf("the rooms %v are there with nobody in any", rooms)
	}

	second := startWorldServer(t, zonesGame(), database)
	back, woken := second.wakes(created, "ann")
	if rooms := second.server.roomManager.GetGameRoomIDs(); len(rooms) != 3 || woken.Map().GetType() != "yard" || back.MapType != "yard" {
		t.Errorf("ann wakes %d rooms and is in the %s, and the answer has the map %q, want 3 and the yard", len(rooms), woken.Map().GetType(), back.MapType)
	}
	roomState(t, woken, back.PlayerID, quest.StateCheckpoint, yardFire)
	roomState(t, woken, back.PlayerID, quest.StateEquipped, sword)
	if x := storedFloat(t, woken, back.PlayerID, constants.StateX); x < 240 || x > 340 {
		t.Errorf("ann comes back at x = %v, want at the fire at 290", x)
	}
	wokenField := zone(t, woken, "field")
	if yardItems, fieldItems := roomItems(t, woken), roomItems(t, wokenField); len(yardItems) != 2 || len(fieldItems) != 1 || yardItems[sword][quest.StateOwner] != back.PlayerID {
		t.Errorf("the yard has the items %v and the field %v", yardItems, fieldItems)
	}
	if got := lies(wokenField, bow); got != bowAt {
		t.Errorf("the bow lies at %v in the field, want %v", got, bowAt)
	}
	if got := lies(woken, fieldBow); got != fieldBowAt {
		t.Errorf("the bow of the field lies at %v in the yard, want %v", got, fieldBowAt)
	}
}

// AC1.2 of #66: a gate that a hero has opened is open after everybody has left, the server has been restarted and a player
// has come back, who walks through it. no e2e because the browser tests share one server.
func TestWorld_GateStaysOpen(t *testing.T) {
	t.Parallel()
	const gate = "gate-hall"
	// The start is at (90, 90), and to the right of it a wall in the column from x = 200 to 220 with the gate in it
	game := worldGame{maps: game_maps.NewCatalog(fstest.MapFS{
		"yard.json": {Data: []byte(`{"map_name": "The yard", "layout_file": "yard.txt", "theme": "vale", "view_size": {"x": 20, "y": 9},
			"spawn_indices": [{"x": 4, "y": 4}],
			"gates": [{"id": "hall", "cells": [{"x": 10, "y": 3}, {"x": 10, "y": 4}, {"x": 10, "y": 5}], "lever": {"x": 8, "y": 4}}]}`)},
		"yard.txt": {Data: []byte(strings.Join([]string{
			"BBBBBBBBBBBBBBBBBBBB",
			"B.........B........B",
			"B.........B........B",
			"B..................B",
			"B..................B",
			"B..................B",
			"B.........B........B",
			"B.........B........B",
			"BBBBBBBBBBBBBBBBBBBB",
		}, "\n"))},
	})}
	database := storetest.NewDatabase(t)
	first := startWorldServer(t, game, database)
	created, yard := first.create(worldRequest)
	roomState(t, yard, gate, quest.StateOpen, false)
	ann := first.connect(yard, created.PlayerID, created.PlayerToken)
	ann.walk(yard, created.PlayerID, 150, 90)
	roomState(t, yard, gate, quest.StateOpen, true)
	ann.exit()
	first.sleep(yard)

	second := startWorldServer(t, game, database)
	back, woken := second.wakes(created, "ann")
	roomState(t, woken, gate, quest.StateOpen, true)
	client := second.connect(woken, back.PlayerID, back.PlayerToken)
	client.walk(woken, back.PlayerID, 300, 90)
	// The gate ends at x = 220. walk() may stop a little before its place
	if x := storedFloat(t, woken, back.PlayerID, constants.StateX); x <= 220 {
		t.Errorf("ann is at x = %v, want beyond the gate", x)
	}
}

// AC2.3: a world that the version before zones wrote opens with its items, weapons and checkpoints, and its heroes can go
// to the Moor. testdata/world_format_1.json is such a document. no e2e because it needs an older world.
func TestWorld_OpensFormat1(t *testing.T) {
	t.Parallel()
	document, err := os.ReadFile("testdata/world_format_1.json")
	if err != nil {
		t.Fatal(err)
	}
	database := storetest.NewDatabase(t)
	// The first server makes the tables, and the second one finds the world at its start
	startWorldServer(t, quest.Quest{}, database)
	storetest.Exec(t, database, fmt.Sprintf(`INSERT INTO worlds (code, revision, document) VALUES ('OLDER', 7, '%s')`, document))
	wt := startWorldServer(t, quest.Quest{}, database)
	saved := CreateGameHTTPResponse{RoomCode: "OLDER", RoomPassword: "FP3UU30N"}

	joined, vale := wt.wakes(saved, "ann")
	moor := zone(t, vale, quest.MapMoor)
	if name := vale.RoomName(); name != "An older world" || !vale.world.scriptedEnemies || vale.Map().GetType() != quest.MapVale {
		t.Errorf("the world is %q on %s, with scripted enemies: %v", name, vale.Map().GetType(), vale.world.scriptedEnemies)
	}
	roomState(t, vale, joined.PlayerID, quest.StateCheckpoint, "checkpoint-8-8")
	roomState(t, vale, joined.PlayerID, quest.StateEquipped, "item-16-13")
	items := roomItems(t, vale)
	if len(items) != 4 || items["item-16-13"][quest.StateOwner] != joined.PlayerID {
		t.Errorf("the Vale has the items %v, want its four with a longsword of ann", items)
	}
	if bow := items["item-11-13"]; bow[quest.StateOwner] != "" || math.Abs(bow[constants.StateX].(float64)-127.75) > 0.01 || math.Abs(bow[constants.StateY].(float64)-219.37) > 0.01 {
		t.Errorf("the bow is %v, want it on the ground where it was dropped", bow)
	}
	if items := roomItems(t, moor); len(items) != 2 {
		t.Errorf("the Moor has the items %v, want those of its map", items)
	}

	ann := wt.connect(vale, joined.PlayerID, joined.PlayerToken)
	ann.key("S", true)
	waitUntil(t, "ann is beside the passage", func() bool { return storedFloat(t, vale, joined.PlayerID, constants.StateY) > 262 })
	ann.key("S", false)
	ann.goThrough("A", joined.PlayerID, moor)
	roomState(t, moor, joined.PlayerID, quest.StateEquipped, "item-16-13")
	ann.exit()
	wt.server.removeInactiveRooms()
	var after worldDocument
	if err := json.Unmarshal([]byte(strings.SplitN(wt.document("OLDER"), " ", 2)[1]), &after); err != nil {
		t.Fatal(err)
	}
	if after.Version != 2 || len(after.Zones) != 4 || len(after.Heroes) != 1 {
		t.Errorf("the world is saved as %+v, want format 2 with all four zones and ann", after)
	}
}

// actZones are the zones of the first act of the quest. The first ones are shipped, and a copy of the Drowned Parish stands
// in for each of the others.
var actZones = []string{"vale", "moor", "crypt", "parish", "standin5", "standin6", "standin7"}

// actFiles returns the files of the maps of the first zones of the act. From the third on each has a passage to the
// next, as in the quest, and the last one has none.
func actFiles(tb testing.TB, zones int) fstest.MapFS {
	tb.Helper()
	files := fstest.MapFS{}
	for i, name := range actZones[:zones] {
		source := name
		if strings.HasPrefix(name, "standin") {
			source = "parish"
		}
		data, err := os.ReadFile("../../quest/maps/" + source + ".json") //nolint:gosec // G304: a file of a shipped map
		if err != nil {
			tb.Fatal(err)
		}
		var metadata map[string]any
		if err := json.Unmarshal(data, &metadata); err != nil {
			tb.Fatal(err)
		}
		layoutFile := metadata["layout_file"].(string)
		layout, err := os.ReadFile("../../quest/maps/" + layoutFile) //nolint:gosec // G304: a file of a shipped map
		if err != nil {
			tb.Fatal(err)
		}
		passage := func(to int) map[string]any {
			for _, listed := range metadata["passages"].([]any) {
				place := listed.(map[string]any)
				if leads := place["to"].(map[string]any); leads["map"] == actZones[to] {
					return place
				}
			}
			cell := map[string]any{"x": 3 + 3*(to%2), "y": 5}
			return map[string]any{"id": actZones[to], "cell": cell, "arrival": cell, "to": map[string]any{"map": actZones[to], "passage": name}}
		}
		if i >= 2 {
			passages := []any{passage(i - 1)}
			if i+1 < zones {
				passages = append(passages, passage(i+1))
			}
			metadata["passages"], metadata["id_prefix"] = passages, name
		}
		if data, err = json.Marshal(metadata); err != nil {
			tb.Fatal(err)
		}
		files[name+".json"], files[layoutFile] = &fstest.MapFile{Data: data}, &fstest.MapFile{Data: layout}
	}
	return files
}

// AC2.7 of #64 and AC1.4 of #127: 50 worlds of three zones, of the four that are shipped and of the seven that the act will
// have, each with one player that is connected, keep their pace: a tick every DefaultTickInterval in each of their rooms.
func BenchmarkWorlds(b *testing.B) {
	for _, zones := range []int{3, 4, len(actZones)} {
		b.Run(fmt.Sprintf("zones=%d", zones), func(b *testing.B) {
			benchmarkWorlds(b, game_maps.NewCatalog(actFiles(b, zones)), zones)
		})
	}
}

// benchmarkWorlds reports how many ticks a second the rooms of 50 worlds do, whose maps have that many zones.
func benchmarkWorlds(b *testing.B, maps *game_maps.Catalog, zones int) {
	b.Helper()
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	game := worldGame{maps: maps, ticks: new(sync.Map)}
	s := NewServer(game)
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	defer httpServer.Close()
	var rooms []*GameRoom
	for range MaxRooms {
		recorder := httptest.NewRecorder()
		s.HandleCreateGame(recorder, httptest.NewRequest(http.MethodPost, "/api/createGame", strings.NewReader(`{"playerName": "ann", "roomName": "world", "scriptedEnemies": true}`)))
		var created CreateGameHTTPResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
			b.Fatal(err)
		}
		room, exists := s.GetRoom(created.RoomID)
		if !exists {
			b.Fatal("the room is gone")
		}
		defer room.world.close(nil)
		if got := len(room.world.zones); got != zones {
			b.Fatalf("the world has %d zones, want %d", got, zones)
		}
		rooms = append(rooms, room.world.zones...)
		ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpServer.URL, "http"), nil)
		if err != nil {
			b.Fatal(err)
		}
		_ = resp.Body.Close()
		defer func() { _ = ws.Close() }()
		payload, _ := json.Marshal(types.RejoinGameRequest{RoomID: created.RoomID, PlayerID: created.PlayerID, PlayerToken: created.PlayerToken}) //nolint:gosec // G117: the token is of the test
		if err := ws.WriteJSON(types.Message{Type: "RejoinGame", Payload: payload}); err != nil {
			b.Fatal(err)
		}
		go func() {
			for {
				if _, _, err := ws.ReadMessage(); err != nil {
					return
				}
			}
		}()
	}
	ticks := func() map[string]int64 {
		all := make(map[string]int64)
		for _, room := range rooms {
			count, _ := game.ticks.Load(room.ID)
			all[room.ID] = count.(*atomic.Int64).Load()
		}
		return all
	}
	time.Sleep(time.Second)
	before, began := ticks(), time.Now()
	for b.Loop() {
		time.Sleep(time.Second)
	}
	seconds := time.Since(began).Seconds()
	after := ticks()
	slowest, all := math.Inf(1), 0.0
	for id, count := range after {
		rate := float64(count-before[id]) / seconds
		slowest, all = min(slowest, rate), all+rate
	}
	b.ReportMetric(float64(len(rooms)), "rooms")
	b.ReportMetric(1/DefaultTickInterval.Seconds(), "ticks/s-wanted")
	b.ReportMetric(all/float64(len(rooms)), "ticks/s-mean")
	b.ReportMetric(slowest, "ticks/s-slowest")
}

// AC2.5: eight heroes go to and fro at once, while the cleanup runs and the database is gone for a while. In the end each
// is in one zone and everything is saved. no e2e because it is a race.
func TestZones_AtOnce(t *testing.T) {
	t.Parallel()
	proxy := storetest.NewProxy(t, storetest.NewDatabase(t))
	wt := startWorldServer(t, zonesGame(), proxy.URL)
	created, yard := wt.create(CreateGameHTTPRequest{PlayerName: "p0", RoomName: "zones"})
	players := []JoinGameHTTPResponse{{PlayerID: created.PlayerID, PlayerToken: created.PlayerToken}}
	for i := 1; i < 8; i++ {
		players = append(players, joinRoom(t, wt.server, created, fmt.Sprintf("p%d", i), false))
	}
	const runs = 10 * time.Second
	began := time.Now()
	passages := make([]int, len(players))
	var playing, cleaning sync.WaitGroup
	ended := make(chan struct{})
	cleaning.Go(func() {
		for {
			select {
			case <-ended:
				return
			case <-time.After(5 * time.Millisecond):
				wt.server.removeInactiveRooms()
				wt.server.checkLostPlayers()
			}
		}
	})
	cleaning.Go(func() {
		time.Sleep(runs / 4)
		proxy.Cut()
		time.Sleep(runs / 4)
		proxy.Restore()
	})
	for i, player := range players {
		client := wt.connect(yard, player.PlayerID, player.PlayerToken)
		playing.Go(func() {
			_ = client.ws.SetReadDeadline(began.Add(runs))
			for {
				var msg types.Message
				if err := client.ws.ReadJSON(&msg); err != nil {
					return // The time is over
				}
				if msg.Type == "RejoinGameResponse" {
					passages[i]++
				}
			}
		})
		playing.Go(func() {
			random := rand.New(rand.NewSource(int64(i))) //nolint:gosec // G404: the test needs repeatable draws
			send := func(messageType, payload string, args ...any) {
				_ = client.ws.WriteJSON(types.Message{Type: messageType, Payload: json.RawMessage(fmt.Sprintf(payload, args...))})
			}
			// Every 50 ms it steps toward the passage between the yard and the field, or now and then anywhere, as the
			// heroes stand in each other's way. Items change hands all the time too
			for time.Since(began) < runs-500*time.Millisecond {
				time.Sleep(50 * time.Millisecond)
				at, _ := yard.world.zoneNow(player.PlayerID)
				if at == nil {
					continue
				}
				hero, inZone := at.ObjectManager.GetObject(player.PlayerID)
				if !inZone {
					continue
				}
				toX := 130.0
				if at == yard {
					toX = 410
				}
				x, _ := hero.GetStateValue(constants.StateX)
				y, _ := hero.GetStateValue(constants.StateY)
				dx, dy := toX-x.(float64), 110-y.(float64)
				if math.Hypot(dx, dy) < quest.PassageTouchPx {
					dx, dy = 50, 0 // It came in on the passage, as others stood where one arrives
				} else if random.Intn(8) == 0 {
					dx, dy = random.Float64()*100-50, random.Float64()*100-50
				}
				for key, isDown := range map[string]bool{"A": dx < -5, "D": dx > 5, "W": dy < -5, "S": dy > 5} {
					send("Key", `{"key": %q, "isDown": %v}`, key, isDown)
				}
				send("Action", `{"type": %q, "target": "item-4-4"}`, []string{"pickup", "drop"}[random.Intn(2)])
			}
		})
	}
	playing.Wait()
	close(ended)
	cleaning.Wait()
	went := 0
	for _, count := range passages {
		went += count
	}
	if went < 2*len(players) {
		t.Errorf("the players went through %v passages, which is too few to show anything", passages)
	}
	t.Logf("the players went through %v passages", passages)
	for i, player := range players {
		waitUntil(t, "nobody is on the way", func() bool {
			at, _ := yard.world.zoneNow(player.PlayerID)
			return at != nil
		})
		if got := roomsOf(t, yard.world, player.PlayerID); len(got) != 1 {
			t.Errorf("player %d is in %v, want one zone", i, got)
		}
	}
	// What one holds and what lies in the zones, against what is saved
	if !wt.server.Shutdown(t.Context()) {
		t.Fatal("not everything was saved")
	}
	var saved worldDocument
	document, _, err := wt.store.Load(t.Context(), created.RoomCode)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(document, &saved); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, room := range yard.world.zones {
		for id, item := range roomItems(t, room) {
			total++
			in := string(saved.Zones[room.Map().GetType()])
			if owner := item[quest.StateOwner]; owner != "" {
				player, _ := room.GetPlayer(owner.(string))
				in = string(saved.Heroes[player.owner()])
			}
			if strings.Count(in, `"`+id+`"`) == 0 || strings.Count(string(document), `"id":"`+id+`"`) != 1 {
				t.Errorf("%s of the %s is not saved once where it is: %s", id, room.Map().GetType(), document)
			}
		}
	}
	if total != 3 {
		t.Errorf("the zones have %d items, want 3", total)
	}
}
