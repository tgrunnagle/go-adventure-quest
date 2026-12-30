package quest

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"go-ws-server/pkg/engine"
)

// savedVersion is the version of the format of savedState. A change that older code would read wrongly needs
// a new one, and Load has to go on reading the older ones (see decodeState).
const savedVersion = 2

// savedState is what outlasts a room: its items, and the checkpoints and weapons of its heroes, also of those
// whose players are away.
type savedState struct {
	Version int         `json:"version"`
	Items   []savedItem `json:"items"`
	// Heroes are those that have a checkpoint or an item, sorted
	Heroes []savedHero `json:"heroes"`
}

type savedItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// X and Y are where it lies or, while it is held, where it last lay
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Holder is whose hero holds it, or nil on the ground. A username can be empty
	Holder *identity `json:"holder,omitempty"`
}

type savedHero struct {
	// Account is empty for a hero that no account has got yet. Username is the one that the player had last
	Account  string `json:"account,omitempty"`
	Username string `json:"username,omitempty"`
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

// HasAccounts reports whether an account has one of the heroes that Save returns.
func (r *rules) HasAccounts() bool {
	return slices.ContainsFunc(r.savedHeroes(), func(hero savedHero) bool { return hero.Account != "" })
}

// Save returns the items of the room and what its heroes have.
func (r *rules) Save() (json.RawMessage, error) {
	state := savedState{Version: savedVersion, Items: make([]savedItem, 0, len(r.items)), Heroes: r.savedHeroes()}
	for _, item := range r.items {
		saved := savedItem{ID: item.GetID(), Kind: item.weapon.ID, X: item.x, Y: item.y}
		if item.holder != nil {
			holder := item.holder.identity()
			saved.Holder = &holder
		}
		state.Items = append(state.Items, saved)
	}
	document, err := json.Marshal(state)
	if err == nil {
		r.changed = false
	}
	return document, err
}

// savedHeroes returns the heroes that have something, also those whose players are away.
func (r *rules) savedHeroes() []savedHero {
	heroes := make([]savedHero, 0, len(r.away))
	add := func(hero *Actor) {
		saved := savedHero{Account: hero.account, Username: hero.username}
		if hero.checkpoint != nil {
			saved.Checkpoint = hero.checkpoint.GetID()
		}
		if hero.equipped != nil {
			saved.Equipped = hero.equipped.GetID()
		}
		if hero.checkpoint != nil || slices.ContainsFunc(r.items, func(item *Item) bool { return item.holder == hero }) {
			heroes = append(heroes, saved)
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
	slices.SortFunc(heroes, func(a, b savedHero) int {
		return cmp.Or(cmp.Compare(a.Account, b.Account), cmp.Compare(a.Username, b.Username))
	})
	return heroes
}

// Load replaces the items of the map by the saved ones, and keeps what heroes had for their players.
func (r *rules) Load(document json.RawMessage) error {
	state, err := decodeState(document)
	if err != nil {
		return err
	}
	for _, item := range r.items {
		r.room.RemoveObject(item.GetID())
	}
	r.items = nil
	if err := r.loadHeroes(state.Heroes); err != nil {
		return err
	}
	if err := r.loadItems(state.Items); err != nil {
		return err
	}
	if err := r.equipHeroes(state.Heroes); err != nil {
		return err
	}
	r.changed = false
	return nil
}

// firstState is the format of version 1, from before heroes belonged to accounts. A hero is its username, and Heroes
// has only those with a checkpoint or an equipped item.
type firstState struct {
	Items []struct {
		savedItem
		Holder *string `json:"holder"`
	} `json:"items"`
	Heroes map[string]savedHero `json:"heroes"`
}

// upgrade returns the state in the format of today. No account has got its heroes yet.
func (first *firstState) upgrade() *savedState {
	state := &savedState{Version: savedVersion}
	heroes := make(map[string]savedHero)
	for username, hero := range first.Heroes {
		heroes[username] = savedHero{Username: username, Checkpoint: hero.Checkpoint, Equipped: hero.Equipped}
	}
	for _, old := range first.Items {
		item := old.savedItem
		if old.Holder != nil {
			item.Holder = &identity{Username: *old.Holder}
			if _, exists := heroes[*old.Holder]; !exists {
				heroes[*old.Holder] = savedHero{Username: *old.Holder}
			}
		}
		state.Items = append(state.Items, item)
	}
	for _, hero := range heroes {
		state.Heroes = append(state.Heroes, hero)
	}
	return state
}

// decodeState reads a saved state of any version that this server knows.
func decodeState(document json.RawMessage) (*savedState, error) {
	// The version comes first: another one may not even have the same fields
	var format struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(document, &format); err != nil {
		return nil, errors.New("its items cannot be read")
	}
	unreadable := errors.New("its items cannot be read")
	switch format.Version {
	case 1:
		var first firstState
		if err := json.Unmarshal(document, &first); err != nil {
			return nil, unreadable
		}
		return first.upgrade(), nil
	case savedVersion:
		var state savedState
		if err := json.Unmarshal(document, &state); err != nil {
			return nil, unreadable
		}
		return &state, nil
	default:
		return nil, fmt.Errorf("its items are saved in the unknown format %d", format.Version)
	}
}

// loadHeroes adds the saved heroes, which wait for their players, with their checkpoints. No error names one, as
// clients get its text.
func (r *rules) loadHeroes(heroes []savedHero) error {
	for _, saved := range heroes {
		hero := newActor("", "", Hero, r.room.Clock())
		hero.username, hero.account = saved.Username, saved.Account
		if r.away[hero.identity()] != nil {
			return errors.New("it has a hero twice")
		}
		r.away[hero.identity()] = hero
		if saved.Checkpoint != "" {
			i := slices.IndexFunc(r.checkpoints, func(c *Checkpoint) bool { return c.GetID() == saved.Checkpoint })
			if i < 0 {
				return fmt.Errorf("its map no longer has %s", saved.Checkpoint)
			}
			hero.checkpoint = r.checkpoints[i]
		}
	}
	return nil
}

// loadItems adds the saved items, on the ground or with their holders. The heroes must be loaded.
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
		holder := r.away[*saved.Holder]
		if holder == nil {
			return fmt.Errorf("the hero that holds its item %s is missing", saved.ID)
		}
		item.giveTo(holder)
		item.changed = false
	}
	return nil
}

// equipHeroes gives the heroes what they had in hand. The items must be loaded.
func (r *rules) equipHeroes(heroes []savedHero) error {
	for _, saved := range heroes {
		if saved.Equipped == "" {
			continue
		}
		hero := r.away[newIdentity(saved.Account, saved.Username)]
		if hero.equipped = r.heldItem(hero, saved.Equipped); hero.equipped == nil {
			return fmt.Errorf("the hero that has %s in hand does not hold it", saved.Equipped)
		}
	}
	return nil
}
