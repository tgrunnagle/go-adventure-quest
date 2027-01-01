package server

import (
	"encoding/json"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// testBotService stands in for the Bot Service: it answers requests to control enemies with a status,
// and keeps them.
type testBotService struct {
	url string

	mu       sync.Mutex
	status   int
	requests []controlRequest
}

func startTestBotService(t *testing.T, status int) *testBotService {
	t.Helper()
	b := &testBotService{status: status}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other programs of the machine may look at a port that opens. Theirs do not count
		if r.Method != http.MethodPost || r.URL.Path != "/enemies/control" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req controlRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("the Bot Service got no request for control: %v", err)
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.requests = append(b.requests, req)
		w.WriteHeader(b.status)
	}))
	t.Cleanup(server.Close)
	b.url = server.URL
	return b
}

func (b *testBotService) all() []controlRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]controlRequest(nil), b.requests...)
}

// next waits for a request beyond the first n, and returns its control token.
func (b *testBotService) next(t *testing.T, n int) string {
	t.Helper()
	waitUntil(t, "the server asks for a controller", func() bool { return len(b.all()) > n })
	return b.all()[len(b.all())-1].ControlToken
}

// withTestEnemyControl makes the server ask the Bot Service at url, with short times.
func withTestEnemyControl(url string, request, silence time.Duration) ServerOption {
	return func(s *Server) {
		s.enemyControl = enemyControlSettings{
			checkInterval: 5 * time.Millisecond, requestInterval: request, silenceTimeout: silence,
			serviceURL: func() string { return url },
		}
	}
}

// withoutEnemyControl keeps the server from asking anybody while a test runs.
func withoutEnemyControl() ServerOption {
	return func(s *Server) { s.enemyControl.checkInterval = time.Hour }
}

func newControlTest(t *testing.T, opts ...ServerOption) *siemTest {
	t.Helper()
	return newGameSIEMTest(t, quest.Quest{}, opts...)
}

var arenaRequest = CreateGameHTTPRequest{PlayerName: "hero", RoomName: "room", MapType: string(quest.MapArena)}

// enter creates a room and connects its player.
func (st *siemTest) enter(req CreateGameHTTPRequest) (*GameRoom, *ConnectedPlayer, *playerClient) {
	st.t.Helper()
	created, room := st.create(req)
	return room, &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}, st.connect(room, created.PlayerID, created.PlayerToken)
}

// issueControlToken gives a room a new control token, as a request to the Bot Service does.
func issueControlToken(s *Server, room *GameRoom) string {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	control := s.enemyControls[room.ID]
	if control == nil {
		control = &enemyControl{}
		s.enemyControls[room.ID] = control
	}
	control.token = uuid.New().String()
	return control.token
}

func controllerOf(s *Server, room *GameRoom) *Connection {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	if control := s.enemyControls[room.ID]; control != nil {
		return control.controller
	}
	return nil
}

