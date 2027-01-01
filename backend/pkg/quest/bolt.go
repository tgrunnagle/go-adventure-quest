package quest

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Bolt is what a shot sends: it flies straight on until it hits somebody it can harm or a wall, or
// has flown its range. That of some spells explodes there, and that of others goes on through whom it harms. It is as it was shot, whatever becomes of its shooter meanwhile.
type Bolt struct {
	*game_objects.BaseGameObject
	shooter *Actor
	// attack is what the shooter shot it with, and fromX and fromY are where the shooter stood
	attack       *Attack
	fromX, fromY float64

	x, y, dx, dy float64
	// passed are those that evaded it as it touched them or stepped out of its way, or that it has gone through, which it
	// cannot hit any more
	passed []*Actor
	// leftPx is how far it still flies
	leftPx float64
	// isHeld is whether it waits where it has touched a hero, until that is settled (see contact)
	isHeld bool
}

// newBolt returns a bolt that leaves its shooter in a direction.
func newBolt(id string, shooter *Actor, attack *Attack, dir float64) *Bolt {
	b := &Bolt{
		BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeBolt),
		shooter:        shooter,
		attack:         attack,
		fromX:          shooter.x, fromY: shooter.y,
		x: shooter.x, y: shooter.y,
		dx:     attack.BoltSpeedPxPerSec * math.Cos(dir),
		dy:     attack.BoltSpeedPxPerSec * math.Sin(dir),
		leftPx: attack.BoltRangePx,
	}
	b.SetStates(map[string]interface{}{
		constants.StateID:     id,
		constants.StateDir:    dir,
		constants.StateRadius: attack.BoltRadiusPx,
		StateZ:                cmp.Or(attack.BoltHeightPx, boltHeightPx),
		StateFaction:          string(shooter.kind.Faction),
		StateUsedSkill:        attack.Skill,
	})
	b.publish()
	return b
}

// shotHeight returns how high the bolts of a press are drawn whose player pointed at a height of an enemy, or at none.
func shotHeight(pointedAt *float64) float64 {
	if pointedAt == nil {
		return boltHeightPx
	}
	return min(max(*pointedAt, minBoltHeightPx), maxBoltHeightPx)
}

// publish writes where clients get that the bolt is, and how fast it flies.
func (b *Bolt) publish() {
	dx, dy := b.dx, b.dy
	if b.isHeld {
		// Clients go on moving it by its velocity
		dx, dy = 0, 0
	}
	b.SetStates(map[string]interface{}{
		constants.StateX: b.x, constants.StateY: b.y, constants.StateDx: dx, constants.StateDy: dy,
	})
}

// flyPast lets the bolt go on past an actor that it has touched, and that it cannot hit any more.
func (b *Bolt) flyPast(a *Actor) {
	b.isHeld = false
	b.passed = append(b.passed, a)
}

// GetBoundingShape returns the circle that the bolt takes up.
func (b *Bolt) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(b.x, b.y), b.attack.BoltRadiusPx)
}

// loose lets the bolts of a shot leave its shooter, evenly to both sides of where it looks. They fly from the next tick
// on, and each settles by itself.
func (r *rules) loose(shooter *Actor, attack *Attack) []*game_objects.GameEvent {
	bolts := max(1, attack.Bolts)
	events := make([]*game_objects.GameEvent, 0, bolts)
	for i := range bolts {
		r.boltsLoosed++
		dir := shooter.dir + (float64(i)-float64(bolts-1)/2)*attack.BoltsApartRad
		bolt := newBolt(fmt.Sprintf("bolt-%d", r.boltsLoosed), shooter, attack, dir)
		r.bolts = append(r.bolts, bolt)
		events = append(events, r.event(game_objects.EventObjectCreated, map[string]interface{}{"type": ObjectTypeBolt, "object": bolt}))
	}
	return events
}

// fly moves a bolt for step seconds. It returns what it did to those that it hit, and its end, if it ended.
func (r *rules) fly(b *Bolt, step float64) []*game_objects.GameEvent {
	if b.isHeld {
		return nil
	}
	events, ended := r.advanceBolt(b, step)
	if ended {
		return append(events, r.endBolt(b))
	}
	b.publish()
	return events
}

