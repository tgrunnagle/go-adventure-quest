package quest

import (
	"math"
	"time"

	"go-ws-server/pkg/engine/geo"
)

// brain is what an enemy that follows a script knows: it waits at its home, chases a hero that it
// sees, attacks when that can hit, and goes home when it has lost the hero. How near it goes depends on
// the mechanic of its attack. With a target it follows outside inputs instead while it gets any, but not for a
// time after a taunt. A script-only enemy gets none, and has a script of its own in scripts.
type brain struct {
	homeX, homeY float64
	// within is the hall of a boss, all of which its searches for a way cover, or nil for any other enemy
	within *geo.Box
	target *Actor
	// wasEngaged is whether it had a target in the last tick
	wasEngaged bool
	// seenX and seenY are where it last saw its target
	seenX, seenY float64
	// seenAt is when it last saw its target
	seenAt time.Time
	// controlled is whether inputs control the enemy, the last of which came at inputAt
	controlled bool
	inputAt    time.Time
	// tauntedUntil is how long the last taunt keeps the enemy from following inputs, and a boss from other heroes (see
	// challenge.go)
	tauntedUntil time.Time

	// Of a script-only enemy. way has the corners that are left of the way that its last search found, and
	// searchedAt is when that was
	way        []place
	searchedAt time.Time
	// side is the direction from its target in which its side of it is, if hasSide
	side    float64
	hasSide bool
	// near is how long it has been near its target since its last attack, hasAttacked whether it has not
	// stepped back since that attack, and backUntil how long it steps back
	near        time.Duration
	hasAttacked bool
	backUntil   time.Time

	// Of a script-only enemy with a shot. post is the firing place that its last search found, if hasPost,
	// and shotFrom where it last shot, if hasShot
	post     place
	hasPost  bool
	shotFrom place
	hasShot  bool
	// waitsSince is since when it has had a target without a shot: since it got one, or its last recovery ended
	waitsSince time.Time

	// boss is what the script of a boss knows
	boss bossBrain
}

const (
	// arrivedPx is how near to a place counts as being there
	arrivedPx = 4.0
	// strikeRoomPx is how much nearer than its reach an enemy goes before it strikes, so that a hero
	// that walks away can still be hit
	strikeRoomPx = 12.0
	// backStepPx is how much free ground an enemy needs behind it to back away
	backStepPx = 8.0
	// boltRoom is how much wider than a bolt the way of a shot has to be. travel looks at places that
	// are half a radius apart, so it can miss a corner that reaches up to 0.032 radii into the way, and
	// the bolt itself looks at other places
	boltRoom = 1.04
)

// scripts are those of script-only enemies, by the mechanic of their attack. A boss has confront, and every other
// enemy think.
var scripts = map[Mechanic]func(r *rules, a *Actor, step float64) (float64, float64){
	MechanicSweep: (*rules).raid,
	MechanicShot:  (*rules).stalk,
}

// decide returns the direction that an enemy walks in in this tick of step seconds: that of its inputs
// if it is controlled, has a target and was not just taunted, or else that of its script.
func (r *rules) decide(a *Actor, step float64) (float64, float64) {
	if a.kind.Boss != nil {
		return r.confront(a)
	}
	if a.kind.ScriptOnly {
		return scripts[a.kind.Attack.Mechanic](r, a, step)
	}
	b, now := a.brain, r.room.Clock().Now()
	if b.controlled && now.Sub(b.inputAt) >= controlFor {
		a.endControl()
	}
	if !b.controlled || a.isTaunted() {
		return r.think(a, step)
	}
	// Also in an attack, which the script does not look up from
	if r.hasLost(a) || (now.Sub(b.seenAt) >= forgetAfter && !r.sees(a, b.target)) {
		b.target = r.nearestSeen(a)
	}
	if b.target == nil {
		a.pressed = nil
		return r.think(a, step)
	}
	if r.sees(a, b.target) {
		b.seenX, b.seenY, b.seenAt = b.target.x, b.target.y, now
	}
	a.turn()
	return a.steer()
}

// noteEngaged begins the pause of an enemy in the first tick in which it has a target, before it can attack.
func (a *Actor) noteEngaged() {
	isEngaged := a.brain.target != nil
	if isEngaged && !a.brain.wasEngaged {
		a.pause()
	}
	a.brain.wasEngaged = isEngaged
}

// hasLost reports whether an enemy has no target, or one that is dead, gone or too far from its home.
func (r *rules) hasLost(a *Actor) bool {
	b := a.brain
	return b.target == nil || b.target.dead || !r.isActor(b.target) || b.target.distanceTo(b.homeX, b.homeY) > LeashPx
}

// takeControl notes that an enemy gets an input now.
func (a *Actor) takeControl() {
	if !a.brain.controlled {
		// Until an input turns it, it goes on looking where it does
		a.aim = a.dir
	}
	a.brain.controlled, a.brain.inputAt = true, a.clock.Now()
}