func dial(t *testing.T, url string) *playerClient {
	t.Helper()
	ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(url, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = resp.Body.Close()
	t.Cleanup(func() { _ = ws.Close() })
	return &playerClient{t: t, ws: ws}
}

// read returns the next message, or false if none comes within d or the connection is closed.
func (c *playerClient) read(d time.Duration) (types.Message, bool) {
	c.t.Helper()
	_ = c.ws.SetReadDeadline(time.Now().Add(d))
	var msg types.Message
	err := c.ws.ReadJSON(&msg)
	return msg, err == nil
}

// control asks for control of a room and returns the answer, which has to be the first message.
func (c *playerClient) control(roomID, token string) types.ControlEnemiesResponse {
	c.t.Helper()
	c.send("ControlEnemies", types.ControlEnemiesRequest{RoomID: roomID, ControlToken: token})
	msg, ok := c.read(5 * time.Second)
	if !ok || msg.Type != "ControlEnemiesResponse" {
		c.t.Fatalf("got %q, want a ControlEnemiesResponse first", msg.Type)
	}
	var response types.ControlEnemiesResponse
	if err := json.Unmarshal(msg.Payload, &response); err != nil {
		c.t.Fatal(err)
	}
	return response
}

// connectController connects a controller to a room with a control token.
func (st *siemTest) connectController(room *GameRoom, token string) *playerClient {
	st.t.Helper()
	c := dial(st.t, st.http.URL+"/ws?roomId="+room.ID)
	mapSizeX, mapSizeY := room.Map().GetSize()
	want := types.ControlEnemiesResponse{Success: true, MapSizeX: mapSizeX, MapSizeY: mapSizeY}
	if got := c.control(room.ID, token); got != want {
		st.t.Fatalf("ControlEnemies: %+v, want %+v", got, want)
	}
	return c
}

// actors sends the actions of actors by their IDs.
func (c *playerClient) actors(actors map[string]any) {
	c.t.Helper()
	c.send("ActorActions", map[string]any{"actors": actors})
}

// actorsHandled sends the actions of actors and waits until the server is done with them.
func (c *playerClient) actorsHandled(s *Server, room *GameRoom, actors map[string]any) {
	c.t.Helper()
	// The server hears a message before it applies it, so only the next one shows that it is done
	for _, message := range []map[string]any{actors, {}} {
		s.serverLock.Lock()
		s.enemyControls[room.ID].heardAt = time.Time{}
		s.serverLock.Unlock()
		c.actors(message)
		waitUntil(c.t, "the server hears the controller", func() bool {
			s.serverLock.Lock()
			defer s.serverLock.Unlock()
			return !s.enemyControls[room.ID].heardAt.IsZero()
		})
	}
}

// waitClosed waits until the server has closed the connection.
func (c *playerClient) waitClosed() {
	c.t.Helper()
	_ = c.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, _, err := c.ws.ReadMessage()
		if err == nil {
			continue
		}
		if netErr, isNet := err.(interface{ Timeout() bool }); isNet && netErr.Timeout() {
			c.t.Fatal("the server did not close the connection")
		}
		return
	}
}

// controlledEnemies returns the IDs of the enemies that outside inputs move.
func controlledEnemies(room *GameRoom) []string {
	var ids []string
	for _, state := range enemyStates(room) {
		if state[quest.StateControlled] == true {
			ids = append(ids, state["id"].(string))
		}
	}
	return ids
}

// engagedEnemy waits until an enemy has a target, and returns its ID.
func engagedEnemy(t *testing.T, room *GameRoom) string {
	t.Helper()
	id := ""
	waitUntil(t, "an enemy is engaged", func() bool {
		for _, state := range enemyStates(room) {
			if state[quest.StateEngaged] == true {
				id = state["id"].(string)
				return true
			}
		}
		return false
	})
	return id
}

// captureLog collects what the server logs until the test ends. The test must not be parallel.
func captureLog(t *testing.T) func() string {
	t.Helper()
	logged := &lockedBuilder{}
	before := log.Writer()
	log.SetOutput(io.MultiWriter(before, logged))
	t.Cleanup(func() { log.SetOutput(before) })
	return logged.String
}

type lockedBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuilder) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuilder) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

var lookAway = []map[string]any{{"type": "direction", "direction": 1.0}}

