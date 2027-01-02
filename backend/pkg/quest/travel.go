package quest

import (
	"slices"
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// travels is how far a hero is with its travels between the fires that it has touched.
type travels struct {
	// to is the ID of the fire to which its player wants it to travel in the next tick, or ""
	to string
	// isLeaving is whether it is to go to its checkpoint in another zone as soon as the room lets it
	isLeaving bool
	// againFrom is from when on it can travel again
	againFrom time.Time
	// isHunted is whether an enemy has it as its target
	isHunted bool
}

// noteTravel notes to which fire a hero wants to travel. A later request before the next tick takes its place.
func (a *Actor) noteTravel(event *game_objects.GameEvent) {
	a.travels.to, _ = event.Data[dataTarget].(string)
}

// beginTravel lets a hero travel to the fire that its player asked for, if it can now. Else the request is dropped. In this
// zone the hero is there at once, and to another one it departs (see departures).
func (r *rules) beginTravel(hero *Actor) {
	wanted := hero.travels.to
	hero.travels.to = ""
	i := slices.IndexFunc(hero.fires, func(touched fire) bool { return touched.id == wanted })
	if i < 0 || !r.canTravel(hero, wanted) {
		return
	}
	to := hero.fires[i]
	hero.checkpoint, hero.hasChanged = r.checkpointOf(to), true
	hero.travels.againFrom = r.room.Clock().Now().Add(TravelEvery)
	if to.zone != r.room.Map().GetType() {
		hero.travels.isLeaving = true
		return
	}
	hero.stop()
	hero.endTalk()
	hero.itemAction = nil
	hero.x, hero.y = r.spawnPlace(hero)
	hero.dx, hero.dy = 0, 0
	// The way there counts as none, or it would go through the passages in between
	hero.fromX, hero.fromY = hero.x, hero.y
	r.place(hero)
}

// canTravel reports whether a hero can begin to travel to a fire that it has touched: beside another one, while it does
// nothing else and no enemy is after it, and not right after the last time.
func (r *rules) canTravel(hero *Actor, to string) bool {
	if hero.dead || hero.doing != "" || r.room.Clock().Now().Before(hero.travels.againFrom) || r.isHunted(hero) {
		return false
	}
	isBeside := false
	for _, checkpoint := range r.checkpoints {
		if hero.distanceTo(checkpoint.x, checkpoint.y) <= CheckpointTouchPx {
			if checkpoint.GetID() == to {
				return false
			}
			isBeside = true
		}
	}
	return isBeside
}

// isHunted reports whether an enemy has a living hero as its target.
func (r *rules) isHunted(hero *Actor) bool {
	return !hero.dead && slices.ContainsFunc(r.actors, func(a *Actor) bool {
		return a.brain != nil && !a.dead && a.brain.target == hero
	})
}
