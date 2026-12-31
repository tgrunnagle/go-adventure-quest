package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/util"
	"slices"
	"strings"

	"log"
	"maps"
	"math/rand"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ConnectedPlayer represents a connected player in the game
type ConnectedPlayer struct {
	ID    string
	Name  string
	Token string
	// account is the subject of the account that joined, or "" on a server without login. It is written
	// before others can find the player, and never changes
	account string
	// IsSpectator is whether the person has no player object and only watches, which clients can do in a
	// training room alone. It is written before the player is in the room, and never changes
	IsSpectator bool
	// IsBot marks a bot player: one that joined with isBot. It is the client's own word, so it
	// only takes rights away. A bot player does not keep its room alive, and leaves it with
	// its last connection
	IsBot bool
	// joinedAt is the wall-clock time at which the player was added to its room
	joinedAt time.Time
	// connected is whether the player has an open connection to its room, and wasConnected whether it
	// ever had one. They are guarded by the room's LockObject
	connected, wasConnected bool
	// tookPlace is whether the player took the place of an earlier one of its account or, without login, of its
	// username when it joined. It is written before the player is in the room, and never changes
	tookPlace bool
	// lostConnectionAt is the wall-clock time, by the room's clock, at which the player last
	// lost its connection, or joined if it never had one. It is guarded by the room's LockObject
	lostConnectionAt time.Time
}

// Default tick interval constants
const (
	DefaultTickInterval = 20 * time.Millisecond
	MinTickInterval     = 1 * time.Millisecond
	MaxTickInterval     = 1000 * time.Millisecond
	// SpectatorMinUpdateInterval is the minimum interval between spectator updates (~60 FPS)
	SpectatorMinUpdateInterval = 16 * time.Millisecond
)

// TickConfig holds configuration for room tick rate
type TickConfig struct {
	// TickInterval is the duration between game ticks. Default is 20ms.
	// Takes precedence over TickMultiplier if both are set.
	TickInterval time.Duration
	// TickMultiplier is a convenience multiplier for tick speed.
	// 1.0 = normal speed (20ms), 10.0 = 10x faster (2ms), 0.5 = half speed (40ms)
	TickMultiplier float64
}

// TrainingOptions holds configuration for training mode
type TrainingOptions struct {
	// Enabled indicates whether training mode is active
	Enabled bool
	// TickMultiplier for accelerated training (1.0 = normal, 10.0 = 10x speed)
	TickMultiplier float64
	// MaxGameDurationSec is the maximum game duration in seconds (0 = unlimited)
	MaxGameDurationSec int
	// DisableRespawnTimer enables instant respawn when true
	DisableRespawnTimer bool
	// DisableRespawn keeps a dead player dead until the room is reset. It overrides DisableRespawnTimer
	DisableRespawn bool
	// MaxKills is the maximum number of kills before game ends (0 = unlimited)
	MaxKills int
}

// SpectatorThrottler manages throttling of game state updates to spectators
// to prevent overwhelming browser clients at high tick rates
type SpectatorThrottler struct {
	mu          sync.Mutex
	lastUpdate  time.Time
	minInterval time.Duration
}

