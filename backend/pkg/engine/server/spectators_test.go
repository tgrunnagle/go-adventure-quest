package server

import (
	"net/http"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/store/storetest"
)

const onlyTrainingWatchedMessage = "Only a training room can be watched"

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

// AC2.1 of #68: a world cannot be watched, and trying it changes nothing.
// no e2e because the page never sends such a join.
func TestHandleJoinGame_SpectatorOfWorld_BadRequest(t *testing.T) {
	t.Parallel()
	st := newSIEMTest(t)
	created, room := st.create(freePlayRequest)
	// Without a connection, so that a player of its name would take its place
	st.connect(room, created.PlayerID, created.PlayerToken).disconnect(room, created.PlayerID)
	other := joinRoom(t, st.server, created, "other", false)
	st.connect(room, other.PlayerID, other.PlayerToken)
	st.take()
	before := ageLastActivity(st.server, room, time.Minute)

	for _, name := range []string{"watcher", freePlayRequest.PlayerName, "other"} {
		assertRefused(t, st.joinAs(created, name, true), http.StatusBadRequest, onlyTrainingWatchedMessage)
	}
	if got := lastActivityOf(st.server, room); !got.Equal(before) {
		t.Errorf("the last activity is at %v, want still at %v", got, before)
	}
	if got := room.GetNumberOfConnectedPlayers(); got != 2 {
		t.Errorf("%d people in the room, want the two players", got)
	}
	for _, id := range []string{created.PlayerID, other.PlayerID} {
		assertRole(t, room, id, false)
	}
	st.assertEvents(t)
	if response := st.connect(room, created.PlayerID, created.PlayerToken).rejoin(room, &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}); !response.Success {
		t.Errorf("the player without a connection has lost its place: %s", response.Error)
	}

	// The password comes first
	wrong := created
	wrong.RoomPassword = "WRONG"
	assertRefused(t, st.joinAs(wrong, "watcher", true), http.StatusForbidden, errWrongRoomPassword.Error())

	training := freePlayRequest
	training.TrainingMode = true
	trainingCreated, trainingRoom := st.create(training)
	joined := decodeJoin(t, st.joinAs(trainingCreated, "watcher", true))
	if !joined.IsSpectator {
		t.Error("the answer to a join as a spectator does not say so")
	}
	assertRole(t, trainingRoom, joined.PlayerID, true)
}

// AC2.2 of #68. no e2e because the page never sends such a join.
func TestWorld_SpectatorJoin_StaysAsleep(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, room := wt.create(worldRequest)
	wt.sleep(room)
	wt.take()
	before := wt.document(created.RoomCode)

	assertRefused(t, wt.joinAs(created, "watcher", true), http.StatusBadRequest, onlyTrainingWatchedMessage)
	if rooms := wt.server.roomManager.GetGameRoomIDs(); len(rooms) != 0 {
		t.Errorf("the server has the rooms %v, want none", rooms)
	}
	if after := wt.document(created.RoomCode); after != before {
		t.Errorf("the world is saved as %s, want still %s", after, before)
	}
	wt.assertEvents(t)

	wrong := created
	wrong.RoomPassword = "WRONG"
	assertRefused(t, wt.joinAs(wrong, "watcher", true), http.StatusForbidden, errWrongRoomPassword.Error())
	// A player still wakes it
	if _, woken := wt.wakes(created, "ann"); woken.ID == room.ID {
		t.Error("the world woke with its old room")
	}
}

// AC2.3 of #68: the message of an old page that asked for another role is one the server does not know.
// no e2e because the page does not send it any more.
func TestOldSetSpectator_ChangesNothing(t *testing.T) {
	t.Parallel()
	for _, isTraining := range []bool{false, true} {
		st := newSIEMTest(t)
		req := freePlayRequest
		req.TrainingMode = isTraining
		created, room := st.create(req)
		client := st.connect(room, created.PlayerID, created.PlayerToken)
		x := storedFloat(t, room, created.PlayerID, constants.StateX)

		client.send("SetSpectator", map[string]any{"isSpectator": true})
		// Its answer comes after the server has handled the message before it, on the same connection
		if response := client.rejoin(room, &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}); !response.Success {
			t.Fatalf("the rejoin on the same connection failed: %s", response.Error)
		}
		assertRole(t, room, created.PlayerID, false)

		client.key("D", true)
		waitUntil(t, "the hero walks", func() bool { return storedFloat(t, room, created.PlayerID, constants.StateX) > x })
	}
}

// AC3.3 of #68: nobody is told who watches a room. no e2e because the page would show nothing of it.
func TestRoomChanges_NoSpectatorsMessage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		isTraining bool
	}{{"world room", false}, {"training room", true}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st := newSIEMTest(t)
			req := freePlayRequest
			req.TrainingMode = tt.isTraining
			created, room := st.create(req)
			host := st.connect(room, created.PlayerID, created.PlayerToken)

			roles := []bool{false}
			if tt.isTraining {
				roles = append(roles, true)
			}
			for _, isSpectator := range roles {
				leaves := joinRoom(t, st.server, created, "leaves", isSpectator)
				client := st.connect(room, leaves.PlayerID, leaves.PlayerToken)
				client.rejoin(room, &ConnectedPlayer{ID: leaves.PlayerID, Token: leaves.PlayerToken})
				client.exit()
				isLost := joinRoom(t, st.server, created, "is lost", isSpectator)
				st.connect(room, isLost.PlayerID, isLost.PlayerToken).disconnect(room, isLost.PlayerID)
			}

			// The server sends to each connection on its own goroutine, so a message can come a little later. The
			// answer to a rejoin ends what the host reads
			time.Sleep(300 * time.Millisecond)
			host.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: created.PlayerID, PlayerToken: created.PlayerToken})
			if err := host.ws.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			for updates := 0; ; updates++ {
				var message types.Message
				if err := host.ws.ReadJSON(&message); err != nil {
					t.Fatalf("after %d updates: %v", updates, err)
				}
				if message.Type == "RejoinGameResponse" {
					if updates == 0 {
						t.Error("the host got no update of the changes")
					}
					break
				}
				// The Party of a world names its spectators, and nobody can be one there
				if message.Type != "GameState" && (tt.isTraining || message.Type != "Party") {
					t.Errorf("got the message %s %s, want updates only", message.Type, message.Payload)
				}
			}
		})
	}
}

// AC3.2 of #68: a spectator of a training room has no hero and never becomes its game master.
// TestHandleTrainingStep_BadOrSpectatorToken_RoomNotAdvanced shows that it cannot step the room.
// no e2e because the page cannot join as a spectator.
func TestTrainingRoom_Spectator_OnlyWatches(t *testing.T) {
	t.Parallel()
	g := newGameMasterRoomWith(t, &TrainingOptions{Enabled: true}, map[string]string{"spectator": kindSpectator})
	assertRole(t, g.room, "spectator", true)
	if _, hasStats := g.room.Stats()["spectator"]; hasStats {
		t.Error("the spectator has statistics")
	}

	// Also while the creator has no connection, as one that drives the room over HTTP
	g.connect("spectator")
	g.clock.Advance(time.Hour)
	g.room.updateGameMaster()
	g.assertGameMaster("creator")
	g.exit("creator")
	g.assertGameMaster("")
	g.clock.Advance(time.Hour)
	g.room.updateGameMaster()
	g.assertGameMaster("")
	if update := fullUpdate(g.room); update.GameMasterID != "" || update.GameMasterName != "" {
		t.Errorf("the full update names the game master %q %q, want none", update.GameMasterID, update.GameMasterName)
	}
}
