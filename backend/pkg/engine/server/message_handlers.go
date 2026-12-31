package server

import (
	"context"
	"encoding/json"
	"errors"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/util"
	"log"
	"time"
)

// handleRejoinGame handles a player rejoining a game. The room may be any of the player's world: the connection
// goes to the one that the player is in. It checks all of the request first, so a refused one changes nothing.
func (s *Server) handleRejoinGame(conn *Connection, req types.RejoinGameRequest) {
	refuse := func(response types.RejoinGameResponse) {
		conn.WriteMutex.Lock()
		defer conn.WriteMutex.Unlock()
		if err := conn.writeLocked(types.Message{Type: "RejoinGameResponse", Payload: util.Must(json.Marshal(response))}); err != nil {
			log.Printf("handleRejoinGame: Error sending RejoinGameResponse to connection %s: %v", conn.ID, err)
		}
	}

	// A provider that hangs must not keep a connection open that belongs to nobody
	ctx := context.Background()
	if deadline, applies := s.nobodyDeadline(conn); applies {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}
	account, loginReason, message := s.checkLogin(ctx, conn.client, req.AccessToken)
	if loginReason != "" {
		refuse(types.RejoinGameResponse{Error: message, Reason: loginReason})
		return
	}

	room, exists := s.roomManager.GetGameRoom(req.RoomID)
	if !exists {
		log.Printf("handleRejoinGame: Room %q does not exist", req.RoomID)
		refuse(types.RejoinGameResponse{Error: "Room not found"})
		return
	}
	refuseClaim := func(err error) {
		log.Printf("handleRejoinGame: Refused player %q in room %s: %v", req.PlayerID, room.ID, err)
		reason := deniedPlayerNotFound
		if errors.Is(err, errInvalidPlayerToken) {
			reason = deniedInvalidToken
			if req.PlayerToken == "" {
				reason = deniedMissingToken
			}
		}
		s.reportDenied(conn.client, deniedRejoin, reason, room)
		refuse(types.RejoinGameResponse{Error: err.Error()})
	}
	if err := room.world.authenticate(req.PlayerID, req.PlayerToken, account.Subject); err != nil {
		refuseClaim(err)
		return
	}
	roomID, playerID := s.placeOf(conn)

	// Check if connection is already associated with a different player
	if playerID != "" && playerID != req.PlayerID {
		// cleanup
		if oldRoom, exists := s.roomManager.GetGameRoom(roomID); exists {
			log.Printf("handleRejoinGame: Removing player %s from room %s", playerID, oldRoom.ID)
			if zone := oldRoom.world.remove(playerID); zone != nil {
				// The others see that it left, and who is the game master then
				s.queueFullUpdate(zone.ID)
			}
		}
	}

	// Check if connection is already associated with a different room
	if roomID != "" && roomID != req.RoomID {
		// cleanup
		log.Printf("handleRejoinGame: Removing connection %s from room %s", conn.ID, roomID)
		s.removeConnection(conn)
	}

	// The player may have left since it was found
	zone, player, err := s.rejoin(conn, room.world, req, account.Subject)
	if err != nil {
		refuseClaim(err)
		return
	}

	// The key-ups of keys pressed on an earlier connection may never arrive, so start
	// with no key held
	s.releaseHeldKeys(zone, player.ID)

	log.Printf("Player %s rejoined game room %s", player.ID, zone.ID)

	s.queueFullUpdate(zone.ID)
	s.sendParty(zone, conn)
}