// GameRoom represents an instance of the game being played
type GameRoom struct {
	ID       string `json:"id"`
	Password string `json:"password"`
	RoomCode string `json:"roomCode"`
	// name is the room's name, which the game master may change while the room runs. It is
	// guarded by simLock; RoomName() reads it
	name string

	// simLock is the simulation lock: its holder is the only one that advances or
	// changes the room's simulation. Handling an event with everything it raises and
	// counts, a reset, a join, a leave, and reading the states that go into an update
	// hold it from start to end. It comes before LockObject and any player's
	// eventMutex: a holder of one of those must not wait for it. Nothing writes to a
	// connection while holding it.
	simLock sync.Mutex
	// updateSeq is the number of the room's last update. It is guarded by simLock
	updateSeq int64
	// LockObject guards the room's players, training state and game master
	LockObject sync.Mutex
	// gameMasterID is the ID of the player who may manage the room's bots, or ""
	// if there is none (see game_master.go). It is guarded by LockObject
	gameMasterID string
	// now reads the wall clock, for the connections of the players. It is set once during
	// construction
	now func() time.Time
	// Event manager for this room
	EventManager *GameEventManager
	// Object manager for this room
	ObjectManager *GameObjectManager
	// Last update time
	LastUpdateTime time.Time
	// Map of player ID -> player
	Players map[string]*ConnectedPlayer
	// rules is what the game does in this room, with its state. It is set once during
	// construction, and guarded by simLock but for the methods that engine.Ruleset names
	rules engine.Ruleset
	// gameName and botPlayers are what the game says of itself. They never change
	gameName   string
	botPlayers bool
	// seen holds the IDs of the objects that the client of each player with a limited view knows
	// (see view.go). It is guarded by simLock
	seen map[string]map[string]bool

	// Tick configuration
	TickInterval   time.Duration
	TickMultiplier float64

	// Training mode configuration
	TrainingOptions *TrainingOptions
	// Training state tracking
	// roomCreatedTime is set once during construction and never modified
	roomCreatedTime time.Time
	// trainingStartTime is the sim clock reading at the start of the current episode
	// (reset on each Reset() call). It must be accessed with LockObject held.
	trainingStartTime time.Time
	// trainingEpisode tracks the current episode number (incremented on reset)
	trainingEpisode int

	// SpectatorThrottler for limiting update rate to spectators in training mode
	spectatorThrottler *SpectatorThrottler

	// Tick goroutine management
	tickStopChan chan struct{}
	tickWg       sync.WaitGroup
	tickCallback func(*GameRoom, *game_objects.GameEvent)

	// clock is the room's sim clock. Every game object the room creates reads
	// simulation time from it. It is set once during construction.
	clock game_objects.Clock
	// random is the random source of the rules. It is seeded during construction and may be reseeded by a seeded reset.
	random *lockedRand
	// stepClock is the manual clock of a stepped room, and nil for every other
	// room. A stepped room has no tick goroutine; it advances only when stepped.
	stepClock *simclock.ManualClock
	// stepLock serialises the steps of a stepped room.
	stepLock sync.Mutex

	// trainedEnemies says that the room has actors that no player plays, and that the Bot Service may
	// control them: the room is no training room and was not created with scripted enemies. It never
	// changes
	trainedEnemies bool

	// creatorID is the ID of the player who created the room, the only one whose token may step a
	// stepped room. It is set once, before the room is added to the server
	creatorID string

	// siem sends the SIEM events of the room. It is set once during construction
	siem siemEvents
	// deathEvents limits the deaths that siem reports, also across resets. It is guarded by
	// simLock
	deathEvents deathEventLimit

	// creator is the client that created the room, and the zero value while the client
	// limits are off. It is an address, so it goes nowhere. It is set once during construction
	creator netip.Prefix
	// creatorAccount is the subject of the account that created the room, or "" without login. It is set once
	// during construction
	creatorAccount string

	// world is what the room is a room of, or nil if it is not saved (see worlds.go). It is set before anyone
	// else has the room
	world *roomWorld
	// closed is whether the room is about to be removed. Nothing changes a closed room, and nobody joins it. It
	// is written with both simLock and LockObject held, and read with either
	closed bool
	// arrivals counts the joins and the connections to players. It is guarded by LockObject
	arrivals int64
	// gone is closed when the room has been removed from the server
	gone     chan struct{}
	goneOnce sync.Once
}

// lockedRand is a random source guarded by a mutex: *rand.Rand is not safe for
// concurrent use.
type lockedRand struct {
	mu   sync.Mutex
	rand *rand.Rand
}

func newLockedRand(seed int64) *lockedRand {
	return &lockedRand{rand: rand.New(rand.NewSource(seed))} //nolint:gosec // G404: gameplay randomness, not security-sensitive
}

// Intn returns a pseudo-random int in [0, n). n must be positive.
func (l *lockedRand) Intn(n int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rand.Intn(n)
}

// Seed reseeds the random source.
func (l *lockedRand) Seed(seed int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rand.Seed(seed)
}

// roomConfig collects the values RoomOptions can set.
type roomConfig struct {
	clock     game_objects.Clock
	stepClock *simclock.ManualClock
	seed      int64
	hasSeed   bool
	// scriptedEnemies keeps the Bot Service from controlling enemies
	scriptedEnemies bool
	// savedState is the state of the rules that the room starts with, or nil for that of its map
	savedState json.RawMessage
	siem       siemEvents
	creator    netip.Prefix
	// creatorAccount is the subject of the account that creates the room, or "" without login
	creatorAccount string
	// now reads the wall clock, for the connections of the players
	now func() time.Time
}

// RoomOption customizes a GameRoom at construction.
type RoomOption func(*roomConfig)

// WithClock makes the room run its simulation on clock instead of a wall clock.
func WithClock(clock game_objects.Clock) RoomOption {
	return func(c *roomConfig) {
		c.clock = clock
	}
}

// AsStepped makes the room a stepped room: it runs on a new manual clock and
// advances only when stepped through the training step API. It overrides WithClock.
func AsStepped() RoomOption {
	return func(c *roomConfig) {
		c.stepClock = simclock.NewManualClock()
	}
}

// WithSeed seeds the room's random source, so that rooms built with the same seed,
// map and clock and fed the same inputs play out the same game. Without it a room
// seeds itself from real entropy.
func WithSeed(seed int64) RoomOption {
	return func(c *roomConfig) {
		c.seed = seed
		c.hasSeed = true
	}
}

// withScriptedEnemies keeps the Bot Service from controlling the room's enemies.
func withScriptedEnemies() RoomOption {
	return func(c *roomConfig) {
		c.scriptedEnemies = true
	}
}

// withSavedState makes the room start with a state that the rules of another one have saved. The room cannot
// be made if the rules do not know it: the error is a cannotOpenError.
func withSavedState(state json.RawMessage) RoomOption {
	return func(c *roomConfig) {
		c.savedState = state
	}
}

