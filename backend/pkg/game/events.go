package game

import "go-ws-server/pkg/engine/game_objects"

// The event types of this game, besides those in engine/game_objects.
const (
	EventPlayerKeyInput game_objects.EventType = "player_key_input"
	// EventPlayerKeysReleased releases every key a player holds, e.g. on losing its connection
	EventPlayerKeysReleased game_objects.EventType = "player_keys_released"
	EventPlayerClickInput   game_objects.EventType = "player_click_input"
	EventPlayerDirection    game_objects.EventType = "player_direction"
	EventPlayerDied         game_objects.EventType = "player_died"
	EventArrowCaught        game_objects.EventType = "arrow_caught"
	EventObjectCollision    game_objects.EventType = "collision"
)
