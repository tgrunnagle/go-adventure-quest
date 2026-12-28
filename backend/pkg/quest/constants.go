package quest

import (
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// Object types.
const (
	ObjectTypeHero       = "hero"
	ObjectTypeEnemy      = "enemy"
	ObjectTypeCheckpoint = "checkpoint"
)

// State keys of actors, besides those of the engine.
const (
	StateMaxHealth = "mh"
	StateFaction   = "fac"
	// StateSwing is where the actor is in its attack: "", SwingWindup or SwingRecovery
	StateSwing = "sw"
	// StateKills is how many enemies a hero has helped to kill since the reset
	StateKills = "kills"
	// StateCheckpoint is the ID of the checkpoint where a hero comes back to life, "" for the start
	StateCheckpoint = "cp"
)

// The parts of an attack. The blow falls between them.
const (
	SwingWindup   = "windup"
	SwingRecovery = "recovery"
)

// Faction is the side of an actor. Those of one side cannot harm each other.
type Faction string

const (
	FactionHeroes   Faction = "heroes"
	FactionMonsters Faction = "monsters"
)

// The events of the game. The inputs stay on the server; the others go to the clients.
const (
	EventMoveInput     game_objects.EventType = "move_input"
	EventTurnInput     game_objects.EventType = "turn_input"
	EventAttackInput   game_objects.EventType = "attack_input"
	EventInputReleased game_objects.EventType = "input_released"

	// EventActorHit is a blow that hit: objectID, attackerID, damage, x and y
	EventActorHit game_objects.EventType = "actor_hit"
	// EventActorDied is a death: objectID, killerIDs (everyone who harmed it in this life), x and y
	EventActorDied game_objects.EventType = "actor_died"
)

// The keys of the data of the input events.
const (
	dataPlayerID  = "playerId"
	dataKey       = "key"
	dataIsDown    = "isDown"
	dataDirection = "direction"
)

// Kind is what the actors of a kind have in common.
type Kind struct {
	ObjectType string
	Faction    Faction
	MaxHealth  int
	RadiusPx   float64
	// SpeedPxPerSec is how fast it walks
	SpeedPxPerSec float64
	Attack        Attack
	// Respawn is how long it is dead
	Respawn time.Duration
}

// Attack is a blow at everyone in front of the actor.
type Attack struct {
	Damage int
	// ReachPx is how far the blow reaches from the edge of the actor
	ReachPx float64
	// HalfArcRad is how far to either side of its direction the blow goes
	HalfArcRad float64
	// Windup is the time before the blow falls, and Recovery the time after it until the actor can
	// do something else. It stands still in both
	Windup, Recovery time.Duration
}

// Hero is what players play.
var Hero = Kind{
	ObjectType:    ObjectTypeHero,
	Faction:       FactionHeroes,
	MaxHealth:     100,
	RadiusPx:      14,
	SpeedPxPerSec: 170,
	Attack:        Attack{Damage: 25, ReachPx: 34, HalfArcRad: 1.05, Windup: 140 * time.Millisecond, Recovery: 260 * time.Millisecond},
	Respawn:       3 * time.Second,
}

// Skeleton is the enemy that chases the heroes it sees.
var Skeleton = Kind{
	ObjectType:    ObjectTypeEnemy,
	Faction:       FactionMonsters,
	MaxHealth:     150,
	RadiusPx:      14,
	SpeedPxPerSec: 95,
	Attack:        Attack{Damage: 20, ReachPx: 28, HalfArcRad: 0.8, Windup: 450 * time.Millisecond, Recovery: 650 * time.Millisecond},
	Respawn:       45 * time.Second,
}

const (
	// SightPx is how far away an enemy sees a hero that no wall hides
	SightPx = 260.0
	// LeashPx is how far from its home an enemy follows a hero
	LeashPx = 520.0
	// CheckpointTouchPx is how near to a checkpoint a hero has to be to touch it
	CheckpointTouchPx = 36.0
	// SpawnSpacingPx is how far apart heroes come to life at one place
	SpawnSpacingPx = 36.0
	// attackBuffer is how long the press of an attack waits for the one before it to end
	attackBuffer = 250 * time.Millisecond
	// viewMarginPx is how far past the edge of the screen a player gets updates, so that what comes
	// in is there before it is seen
	viewMarginPx = 100.0
	// gridCellPx is the size of the cells in which actors are looked up
	gridCellPx = 100.0
)
