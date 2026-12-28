package quest

import "math"

// brain is what an enemy that follows a script knows: it waits at its home, chases a hero that it
// sees, strikes when it is near enough, and goes home when it has lost the hero.
type brain struct {
	homeX, homeY float64
	target       *Actor
	// seenX and seenY are where it last saw its target
	seenX, seenY float64
}

const (
	// arrivedPx is how near to a place counts as being there
	arrivedPx = 4.0
	// strikeRoomPx is how much nearer than its reach an enemy goes before it strikes, so that a hero
	// that walks away can still be hit
	strikeRoomPx = 12.0
)

// think lets an enemy choose what it does in this tick, and returns the direction that it walks in.
func (r *rules) think(a *Actor) (float64, float64) {
	b := a.brain
	if a.swing != "" {
		return 0, 0
	}
	if b.target == nil || b.target.dead || !r.isActor(b.target) || b.target.distanceTo(b.homeX, b.homeY) > LeashPx {
		b.target = r.nearestSeen(a)
	}
	if b.target == nil {
		return a.towards(b.homeX, b.homeY)
	}
	if r.sees(a, b.target) {
		b.seenX, b.seenY = b.target.x, b.target.y
		reach := a.kind.RadiusPx + a.kind.Attack.ReachPx + b.target.kind.RadiusPx - strikeRoomPx
		if a.distanceTo(b.seenX, b.seenY) <= reach {
			a.dir = math.Atan2(b.seenY-a.y, b.seenX-a.x)
			a.pressAttack()
			return 0, 0
		}
	} else if a.distanceTo(b.seenX, b.seenY) <= a.kind.RadiusPx {
		// Not to be seen from where it was last: give up
		b.target = nil
		return 0, 0
	}
	return a.towards(b.seenX, b.seenY)
}

// nearestSeen returns the nearest living hero that an enemy sees within its leash, or nil.
func (r *rules) nearestSeen(a *Actor) *Actor {
	var nearest *Actor
	for _, other := range r.actorsNear(a.x, a.y, SightPx) {
		if other.dead || !a.canHarm(other) || other.distanceTo(a.brain.homeX, a.brain.homeY) > LeashPx {
			continue
		}
		if nearest != nil && a.distanceTo(other.x, other.y) >= a.distanceTo(nearest.x, nearest.y) {
			continue
		}
		if r.sees(a, other) {
			nearest = other
		}
	}
	return nearest
}

// sees reports whether an enemy sees another actor: near enough, with no wall between them.
func (r *rules) sees(a, other *Actor) bool {
	return a.distanceTo(other.x, other.y) <= SightPx && !r.solids.Blocks(a.x, a.y, other.x, other.y)
}

// towards turns the actor to a place and returns the direction there, or 0 if it is there.
func (a *Actor) towards(x, y float64) (float64, float64) {
	if a.distanceTo(x, y) <= arrivedPx {
		return 0, 0
	}
	a.dir = math.Atan2(y-a.y, x-a.x)
	return unit(x-a.x, y-a.y)
}
