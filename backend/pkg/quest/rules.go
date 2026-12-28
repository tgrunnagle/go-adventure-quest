package quest

import (
	"fmt"
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/grid"
	"go-ws-server/pkg/engine/movement"
)

// RoomState is the state of the rules that every update carries.
type RoomState struct {
	// TotalKills is how many enemies have died since the last reset
	TotalKills int `json:"totalKills"`
}

// rules are the rules of one room (see engine.Ruleset).
type rules struct {
	room   engine.Room
	solids *movement.Solids
	// actors are the heroes and enemies in the order they were added, and places finds them by where
	// they are
	actors      []*Actor
	places      *grid.Grid[*Actor]
	checkpoints []*Checkpoint
	lastTick    time.Time
	enemyDeaths int
}

func newRules(room engine.Room) *rules {
	r := &rules{room: room, places: grid.New[*Actor](gridCellPx), lastTick: room.Clock().Now()}

	var shapes []*geo.Polygon
	for _, block := range room.Map().GetOrderedObjects() {
		if shape, ok := block.GetBoundingShape().(*geo.Polygon); ok {
			shapes = append(shapes, shape)
		}
	}
	r.solids = movement.NewSolids(shapes)

	for _, mark := range room.Map().GetMarks(cellCheckpoint) {
		checkpoint := newCheckpoint(fmt.Sprintf("checkpoint-%d-%d", mark.Column, mark.Row), mark.Center.X, mark.Center.Y)
		r.checkpoints = append(r.checkpoints, checkpoint)
		room.AddObject(checkpoint)
	}
	for _, mark := range room.Map().GetMarks(cellEnemy) {
		enemy := newActor(fmt.Sprintf("enemy-%d-%d", mark.Column, mark.Row), "Skeleton", Skeleton, room.Clock())
		enemy.brain = &brain{homeX: mark.Center.X, homeY: mark.Center.Y}
		enemy.dir = math.Pi / 2
		enemy.live(mark.Center.X, mark.Center.Y)
		r.place(enemy)
		enemy.publish()
		r.actors = append(r.actors, enemy)
		room.AddObject(enemy)
	}
	return r
}

// NewPlayer returns the hero of a join, at the start of the map. One that spectated before is dead and
// comes to life after the usual time, so that nobody gets out of a fight by switching twice.
func (r *rules) NewPlayer(join engine.Join) game_objects.GameObject {
	hero := newActor(join.PlayerID, join.Name, Hero, r.room.Clock())
	hero.dir, hero.aim = math.Pi/2, math.Pi/2
	hero.live(r.spawnPlace(hero))
	if join.FromSpectator {
		hero.die()
	}
	r.place(hero)
	hero.publish()
	r.actors = append(r.actors, hero)
	return hero
}

// PlayerLeft forgets the hero of a player that left or spectates now.
func (r *rules) PlayerLeft(playerID string, _ bool) {
	if i := slices.IndexFunc(r.actors, func(a *Actor) bool { return a.GetID() == playerID }); i >= 0 {
		r.places.Remove(r.actors[i])
		r.actors = slices.Delete(r.actors, i, i+1)
	}
}

// Controls reports whether object is a hero. The enemies follow their script.
func (r *rules) Controls(object game_objects.GameObject) bool {
	actor, ok := object.(*Actor)
	return ok && actor.brain == nil
}

// AfterTick moves the world on: the dead whose time has come return, everyone moves, and then the
// blows fall that are due. All of them fall at once, so two actors can kill each other.
func (r *rules) AfterTick([]game_objects.GameObject) engine.TickResult {
	now := r.room.Clock().Now()
	step := now.Sub(r.lastTick).Seconds()
	r.lastTick = now

	var striking []*Actor
	for _, a := range r.actors {
		if a.dead {
			r.returnToLife(a, now)
			continue
		}
		steerX, steerY := 0.0, 0.0
		if a.brain != nil {
			steerX, steerY = r.think(a)
		} else {
			steerX, steerY = a.steer()
		}
		if a.advanceSwing() {
			striking = append(striking, a)
		}
		r.move(a, steerX, steerY, step)
		if a.brain == nil {
			r.touchCheckpoint(a)
		}
	}

	var result engine.TickResult
	for _, a := range striking {
		result.Events = append(result.Events, r.strike(a)...)
	}
	result.Events = append(result.Events, r.bury()...)
	for _, a := range r.actors {
		if a.publish() {
			result.Updated = append(result.Updated, a)
		}
	}
	return result
}

