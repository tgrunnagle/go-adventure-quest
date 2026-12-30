package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// joinAs asks to join a room under a name.
func (st *siemTest) joinAs(created CreateGameHTTPResponse, name string, isSpectator bool) *httptest.ResponseRecorder {
	return doJSON(st.t, st.server.HandleJoinGame, http.MethodPost, "/api/joinGame", JoinGameHTTPRequest{
		PlayerName: name, RoomCode: created.RoomCode, RoomPassword: created.RoomPassword, IsSpectator: isSpectator,
	}, nil)
}

func decodeJoin(t *testing.T, rr *httptest.ResponseRecorder) JoinGameHTTPResponse {
	t.Helper()
	assertStatus(t, rr, http.StatusOK)
	var joined JoinGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &joined); err != nil {
		t.Fatal(err)
	}
	return joined
}

// disconnect closes the connection of a player and waits until the server knows.
func (c *playerClient) disconnect(room *GameRoom, playerID string) {
	c.t.Helper()
	_ = c.ws.Close()
	waitUntil(c.t, "the player has no connection", func() bool { return !hasConnection(room, playerID) })
}

// AC1.2: a name with a connection cannot join again, also when its player spectates.
func TestJoin_NameTaken(t *testing.T) {
	t.Parallel()
	const taken = "first is playing in this game"
	for _, tt := range []struct {
		name string
		// switches makes the player a spectator, and spectator lets it join as one
		switches, spectator bool
	}{
		{name: "hero"},
		{name: "spectator by a switch", switches: true},
		{name: "spectator by its join", spectator: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := newSIEMTest(t)
			req := freePlayRequest
			if tt.spectator {
				req.PlayerName = "host"
			}
			created, room := st.create(req)
			player := &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}
			if tt.spectator {
				joined := joinRoom(t, st.server, created, "first", true)
				player = &ConnectedPlayer{ID: joined.PlayerID, Token: joined.PlayerToken}
			}
			// It has joined, and its page is about to connect
			assertRefused(t, st.joinAs(created, "first", false), http.StatusConflict, taken)
			client := st.connect(room, player.ID, player.Token)
			if tt.switches && !room.setSpectator(player.ID, true) {
				t.Fatal("the switch to spectator changed nothing")
			}
			people := room.GetNumberOfConnectedPlayers()
			for _, name := range []string{"first", "FIRST", "  First "} {
				for _, isSpectator := range []bool{false, true} {
					assertRefused(t, st.joinAs(created, name, isSpectator), http.StatusConflict, taken)
				}
			}
			if got := room.GetNumberOfConnectedPlayers(); got != people || !hasConnection(room, player.ID) {
				t.Errorf("%d people in the room after the refused joins, want %d with the player", got, people)
			}
			assertStatus(t, st.joinAs(created, "first of all", false), http.StatusOK)

			client.disconnect(room, player.ID)
			joined := decodeJoin(t, st.joinAs(created, "First", false))
			if response := st.connect(room, joined.PlayerID, joined.PlayerToken).rejoin(room, &ConnectedPlayer{ID: joined.PlayerID, Token: joined.PlayerToken}); response.PlayerName != "First" {
				t.Errorf("the new player is called %q, want the name that it joined with", response.PlayerName)
			}
			assertRole(t, room, joined.PlayerID, false)
		})
	}
}

// In a training room names mean nothing.
func TestJoin_TrainingRoom_SameName(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	req := freePlayRequest
	req.TrainingMode = true
	created, room := st.create(req)
	st.connect(room, created.PlayerID, created.PlayerToken)
	assertStatus(t, st.joinAs(created, req.PlayerName, false), http.StatusOK)
	assertStatus(t, st.joinAs(created, req.PlayerName, false), http.StatusOK)
	if got := room.GetPlayerCount(); got != 3 {
		t.Errorf("%d players, want 3 of one name", got)
	}
}

