package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/util"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	otellog "go.opentelemetry.io/otel/log"
)

// TODO move to constants.go
const (
	FULL_UPDATE_INTERVAL = 10 * 1000 * time.Millisecond
	// Time to keep inactive rooms before cleanup
	ROOM_CLEANUP_INTERVAL = 1 * time.Minute
	ROOM_INACTIVE_TIMEOUT = 10 * time.Minute
	// The same while a person is connected, who may only watch and so send nothing. It ends, so
	// that a forgotten tab does not hold a room forever. Training and stepped rooms do not have it
	ROOM_CONNECTED_INACTIVE_TIMEOUT = 4 * time.Hour
	// Time a room may go without a connection or activity of a person, whether bots play on
	// in it or nobody does. It leaves a person time to reload the page or get their connection
	// back. Training and stepped rooms have only ROOM_INACTIVE_TIMEOUT
	ROOM_UNATTENDED_TIMEOUT = 1 * time.Minute
	// Time a bot player may be in a room without a connection
	BOT_CONNECT_TIMEOUT = 30 * time.Second
	// Time a write to a WebSocket connection may take before the connection is closed
	WEBSOCKET_WRITE_TIMEOUT = 10 * time.Second
	// Time between two pings to a WebSocket connection. Browsers and the WebSocket libraries of the
	// clients answer them by themselves
	WEBSOCKET_PING_INTERVAL = 10 * time.Second
	// Time after which a WebSocket connection from which nothing came, not even the answer to a ping,
	// is closed
	WEBSOCKET_SILENCE_TIMEOUT = 30 * time.Second
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for demo
	},
}

// GameUpdateQueueItem represents a request to update a game room
type GameUpdateQueueItem struct {
	RoomID string
	// Update is sent as it is, unless it is a full update without a Seq: that one asks
	// for the states at the time it is sent
	Update *types.GameUpdate
}

// SpectatorUpdateQueueItem represents a request to update spectators
type SpectatorUpdateQueueItem struct {
	RoomID string
}

// Connection represents a WebSocket connection
type Connection struct {
	ID         string
	connection *websocket.Conn
	// RoomID and PlayerID are the room that the connection is one of, or empty, and its player. They are guarded
	// by serverLock (see placeOf): a connection follows its player into another zone
	RoomID   string
	PlayerID string
	// isBot is whether the player is a bot player, or nobody: an enemy controller
	isBot bool
	// isController is whether the connection controls, or has controlled, the enemies of its room.
	// It is written with serverLock held
	isController bool
	WriteMutex   sync.Mutex
	// client is the client of the request that opened the connection, and the zero value
	// while the client limits are off
	client netip.Prefix
}

// writeLocked writes a message to the connection. A client that stopped reading blocks the write
// once the buffers are full, so one that takes longer than WEBSOCKET_WRITE_TIMEOUT closes the
// connection: its read goroutine then handles the disconnect, and the writes that wait for
// WriteMutex fail at once. The caller must hold WriteMutex.
func (c *Connection) writeLocked(message types.Message) error {
	if err := c.connection.SetWriteDeadline(time.Now().Add(WEBSOCKET_WRITE_TIMEOUT)); err != nil {
		return err
	}
	err := c.connection.WriteJSON(message)
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		// The writes after it get the same error, and find the connection closed
		if c.connection.Close() == nil {
			log.Printf("Closed connection %s: a write took longer than %v", c.ID, WEBSOCKET_WRITE_TIMEOUT)
		}
	}
	return err
}

