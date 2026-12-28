package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/game"
)

// setRole makes a person a spectator or a player, which must change its role.
func (m *roomTest) setRole(id string, isSpectator bool) {
	m.t.Helper()
	if !m.room.setSpectator(id, isSpectator) {
		m.t.Fatalf("setSpectator(%q, %v) changed nothing", id, isSpectator)
	}
}

// assertNoObject checks that a person has no player object.
func (m *roomTest) assertNoObject(id string) {
	m.t.Helper()
	if object, _ := m.room.ObjectManager.GetObject(id); object != nil {
		m.t.Errorf("%s has a player object, want none", id)
	}
}

// no e2e because it takes 16 people.
func TestSetSpectator_KeepsPlace(t *testing.T) {
	t.Parallel()
	t.Run("who spectates counts among the 16", func(t *testing.T) {
		t.Parallel()
		st := newSIEMTest(t)
		created, room := st.create(freePlayRequest)
		fillRoom(t, st.server, created)
		join := func() int {
			return doJSON(t, st.server.HandleJoinGame, http.MethodPost, "/api/joinGame", JoinGameHTTPRequest{
				PlayerName: "late", RoomCode: created.RoomCode, RoomPassword: created.RoomPassword,
			}, nil).Code
		}
		if !room.setSpectator(created.PlayerID, true) {
			t.Fatal("the switch to spectator changed nothing")
		}
		if got := room.GetNumberOfConnectedPlayers(); got != MaxRoomPlayers {
			t.Errorf("%d people in the room, want %d", got, MaxRoomPlayers)
		}
		if err := room.AddPlayer("late", &ConnectedPlayer{ID: "late", Name: "late"}); !errors.Is(err, errRoomFull) {
			t.Errorf("a join after the switch: %v, want %v", err, errRoomFull)
		}
		if status := join(); status != http.StatusConflict {
			t.Errorf("a join after the switch: status %d, want 409", status)
		}
		// Its own way back is no join
		if !room.setSpectator(created.PlayerID, false) {
			t.Error("in a full room the spectator cannot play again")
		}
	})
}

func TestSetSpectator_BackToPlayer(t *testing.T) {
	t.Parallel()
	t.Run("free play", func(t *testing.T) {
		t.Parallel()
		room, clock := newManualClockRoom(t, nil)
		m := &roomTest{t: t, room: room, clock: clock}
		m.kill("victim", "killer")
		m.tick(game.PlayerRespawnTimeSec * time.Second)
		m.kill("killer", "victim")
		assertStats(t, room, "killer", game.PlayerStats{Kills: 1, Deaths: 1})
		pressKey(room, "killer", "D")

		m.setRole("killer", true)
		m.assertNoObject("killer")
		if stats, exists := statsOf(t, room, "killer"); exists {
			t.Errorf("a spectator has stats %+v", stats)
		}
		m.setRole("killer", false)
		assertStats(t, room, "killer", game.PlayerStats{})
		m.assertDead("killer", true)
		m.tick(game.PlayerRespawnTimeSec*time.Second - time.Millisecond)
		m.assertDead("killer", true)
		m.tick(time.Millisecond)
		m.assertDead("killer", false)
		// The spawn is no death, and the key held before the switch moves nobody
		assertStats(t, room, "killer", game.PlayerStats{})
		m.tick(testTickInterval)
		if dx := stateNumber(t, roomPlayer(t, room, "killer"), constants.StateDx); dx != 0 {
			t.Errorf("dx = %v after the spawn, want 0 with no key held", dx)
		}
	})

}

// roleRequest is a SetSpectator payload.
func roleRequest(isSpectator bool) types.SetSpectatorRequest {
	return types.SetSpectatorRequest{IsSpectator: &isSpectator}
}