// endBolt takes a bolt out of the room, and returns the event that says so.
func (r *rules) endBolt(b *Bolt) *game_objects.GameEvent {
	r.bolts = slices.DeleteFunc(r.bolts, func(other *Bolt) bool { return other == b })
	return r.event(game_objects.EventObjectDestroyed, map[string]interface{}{"objectID": b.GetID()})
}

// advanceBolt moves a bolt for step seconds. It returns what it did to those that it hit, and whether it
// ended. If it touches a hero with a hold it stays there until that is settled. One that explodes does so where it
// touches somebody, at a wall, and at the end of its range. One that goes through whom it harms ends only at a guard that
// stops it, at a wall, and at the end of its range.
func (r *rules) advanceBolt(b *Bolt, step float64) (events []*game_objects.GameEvent, ended bool) {
	attack := b.attack
	fromX, fromY := b.x, b.y
	distance := min(attack.BoltSpeedPxPerSec*step, b.leftPx)
	wayX, wayY := unit(b.dx, b.dy)
	x, y, free := r.travel(fromX, fromY, attack.BoltRadiusPx, wayX*distance, wayY*distance)

	// meeting is that it touches an actor, when it has gone a part of this way
	type meeting struct {
		with *Actor
		at   float64
	}
	var meetings []meeting
	for _, other := range r.actorsAlong(fromX, fromY, x, y, attack.BoltRadiusPx) {
		if other.health == 0 || !b.shooter.canHarm(other) || slices.Contains(b.passed, other) {
			continue
		}
		at, touches := touchesAt(fromX, fromY, x, y, attack.BoltRadiusPx, other)
		switch {
		case touches && other.hold() == 0 && other.evadedAt(r.room.Clock().Now()):
			b.passed = append(b.passed, other)
		case touches:
			meetings = append(meetings, meeting{other, at})
		}
	}
	slices.SortStableFunc(meetings, func(one, other meeting) int {
		if one.at == other.at && attack.GoesThrough { // Such as of two that stand in the shooter
			return cmp.Compare(one.with.distanceTo(fromX, fromY), other.with.distanceTo(fromX, fromY))
		}
		return cmp.Compare(one.at, other.at)
	})
	if len(meetings) > 0 && attack.ExplosionRadiusPx > 0 {
		b.x, b.y = fromX+(x-fromX)*meetings[0].at, fromY+(y-fromY)*meetings[0].at
		return r.explode(b), true
	}
	for _, m := range meetings {
		c := &contact{by: b.shooter, attack: attack, bolt: b, fromX: b.fromX, fromY: b.fromY}
		events = append(events, r.touch(m.with, c)...)
		if b.isHeld {
			b.x, b.y = fromX+(x-fromX)*m.at, fromY+(y-fromY)*m.at
			b.leftPx -= math.Hypot(b.x-fromX, b.y-fromY)
			return events, false
		}
		if !attack.GoesThrough || c.isStopped {
			return events, true
		}
		b.passed = append(b.passed, m.with)
	}
	b.x, b.y = x, y
	b.leftPx -= distance
	if free && b.leftPx > 0 {
		return events, false
	}
	if attack.ExplosionRadiusPx > 0 {
		events = r.explode(b)
	}
	return events, true
}

// explode lets a bolt explode where it is. It harms everyone whose edge is within its radius and that no wall hides from
// its centre, whom it has touched no more than the others. A guard counts by the way to the centre, but who has no target
// goes looking where the shooter stood.
func (r *rules) explode(b *Bolt) []*game_objects.GameEvent {
	radius := b.attack.ExplosionRadiusPx
	events := []*game_objects.GameEvent{r.event(EventExploded, map[string]interface{}{
		"x": b.x, "y": b.y, "radius": radius, "attackerID": b.shooter.GetID(),
	})}
	for _, other := range r.actorsNear(b.x, b.y, radius) {
		if other.health == 0 || !b.shooter.canHarm(other) || other.distanceTo(b.x, b.y) > radius+other.kind.RadiusPx ||
			r.solids.Blocks(b.x, b.y, other.x, other.y) {
			continue
		}
		events = append(events, r.touch(other, &contact{by: b.shooter, attack: b.attack, source: geo.NewPoint(b.x, b.y), fromX: b.fromX, fromY: b.fromY})...)
	}
	return events
}
