package quest

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

const (
	// savedVersion is the version of the format of savedZone and savedHero. Versions 1 and 2 are of a world that was
	// one room, whose state savedState2 is. A change that older code would read wrongly needs a new one, and SplitWorld
	// and the readers have to go on reading the older ones. It went up to 8 with the active skills: a server from before
	// them would free all ranks of a hero that has learned one, so it has to refuse the world. It went up to 9 with the
	// bosses: a server from before them would forget that one has left its item, and to 10 with the slots, which one from
	// before them would forget. It went up to 11 with mana, though no field is new: a server from before it does not know
	// Intelligence and the spells, and would free all points of a hero that has some on them. And it went up to 12 with Frost
	// and Lightning, again without a new field: a server from before them would free all ranks of a hero that has learned one
	// of their skills. It went up to 13 with the fires that heroes have touched, which one from before them would forget, and
	// to 14 with the facts, which one from before them would forget, and give their rewards again.
	savedVersion = 14
	// firesVersion has no facts. frostVersion is from before heroes kept their fires either: each hero has its checkpoint as
	// the only one. manaVersion is from before Frost and Lightning either. slotsVersion has no Intelligence and no spells
	// either. bossesVersion has no slots either. activesVersion has no bosses either. gatesVersion is from before there were
	// active skills either. skillsVersion has no gates either, attributesVersion no skills either, experienceVersion no
	// attributes either, and zonesVersion, the first with zones, no experience either. All else is as in savedVersion
	firesVersion      = 13
	frostVersion      = 12
	manaVersion       = 11
	slotsVersion      = 10
	bossesVersion     = 9
	activesVersion    = 8
	gatesVersion      = 7
	skillsVersion     = 6
	attributesVersion = 5
	experienceVersion = 4
	zonesVersion      = 3
)

// savedZone is what outlasts the room of a zone: the items on its ground, which of its gates are open, and which bosses
// have left their item. That a boss is dead is not in it, so it is back when the world wakes.
type savedZone struct {
	Version int         `json:"version"`
	Items   []savedItem `json:"items"`
	// OpenGates are the IDs of the gates that heroes have opened. One that the map no longer has is left out, and one that
	// opens as a boss falls is not in it
	OpenGates []string `json:"openGates,omitempty"`
	// BossesLeft are the IDs of the kinds of bosses that have left their item in this world. That is on the ground of a
	// zone or with a hero, and no boss leaves another
	BossesLeft []string `json:"bossesLeft,omitempty"`
}

// savedItem is an item on the ground.
type savedItem struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// savedHero is what outlasts a hero: its checkpoint, the fires that it has touched, its experience, its attributes, its
// skills, its slots, its facts and what it holds.
type savedHero struct {
	Version int `json:"version"`
	// Username is the one that the player of an account had last. A hero without an account has its username as its key
	Username string `json:"username,omitempty"`
	// Zone is the map of the checkpoint. Both are empty before it has one
	Zone       string `json:"zone,omitempty"`
	Checkpoint string `json:"checkpoint,omitempty"`
	// Fires are the checkpoints that it has touched, also in other zones, and its checkpoint is one of them. One that no
	// map has any more is left out
	Fires []savedFire `json:"fires,omitempty"`
	// XP is all of its experience. Its level is not saved, as it follows from that
	XP int `json:"xp,omitempty"`
	// Attributes are the points that it has spent
	Attributes savedPoints `json:"attributes,omitempty"`
	// Skills are the ranks that it has learned
	Skills savedPoints `json:"skills,omitempty"`
	// Slots are the IDs of the active skills in its slots, also of one that it has no rank of, or empty for an empty slot
	Slots []string `json:"slots,omitempty"`
	// Facts are the IDs of what it remembers of conversations. One that no file has any more stays, and does nothing
	Facts []string   `json:"facts,omitempty"`
	Items []heldItem `json:"items,omitempty"`
	// Equipped is the ID of one of the items, or empty
	Equipped string `json:"equipped,omitempty"`
}

type savedFire struct {
	Zone string `json:"zone"`
	ID   string `json:"id"`
}

type heldItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// savedState2 is what format 2 has of a world, which was one room: its items, and the checkpoints and weapons of its
// heroes, also of those that only hold an item.
type savedState2 struct {
	Items  []savedItem2 `json:"items"`
	Heroes []savedHero2 `json:"heroes"`
}