// AC1.3
func TestTrainedEnemies_RoomsWithoutRequest(t *testing.T) {
	t.Parallel()
	botService := startTestBotService(t, http.StatusConflict)
	st := newControlTest(t, withTestEnemyControl(botService.url, 10*time.Millisecond, time.Hour))

	without := map[string]string{}
	training, scripted := arenaRequest, arenaRequest
	training.TrainingMode = true
	scripted.ScriptedEnemies = true
	for name, req := range map[string]CreateGameHTTPRequest{"a training room": training, "a room with scripted enemies": scripted} {
		room, _, _ := st.enter(req)
		without[room.ID] = name
	}
	_, unconnected := st.create(arenaRequest)
	without[unconnected.ID] = "a room that nobody is connected to"
	created, onlyBot := st.create(arenaRequest)
	without[onlyBot.ID] = "a room with only a bot connected"
	bot, err := AddBotToGame(onlyBot, "bot", created.RoomPassword)
	if err != nil {
		t.Fatal(err)
	}
	st.connect(onlyBot, bot.ID, bot.Token)

	asked, player, client := st.enter(arenaRequest)
	waitUntil(t, "the server has asked several times", func() bool { return len(botService.all()) >= 5 })
	for _, req := range botService.all() {
		if req.RoomID != asked.ID || req.ControlToken == "" || req.ControlToken == player.Token {
			t.Errorf("a request for %s (%q), want only ones for the room with a person, with a token of its own", req.RoomID, without[req.RoomID])
		}
	}
	// Nor is it asked for any longer once the person is gone
	client.exit()
	waitUntil(t, "the connection has left", func() bool { return personConnections(st.server, asked) == 0 })
	time.Sleep(30 * time.Millisecond)
	before := len(botService.all())
	time.Sleep(100 * time.Millisecond)
	if after := len(botService.all()); after != before {
		t.Errorf("%d more requests for a room without a person", after-before)
	}
}

