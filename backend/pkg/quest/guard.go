package quest

import (
	"errors"
	"fmt"
	"math"
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// Guard is how the actors of a kind block. The zero value is that of a kind that does not:
// most enemies.
type Guard struct {
	// SpeedPxPerSec is how fast the actor walks with its guard up
	SpeedPxPerSec float64
	// HalfArcRad is how far to either side of its direction the guard covers the actor
	HalfArcRad float64
	// StaminaPerDamage is what a blocked blow costs for each point of its damage
	StaminaPerDamage float64
	// Break is how long the actor is staggered when a blow breaks its guard
	Break time.Duration
	// Parry is how long after the press that raised it the guard parries a blow, and ParryEvery how long after
	// the press before it a press has to come to do that. The guard of an enemy never parries: it has neither
	Parry, ParryEvery time.Duration
	// ParryStagger is how long whoever struck a parried blow is staggered
	ParryStagger time.Duration
}

type guardEntry struct {
	SpeedPxPerSec    float64 `json:"speedPxPerSec"`
	HalfArcRad       float64 `json:"halfArcRad"`
	StaminaPerDamage float64 `json:"staminaPerDamage"`
	BreakMs          int     `json:"breakMs"`
	ParryMs          int     `json:"parryMs"`
	ParryEveryMs     int     `json:"parryEveryMs"`
	ParryStaggerMs   int     `json:"parryStaggerMs"`
}

// parse returns the guard of an entry. That of a hero parries, and that of an enemy must have no number for it.
func (e guardEntry) parse(parries bool) (Guard, error) {
	err := checkNumbers("guard", []number{
		{"speedPxPerSec", e.SpeedPxPerSec, true}, {"halfArcRad", e.HalfArcRad, true},
		{"staminaPerDamage", e.StaminaPerDamage, true}, {"breakMs", float64(e.BreakMs), true},
		{"parryMs", float64(e.ParryMs), parries}, {"parryEveryMs", float64(e.ParryEveryMs), parries},
		{"parryStaggerMs", float64(e.ParryStaggerMs), parries},
	})
	if err == nil && e.HalfArcRad > math.Pi {
		err = errors.New("halfArcRad must not be more than half a turn")
	}
	if err != nil {
		return Guard{}, fmt.Errorf("guard: %w", err)
	}
	return Guard{
		SpeedPxPerSec: e.SpeedPxPerSec, HalfArcRad: e.HalfArcRad, StaminaPerDamage: e.StaminaPerDamage,
		Break: millis(e.BreakMs), Parry: millis(e.ParryMs), ParryEvery: millis(e.ParryEveryMs),
		ParryStagger: millis(e.ParryStaggerMs),
	}, nil
}

// holdGuard notes that the button of the guard is pressed or let go. A dead actor cannot press it. isRepeat is
// that no player presses it now: a client says again that it is held, which gives no parry, and
// does not raise a guard that has broken since the player pressed it.
func (a *Actor) holdGuard(isDown, isRepeat bool) {
	if isDown && a.dead {
		return
	}
	if isRepeat && a.guardBroken {
		return
	}
	a.guardBroken = false
	if isDown && !a.guardHeld {
		a.parryUntil = time.Time{}
		if now := a.clock.Now(); !isRepeat {
			if a.guardPressedAt.IsZero() || now.Sub(a.guardPressedAt) >= a.kind.Guard.ParryEvery {
				a.parryUntil = now.Add(a.kind.Guard.Parry)
			}
			a.guardPressedAt = now
		}
	}
	a.guardHeld = isDown
}

// wantsGuard reports whether the actor holds its guard up when it can: a hero while its button is held, and an
// enemy with a guard while it is engaged.
func (a *Actor) wantsGuard() bool {
	if a.brain == nil {
		return a.guardHeld
	}
	return a.kind.Guard != (Guard{}) && a.brain.target != nil
}

// updateGuard raises or lowers the guard: it is up while the actor wants it (see wantsGuard) and does nothing else.
// To raise it takes some stamina, but it stays up without any.
func (a *Actor) updateGuard() {
	switch {
	case !a.wantsGuard() || a.doing != "":
		a.lowerGuard()
	case !a.guardUp && a.stamina() > 0:
		if !a.kind.Stamina.UnderGuard {
			// Nothing comes back while it is up
			a.staminaLeft = a.stamina()
		}
		a.guardUp = true
	}
}

// lowerGuard takes the guard down, if it is up. If stamina did not come back under it, it does from now on, once
// the pause is over. If the guard comes up again without a new press it does not parry.
func (a *Actor) lowerGuard() {
	if !a.guardUp {
		return
	}
	a.guardUp = false
	a.parryUntil = time.Time{}
	if now := a.clock.Now(); !a.kind.Stamina.UnderGuard && a.staminaBackFrom.Before(now) {
		a.staminaBackFrom = now
	}
}

// guards reports whether the guard of the actor is up and covers it against what comes from a place.
func (a *Actor) guards(fromX, fromY float64) bool {
	off := math.Remainder(math.Atan2(fromY-a.y, fromX-a.x)-a.dir, 2*math.Pi)
	return a.guardUp && math.Abs(off) <= a.kind.Guard.HalfArcRad
}

// block pays for a blow that the guard of the actor stops. If there is not enough stamina the blow breaks the
// guard, and block returns how much of the damage gets through.
func (a *Actor) block(damage int) (through int, broken bool) {
	const rounding = 1e-9
	perDamage := a.kind.Guard.StaminaPerDamage
	missing := float64(damage)*perDamage - a.stamina()
	if missing <= rounding {
		a.spend(float64(damage) * perDamage)
		return 0, false
	}
	a.stagger(a.kind.Guard.Break)
	// Not up again before its button is pressed anew, and the stamina comes back without a pause
	a.guardHeld, a.guardBroken = false, true
	a.staminaLeft, a.staminaBackFrom = 0, a.clock.Now()
	return int(math.Ceil(missing/perDamage - rounding)), true
}

// stagger ends all that the actor does. It stands still and can do nothing for a time, from now on.
func (a *Actor) stagger(d time.Duration) {
	if a.swing() != "" {
		a.pause()
	}
	a.lowerGuard()
	a.chargeLeftPx, a.rollLeftPx = 0, 0
	a.dx, a.dy = 0, 0
	a.doing, a.doingUntil = ActStagger, a.clock.Now().Add(d)
}

// land settles a blow that has reached another actor and came from (fromX, fromY): the guard of that one
// turns it away for nothing or stops it for stamina, or it does harm. A parry staggers whoever struck it, but not
// one that shot from afar. It returns the events of it.
func (r *rules) land(a, other *Actor, attack *Attack, fromX, fromY float64) []*game_objects.GameEvent {
	if other.health == 0 {
		return nil // A blow of the same tick has killed it
	}
	if !other.guards(fromX, fromY) {
		return r.harm(a, other, attack.Damage, fromX, fromY)
	}
	if !a.clock.Now().After(other.parryUntil) {
		if attack.Mechanic != MechanicShot {
			a.stagger(other.kind.Guard.ParryStagger)
		}
		return []*game_objects.GameEvent{r.defended(a, other, DefenceParry)}
	}
	through, broken := other.block(attack.Damage)
	if !broken {
		return []*game_objects.GameEvent{r.defended(a, other, DefenceBlock)}
	}
	events := []*game_objects.GameEvent{r.defended(a, other, DefenceBreak)}
	return append(events, r.harm(a, other, through, fromX, fromY)...)
}

func (r *rules) defended(a, other *Actor, how string) *game_objects.GameEvent {
	return r.event(EventActorDefended, map[string]interface{}{
		"objectID": other.GetID(), "attackerID": a.GetID(), "how": how, "x": other.x, "y": other.y,
	})
}