type savedItem2 struct {
	savedItem
	// Holder is whose hero holds it, or nil on the ground. A username can be empty
	Holder *savedOwner2 `json:"holder"`
}

type savedOwner2 struct {
	Account  string `json:"account"`
	Username string `json:"username"`
}

type savedHero2 struct {
	// Account is empty for a hero that no account has got yet. Username is the one that the player had last
	savedOwner2
	Checkpoint string `json:"checkpoint"`
	Equipped   string `json:"equipped"`
}

// savedState1 is what format 1 has, from before heroes belonged to accounts. Heroes has only those with a checkpoint
// or an equipped item.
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

// upgrade returns the state in format 2. No account has got its heroes yet.
func (first *savedState1) upgrade() *savedState2 {
	state := &savedState2{}
	for username, hero := range first.Heroes {
		state.Heroes = append(state.Heroes, savedHero2{savedOwner2{Username: username}, hero.Checkpoint, hero.Equipped})
	}
	hasHero := make(map[string]bool)
	for _, old := range first.Items {
		item := savedItem2{savedItem: old.savedItem}
		if old.Holder != nil {
			item.Holder = &savedOwner2{Username: *old.Holder}
			if _, exists := first.Heroes[*old.Holder]; !exists && !hasHero[*old.Holder] {
				hasHero[*old.Holder] = true
				state.Heroes = append(state.Heroes, savedHero2{savedOwner2: *item.Holder})
			}
		}
		state.Items = append(state.Items, item)
	}
	return state
}

// Save returns the zone and what each hero has, each if it has changed since the last Save. A leave
// changes nothing by itself, and a join only the name of a hero that is an account's.
func (r *rules) Save() (engine.Changes, error) {
	changes := engine.Changes{Heroes: r.left}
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
			changes.Heroes = make(map[engine.Owner]json.RawMessage)
		}
		changes.Heroes[hero.owner()] = state
	}
	r.zoneChanged, r.left = false, nil
	for _, a := range r.actors {
		a.hasChanged = false
	}
	return changes, nil
}

// NoteChanges lets the next Save return the points of heroes that have been moved since the last tick.
func (r *rules) NoteChanges() {
	for _, a := range r.actors {
		a.noteMovedPoints()
	}
}

// keepUnsaved lets the next Save return what a hero has that leaves with an unsaved change.
func (r *rules) keepUnsaved(hero *Actor) {
	hero.noteMovedPoints()
	if !hero.hasChanged {
		return
	}
	state, err := r.saveHero(hero)
	if err != nil {
		// Never: it is made of texts and numbers that JSON has
		log.Printf("Room %s: a hero leaves without its last changes: %v", r.room.RoomID(), err) //nolint:gosec // G706: the ID is the server's own, and the error is of the encoder
		return
	}
	if r.left == nil {
		r.left = make(map[engine.Owner]json.RawMessage)
	}
	r.left[hero.owner()] = state
}

// SaveZone returns the items on the ground, the open gates and the bosses that have left their item.
func (r *rules) SaveZone() (json.RawMessage, error) {
	zone := savedZone{Version: savedVersion, Items: make([]savedItem, 0, len(r.items)), BossesLeft: r.bossesLeft}
	for _, item := range r.items {
		if item.holder == nil {
			zone.Items = append(zone.Items, savedItem{ID: item.GetID(), Kind: item.weapon.ID, X: item.x, Y: item.y})
		}
	}
	for _, gate := range r.gates {
		// That a boss has fallen is in BossesLeft
		if gate.isOpen && gate.boss == "" {
			zone.OpenGates = append(zone.OpenGates, gate.GetID())
		}
	}
	return json.Marshal(zone)
}

// savedName returns the username that is saved with what a hero has, which is empty for one without an account.
func savedName(hero *Actor) string {
	if hero.account == "" {
		return ""
	}
	return hero.username
}

