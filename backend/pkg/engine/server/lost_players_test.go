package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

// placesTaken returns how many players a room holds, with or without a connection.
func placesTaken(room *GameRoom) int { return room.GetNumberOfConnectedPlayers() }

// AC2.4: who has no connection leaves the world after 60 s, and not when it comes back before.
// no e2e because it takes minutes.
func TestWorld_LostConnection_LeavesAfter60s(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, newWorldGame("yard"), storetest.NewDatabase(t))
	created, room := wt.create(worldRequest)
	clock := newWallClock()
	clock.now = time.Now()
	// Everybody reads it with LockObject held
	room.LockObject.Lock()
	room.now = clock.Now
	room.LockObject.Unlock()

	ann := wt.connect(room, created.PlayerID, created.PlayerToken)
	joined := joinRoom(t, wt.server, created, "ben", false)
	ben := wt.connect(room, joined.PlayerID, joined.PlayerToken)
	idle := joinRoom(t, wt.server, created, "carol", false)
	carol := wt.connect(room, idle.PlayerID, idle.PlayerToken)
	ben.walk(room, joined.PlayerID, 90, 145)
	ben.action(types.Action{Type: "pickup"})
	roomState(t, room, worldBow, quest.StateOwner, joined.PlayerID)
	place := func() [2]float64 {
		return [2]float64{storedFloat(t, room, joined.PlayerID, constants.StateX), storedFloat(t, room, joined.PlayerID, constants.StateY)}
	}
	stood := place()

	// Back after 50 s
	ben.disconnect(room, joined.PlayerID)
	carol.disconnect(room, idle.PlayerID)
	clock.Advance(50 * time.Second)
	wt.server.checkLostPlayers()
	if got := placesTaken(room); got != 3 {
		t.Fatalf("%d are in the world after 50 s, want 3", got)
	}
	ben = wt.connect(room, joined.PlayerID, joined.PlayerToken)
	carol = wt.connect(room, idle.PlayerID, idle.PlayerToken)
	if got := place(); got != stood {
		t.Errorf("the hero is at %v after its player came back, want %v", got, stood)
	}

	// The time starts over with each connection that is lost
	ben.disconnect(room, joined.PlayerID)
	carol.disconnect(room, idle.PlayerID)
	clock.Advance(LOST_PLAYER_TIMEOUT - time.Millisecond)
	wt.server.checkLostPlayers()
	if got := placesTaken(room); got != 3 {
		t.Fatalf("%d are in the world just before 60 s, want 3", got)
	}
	// Ann's page still has updates to read from before
	seqBefore := fullUpdate(room).Seq
	clock.Advance(time.Millisecond)
	// The server looks by itself, and ann's page hears of it: 15 s at most, and it looks every second
	update := ann.fullUpdateWhere(15*time.Second, func(update types.GameUpdate) bool {
		return update.Seq > seqBefore && update.ObjectStates[joined.PlayerID] == nil
	})
	if update.ObjectStates[created.PlayerID] == nil {
		t.Error("ann, who is connected, has no hero any more")
	}
	if got := placesTaken(room); got != 1 {
		t.Errorf("%d are in the world after 60 s, want only ann", got)
	}

	// As with every leave, the items are kept for the name
	again := joinRoom(t, wt.server, created, "ben", false)
	roomState(t, room, worldBow, quest.StateOwner, again.PlayerID)
}

func TestRemoveLostPlayers_WhoStays(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		training *TrainingOptions
		want     []string
	}{
		{name: "a game", want: []string{"creator", "never connected", "player"}},
		{name: "a training room", training: &TrainingOptions{Enabled: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := newGameMasterRoomWith(t, tt.training, map[string]string{
				"player": kindPlayer, "bot": kindBot, "connected": kindPlayer, "never connected": kindPlayer,
			})
			leavers := []string{"creator", "player", "bot"}
			if tt.training != nil {
				g.join("spectator", kindSpectator)
				leavers = append(leavers, "spectator")
			}
			g.connect(append(leavers, "connected")...)
			g.clock.Advance(time.Hour)
			g.connect("never connected")
			g.disconnect(append(leavers, "never connected")...)
			g.clock.Advance(LOST_PLAYER_TIMEOUT)
			lost := g.room.removeLostPlayers()
			slices.Sort(lost)
			if !slices.Equal(lost, tt.want) {
				t.Errorf("removed %v, want %v", lost, tt.want)
			}
			if tt.training == nil {
				g.assertGameMaster("connected")
			}
		})
	}
}