// withSIEMEvents makes the room report its deaths and leaves through siem.
// Whoever creates or removes the room, or adds a player, reports that.
func withSIEMEvents(siem siemEvents) RoomOption {
	return func(c *roomConfig) {
		c.siem = siem
	}
}

// withCreator makes the room count as one of the open rooms of a client.
func withCreator(client netip.Prefix) RoomOption {
	return func(c *roomConfig) {
		c.creator = client
	}
}

// withCreatorAccount makes the player that the room is created with one of an account.
func withCreatorAccount(account string) RoomOption {
	return func(c *roomConfig) {
		c.creatorAccount = account
	}
}

// NewGameRoom creates a new wall-clock game room with default tick configuration
func NewGameRoom(game engine.Game, id string, name string, password string, roomCode string, mapType game_maps.MapType, opts ...RoomOption) (*GameRoom, error) {
	return NewGameRoomWithTickConfig(game, id, name, password, roomCode, mapType, nil, opts...)
}

// NewGameRoomWithTickConfig creates a new wall-clock game room with custom tick configuration
func NewGameRoomWithTickConfig(game engine.Game, id string, name string, password string, roomCode string, mapType game_maps.MapType, tickConfig *TickConfig, opts ...RoomOption) (*GameRoom, error) {
	return NewGameRoomWithTrainingConfig(game, id, name, password, roomCode, mapType, tickConfig, nil, opts...)
}

// NewGameRoomWithTrainingConfig creates a new game room with training configuration, which runs
// game.
//
// Tick rate precedence (highest to lowest):
//  1. tickConfig.TickInterval (explicit interval always wins)
//  2. tickConfig.TickMultiplier (explicit multiplier)
//  3. trainingOptions.TickMultiplier (training mode multiplier, only if no tickConfig set)
//  4. DefaultTickInterval (20ms, 1x speed)
//
// The room runs on a wall clock unless an option such as WithClock supplies another sim clock.
func NewGameRoomWithTrainingConfig(game engine.Game, id string, name string, password string, roomCode string, mapType game_maps.MapType, tickConfig *TickConfig, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, error) {
	config := roomConfig{clock: simclock.NewWallClock(), now: time.Now}
	for _, opt := range opts {
		opt(&config)
	}
	if config.stepClock != nil {
		config.clock = config.stepClock
	}
	if config.clock == nil {
		return nil, errors.New("room clock must not be nil")
	}
	if !config.hasSeed {
		config.seed = rand.Int63() //nolint:gosec // G404: gameplay randomness, not security-sensitive
	}

	// Apply training tick multiplier only if no explicit tickConfig is provided
	effectiveTickConfig := tickConfig
	if trainingOptions != nil && trainingOptions.Enabled && trainingOptions.TickMultiplier > 0 {
		if effectiveTickConfig == nil {
			effectiveTickConfig = &TickConfig{}
		}
		// Only use training multiplier if tickConfig doesn't specify any tick rate
		if effectiveTickConfig.TickMultiplier == 0 && effectiveTickConfig.TickInterval == 0 {
			effectiveTickConfig.TickMultiplier = trainingOptions.TickMultiplier
		}
	}

	// Calculate tick interval from config
	tickInterval, tickMultiplier, err := calculateTickInterval(effectiveTickConfig)
	if err != nil {
		return nil, fmt.Errorf("invalid tick configuration: %v", err)
	}

	// Create and initialize the map
	baseMap, err := game.Maps().Load(mapType)
	if err != nil {
		return nil, fmt.Errorf("failed to create map: %v", err)
	}

	// Create spectator throttler for training mode
	var spectatorThrottler *SpectatorThrottler
	if trainingOptions != nil && trainingOptions.Enabled && tickMultiplier > 1 {
		spectatorThrottler = &SpectatorThrottler{
			// Initialize lastUpdate to far in the past to ensure the first call is not throttled
			lastUpdate:  time.Time{},
			minInterval: SpectatorMinUpdateInterval,
		}
	}

	// Create the room
	now := time.Now()
	room := &GameRoom{
		ID:                 id,
		name:               name,
		Password:           password,
		RoomCode:           roomCode,
		ObjectManager:      NewGameObjectManager(baseMap),
		LastUpdateTime:     now,
		Players:            make(map[string]*ConnectedPlayer),
		TickInterval:       tickInterval,
		TickMultiplier:     tickMultiplier,
		TrainingOptions:    trainingOptions,
		roomCreatedTime:    now,
		trainingStartTime:  config.clock.Now(),
		trainingEpisode:    1,
		spectatorThrottler: spectatorThrottler,
		clock:              config.clock,
		random:             newLockedRand(config.seed),
		stepClock:          config.stepClock,
		siem:               config.siem,
		creator:            config.creator,
		creatorAccount:     config.creatorAccount,
		now:                config.now,
		gameName:           game.Name(),
		botPlayers:         game.BotPlayers(),
		seen:               make(map[string]map[string]bool),
		gone:               make(chan struct{}),
	}

	room.EventManager = NewGameEventManager(func(eventType game_objects.EventType) bool { return room.rules.IsPublicEvent(eventType) })
	room.rules = game.NewRuleset(room)
	if config.savedState != nil {
		rules, canLoad := room.rules.(engine.SavedRuleset)
		if !canLoad {
			return nil, &cannotOpenError{"the game cannot save its rooms"}
		}
		if err := rules.Load(config.savedState); err != nil {
			return nil, &cannotOpenError{err.Error()}
		}
	}
	// There are no players yet, so whatever takes actions now belongs to the room
	room.trainedEnemies = !config.scriptedEnemies && !room.IsTrainingMode() && len(room.controllable()) > 0

	// Initialize map objects
	for _, object := range baseMap.GetOrderedObjects() {
		room.EventManager.SubscribeToAll(object)
	}

	return room, nil
}

