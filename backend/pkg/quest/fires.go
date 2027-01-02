package quest

import (
	"slices"
	"strings"

	"go-ws-server/pkg/engine/game_maps"
)

// fire is a checkpoint of any zone of the world.
type fire struct {
	zone game_maps.MapType
	id   string
}

// fireOf returns the fire that a checkpoint is.
func fireOf(c *Checkpoint) fire {
	return fire{zone: c.zone, id: c.GetID()}
}

// isBeside reports whether a hero is near enough to a checkpoint to touch it and to travel from it. The first ring
// of places where heroes come to life there is as far away (SpawnSpacingPx), so this leaves room for how they are rounded.
func (a *Actor) isBeside(c *Checkpoint) bool {
	const roundingPx = 1e-6
	return a.distanceTo(c.x, c.y) <= CheckpointTouchPx+roundingPx
}

// touchFire notes that a hero has touched a fire, which it then keeps.
func (a *Actor) touchFire(touched fire) {
	if !slices.Contains(a.fires, touched) {
		a.fires = append(a.fires, touched)
		a.hasChanged = true
	}
}

// firesText returns the fires that a hero has touched as clients get them: their IDs, such as
// "checkpoint-8-8,checkpoint-moor-105-60". It is a text since states are compared.
func (a *Actor) firesText() string {
	ids := make([]string, 0, len(a.fires))
	for _, touched := range a.fires {
		ids = append(ids, touched.id)
	}
	return strings.Join(ids, ",")
}

// checkpointOf returns the checkpoint that a fire is. Of one in another zone the rules know no more than its ID.
func (r *rules) checkpointOf(touched fire) *Checkpoint {
	if i := slices.IndexFunc(r.checkpoints, func(c *Checkpoint) bool { return fireOf(c) == touched }); i >= 0 {
		return r.checkpoints[i]
	}
	return newCheckpoint(touched.zone, touched.id, 0, 0)
}

// isFire reports whether a zone of the world has a fire. The maps never change, so they are read once.
func (r *rules) isFire(saved fire) bool {
	if r.worldFires == nil {
		r.worldFires = make(map[fire]bool)
		for _, zone := range r.room.ZoneMaps() {
			for _, mark := range zone.GetMarks(cellCheckpoint) {
				r.worldFires[fire{zone.GetType(), markID(zone, "checkpoint", mark)}] = true
			}
		}
	}
	return r.worldFires[saved]
}

// savedFires returns the fires that a saved hero has touched. One that no zone has any more is left out.
func (r *rules) savedFires(saved *savedHero) []fire {
	var fires []fire
	for _, touched := range saved.Fires {
		if known := (fire{game_maps.MapType(touched.Zone), touched.ID}); r.isFire(known) && !slices.Contains(fires, known) {
			fires = append(fires, known)
		}
	}
	return fires
}
