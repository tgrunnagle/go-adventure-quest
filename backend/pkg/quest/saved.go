package quest

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// savedVersion is the version of the format of savedZone and savedHero. A change that older code would read
// wrongly needs a new one, and SplitWorld or the readers have to go on reading the older ones.
const savedVersion = 2

// savedZone is what outlasts the room of a zone: the items on its ground.
type savedZone struct {
	Version int         `json:"version"`
	Items   []savedItem `json:"items"`
}

// savedItem is an item on the ground.
type savedItem struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// savedHero is what outlasts a hero: its checkpoint and what it holds.
type savedHero struct {
	Version int `json:"version"`
	// Zone is the map of the checkpoint. Both are empty before it has one
	Zone       string     `json:"zone,omitempty"`
	Checkpoint string     `json:"checkpoint,omitempty"`
	Items      []heldItem `json:"items,omitempty"`
	// Equipped is the ID of one of the items, or empty
	Equipped string `json:"equipped,omitempty"`
}

type heldItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// savedState1 is what format 1 has of a world, which was one room: its items, and the checkpoints and weapons
// of its heroes.
type savedState1 struct {
	Items []struct {
		savedItem
		// Holder is the username of the hero that holds it, or nil on the ground. A username can be empty
		Holder *string `json:"holder"`
	} `json:"items"`
	Heroes map[string]struct {
		Checkpoint string `json:"checkpoint"`
		Equipped   string `json:"equipped"`
	} `json:"heroes"`
}

var (
	_ engine.SavedRuleset = (*rules)(nil)
	_ engine.SavedGame    = Quest{}
)

// Save returns the items of the zone and what each hero has, each if it has changed since the last Save. A leave
// and a join change nothing: what a hero has stays that of its username.
func (r *rules) Save() (engine.Changes, error) {
	var changes engine.Changes
	if r.zoneChanged {
		zone, err := r.SaveZone()
		if err != nil {
			return engine.Changes{}, err
		}
		changes.Zone = zone
	}
	for _, hero := range r.actors {
		if hero.brain != nil || !hero.hasChanged {
			continue
		}
		state, err := r.saveHero(hero)
		if err != nil {
			return engine.Changes{}, err
		}
		if changes.Heroes == nil {
			changes.Heroes = make(map[string]json.RawMessage)
		}
		changes.Heroes[hero.username] = state
	}
	r.zoneChanged = false
	for _, a := range r.actors {
		a.hasChanged = false
	}
	return changes, nil
}

// SaveZone returns the items on the ground.
func (r *rules) SaveZone() (json.RawMessage, error) {
	zone := savedZone{Version: savedVersion, Items: make([]savedItem, 0, len(r.items))}
	for _, item := range r.items {
		if item.holder == nil {
			zone.Items = append(zone.Items, savedItem{ID: item.GetID(), Kind: item.weapon.ID, X: item.x, Y: item.y})
		}
	}
	return json.Marshal(zone)
}

// saveHero returns what a hero has, or nil if that is nothing.
func (r *rules) saveHero(hero *Actor) (json.RawMessage, error) {
	saved := savedHero{Version: savedVersion}
	if hero.checkpoint != nil {
		saved.Zone, saved.Checkpoint = string(hero.checkpoint.zone), hero.checkpoint.GetID()
	}
	for _, item := range r.items {
		if item.holder == hero {
			saved.Items = append(saved.Items, heldItem{ID: item.GetID(), Kind: item.weapon.ID})
		}
	}
	if saved.Checkpoint == "" && len(saved.Items) == 0 {
		return nil, nil
	}
	if hero.equipped != nil {
		saved.Equipped = hero.equipped.GetID()
	}
	return json.Marshal(saved)
}

// Load replaces the items of the map by the saved ones.
func (r *rules) Load(document json.RawMessage) error {
	zone, err := readZone(document)
	if err != nil {
		return err
	}
	for _, item := range r.items {
		r.room.RemoveObject(item.GetID())
	}
	r.items = nil
	for _, saved := range zone.Items {
		r.addSavedItem(saved)
	}
	r.zoneChanged = false
	return nil
}