// move walks an actor for step seconds in a direction. It stands still while it attacks.
func (r *rules) move(a *Actor, steerX, steerY, step float64) {
	if a.swing != "" {
		steerX, steerY = 0, 0
	}
	a.dx, a.dy = steerX*a.kind.SpeedPxPerSec, steerY*a.kind.SpeedPxPerSec
	moveX, moveY := a.dx*step, a.dy*step
	if a.brain != nil {
		apartX, apartY := r.apart(a)
		moveX, moveY = moveX+apartX, moveY+apartY
	}
	if moveX == 0 && moveY == 0 {
		return
	}
	x, y := r.solids.Slide(a.x, a.y, a.kind.RadiusPx, moveX, moveY)
	// Clients go on moving the actor by its velocity: into a wall it has none
	if step > 0 && a.dx != 0 && math.Abs(x-a.x) < 1e-6 {
		a.dx = 0
	}
	if step > 0 && a.dy != 0 && math.Abs(y-a.y) < 1e-6 {
		a.dy = 0
	}
	a.x, a.y = x, y
	r.place(a)
}

// apart returns how far an enemy moves away from the other enemies that it stands in, so that a group
// that chases one hero does not become a single spot. Heroes walk through everybody.
func (r *rules) apart(a *Actor) (float64, float64) {
	var x, y float64
	for _, other := range r.actorsNear(a.x, a.y, a.kind.RadiusPx) {
		if other == a || other.dead || other.brain == nil {
			continue
		}
		offX, offY := a.x-other.x, a.y-other.y
		overlap := a.kind.RadiusPx + other.kind.RadiusPx - math.Hypot(offX, offY)
		if overlap <= 0 {
			continue
		}
		wayX, wayY := unit(offX, offY)
		if wayX == 0 && wayY == 0 {
			// In the same place: the IDs say who goes which way
			wayX = 1
			if a.GetID() < other.GetID() {
				wayX = -1
			}
		}
		x += wayX * overlap / 2
		y += wayY * overlap / 2
	}
	return x, y
}

// strike lets the blow of an actor fall on everyone it reaches.
func (r *rules) strike(a *Actor) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, other := range r.actorsNear(a.x, a.y, a.kind.RadiusPx+a.kind.Attack.ReachPx) {
		if other.dead || !a.canHarm(other) || !a.strikesAt(other) || r.solids.Blocks(a.x, a.y, other.x, other.y) {
			continue
		}
		damage := min(a.kind.Attack.Damage, other.health)
		if damage == 0 {
			continue // Killed by a blow of the same tick
		}
		other.health -= damage
		a.stats.damage += damage
		if !slices.Contains(other.harmedBy, a.GetID()) {
			other.harmedBy = append(other.harmedBy, a.GetID())
		}
		if other.brain != nil && other.brain.target == nil {
			// Struck from behind, it turns on who did it
			other.brain.target, other.brain.seenX, other.brain.seenY = a, a.x, a.y
		}
		events = append(events, r.event(EventActorHit, map[string]interface{}{
			"objectID": other.GetID(), "attackerID": a.GetID(), "damage": damage, "x": other.x, "y": other.y,
		}))
	}
	return events
}

// bury ends the life of those without health and counts it: everyone who harmed an enemy has killed
// it.
func (r *rules) bury() []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, a := range r.actors {
		if a.dead || a.health > 0 {
			continue
		}
		a.die()
		if a.brain != nil {
			a.brain.target = nil
			r.enemyDeaths++
			for _, killer := range r.actors {
				if slices.Contains(a.harmedBy, killer.GetID()) {
					killer.stats.kills++
				}
			}
		} else {
			a.stats.deaths++
			r.room.ReportDeath(a.GetID(), "")
		}
		events = append(events, r.event(EventActorDied, map[string]interface{}{
			"objectID": a.GetID(), "killerIDs": slices.Clone(a.harmedBy), "x": a.x, "y": a.y,
		}))
	}
	return events
}

// returnToLife brings back an actor that has been dead for its time: a hero at its checkpoint, an
// enemy at its home.
func (r *rules) returnToLife(a *Actor, now time.Time) {
	options := r.room.Options()
	if options.NoRespawn || (now.Sub(a.diedAt) < a.kind.Respawn && !options.InstantRespawn) {
		return
	}
	if a.brain != nil {
		a.live(a.brain.homeX, a.brain.homeY)
	} else {
		a.live(r.spawnPlace(a))
	}
	r.place(a)
}

func (r *rules) touchCheckpoint(hero *Actor) {
	for _, checkpoint := range r.checkpoints {
		if hero.distanceTo(checkpoint.x, checkpoint.y) <= CheckpointTouchPx {
			hero.checkpoint = checkpoint
		}
	}
}

