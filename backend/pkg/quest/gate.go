package quest

import (
	"slices"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Gate is a wall across a way until a hero comes to its lever. From then on it is open for good: only a reset closes
// it. It has no bounding shape, so every player gets it, wherever its hero is: what is closed is a wall for the client
// too.
type Gate struct {
	*game_objects.BaseGameObject
	// shape is what it closes, and is one of the solids while it is closed
	shape          *geo.Polygon
	leverX, leverY float64
	isOpen         bool
	// changed is whether its state has changed since the last tick
	changed bool
}

func newGate(id string, at game_maps.Gate) *Gate {
	g := &Gate{
		BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeGate),
		shape:          geo.NewPolygon(at.Corners), leverX: at.Lever.X, leverY: at.Lever.Y,
	}
	middle := g.shape.GetCenter()
	g.SetStates(map[string]interface{}{
		constants.StateID: id, constants.StateX: middle.X, constants.StateY: middle.Y, constants.StatePoints: at.Corners,
		StateLever: geo.NewPoint(at.Lever.X, at.Lever.Y), StateOpen: false,
	})
	return g
}

// placeGates puts the gates of the map in the room, all closed.
func (r *rules) placeGates() {
	for _, at := range r.room.Map().GetGates() {
		gate := newGate("gate-"+r.room.Map().GetIDPrefix()+at.ID, at)
		r.gates = append(r.gates, gate)
		r.solids.Add(gate.shape)
		r.room.AddObject(gate)
	}
}

// setGates opens the gates that isOpen names, and closes the others.
func (r *rules) setGates(isOpen func(gate *Gate) bool) {
	for _, gate := range r.gates {
		// Those that stay closed too, so that the solids are in the same order whatever was open before
		r.solids.Remove(gate.shape)
	}
	for _, gate := range r.gates {
		opens := isOpen(gate)
		if !opens {
			r.solids.Add(gate.shape)
		}
		if opens != gate.isOpen {
			gate.isOpen, gate.changed = opens, true
			gate.SetStates(map[string]interface{}{StateOpen: opens})
		}
	}
	if r.paths != nil {
		r.updatePaths()
	}
}

// pullLevers opens each gate to whose lever a living hero has come. One that a wall or a closed gate separates from
// the lever, such as a hero on the other side of the gate, does not get to it.
func (r *rules) pullLevers() {
	for _, gate := range r.gates {
		if gate.isOpen || !slices.ContainsFunc(r.actors, func(a *Actor) bool { return a.brain == nil && !a.dead && r.reachesLever(a, gate) }) {
			continue
		}
		r.setGates(func(other *Gate) bool { return other.isOpen || other == gate })
		r.zoneChanged = true
	}
}

func (r *rules) reachesLever(hero *Actor, gate *Gate) bool {
	return hero.distanceTo(gate.leverX, gate.leverY) <= LeverTouchPx && !r.solids.Blocks(hero.x, hero.y, gate.leverX, gate.leverY)
}