// A message that changes nothing queues no update and no list of spectators. One that switches, the
// control, queues one of each. The server runs no workers, so what it would send stays in its queues.
func TestSetSpectator_Dropped(t *testing.T) {
	t.Parallel()
	training := &TrainingOptions{Enabled: true}
	stepped := []RoomOption{AsStepped()}
	tests := []struct {
		name     string
		training *TrainingOptions
		opts     []RoomOption
		// spectates makes the sender a spectator who joined as one, isBot a bot player
		spectates, isBot bool
		payload          any
		// switches is whether the message changes the role, which queues one of each update
		switches bool
	}{
		{name: "a player without a role", payload: map[string]any{}},
		{name: "a spectator without a role", spectates: true, payload: map[string]any{}},
		{name: "a player with null as the role", payload: map[string]any{"isSpectator": nil}},
		{name: "a spectator with null as the role", spectates: true, payload: map[string]any{"isSpectator": nil}},
		{name: "no boolean as the role", payload: map[string]any{"isSpectator": "true"}},
		{name: "a bot player", isBot: true, payload: roleRequest(true)},
		{name: "a player who plays", payload: roleRequest(false)},
		{name: "a spectator who spectates", spectates: true, payload: roleRequest(true)},
		{name: "a player of a training room", training: training, payload: roleRequest(true)},
		{name: "a spectator of a training room", training: training, spectates: true, payload: roleRequest(false)},
		{name: "a player of a stepped room", training: training, opts: stepped, payload: roleRequest(true)},
		{name: "a spectator of a stepped room", training: training, opts: stepped, spectates: true, payload: roleRequest(false)},
		{name: "a player who switches", payload: roleRequest(true), switches: true},
		{name: "a spectator who switches", spectates: true, payload: roleRequest(false), switches: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room, err := NewGameRoomWithTrainingConfig(game.Archery{}, "room-id", "room", "PASSWORD", "ABCD", game.MapDefault, nil, tt.training, tt.opts...)
			if err != nil {
				t.Fatal(err)
			}
			addPlayer(t, room, "other")
			sender := &ConnectedPlayer{ID: "sender", Name: "sender", Token: "sender-token", IsSpectator: tt.spectates, IsBot: tt.isBot}
			if err := room.AddPlayer(sender.ID, sender); err != nil {
				t.Fatal(err)
			}
			s := newQuietServer()
			s.roomManager.AddGameRoom(room)
			httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
			t.Cleanup(httpServer.Close)

			client := connectPlayer(t, httpServer.URL, room, sender)
			// The server handles the messages of a connection in order, and a refused rejoin queues
			// nothing, so once its answer comes the server is done with those before
			waitForServer := func() {
				t.Helper()
				if client.rejoin(room, &ConnectedPlayer{ID: sender.ID, Token: "wrong"}).Success {
					t.Fatal("a rejoin with a wrong token succeeded")
				}
			}
			waitForServer()
			drain(s.gameStateUpdateQueue)
			drain(s.spectatorUpdateQueue)

			client.send("SetSpectator", tt.payload)
			waitForServer()
			assertRole(t, room, sender.ID, tt.spectates != tt.switches)
			want := 0
			if tt.switches {
				want = 1
			}
			if updates, lists := drain(s.gameStateUpdateQueue), drain(s.spectatorUpdateQueue); updates != want || lists != want {
				t.Errorf("%d game updates and %d lists of spectators queued, want %d of each", updates, lists, want)
			}
		})
	}
}

// drain empties a queue and returns how many items it had.
func drain[T any](queue chan T) int {
	for n := 0; ; n++ {
		select {
		case <-queue:
		default:
			return n
		}
	}
}

// assertRole checks that a person is a spectator without a player object, or a player with one.
func assertRole(t *testing.T, room *GameRoom, id string, isSpectator bool) {
	t.Helper()
	room.simLock.Lock()
	defer room.simLock.Unlock()
	object, _ := room.ObjectManager.GetObject(id)
	if got := room.isSpectator(id); got != isSpectator || (object == nil) != isSpectator {
		t.Errorf("%s spectates = %v and has an object = %v, want spectates = %v", id, got, object != nil, isSpectator)
	}
}

// A switch sends every client a full update without or with the player, and the new list.
func TestSetSpectator_SendsUpdates(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	bob := joinRoom(t, st.server, created, "bob", false)
	st.take()
	alice := st.connect(room, created.PlayerID, created.PlayerToken)
	bobClient := st.connect(room, bob.PlayerID, bob.PlayerToken)
	holdsAlice := func(want bool) func(types.GameUpdate) bool {
		return func(update types.GameUpdate) bool {
			_, held := update.ObjectStates[created.PlayerID]
			return held == want
		}
	}

	alice.send("SetSpectator", roleRequest(true))
	for _, client := range []*playerClient{alice, bobClient} {
		client.fullUpdateWhere(5*time.Second, holdsAlice(false))
	}
	assertRole(t, room, created.PlayerID, true)
	// The connection stays, and the way back works on it
	alice.send("SetSpectator", roleRequest(false))
	for _, client := range []*playerClient{alice, bobClient} {
		client.fullUpdateWhere(5*time.Second, holdsAlice(true))
	}
	assertRole(t, room, created.PlayerID, false)

	alice.send("SetSpectator", roleRequest(true))
	bobClient.spectatorsUntil("first")
	alice.send("SetSpectator", roleRequest(false))
	bobClient.spectatorsUntil()
	// The game master has kept its role, and nobody has joined or left
	if got := room.GameMasterID(); got != created.PlayerID {
		t.Errorf("game master %q, want %q", got, created.PlayerID)
	}
	st.assertEvents(t)
}

