package quest

import (
	"errors"
	"math"
	"time"
)

// Mana is what every hero spends on its spells. Unlike stamina it comes back all the time, and a spell needs its whole
// cost.
type Mana struct {
	// Max is how much is full without a point on an attribute
	Max int `json:"max"`
	// PercentPerSec is how much comes back in a second, in percent of what is full
	PercentPerSec float64 `json:"percentPerSec"`
}

// manaRounding is how much less mana than a number still counts as that, as sums of parts of a second are not exact.
const manaRounding = 1e-9

func (m Mana) check() error {
	if m.Max <= 0 || m.PercentPerSec <= 0 {
		return errors.New("mana must have max and percentPerSec, both more than 0")
	}
	return nil
}

// mana returns what a hero has now.
func (a *Actor) mana() float64 {
	full := a.numbers()
	return min(float64(full.maxMana), a.manaLeft+a.clock.Now().Sub(a.manaAt).Seconds()*full.manaPerSec)
}

// setMana gives a hero so much mana now, but not more than is full.
func (a *Actor) setMana(mana float64) {
	a.manaLeft, a.manaAt = min(mana, float64(a.numbers().maxMana)), a.clock.Now()
}

// spendMana pays for a spell and reports whether it can start: only with its whole cost.
func (a *Actor) spendMana(cost float64) bool {
	mana := a.mana()
	if mana+manaRounding < cost {
		return false
	}
	a.setMana(max(0, mana-cost))
	return true
}

// manaFrom returns from when on a hero has so much mana, if it spends none until then: now, if it has that.
func (a *Actor) manaFrom(cost float64) time.Time {
	missing := max(0, cost-manaRounding-a.mana())
	return a.clock.Now().Add(time.Duration(math.Ceil(missing / a.numbers().manaPerSec * float64(time.Second))))
}

// shownMana returns the mana of a hero for clients, a whole number. It is rounded down, so that a hero has the mana for
// whatever costs no more than that.
func (a *Actor) shownMana() int {
	return int(math.Floor(a.mana() + manaRounding))
}
