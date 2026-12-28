package server

import (
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/types"
)

// addViews gives an update its Views: what of it goes to each player that gets updates of a part of
// the map only. Such a player's client knows the objects in its area. One that comes into the area is
// sent whole, whether it changed or not, and one that leaves it is sent as removed. The caller must
// hold simLock since before it read the update's states.
func (r *GameRoom) addViews(update *types.GameUpdate) {
	var objects []game_objects.GameObject
	for _, playerID := range r.playingIDs() {
		area := r.rules.ViewArea(playerID)
		if area == nil {
			continue
		}
		if update.Views == nil {
			update.Views = make(map[string]*types.GameUpdate)
			objects = r.ObjectManager.GetDynamicObjects()
		}
		update.Views[playerID] = r.viewOf(update, objects, playerID, *area)
	}
}

// viewOf returns an update as it goes to the client of a player that gets updates of area, or nil if
// nothing in it is for the player. objects are those of the room besides the map's.
func (r *GameRoom) viewOf(update *types.GameUpdate, objects []game_objects.GameObject, playerID string, area geo.Box) *types.GameUpdate {
	known := r.seen[playerID]
	seen := make(map[string]bool)
	outside := make(map[string]bool)
	states := make(map[string]map[string]interface{})
	for _, object := range objects {
		id := object.GetID()
		if !isInArea(object, area) {
			outside[id] = true
			if known[id] && !update.FullUpdate {
				states[id] = nil
			}
			continue
		}
		seen[id] = true
		if state, changed := update.ObjectStates[id]; changed {
			states[id] = state
		} else if !known[id] {
			states[id] = object.GetState()
		}
	}
	// What the room no longer has, for a client that knows it, and the objects of the map
	for id, state := range update.ObjectStates {
		if !seen[id] && !outside[id] && (state != nil || known[id]) {
			states[id] = state
		}
	}
	r.seen[playerID] = seen

	var events []types.GameUpdateEvent
	for _, event := range update.Events {
		if isEventFor(event, area, known, seen) {
			events = append(events, event)
		}
	}
	if !update.FullUpdate && len(states) == 0 && len(events) == 0 {
		return nil
	}

	view := *update
	view.Views = nil
	view.ObjectStates = states
	view.Events = events
	return &view
}

// isInArea reports whether an object is in area. One without a shape has no place, and is everywhere.
func isInArea(object game_objects.GameObject, area geo.Box) bool {
	shape := object.GetBoundingShape()
	if shape == nil {
		return true
	}
	center := shape.GetCenter()
	return area.Contains(center.X, center.Y)
}

// isEventFor reports whether an event goes to a client that gets updates of area: a created or
// destroyed object that it knew or knows now, and any other event that happened in the area or that
// names no place.
func isEventFor(event types.GameUpdateEvent, area geo.Box, known, seen map[string]bool) bool {
	if event.Type == game_objects.EventObjectCreated || event.Type == game_objects.EventObjectDestroyed {
		id, _ := event.Data["objectID"].(string)
		return known[id] || seen[id]
	}
	x, hasX := event.Data["x"].(float64)
	y, hasY := event.Data["y"].(float64)
	return !hasX || !hasY || area.Contains(x, y)
}

// playingIDs returns the IDs of the players that do not spectate, in no order.
func (r *GameRoom) playingIDs() []string {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()

	ids := make([]string, 0, len(r.Players))
	for id, player := range r.Players {
		if !player.IsSpectator {
			ids = append(ids, id)
		}
	}
	return ids
}