// addSavedItem puts an item in the room that a zone or a hero had.
func (r *rules) addSavedItem(saved savedItem) *Item {
	item := newItem(saved.ID, savedKind(saved.Kind), saved.X, saved.Y)
	for _, mark := range r.room.Map().GetMarks(item.weapon.Cell) {
		if markID(r.room.Map(), "item", mark) == saved.ID {
			item.homeX, item.homeY = mark.Center.X, mark.Center.Y
		}
	}
	r.items = append(r.items, item)
	r.room.AddObject(item)
	return item
}

// readSaved reads what the room has saved for the username of a new hero, which is nil if that is nothing.
func (r *rules) readSaved(document json.RawMessage) *savedHero {
	if document == nil {
		return &savedHero{}
	}
	saved, err := readHero(document)
	if err != nil {
		// Never: saveHero made it, or CheckWorld has read it
		log.Printf("Room %s: a hero comes without what was saved for it: %v", r.room.RoomID(), err) //nolint:gosec // G706: the ID is the server's own, and the error quotes what the server saved
		return &savedHero{}
	}
	return saved
}

// savedCheckpoint returns the checkpoint of a saved hero, or nil if it has none.
func (r *rules) savedCheckpoint(saved *savedHero) *Checkpoint {
	if saved.Checkpoint == "" {
		return nil
	}
	if i := slices.IndexFunc(r.checkpoints, func(c *Checkpoint) bool { return c.GetID() == saved.Checkpoint }); i >= 0 {
		return r.checkpoints[i]
	}
	return newCheckpoint(game_maps.MapType(saved.Zone), saved.Checkpoint, 0, 0)
}

// giveBack gives a new hero the items that were saved for its username.
func (r *rules) giveBack(hero *Actor, saved *savedHero) {
	for _, held := range saved.Items {
		item := r.addSavedItem(savedItem{ID: held.ID, Kind: held.Kind, X: hero.x, Y: hero.y})
		item.giveTo(hero)
		if held.ID == saved.Equipped {
			hero.equipped = item
		}
	}
}

// savedKind returns the weapon that a saved item is, or nil if this server does not know it.
func savedKind(id string) *Weapon {
	i := slices.IndexFunc(itemWeapons, func(weapon *Weapon) bool { return weapon.ID == id })
	if i < 0 {
		return nil
	}
	return itemWeapons[i]
}

// checkKind returns an error if this server does not know a saved item.
func checkKind(kind string) error {
	if savedKind(kind) == nil {
		return fmt.Errorf("this server does not know its item %q", kind)
	}
	return nil
}

var errUnreadable = errors.New("its items cannot be read")

// decodeSaved reads a saved state into state, if it is of the version that this server writes.
func decodeSaved(document json.RawMessage, version int, state any) error {
	// The version comes first: another one may not even have the same fields
	var format struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(document, &format); err != nil {
		return errUnreadable
	}
	if format.Version != version {
		return fmt.Errorf("its items are saved in the unknown format %d", format.Version)
	}
	if err := json.Unmarshal(document, state); err != nil {
		return errUnreadable
	}
	return nil
}

// readZone reads a savedZone that this server can play.
func readZone(document json.RawMessage) (*savedZone, error) {
	var zone savedZone
	if err := decodeSaved(document, savedVersion, &zone); err != nil {
		return nil, err
	}
	for _, item := range zone.Items {
		if err := checkKind(item.Kind); err != nil {
			return nil, err
		}
		if !isPlace(item.X) || !isPlace(item.Y) {
			return nil, fmt.Errorf("its item %s has no place", item.ID)
		}
	}
	return &zone, nil
}

