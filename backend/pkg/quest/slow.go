package quest

import "time"

// slowSpeed is how fast a slow enemy walks, as a part of its speed without the slow. Its attacks, a charge among them, and
// its pauses take as long as ever. Heroes are never slow, as their clients predict how they walk.
const slowSpeed = 0.5

// slow lets an enemy walk slowly for a time from now on. Of two slows the one that ends later counts.
func (a *Actor) slow(d time.Duration) {
	if until := a.clock.Now().Add(d); d > 0 && a.brain != nil && until.After(a.slowUntil) {
		a.slowUntil = until
	}
}

// isSlow reports whether an enemy is slow in the tick of now. A tick moves it for the time before it, so the one in which
// the slow ends still counts.
func (a *Actor) isSlow() bool {
	return !a.slowUntil.IsZero() && !a.clock.Now().After(a.slowUntil)
}

// slowMs returns when the slow of an enemy ends, in milliseconds of the sim clock, or 0 if it is over.
func (a *Actor) slowMs() int64 {
	if !a.clock.Now().Before(a.slowUntil) {
		return 0
	}
	return a.slowUntil.UnixMilli()
}
