package quest

import (
	"fmt"
	"slices"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Item is a weapon that lies on the ground or that one hero holds. The map brings it, and it stays the
// same for as long as the room lives, so none is ever made or lost.
type Item struct {
	*game_objects.BaseGameObject
	weapon *Weapon
	// homeX and homeY are where the map has it
	homeX, homeY float64
	// x and y are where it lies or, while it is held, where it last lay
	x, y float64
	// holder is the hero that holds it, or nil. It stays the holder while its player is away, when the
	// item is no object of the room (see rules.away)
	holder *Actor
	// changed is whether its state has changed since the last tick
	changed bool
}

func newItem(id string, weapon *Weapon, x, y float64) *Item {
	i := &Item{BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeItem), weapon: weapon, homeX: x, homeY: y}
	i.SetStates(map[string]interface{}{constants.StateID: id, StateKind: weapon.ID})
	i.lie(x, y)
	return i
}

// lie puts the item on the ground.
func (i *Item) lie(x, y float64) {
	i.x, i.y, i.holder = x, y, nil
	i.publish()
}

// giveTo lets a hero hold the item.
func (i *Item) giveTo(hero *Actor) {
	i.holder = hero
	i.publish()
}

// publish writes what clients get of the item. Where its holder is is not in it: that would change with
// every step.
func (i *Item) publish() {
	owner := ""
	if i.holder != nil {
		owner = i.holder.GetID()
	}
	i.SetStates(map[string]interface{}{constants.StateX: i.x, constants.StateY: i.y, StateOwner: owner})
	i.changed = true
}

// GetBoundingShape returns the place of the item, which is that of its holder if it has one, so that who
// sees the hero gets the item too. It is not solid.
func (i *Item) GetBoundingShape() geo.Shape {
	if i.holder != nil {
		return geo.NewCircle(geo.NewPoint(i.holder.x, i.holder.y), 0)
	}
	return geo.NewCircle(geo.NewPoint(i.x, i.y), 0)
}

// itemAction is an action of a hero with items that waits to be applied.
type itemAction struct {
	// name is actionPickup, actionEquip or actionDrop, and target the ID of the item, if it has one
	name, target string
}

// placeItems puts the items of the map in the room.
func (r *rules) placeItems() {
	for _, weapon := range itemWeapons {
		for _, mark := range r.room.Map().GetMarks(weapon.Cell) {
			item := newItem(fmt.Sprintf("item-%d-%d", mark.Column, mark.Row), weapon, mark.Center.X, mark.Center.Y)
			r.items = append(r.items, item)
			r.room.AddObject(item)
		}
	}
}

// applyItemAction does what a hero wants with an item, if anything, unless it cannot.
func (r *rules) applyItemAction(hero *Actor) {
	action := hero.itemAction
	hero.itemAction = nil
	if action == nil {
		return
	}
	switch action.name {
	case actionPickup:
		if item := r.itemInReach(hero); item != nil {
			item.giveTo(hero)
			r.changed = true
		}
	case actionEquip:
		item := r.heldItem(hero, action.target)
		if item != hero.equipped && (item != nil || action.target == "") {
			hero.equipped = item
			r.changed = true
		}
	case actionDrop:
		if item := r.heldItem(hero, action.target); item != nil {
			if hero.equipped == item {
				hero.equipped = nil
			}
			item.lie(hero.x, hero.y)
			r.changed = true
		}
	}
}

// itemInReach returns the nearest item on the ground that a hero can pick up, or nil. Of items at the same
// distance, such as those that a player dropped at one place, it is the one with the smallest ID, as in the
// client, which shows its name (itemInReach in Inventory.js).
func (r *rules) itemInReach(hero *Actor) *Item {
	var nearest *Item
	for _, item := range r.items {
		distance := hero.distanceTo(item.x, item.y)
		if item.holder != nil || distance > PickupPx {
			continue
		}
		if nearest != nil {
			least := hero.distanceTo(nearest.x, nearest.y)
			if distance > least || distance == least && item.GetID() > nearest.GetID() {
				continue
			}
		}
		if !r.solids.Blocks(hero.x, hero.y, item.x, item.y) {
			nearest = item
		}
	}
	return nearest
}

// heldItem returns the item with an ID if a hero holds it, or nil.
func (r *rules) heldItem(hero *Actor, id string) *Item {
	for _, item := range r.items {
		if item.holder == hero && item.GetID() == id {
			return item
		}
	}
	return nil
}

// identity says whose hero one is: that of an account or, if it has none, that of a username. Only one of the two is
// set.
type identity struct {
	Account  string `json:"account,omitempty"`
	Username string `json:"username,omitempty"`
}

func newIdentity(account, username string) identity {
	if account != "" {
		return identity{Account: account}
	}
	return identity{Username: username}
}

func (a *Actor) identity() identity {
	return newIdentity(a.account, a.username)
}

// isKept reports whether a hero has something that outlasts its player's leave, and the room of a world: an item or a
// checkpoint.
func (r *rules) isKept(hero *Actor) bool {
	return hero.checkpoint != nil || slices.ContainsFunc(r.items, func(item *Item) bool { return item.holder == hero })
}

// putAway keeps the items, the equipped one and the checkpoint of a hero whose player is away. Its items are
// not in the room meanwhile, so nobody sees or gets them.
func (r *rules) putAway(hero *Actor) {
	for _, item := range r.items {
		if item.holder == hero {
			r.room.RemoveObject(item.GetID())
			item.changed = false
		}
	}
	if r.isKept(hero) {
		r.away[hero.identity()] = hero
	}
}

// giveBack gives a new hero what was kept for its player. An account without a hero gets the one of its username,
// if that is from a time without login and so has no account. From then on it is the account's.
func (r *rules) giveBack(hero *Actor) {
	before, wasAway := r.away[hero.identity()]
	if !wasAway {
		before, wasAway = r.away[identity{Username: hero.username}]
	}
	if !wasAway {
		return
	}
	delete(r.away, before.identity())
	if before.account != hero.account || before.username != hero.username {
		r.changed = true
	}
	for _, item := range r.items {
		if item.holder == before {
			item.giveTo(hero)
			r.room.AddObject(item)
		}
	}
	hero.equipped, hero.checkpoint = before.equipped, before.checkpoint
}

// dropAll puts everything that a hero holds on the ground where it is.
func (r *rules) dropAll(hero *Actor) {
	hero.equipped = nil
	r.changed = true
	for _, item := range r.items {
		if item.holder == hero {
			item.lie(hero.x, hero.y)
		}
	}
}