// readHero reads a savedHero whose items this server knows.
func readHero(document json.RawMessage) (*savedHero, error) {
	var hero savedHero
	if err := decodeSaved(document, savedVersion, &hero); err != nil {
		return nil, err
	}
	for _, item := range hero.Items {
		if err := checkKind(item.Kind); err != nil {
			return nil, err
		}
	}
	return &hero, nil
}

// SplitWorld returns a state of format 1, in which the world was one room on mapType, as format 2 has it.
func (Quest) SplitWorld(mapType game_maps.MapType, document json.RawMessage) (*engine.WorldState, error) {
	var state savedState1
	if err := decodeSaved(document, 1, &state); err != nil {
		return nil, err
	}
	zone := savedZone{Version: savedVersion, Items: []savedItem{}}
	heroes := make(map[string]savedHero)
	for username, saved := range state.Heroes {
		hero := savedHero{Version: savedVersion, Equipped: saved.Equipped}
		if saved.Checkpoint != "" {
			hero.Zone, hero.Checkpoint = string(mapType), saved.Checkpoint
		}
		heroes[username] = hero
	}
	for _, item := range state.Items {
		if item.Holder == nil {
			zone.Items = append(zone.Items, item.savedItem)
			continue
		}
		hero := heroes[*item.Holder]
		hero.Version = savedVersion
		hero.Items = append(hero.Items, heldItem{ID: item.ID, Kind: item.Kind})
		heroes[*item.Holder] = hero
	}

	split := &engine.WorldState{Zones: make(map[game_maps.MapType]json.RawMessage), Heroes: make(map[string]json.RawMessage)}
	var err error
	if split.Zones[mapType], err = json.Marshal(zone); err != nil {
		return nil, err
	}
	for username, hero := range heroes {
		if split.Heroes[username], err = json.Marshal(hero); err != nil {
			return nil, err
		}
	}
	return split, nil
}

// CheckWorld returns an error if this server cannot play a saved world on maps.
func (Quest) CheckWorld(maps *game_maps.Catalog, state *engine.WorldState) error {
	seen := make(map[string]bool)
	note := func(itemID string) error {
		if seen[itemID] {
			return fmt.Errorf("it has its item %s twice", itemID)
		}
		seen[itemID] = true
		return nil
	}
	for _, document := range state.Zones {
		zone, err := readZone(document)
		if err != nil {
			return err
		}
		for _, item := range zone.Items {
			if err := note(item.ID); err != nil {
				return err
			}
		}
	}
	checkpoints := make(map[game_maps.MapType][]string)
	for _, document := range state.Heroes {
		hero, err := readHero(document)
		if err != nil {
			return err
		}
		for _, item := range hero.Items {
			if err := note(item.ID); err != nil {
				return err
			}
		}
		if hero.Equipped != "" && !slices.ContainsFunc(hero.Items, func(item heldItem) bool { return item.ID == hero.Equipped }) {
			return fmt.Errorf("the hero that has %s in hand does not hold it", hero.Equipped)
		}
		if hero.Checkpoint == "" {
			continue
		}
		zone := game_maps.MapType(hero.Zone)
		if checkpoints[zone] == nil {
			gameMap, err := maps.Load(zone)
			if err != nil {
				return fmt.Errorf("this server does not have its map %q", hero.Zone)
			}
			checkpoints[zone] = []string{}
			for _, mark := range gameMap.GetMarks(cellCheckpoint) {
				checkpoints[zone] = append(checkpoints[zone], markID(gameMap, "checkpoint", mark))
			}
		}
		if !slices.Contains(checkpoints[zone], hero.Checkpoint) {
			return fmt.Errorf("its map no longer has %s", hero.Checkpoint)
		}
	}
	return nil
}

// HeroZone returns the map with the checkpoint of a hero, or an empty one if it has none.
func (Quest) HeroZone(document json.RawMessage) game_maps.MapType {
	if document == nil {
		return ""
	}
	hero, err := readHero(document)
	if err != nil {
		return ""
	}
	return game_maps.MapType(hero.Zone)
}