// Who joined and never connected leaves too, 60 s after the join.
func TestRemoveLostPlayers_NeverConnected(t *testing.T) {
	t.Parallel()
	g := newGameMasterRoom(t, nil)
	g.clock.Advance(LOST_PLAYER_TIMEOUT - time.Millisecond)
	if lost := g.room.removeLostPlayers(); len(lost) > 0 {
		t.Errorf("removed %v before 60 s", lost)
	}
	g.clock.Advance(time.Millisecond)
	if lost := g.room.removeLostPlayers(); !slices.Equal(lost, []string{"creator"}) {
		t.Errorf("removed %v after 60 s, want the creator", lost)
	}
}

// AC2.5: of a rejoin and the removal of its player at the same time, one comes first and the other knows of it.
// no e2e because it is a race.
func TestWorld_RejoinDuringRemoval(t *testing.T) {
	t.Parallel()
	s := NewServer(quest.Quest{})
	httpServer := httptest.NewServer(http.HandlerFunc(s.HandleWebSocket))
	t.Cleanup(httpServer.Close)
	// Runs both in some order for a player that is due to leave, and returns whether it was kept. The order
	// sends the rejoin and returns the answer to it
	check := func(name string, order func(client *playerClient, rejoin types.RejoinGameRequest) types.RejoinGameResponse) bool {
		t.Helper()
		clock := newWallClock()
		room, player, err := NewGameWithPlayerAndTrainingConfig(quest.Quest{}, "room", "ann", quest.MapVale, nil, nil, withWallClock(clock.Now))
		if err != nil {
			t.Fatal(err)
		}
		s.roomManager.AddGameRoom(room)
		defer s.roomManager.RemoveGameRoom(room.ID)
		clock.Advance(LOST_PLAYER_TIMEOUT)
		client := dial(t, httpServer.URL)
		defer func() { _ = client.ws.Close() }()

		response := order(client, types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: player.Token})
		_, inRoom := room.GetPlayer(player.ID)
		_, hasHero := room.ObjectManager.GetObject(player.ID)
		if response.Success != inRoom || inRoom != hasHero {
			t.Fatalf("%s: the rejoin was answered with %+v, in the room: %v, with a hero: %v", name, response, inRoom, hasHero)
		}
		if !response.Success && response.Error != "Player not found in room" {
			t.Errorf("%s: the rejoin was refused with %q", name, response.Error)
		}
		return response.Success
	}

	if !check("rejoin first", func(client *playerClient, rejoin types.RejoinGameRequest) types.RejoinGameResponse {
		client.send("RejoinGame", rejoin)
		response := client.rejoinResponse()
		s.checkLostPlayers()
		return response
	}) {
		t.Error("a player that was back before the check has left")
	}
	if check("removal first", func(client *playerClient, rejoin types.RejoinGameRequest) types.RejoinGameResponse {
		s.checkLostPlayers()
		client.send("RejoinGame", rejoin)
		return client.rejoinResponse()
	}) {
		t.Error("a player that was not back before the check is still there")
	}
	// Either may win these. The check comes a little later in each round, as the message takes some time
	for round := range 100 {
		check(fmt.Sprintf("round %d", round), func(client *playerClient, rejoin types.RejoinGameRequest) types.RejoinGameResponse {
			client.send("RejoinGame", rejoin)
			for began := time.Now(); time.Since(began) < time.Duration(round)*5*time.Microsecond; {
				continue
			}
			s.checkLostPlayers()
			return client.rejoinResponse()
		})
	}
}
