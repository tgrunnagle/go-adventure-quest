package quest

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"go-ws-server/pkg/engine"
)

// savedVersion is the version of the format of savedState. A change that older code would read wrongly needs
// a new one, and Load has to go on reading the older ones.
const savedVersion = 1

// savedState is what outlasts a room: its items, and the checkpoints and weapons of its heroes, also of those
// whose players are away.
type savedState struct {
	Version int         `json:"version"`
	Items   []savedItem `json:"items"`
	// Heroes are those that have a checkpoint or an equipped item, by username
	Heroes map[string]savedHero `json:"heroes"`
}

type savedItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// X and Y are where it lies or, while it is held, where it last lay
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Holder is the username of the hero that holds it, or nil on the ground. A username can be empty
	Holder *string `json:"holder,omitempty"`
}

type savedHero struct {
	// Checkpoint and Equipped are the IDs of a checkpoint and of an item, or empty
	Checkpoint string `json:"checkpoint,omitempty"`
	Equipped   string `json:"equipped,omitempty"`
}

var _ engine.SavedRuleset = (*rules)(nil)

// Changed reports whether what Save returns has changed. A leave changes nothing, and a join only
// whose a hero is, or its name.
func (r *rules) Changed() bool {
	return r.changed
}

// Save returns the items of the room and what its heroes have.
func (r *rules) Save() (json.RawMessage, error) {
	state := savedState{Version: savedVersion, Items: make([]savedItem, 0, len(r.items)), Heroes: make(map[string]savedHero)}
	for _, item := range r.items {
		saved := savedItem{ID: item.GetID(), Kind: item.weapon.ID, X: item.x, Y: item.y}
		if item.holder != nil {
			saved.Holder = &item.holder.username
		}
		state.Items = append(state.Items, saved)
	}
	add := func(hero *Actor) {
		var saved savedHero
		if hero.checkpoint != nil {
			saved.Checkpoint = hero.checkpoint.GetID()
		}
		if hero.equipped != nil {
			saved.Equipped = hero.equipped.GetID()
		}
		if saved != (savedHero{}) {
			state.Heroes[hero.username] = saved
		}
	}
	for _, a := range r.actors {
		if a.brain == nil {
			add(a)
		}
	}
	for _, hero := range r.away {
		add(hero)
	}
	document, err := json.Marshal(state)
	if err == nil {
		r.changed = false
	}
	return document, err
}

// Load replaces the items of the map by the saved ones, and keeps what heroes had for whoever plays under
// their usernames.
func (r *rules) Load(document json.RawMessage) error {
	state, err := decodeState(document)
	if err != nil {
		return err
	}
	for _, item := range r.items {
		r.room.RemoveObject(item.GetID())
	}
	r.items = nil
	if err := r.loadItems(state.Items); err != nil {
		return err
	}
	if err := r.loadHeroes(state.Heroes); err != nil {
		return err
	}
	r.changed = false
	return nil
}

// decodeState reads a saved state, if it is of a version that this server knows.
func decodeState(document json.RawMessage) (*savedState, error) {
	// The version comes first: another one may not even have the same fields
	var format struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(document, &format); err != nil {
		return nil, errors.New("its items cannot be read")
	}
	if format.Version != savedVersion {
		return nil, fmt.Errorf("its items are saved in the unknown format %d", format.Version)
	}
	var state savedState
	if err := json.Unmarshal(document, &state); err != nil {
		return nil, errors.New("its items cannot be read")
	}
	return &state, nil
}

// awayHero returns the hero that waits for whoever plays under a username, and makes it if there is none.
func (r *rules) awayHero(username string) *Actor {
	whose := identity{Username: username}
	if r.away[whose] == nil {
		hero := newActor("", "", Hero, r.room.Clock())
		hero.username = username
		r.away[whose] = hero
	}
	return r.away[whose]
}

// loadItems adds the saved items, on the ground or with their holders.
func (r *rules) loadItems(items []savedItem) error {
	for _, saved := range items {
		i := slices.IndexFunc(itemWeapons, func(weapon *Weapon) bool { return weapon.ID == saved.Kind })
		if i < 0 {
			return fmt.Errorf("this server does not know its item %q", saved.Kind)
		}
		if !isPlace(saved.X) || !isPlace(saved.Y) {
			return fmt.Errorf("its item %s has no place", saved.ID)
		}
		if slices.ContainsFunc(r.items, func(item *Item) bool { return item.GetID() == saved.ID }) {
			return fmt.Errorf("it has its item %s twice", saved.ID)
		}
		item := newItem(saved.ID, itemWeapons[i], saved.X, saved.Y)
		r.items = append(r.items, item)
		if saved.Holder == nil {
			r.room.AddObject(item)
			continue
		}
		// Nobody sees it until its hero is there (see putAway)
		item.giveTo(r.awayHero(*saved.Holder))
		item.changed = false
	}
	return nil
}

// loadHeroes gives the heroes their checkpoints, and what they had in hand. The items must be loaded.
func (r *rules) loadHeroes(heroes map[string]savedHero) error {
	for username, saved := range heroes {
		hero := r.awayHero(username)
		if saved.Checkpoint != "" {
			i := slices.IndexFunc(r.checkpoints, func(c *Checkpoint) bool { return c.GetID() == saved.Checkpoint })
			if i < 0 {
				return fmt.Errorf("its map no longer has %s", saved.Checkpoint)
			}
			hero.checkpoint = r.checkpoints[i]
		}
		if saved.Equipped != "" {
			if hero.equipped = r.heldItem(hero, saved.Equipped); hero.equipped == nil {
				return fmt.Errorf("the hero that has %s in hand does not hold it", saved.Equipped)
			}
		}
	}
	return nil
}