// Server handles WebSocket connections and game state
type Server struct {
	// game is what the rooms of the server run
	game engine.Game

	// Message queue for room updates
	gameStateUpdateQueue chan GameUpdateQueueItem

	// Message queue for spectator updates
	spectatorUpdateQueue chan SpectatorUpdateQueueItem

	// Map of roomID -> connectionID -> connection
	connectionsByRoom map[string]map[string]*Connection

	// Map of roomID -> last activity time
	lastActivity map[string]time.Time

	// Map of roomID -> when a person was last seen in the room: by the cleanup, which finds
	// their connection, or by any activity of a person, as recordActivityLocked records it (a
	// connect or disconnect, a message, an HTTP join, action or change of settings). A room
	// without an entry gets one when the cleanup first sees it
	lastPersonConnected map[string]time.Time

	// Mutex for server-wide operations
	serverLock sync.Mutex

	// Track game rooms
	roomManager *RoomManager

	// trainingStepAPIEnabled marks a server for training: it allows stepped rooms, the
	// training step endpoint and accelerated rooms, and lifts MaxRooms
	trainingStepAPIEnabled bool

	// siem sends SIEM events, and nothing without WithLoggerProvider
	siem siemEvents

	// peers finds the rooms this server does not hold. It is nil without WithPeers
	peers *peers

	// limits are the client limits, and nil without WithClientLimits
	limits *clientLimits

	// botModels caches the Bot Service's models for GET /api/botModels
	botModels botModelsCache

	// enemyControl is how the server gets controllers for the enemies of its rooms (see
	// enemy_control.go)
	enemyControl enemyControlSettings
	// enemyControls is what the server knows of the controller of each room that had one or was
	// asked for, by room ID. It is guarded by serverLock
	enemyControls map[string]*enemyControl

	// pingInterval and silenceTimeout are WEBSOCKET_PING_INTERVAL and WEBSOCKET_SILENCE_TIMEOUT. Tests
	// shorten them
	pingInterval, silenceTimeout time.Duration

	// newRoomCode draws a code for a new room. Tests replace it, to choose the codes
	newRoomCode func() string

	// worlds saves the worlds, and is nil without WithWorldStore
	worlds *worldSaver

	// beforeAddRoom, unless it is nil, is called before a created room is added. Tests set it
	// to change the rooms after HandleCreateGame has first checked them
	beforeAddRoom func()
}

// TrainingStepAPIEnvVar is the environment variable that does what WithTrainingStepAPI
// does when set to "true".
const TrainingStepAPIEnvVar = "TRAINING_STEP_API_ENABLED"

// MaxSteppedRooms is the most stepped rooms that may exist at once.
const MaxSteppedRooms = 256

// MaxRooms is the most rooms, not counting stepped ones, that may exist at once while the
// training step API is disabled.
const MaxRooms = 50

// maxRoomCodeDraws is the most codes a new room draws to find one that no other room has.
const maxRoomCodeDraws = 100

// errNoFreeRoomCode is the refusal of a room because every code it drew was taken.
var errNoFreeRoomCode = errors.New("no free room code")

// ServerOption customizes a Server at construction.
type ServerOption func(*Server)

// WithTrainingStepAPI enables or disables stepped rooms, the training step endpoint and
// accelerated rooms, which are training rooms with a tick multiplier above 1. They are
// disabled by default. Enabling them lifts MaxRooms.
func WithTrainingStepAPI(enabled bool) ServerOption {
	return func(s *Server) {
		s.trainingStepAPIEnabled = enabled
	}
}

// WithLoggerProvider makes the server send SIEM events to provider. Without it, or with nil,
// it sends none. The server emits them while it holds locks, so the provider must only
// queue them.
func WithLoggerProvider(provider otellog.LoggerProvider) ServerOption {
	return func(s *Server) {
		s.siem = newSIEMEvents(provider)
	}
}

