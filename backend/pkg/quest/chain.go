package quest

import (
	"math"
	"slices"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// chain strikes the nearest enemy ahead of a hero, and then the nearest to that one that it has not struck, and so on, all
// at once. A guard that stops a strike ends it, and a guard counts by the way to the one struck before. Who has no target
// goes looking where the hero stands. It returns the events of it, of which the first has its way.
func (r *rules) chain(hero *Actor, attack *Attack) []*game_objects.GameEvent {
	points := [][2]float64{{hero.x, hero.y}}
	var events []*game_objects.GameEvent
	var struck []*Actor
	for last := hero; len(struck) < attack.ChainStrikes; {
		next := r.nextInChain(hero, last, attack, struck)
		if next == nil {
			break
		}
		struck, points = append(struck, next), append(points, [2]float64{next.x, next.y})
		c := &contact{by: hero, attack: attack, source: geo.NewPoint(last.x, last.y), fromX: hero.x, fromY: hero.y}
		events = append(events, r.touch(next, c)...)
		if c.isStopped {
			break
		}
		last = next
	}
	return append([]*game_objects.GameEvent{r.event(EventChained, map[string]interface{}{
		"attackerID": hero.GetID(), "x": hero.x, "y": hero.y, "points": points,
	})}, events...)
}

// nextInChain returns whom a chain of a hero strikes after last, which is the hero itself before the first: the nearest
// living enemy that it has not struck, that is near enough and that no wall hides from there, and for the first one that is
// ahead of the hero. Of several as near it is the one that came to the room first. It returns nil if there is none.
func (r *rules) nextInChain(hero, last *Actor, attack *Attack, struck []*Actor) *Actor {
	reach := attack.ChainNextPx
	if last == hero {
		reach = attack.ChainFirstPx
	}
	var nearest *Actor
	nearestAt := math.Inf(1)
	for _, other := range r.actorsNear(last.x, last.y, reach) {
		if other.health == 0 || !hero.canHarm(other) || slices.Contains(struck, other) {
			continue
		}
		distance := last.distanceTo(other.x, other.y)
		if distance > reach || distance >= nearestAt || last == hero && !hero.isAhead(other, attack.HalfArcRad) ||
			r.solids.Blocks(last.x, last.y, other.x, other.y) {
			continue
		}
		nearest, nearestAt = other, distance
	}
	return nearest
}

// isAhead reports whether the middle of another actor is no further than an angle to either side of where the actor looks.
func (a *Actor) isAhead(other *Actor, halfArcRad float64) bool {
	if a.x == other.x && a.y == other.y {
		return true
	}
	return math.Abs(math.Remainder(math.Atan2(other.y-a.y, other.x-a.x)-a.dir, 2*math.Pi)) <= halfArcRad
}