// rejoin makes conn a connection of the player that req names, for the account that sent it, in the room of the world
// that the player is in, tells the client, and returns both. It refuses with an error of claimConnection. The token is
// checked first, so nobody else learns that a player is on its way, or can wait for it.
func (s *Server) rejoin(conn *Connection, w *world, req types.RejoinGameRequest, account string) (*GameRoom, *ConnectedPlayer, error) {
	for {
		if err := w.authenticate(req.PlayerID, req.PlayerToken, account); err != nil {
			return nil, nil, err
		}
		zone := w.zoneOf(req.PlayerID)
		if zone == nil {
			return nil, nil, errPlayerNotFound
		}
		player, err := s.connectTo(conn, zone, req, account)
		if !errors.Is(err, errPlayerNotFound) {
			return zone, player, err
		}
		// The player has left, gone on into another zone, or the world closes
		if !w.staysOpen() {
			return nil, nil, errPlayerNotFound
		}
	}
}

// connectTo makes conn a connection of a player in a room, and tells the client. Both are one hold of the
// connection's WriteMutex: the player may go on at once, and what followPlayer writes then has to come after this.
func (s *Server) connectTo(conn *Connection, room *GameRoom, req types.RejoinGameRequest, account string) (*ConnectedPlayer, error) {
	conn.WriteMutex.Lock()
	player, newlyMastered, err := s.registerPlayer(conn, room, req, account)
	if err == nil {
		if err := conn.writeLocked(rejoined(room, player)); err != nil {
			log.Printf("handleRejoinGame: Error sending RejoinGameResponse to connection %s: %v", conn.ID, err)
		}
	}
	conn.WriteMutex.Unlock()
	s.queueFullUpdates(newlyMastered)
	return player, err
}

// handleAction applies an input that a player sent as a message. One that the game does not know is
// dropped without an answer.
func (s *Server) handleAction(conn *Connection, action types.Action) {
	room, player := s.findRoomAndPlayer(conn)
	if player == nil {
		return
	}
	// A stepped room takes input only through the training step endpoint
	if room.IsStepped() {
		return
	}

	s.updateConnectionActivity(conn)

	event, err := room.rules.ParseAction(player.ID, action)
	if err != nil {
		log.Printf("handleAction: dropped an input of player %s: %q", player.ID, err)
		return
	}
	s.processEvent(room, event)
}

// releaseHeldKeys releases every key a player holds. A stepped room takes input only
// through the training step endpoint, so there it does nothing.
func (s *Server) releaseHeldKeys(room *GameRoom, playerID string) {
	if room.IsStepped() {
		return
	}
	s.processEvent(room, room.rules.ReleaseInput(playerID))
}

// releaseLostKeys is releaseHeldKeys for a player that has lost its connection. One that has a connection again
// started over there, and keeps the keys it pressed since. One hold of the simulation lock asks and releases: a
// connection that comes later presses its keys after that.
func (s *Server) releaseLostKeys(room *GameRoom, playerID string) {
	if room.IsStepped() {
		return
	}
	room.simLock.Lock()
	var update *types.GameUpdate
	if !room.world.isConnected(playerID) {
		update = eventUpdateLocked(room, room.rules.ReleaseInput(playerID))
	}
	room.simLock.Unlock()
	if update != nil {
		s.gameStateUpdateQueue <- GameUpdateQueueItem{RoomID: room.ID, Update: update}
	}
}

// processEvent applies events to a room and queues the resulting update for the
// room's WebSocket connections.
func (s *Server) processEvent(room *GameRoom, events ...*game_objects.GameEvent) {
	if update := eventUpdate(room, events...); update != nil {
		s.gameStateUpdateQueue <- GameUpdateQueueItem{RoomID: room.ID, Update: update}
	}
}

// eventUpdate applies events to a room, in their order, and returns the update to send for it, or nil when nothing
// changed. The room's simulation lock is held throughout, so the states are the ones the events left
// behind.
func eventUpdate(room *GameRoom, events ...*game_objects.GameEvent) *types.GameUpdate {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	return eventUpdateLocked(room, events...)
}