// NewServer creates a new game server, whose rooms run game
func NewServer(game engine.Game, opts ...ServerOption) *Server {
	server := &Server{
		game:                 game,
		gameStateUpdateQueue: make(chan GameUpdateQueueItem, 100), // Buffer size of 100
		spectatorUpdateQueue: make(chan SpectatorUpdateQueueItem, 100),
		connectionsByRoom:    make(map[string]map[string]*Connection),
		lastActivity:         make(map[string]time.Time),
		lastPersonConnected:  make(map[string]time.Time),
		roomManager:          NewRoomManager(),
		pingInterval:         WEBSOCKET_PING_INTERVAL,
		silenceTimeout:       WEBSOCKET_SILENCE_TIMEOUT,
		newRoomCode:          util.GenerateRoomCode,
		enemyControl:         newEnemyControlSettings(),
		enemyControls:        make(map[string]*enemyControl),
	}
	for _, opt := range opts {
		opt(server)
	}
	if server.limits != nil {
		server.limits.onOver = server.siem.clientLimited
	}
	server.siem.serverStarted()
	server.startWorlds()

	// Start the update worker
	go server.runProcessGameUpdateQueue()

	// Start the spectator update worker
	go server.runProcessSpectatorUpdateQueue()

	// Start a periodic check to ensure all rooms get updated occasionally
	go server.runPeriodicUpdates()

	// Start the inactive room cleanup worker
	go server.runCleanupInactiveRooms()

	// Start the worker that looks for players without a connection
	go server.runPlayerChecks()

	// Start the worker that asks the Bot Service to control enemies
	go server.runEnemyControl()

	// Note: Per-room tick loops are started when rooms are added via AddGameRoomAndStartTick

	return server
}

// HandleWebSocket handles incoming WebSocket connections. A connection for a room that a
// peer holds, named by the query parameter roomId, is passed on to that peer.
func (s *Server) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	if roomID := r.URL.Query().Get("roomId"); roomID != "" && websocket.IsWebSocketUpgrade(r) {
		if _, exists := s.roomManager.GetGameRoom(roomID); !exists && s.passOn(w, r, nil, roomKeyID, roomID) {
			return
		}
	}

	// Upgrade HTTP connection to WebSocket
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Error upgrading connection: %v", err)
		return
	}

	// Create new connection
	connID := uuid.New().String()
	conn := &Connection{
		ID:         connID,
		connection: ws,
		client:     s.limits.clientOf(r),
	}

	// Handle connection
	go s.handleConnection(conn)
}

// withPingTimes makes the server ping its connections every interval, and close one from which nothing
// came for silence. Tests use it to wait less.
func withPingTimes(interval, silence time.Duration) ServerOption {
	return func(s *Server) {
		s.pingInterval, s.silenceTimeout = interval, silence
	}
}

// sendPings pings a connection every interval until done is closed or a ping cannot be sent, which
// closes the connection. A ping may be sent while another goroutine writes a message.
func (c *Connection) sendPings(interval time.Duration, done <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			if err := c.connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(WEBSOCKET_WRITE_TIMEOUT)); err != nil {
				_ = c.connection.Close()
				return
			}
		}
	}
}

// closeWhenSilent makes reads of a connection fail once nothing has come from it for timeout, be it a
// message, a ping or the answer to one. The returned function starts the time over, and the reader calls
// it before each read. Only the goroutine that reads may call either.
func (c *Connection) closeWhenSilent(timeout time.Duration) (heard func()) {
	heard = func() { _ = c.connection.SetReadDeadline(time.Now().Add(timeout)) }
	answerPing := c.connection.PingHandler()
	c.connection.SetPingHandler(func(data string) error {
		heard()
		return answerPing(data)
	})
	c.connection.SetPongHandler(func(string) error {
		heard()
		return nil
	})
	return heard
}

