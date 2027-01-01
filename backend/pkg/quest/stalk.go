package quest

import (
	"math"
	"time"

	"go-ws-server/pkg/engine/geo"
)

const (
	// movePx is how far from where it last shot the next firing place of an enemy is at least
	movePx = 60.0
	// hurryAfter is how long an enemy has a target without a shot until it shoots from where it is
	hurryAfter = 2500 * time.Millisecond
	// leadStep is how far apart the moments are at which an enemy looks where its target will be: a tick
	leadStep = 20 * time.Millisecond
	// therePx is how far off its firing place an enemy may be by rounding
	therePx = 1e-6
)

// stalk is the script of a script-only enemy with a shot. Such an enemy keeps its target and finds its way as
// one with a sweep does (see raid). It shoots from a firing place, at where its target will be, and goes to
// another firing place after each shot. It returns the direction that it walks in.
func (r *rules) stalk(a *Actor, step float64) (float64, float64) {
	b, now := a.brain, r.room.Clock().Now()
	sees := r.watch(a)
	if a.doing != "" {
		if a.doing == SwingWindup {
			b.shotFrom, b.hasShot = place{a.x, a.y}, true
		}
		b.waitsSince = now
		return 0, 0
	}
	sees = r.keepTarget(a, sees)
	if b.target == nil {
		return r.goHome(a)
	}
	if b.waitsSince.IsZero() {
		b.waitsSince = now
	}

	target, here, walls := b.target, place{a.x, a.y}, r.paths.walls
	if b.hasPost && a.distanceTo(b.post.x, b.post.y) <= therePx {
		here = b.post
	}
	if sees && (now.Sub(b.waitsSince) >= hurryAfter || a.isFiringPlace(here, target, walls)) {
		began, inRange := r.shoot(a, here)
		if began {
			return 0, 0
		}
		if !inRange {
			b.hasPost = false
			return r.follow(a, &a.kind.Attack, sees)
		}
	}

	if !b.hasPost || !a.isFiringPlace(b.post, target, walls) {
		r.askFor(wish{by: a, forPost: true})
		if a.distanceTo(target.x, target.y) > a.kind.Attack.StartPx {
			// The target is out of shooting range, so any new firing place is closer to it: follow it until
			// the search answers
			b.hasPost = false
		}
	}
	if b.hasPost {
		// It keeps going to a place that is no firing place any more, until the next search replaces or drops
		// it: the target is too near to walk towards
		x, y := r.goToPost(a, step)
		if x == 0 && y == 0 && sees {
			a.face(target)
		}
		return x, y
	}
	if sees && a.distanceTo(target.x, target.y) <= a.kind.RadiusPx+target.kind.RadiusPx {
		a.face(target)
		return 0, 0
	}
	return r.follow(a, &a.kind.Attack, sees)
}

// shoot begins an attack of an enemy from the place where it is, at where its target will be, or at the target
// itself if a wall is in the way there. It does not if the bolt would end before the target, which inRange
// reports, or if a wall is in the way of both.
func (r *rules) shoot(a *Actor, here place) (began, inRange bool) {
	target, walls := a.brain.target, r.paths.walls
	aim, inRange := r.lead(a, target)
	if !inRange {
		return false, false
	}
	if !a.hasClearShot(here, aim, target.kind.RadiusPx, walls) {
		aim = place{target.x, target.y}
		if !a.hasClearShot(here, aim, target.kind.RadiusPx, walls) {
			return false, true
		}
	}
	a.dir = math.Atan2(aim.y-a.y, aim.x-a.x)
	a.pressAttack()
	return true, true
}

// goToPost returns the direction in which an enemy goes to its firing place, or 0 if it is there. It is
// shorter than 1 in the last tick, so that the enemy ends right there and not a few pixels away, from where
// a wall could be in the way of its bolt.
func (r *rules) goToPost(a *Actor, step float64) (float64, float64) {
	post := a.brain.post
	distance := a.distanceTo(post.x, post.y)
	stepPx := a.kind.SpeedPxPerSec * step
	if distance <= therePx || stepPx <= 0 {
		return 0, 0
	}
	if distance > max(arrivedPx, stepPx) {
		return r.goTo(a, post, r.hasRoomTo(a, post))
	}
	a.dir = math.Atan2(post.y-a.y, post.x-a.x)
	part := min(1, distance/stepPx)
	x, y := unit(post.x-a.x, post.y-a.y)
	return x * part, y * part
}

// lead returns where the target of an enemy will be when the bolt of an attack that begins now meets it, if it
// walks on as it does now, along the walls that it runs into. It reports false if that is out of the bolt's
// range.
func (r *rules) lead(a, target *Actor) (place, bool) {
	attack, at := a.kind.Attack, place{target.x, target.y}
	wayX, wayY := target.steer()
	if target.swing() != "" || target.act() == ActStagger {
		wayX, wayY = 0, 0
	}
	stepPx := target.speed() * leadStep.Seconds()
	// It also walks in the tick in which the wind-up begins, since enemies have their turn before heroes
	for flies := -attack.Windup; ; flies += leadStep {
		at.x, at.y = r.solids.Slide(at.x, at.y, target.kind.RadiusPx, wayX*stepPx, wayY*stepPx)
		flownPx := min(attack.BoltSpeedPxPerSec*flies.Seconds(), attack.BoltRangePx)
		if flownPx >= a.distanceTo(at.x, at.y) {
			return at, true
		}
		if flownPx >= attack.BoltRangePx {
			return at, false
		}
	}
}

