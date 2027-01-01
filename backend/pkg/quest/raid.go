package quest

import (
	"cmp"
	"math"
	"slices"
	"time"
)

const (
	// strikeWithinRad is how far from its side of a hero an enemy may be when it attacks
	strikeWithinRad = math.Pi / 6
	// roundPx is how far from a hero an enemy goes around it: out of the reach of a sword, and near enough
	// to count as near
	roundPx = 90.0
	// roundStepRad is how far around the hero the place is that it walks to on the way to its side
	roundStepRad = 0.6
	// nearPx is how near to a hero counts as near, and patience how long an enemy is near without an attack
	// until it attacks from any side
	nearPx   = 100.0
	patience = 3500 * time.Millisecond
	// stepBackFor is how long an enemy walks away from its hero after an attack
	stepBackFor = 700 * time.Millisecond
)

// raid is the script of a script-only enemy with a sweep. Such an enemy finds its way around walls to a hero
// that it has seen in the last 3 s, shares out the sides around the hero with the others that are after the
// same one, and steps back after each attack. It returns the direction that it walks in.
func (r *rules) raid(a *Actor, step float64) (float64, float64) {
	b, now := a.brain, r.room.Clock().Now()
	sees := r.watch(a)
	if a.doing != "" { // An attack, or a stagger, which is not one
		if a.swing() != "" {
			b.hasAttacked, b.near = true, 0
		}
		return 0, 0
	}
	sees = r.keepTarget(a, sees)
	if b.target == nil {
		return r.goHome(a)
	}

	target := b.target
	if b.hasAttacked {
		b.hasAttacked, b.backUntil = false, now.Add(stepBackFor)
	}
	if now.Before(b.backUntil) {
		if x, y := r.stepBack(a); x != 0 || y != 0 {
			return x, y
		}
		b.backUntil = time.Time{}
	}
	if a.distanceTo(target.x, target.y) <= nearPx {
		b.near += time.Duration(step * float64(time.Second))
	}
	if sees {
		if to, isRound := r.wayRound(a); isRound {
			b.way = nil
			return a.towards(to.x, to.y)
		}
		if r.canHit(a, target, &a.kind.Attack) {
			a.face(target)
			a.pressAttack()
			return 0, 0
		}
	}
	return r.follow(a, &a.kind.Attack, sees)
}

// watch notes and returns whether a script-only enemy sees its target.
func (r *rules) watch(a *Actor) bool {
	b := a.brain
	if b.target == nil || !r.sees(a, b.target) {
		return false
	}
	b.seenAt = r.room.Clock().Now()
	return true
}

// keepTarget gives a script-only enemy another target, or none, if it has lost the one it has or not seen it
// for 3 s. It returns whether the enemy sees its target, given whether it saw the one before.
func (r *rules) keepTarget(a *Actor, sees bool) bool {
	b, now := a.brain, r.room.Clock().Now()
	if !r.hasLost(a) && now.Sub(b.seenAt) < forgetAfter {
		return sees
	}
	b.pursue(r.nearestSeen(a))
	b.seenAt = now
	return b.target != nil
}

// follow returns the direction in which a script-only enemy goes to its target, around walls. One that sees
// it, but has no way to it, looks at it.
func (r *rules) follow(a *Actor, attack *Attack, sees bool) (float64, float64) {
	target := a.brain.target
	x, y := r.goTo(a, place{target.x, target.y}, sees && r.isWayFree(a, a.x, a.y, target, attack, a.kind.RadiusPx))
	if x == 0 && y == 0 && sees {
		a.face(target)
	}
	return x, y
}

// goHome returns the direction in which an enemy without a target goes to its home, around walls. Without a
// way it goes straight, as an enemy without path finding does.
func (r *rules) goHome(a *Actor) (float64, float64) {
	home := place{a.brain.homeX, a.brain.homeY}
	x, y := r.goTo(a, home, r.hasRoomTo(a, home))
	if x == 0 && y == 0 {
		return a.towards(home.x, home.y)
	}
	return x, y
}