// handleConnection processes messages from a WebSocket connection, until it is closed or silent for too
// long
func (s *Server) handleConnection(conn *Connection) {
	done := make(chan struct{})
	defer func() {
		close(done)
		_ = conn.connection.Close()
		// Handle unexpected disconnection
		s.handleDisconnect(conn)
	}()
	heard := conn.closeWhenSilent(s.silenceTimeout)
	go conn.sendPings(s.pingInterval, done)

	for {
		// Read message from WebSocket
		heard()
		var msg types.Message
		err := conn.connection.ReadJSON(&msg)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				log.Printf("Closed connection %s: nothing came from it for %v", conn.ID, s.silenceTimeout)
			} else if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				// Don't log every normal closure, it clutters the logs
				if roomID, _ := s.placeOf(conn); roomID != "" {
					log.Printf("Connection %s closed normally from room %s", conn.ID, roomID)
				}
			} else {
				log.Printf("Error reading message: %v", err)
			}
			break
		}

		// The controller of a room's enemies sends their actions and nothing else
		if conn.isController && msg.Type != "ActorActions" {
			continue
		}

		// Process message based on type
		switch msg.Type {
		case "RejoinGame":
			var req types.RejoinGameRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling RejoinGame payload: %v", err)
				continue
			}
			s.handleRejoinGame(conn, req)

		case "Key":
			var req types.KeyStatusRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling KeyStatus payload: %v", err)
				continue
			}
			s.handleAction(conn, types.Action{Type: "key", Key: req.Key, IsDown: req.IsDown})

		case "ClientState":
			var req types.ClientStateRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling ClientState payload: %v", err)
				continue
			}
			s.handleAction(conn, types.Action{Type: "direction", Direction: req.Direction})

		case "Click":
			var req types.PlayerClickRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling ClickStatus payload: %v", err)
				continue
			}
			s.handleAction(conn, types.Action{Type: "click", X: req.X, Y: req.Y, IsDown: req.IsDown, Button: req.Button})

		case "Action":
			var action types.Action
			if err := json.Unmarshal(msg.Payload, &action); err != nil {
				log.Printf("Error unmarshalling Action payload: %v", err)
				continue
			}
			s.handleAction(conn, action)

		case "SetSpectator":
			var req types.SetSpectatorRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling SetSpectator payload: %v", err)
				continue
			}
			s.handleSetSpectator(conn, req)

		case "ExitGame":
			var req types.ExitGameRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling ExitGame payload: %v", err)
				continue
			}
			s.handleExitGame(conn, req)

		// The errors of these two are not logged: they may quote a token
		case "ControlEnemies":
			var req types.ControlEnemiesRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling ControlEnemies payload")
				continue
			}
			s.handleControlEnemies(conn, req)

		case "ActorActions":
			var req types.ActorActionsRequest
			if err := json.Unmarshal(msg.Payload, &req); err != nil {
				log.Printf("Error unmarshalling ActorActions payload")
				continue
			}
			s.handleActorActions(conn, req)

		default:
			log.Printf("Unknown message type: %s", msg.Type)
		}
	}
}

// handleDisconnect handles unexpected disconnections. If its player is on its way into another zone, the loss counts
// after the arrival.
func (s *Server) handleDisconnect(conn *Connection) {
	roomID, playerID := s.placeOf(conn)
	// If connection is not associated with a room, nothing to do
	if roomID == "" {
		return
	}

	if conn.isController {
		s.loseController(conn, "its controller's connection closed")
		return
	}

	s.serverLock.Lock()
	// It may have followed its player since
	roomID = conn.RoomID
	s.recordActivityLocked(roomID, conn.isBot)
	s.dropConnectionLocked(conn)
	room, exists := s.roomManager.GetGameRoom(roomID)
	playerConnected := exists && s.isConnectedLocked(room.world, playerID)
	newlyMastered := s.syncConnectedPlayersLocked(roomID)
	s.serverLock.Unlock()
	log.Printf("Handling disconnect for connection %s from room %s", conn.ID, roomID)
	s.queueFullUpdates(newlyMastered)

	if exists && !playerConnected {
		if conn.isBot {
			// A bot player never rejoins, so it would only hold a place
			s.removeBotPlayer(room.world, playerID)
		} else if zone := room.world.zoneOf(playerID); zone != nil {
			// The key releases can no longer arrive. A player that has already rejoined on
			// another connection started over there, and keeps the keys it pressed since.
			s.releaseHeldKeys(zone, playerID)
		}
	}

	s.spectatorUpdateQueue <- SpectatorUpdateQueueItem{RoomID: roomID}
}