// isFiringPlace reports whether an enemy can shoot at a target from a place: neither too near nor too far
// away, not where it last shot, and with a free way for its bolt.
func (a *Actor) isFiringPlace(at place, target *Actor, walls []geo.Box) bool {
	b, attack := a.brain, &a.kind.Attack
	distance := math.Hypot(target.x-at.x, target.y-at.y)
	if distance < attack.KeepAwayPx || distance > attack.StartPx {
		return false
	}
	if b.hasShot && math.Hypot(b.shotFrom.x-at.x, b.shotFrom.y-at.y) < movePx {
		return false
	}
	return a.hasClearShot(at, place{target.x, target.y}, target.kind.RadiusPx, walls)
}

// hasClearShot reports whether a bolt of an enemy at one place has a free way until it touches something of a
// radius at another one. It goes over a list of walls, and not along the way as isWayFree does, since a search
// for a firing place asks it for so many places that this would take several times as long.
func (a *Actor) hasClearShot(from, to place, radius float64, walls []geo.Box) bool {
	boltPx := a.kind.Attack.BoltRadiusPx * boltRoom
	distance := max(0, math.Hypot(to.x-from.x, to.y-from.y)-boltPx-radius)
	wayX, wayY := unit(to.x-from.x, to.y-from.y)
	end := place{from.x + wayX*distance, from.y + wayY*distance}
	for _, wall := range walls {
		if passesNear(from, end, boltPx, wall) {
			return false
		}
	}
	return true
}

// passesNear reports whether the straight way from one place to another comes nearer to a wall than a
// distance.
func passesNear(from, to place, distance float64, wall geo.Box) bool {
	if !crosses(from, to, wall.Grow(distance)) {
		return false
	}
	if crosses(from, to, wall) {
		return true
	}
	// The nearest points of the two are an end of the way or a corner of the wall
	for _, end := range []place{from, to} {
		x, y := max(wall.Left, min(end.x, wall.Right)), max(wall.Top, min(end.y, wall.Bottom))
		if math.Hypot(x-end.x, y-end.y) < distance {
			return true
		}
	}
	moveX, moveY := to.x-from.x, to.y-from.y
	length := moveX*moveX + moveY*moveY
	for _, corner := range []place{{wall.Left, wall.Top}, {wall.Right, wall.Top}, {wall.Left, wall.Bottom}, {wall.Right, wall.Bottom}} {
		at := 0.0
		if length > 0 {
			at = max(0, min(((corner.x-from.x)*moveX+(corner.y-from.y)*moveY)/length, 1))
		}
		if math.Hypot(from.x+at*moveX-corner.x, from.y+at*moveY-corner.y) < distance {
			return true
		}
	}
	return false
}

// crosses reports whether the straight way from one place to another has a point in a box.
func crosses(from, to place, box geo.Box) bool {
	first, last := 0.0, 1.0
	for _, side := range [2][4]float64{{from.x, to.x, box.Left, box.Right}, {from.y, to.y, box.Top, box.Bottom}} {
		start, move, low, high := side[0], side[1]-side[0], side[2], side[3]
		if move == 0 {
			if start < low || start > high {
				return false
			}
			continue
		}
		in, out := (low-start)/move, (high-start)/move
		first, last = max(first, min(in, out)), min(last, max(in, out))
	}
	return first <= last
}

// findPost searches the firing place of an enemy with the shortest way there, and the way. Of two equally near
// it takes the one that the search comes to first. If there is none it finds the way to the target.
func (r *rules) findPost(a *Actor) {
	p, b := r.paths, a.brain
	b.hasPost, b.way = false, nil
	start := r.startOf(a)
	if start < 0 {
		return
	}
	// The walls that can be in the way of a bolt
	p.near = p.near[:0]
	reach := a.kind.Attack.StartPx + a.kind.Attack.BoltRadiusPx*boltRoom
	for _, wall := range p.walls {
		if wall.Grow(reach).Contains(b.target.x, b.target.y) {
			p.near = append(p.near, wall)
		}
	}
	goal := p.reach(a, start, func(i int) bool { return a.isFiringPlace(p.at(i), b.target, p.near) })
	if b.hasPost = goal >= 0; b.hasPost {
		b.post = p.at(goal)
	} else if goal = r.goalAt(a, place{b.target.x, b.target.y}); goal < 0 || p.reached[goal] != p.search {
		return
	}
	b.way = p.corners(start, goal, a.kind.RadiusPx)
}