// MaxRoomPlayers is the most players and spectators that a room holds together. The cost of a
// room grows faster than its players.
const MaxRoomPlayers = 16

// errRoomFull is the error of AddPlayer for a room that holds MaxRoomPlayers.
var errRoomFull = errors.New("room is full")

// errRoomClosed is the error of a change to a room that is about to be removed. A world can be woken again
// once the room is gone.
var errRoomClosed = errors.New("room is closed")

// errPlayerExists is the error of AddPlayer for a player that is already in the room.
var errPlayerExists = errors.New("player is already in the room")

// NAME_CONNECT_TIMEOUT is how long a player that has joined keeps its username to itself without having
// connected. A page connects right after its join, and without this another join in between would take the
// player from it.
const NAME_CONNECT_TIMEOUT = 10 * time.Second

// nameTakenError is the error of AddPlayer for the account or, without login, the username of a player that is
// playing in the room.
type nameTakenError struct {
	// name is that of the player in the room
	name string
}

func (e *nameTakenError) Error() string {
	return e.name + " is playing in this game"
}

// AddPlayer adds a player to the game room, unless it is there already, its account or username is playing, or the
// room is full or closed. In a room that is no training room it takes the place of the player with its account or,
// without login, its username, if that one has no connection. That, and the change of players, are one hold of
// LockObject, so no rejoin comes in between (see claimConnection).
func (r *GameRoom) AddPlayer(playerID string, player *ConnectedPlayer) error {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if r.closed {
		return errRoomClosed
	}
	// Check if player already exists
	if _, exists := r.Players[playerID]; exists {
		return errPlayerExists
	}
	now := r.now()
	before := r.playerBeforeLocked(player)
	if before != nil && (before.connected || !before.wasConnected && now.Sub(before.lostConnectionAt) < NAME_CONNECT_TIMEOUT) {
		return &nameTakenError{name: before.Name}
	}
	if before == nil && len(r.Players) >= MaxRoomPlayers {
		return errRoomFull
	}

	defer r.saveChangesLocked()
	r.arrivals++
	// Add player to the room. It has no connection yet
	player.joinedAt = time.Now()
	player.connected, player.wasConnected = false, false
	player.lostConnectionAt = now
	player.tookPlace = before != nil
	if before != nil {
		r.removePlayerObject(before.ID)
		delete(r.Players, before.ID)
		r.siem.playerLeft(r, before.ID)
	}
	r.Players[playerID] = player
	if before != nil && before.ID == r.gameMasterID {
		// The role belongs to the place, but a bot player never has it
		if player.IsBot {
			r.updateGameMasterLocked(now)
		} else {
			r.gameMasterID = playerID
		}
	}

	if player.IsSpectator {
		log.Printf("Added spectator %s to room %s", player.ID, r.ID) //nolint:gosec // G706: both IDs are the server's own
		return nil
	}
	r.AddObject(r.rules.NewPlayer(engine.Join{PlayerID: playerID, Name: player.Name, Username: username(player.Name), Account: player.account}))
	log.Printf("Added player %s to room %s", player.ID, r.ID) //nolint:gosec // G706: as above
	return nil
}

// playerBeforeLocked returns the player of the room that has the hero of a player that joins: the one of its
// account or, without login, of its username. It is nil if there is none, as always in a training room, where
// neither means anything. The caller must hold LockObject.
func (r *GameRoom) playerBeforeLocked(joining *ConnectedPlayer) *ConnectedPlayer {
	if r.IsTrainingMode() {
		return nil
	}
	wanted := username(joining.Name)
	for _, player := range r.Players {
		if player.account == joining.account && (joining.account != "" || username(player.Name) == wanted) {
			return player
		}
	}
	return nil
}

// errPlayerNotFound and errInvalidPlayerToken are the errors of claimConnection. Clients get their texts.
var (
	errPlayerNotFound     = errors.New("Player not found in room") //nolint:staticcheck // ST1005: sent to the client
	errInvalidPlayerToken = errors.New("Invalid player token")     //nolint:staticcheck // ST1005: sent to the client
)