// isConnectedLocked reports whether a player or spectator has a connection to any room of a world. The caller must
// hold serverLock.
func (s *Server) isConnectedLocked(w *world, playerID string) bool {
	for _, zone := range w.zones {
		for _, conn := range s.connectionsByRoom[zone.ID] {
			if conn.PlayerID == playerID {
				return true
			}
		}
	}
	return false
}

// removeBotPlayer removes a bot player from a world and shows that to the others.
func (s *Server) removeBotPlayer(w *world, playerID string) {
	zone := w.remove(playerID)
	if zone == nil {
		return
	}
	s.queueFullUpdate(zone.ID)
	log.Printf("Removed bot player %s, which has no connection, from room %s", playerID, zone.ID)
}

// syncConnectedPlayersLocked tells the world of a room which of its players have a connection, from the
// connections the server holds for its rooms, and returns the IDs of the rooms whose game master changed.
// Telling the world the whole set under serverLock keeps it in step with connectionsByRoom, also when a
// connection moves to another player. The caller must hold serverLock, which comes before the
// LockObject of a room.
func (s *Server) syncConnectedPlayersLocked(roomID string) []string {
	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists {
		return nil
	}
	connected := make(map[string]bool)
	for _, zone := range room.world.zones {
		for _, conn := range s.connectionsByRoom[zone.ID] {
			if !conn.isController {
				connected[conn.PlayerID] = true
			}
		}
	}
	room.world.setConnected(connected)
	var changed []string
	for _, zone := range room.world.zones {
		if zone.updateGameMaster() {
			changed = append(changed, zone.ID)
		}
	}
	return changed
}

// queueFullUpdates is queueFullUpdate for several rooms.
func (s *Server) queueFullUpdates(roomIDs []string) {
	for _, roomID := range roomIDs {
		s.queueFullUpdate(roomID)
	}
}

// queueFullUpdate asks for a full update of a room, read when it is sent.
func (s *Server) queueFullUpdate(roomID string) {
	s.gameStateUpdateQueue <- GameUpdateQueueItem{RoomID: roomID, Update: &types.GameUpdate{FullUpdate: true}}
}

// checkGameMasters passes on the role of each game master that has been without a connection for
// GameMasterTimeout, if there is a candidate, and shows the change to the room.
func (s *Server) checkGameMasters() {
	for _, roomID := range s.roomManager.GetGameRoomIDs() {
		room, exists := s.roomManager.GetGameRoom(roomID)
		if exists && room.updateGameMaster() {
			s.queueFullUpdate(roomID)
		}
	}
}

// recordActivityLocked records that something happened in a room, which keeps the cleanup from
// removing it, unless a bot player did it: only people keep a room alive. Any activity of a
// person counts as the person being there, for isUnattendedLocked too. The caller must hold
// serverLock.
func (s *Server) recordActivityLocked(roomID string, byBot bool) {
	if !byBot {
		now := time.Now()
		s.lastActivity[roomID] = now
		s.lastPersonConnected[roomID] = now
	}
}

// forgetRoomLocked drops what the server records per room, for a room it removed, and closes the
// connection of its controller. The caller must hold serverLock.
func (s *Server) forgetRoomLocked(roomID string) {
	delete(s.lastActivity, roomID)
	delete(s.lastPersonConnected, roomID)
	s.forgetEnemyControlLocked(roomID)
}

// hasConnectedPersonLocked reports whether a person, player or spectator, has a connection to a
// room. The caller must hold serverLock.
func (s *Server) hasConnectedPersonLocked(roomID string) bool {
	for _, conn := range s.connectionsByRoom[roomID] {
		if !conn.isBot {
			return true
		}
	}
	return false
}

// hasPersonInWorldLocked is hasConnectedPersonLocked for all rooms of a world.
func (s *Server) hasPersonInWorldLocked(w *world) bool {
	return slices.ContainsFunc(w.zones, func(zone *GameRoom) bool { return s.hasConnectedPersonLocked(zone.ID) })
}

