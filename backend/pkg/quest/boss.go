package quest

import (
	"cmp"
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/geo"
)

const (
	// mostInRow is how often a boss does the same attack one after the other if it could do another
	mostInRow = 3
	// hallEmptyFor is how long no living hero is in the hall of a boss until it is at its home, unharmed
	hallEmptyFor = 5 * time.Second
)

// bossBrain is what the script of a boss knows besides the rest of its brain.
type bossBrain struct {
	// chosen is the attack that it chose last, or nil before the first, and inRow how often it did so one after the other
	chosen *Attack
	inRow  int
	// emptySince is since when no living hero has been in its hall, or zero if one is
	emptySince time.Time
}

// hall returns where a boss of the room stays: the hall of the map, or all of a map without one.
func (r *rules) hall() geo.Box {
	if hall := r.room.Map().GetHall(); hall != nil {
		return *hall
	}
	sizeX, sizeY := r.room.Map().GetSize()
	return geo.Box{Right: float64(sizeX), Bottom: float64(sizeY)}
}

// confront is the script of a boss. It fights the living heroes in its hall, wherever they are there, and nobody else. It
// turns to the nearest whenever it is free to act, or for a time after a taunt to the one that taunted it, and stands
// still once it can reach it, also in its pause.
// It returns the direction that it walks in.
func (r *rules) confront(a *Actor) (float64, float64) {
	b, now := a.brain, r.room.Clock().Now()
	hall := r.hall()
	var heroes []*Actor
	for _, other := range r.actors {
		if !other.dead && a.canHarm(other) && hall.Contains(other.x, other.y) {
			heroes = append(heroes, other)
		}
	}
	if !slices.Contains(heroes, b.target) {
		// Who taunted it is dead or gone. The taunt must not hold it to the next hero that it turns to
		b.tauntedUntil = time.Time{}
	}
	if len(heroes) == 0 {
		b.pursue(nil)
		if b.boss.emptySince.IsZero() {
			b.boss.emptySince = now
		}
		if now.Sub(b.boss.emptySince) >= hallEmptyFor {
			r.restore(a)
		}
		return 0, 0
	}
	b.boss.emptySince = time.Time{}
	if a.doing != "" && slices.Contains(heroes, b.target) {
		return 0, 0
	}
	if a.isTaunted() {
		heroes = []*Actor{b.target}
	}
	slices.SortStableFunc(heroes, func(one, other *Actor) int {
		return cmp.Compare(a.distanceTo(one.x, one.y), a.distanceTo(other.x, other.y))
	})
	b.pursue(heroes[0])
	if a.doing != "" {
		return 0, 0
	}
	if attack, target := r.chooseAttack(a, heroes); attack != nil {
		b.pursue(target)
		aimX, aimY := r.aimPoint(a, target, attack)
		a.dir = math.Atan2(aimY-a.y, aimX-a.x)
		// Its pause begins later in the first tick with a target (see noteEngaged). Else the attack begins in this tick
		if b.wasEngaged && !a.isPausing() {
			a.choose(attack)
			a.pressAttack()
		}
		return 0, 0
	}
	return r.follow(a, a.attack(), !r.solids.Blocks(a.x, a.y, b.target.x, b.target.y))
}

// chooseAttack returns the attack that a boss does next and at whom, of heroes from the nearest on, or nil if it can do
// none from where it is. It does one that it has just done mostInRow times only if it can do no other.
func (r *rules) chooseAttack(a *Actor, heroes []*Actor) (*Attack, *Actor) {
	var again *Attack
	var at *Actor
	for _, hero := range heroes {
		if r.solids.Blocks(a.x, a.y, hero.x, hero.y) {
			continue
		}
		for i := range a.kind.Boss.Attacks {
			attack := &a.kind.Boss.Attacks[i]
			if !r.canHit(a, hero, attack) {
				continue
			}
			if attack != a.brain.boss.chosen || a.brain.boss.inRow < mostInRow {
				return attack, hero
			}
			if again == nil {
				again, at = attack, hero
			}
		}
	}
	return again, at
}

// choose notes the attack that a boss does next.
func (a *Actor) choose(attack *Attack) {
	b := &a.brain.boss
	if attack != b.chosen {
		b.chosen, b.inRow = attack, 0
	}
	b.inRow++
}

// restore puts a boss at its home, unharmed and as if it had never fought.
func (r *rules) restore(a *Actor) {
	// Its hall is still empty: whatever harms it from outside from now on is undone in the next tick
	emptySince := a.brain.boss.emptySince
	a.live(a.brain.homeX, a.brain.homeY)
	a.dir = math.Pi / 2
	a.brain.boss.emptySince = emptySince
	r.place(a)
}

// keepInHall returns the place nearest to (x, y) where all of a boss is in its hall, and that place itself for any other
// actor.
func (r *rules) keepInHall(a *Actor, x, y float64) (float64, float64) {
	if a.kind.Boss == nil {
		return x, y
	}
	room := r.hall().Grow(-a.kind.RadiusPx)
	return max(room.Left, min(x, room.Right)), max(room.Top, min(y, room.Bottom))
}

// hallAround returns the box that has an area and, if a hero at (x, y) is in the hall of a boss of the room, all of that
// hall too: whoever is there gets the state of the boss wherever it is.
func (r *rules) hallAround(area geo.Box, x, y float64) geo.Box {
	hall := r.hall()
	if !hall.Contains(x, y) || !slices.ContainsFunc(r.actors, func(a *Actor) bool { return a.kind.Boss != nil }) {
		return area
	}
	return geo.Box{
		Left: min(area.Left, hall.Left), Top: min(area.Top, hall.Top),
		Right: max(area.Right, hall.Right), Bottom: max(area.Bottom, hall.Bottom),
	}
}

// leaveItem puts the weapon that a boss leaves on the ground where it is, the first time that it dies in the life of the
// world. It returns whether it did.
func (r *rules) leaveItem(a *Actor) bool {
	if slices.Contains(r.bossesLeft, a.kind.ID) {
		return false
	}
	item := newItem("item-of-"+a.GetID(), savedKind(a.kind.Boss.Leaves), a.x, a.y)
	r.items = append(r.items, item)
	r.room.AddObject(item)
	// Both are in the next document of the zone, or neither
	r.bossesLeft = append(r.bossesLeft, a.kind.ID)
	r.zoneChanged = true
	return true
}

// takeNotOfMap takes the items that the map does not have out of the room, for a reset: what bosses have left, and rewards.
func (r *rules) takeNotOfMap() {
	r.items = slices.DeleteFunc(r.items, func(item *Item) bool {
		if r.isOfMap(item) {
			return false
		}
		r.room.RemoveObject(item.GetID())
		return true
	})
	r.bossesLeft = nil
}

// isOfMap reports whether the map has the item. A room that can be reset has none of another map.
func (r *rules) isOfMap(item *Item) bool {
	return slices.ContainsFunc(r.room.Map().GetMarks(item.weapon.Cell), func(mark game_maps.Mark) bool {
		return markID(r.room.Map(), "item", mark) == item.GetID()
	})
}