// AC2.2
func TestActorActions_OnlyControllerOnlyEnemies(t *testing.T) {
	t.Parallel()
	st := newControlTest(t, withoutEnemyControl())
	s := st.server
	room, player, clock := questRoom(t, s)
	untouched, _, untouchedClock := questRoom(t, s)
	tick := func() {
		for _, r := range []struct {
			room  *GameRoom
			clock *simclock.ManualClock
		}{{room, clock}, {untouched, untouchedClock}} {
			r.clock.Advance(DefaultTickInterval)
			applyEvent(r.room, game_objects.NewGameEvent(r.room.ID, game_objects.EventGameTick, nil, 1, nil))
		}
	}
	// In both rooms, as the enemies see a second hero
	other, err := AddPlayerToGame(room, "other", room.Password, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddPlayerToGame(untouched, "other", untouched.Password, false); err != nil {
		t.Fatal(err)
	}
	tick()
	enemyID := engagedEnemy(t, room)
	flee := map[string]any{enemyID: []map[string]any{{"type": "key", "key": "D", "isDown": true}, {"type": "direction", "direction": 1.0}}}

	client := st.connect(room, player.ID, player.Token)
	otherClient := st.connect(room, other.ID, other.Token)
	outsider := dial(t, st.http.URL+"/ws")

	replaced := st.connectController(room, issueControlToken(s, room))
	replacedConn := controllerOf(s, room)
	controller := st.connectController(room, issueControlToken(s, room))
	replaced.waitClosed()

	for range 10 {
		client.actors(flee)
		client.rejoin(room, player) // Answered after what was sent before it
		otherClient.actors(flee)
		otherClient.rejoin(room, other)
		outsider.actors(flee)
		if outsider.control(room.ID, "wrong").Success {
			t.Fatal("a wrong token gets control")
		}
		// A message that it sent before it was replaced
		s.handleActorActions(replacedConn, types.ActorActionsRequest{Actors: map[string]json.RawMessage{enemyID: json.RawMessage(`[{"type":"key","key":"D","isDown":true}]`)}})
		tick()
		if got, want := enemyStates(room), enemyStates(untouched); !reflect.DeepEqual(got, want) {
			t.Fatalf("the enemies are %v, want %v as without inputs", got, want)
		}
	}

	hero := func() map[string]interface{} { return room.GetAllGameObjectStates()[player.ID] }
	heroX := hero()["x"]
	controller.actors(map[string]any{
		player.ID:          flee[enemyID],
		"nobody":           flee[enemyID],
		room.enemyIDs()[1]: "no list",
		enemyID: []map[string]any{
			{"type": "dance"}, {"type": "key", "key": "Q", "isDown": true},
			{"type": "key", "key": "D", "isDown": true}, {"type": "direction", "direction": 1.0},
		},
	})
	waitUntil(t, "the enemy is controlled", func() bool {
		tick()
		return len(controlledEnemies(room)) > 0
	})
	// Not from before the input was sent: until it arrives, the script walks the enemy to the left
	enemyX := room.GetAllGameObjectStates()[enemyID]["x"].(float64)
	tick()
	state := room.GetAllGameObjectStates()[enemyID]
	if got := controlledEnemies(room); !reflect.DeepEqual(got, []string{enemyID}) || state["dir"] != 1.0 || state["x"].(float64) <= enemyX {
		t.Errorf("controlled are %v, and the enemy is %v; want it to walk right from %v and look to 1", got, state, enemyX)
	}
	if hero()["x"] != heroX || hero()["dx"] != 0.0 {
		t.Errorf("the controller moved the hero: %v", hero())
	}

	// More actions than an actor may send do nothing, not even keep control
	tooMany := make([]map[string]any, MaxTrainingStepActionsPerActor+1)
	for i := range tooMany {
		tooMany[i] = lookAway[0]
	}
	for range 50 {
		controller.actors(map[string]any{enemyID: tooMany})
		tick()
	}
	if got := controlledEnemies(room); len(got) != 0 {
		t.Errorf("%v are controlled by messages with too many actions", got)
	}
}

// AC1.5 of Challenge: an enemy that a controller moves goes for the hero that has taunted it for 6 s while other inputs
// come, and then does what its inputs say again, still after that hero. no e2e because the browser tests have no trained
// enemies.
func TestChallenge_ControlledEnemy(t *testing.T) {
	t.Parallel()
	st := newControlTest(t, withoutEnemyControl())
	// The skeleton is 180 px to the right of where heroes come in, and there is much room to its right
	rows := make([]string, 11)
	for y := range rows {
		rows[y] = "B" + strings.Repeat(".", 48) + "B"
	}
	rows[0], rows[10] = strings.Repeat("B", 50), strings.Repeat("B", 50)
	rows[5] = "B" + strings.Repeat(".", 23) + "E" + strings.Repeat(".", 24) + "B"
	const skeleton = "enemy-24-5"
	game := worldGame{maps: game_maps.NewCatalog(fstest.MapFS{
		"lane.json": {Data: []byte(`{"map_name": "Lane", "layout_file": "lane.txt", "view_size": {"x": 50, "y": 11},
			"screen_size": {"x": 20, "y": 10}, "spawn_indices": [{"x": 15, "y": 5}]}`)},
		"lane.txt": {Data: []byte(strings.Join(rows, "\n"))},
	})}
	clock := simclock.NewManualClock()
	room, bob, err := NewGameWithPlayerAndTrainingConfig(game, "room", "bob", "lane", nil, nil, WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	st.server.roomManager.AddGameRoom(room)
	act := func(id string, action types.Action) { applyEvent(room, actionEvent(t, room, id, action)) }
	x := func(id string) float64 { return storedFloat(t, room, id, constants.StateX) }
	is := func(key string, want any) func() bool {
		return func() bool { return storedState(t, room, skeleton, key) == want }
	}

	// Bob gets his skill point by the skeleton, which comes back
	tickUntil(t, room, clock, "Bob kills the skeleton", func() bool {
		if math.Abs(x(skeleton)-x(bob.ID)) < 60 {
			act(bob.ID, types.Action{Type: "click", X: x(skeleton), Y: storedFloat(t, room, skeleton, constants.StateY), IsDown: true})
		}
		return is(constants.StateDead, true)()
	})
	act(bob.ID, types.Action{Type: "learn", Target: "challenge"})
	// Too far away to be seen, and Alice is near
	act(bob.ID, keyAction("A", true))
	tickUntil(t, room, clock, "Bob is far to the left", func() bool { return x(bob.ID) < 200 })
	act(bob.ID, keyAction("A", false))
	alice, err := AddPlayerToGame(room, "alice", room.Password, false)
	if err != nil {
		t.Fatal(err)
	}
	tickUntil(t, room, clock, "the skeleton is after Alice", is(quest.StateEngaged, true))

	controller := st.connectController(room, issueControlToken(st.server, room))
	flees := func() {
		controller.actorsHandled(st.server, room, map[string]any{skeleton: []map[string]any{{"type": "key", "key": "D", "isDown": true}, {"type": "direction", "direction": 0.0}}})
	}
	flees()
	before := x(skeleton)
	for range 5 {
		tickRoom(room, clock)
	}
	if !is(quest.StateControlled, true)() || x(skeleton) <= before {
		t.Fatalf("its inputs take the skeleton from %v to %v, want to the right", before, x(skeleton))
	}

	act(bob.ID, keyAction("D", true))
	tickUntil(t, room, clock, "Bob is near enough", func() bool {
		flees()
		return x(skeleton)-x(bob.ID) < 200
	})
	act(bob.ID, keyAction("D", false))
	act(bob.ID, types.Action{Type: "skill", Target: "challenge"})
	flees()
	tickUntil(t, room, clock, "the skeleton is taunted", is(quest.StateControlled, false))
	taunted, last := clock.Now(), x(skeleton)
	// He goes back to where it does not reach him in the 6 s, past Alice
	act(bob.ID, keyAction("A", true))
	tickUntil(t, room, clock, "the 6 s are over", func() bool {
		flees()
		if x(bob.ID) < 130 {
			act(bob.ID, keyAction("A", false))
		}
		return is(quest.StateControlled, true)()
	})
	if lasted := clock.Now().Sub(taunted); lasted != 6*time.Second {
		t.Errorf("its inputs do nothing for %v, want 6 s", lasted)
	}
	if x(skeleton) >= x(alice.ID) || x(skeleton) >= last {
		t.Errorf("in the 6 s the skeleton came from %v to %v, want it past Alice at %v to Bob", last, x(skeleton), x(alice.ID))
	}
	last = x(skeleton)
	for range 75 { // An attack that it may have begun at Bob takes 1.1 s
		flees()
		tickRoom(room, clock)
	}
	if x(skeleton) <= last {
		t.Errorf("after the 6 s its inputs take it from %v to %v, want to the right", last, x(skeleton))
	}
}

// AC2.3. Not parallel: it reads the log.
func TestControlToken_Refused(t *testing.T) {
	logged := captureLog(t)
	st := newControlTest(t, withoutEnemyControl())
	s := st.server
	room, player, client := st.enter(arenaRequest)

	used := issueControlToken(s, room)
	st.connectController(room, used)
	st.take()
	denied := func(reason string) []siemEvent {
		return []siemEvent{{"adventure_quest.access.denied", map[string]any{"operation": "control", "reason": reason, "room.id": room.ID}}}
	}
	// A token works once, also while no newer one has replaced it
	current := controllerOf(s, room)
	if got := dial(t, st.http.URL+"/ws").control(room.ID, used); got.Success {
		t.Error("a used token works again")
	}
	st.assertEvents(t, denied("invalid_token")...)
	if current == nil || controllerOf(s, room) != current {
		t.Error("a used token took the control away")
	}
	valid := issueControlToken(s, room)

	for name, test := range map[string]struct {
		roomID, token string
		want          []siemEvent
	}{
		"wrong":       {room.ID, "wrong", denied("invalid_token")},
		"replaced":    {room.ID, used, denied("invalid_token")},
		"missing":     {room.ID, "", denied("missing_token")},
		"of a player": {room.ID, player.Token, denied("invalid_token")},
		// No event: the room may just have ended
		"for no room":    {"nowhere", valid, nil},
		"with a newline": {room.ID, valid + "\n", denied("invalid_token")},
	} {
		c := dial(t, st.http.URL+"/ws")
		if got := c.control(test.roomID, test.token); got.Success || got.Error == "" || got.MapSizeX != 0 {
			t.Errorf("%s: %+v, want a refusal", name, got)
		}
		st.assertEvents(t, test.want...)
		s.queueFullUpdate(room.ID)
		if msg, ok := c.read(100 * time.Millisecond); ok {
			t.Errorf("%s: got a %s after the refusal", name, msg.Type)
		}
	}

	// The token of a room is no player's
	c := dial(t, st.http.URL+"/ws")
	c.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: valid})
	if msg, _ := c.read(5 * time.Second); !strings.Contains(string(msg.Payload), `"success":false`) {
		t.Errorf("a control token as a player's: %s", msg.Payload)
	}
	// A player's connection stays one
	client.send("ControlEnemies", types.ControlEnemiesRequest{RoomID: room.ID, ControlToken: valid})
	var seen strings.Builder
	for deadline := time.Now().Add(300 * time.Millisecond); time.Now().Before(deadline); {
		msg, ok := client.read(100 * time.Millisecond)
		if !ok {
			break
		}
		seen.WriteString(msg.Type + string(msg.Payload))
	}
	if !strings.Contains(seen.String(), "already in a room") {
		t.Error("a player's connection got no refusal")
	}

	// With the token still valid, its controller gets it nowhere either
	controller := st.connectController(room, valid)
	msg, ok := controller.read(5 * time.Second)
	if !ok || msg.Type != "GameState" || !strings.Contains(string(msg.Payload), `"fullUpdate":true`) {
		t.Errorf("after the answer the controller got a %s, want a full update", msg.Type)
	}
	seen.Write(msg.Payload)
	for _, path := range []string{"/state", "/stats"} {
		req := httptest.NewRequest(http.MethodGet, "/api/rooms/"+room.ID+path, nil)
		req.Header.Set("X-Player-Token", player.Token)
		rr := httptest.NewRecorder()
		if path == "/state" {
			s.HandleGetRoomState(rr, req)
		} else {
			s.HandleGetRoomStats(rr, req)
		}
		seen.WriteString(rr.Body.String())
	}
	for _, token := range []string{used, valid} {
		if strings.Contains(seen.String(), token) {
			t.Error("a client got a control token")
		}
		if strings.Contains(logged(), token) {
			t.Error("the log has a control token")
		}
	}
}

