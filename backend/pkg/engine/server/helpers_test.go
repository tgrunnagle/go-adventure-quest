package server

import (
	"reflect"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"

	"github.com/google/uuid"
)

// The tests of the server play the quest, or a toy whose rules a test can decide (see toy_game_test.go).

const testTickInterval = 20 * time.Millisecond

// newName returns a name that nobody else in a room has.
func newName(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

// botQuest is a game for the tests of bot players, which the quest does not have.
type botQuest struct{ quest.Quest }

func (botQuest) BotPlayers() bool { return true }

// newClockRoom builds a room of a game on a manual clock with two players, "ann" and "ben".
func newClockRoom(t *testing.T, game engine.Game, mapType game_maps.MapType, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *simclock.ManualClock) {
	t.Helper()
	clock := simclock.NewManualClock()
	opts = append([]RoomOption{WithClock(clock)}, opts...)
	room, err := NewGameRoomWithTrainingConfig(game, "room-id", "room", "PASSWORD", "ABCD", mapType, nil, trainingOptions, opts...)
	if err != nil {
		t.Fatalf("Failed to create room: %v", err)
	}
	for _, id := range []string{"ann", "ben"} {
		addPlayer(t, room, id)
	}
	return room, clock
}

// newManualClockRoom is newClockRoom for the Vale, where no enemy sees the start.
func newManualClockRoom(t *testing.T, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *simclock.ManualClock) {
	t.Helper()
	return newClockRoom(t, quest.Quest{}, quest.MapVale, trainingOptions, opts...)
}

// newArenaRoom is newClockRoom for the arena, where every enemy sees the start and attacks.
func newArenaRoom(t *testing.T, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *simclock.ManualClock) {
	t.Helper()
	return newClockRoom(t, quest.Quest{}, quest.MapArena, trainingOptions, opts...)
}

func roomTick(room *GameRoom) *game_objects.GameEvent {
	return game_objects.NewGameEvent(room.ID, game_objects.EventGameTick, nil, 1, nil)
}

// tickRoom moves the clock of the room by a tick and runs it.
func tickRoom(room *GameRoom, clock *simclock.ManualClock) {
	clock.Advance(testTickInterval)
	applyEvent(room, roomTick(room))
}

// tickUpdate runs one tick of the room and returns the update that clients get for it.
func tickUpdate(t *testing.T, room *GameRoom, clock *simclock.ManualClock) *types.GameUpdate {
	t.Helper()
	clock.Advance(testTickInterval)
	update := eventUpdate(room, roomTick(room))
	if update == nil {
		t.Fatal("the tick sent no update")
	}
	return update
}

// tickUntil ticks the room until condition holds, for a minute of sim time at most, and returns the sim
// time that took.
func tickUntil(t *testing.T, room *GameRoom, clock *simclock.ManualClock, what string, condition func() bool) time.Duration {
	t.Helper()
	for elapsed := time.Duration(0); elapsed <= time.Minute; elapsed += testTickInterval {
		if condition() {
			return elapsed
		}
		tickRoom(room, clock)
	}
	t.Fatalf("within a minute of sim time it did not happen that %s", what)
	return 0
}

// actionEvent returns the event of an action of a player.
func actionEvent(t *testing.T, room *GameRoom, id string, action types.Action) *game_objects.GameEvent {
	t.Helper()
	event, err := room.rules.ParseAction(id, action)
	if err != nil {
		t.Fatalf("action %+v: %v", action, err)
	}
	return event
}

// pressKey lets a player hold a key. The next tick is the first that shows it.
func pressKey(t *testing.T, room *GameRoom, id, key string) {
	t.Helper()
	applyEvent(room, actionEvent(t, room, id, keyAction(key, true)))
}

func roomObject(t *testing.T, room *GameRoom, id string) game_objects.GameObject {
	t.Helper()
	object, exists := room.ObjectManager.GetObject(id)
	if !exists || object == nil {
		t.Fatalf("%s is not in the room", id)
	}
	return object
}

// storedState returns a value in the stored state of an object.
func storedState(t *testing.T, room *GameRoom, id, key string) any {
	t.Helper()
	value, exists := roomObject(t, room, id).GetStateValue(key)
	if !exists {
		t.Fatalf("%s has no state %q", id, key)
	}
	return value
}

func storedFloat(t *testing.T, room *GameRoom, id, key string) float64 {
	t.Helper()
	return storedState(t, room, id, key).(float64)
}

func isDead(t *testing.T, room *GameRoom, id string) bool {
	t.Helper()
	return storedState(t, room, id, constants.StateDead).(bool)
}

func assertDead(t *testing.T, room *GameRoom, id string, want bool) {
	t.Helper()
	if got := isDead(t, room, id); got != want {
		t.Errorf("%s dead = %v, want %v", id, got, want)
	}
}

// objectsOfType returns the objects of a type in the room, in the order they were added.
func objectsOfType(room *GameRoom, objectType string) []game_objects.GameObject {
	var objects []game_objects.GameObject
	for _, object := range room.ObjectManager.GetAllObjects() {
		if object.GetObjectType() == objectType {
			objects = append(objects, object)
		}
	}
	return objects
}

// waitForState ticks a room without a tick loop until the stored state of an object has want under key.
func waitForState(t *testing.T, room *GameRoom, id, key string, want any) {
	t.Helper()
	var got any
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		applyEvent(room, roomTick(room))
		if got = storedState(t, room, id, key); got == want {
			return
		}
	}
	t.Fatalf("%s = %v, want %v", key, got, want)
}

func assertStats(t *testing.T, room *GameRoom, id string, want engine.Stats) {
	t.Helper()
	if got := room.Stats()[id]; !reflect.DeepEqual(got, want) {
		t.Errorf("the statistics of %s are %v, want %v", id, got, want)
	}
}

// questStats returns the statistics of a hero or an enemy.
func questStats(kills, deaths, damage float64) engine.Stats {
	return engine.Stats{"kills": kills, "deaths": deaths, "damage": damage}
}

// newQuietServer returns a server that runs none of its workers: the updates it queues stay in
// its queue, so that a test can count them.
func newQuietServer() *Server {
	return &Server{
		gameStateUpdateQueue: make(chan GameUpdateQueueItem, 100),
		spectatorUpdateQueue: make(chan SpectatorUpdateQueueItem, 100),
		connectionsByRoom:    make(map[string]map[string]*Connection),
		lastActivity:         make(map[string]time.Time),
		lastPersonConnected:  make(map[string]time.Time),
		roomManager:          NewRoomManager(),
		pingInterval:         WEBSOCKET_PING_INTERVAL,
		silenceTimeout:       WEBSOCKET_SILENCE_TIMEOUT,
	}
}