// claimConnection records that a player has an open connection, if it is in the room and token is its. Both
// are one hold of LockObject, so a player that has connected keeps its place, and one whose place somebody
// took does not connect.
func (r *GameRoom) claimConnection(playerID, token, account string) (*ConnectedPlayer, error) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, err := r.findPlayerLocked(playerID, token, account)
	if err != nil {
		return nil, err
	}
	player.connected, player.wasConnected = true, true
	r.arrivals++
	return player, nil
}

// findPlayer returns the player that claimConnection would mark, or its error, and changes nothing.
func (r *GameRoom) findPlayer(playerID, token, account string) (*ConnectedPlayer, error) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	return r.findPlayerLocked(playerID, token, account)
}

// findPlayerLocked is findPlayer for a caller that holds LockObject.
func (r *GameRoom) findPlayerLocked(playerID, token, account string) (*ConnectedPlayer, error) {
	player, exists := r.Players[playerID]
	if !exists || r.closed {
		return nil, errPlayerNotFound
	}
	if !player.isProvenBy(token, account) {
		return nil, errInvalidPlayerToken
	}
	return player, nil
}

// isProvenBy reports whether a request with a player token, sent by an account, is the player's. The account is
// "" on a server without login.
func (p *ConnectedPlayer) isProvenBy(token, account string) bool {
	return p.Token == token && p.account == account
}

// isSpectator reports whether playerID is a spectator of the room.
func (r *GameRoom) isSpectator(playerID string) bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, exists := r.Players[playerID]
	return exists && player.IsSpectator
}

// isFull reports whether AddPlayer would refuse a new player now. Only AddPlayer decides, as
// others may join or leave in between.
func (r *GameRoom) isFull() bool {
	return r.GetNumberOfConnectedPlayers() >= MaxRoomPlayers
}

func (r *GameRoom) GetPlayer(playerID string) (*ConnectedPlayer, bool) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, exists := r.Players[playerID]
	return player, exists
}

// RemovePlayer removes a player from the game room. When it is the game master, the role
// passes on in the same step.
func (r *GameRoom) RemovePlayer(playerID string) {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	if r.closed {
		return
	}

	r.removePlayerObject(playerID)
	r.saveChangesLocked()

	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	// Two connections of a player can both remove it
	if _, exists := r.Players[playerID]; exists {
		delete(r.Players, playerID)
		r.siem.playerLeft(r, playerID)
		r.updateGameMasterLocked(r.now())
	}
}

// removePlayerObject takes the object of playerID, if it has one, out of the game, as the
// player leaves the room. The caller must hold simLock.
func (r *GameRoom) removePlayerObject(playerID string) {
	delete(r.seen, playerID)
	if _, exists := r.ObjectManager.GetObject(playerID); exists {
		r.RemoveObject(playerID)
		r.rules.PlayerLeft(playerID)
	}
}

// GetAllGameObjectStates returns the state of all game objects in the room
func (r *GameRoom) GetAllGameObjectStates() map[string]map[string]interface{} {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	return r.ObjectManager.GetAllStates()
}

// getTimedObjectStates returns the states of all game objects, with the sim time, in
// milliseconds, at which they were read.
func (r *GameRoom) getTimedObjectStates() (map[string]map[string]interface{}, int64) {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	return r.ObjectManager.GetAllStates(), r.SimTimeMs()
}

// playerByToken returns the player or spectator of this room that a token belongs to, or nil
// if there is none (thread-safe).
func (r *GameRoom) playerByToken(token, account string) *ConnectedPlayer {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	for _, player := range r.Players {
		if player.isProvenBy(token, account) {
			return player
		}
	}
	return nil
}

// IsPlayerTokenValid reports whether playerByToken finds a player.
func (r *GameRoom) IsPlayerTokenValid(token, account string) bool {
	return r.playerByToken(token, account) != nil
}

// Handle processes a batch of events and returns the game objects whose state has changed.
// The caller must hold simLock; applyEvent does, and also counts what the events raise.
func (r *GameRoom) Handle(events []*game_objects.GameEvent) *HandleEventResult {
	result := &HandleEventResult{
		UpdatedObjects: make(map[string]game_objects.GameObject),
		Events:         make([]*game_objects.GameEvent, 0),
	}
	roomObjects := r.ObjectManager.GetAllObjects()
	handleResults := r.EventManager.Handle(events, roomObjects)

	// Add updated objects
	maps.Copy(result.UpdatedObjects, handleResults.UpdatedObjects)

	// Add raised events
	result.Events = append(result.Events, handleResults.Events...)

	// Once every object has moved, let the rules look at them all
	if slices.ContainsFunc(events, func(e *game_objects.GameEvent) bool { return e.EventType == game_objects.EventGameTick }) {
		after := r.rules.AfterTick(roomObjects)
		for _, object := range after.Updated {
			result.UpdatedObjects[object.GetID()] = object
		}
		result.Events = append(result.Events, after.Events...)
	}

	// Handle object related (e.g. created/destroyed) events
	for _, e := range result.Events {
		managerHandleResults, err := r.ObjectManager.HandleEvent(e)
		if err != nil {
			log.Printf("ObjectManager failed to handle event: %v", err)
			continue
		}
		for k, v := range managerHandleResults.AddedObjects {
			r.EventManager.SubscribeToAll(v)
			result.UpdatedObjects[k] = v
		}
		for k, v := range managerHandleResults.RemovedObjects {
			r.EventManager.UnsubscribeAll(k)
			result.UpdatedObjects[k] = v
		}
	}

	return result
}