// A controller sends actions of enemies and nothing else, and is nobody in the room.
func TestEnemyController_IsNoPlayerOrSpectator(t *testing.T) {
	t.Parallel()
	st := newControlTest(t, withoutEnemyControl())
	s := st.server
	room, player, _ := st.enter(arenaRequest)
	controller := st.connectController(room, issueControlToken(s, room))
	conn := controllerOf(s, room)

	controller.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: player.Token})
	controller.send("Key", types.KeyStatusRequest{Key: "D", IsDown: true})
	controller.send("ExitGame", struct{}{})
	controller.send("ControlEnemies", types.ControlEnemiesRequest{RoomID: room.ID, ControlToken: issueControlToken(s, room)})
	controller.actorsHandled(s, room, map[string]any{})

	for range 20 {
		if msg, ok := controller.read(5 * time.Second); !ok || msg.Type != "GameState" {
			t.Fatalf("the controller got %q (%v), want only updates", msg.Type, ok)
		}
	}
	if controllerOf(s, room) != conn {
		t.Error("the connection is no longer the controller")
	}
	if n := room.GetNumberOfConnectedPlayers(); n != 1 {
		t.Errorf("%d are in the room, want the player only", n)
	}
	if _, exists := room.GetPlayer(player.ID); !exists || personConnections(s, room) != 1 {
		t.Error("the player has left the room")
	}
}