// isInactiveLocked reports whether a world has been without activity in any room for too long: for
// ROOM_CONNECTED_INACTIVE_TIMEOUT while a person is connected, and otherwise, as always in a
// training or stepped room, for ROOM_INACTIVE_TIMEOUT. The caller must hold serverLock.
func (s *Server) isInactiveLocked(w *world, now time.Time) bool {
	timeout := ROOM_INACTIVE_TIMEOUT
	if first := w.first(); !first.IsTrainingMode() && !first.IsStepped() && s.hasPersonInWorldLocked(w) {
		timeout = ROOM_CONNECTED_INACTIVE_TIMEOUT
	}
	return !slices.ContainsFunc(w.zones, func(zone *GameRoom) bool { return now.Sub(s.lastActivity[zone.ID]) <= timeout })
}

// isUnattendedLocked reports whether a world has had no connection of a person in any room for
// ROOM_UNATTENDED_TIMEOUT, and records the time if it has one now. A training room or a stepped
// room is never unattended: its client may drive it over HTTP alone. The caller must hold
// serverLock.
func (s *Server) isUnattendedLocked(w *world, now time.Time) bool {
	first := w.first()
	if first.IsTrainingMode() || first.IsStepped() {
		return false
	}
	var last time.Time
	for _, zone := range w.zones {
		if seen := s.lastPersonConnected[zone.ID]; seen.After(last) {
			last = seen
		}
	}
	if last.IsZero() || s.hasPersonInWorldLocked(w) {
		s.lastPersonConnected[first.ID] = now
		return false
	}
	return now.Sub(last) > ROOM_UNATTENDED_TIMEOUT
}

// runProcessGameUpdateQueue processes the game update queue
func (s *Server) runProcessGameUpdateQueue() {
	for {
		s.processGameUpdateQueue()
	}
}

func (s *Server) processGameUpdateQueue() {
	update := <-s.gameStateUpdateQueue
	go func() {
		_ = s.sendGameUpdate(update)
	}()
}

// sendGameUpdate sends the game state update to all connections to the room
func (s *Server) sendGameUpdate(update GameUpdateQueueItem) error {
	room, exists := s.roomManager.GetGameRoom(update.RoomID)
	if !exists {
		return nil
	}

	// Collect connections, each with its player: a rejoin can change that meanwhile
	type recipient struct {
		conn         *Connection
		playerID     string
		isController bool
	}
	s.serverLock.Lock()
	recipients := make([]recipient, 0)
	for _, conn := range s.connectionsByRoom[update.RoomID] {
		recipients = append(recipients, recipient{conn: conn, playerID: conn.PlayerID, isController: conn.isController})
	}
	s.serverLock.Unlock()
	if len(recipients) == 0 {
		return nil
	}

	// Read the states now if this only asks for a full update; others carry their own
	updateMessage := update.Update
	if update.Update.FullUpdate && update.Update.Seq == 0 {
		updateMessage = fullUpdate(room)
	}

	// If this is a training game with accelerated tick rate, check if we should throttle spectator updates
	shouldThrottle := room.ShouldThrottleSpectatorUpdate()

	// Encoded once for everyone who gets the same
	payloads := make(map[*types.GameUpdate]json.RawMessage)
	for _, to := range recipients {
		// For training games, skip this update for spectators due to throttling, to
		// maintain a viewable frame rate
		if shouldThrottle && room.isSpectator(to.playerID) {
			continue
		}
		// One that has gone into another zone, whose connection has not followed yet, no longer sees this one.
		// One that has exited on another connection does, and so sees its hero go
		if _, inRoom := room.GetPlayer(to.playerID); !inRoom && !to.isController && room.world.isMember(to.playerID) {
			continue
		}
		seen := updateMessage
		if view, limited := updateMessage.Views[to.playerID]; limited {
			if view == nil {
				continue
			}
			seen = view
		}
		payload, encoded := payloads[seen]
		if !encoded {
			var err error
			if payload, err = json.Marshal(seen); err != nil {
				// Marshalling fails on a state with a NaN, a known issue. Drop such an update
				log.Printf("sendGameUpdate:Error marshalling GameState: %v. %v", err, seen)
				return nil
			}
			payloads[seen] = payload
		}

		go func() {
			// Ignore write errors - connections may have been closed
			_ = s.writeToRoomConnection(update.RoomID, to.conn, types.Message{Type: "GameState", Payload: payload})
		}()
	}

	return nil
}

