package quest

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Roll is how the actors of a kind roll. The zero value is that of a kind that does not: every enemy.
type Roll struct {
	// Stamina is what a roll costs
	Stamina       int
	SpeedPxPerSec float64
	// IFrames is how long from its start on nothing hurts the actor, Moving how long it moves, and
	// Recovery how long it then stands
	IFrames, Moving, Recovery time.Duration
}

type rollEntry struct {
	Stamina       int     `json:"stamina"`
	SpeedPxPerSec float64 `json:"speedPxPerSec"`
	IFramesMs     int     `json:"iframesMs"`
	MovingMs      int     `json:"movingMs"`
	RecoveryMs    int     `json:"recoveryMs"`
}

func (e rollEntry) parse() (Roll, error) {
	err := checkNumbers("roll", []number{
		{"stamina", float64(e.Stamina), true}, {"speedPxPerSec", e.SpeedPxPerSec, true},
		{"iframesMs", float64(e.IFramesMs), true}, {"movingMs", float64(e.MovingMs), true},
		{"recoveryMs", float64(e.RecoveryMs), true},
	})
	if err == nil && e.IFramesMs > e.MovingMs {
		err = errors.New("iframesMs must not be more than movingMs")
	}
	if err != nil {
		return Roll{}, fmt.Errorf("roll: %w", err)
	}
	return Roll{
		Stamina: e.Stamina, SpeedPxPerSec: e.SpeedPxPerSec,
		IFrames: millis(e.IFramesMs), Moving: millis(e.MovingMs), Recovery: millis(e.RecoveryMs),
	}, nil
}

// startRoll starts a roll in a direction.
func (a *Actor) startRoll(direction float64) {
	roll := a.kind.Roll
	a.doing, a.doingUntil = ActRoll, a.clock.Now().Add(roll.Moving)
	a.rollX, a.rollY = math.Cos(direction), math.Sin(direction)
	a.rollLeftPx = roll.SpeedPxPerSec * roll.Moving.Seconds()
}

// advanceAct takes a running roll or a stagger further.
func (a *Actor) advanceAct() {
	now := a.clock.Now()
	if a.doing == ActRoll && !now.Before(a.doingUntil) {
		a.doing = ActRecover
		a.doingUntil = a.doingUntil.Add(a.kind.Roll.Recovery)
	}
	if (a.doing == ActRecover || a.doing == ActStagger) && !now.Before(a.doingUntil) {
		a.doing = ""
		a.turn()
	}
}

// evades reports whether the actor is in the i-frames of a roll, in which nothing hurts it.
func (a *Actor) evades() bool {
	roll := a.kind.Roll
	return a.doing == ActRoll && a.clock.Now().Before(a.doingUntil.Add(roll.IFrames-roll.Moving))
}

// roll moves an actor in its roll for step seconds, along the walls and through everybody.
func (r *rules) roll(a *Actor, step float64) {
	speed := a.kind.Roll.SpeedPxPerSec
	distance := min(speed*step, a.rollLeftPx)
	if a.rollLeftPx -= distance; a.rollLeftPx < 1e-6 {
		a.rollLeftPx = 0
	}
	a.dx, a.dy = a.rollX*speed, a.rollY*speed
	r.slide(a, a.rollX*distance, a.rollY*distance, step)
	// Clients go on moving the actor by its velocity: at the end of the roll it has none
	if a.rollLeftPx == 0 {
		a.dx, a.dy = 0, 0
	}
}