// AC2.4
func TestEnemyController_DoesNotKeepRoomAlive(t *testing.T) {
	t.Parallel()
	for _, leaves := range []bool{true, false} {
		for _, controlled := range []bool{true, false} {
			st := newControlTest(t, withoutEnemyControl())
			s := st.server
			room, _, client := st.enter(arenaRequest)
			var controller *playerClient
			if controlled {
				controller = st.connectController(room, issueControlToken(s, room))
				enemyID := engagedEnemy(t, room)
				controller.actors(map[string]any{enemyID: lookAway})
				waitUntil(t, "the enemy is controlled", func() bool { return len(controlledEnemies(room)) > 0 })
			}
			if leaves {
				client.exit()
			} else {
				_ = client.ws.Close()
			}
			waitUntil(t, "the person is gone", func() bool { return personConnections(s, room) == 0 })
			// Only when everybody has left is it removed at once
			s.removeInactiveRooms()
			if roomExists(s, room) == leaves {
				t.Fatalf("leaves %v, controlled %v: right after, the room exists: %v", leaves, controlled, !leaves)
			}
			if !leaves {
				seen := ageLastPersonConnected(s, room)
				if controlled {
					controller.actorsHandled(s, room, map[string]any{room.enemyIDs()[0]: lookAway})
					if !lastPersonConnectedOf(s, room).Equal(seen) {
						t.Error("the controller counts as a person")
					}
				}
				s.removeInactiveRooms()
				if roomExists(s, room) {
					t.Errorf("controlled %v: a room without people stays", controlled)
				}
			}
			if controlled {
				controller.waitClosed()
			}
		}
	}
}