// RoomID returns the room's ID. With the methods below it makes the room an engine.Room.
func (r *GameRoom) RoomID() string {
	return r.ID
}

// Options returns the options of the room that are for the rules to keep.
func (r *GameRoom) Options() engine.Options {
	options := engine.Options{}
	if r.IsTrainingMode() {
		options.Training = true
		options.MaxKills = r.TrainingOptions.MaxKills
		options.InstantRespawn = r.TrainingOptions.DisableRespawnTimer
		options.NoRespawn = r.TrainingOptions.DisableRespawn
	}
	return options
}

// Intn returns a random number in [0, n) from the room's random source.
func (r *GameRoom) Intn(n int) int {
	return r.random.Intn(n)
}

// Objects returns the objects of the room, besides the map's, in the order they were added.
func (r *GameRoom) Objects() []game_objects.GameObject {
	return r.ObjectManager.GetDynamicObjects()
}

// AddObject puts an object in the room and subscribes it to the events it asks for.
func (r *GameRoom) AddObject(object game_objects.GameObject) {
	r.ObjectManager.AddObject(object)
	r.EventManager.SubscribeToAll(object)
}

// RemoveObject takes an object out of the room and drops its subscriptions.
func (r *GameRoom) RemoveObject(id string) {
	r.ObjectManager.RemoveObject(id)
	r.EventManager.UnsubscribeAll(id)
}

// ReportDeath sends the SIEM event of a death. The caller must hold simLock.
func (r *GameRoom) ReportDeath(playerID, killerID string) {
	r.siem.playerDied(r, playerID, killerID)
}

func (r *GameRoom) GetNumberOfConnectedPlayers() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	return len(r.Players)
}

// hasPeople reports whether a player or spectator that is no bot player is in the room.
func (r *GameRoom) hasPeople() bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	for _, player := range r.Players {
		if !player.IsBot {
			return true
		}
	}
	return false
}

// botsJoinedBefore returns the IDs of the bot players that joined the room before a time.
func (r *GameRoom) botsJoinedBefore(before time.Time) []string {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	var ids []string
	for id, player := range r.Players {
		if player.IsBot && player.joinedAt.Before(before) {
			ids = append(ids, id)
		}
	}
	return ids
}

func NewGameWithPlayer(game engine.Game, roomName string, playerName string, mapType game_maps.MapType) (*GameRoom, *ConnectedPlayer, error) {
	return NewGameWithPlayerAndTickConfig(game, roomName, playerName, mapType, nil)
}

func NewGameWithPlayerAndTickConfig(game engine.Game, roomName string, playerName string, mapType game_maps.MapType, tickConfig *TickConfig) (*GameRoom, *ConnectedPlayer, error) {
	return NewGameWithPlayerAndTrainingConfig(game, roomName, playerName, mapType, tickConfig, nil)
}

func NewGameWithPlayerAndTrainingConfig(game engine.Game, roomName string, playerName string, mapType game_maps.MapType, tickConfig *TickConfig, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *ConnectedPlayer, error) {
	// Generate room ID, password, and room code
	roomID := uuid.New().String()
	password := util.GeneratePassword(util.RoomPasswordLength)
	roomCode := util.GenerateRoomCode()

	// Create player
	playerID := uuid.New().String()
	playerToken := uuid.New().String()

	// Create room with training config
	room, err := NewGameRoomWithTrainingConfig(game, roomID, roomName, password, roomCode, mapType, tickConfig, trainingOptions, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create room: %v", err)
	}

	// Create player
	player := &ConnectedPlayer{
		ID:      playerID,
		Name:    playerName,
		Token:   playerToken,
		account: room.creatorAccount,
	}

	// Add player to room. The creator is its game master
	if err := room.AddPlayer(player.ID, player); err != nil {
		return nil, nil, fmt.Errorf("failed to add player to room: %w", err)
	}
	room.setGameMaster(player.ID)
	room.creatorID = player.ID
	return room, player, nil
}

// errWrongRoomPassword is the error of AddPlayerToGame for a wrong room password.
var errWrongRoomPassword = errors.New("invalid room password")

func AddPlayerToGame(room *GameRoom, playerName string, roomPassword string, isSpectator bool) (*ConnectedPlayer, error) {
	return joinWithPassword(room, roomPassword, &ConnectedPlayer{Name: playerName, IsSpectator: isSpectator})
}

// AddBotToGame adds a bot player to a room.
func AddBotToGame(room *GameRoom, playerName string, roomPassword string) (*ConnectedPlayer, error) {
	return joinWithPassword(room, roomPassword, &ConnectedPlayer{Name: playerName, IsBot: true})
}