// saveHero returns what a hero has, or nil if that is nothing.
func (r *rules) saveHero(hero *Actor) (json.RawMessage, error) {
	saved := savedHero{Version: savedVersion, Username: savedName(hero), XP: hero.xp,
		Attributes: savePoints(hero.spent, attributeAt), Skills: savePoints(hero.ranks, skillAt), Slots: hero.slots.savedSlots(), Facts: hero.facts}
	if hero.checkpoint != nil {
		saved.Zone, saved.Checkpoint = string(hero.checkpoint.zone), hero.checkpoint.GetID()
	}
	for _, touched := range hero.fires {
		saved.Fires = append(saved.Fires, savedFire{Zone: string(touched.zone), ID: touched.id})
	}
	for _, item := range r.items {
		if item.holder == hero {
			saved.Items = append(saved.Items, heldItem{ID: item.GetID(), Kind: item.weapon.ID})
		}
	}
	if saved.Checkpoint == "" && saved.XP == 0 && len(saved.Items) == 0 && len(saved.Facts) == 0 {
		return nil, nil
	}
	if hero.equipped != nil {
		saved.Equipped = hero.equipped.GetID()
	}
	return json.Marshal(saved)
}

// Load replaces the items of the map by the saved ones, opens the gates that were open, and keeps which bosses have left
// their item.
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
	r.bossesLeft = zone.BossesLeft
	r.setGates(func(gate *Gate) bool { return slices.Contains(zone.OpenGates, gate.GetID()) })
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

// readSaved reads what the room has saved for the player of a new hero, which is nil if that is nothing.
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
	return r.checkpointOf(fire{zone: game_maps.MapType(saved.Zone), id: saved.Checkpoint})
}

// giveBack gives a new hero the items that were saved for its player.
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

// readVersions are those of a savedZone or savedHero that can be read.
var readVersions = []int{zonesVersion, experienceVersion, attributesVersion, skillsVersion, gatesVersion, activesVersion, bossesVersion, slotsVersion, manaVersion, frostVersion, firesVersion, savedVersion}

var errUnreadable = errors.New("its items cannot be read")

// versionOf reads the version of a saved state. It comes first: another one may not even have the same fields.
func versionOf(document json.RawMessage) (int, error) {
	var format struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(document, &format); err != nil {
		return 0, errUnreadable
	}
	return format.Version, nil
}

// decodeSaved reads a saved state into state, if it is of one of the versions.
func decodeSaved(document json.RawMessage, state any, versions ...int) error {
	found, err := versionOf(document)
	if err != nil {
		return err
	}
	if !slices.Contains(versions, found) {
		return fmt.Errorf("its items are saved in the unknown format %d", found)
	}
	if err := json.Unmarshal(document, state); err != nil {
		return errUnreadable
	}
	return nil
}

