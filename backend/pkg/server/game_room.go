package server

import (
	"errors"
	"fmt"
	"go-ws-server/pkg/server/constants"
	"go-ws-server/pkg/server/game_maps"
	"go-ws-server/pkg/server/game_objects"
	"go-ws-server/pkg/server/simclock"
	"go-ws-server/pkg/server/types"
	"go-ws-server/pkg/util"
	"slices"
	"strings"

	"log"
	"maps"
	"math"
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
	// IsSpectator is whether the person has no player object. Once the player is in a room it is
	// written with both the room's simLock and its LockObject held, and read with either
	IsSpectator bool
	// IsBot marks a bot player: one that joined with isBot. It is the client's own word, so it
	// only takes rights away. A bot player does not keep its room alive, and leaves it with
	// its last connection
	IsBot bool
	// joinedAt is the wall-clock time at which the player was added to its room
	joinedAt time.Time
	// connected is whether the player has an open connection to its room. It is guarded by the
	// room's LockObject
	connected bool
	// lostConnectionAt is the wall-clock time, by the room's clock, at which the player last
	// lost its connection, or joined if it never had one. It is guarded by the room's LockObject
	lostConnectionAt time.Time
}

// PlayerStats holds the statistics of a player since the room's last reset
type PlayerStats struct {
	Kills  int `json:"kills"`
	Deaths int `json:"deaths"`
	// ActionCounts is kept by the player's game object. It is zero in the room's own
	// PlayerStats; GetPlayerStats and GetAllPlayerStats fill it in
	game_objects.ActionCounts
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
	// LockObject guards the room's players, stats, training state and game master
	LockObject sync.Mutex
	// gameMasterID is the ID of the player or spectator who may manage the room's bots, or ""
	// if there is none (see game_master.go). It is guarded by LockObject
	gameMasterID string
	// spectatorsSeq is the number of the room's last list of spectators. It is guarded by LockObject
	spectatorsSeq int64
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
	// Map of player ID -> stats (kills/deaths, without the action counts)
	PlayerStats map[string]*PlayerStats
	// wrapPosition wraps a position to the room's canvas, which is that of its map. It is set once during construction
	wrapPosition func(float64, float64) (float64, float64)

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
	// trainingKillCount is modified during gameplay and must be accessed with LockObject held
	trainingKillCount int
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
	// spawnRand chooses spawn locations. It is seeded during construction and may be reseeded by a seeded reset.
	spawnRand *lockedRand
	// stepClock is the manual clock of a stepped room, and nil for every other
	// room. A stepped room has no tick goroutine; it advances only when stepped.
	stepClock *simclock.ManualClock
	// stepLock serialises the steps of a stepped room.
	stepLock sync.Mutex

	// teams says that two teams play the episodes of a stepped room, and never changes. Every
	// player that joins is put on a team
	teams bool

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
	// teams makes two teams play the episodes of a stepped room
	teams   bool
	siem    siemEvents
	creator netip.Prefix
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

// WithTeams makes two teams play, where nobody can harm a teammate. It requires AsStepped.
func WithTeams() RoomOption {
	return func(c *roomConfig) {
		c.teams = true
	}
}

// errTeamsWithoutStepped is the error of creating a room with teams that is not stepped.
var errTeamsWithoutStepped = errors.New("teams require a stepped room")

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

// NewGameRoom creates a new wall-clock game room with default tick configuration
func NewGameRoom(id string, name string, password string, roomCode string, mapType game_maps.MapType, opts ...RoomOption) (*GameRoom, error) {
	return NewGameRoomWithTickConfig(id, name, password, roomCode, mapType, nil, opts...)
}

// NewGameRoomWithTickConfig creates a new wall-clock game room with custom tick configuration
func NewGameRoomWithTickConfig(id string, name string, password string, roomCode string, mapType game_maps.MapType, tickConfig *TickConfig, opts ...RoomOption) (*GameRoom, error) {
	return NewGameRoomWithTrainingConfig(id, name, password, roomCode, mapType, tickConfig, nil, opts...)
}

// NewGameRoomWithTrainingConfig creates a new game room with training configuration.
//
// Tick rate precedence (highest to lowest):
//  1. tickConfig.TickInterval (explicit interval always wins)
//  2. tickConfig.TickMultiplier (explicit multiplier)
//  3. trainingOptions.TickMultiplier (training mode multiplier, only if no tickConfig set)
//  4. DefaultTickInterval (20ms, 1x speed)
//
// The room runs on a wall clock unless an option such as WithClock supplies another sim clock.
func NewGameRoomWithTrainingConfig(id string, name string, password string, roomCode string, mapType game_maps.MapType, tickConfig *TickConfig, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, error) {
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
	if config.teams && config.stepClock == nil {
		return nil, errTeamsWithoutStepped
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
	baseMap, err := game_maps.CreateMap(mapType)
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
		EventManager:       NewGameEventManager(),
		ObjectManager:      NewGameObjectManager(baseMap),
		LastUpdateTime:     now,
		Players:            make(map[string]*ConnectedPlayer),
		PlayerStats:        make(map[string]*PlayerStats),
		wrapPosition:       baseMap.WrapPosition,
		TickInterval:       tickInterval,
		TickMultiplier:     tickMultiplier,
		TrainingOptions:    trainingOptions,
		roomCreatedTime:    now,
		trainingStartTime:  config.clock.Now(),
		trainingKillCount:  0,
		trainingEpisode:    1,
		spectatorThrottler: spectatorThrottler,
		clock:              config.clock,
		spawnRand:          newLockedRand(config.seed),
		stepClock:          config.stepClock,
		teams:              config.teams,
		siem:               config.siem,
		creator:            config.creator,
		now:                config.now,
	}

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

// errPlayerExists is the error of AddPlayer for a player that is already in the room.
var errPlayerExists = errors.New("player is already in the room")

// errTeamNeedsSteppedTeams is the error of addPlayer for a team asked for in a room that is not a
// stepped room with teams, where who joins cannot choose a team.
var errTeamNeedsSteppedTeams = errors.New("team requires a stepped room with teams")

// AddPlayer adds a connected player to the game room, unless it is there already or the room
// is full. In a room with teams a player goes to the smaller team.
func (r *GameRoom) AddPlayer(playerID string, player *ConnectedPlayer) error {
	return r.addPlayer(playerID, player, game_objects.NoTeam)
}

// addPlayer is AddPlayer for a player that asks for team, 1 or 2, or for no team with NoTeam,
// which puts it on the smaller team of a room with teams. Only a stepped room with teams takes a
// team; any other room refuses it, and adds nobody.
func (r *GameRoom) addPlayer(playerID string, player *ConnectedPlayer, team int) error {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if team != game_objects.NoTeam && !r.teams {
		return errTeamNeedsSteppedTeams
	}
	// Check if player already exists
	if _, exists := r.Players[playerID]; exists {
		return errPlayerExists
	}
	if len(r.Players) >= MaxRoomPlayers {
		return errRoomFull
	}

	// Add player to the room. It has no connection yet
	player.joinedAt = time.Now()
	player.connected = false
	player.lostConnectionAt = r.now()
	r.Players[playerID] = player

	if player.IsSpectator {
		log.Printf("Added spectator %s to room %s", player.ID, r.ID)
		return nil
	}
	r.PlayerStats[playerID] = &PlayerStats{}
	r.addObject(r.newPlayerObject(player, team))
	log.Printf("Added player %s to room %s", player.ID, r.ID)
	return nil
}

// newPlayerObject returns the player object that a join gives player, which the caller adds to the
// room: on team, or with NoTeam on the smaller team of a room with teams. The caller must hold
// simLock and LockObject.
func (r *GameRoom) newPlayerObject(player *ConnectedPlayer, team int) *game_objects.PlayerGameObject {
	// Use room's configured respawn time (which may be 0 for training mode instant respawn)
	respawnTime := r.GetRespawnTimeSec()
	getRespawnLocation := func() (float64, float64) {
		return r.spawnLocation(r.livingPlayerPositions(player.ID))
	}
	gameObject := game_objects.NewPlayerGameObjectWithRespawnTime(player.ID, player.Name, player.Token, getRespawnLocation, r.wrapPosition, respawnTime, r.clock)
	if r.teams {
		// Who joins goes to the team it asked for, or else to the smaller team
		if team == game_objects.NoTeam {
			team = r.smallerTeam()
		}
		gameObject.SetTeam(team)
	}
	if r.TrainingOptions != nil && r.TrainingOptions.Enabled && r.TrainingOptions.DisableRespawn {
		gameObject.DisableRespawn()
	}
	return gameObject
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

	r.removePlayerObject(playerID)

	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	// Two connections of a player can both remove it
	if _, exists := r.Players[playerID]; exists {
		delete(r.Players, playerID)
		r.siem.playerLeft(r, playerID)
		r.updateGameMasterLocked(r.now())
	}
}

// removePlayerObject takes the player object of playerID, if it has one, out of the game, as a
// leave does. The caller must hold simLock, and not LockObject.
func (r *GameRoom) removePlayerObject(playerID string) {
	// The manager keeps a nil entry for a removed object and reports it as existing, so only nil
	// tells that it is already gone
	playerObject, _ := r.ObjectManager.GetObject(playerID)
	if playerObject != nil {
		r.removeObject(playerObject)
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
func (r *GameRoom) playerByToken(token string) *ConnectedPlayer {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	for _, player := range r.Players {
		if player.Token == token {
			return player
		}
	}
	return nil
}

// IsPlayerTokenValid checks if the given token belongs to a player in this room (thread-safe)
func (r *GameRoom) IsPlayerTokenValid(token string) bool {
	return r.playerByToken(token) != nil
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

	// Once every object has moved, check the players against each other
	if slices.ContainsFunc(events, func(e *game_objects.GameEvent) bool { return e.EventType == game_objects.EventGameTick }) {
		players, stompEvents := game_objects.ResolveStomps(r.ID, roomObjects)
		for _, player := range players {
			result.UpdatedObjects[player.GetID()] = player
		}
		result.Events = append(result.Events, stompEvents...)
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

func (r *GameRoom) addObject(object game_objects.GameObject) {
	r.ObjectManager.AddObject(object)
	r.EventManager.SubscribeToAll(object)
}

func (r *GameRoom) removeObject(object game_objects.GameObject) {
	r.ObjectManager.RemoveObject(object.GetID())
	r.EventManager.UnsubscribeAll(object.GetID())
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

func NewGameWithPlayer(roomName string, playerName string, mapType game_maps.MapType) (*GameRoom, *ConnectedPlayer, error) {
	return NewGameWithPlayerAndTickConfig(roomName, playerName, mapType, nil)
}

func NewGameWithPlayerAndTickConfig(roomName string, playerName string, mapType game_maps.MapType, tickConfig *TickConfig) (*GameRoom, *ConnectedPlayer, error) {
	return NewGameWithPlayerAndTrainingConfig(roomName, playerName, mapType, tickConfig, nil)
}

func NewGameWithPlayerAndTrainingConfig(roomName string, playerName string, mapType game_maps.MapType, tickConfig *TickConfig, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *ConnectedPlayer, error) {
	// Generate room ID, password, and room code
	roomID := uuid.New().String()
	password := util.GeneratePassword()
	roomCode := util.GenerateRoomCode()

	// Create player
	playerID := uuid.New().String()
	playerToken := uuid.New().String()

	// Create room with training config
	room, err := NewGameRoomWithTrainingConfig(roomID, roomName, password, roomCode, mapType, tickConfig, trainingOptions, opts...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create room: %v", err)
	}

	// Create player
	player := &ConnectedPlayer{
		ID:    playerID,
		Name:  playerName,
		Token: playerToken,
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
	return joinWithPassword(room, roomPassword, &ConnectedPlayer{Name: playerName, IsSpectator: isSpectator}, game_objects.NoTeam)
}

// AddBotToGame adds a bot player to a room.
func AddBotToGame(room *GameRoom, playerName string, roomPassword string) (*ConnectedPlayer, error) {
	return joinWithPassword(room, roomPassword, &ConnectedPlayer{Name: playerName, IsBot: true}, game_objects.NoTeam)
}

// joinWithPassword gives a new player its ID and token, and adds it to a room if the password
// is right, on team as addPlayer takes it.
func joinWithPassword(room *GameRoom, roomPassword string, player *ConnectedPlayer, team int) (*ConnectedPlayer, error) {
	if room.Password != strings.ToUpper(roomPassword) {
		return nil, errWrongRoomPassword
	}

	player.ID = uuid.New().String()
	player.Token = uuid.New().String()

	// Add player to room
	if err := room.addPlayer(player.ID, player, team); err != nil {
		return nil, fmt.Errorf("failed to add player to room: %w", err)
	}

	return player, nil
}

// nextSpectatorList returns the names of the room's spectators and the number of this list, which
// grows with each one of the room, from 1. Both are taken in one hold, so of two lists the one
// with the higher number is newer.
func (r *GameRoom) nextSpectatorList() ([]string, int64) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	r.spectatorsSeq++
	spectators := make([]string, 0)
	for _, player := range r.Players {
		if player.IsSpectator {
			spectators = append(spectators, player.Name)
		}
	}
	return spectators, r.spectatorsSeq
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

// IncrementKillCount increments the training kill counter and returns the new count.
// This should be called when a player dies during training mode.
func (r *GameRoom) IncrementKillCount() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	r.trainingKillCount++
	return r.trainingKillCount
}

// GetKillCount returns the current training kill count.
func (r *GameRoom) GetKillCount() int {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	return r.trainingKillCount
}

// GetTrainingElapsedSeconds returns the sim time elapsed since the current episode started, in seconds.
func (r *GameRoom) GetTrainingElapsedSeconds() float64 {
	r.LockObject.Lock()
	start := r.trainingStartTime
	r.LockObject.Unlock()
	return r.clock.Now().Sub(start).Seconds()
}

// IsTrainingComplete checks if training completion conditions have been met.
// Returns true if either max kills or max duration has been reached.
func (r *GameRoom) IsTrainingComplete() bool {
	if r.TrainingOptions == nil || !r.TrainingOptions.Enabled {
		return false
	}

	// Check max kills - requires lock since trainingKillCount is modified during gameplay
	if r.TrainingOptions.MaxKills > 0 {
		r.LockObject.Lock()
		killCount := r.trainingKillCount
		r.LockObject.Unlock()
		if killCount >= r.TrainingOptions.MaxKills {
			return true
		}
	}

	// Check max duration, measured in sim time
	if r.TrainingOptions.MaxGameDurationSec > 0 {
		elapsed := r.GetTrainingElapsedSeconds()
		if int(elapsed) >= r.TrainingOptions.MaxGameDurationSec {
			return true
		}
	}

	return false
}

// IsTrainingMode returns true if the room is in training mode.
func (r *GameRoom) IsTrainingMode() bool {
	return r.TrainingOptions != nil && r.TrainingOptions.Enabled
}

// RecordKill increments the kill count for the specified player.
// This should be called when a player kills another player.
func (r *GameRoom) RecordKill(playerID string) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if stats, exists := r.PlayerStats[playerID]; exists {
		stats.Kills++
	}
}

// RecordDeath increments the death count for the specified player.
// This should be called when a player dies.
func (r *GameRoom) RecordDeath(playerID string) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if stats, exists := r.PlayerStats[playerID]; exists {
		stats.Deaths++
	}
}

// GetPlayerStats returns the stats for a specific player (thread-safe copy).
func (r *GameRoom) GetPlayerStats(playerID string) (*PlayerStats, bool) {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if stats, exists := r.PlayerStats[playerID]; exists {
		return r.copyStats(playerID, stats), true
	}
	return nil, false
}

// copyStats returns a copy of a player's entry in PlayerStats with the action counts of
// its game object, which are zero once the player has left the room. The caller must hold
// LockObject.
func (r *GameRoom) copyStats(playerID string, stats *PlayerStats) *PlayerStats {
	result := *stats
	if obj, exists := r.ObjectManager.GetObject(playerID); exists {
		if player, ok := obj.(*game_objects.PlayerGameObject); ok {
			result.ActionCounts = player.ActionCounts()
		}
	}
	return &result
}

// GetAllPlayerStats returns a copy of all player stats (thread-safe).
func (r *GameRoom) GetAllPlayerStats() map[string]*PlayerStats {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	result := make(map[string]*PlayerStats, len(r.PlayerStats))
	for playerID, stats := range r.PlayerStats {
		result[playerID] = r.copyStats(playerID, stats)
	}
	return result
}

// PlayerStatsWithName combines player stats with player name for API responses.
type PlayerStatsWithName struct {
	PlayerID   string
	PlayerName string
	Kills      int
	Deaths     int
}

// GetAllPlayerStatsWithNames returns stats and names for all players atomically (thread-safe).
// This ensures consistency between stats and player names in a single lock operation.
func (r *GameRoom) GetAllPlayerStatsWithNames() map[string]*PlayerStatsWithName {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	result := make(map[string]*PlayerStatsWithName, len(r.PlayerStats))
	for playerID, stats := range r.PlayerStats {
		playerName := ""
		if player, ok := r.Players[playerID]; ok {
			playerName = player.Name
		}
		result[playerID] = &PlayerStatsWithName{
			PlayerID:   playerID,
			PlayerName: playerName,
			Kills:      stats.Kills,
			Deaths:     stats.Deaths,
		}
	}
	return result
}

// Reset resets the game state for a new training episode.
// This resets all players to initial positions and clears all non-player objects (arrows, etc.).
// Connected players and spectators remain in the room.
func (r *GameRoom) Reset() {
	r.reset(nil)
	log.Printf("Game room %s has been reset", r.ID)
}

// reset resets the room for a new episode without logging. When seed is not nil
// the spawn random source is reseeded first, so the episode's spawn locations
// depend only on the seed.
func (r *GameRoom) reset(seed *int64) {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	if seed != nil {
		r.spawnRand.Seed(*seed)
	}

	r.restartPlayers()

	// Reset training kill count if in training mode
	r.trainingKillCount = 0

	// Increment episode counter for training mode
	r.trainingEpisode++

	// Reset training start time for a new episode
	r.trainingStartTime = r.clock.Now()

	r.clearPlayerStats()
}

// clearPlayerStats sets every player's kills, deaths and action counts to 0. The caller must
// hold simLock and LockObject.
func (r *GameRoom) clearPlayerStats() {
	for playerID := range r.PlayerStats {
		r.PlayerStats[playerID] = &PlayerStats{Kills: 0, Deaths: 0}
	}
	for _, player := range r.playerObjects() {
		player.ClearActionCounts()
	}
}

// restartPlayers clears the arrows and everything else that is not a player, and puts each
// player, alive and in its initial state, at a spawn location. The caller must hold simLock.
func (r *GameRoom) restartPlayers() {
	// Clear all non-player objects (arrows) and drop their subscriptions
	for _, id := range r.ObjectManager.ClearNonPlayerObjects() {
		r.EventManager.UnsubscribeAll(id)
	}

	// Place the players in the order they joined, so that a seeded reset hands out the
	// same spawn locations every time. Only the players placed here occupy a location:
	// where the others stood before must not affect the draw.
	var placed []game_maps.Coords
	for _, player := range r.playerObjects() {
		x, y := r.spawnLocation(placed)
		player.Reset(x, y)
		placed = append(placed, game_maps.Coords{X: x, Y: y})
	}
}

// playerObjects returns the room's players in the order they joined. Spectators have no
// object.
func (r *GameRoom) playerObjects() []*game_objects.PlayerGameObject {
	var players []*game_objects.PlayerGameObject
	for _, id := range r.ObjectManager.GetPlayerIDs() {
		obj, _ := r.ObjectManager.GetObject(id)
		if player, ok := obj.(*game_objects.PlayerGameObject); ok {
			players = append(players, player)
		}
	}
	return players
}

// teamMembers returns the players of team in the order they joined. The caller must hold simLock.
func (r *GameRoom) teamMembers(team int) []*game_objects.PlayerGameObject {
	var members []*game_objects.PlayerGameObject
	for _, player := range r.playerObjects() {
		if player.Team() == team {
			members = append(members, player)
		}
	}
	return members
}

// smallerTeam returns the team with fewer players, or Team1 if both have as many: the team of a
// player who joins without naming one. The caller must hold simLock.
func (r *GameRoom) smallerTeam() int {
	if len(r.teamMembers(game_objects.Team2)) < len(r.teamMembers(game_objects.Team1)) {
		return game_objects.Team2
	}
	return game_objects.Team1
}

// GetRespawnTimeSec returns the respawn time for this room.
// Returns 0 if training mode has instant respawn enabled, otherwise returns the default.
func (r *GameRoom) GetRespawnTimeSec() float64 {
	if r.TrainingOptions != nil && r.TrainingOptions.Enabled && r.TrainingOptions.DisableRespawnTimer {
		return 0.0
	}
	return constants.PlayerRespawnTimeSec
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
		TotalKills:     r.GetKillCount(),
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

// spawnLocation picks one of the map's spawn locations with the room's random
// source, uniformly among those no occupant is within SpawnOccupiedDistancePx of,
// or among all of them when every one is occupied.
func (r *GameRoom) spawnLocation(occupants []game_maps.Coords) (float64, float64) {
	locations := r.currentMap().GetRespawnLocations()
	free := make([]*game_maps.Coords, 0, len(locations))
	for _, location := range locations {
		occupied := slices.ContainsFunc(occupants, func(occupant game_maps.Coords) bool {
			return math.Hypot(occupant.X-location.X, occupant.Y-location.Y) <= constants.SpawnOccupiedDistancePx
		})
		if !occupied {
			free = append(free, location)
		}
	}
	if len(free) == 0 {
		free = locations
	}
	location := free[r.spawnRand.Intn(len(free))]
	return location.X, location.Y
}

// livingPlayerPositions returns the positions of the living players other than
// exceptID, as of the last event each one handled. A join calls it with LockObject
// held and a respawn with the player's eventMutex held, so it must not take
// LockObject or call GetState, which waits for a player's event: two players
// respawning at once would wait for each other.
func (r *GameRoom) livingPlayerPositions(exceptID string) []game_maps.Coords {
	var positions []game_maps.Coords
	for _, id := range r.ObjectManager.GetPlayerIDs() {
		if id == exceptID {
			continue
		}
		obj, _ := r.ObjectManager.GetObject(id)
		if obj == nil {
			continue // Removed since the IDs were read
		}
		player, ok := obj.(*game_objects.PlayerGameObject)
		if !ok {
			continue
		}
		if x, y, alive := player.Location(); alive {
			positions = append(positions, game_maps.Coords{X: x, Y: y})
		}
	}
	return positions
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
	// changingObjects are the players and arrows, leaving out the blocks, which never change: what
	// a step that is not a reset carries
	changingObjects stepObjects = iota
	// allObjects are every object of the room, the map's included: what a reset step carries
	allObjects
)

// getSteppedStates returns the states that a training step result carries, those of the objects
// given.
func (r *GameRoom) getSteppedStates(objects stepObjects) map[string]map[string]interface{} {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	if objects == allObjects {
		return r.ObjectManager.GetAllStates()
	}
	return r.ObjectManager.GetDynamicStates()
}

// isActivePlayer reports whether playerID is a non-spectator player of the room.
func (r *GameRoom) isActivePlayer(playerID string) bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, exists := r.Players[playerID]
	return exists && !player.IsSpectator
}

// isCreatorToken reports whether token is that of the player who created the room, while it is
// in the room.
func (r *GameRoom) isCreatorToken(token string) bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	player, exists := r.Players[r.creatorID]
	return exists && token != "" && player.Token == token && !player.IsSpectator
}

// currentMap returns the map the room plays on. It may be called on any goroutine.
func (r *GameRoom) currentMap() game_maps.Map {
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
