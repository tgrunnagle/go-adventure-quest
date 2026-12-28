package game_objects

// EventType represents the type of game event
type EventType string

// The event types that the engine raises or handles. A game adds its own.
const (
	EventGameTick        EventType = "game_tick"
	EventObjectCreated   EventType = "object_created"
	EventObjectDestroyed EventType = "object_destroyed"
)

// GameEvent represents an event in the game
type GameEvent struct {
	RoomID       string
	EventType    EventType
	Data         map[string]interface{}
	Priority     int
	SourceObject GameObject
}

// NewGameEvent creates a new GameEvent
func NewGameEvent(roomID string, eventType EventType, data map[string]interface{}, priority int, sourceObject GameObject) *GameEvent {
	return &GameEvent{
		RoomID:       roomID,
		EventType:    eventType,
		Data:         data,
		Priority:     priority,
		SourceObject: sourceObject,
	}
}