// A player that has joined keeps its name for a while without having connected, but not for good. One that
// had a connection does not.
func TestAddPlayer_NeverConnected_KeepsNameForAWhile(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	room, _ := newManualClockRoom(t, nil, withWallClock(func() time.Time { return now }))
	join := func(id string) error { return room.AddPlayer(id, &ConnectedPlayer{ID: id, Name: "Ann", Token: id}) }

	now = now.Add(NAME_CONNECT_TIMEOUT - time.Millisecond)
	var nameTaken *nameTakenError
	if err := join("second"); !errors.As(err, &nameTaken) {
		t.Fatalf("a join just before the end: %v, want a name that is taken", err)
	}
	now = now.Add(time.Millisecond)
	if err := join("second"); err != nil {
		t.Fatalf("a join after it: %v", err)
	}
	room.setConnectedPlayers(map[string]bool{"second": true})
	if err := join("third"); !errors.As(err, &nameTaken) {
		t.Fatalf("a join while it is connected: %v, want a name that is taken", err)
	}
	room.setConnectedPlayers(nil)
	if err := join("third"); err != nil {
		t.Fatalf("a join right after its connection was lost: %v", err)
	}
	if _, inRoom := room.GetPlayer("second"); inRoom || room.GetPlayerCount() != 2 {
		t.Error("the player whose place was taken is still in the room")
	}
}

// The role of game master belongs to the place that a player takes, but not to a bot player.
func TestJoin_TakesPlace_OfGameMaster(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	other := joinRoom(t, st.server, created, "other", false)
	otherClient := st.connect(room, other.PlayerID, other.PlayerToken)
	st.connect(room, created.PlayerID, created.PlayerToken).disconnect(room, created.PlayerID)
	st.take()

	joined := decodeJoin(t, st.joinAs(created, "first", false))
	if got := room.GameMasterID(); got != joined.PlayerID {
		t.Errorf("the game master is %q, want the player that took its place", got)
	}
	// The others see that the player before is gone, before the new one connects
	otherClient.fullUpdateWhere(5*time.Second, func(update types.GameUpdate) bool {
		_, before := update.ObjectStates[created.PlayerID]
		_, after := update.ObjectStates[joined.PlayerID]
		return !before && after
	})
	st.assertEvents(t,
		siemEvent{"adventure_quest.player.left", map[string]any{"room.id": room.ID, "room.mode": "free_play", "player.id": created.PlayerID}},
		siemEvent{"adventure_quest.player.joined", map[string]any{"room.id": room.ID, "room.mode": "free_play", "player.id": joined.PlayerID, "role": "player"}},
	)

	st.connect(room, joined.PlayerID, joined.PlayerToken).disconnect(room, joined.PlayerID)
	if _, err := AddBotToGame(room, "first", room.Password); err != nil {
		t.Fatal(err)
	}
	if got := room.GameMasterID(); got != other.PlayerID {
		t.Errorf("the game master is %q after a bot player took the place, want the other player", got)
	}
}

// campRequest makes a world whose start has the two items that holdItems picks up.
var campRequest = CreateGameHTTPRequest{PlayerName: "first", RoomName: "room", MapType: "vale"}

// A spectator takes a place too: the hero before it is gone, and its items wait for the username to play.
func TestJoin_TakesPlace_AsSpectator(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(campRequest)
	room.StopTickLoop() // The test runs the ticks
	client := st.connect(room, created.PlayerID, created.PlayerToken)
	items := holdItems(t, room, created.PlayerID)
	client.disconnect(room, created.PlayerID)

	joined := decodeJoin(t, st.joinAs(created, "First", true))
	assertRole(t, room, joined.PlayerID, true)
	if _, inRoom := room.GetPlayer(created.PlayerID); inRoom {
		t.Error("the player whose place was taken is still in the room")
	}
	for _, object := range room.ObjectManager.GetAllObjects() {
		if id := object.GetID(); id == created.PlayerID || slices.Contains(items, id) {
			t.Errorf("%s is still in the room", id)
		}
	}

	if !room.setSpectator(joined.PlayerID, false) {
		t.Fatal("the switch to player changed nothing")
	}
	applyEvent(room, roomTick(room))
	for _, item := range items {
		if owner := storedState(t, room, item, quest.StateOwner); owner != joined.PlayerID {
			t.Errorf("%s is of %v, want the new player", item, owner)
		}
	}
	if equipped := storedState(t, room, joined.PlayerID, quest.StateEquipped); equipped != items[0] {
		t.Errorf("the new hero has %v equipped, want %s", equipped, items[0])
	}
}

// The others get the list without the spectator whose place a player took, before that one connects.
func TestJoin_TakesPlace_OfSpectator_SendsList(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	watched := joinRoom(t, st.server, created, "Ann", true)
	host := st.connect(room, created.PlayerID, created.PlayerToken)
	st.connect(room, watched.PlayerID, watched.PlayerToken).disconnect(room, watched.PlayerID)
	host.spectatorsUntil("Ann")

	assertStatus(t, st.joinAs(created, "ann", false), http.StatusOK)
	host.spectatorsUntil()
}