// isPassword reports whether a password is that of the room, without regard to case.
func (r *GameRoom) isPassword(password string) bool {
	return passwordMatches(r.Password, password)
}

// passwordMatches reports whether a password that a client gives is want, that of a room or a world, without
// regard to case.
func passwordMatches(want, given string) bool {
	return want == strings.ToUpper(given)
}

// joinWithPassword gives a new player its ID and token, and adds it to a room if the password
// is right.
func joinWithPassword(room *GameRoom, roomPassword string, player *ConnectedPlayer) (*ConnectedPlayer, error) {
	if !room.isPassword(roomPassword) {
		return nil, errWrongRoomPassword
	}

	player.ID = uuid.New().String()
	player.Token = uuid.New().String()

	// Add player to room
	if err := room.AddPlayer(player.ID, player); err != nil {
		return nil, fmt.Errorf("failed to add player to room: %w", err)
	}

	return player, nil
}

// StartTickLoop starts the per-room tick goroutine.
// If the tick loop is already running, or the room is a stepped room, this method does nothing.
func (r *GameRoom) StartTickLoop(callback func(*GameRoom, *game_objects.GameEvent)) {
	if r.tickStopChan != nil || r.IsStepped() {
		return // Already running, or advanced only by steps
	}
	r.tickCallback = callback
	r.tickStopChan = make(chan struct{})
	r.tickWg.Add(1)
	go func() {
		defer r.tickWg.Done()
		ticker := time.NewTicker(r.TickInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if r.tickCallback != nil {
					r.tickCallback(r, game_objects.NewGameEvent(
						r.ID,
						game_objects.EventGameTick,
						nil,
						1,
						nil,
					))
				}
			case <-r.tickStopChan:
				return
			}
		}
	}()
}

// StopTickLoop stops the per-room tick goroutine and waits for it to complete.
// This method is idempotent and safe to call multiple times.
func (r *GameRoom) StopTickLoop() {
	if r.tickStopChan != nil {
		close(r.tickStopChan)
		r.tickWg.Wait()
		r.tickStopChan = nil // Prevent double-close panic
	}
}

// GetTrainingElapsedSeconds returns the sim time elapsed since the current episode started, in seconds.
func (r *GameRoom) GetTrainingElapsedSeconds() float64 {
	r.LockObject.Lock()
	start := r.trainingStartTime
	r.LockObject.Unlock()
	return r.clock.Now().Sub(start).Seconds()
}

// IsTrainingComplete reports whether the training episode is over: by the rules, or because it has
// lasted for the maximum duration. The caller must hold simLock.
func (r *GameRoom) IsTrainingComplete() bool {
	if !r.IsTrainingMode() {
		return false
	}
	if r.rules.EpisodeOver() {
		return true
	}
	// Measured in sim time
	maxDurationSec := r.TrainingOptions.MaxGameDurationSec
	return maxDurationSec > 0 && int(r.GetTrainingElapsedSeconds()) >= maxDurationSec
}

// IsTrainingMode returns true if the room is in training mode.
func (r *GameRoom) IsTrainingMode() bool {
	return r.TrainingOptions != nil && r.TrainingOptions.Enabled
}

// Stats returns the statistics of the room's actors since its last reset, by their IDs.
func (r *GameRoom) Stats() map[string]engine.Stats {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	return r.rules.Stats()
}

// playerNames returns the name of everyone in the room, by their IDs.
func (r *GameRoom) playerNames() map[string]string {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	names := make(map[string]string, len(r.Players))
	for id, player := range r.Players {
		names[id] = player.Name
	}
	return names
}

// Reset resets the game state for a new training episode.
// The rules put the objects and their own state back to the start.
// Connected players and spectators remain in the room.
func (r *GameRoom) Reset() {
	r.reset(nil)
	log.Printf("Game room %s has been reset", r.ID)
}

// reset resets the room for a new episode without logging. When seed is not nil
// the random source is reseeded first, so what the rules draw for the episode
// depends only on the seed.
func (r *GameRoom) reset(seed *int64) {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	if r.closed {
		return
	}
	if seed != nil {
		r.random.Seed(*seed)
	}
	r.rules.Reset()

	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	// Increment episode counter for training mode
	r.trainingEpisode++

	// Reset training start time for a new episode
	r.trainingStartTime = r.clock.Now()
}

// ShouldThrottleSpectatorUpdate checks if a spectator update should be skipped.
// Returns true if the update should be throttled (skipped), false if it should be sent.
// For non-training rooms or rooms without a throttler, always returns false.
// This method is thread-safe.
func (r *GameRoom) ShouldThrottleSpectatorUpdate() bool {
	if r.spectatorThrottler == nil {
		return false
	}
	r.spectatorThrottler.mu.Lock()
	defer r.spectatorThrottler.mu.Unlock()
	if time.Since(r.spectatorThrottler.lastUpdate) < r.spectatorThrottler.minInterval {
		return true
	}
	r.spectatorThrottler.lastUpdate = time.Now()
	return false
}