// AC3.1
func TestTrainedEnemies_NoBotService_Scripted(t *testing.T) {
	t.Parallel()
	hanging := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(hanging.Close)
	for name, url := range map[string]string{"refuses": "http://" + refusingAddress, "hangs": hanging.URL} {
		st := newControlTest(t, withTestEnemyControl(url, time.Second, time.Hour))
		start := time.Now()
		room, player, _ := st.enter(arenaRequest)
		if took := time.Since(start); took > 900*time.Millisecond {
			t.Errorf("%s: creating and entering the game took %v", name, took)
		}
		assertScriptAttacks(t, room, player.ID)
	}
}

// assertScriptAttacks waits until an enemy has hurt a hero that stands still, which none of the inputs
// in these tests do.
func assertScriptAttacks(t *testing.T, room *GameRoom, heroID string) {
	t.Helper()
	health := func() int { return room.GetAllGameObjectStates()[heroID]["h"].(int) }
	before := health()
	for deadline := time.Now().Add(10 * time.Second); health() >= before; time.Sleep(5 * time.Millisecond) {
		if ids := controlledEnemies(room); len(ids) > 0 {
			t.Fatalf("%v are controlled", ids)
		}
		if time.Now().After(deadline) {
			t.Fatal("no enemy attacks the hero")
		}
	}
}

// AC3.2
func TestEnemyController_Stops_EnemiesFollowScript(t *testing.T) {
	t.Parallel()
	for _, closes := range []bool{true, false} {
		st := newControlTest(t, withoutEnemyControl())
		room, player, _ := st.enter(arenaRequest)
		controller := st.connectController(room, issueControlToken(st.server, room))
		enemyID := engagedEnemy(t, room)
		send := func() { controller.actors(map[string]any{enemyID: lookAway}) }
		send()
		waitUntil(t, "the enemy is controlled", func() bool { return len(controlledEnemies(room)) > 0 })
		for range 20 {
			time.Sleep(50 * time.Millisecond)
			send()
			if len(controlledEnemies(room)) == 0 {
				t.Fatal("the enemy is not controlled while its controller sends")
			}
		}
		if closes {
			_ = controller.ws.Close()
		}
		time.Sleep(time.Second)
		if ids := controlledEnemies(room); len(ids) > 0 {
			t.Errorf("closes %v: %v are controlled 1 s after the last action", closes, ids)
		}
		assertScriptAttacks(t, room, player.ID)
	}
}

// AC3.3
func TestTrainedEnemies_ControllerLost_AsksAgain(t *testing.T) {
	t.Parallel()
	times := newEnemyControlSettings()
	if times.requestInterval+2*times.checkInterval > 20*time.Second || times.silenceTimeout+times.requestInterval+2*times.checkInterval > 40*time.Second {
		t.Errorf("with %+v a lost controller is not replaced in time", times)
	}

	botService := startTestBotService(t, http.StatusAccepted)
	// Each token has to last until it has been used: a newer request replaces it
	st := newControlTest(t, withTestEnemyControl(botService.url, time.Second, 500*time.Millisecond))
	room, _, _ := st.enter(arenaRequest)
	enemyID := engagedEnemy(t, room)
	refused := func(token string) {
		t.Helper()
		if dial(t, st.http.URL+"/ws").control(room.ID, token).Success {
			t.Error("the token of an earlier request works")
		}
	}
	takeControl := func(token string) *playerClient {
		t.Helper()
		controller := st.connectController(room, token)
		controller.actors(map[string]any{enemyID: lookAway})
		waitUntil(t, "the enemy is controlled", func() bool { return len(controlledEnemies(room)) > 0 })
		return controller
	}

	unused := botService.next(t, 0)
	first := botService.next(t, 1)
	refused(unused)
	controller := takeControl(first)
	asked := len(botService.all())

	// It keeps control while it sends, even nothing for anyone, and nobody else is asked
	for range 8 {
		time.Sleep(100 * time.Millisecond)
		controller.actors(map[string]any{})
	}
	if got := len(botService.all()); got != asked {
		t.Errorf("%d more requests while the room has a controller", got-asked)
	}

	_ = controller.ws.Close()
	second := botService.next(t, asked)
	refused(first)
	controller = takeControl(second)
	asked = len(botService.all())

	// Now it goes silent
	controller.waitClosed()
	third := botService.next(t, asked)
	refused(second)
	takeControl(third)
}