// spawnPlace returns where a hero comes to life: at its checkpoint or, before it has one, at the start
// of the map, on the first free place in rings around it.
func (r *rules) spawnPlace(hero *Actor) (float64, float64) {
	start := r.room.Map().GetRespawnLocations()[0]
	x, y := start.X, start.Y
	if hero.checkpoint != nil {
		x, y = hero.checkpoint.x, hero.checkpoint.y
	}
	const rings, places = 3, 8
	for i := range rings * places {
		distance := SpawnSpacingPx * float64(1+i/places)
		angle := 2 * math.Pi * float64(i%places) / places
		placeX, placeY := x+distance*math.Cos(angle), y+distance*math.Sin(angle)
		if r.isFree(hero, placeX, placeY) && !r.solids.Blocks(x, y, placeX, placeY) {
			return placeX, placeY
		}
	}
	return x, y
}

// isFree reports whether a hero can come to life at a place without standing in a wall or in somebody.
func (r *rules) isFree(hero *Actor, x, y float64) bool {
	if r.solids.Overlaps(x, y, hero.kind.RadiusPx) {
		return false
	}
	return !slices.ContainsFunc(r.actorsNear(x, y, hero.kind.RadiusPx), func(other *Actor) bool {
		return other != hero && !other.dead && other.distanceTo(x, y) < hero.kind.RadiusPx+other.kind.RadiusPx
	})
}

// place tells the grid where an actor is now.
func (r *rules) place(a *Actor) {
	r.places.Set(a, geo.BoxAround(a.x, a.y, a.kind.RadiusPx))
}

// actorsNear returns the actors, dead ones too, that may be within reach of a place, in the order they
// first came.
func (r *rules) actorsNear(x, y, reach float64) []*Actor {
	return r.places.Near(geo.BoxAround(x, y, reach))
}

// isActor reports whether an actor is still in the room.
func (r *rules) isActor(a *Actor) bool {
	return slices.Contains(r.actors, a)
}

// AfterEvent does nothing: the rules count where things happen.
func (r *rules) AfterEvent(*game_objects.GameEvent) {}

// Reset puts the enemies back to their homes and the heroes, in the order they joined, to the start of
// the map, all alive, and sets all counts to 0.
func (r *rules) Reset() {
	r.enemyDeaths = 0
	r.lastTick = r.room.Clock().Now()
	// Nobody is in the way of those placed before them
	for _, a := range r.actors {
		a.dead = true
		a.dir, a.aim = math.Pi/2, math.Pi/2
		a.stats = actorStats{}
		a.checkpoint = nil
	}
	for _, a := range r.actors {
		if a.brain != nil {
			a.brain.target = nil
			a.live(a.brain.homeX, a.brain.homeY)
		} else {
			a.held = nil
			a.live(r.spawnPlace(a))
		}
		r.place(a)
		a.publish()
	}
}

// IsPublicEvent reports whether clients get events of a type.
func (r *rules) IsPublicEvent(eventType game_objects.EventType) bool {
	return eventType == EventActorHit || eventType == EventActorDied
}

// RoomState returns the RoomState.
func (r *rules) RoomState() any {
	return RoomState{TotalKills: r.enemyDeaths}
}

// Stats returns the statistics of each hero.
func (r *rules) Stats() map[string]engine.Stats {
	all := make(map[string]engine.Stats)
	for _, a := range r.actors {
		if a.brain == nil {
			all[a.GetID()] = engine.Stats{
				"kills": float64(a.stats.kills), "deaths": float64(a.stats.deaths), "damage": float64(a.stats.damage),
			}
		}
	}
	return all
}

// ViewArea returns what the screen of a player shows, with a margin: the client keeps its hero in the
// middle of the screen, except near an edge of the map (see frontend/public/Camera.js).
func (r *rules) ViewArea(playerID string) *geo.Box {
	i := slices.IndexFunc(r.actors, func(a *Actor) bool { return a.GetID() == playerID })
	if i < 0 {
		return nil
	}
	mapX, mapY := r.room.Map().GetSize()
	screenX, screenY := r.room.Map().GetCanvasSize()
	left := screenStart(r.actors[i].x, screenX, mapX)
	top := screenStart(r.actors[i].y, screenY, mapY)
	area := geo.Box{Left: left, Top: top, Right: left + float64(screenX), Bottom: top + float64(screenY)}.Grow(viewMarginPx)
	return &area
}

// screenStart returns the first coordinate of a screen of a size with center in its middle, moved to
// stay on the map.
func screenStart(center float64, screenSize, mapSize int) float64 {
	return max(0, min(center-float64(screenSize)/2, float64(mapSize-screenSize)))
}

// EpisodeOver reports whether as many enemies have died as the room's MaxKills.
func (r *rules) EpisodeOver() bool {
	maxKills := r.room.Options().MaxKills
	return maxKills > 0 && r.enemyDeaths >= maxKills
}