// HasSpectators returns true if the room has at least one spectator.
func (r *GameRoom) HasSpectators() bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	for _, player := range r.Players {
		if player.IsSpectator {
			return true
		}
	}
	return false
}

// GetTrainingEpisode returns the current training episode number.
func (r *GameRoom) GetTrainingEpisode() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	return r.trainingEpisode
}

// nextUpdateSeq returns the number of the next update of the room. The caller must hold
// simLock, and must read the states the update carries in the same hold.
func (r *GameRoom) nextUpdateSeq() int64 {
	r.updateSeq++
	return r.updateSeq
}

// trainingInfo returns the training state that goes into an update, or nil for a room
// that is not in training mode.
func (r *GameRoom) trainingInfo() *types.TrainingStateInfo {
	if !r.IsTrainingMode() {
		return nil
	}
	return &types.TrainingStateInfo{
		Episode:        r.GetTrainingEpisode(),
		ElapsedTime:    r.GetTrainingElapsedSeconds(),
		TickMultiplier: r.TickMultiplier,
	}
}

// GetSpectatorCount returns the number of spectators in the room.
func (r *GameRoom) GetSpectatorCount() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	count := 0
	for _, player := range r.Players {
		if player.IsSpectator {
			count++
		}
	}
	return count
}

// GetPlayerCount returns the number of non-spectator players in the room.
func (r *GameRoom) GetPlayerCount() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	count := 0
	for _, player := range r.Players {
		if !player.IsSpectator {
			count++
		}
	}
	return count
}

// IsStepped reports whether the room is a stepped room, one that advances only
// through the training step API.
func (r *GameRoom) IsStepped() bool {
	return r.stepClock != nil
}

// SimTimeMs returns the room's sim clock reading in milliseconds since the Unix
// epoch. For a stepped room that is the sim time it has been stepped through.
func (r *GameRoom) SimTimeMs() int64 {
	return r.clock.Now().UnixMilli()
}

// stepObjects says which objects' states a training step result carries.
type stepObjects int

const (
	// changingObjects are those besides the map's, which never change: what
	// a step that is not a reset carries
	changingObjects stepObjects = iota
	// allObjects are every object of the room, the map's included: what a reset step carries
	allObjects
)

// steppedResult returns the result of a training step, with the states of the objects given. All of
// it is read in one hold of simLock.
func (r *GameRoom) steppedResult(objects stepObjects) TrainingStepRoomResult {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	simTimeMs := r.SimTimeMs()
	result := TrainingStepRoomResult{
		RoomID:      r.ID,
		SimTimeMs:   &simTimeMs,
		PlayerStats: r.rules.Stats(),
		RoomState:   r.rules.RoomState(),
	}
	if objects == allObjects {
		result.ObjectStates = r.ObjectManager.GetAllStates()
	} else {
		result.ObjectStates = r.ObjectManager.GetDynamicStates()
	}
	return result
}

// controllable returns the IDs of the objects that actions can control, in the order they are in
// the room.
func (r *GameRoom) controllable() []string {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	var ids []string
	for _, object := range r.ObjectManager.GetAllObjects() {
		if r.rules.Controls(object) {
			ids = append(ids, object.GetID())
		}
	}
	return ids
}

// isCreatorToken reports whether token is that of the player who created the room, while it is
// in the room.
func (r *GameRoom) isCreatorToken(token string) bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, exists := r.Players[r.creatorID]
	return exists && token != "" && player.Token == token && !player.IsSpectator
}

// Map returns the map the room plays on. It may be called on any goroutine.
func (r *GameRoom) Map() game_maps.Map {
	return r.ObjectManager.CurrentMap()
}

// Clock returns the room's sim clock.
func (r *GameRoom) Clock() game_objects.Clock {
	return r.clock
}

// GetRoomDuration returns how long the room has been active since creation.
func (r *GameRoom) GetRoomDuration() time.Duration {
	return time.Since(r.roomCreatedTime)
}

// calculateTickInterval computes the tick interval from TickConfig
func calculateTickInterval(config *TickConfig) (time.Duration, float64, error) {
	if config == nil {
		return DefaultTickInterval, 1.0, nil
	}

	var interval time.Duration
	var multiplier float64

	// TickInterval takes precedence over TickMultiplier
	if config.TickInterval > 0 {
		interval = config.TickInterval
		multiplier = float64(DefaultTickInterval) / float64(interval)
	} else if config.TickMultiplier > 0 {
		multiplier = config.TickMultiplier
		interval = time.Duration(float64(DefaultTickInterval) / multiplier)
	} else {
		return DefaultTickInterval, 1.0, nil
	}

	// Validate bounds
	if interval < MinTickInterval {
		return 0, 0, fmt.Errorf("tick interval %v is below minimum %v", interval, MinTickInterval)
	}
	if interval > MaxTickInterval {
		return 0, 0, fmt.Errorf("tick interval %v exceeds maximum %v", interval, MaxTickInterval)
	}

	return interval, multiplier, nil
}