// AC3.4. Not parallel: it reads the log.
func TestTrainedEnemies_FailedRequests_LoggedOnce(t *testing.T) {
	logged := captureLog(t)
	botService := startTestBotService(t, http.StatusServiceUnavailable)
	st := newControlTest(t, withTestEnemyControl(botService.url, 10*time.Millisecond, time.Hour))
	first, _, _ := st.enter(arenaRequest)
	second, player, _ := st.enter(arenaRequest)
	count := func(text string) int { return strings.Count(logged(), text) }

	askedFor := func(room *GameRoom) int {
		n := 0
		for _, req := range botService.all() {
			if req.RoomID == room.ID {
				n++
			}
		}
		return n
	}
	waitUntil(t, "both rooms were asked for several times", func() bool { return askedFor(first) >= 5 && askedFor(second) >= 5 })
	for _, room := range []*GameRoom{first, second} {
		if got := count("enemies of room " + room.ID); got != 1 {
			t.Errorf("%d lines about the enemies of a room, want 1", got)
		}
	}

	// AC2.7: a room that the Bot Service has refused follows the script
	assertScriptAttacks(t, second, player.ID)

	// And one for each change after that. Another request can replace the token meanwhile
	var controller *playerClient
	waitUntil(t, "a controller connects", func() bool {
		controller = dial(t, st.http.URL+"/ws")
		return controller.control(first.ID, issueControlToken(st.server, first)).Success
	})
	_ = controller.ws.Close()
	asked := askedFor(first)
	waitUntil(t, "the room was asked for again", func() bool { return askedFor(first) >= asked+5 })
	if got := count("controls the enemies of room " + first.ID); got != 1 {
		t.Errorf("%d lines that a room is controlled, want 1", got)
	}
	if got := count("enemies of room " + first.ID); got != 3 {
		t.Errorf("%d lines about the enemies of the room, want 3", got)
	}
	// AC2.3
	for _, req := range botService.all() {
		if req.ControlToken == "" || strings.Contains(logged(), req.ControlToken) {
			t.Fatal("the log has the control token of a request")
		}
	}
}

// The Bot Service closes a connection that had no request for 5 s, and a request that is sent just then is lost. So the
// server closes it well before that.
func TestBotServiceClient_ClosesIdleConnectionFirst(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("waits for an idle connection to close")
	}
	closed := make(chan struct{}, 1)
	var asker atomic.Value // The address of the server. Other programs of the machine may look at a port that opens
	service := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/enemies/control" {
			asker.Store(r.RemoteAddr)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	service.Config.ConnState = func(conn net.Conn, state http.ConnState) {
		if state == http.StateClosed && conn.RemoteAddr().String() == asker.Load() {
			closed <- struct{}{}
		}
	}
	service.Start()
	t.Cleanup(service.Close)
	s := newQuietServer()
	s.enemyControl = enemyControlSettings{requestInterval: time.Second, serviceURL: func() string { return service.URL }}
	if err := s.requestControl("room", "token"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-time.After(4 * time.Second):
		t.Error("the connection is still open after 4 s without a request")
	}
}
