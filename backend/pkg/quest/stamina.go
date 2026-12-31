package quest

import (
	"fmt"
	"math"
	"time"
)

// Stamina is what the actors of a kind spend on their moves. The zero value is that of a kind that has
// none and pays nothing: most enemies.
type Stamina struct {
	Max int
	// PerSec is how much comes back in a second, once Pause has passed since some was last spent
	PerSec float64
	Pause  time.Duration
	// UnderGuard is whether it comes back also while the guard is up
	UnderGuard bool
}

type staminaEntry struct {
	Max        int     `json:"max"`
	PerSec     float64 `json:"perSec"`
	PauseMs    int     `json:"pauseMs"`
	UnderGuard bool    `json:"underGuard"`
}

func (e staminaEntry) parse() (Stamina, error) {
	err := checkNumbers("stamina", []number{
		{"max", float64(e.Max), true}, {"perSec", e.PerSec, true}, {"pauseMs", float64(e.PauseMs), true},
	})
	if err != nil {
		return Stamina{}, fmt.Errorf("stamina: %w", err)
	}
	return Stamina{Max: e.Max, PerSec: e.PerSec, Pause: millis(e.PauseMs), UnderGuard: e.UnderGuard}, nil
}

// stamina returns what the actor has left now.
func (a *Actor) stamina() float64 {
	if a.guardUp && !a.kind.Stamina.UnderGuard {
		return a.staminaLeft
	}
	has := a.kind.Stamina
	rested := a.clock.Now().Sub(a.staminaBackFrom)
	return min(float64(a.numbers().maxStamina), a.staminaLeft+max(0, rested.Seconds())*has.PerSec)
}

// shownStamina returns the stamina of the actor for clients, a whole number. It is 0 only if there is none
// left, so that a client can tell whether a move can start.
func (a *Actor) shownStamina() int {
	const rounding = 1e-9
	return int(math.Ceil(a.stamina() - rounding))
}

// spend pays for a move and reports whether it can start: with any stamina at all. One that costs more
// than is left takes what there is, so the last bit always buys one more move.
func (a *Actor) spend(cost float64) bool {
	if a.kind.Stamina == (Stamina{}) {
		return true
	}
	if a.stamina() <= 0 {
		return false
	}
	a.pay(cost)
	return true
}

// pay takes stamina from the actor, or all that there is if that is less, and starts the pause.
func (a *Actor) pay(cost float64) {
	a.staminaLeft, a.staminaBackFrom = max(0, a.stamina()-cost), a.clock.Now().Add(a.kind.Stamina.Pause)
}