// holdItems gives a player of a room without a tick loop every item of the camp, by its inputs, with the
// first one equipped, and returns their IDs.
func holdItems(t *testing.T, room *GameRoom, playerID string) []string {
	t.Helper()
	var ids []string
	for _, item := range objectsOfType(room, quest.ObjectTypeItem) {
		x, y := storedFloat(t, room, item.GetID(), constants.StateX), storedFloat(t, room, item.GetID(), constants.StateY)
		if y > 300 || x > 400 {
			continue
		}
		walkHero(t, room, playerID, constants.StateX, "A", "D", x)
		walkHero(t, room, playerID, constants.StateY, "W", "S", y)
		applyEvent(room, actionEvent(t, room, playerID, types.Action{Type: "pickup"}))
		waitForState(t, room, item.GetID(), quest.StateOwner, playerID)
		ids = append(ids, item.GetID())
	}
	if len(ids) != 2 {
		t.Fatalf("%s holds %v, want the two items of the camp", playerID, ids)
	}
	applyEvent(room, actionEvent(t, room, playerID, types.Action{Type: "equip", Target: ids[0]}))
	waitForState(t, room, playerID, quest.StateEquipped, ids[0])
	return ids
}

// walkHero lets a hero walk along an axis until it is near a place on it.
func walkHero(t *testing.T, room *GameRoom, playerID, axis, back, forth string, to float64) {
	t.Helper()
	at := func() float64 { return storedFloat(t, room, playerID, axis) }
	key := forth
	if at() > to {
		key = back
	}
	for deadline := time.Now().Add(20 * time.Second); (at() < to) == (key == forth); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the hero is at %s = %v, want %v", axis, at(), to)
		}
		// Again each time: the server tells a client that it is connected, and only then releases its keys
		pressKey(t, room, playerID, key)
		applyEvent(room, roomTick(room))
	}
	applyEvent(room, actionEvent(t, room, playerID, keyAction(key, false)))
}

// nameRace is a room in which the username "first" is lost and claimed again, round after round.
type nameRace struct {
	st      *siemTest
	created CreateGameHTTPResponse
	room    *GameRoom
	// playing is the player of the name, and tokens has the token of each that ever was, by ID
	playing string
	tokens  map[string]string
}

// run drops the connection of the player. Then it tries to rejoin while 10 others join under its name, and
// exactly one of them all must be answered with success. That one plays from then on, with a connection.
// Returns whether it is the rejoin.
func (r *nameRace) run(t *testing.T, round int) bool {
	t.Helper()
	const joins = 10
	// The rejoin comes a little before the joins, a little after the first, or with them
	const headStart = 3 * time.Millisecond
	before := r.playing
	dropConnections(t, r.room, r.st.server, before)
	rejoiner := dial(t, r.st.http.URL+"/ws")
	var responses [joins]*httptest.ResponseRecorder
	var rejoin types.RejoinGameResponse
	runConcurrently(joins+1, func(i int) {
		if (i == joins && round%3 == 1) || (i < joins && round%3 == 2) {
			time.Sleep(headStart)
		}
		if i == joins {
			rejoin = tryRejoin(rejoiner, r.room, before, r.tokens[before])
			return
		}
		responses[i] = r.st.joinAs(r.created, []string{"first", "FIRST", " First "}[i%3], false)
	})

	var winners []string
	if rejoin.Success {
		winners = append(winners, before)
	}
	for _, rr := range responses {
		if rr.Code != http.StatusOK {
			if rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "is playing in this game") {
				t.Errorf("a join got %d %s, want success or a name that is taken", rr.Code, rr.Body.String())
			}
			continue
		}
		joined := decodeJoin(t, rr)
		winners = append(winners, joined.PlayerID)
		r.tokens[joined.PlayerID] = joined.PlayerToken
	}
	if len(winners) != 1 {
		t.Fatalf("round %d: %v were answered with success, want one", round, winners)
	}
	r.playing = winners[0]
	if !rejoin.Success {
		r.st.connect(r.room, r.playing, r.tokens[r.playing])
	}
	return rejoin.Success
}