func TestSetSpectator_GameMasterKeepsRights(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	second := joinRoom(t, st.server, created, "second", false)
	client := st.connect(room, created.PlayerID, created.PlayerToken)
	st.connect(room, second.PlayerID, second.PlayerToken)
	switchTo := func(isSpectator bool) {
		t.Helper()
		client.send("SetSpectator", roleRequest(isSpectator))
		waitUntil(t, "the role has changed", func() bool { return room.isSpectator(created.PlayerID) == isSpectator })
	}

	for _, isSpectator := range []bool{true, false, true} {
		switchTo(isSpectator)
		if got := room.GameMasterID(); got != created.PlayerID {
			t.Fatalf("game master %q after the switch, want %q", got, created.PlayerID)
		}
	}

	// As a spectator it changes the settings
	body := []byte(`{"roomName": "renamed"}`)
	if status, message := st.doRaw(http.MethodPut, "/api/rooms/"+room.ID+"/settings", created.PlayerToken, body); status != http.StatusOK {
		t.Fatalf("settings: status %d with error %q, want 200", status, message)
	}
	if got := room.RoomName(); got != "renamed" {
		t.Errorf("the room is named %q, want %q", got, "renamed")
	}
}

// Switches race ticks that respawn players, joins, exits and the updates sent to connections. Run
// under the race detector (task be:test:race).
func TestSetSpectator_Concurrent(t *testing.T) {
	t.Parallel()
	for range 5 {
		st := newSIEMTest(t)
		room, clock := newManualClockRoom(t, nil, withWallClock(newWallClock().Now))
		room.setGameMaster("killer")
		st.server.roomManager.AddGameRoom(room)
		for _, id := range []string{"killer", "victim"} {
			client := connectPlayer(t, st.http.URL+"/ws", room, &ConnectedPlayer{ID: id, Token: id + "-token"})
			// Read everything, so that no write waits
			go func() {
				for {
					if _, _, err := client.ws.ReadMessage(); err != nil {
						return
					}
				}
			}()
		}
		const leavers = 5
		leaverID := func(i int) string { return fmt.Sprintf("leaver-%d", i) }
		for i := range leavers {
			addPlayer(t, room, leaverID(i))
		}

		runConcurrently(8, func(i int) {
			switch i {
			case 0:
				// Each tick moves on half a second, so players respawn
				for range 300 {
					clock.Advance(500 * time.Millisecond)
					applyEvent(room, roomTick(room))
				}
			case 1:
				for j := range 60 {
					id := fmt.Sprintf("joined-%d", j)
					addPlayer(t, room, id)
					room.setSpectator(id, true)
					room.RemovePlayer(id)
				}
			case 2:
				// The exits race the switches of the same people
				for j := range leavers {
					time.Sleep(time.Millisecond)
					room.RemovePlayer(leaverID(j))
				}
			case 3:
				for range 100 {
					if err := st.server.sendGameUpdate(GameUpdateQueueItem{RoomID: room.ID, Update: &types.GameUpdate{FullUpdate: true}}); err != nil {
						t.Errorf("sending an update: %v", err)
					}
					st.server.spectatorUpdateQueue <- SpectatorUpdateQueueItem{RoomID: room.ID}
				}
			case 4:
				for j := range 1000 {
					room.setSpectator(leaverID(j%leavers), j/leavers%2 == 0)
				}
			default:
				// Several workers switch the same two
				for j := range 300 {
					room.setSpectator([]string{"killer", "victim"}[j%2], (i+j/2)%2 == 0)
				}
			}
		})

		assertRolesMatchObjects(t, room)
		if got := room.GetNumberOfConnectedPlayers(); got != 2 {
			t.Errorf("%d people in the room, want the killer and the victim", got)
		}
	}
}

// assertRolesMatchObjects checks that the room has one player object and stats for each player,
// and none for a spectator or for somebody who has left.
func assertRolesMatchObjects(t *testing.T, room *GameRoom) {
	t.Helper()
	room.simLock.Lock()
	defer room.simLock.Unlock()
	var objects, players []string
	stats := room.rules.Stats()
	for _, object := range playersOf(room) {
		objects = append(objects, object.GetID())
	}
	room.LockObject.Lock()
	defer room.LockObject.Unlock()
	for id, player := range room.Players {
		_, hasStats := stats[id]
		if hasStats == player.IsSpectator {
			t.Errorf("%s spectates = %v and has stats = %v", id, player.IsSpectator, hasStats)
		}
		if !player.IsSpectator {
			players = append(players, id)
		}
	}
	slices.Sort(objects)
	slices.Sort(players)
	if !slices.Equal(objects, players) {
		t.Errorf("player objects of %v, want those of the players %v", objects, players)
	}
}