// endControl gives an enemy back to its script. An attack that it has begun runs to its end.
func (a *Actor) endControl() {
	a.brain.controlled = false
	a.held = nil
	a.pressed = nil
}

// think is the script of an enemy that is not script-only: it chooses what the enemy does in this tick of
// step seconds, and returns the direction that it walks in.
func (r *rules) think(a *Actor, step float64) (float64, float64) {
	b, now := a.brain, r.room.Clock().Now()
	if a.doing != "" { // An attack or a stagger
		if b.target != nil && r.sees(a, b.target) {
			b.seenAt = now
		}
		return 0, 0
	}
	if r.hasLost(a) {
		b.target = r.nearestSeen(a)
	}
	if b.target == nil {
		return a.towards(b.homeX, b.homeY)
	}
	if r.sees(a, b.target) {
		b.seenX, b.seenY, b.seenAt = b.target.x, b.target.y, now
		if r.canHit(a, b.target, &a.kind.Attack) {
			// Only from a target that it can hit: at a corner that is in the way it has to go nearer
			if awayX, awayY := r.backAway(a, b.target, step); awayX != 0 || awayY != 0 {
				a.dir = math.Atan2(-awayY, -awayX)
				return awayX, awayY
			}
			aimX, aimY := r.aimPoint(a, b.target, &a.kind.Attack)
			a.dir = math.Atan2(aimY-a.y, aimX-a.x)
			if !a.isPausing() {
				// Else the press could wait for the end of the pause, and its target be gone by then
				a.pressAttack()
			}
			return 0, 0
		}
	} else if a.distanceTo(b.seenX, b.seenY) <= a.kind.RadiusPx {
		// Not to be seen from where it was last: give up
		b.target = nil
		return 0, 0
	}
	return a.towards(b.seenX, b.seenY)
}

// canHit reports whether an enemy is where it attacks a target that it sees with one of its attacks.
func (r *rules) canHit(a, target *Actor, attack *Attack) bool {
	distance := a.distanceTo(target.x, target.y)
	switch attack.Mechanic {
	case MechanicShot:
		return distance <= attack.StartPx && r.isWayFree(a, a.x, a.y, target, attack, attack.BoltRadiusPx*boltRoom)
	case MechanicCharge:
		return distance >= attack.MinStartPx && distance <= attack.StartPx && r.isWayFree(a, a.x, a.y, target, attack, a.kind.RadiusPx)
	default:
		return distance <= a.kind.RadiusPx+attack.ReachPx+target.kind.RadiusPx-strikeRoomPx
	}
}

// isWayFree reports whether something round can go from (x, y), where an actor is or will be, straight on
// until it touches the target, so that an enemy does not shoot at or run into the corner that its target
// looks around. Where it aims depends on the attack.
func (r *rules) isWayFree(a *Actor, x, y float64, target *Actor, attack *Attack, radius float64) bool {
	aimX, aimY := r.aimPoint(a, target, attack)
	distance := max(0, math.Hypot(aimX-x, aimY-y)-radius-target.kind.RadiusPx)
	wayX, wayY := unit(aimX-x, aimY-y)
	_, _, free := r.travel(x, y, radius, wayX*distance, wayY*distance)
	return free
}

// aimPoint returns where an enemy aims to hit a target: at its middle, or for a charge at the place
// nearest to it where the enemy has room to stand. A hero beside a wall is nearer to it than a brute can
// be, and a charge straight at the hero would end at the wall.
func (r *rules) aimPoint(a, target *Actor, attack *Attack) (float64, float64) {
	touches := a.distanceTo(target.x, target.y) <= a.kind.RadiusPx+target.kind.RadiusPx
	if attack.Mechanic != MechanicCharge || touches {
		return target.x, target.y
	}
	return r.solids.Slide(target.x, target.y, a.kind.RadiusPx, 0, 0)
}

// backAway returns the direction in which an enemy goes to keep its distance from a target that it can
// shoot at, or 0 if it is far enough away, has no room behind it or could not shoot from there. Without
// the last it would go to and fro at a corner and never shoot.
func (r *rules) backAway(a, target *Actor, step float64) (float64, float64) {
	if a.distanceTo(target.x, target.y) >= a.kind.Attack.KeepAwayPx {
		return 0, 0
	}
	awayX, awayY := unit(a.x-target.x, a.y-target.y)
	if _, _, free := r.travel(a.x, a.y, a.kind.RadiusPx, awayX*backStepPx, awayY*backStepPx); !free {
		return 0, 0
	}
	stepPx := a.kind.SpeedPxPerSec * step
	if !r.isWayFree(a, a.x+awayX*stepPx, a.y+awayY*stepPx, target, &a.kind.Attack, a.kind.Attack.BoltRadiusPx*boltRoom) {
		return 0, 0
	}
	return awayX, awayY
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