// pursue gives an enemy another target, or none, and ends what a script-only one did about the last one.
func (b *brain) pursue(target *Actor) {
	if target != b.target {
		b.target, b.way, b.hasSide, b.near, b.hasPost = target, nil, false, 0, false
	}
	if target == nil {
		b.hasAttacked, b.backUntil = false, time.Time{}
		b.hasShot, b.waitsSince = false, time.Time{}
	}
}

// face turns the actor to another one.
func (a *Actor) face(other *Actor) {
	a.dir = math.Atan2(other.y-a.y, other.x-a.x)
}

// stepBack returns the direction away from an enemy's target, which it looks at, or 0 if a wall is behind
// the enemy or it would leave the ground that its searches cover.
func (r *rules) stepBack(a *Actor) (float64, float64) {
	target := a.brain.target
	awayX, awayY := unit(a.x-target.x, a.y-target.y)
	if awayX == 0 && awayY == 0 {
		awayX, awayY = -math.Cos(a.dir), -math.Sin(a.dir)
	}
	behind := place{a.x + awayX*backStepPx, a.y + awayY*backStepPx}
	if !r.hasRoomTo(a, behind) || !a.brain.isInSearch(behind) {
		return 0, 0
	}
	a.dir = math.Atan2(-awayY, -awayX)
	return awayX, awayY
}

// wayRound returns where an enemy walks to on its way around its target to its side of it. It reports false
// if it is there, has no side, has waited long enough, or a wall is on the way or at its side: then it
// attacks from where it comes.
func (r *rules) wayRound(a *Actor) (place, bool) {
	b, target := a.brain, a.brain.target
	if !b.hasSide || b.near >= patience {
		return place{}, false
	}
	at := math.Atan2(a.y-target.y, a.x-target.x)
	off := math.Remainder(b.side-at, 2*math.Pi)
	if math.Abs(off) <= strikeWithinRad {
		return place{}, false
	}
	strikePx := a.kind.RadiusPx + target.kind.RadiusPx
	if r.solids.Overlaps(target.x+strikePx*math.Cos(b.side), target.y+strikePx*math.Sin(b.side), a.kind.RadiusPx) {
		return place{}, false
	}
	next := at + max(-roundStepRad, min(off, roundStepRad))
	to := place{target.x + roundPx*math.Cos(next), target.y + roundPx*math.Sin(next)}
	return to, r.hasRoomTo(a, to)
}

// shareSides gives the script-only enemies with a sweep that are after the same hero a side of it each,
// evenly, whenever there are others than in the tick before. One alone has none: it comes straight.
func (r *rules) shareSides() {
	groups := make(map[*Actor][]*Actor)
	for _, a := range r.actors {
		if a.kind.ScriptOnly && a.kind.Attack.Mechanic == MechanicSweep && !a.dead && a.brain.target != nil {
			groups[a.brain.target] = append(groups[a.brain.target], a)
		}
	}
	for target, group := range groups {
		if !slices.Equal(group, r.raiders[target]) {
			spreadOut(target, group)
		}
	}
	r.raiders = groups
}

// spreadOut gives each of a group a side of its target. They keep the order in which they stand around it,
// and one of them the side where it is: the one with which all have the shortest way.
func spreadOut(target *Actor, group []*Actor) {
	type raider struct {
		*brain
		at float64
	}
	raiders := make([]raider, len(group))
	for i, a := range group {
		raiders[i] = raider{a.brain, math.Atan2(a.y-target.y, a.x-target.x)}
	}
	slices.SortStableFunc(raiders, func(a, b raider) int { return cmp.Compare(a.at, b.at) })
	apart := 2 * math.Pi / float64(len(raiders))
	shortest := math.Inf(1)
	first := 0.0
	for i, keeps := range raiders {
		base, turns := keeps.at-float64(i)*apart, 0.0
		for j, other := range raiders {
			turns += math.Abs(math.Remainder(base+float64(j)*apart-other.at, 2*math.Pi))
		}
		if turns < shortest {
			first, shortest = base, turns
		}
	}
	for i, one := range raiders {
		one.side, one.hasSide = first+float64(i)*apart, len(raiders) > 1
	}
}
