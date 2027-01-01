package quest

import (
	"slices"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Gate is a wall across a way until a hero comes to its lever or, if it has a boss in place of that, until that boss falls.
// From then on it is open for good: only a reset closes it. It has no bounding shape, so every player gets it, wherever its hero is: what is closed is a wall for the client
// too.
type Gate struct {
	*game_objects.BaseGameObject
	// shape is what it closes, and is one of the solids while it is closed
	shape *geo.Polygon
	// lever is where a hero opens it, or nil for a gate with a boss, the ID of a kind
	lever  *game_maps.Coords
	boss   string
	isOpen bool
	// changed is whether its state has changed since the last tick
	changed bool
}

func newGate(id string, at game_maps.Gate) *Gate {
	g := &Gate{
		BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeGate),
		shape:          geo.NewPolygon(at.Corners), lever: at.Lever, boss: at.Boss,
	}
	middle := g.shape.GetCenter()
	g.SetStates(map[string]interface{}{
		constants.StateID: id, constants.StateX: middle.X, constants.StateY: middle.Y, constants.StatePoints: at.Corners,
		StateOpen: false,
	})
	if at.Lever != nil {
		g.SetState(StateLever, geo.NewPoint(at.Lever.X, at.Lever.Y))
	}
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

// setGates opens the gates with a lever that isOpen names and those whose boss has fallen in this zone, and closes the
// others.
func (r *rules) setGates(isOpen func(gate *Gate) bool) {
	for _, gate := range r.gates {
		// Those that stay closed too, so that the solids are in the same order whatever was open before
		r.solids.Remove(gate.shape)
	}
	for _, gate := range r.gates {
		opens := slices.Contains(r.bossesLeft, gate.boss)
		if gate.lever != nil {
			opens = isOpen(gate)
		}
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

// openBossGates opens the gates whose boss has fallen in this zone. All others stay as they are.
func (r *rules) openBossGates() {
	if slices.ContainsFunc(r.gates, func(gate *Gate) bool { return !gate.isOpen && slices.Contains(r.bossesLeft, gate.boss) }) {
		r.setGates(func(gate *Gate) bool { return gate.isOpen })
	}
}

// pullLevers opens each gate to whose lever a living hero has come. One that a wall or a closed gate separates from
// the lever, such as a hero on the other side of the gate, does not get to it.
func (r *rules) pullLevers() {
	for _, gate := range r.gates {
		if gate.isOpen || gate.lever == nil || !slices.ContainsFunc(r.actors, func(a *Actor) bool { return a.brain == nil && !a.dead && r.reachesLever(a, gate) }) {
			continue
		}
		r.setGates(func(other *Gate) bool { return other.isOpen || other == gate })
		r.zoneChanged = true
	}
}

func (r *rules) reachesLever(hero *Actor, gate *Gate) bool {
	return hero.distanceTo(gate.lever.X, gate.lever.Y) <= LeverTouchPx && !r.solids.Blocks(hero.x, hero.y, gate.lever.X, gate.lever.Y)
}
