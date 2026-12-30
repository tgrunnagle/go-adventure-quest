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

// handleRejoinGame handles a player rejoining a game. It checks all of the request first, so a refused one
// changes nothing.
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
	if _, err := room.findPlayer(req.PlayerID, req.PlayerToken, account.Subject); err != nil {
		refuseClaim(err)
		return
	}

	// Check if connection is already associated with a different player
	if conn.PlayerID != "" && conn.PlayerID != req.PlayerID {
		// cleanup
		oldRoom, exists := s.roomManager.GetGameRoom(conn.RoomID)
		if exists {
			log.Printf("handleRejoinGame: Removing player %s from room %s", conn.PlayerID, oldRoom.ID)
			oldRoom.RemovePlayer(conn.PlayerID)
			// The others see that it left, and who is the game master then
			s.queueFullUpdate(oldRoom.ID)
		}
	}

	// Check if connection is already associated with a different room
	if conn.RoomID != "" && conn.RoomID != req.RoomID {
		// cleanup
		oldRoom, exists := s.roomManager.GetGameRoom(conn.RoomID)
		if exists {
			log.Printf("handleRejoinGame: Removing connection %s from room %s", conn.ID, oldRoom.ID)
			s.removeConnectionForRoom(conn, oldRoom)
		}
	}

	// The player may have left since it was found
	player, gameMasterChanged, err := s.registerPlayer(conn, room, req, account.Subject)
	if err != nil {
		refuseClaim(err)
		return
	}
	if gameMasterChanged {
		s.queueFullUpdate(room.ID)
	}

	// The key-ups of keys pressed on an earlier connection may never arrive, so start
	// with no key held
	s.releaseHeldKeys(room, player.ID)

	// Send success response. The name is read first, as nothing waits for simLock while it holds
	// a connection's WriteMutex
	roomName := room.RoomName()
	mapSizeX, mapSizeY := room.Map().GetSize()
	conn.WriteMutex.Lock()
	err = conn.writeLocked(types.Message{
		Type: "RejoinGameResponse",
		Payload: util.Must(
			json.Marshal(
				types.RejoinGameResponse{
					Success:      true,
					RoomName:     roomName,
					RoomCode:     room.RoomCode,
					RoomPassword: room.Password,
					PlayerName:   player.Name,
					PlayerID:     player.ID,
					MapTheme:     room.Map().GetTheme(),
					Game:         room.gameName,
					MapSizeX:     mapSizeX,
					MapSizeY:     mapSizeY,
				},
			),
		),
	})
	conn.WriteMutex.Unlock()
	if err != nil {
		log.Printf("handleRejoinGame: Error sending RejoinGameResponse to connection %s: %v", conn.ID, err)
	}

	log.Printf("Player %s rejoined game room %s", conn.PlayerID, conn.RoomID)

	s.gameStateUpdateQueue <- GameUpdateQueueItem{
		RoomID: conn.RoomID,
		Update: &types.GameUpdate{FullUpdate: true},
	}

	s.spectatorUpdateQueue <- SpectatorUpdateQueueItem{
		RoomID: conn.RoomID,
	}
}