// writeToRoomConnection writes a message about a room to one of its connections. Callers
// run it on a goroutine per connection, so that a connection that stopped reading holds
// up nobody but itself, until writeLocked closes it. It drops the message if the
// connection has left the room since: a client that went on to another room must not see
// updates of the old one after the RejoinGameResponse, which waits for WriteMutex too.
func (s *Server) writeToRoomConnection(roomID string, conn *Connection, message types.Message) error {
	// Lock the connection before writing to prevent concurrent writes
	conn.WriteMutex.Lock()
	defer conn.WriteMutex.Unlock()

	s.serverLock.Lock()
	_, inRoom := s.connectionsByRoom[roomID][conn.ID]
	s.serverLock.Unlock()
	if !inRoom {
		return nil
	}
	return conn.writeLocked(message)
}

func (s *Server) runProcessSpectatorUpdateQueue() {
	for {
		s.processSpectatorUpdateQueue()
	}
}

func (s *Server) processSpectatorUpdateQueue() {
	update := <-s.spectatorUpdateQueue
	go func() {
		_ = s.sendSpectatorUpdate(update)
	}()
}

func (s *Server) sendSpectatorUpdate(update SpectatorUpdateQueueItem) error {
	// Build the spectator update from the GameObject states
	room, exists := s.roomManager.GetGameRoom(update.RoomID)
	if !exists {
		return nil
	}

	// Sent also when it is empty, or the clients would keep showing the last spectator that left
	spectators, seq := room.nextSpectatorList()
	payload := types.SpectatorUpdate{
		Seq:        seq,
		Spectators: spectators,
	}

	// Send update to all connections in this room, but not to the controller of its enemies
	connectionsToUpdate := make([]*Connection, 0)
	s.serverLock.Lock()
	for _, conn := range s.connectionsByRoom[update.RoomID] {
		if !conn.isController {
			connectionsToUpdate = append(connectionsToUpdate, conn)
		}
	}
	s.serverLock.Unlock()

	message := types.Message{Type: "Spectators", Payload: util.Must(json.Marshal(payload))}
	for _, conn := range connectionsToUpdate {
		go func() {
			if err := s.writeToRoomConnection(update.RoomID, conn, message); err != nil {
				log.Printf("sendSpectatorUpdate:Error sending Spectators to connection %s: %v. %v", conn.ID, err, spectators)
			}
		}()
	}

	return nil
}

// runPeriodicUpdates ensures that all rooms get updated occasionally
func (s *Server) runPeriodicUpdates() {
	for {
		time.Sleep(FULL_UPDATE_INTERVAL)
		s.triggerPeriodicUpdates()
	}
}

// triggerPeriodicUpdates triggers updates for all rooms
func (s *Server) triggerPeriodicUpdates() {

	// Send full updates to all rooms
	roomIDs := s.roomManager.GetGameRoomIDs()
	for _, roomID := range roomIDs {
		s.gameStateUpdateQueue <- GameUpdateQueueItem{
			RoomID: roomID,
			Update: &types.GameUpdate{FullUpdate: true},
		}
	}
}

// runCleanupInactiveRooms ensures that inactive rooms are cleaned up
func (s *Server) runCleanupInactiveRooms() {
	for {
		time.Sleep(ROOM_CLEANUP_INTERVAL)
		s.cleanupInactiveRooms()
	}
}

