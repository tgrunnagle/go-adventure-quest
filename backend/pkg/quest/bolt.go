package quest

import (
	"fmt"
	"math"
	"slices"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Bolt is what a shot sends: it flies straight on until it hits somebody it can harm or a wall, or
// has flown its range. It is as it was shot, whatever becomes of its shooter meanwhile.
type Bolt struct {
	*game_objects.BaseGameObject
	shooter *Actor
	// attack is what the shooter shot it with, and fromX and fromY are where the shooter stood
	attack       *Attack
	fromX, fromY float64

	x, y, dx, dy float64
	// passed are those that evaded it as it touched them, which it cannot hit any more
	passed []*Actor
	// leftPx is how far it still flies
	leftPx float64
}

// newBolt returns a bolt that leaves its shooter in the direction that the shooter has.
func newBolt(id string, shooter *Actor, attack *Attack) *Bolt {
	b := &Bolt{
		BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeBolt),
		shooter:        shooter,
		attack:         attack,
		fromX:          shooter.x, fromY: shooter.y,
		x: shooter.x, y: shooter.y,
		dx:     attack.BoltSpeedPxPerSec * math.Cos(shooter.dir),
		dy:     attack.BoltSpeedPxPerSec * math.Sin(shooter.dir),
		leftPx: attack.BoltRangePx,
	}
	b.SetStates(map[string]interface{}{
		constants.StateID:     id,
		constants.StateDx:     b.dx,
		constants.StateDy:     b.dy,
		constants.StateDir:    shooter.dir,
		constants.StateRadius: attack.BoltRadiusPx,
		StateFaction:          string(shooter.kind.Faction),
	})
	b.publish()
	return b
}

// publish writes where clients get that the bolt is.
func (b *Bolt) publish() {
	b.SetStates(map[string]interface{}{constants.StateX: b.x, constants.StateY: b.y})
}

// GetBoundingShape returns the circle that the bolt takes up.
func (b *Bolt) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(b.x, b.y), b.attack.BoltRadiusPx)
}

// loose lets a bolt leave its shooter. It flies from the next tick on.
func (r *rules) loose(shooter *Actor, attack *Attack) *game_objects.GameEvent {
	r.boltsLoosed++
	bolt := newBolt(fmt.Sprintf("bolt-%d", r.boltsLoosed), shooter, attack)
	r.bolts = append(r.bolts, bolt)
	return r.event(game_objects.EventObjectCreated, map[string]interface{}{"type": ObjectTypeBolt, "object": bolt})
}

// flyBolts moves every bolt for step seconds, and returns the hits and the ends of those that ended.
func (r *rules) flyBolts(step float64) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	var flying []*Bolt
	for _, b := range r.bolts {
		hit, ended := r.fly(b, step)
		events = append(events, hit...)
		if ended {
			events = append(events, r.event(game_objects.EventObjectDestroyed, map[string]interface{}{"objectID": b.GetID()}))
			continue
		}
		b.publish()
		flying = append(flying, b)
	}
	r.bolts = flying
	return events
}

// fly moves a bolt for step seconds. It returns the hit, if there was one, and whether the bolt ended.
func (r *rules) fly(b *Bolt, step float64) (events []*game_objects.GameEvent, ended bool) {
	attack := b.attack
	fromX, fromY := b.x, b.y
	distance := min(attack.BoltSpeedPxPerSec*step, b.leftPx)
	wayX, wayY := unit(b.dx, b.dy)
	x, y, free := r.travel(fromX, fromY, attack.BoltRadiusPx, wayX*distance, wayY*distance)

	var first *Actor
	firstAt := math.Inf(1)
	for _, other := range r.actorsAlong(fromX, fromY, x, y, attack.BoltRadiusPx) {
		if other.health == 0 || !b.shooter.canHarm(other) || slices.Contains(b.passed, other) {
			continue
		}
		at, touches := touchesAt(fromX, fromY, x, y, attack.BoltRadiusPx, other)
		switch {
		case touches && other.evades():
			b.passed = append(b.passed, other)
		case touches && at < firstAt:
			first, firstAt = other, at
		}
	}
	if first != nil {
		return r.harm(b.shooter, first, attack.Damage, b.fromX, b.fromY), true
	}
	b.x, b.y = x, y
	b.leftPx -= distance
	return nil, !free || b.leftPx <= 0
}