// handleAction applies an input that a player sent as a message. One that the game does not know is
// dropped without an answer.
func (s *Server) handleAction(conn *Connection, action types.Action) {
	room, _, exists := s.findRoomAndPlayer(conn, conn.RoomID, conn.PlayerID)
	if !exists {
		log.Printf("handleAction: Failed for find room %s or player %s", conn.RoomID, conn.PlayerID)
		return
	}
	// A stepped room takes input only through the training step endpoint
	if room.IsStepped() {
		return
	}

	s.updateConnectionActivity(conn)

	event, err := room.rules.ParseAction(conn.PlayerID, action)
	if err != nil {
		log.Printf("handleAction: dropped an input of player %s: %q", conn.PlayerID, err)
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

// handleSetSpectator makes the sender a spectator or a player, if it may switch (see
// setSpectator), and then sends the room a full update and the list of its spectators. A message
// that changes nothing is dropped without an answer, as is one that does not name the role.
func (s *Server) handleSetSpectator(conn *Connection, req types.SetSpectatorRequest) {
	room, _, exists := s.findRoomAndPlayer(conn, conn.RoomID, conn.PlayerID)
	if !exists {
		log.Printf("handleSetSpectator: Failed for find room %s or player %s", conn.RoomID, conn.PlayerID)
		return
	}
	s.updateConnectionActivity(conn)
	if req.IsSpectator != nil && room.setSpectator(conn.PlayerID, *req.IsSpectator) {
		s.queueFullUpdate(room.ID)
		s.spectatorUpdateQueue <- SpectatorUpdateQueueItem{RoomID: room.ID}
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
		settings = &types.RoomSettings{RoomName: room.name}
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
	return result
}

// handleExitGame handles a player exiting a game
func (s *Server) handleExitGame(conn *Connection, _ types.ExitGameRequest) {
	room, player, exists := s.findRoomAndPlayer(conn, conn.RoomID, conn.PlayerID)

	if !exists {
		log.Printf("handleExitGame: Failed for find room %s or player %s", conn.RoomID, conn.PlayerID)
		return
	}

	// Remove player from room
	room.RemovePlayer(player.ID)

	// Remove connection from room
	s.removeConnectionForRoom(conn, room)

	s.gameStateUpdateQueue <- GameUpdateQueueItem{RoomID: room.ID, Update: &types.GameUpdate{FullUpdate: true}}

	conn.WriteMutex.Lock()
	conn.RoomID, conn.nobodySince = "", time.Now()
	if err := conn.writeLocked(types.Message{
		Type:    "ExitGameResponse",
		Payload: util.Must(json.Marshal(types.ExitGameResponse{Success: true})),
	}); err != nil {
		log.Printf("Failed to send ExitGameResponse to connection %s: %v", conn.ID, err)
	}
	conn.WriteMutex.Unlock()

	log.Printf("Player %s exited game room %s", player.ID, room.ID)

	s.spectatorUpdateQueue <- SpectatorUpdateQueueItem{RoomID: room.ID}
}

// registerPlayer makes conn a connection of the player that req names, for the account that sent it, and reports whether that changed the
// game master of the room. It refuses with an error of claimConnection, and then changes nothing. The player is
// checked and gets its connection in one hold of the room's LockObject, so nobody can take its place in
// between, and everybody afterwards finds it connected: serverLock is held until the server has the
// connection too.
func (s *Server) registerPlayer(conn *Connection, room *GameRoom, req types.RejoinGameRequest, account string) (*ConnectedPlayer, bool, error) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()

	player, err := room.claimConnection(req.PlayerID, req.PlayerToken, account)
	if err != nil {
		return nil, false, err
	}
	conn.RoomID = room.ID
	conn.PlayerID = player.ID
	conn.isBot = player.IsBot
	if _, exists := s.connectionsByRoom[room.ID]; !exists {
		s.connectionsByRoom[room.ID] = make(map[string]*Connection)
	}
	s.connectionsByRoom[room.ID][conn.ID] = conn
	s.recordActivityLocked(room.ID, conn.isBot)
	return player, s.syncConnectedPlayersLocked(room.ID), nil
}

func (s *Server) removeConnectionForRoom(conn *Connection, room *GameRoom) {
	s.serverLock.Lock()
	if _, exists := s.connectionsByRoom[room.ID]; exists {
		delete(s.connectionsByRoom[room.ID], conn.ID)
		if len(s.connectionsByRoom[room.ID]) == 0 {
			delete(s.connectionsByRoom, room.ID)
		}
	}
	s.recordActivityLocked(room.ID, conn.isBot)
	gameMasterChanged := s.syncConnectedPlayersLocked(room.ID)
	s.serverLock.Unlock()
	if gameMasterChanged {
		s.queueFullUpdate(room.ID)
	}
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

func (s *Server) findRoomAndPlayer(conn *Connection, roomID string, playerID string) (*GameRoom, *ConnectedPlayer, bool) {
	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists {
		s.sendErrorMessage(conn, "Room not found")
		return nil, nil, false
	}
	player, exists := room.GetPlayer(playerID)
	if !exists {
		s.sendErrorMessage(conn, "Player not found")
		return nil, nil, false
	}
	return room, player, true
}