// cleanupInactiveRooms removes the rooms that are inactive, have no people in them, or have
// had no person connected for a while, and in the other rooms the bot players that never
// connected
func (s *Server) cleanupInactiveRooms() {
	s.removeInactiveRooms()
	s.removeUnconnectedBots()
}

// removeInactiveRooms removes the rooms that are inactive, have no people in them, or have had
// no person connected for ROOM_UNATTENDED_TIMEOUT. A person who closed the page stays a player
// of the room, so without the last check an abandoned room, and the bots playing in it, would
// stay until it is inactive.
func (s *Server) removeInactiveRooms() {
	// At the same time, as each of them may wait for the database
	var removing sync.WaitGroup
	for _, w := range s.roomManager.listWorlds() {
		removing.Go(func() { s.removeWorldIfIdle(w) })
	}
	removing.Wait()
}

// removeUnconnectedBots removes the bot players that have no connection BOT_CONNECT_TIMEOUT
// after they joined. A bot joins before it connects, so one that never did has no connection to
// lose.
func (s *Server) removeUnconnectedBots() {
	for _, roomID := range s.roomManager.GetGameRoomIDs() {
		room, exists := s.roomManager.GetGameRoom(roomID)
		if !exists {
			continue
		}
		botIDs := room.botsJoinedBefore(time.Now().Add(-BOT_CONNECT_TIMEOUT))
		if len(botIDs) == 0 {
			continue
		}
		s.serverLock.Lock()
		unconnected := slices.DeleteFunc(botIDs, func(botID string) bool { return s.isConnectedLocked(room.world, botID) })
		s.serverLock.Unlock()
		// Removing a player waits for the simulation lock, so never while holding serverLock
		for _, botID := range unconnected {
			s.removeBotPlayer(room.world, botID)
		}
	}
}

// addRoomWithFreeCode adds a new room that is no world under a code that no other room or world has, on this server or, as
// far as the peers can be asked, on theirs. It starts the room's tick loop, unless it is a
// stepped one. It returns errNoFreeRoomCode if every code it drew was taken, and otherwise the
// errors of AddGameRoomBelowLimit, whose onAdd this is.
func (s *Server) addRoomWithFreeCode(ctx context.Context, room *GameRoom, onAdd func()) error {
	askPeers := s.peers != nil
	for range maxRoomCodeDraws {
		// Nobody else has the room yet, so its code can still change
		room.world.setCode(s.newRoomCode())
		if askPeers {
			owner, err := s.peers.findOwner(ctx, roomKeyCode, room.RoomCode)
			if err != nil {
				// A room whose code may be taken is better than none while a pod restarts
				log.Printf("Could not ask the peers for the code of new room %s, so only this server's are checked: %v", room.ID, err)
				askPeers = false
			} else if owner != "" {
				continue
			}
		}

		var err error
		if room.IsStepped() {
			// A stepped room has no tick loop; it advances only when stepped
			err = s.roomManager.AddGameRoomBelowLimit(room, MaxSteppedRooms, onAdd)
		} else {
			err = s.AddGameRoomAndStartTick(room, onAdd)
		}
		if !errors.Is(err, errRoomCodeTaken) {
			return err
		}
	}
	return errNoFreeRoomCode
}

// AddGameRoomAndStartTick adds a room to the room manager and starts its tick loop, unless
// AddGameRoomBelowLimit refuses it, whose onAdd and errors these are.
// Each tick runs on its own goroutine. Ticks that fall behind wait for the room's
// simulation lock and run one after another, each up to the sim clock's time by then.
func (s *Server) AddGameRoomAndStartTick(room *GameRoom, onAdd func()) error {
	if err := s.roomManager.AddGameRoomBelowLimit(room, s.maxRooms(), onAdd); err != nil {
		return err
	}
	s.startTicks(room.world)
	return nil
}

// GetRoom returns a game room by ID. This is primarily intended for testing.
func (s *Server) GetRoom(roomID string) (*GameRoom, bool) {
	return s.roomManager.GetGameRoom(roomID)
}