// eventUpdateLocked is eventUpdate for a caller that holds the room's simulation lock.
func eventUpdateLocked(room *GameRoom, events ...*game_objects.GameEvent) *types.GameUpdate {
	roomHandleResult := applyEventLocked(room, events...)
	if len(roomHandleResult.UpdatedObjects) == 0 && len(roomHandleResult.Events) == 0 {
		return nil
	}
	updates := &types.GameUpdate{
		Seq:          room.nextUpdateSeq(),
		SimTimeMs:    room.SimTimeMs(),
		FullUpdate:   false,
		ObjectStates: make(map[string]map[string]interface{}),
		TrainingInfo: room.trainingInfo(),
		RoomState:    room.rules.RoomState(),
	}
	for objectID, obj := range roomHandleResult.UpdatedObjects {
		if obj == nil {
			updates.ObjectStates[objectID] = nil
		} else {
			updates.ObjectStates[objectID] = obj.GetState()
		}
	}
	updates.Events = make([]types.GameUpdateEvent, 0, len(roomHandleResult.Events))
	for _, event := range roomHandleResult.Events {
		updates.Events = append(updates.Events, types.GameUpdateEvent{
			Type: event.EventType,
			Data: event.Data,
		})
	}

	// Include training completion status in updates for training mode games
	if room.IsTrainingMode() {
		updates.TrainingComplete = room.IsTrainingComplete()
	}

	room.addViews(updates)
	return updates
}

// fullUpdate returns an update with the state of every object in a room.
func fullUpdate(room *GameRoom) *types.GameUpdate {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	return fullUpdateLocked(room)
}

// fullUpdateLocked is fullUpdate for a caller that holds the room's simulation lock.
func fullUpdateLocked(room *GameRoom) *types.GameUpdate {
	// A training room, stepped or not, has no settings
	var settings *types.RoomSettings
	if !room.IsTrainingMode() {
		settings = &types.RoomSettings{RoomName: room.RoomName()}
	}
	gameMasterID, gameMasterName := room.gameMaster()
	update := &types.GameUpdate{
		Seq:            room.nextUpdateSeq(),
		SimTimeMs:      room.SimTimeMs(),
		FullUpdate:     true,
		ObjectStates:   room.ObjectManager.GetAllStates(),
		TrainingInfo:   room.trainingInfo(),
		RoomState:      room.rules.RoomState(),
		MapTheme:       room.Map().GetTheme(),
		GameMasterID:   gameMasterID,
		GameMasterName: gameMasterName,
		Settings:       settings,
	}
	room.addViews(update)
	return update
}

// applyEvent runs an event through the room and lets the rules count what it
// raised, with the room's simulation lock held.
func applyEvent(room *GameRoom, event *game_objects.GameEvent) *HandleEventResult {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	return applyEventLocked(room, event)
}

// applyEventLocked is applyEvent for a caller that holds the room's simulation lock, for one event
// or several in their order.
// Every path that advances a room's simulation goes through it. In a closed room it does nothing.
func applyEventLocked(room *GameRoom, events ...*game_objects.GameEvent) *HandleEventResult {
	if room.closed {
		return &HandleEventResult{}
	}
	result := room.Handle(events)
	for _, raised := range result.Events {
		room.rules.AfterEvent(raised)
	}
	room.saveChangesLocked()
	if len(result.Departures) > 0 {
		room.letGoAllLocked(result)
	}
	return result
}

// letGoAllLocked lets the players leave that go into other zones, and notes in result that they and what they hold
// are gone.
func (r *GameRoom) letGoAllLocked(result *HandleEventResult) {
	before := r.ObjectManager.GetDynamicObjects()
	for _, departure := range result.Departures {
		r.letGoLocked(departure)
	}
	for _, object := range before {
		if _, exists := r.ObjectManager.GetObject(object.GetID()); !exists {
			result.UpdatedObjects[object.GetID()] = nil
		}
	}
}