// checkTokens checks that the server takes the token of the player of the name, and of none before it.
func (r *nameRace) checkTokens(t *testing.T, round int) {
	t.Helper()
	for id, token := range r.tokens {
		if r.room.IsPlayerTokenValid(token) != (id == r.playing) {
			t.Errorf("round %d: whether the token of %s is valid is %v", round, id, id != r.playing)
		}
		if id != r.playing && tryRejoin(dial(t, r.st.http.URL+"/ws"), r.room, id, token).Success {
			t.Errorf("round %d: a player whose place was taken rejoined", round)
		}
	}
}

// AC1.3: no e2e because it is a race.
func TestJoin_SameNameAtOnce(t *testing.T) {
	t.Parallel()
	outcomes := make(map[string]int)
	var lock sync.Mutex
	t.Run("rounds", func(t *testing.T) {
		for range 4 {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				st := newSIEMTest(t)
				created, room := st.create(campRequest)
				room.StopTickLoop() // The test runs the ticks
				st.connect(room, created.PlayerID, created.PlayerToken)
				items := holdItems(t, room, created.PlayerID)
				// A name comes back also if the room is full
				fillRoom(t, st.server, created)

				race := nameRace{
					st: st, created: created, room: room,
					playing: created.PlayerID, tokens: map[string]string{created.PlayerID: created.PlayerToken},
				}
				for round := range 25 {
					outcome := "join"
					if race.run(t, round) {
						outcome = "rejoin"
					}
					lock.Lock()
					outcomes[outcome]++
					lock.Unlock()
					race.checkTokens(t, round)
					checkOneHero(t, room, race.playing, items)
				}
			})
		}
	})
	if outcomes["rejoin"] == 0 || outcomes["join"] == 0 {
		t.Errorf("the winners were %v, want some of each", outcomes)
	}
}

// dropConnections closes every connection of a player and waits until the server knows.
func dropConnections(t *testing.T, room *GameRoom, s *Server, playerID string) {
	t.Helper()
	s.serverLock.Lock()
	for _, conn := range s.connectionsByRoom[room.ID] {
		if conn.PlayerID == playerID {
			_ = conn.connection.Close()
		}
	}
	s.serverLock.Unlock()
	waitUntil(t, "the player has no connection", func() bool { return !hasConnection(room, playerID) })
}

// tryRejoin rejoins as a player and returns the answer, or one without success if none comes. Unlike
// playerClient.rejoin, it may run on any goroutine.
func tryRejoin(c *playerClient, room *GameRoom, playerID, token string) types.RejoinGameResponse {
	var response types.RejoinGameResponse
	payload, _ := json.Marshal(types.RejoinGameRequest{RoomID: room.ID, PlayerID: playerID, PlayerToken: token})
	if c.ws.WriteJSON(types.Message{Type: "RejoinGame", Payload: payload}) != nil {
		return response
	}
	for {
		var msg types.Message
		if c.ws.ReadJSON(&msg) != nil {
			return response
		}
		if msg.Type == "RejoinGameResponse" {
			_ = json.Unmarshal(msg.Payload, &response)
			return response
		}
	}
}

// checkOneHero checks that a room is full, has one hero with the username "first", that of a player, and
// each of its items once, held by it with the first one equipped.
func checkOneHero(t *testing.T, room *GameRoom, playerID string, items []string) {
	t.Helper()
	applyEvent(room, roomTick(room))
	if got := room.GetNumberOfConnectedPlayers(); got != MaxRoomPlayers {
		t.Errorf("%d people in the room, want %d", got, MaxRoomPlayers)
	}
	var heroes []string
	for _, hero := range objectsOfType(room, quest.ObjectTypeHero) {
		if name, _ := hero.GetStateValue(constants.StateName); username(name.(string)) == username("first") {
			heroes = append(heroes, hero.GetID())
		}
	}
	if !slices.Equal(heroes, []string{playerID}) {
		t.Errorf("the heroes of the name are %v, want only %s", heroes, playerID)
	}
	var held []string
	for _, item := range objectsOfType(room, quest.ObjectTypeItem) {
		if owner, _ := item.GetStateValue(quest.StateOwner); owner == playerID {
			held = append(held, item.GetID())
		} else if slices.Contains(items, item.GetID()) {
			t.Errorf("%s is of %v, want %s", item.GetID(), owner, playerID)
		}
	}
	slices.Sort(held)
	if want := slices.Sorted(slices.Values(items)); !slices.Equal(held, want) {
		t.Errorf("the hero holds %v, want %v", held, want)
	}
	if equipped := storedState(t, room, playerID, quest.StateEquipped); equipped != items[0] {
		t.Errorf("the hero has %v equipped, want %s", equipped, items[0])
	}
}