// readZone reads a savedZone that this server can play.
func readZone(document json.RawMessage) (*savedZone, error) {
	var zone savedZone
	if err := decodeSaved(document, &zone, readVersions...); err != nil {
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

// readHero reads a savedHero whose items this server knows. One with more experience than the last level needs, such as
// from a release with other numbers, has as much as that. If the points that it has spent on
// attributes do not fit (see fitAttributes), it has all of them free, and then the same goes for its skills (see
// fitSkills), which may have needed those points. One from before there were slots has the active skills that it has left
// in them. Its checkpoint is always among the fires that it has touched, also for one from before those were saved.
func readHero(document json.RawMessage) (*savedHero, error) {
	var hero savedHero
	if err := decodeSaved(document, &hero, readVersions...); err != nil {
		return nil, err
	}
	for _, item := range hero.Items {
		if err := checkKind(item.Kind); err != nil {
			return nil, err
		}
	}
	if hero.XP < 0 {
		return nil, errors.New("a hero has less than no experience")
	}
	hero.XP = min(hero.XP, levels.most())
	level := levels.level(hero.XP)
	if !hero.Attributes.fitAttributes(level) {
		hero.Attributes = nil
	}
	if !hero.Skills.fitSkills(level, hero.Attributes.spent()) {
		hero.Skills = nil
	}
	if hero.Version < slotsVersion {
		hero.Slots = firstSlots(hero.Skills.ranks()).savedSlots()
	}
	if at := (savedFire{Zone: hero.Zone, ID: hero.Checkpoint}); hero.Checkpoint != "" && !slices.Contains(hero.Fires, at) {
		hero.Fires = append(hero.Fires, at)
	}
	return &hero, nil
}

// readState2 reads the state of a world of format 1 or 2, in which the world was one room.
func readState2(document json.RawMessage) (*savedState2, error) {
	version, err := versionOf(document)
	if err != nil {
		return nil, err
	}
	if version == 1 {
		var first savedState1
		if err := decodeSaved(document, &first, 1); err != nil {
			return nil, err
		}
		return first.upgrade(), nil
	}
	var state savedState2
	if err := decodeSaved(document, &state, 2); err != nil {
		return nil, err
	}
	return &state, nil
}

// SplitWorld returns a state of format 1 or 2, in which the world was one room on mapType, as savedZone and savedHero
// have it. No error says whose a hero is, as clients get its text.
func (Quest) SplitWorld(mapType game_maps.MapType, document json.RawMessage) (*engine.WorldState, error) {
	state, err := readState2(document)
	if err != nil {
		return nil, err
	}
	zone := savedZone{Version: savedVersion, Items: []savedItem{}}
	heroes := make(map[engine.Owner]*savedHero)
	for _, saved := range state.Heroes {
		owner := engine.NewOwner(saved.Account, saved.Username)
		if heroes[owner] != nil {
			return nil, errors.New("it has a hero twice")
		}
		hero := &savedHero{Version: savedVersion, Equipped: saved.Equipped}
		if saved.Account != "" {
			hero.Username = saved.Username
		}
		if saved.Checkpoint != "" {
			hero.Zone, hero.Checkpoint = string(mapType), saved.Checkpoint
		}
		heroes[owner] = hero
	}
	for _, item := range state.Items {
		if item.Holder == nil {
			zone.Items = append(zone.Items, item.savedItem)
			continue
		}
		hero := heroes[engine.NewOwner(item.Holder.Account, item.Holder.Username)]
		if hero == nil {
			return nil, fmt.Errorf("the hero that holds its item %s is missing", item.ID)
		}
		hero.Items = append(hero.Items, heldItem{ID: item.ID, Kind: item.Kind})
	}

	split := &engine.WorldState{Zones: make(map[game_maps.MapType]json.RawMessage), Heroes: make(map[engine.Owner]json.RawMessage)}
	if split.Zones[mapType], err = json.Marshal(zone); err != nil {
		return nil, err
	}
	for owner, hero := range heroes {
		if split.Heroes[owner], err = json.Marshal(hero); err != nil {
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

// savedPoints are the points that a saved hero has spent, by the IDs of the attributes or the skills. They are no whole
// numbers by their type, so that whatever number is saved can be read.
type savedPoints map[string]float64

// savePoints returns points by their places in the file as they are saved, or nil if there are none. idAt returns the ID
// at a place.
func savePoints(points []int, idAt func(int) string) savedPoints {
	var saved savedPoints
	for i, n := range points {
		if n > 0 {
			if saved == nil {
				saved = make(savedPoints)
			}
			saved[idAt(i)] = float64(n)
		}
	}
	return saved
}

// fit reports whether these are points that somebody with so many can have spent: on each a whole number from 1 to what
// mostOf says, which is 0 for an ID that there is not, and no more than there are.
func (s savedPoints) fit(points int, mostOf func(id string) int) bool {
	left := float64(points)
	for id, n := range s {
		if n < 1 || n > float64(mostOf(id)) || n != math.Trunc(n) || n > left {
			return false
		}
		left -= n
	}
	return true
}

// fitAttributes reports whether a hero of a level can have spent these points on its attributes.
func (s savedPoints) fitAttributes(level int) bool {
	points := levels.points(level)
	return s.fit(points, func(id string) int {
		if levels.attribute(id) < 0 {
			return 0
		}
		return points
	})
}

// fitSkills reports whether a hero of a level can have these ranks, with what it has spent on its attributes.
func (s savedPoints) fitSkills(level int, spent []int) bool {
	fits := s.fit(levels.skillPoints(level), func(id string) int {
		if i := levels.skill(id); i >= 0 {
			return levels.skills[i].LastRank
		}
		return 0
	})
	if !fits {
		return false
	}
	ranks := s.ranks()
	for i, rank := range ranks {
		if rank > 0 && !levels.meets(i, spent, ranks) {
			return false
		}
	}
	return true
}

// spent returns the points by the places of the attributes in the file. They have to fit.
func (s savedPoints) spent() []int {
	return s.byPlace(len(levels.Attributes), levels.attribute)
}

// ranks returns the points by the places of the skills in the file. They have to fit.
func (s savedPoints) ranks() []int {
	return s.byPlace(len(levels.skills), levels.skill)
}

func (s savedPoints) byPlace(places int, placeOf func(id string) int) []int {
	points := make([]int, places)
	for id, n := range s {
		points[placeOf(id)] = int(n)
	}
	return points
}