// handleExitGame handles a player exiting a game. One that is on its way into another zone leaves after its arrival.
func (s *Server) handleExitGame(conn *Connection, _ types.ExitGameRequest) {
	roomID, playerID := s.placeOf(conn)
	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists {
		log.Printf("handleExitGame: Failed to find room %s", roomID)
		s.sendErrorMessage(conn, "Room not found")
		return
	}

	// Remove player from its room
	zone := room.world.remove(playerID)
	if zone == nil {
		log.Printf("handleExitGame: Failed to find player %s", playerID)
		s.sendErrorMessage(conn, "Player not found")
		return
	}

	// Remove connection from room
	s.removeConnection(conn)

	s.queueFullUpdate(zone.ID)

	conn.WriteMutex.Lock()
	if err := conn.writeLocked(types.Message{
		Type:    "ExitGameResponse",
		Payload: util.Must(json.Marshal(types.ExitGameResponse{Success: true})),
	}); err != nil {
		log.Printf("Failed to send ExitGameResponse to connection %s: %v", conn.ID, err)
	}
	conn.WriteMutex.Unlock()

	log.Printf("Player %s exited game room %s", playerID, zone.ID)
}

// registerPlayer makes conn a connection of the player that req names, for the account that sent it, and returns
// the IDs of the rooms whose game master that changed. It refuses with an error of claimConnection, and then changes
// nothing. world.connect refuses, under the lock of the world, a player whose place was taken. Everybody afterwards
// finds a player that it accepts connected: serverLock is held until the server has the connection too.
func (s *Server) registerPlayer(conn *Connection, room *GameRoom, req types.RejoinGameRequest, account string) (*ConnectedPlayer, []string, error) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()

	player, err := room.claimConnection(req.PlayerID, req.PlayerToken, account)
	if err != nil {
		return nil, nil, err
	}
	s.dropConnectionLocked(conn)
	s.addConnectionLocked(conn, room.ID)
	conn.PlayerID = player.ID
	conn.isBot = player.IsBot
	s.recordActivityLocked(room.ID, conn.isBot)
	return player, s.syncConnectedPlayersLocked(room.ID), nil
}

// removeConnection takes a connection out of its room, so that it is in none. Only the goroutine that reads from it
// may call it.
func (s *Server) removeConnection(conn *Connection) {
	s.serverLock.Lock()
	roomID := conn.RoomID
	s.dropConnectionLocked(conn)
	conn.RoomID, conn.nobodySince = "", time.Now()
	s.recordActivityLocked(roomID, conn.isBot)
	newlyMastered := s.syncConnectedPlayersLocked(roomID)
	s.serverLock.Unlock()
	s.queueFullUpdates(newlyMastered)
}

func (s *Server) updateConnectionActivity(conn *Connection) {
	s.serverLock.Lock()
	s.recordActivityLocked(conn.RoomID, conn.isBot)
	s.serverLock.Unlock()
}

func (s *Server) sendErrorMessage(conn *Connection, message string) {
	conn.WriteMutex.Lock()
	if err := conn.writeLocked(types.Message{
		Type:    "ErrorMessage",
		Payload: util.Must(json.Marshal(types.ErrorMessage{Message: message})),
	}); err != nil {
		log.Printf("Failed to send ErrorMessage to connection %s: %v", conn.ID, err)
	}
	conn.WriteMutex.Unlock()
}

// findRoomAndPlayer returns the room of a connection and its player. The player is nil if it is not in that room, and
// the client then gets an error message. It gets none while the player goes into another zone and its connection has
// not followed yet: what the client sends until then is dropped.
func (s *Server) findRoomAndPlayer(conn *Connection) (*GameRoom, *ConnectedPlayer) {
	roomID, playerID := s.placeOf(conn)
	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists {
		log.Printf("Dropped a message for room %s, which does not exist", roomID)
		s.sendErrorMessage(conn, "Room not found")
		return nil, nil
	}
	player, inRoom := room.GetPlayer(playerID)
	if inRoom {
		return room, player
	}
	if !room.world.isMember(playerID) {
		log.Printf("Dropped a message of player %s, who is not in room %s", playerID, roomID)
		s.sendErrorMessage(conn, "Player not found")
	}
	return room, nil
}
