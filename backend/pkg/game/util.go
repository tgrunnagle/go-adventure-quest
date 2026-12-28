package game

import (
	"errors"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"math"
	"time"
)

// GetExtrapolatedPosition returns the position and velocity of p at now, a reading of
// the room's sim clock, extrapolated from p's last location update. It is for arrows: a
// player moves under its own gravity and dashes, see PlayerGameObject.moveTo.
func GetExtrapolatedPosition(p game_objects.GameObject, now time.Time) (float64, float64, float64, float64, error) {
	lastUpdateTime, exists := p.GetStateValue(constants.StateLastLocUpdateTime)
	if !exists {
		return 0.0, 0.0, 0.0, 0.0, errors.New("missing lastLocUpdateTime state")
	}

	dx, exists := p.GetStateValue(constants.StateDx)
	if !exists {
		return 0.0, 0.0, 0.0, 0.0, errors.New("missing dx state")
	}
	dy, exists := p.GetStateValue(constants.StateDy)
	if !exists {
		return 0.0, 0.0, 0.0, 0.0, errors.New("missing dy state")
	}
	x, exists := p.GetStateValue(constants.StateX)
	if !exists {
		return 0.0, 0.0, 0.0, 0.0, errors.New("missing x state")
	}
	y, exists := p.GetStateValue(constants.StateY)
	if !exists {
		return 0.0, 0.0, 0.0, 0.0, errors.New("missing y state")
	}

	gravity := 0.0
	if _, exists = p.GetProperty(game_objects.GameObjectPropertyMassKg); exists {
		gravity = AccelerationDueToGravityMetersPerSec2 * constants.PxPerMeter
	}
	maxSpeed := MaxVelocityMetersPerSec * constants.PxPerMeter
	if p.GetObjectType() == ObjectTypeArrow {
		maxSpeed = ArrowMaxVelocityMetersPerSec * constants.PxPerMeter
	}

	elapsedSec := now.Sub(lastUpdateTime.(time.Time)).Seconds()
	nextX := x.(float64) + dx.(float64)*elapsedSec
	nextY := y.(float64) + dy.(float64)*elapsedSec
	nextDy := capVelocity(dy.(float64)+elapsedSec*gravity, maxSpeed)
	nextDx := capVelocity(dx.(float64), maxSpeed)
	return nextX, nextY, nextDx, nextDy, nil
}

// capVelocity limits a velocity on one axis to limit, in either direction.
// TODO cap velocity vector magnitude, rather than each direction
func capVelocity(velocity, limit float64) float64 {
	return math.Max(-limit, math.Min(velocity, limit))
}
