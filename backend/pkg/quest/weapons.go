package quest

import (
	"bytes"
	_ "embed" // for items.json
	"encoding/json"
	"errors"
	"fmt"
	stdmaps "maps" // maps are those of the game
	"slices"
)

// slotPrimary is the slot of an attack set whose attack the press of an attack starts. Every set has it.
const slotPrimary = "primary"

// Weapon is what the items of a kind of weapon have in common.
type Weapon struct {
	// ID names the weapon in the states of heroes and items, and Name is for people
	ID, Name string
	// Cell is the character of a map's layout where such a weapon lies, or 0 for the default weapon and for one that a
	// boss leaves
	Cell byte
	// AttackSet names the attacks that the weapon gives
	AttackSet string
	// Stamina is what each attack with the weapon costs
	Stamina int
	// Damage is the range from which each attack with the weapon draws its damage (see drawDamage)
	Damage DamageRange
	// Primary is the attack that a press starts, with all but its damage: that of its set in slotPrimary, with the
	// numbers that the weapon has in place of some of them. SetPrimary is the one of the set
	Primary, SetPrimary Attack
}

// DamageRange is a range of damage, from its least to its most, both of which can come.
type DamageRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

func (d DamageRange) check() error {
	switch {
	case d.Min < 1:
		return fmt.Errorf("the min of damage (%d) must be given and at least 1", d.Min)
	case d.Max < d.Min:
		return fmt.Errorf("the max of damage (%d) must be given and not less than its min (%d)", d.Max, d.Min)
	}
	return nil
}

//go:embed items.json
var itemsFile []byte

// defaultWeapon is what a hero has that has equipped no item, and itemWeapons are the weapons that are items,
// in the order of the file.
var defaultWeapon, itemWeapons = mustParseItems(itemsFile)

// heroWeapons are all weapons that a hero can have: the default one, and then the items in the order of the file.
var heroWeapons = append([]*Weapon{defaultWeapon}, itemWeapons...)

func mustParseItems(file []byte) (*Weapon, []*Weapon) {
	byDefault, others, err := parseItems(file, enemyKinds)
	if err != nil {
		panic(err) // The file is part of the build, and TestItems_DataFile reads it
	}
	return byDefault, others
}

// weaponEntry is a weapon in the data file.
type weaponEntry struct {
	Weapon string `json:"weapon"`
	Name   string `json:"name"`
	Cell   string `json:"cell"`
	// Damage is the range from which each attack draws its damage
	Damage    DamageRange `json:"damage"`
	Stamina   int         `json:"stamina"`
	AttackSet string      `json:"attackSet"`
	// Primary has the numbers that the weapon has in place of those of the attack of its set, or is nil
	Primary json.RawMessage `json:"primary"`
}

// parseItems reads a data file with the attack sets and the weapons, whose cells must not be those of
// enemies. A weapon that a boss among them leaves has none. It returns the default weapon and the others. An error names
// the entry it is about.
func parseItems(file []byte, enemies []Kind) (*Weapon, []*Weapon, error) {
	var data struct {
		// AttackSets has the attacks of each set by their slots
		AttackSets    map[string]map[string]attackEntry `json:"attackSets"`
		DefaultWeapon string                            `json:"defaultWeapon"`
		Weapons       []weaponEntry                     `json:"weapons"`
	}
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&data); err != nil {
		return nil, nil, fmt.Errorf("read the items: %w", err)
	}

	if !slices.ContainsFunc(data.Weapons, func(entry weaponEntry) bool { return entry.Weapon == data.DefaultWeapon }) {
		return nil, nil, fmt.Errorf("defaultWeapon %q is not a weapon", data.DefaultWeapon)
	}
	primaries := make(map[string]attackEntry)
	for _, name := range slices.Sorted(stdmaps.Keys(data.AttackSets)) {
		primary, err := parseAttackSet(data.AttackSets[name])
		if err != nil {
			return nil, nil, fmt.Errorf("attack set %q: %w", name, err)
		}
		primaries[name] = primary
	}

	cells := map[string]bool{"B": true, ".": true, string(cellCheckpoint): true}
	leftBy := make(map[string]string)
	for _, enemy := range enemies {
		cells[string(enemy.Cell)] = true
		if enemy.Boss != nil {
			leftBy[enemy.Boss.Leaves] = enemy.ID
		}
	}
	var byDefault *Weapon
	var others []*Weapon
	ids := make(map[string]bool)
	for _, entry := range data.Weapons {
		isDefault := entry.Weapon == data.DefaultWeapon
		weapon, err := entry.parse(primaries, isDefault, leftBy[entry.Weapon] != "")
		if err != nil {
			return nil, nil, fmt.Errorf("weapon %q: %w", entry.Weapon, err)
		}
		if ids[entry.Weapon] {
			return nil, nil, fmt.Errorf("weapon %q: there are two of it", entry.Weapon)
		}
		ids[entry.Weapon] = true
		if isDefault {
			byDefault = weapon
			continue
		}
		if entry.Cell != "" && cells[entry.Cell] {
			return nil, nil, fmt.Errorf("weapon %q: cell %q means something else", entry.Weapon, entry.Cell)
		}
		cells[entry.Cell] = true
		others = append(others, weapon)
	}
	for _, id := range slices.Sorted(stdmaps.Keys(leftBy)) {
		if !slices.ContainsFunc(others, func(weapon *Weapon) bool { return weapon.ID == id }) {
			return nil, nil, fmt.Errorf("kind %q leaves the weapon %q, which is no item", leftBy[id], id)
		}
	}
	return byDefault, others, nil
}

// parseAttackSet checks every attack of a set, and returns the one that weapons use now.
func parseAttackSet(slots map[string]attackEntry) (attackEntry, error) {
	if _, exists := slots[slotPrimary]; !exists {
		return attackEntry{}, fmt.Errorf("it has no attack %q", slotPrimary)
	}
	for _, slot := range slices.Sorted(stdmaps.Keys(slots)) {
		if err := slots[slot].check(false); err != nil {
			return attackEntry{}, fmt.Errorf("attack %q: %w", slot, err)
		}
	}
	return slots[slotPrimary], nil
}

// attack returns the attack of the weapon of an entry, which is that of its set but for the numbers that the entry has
// itself.
func (e weaponEntry) attack(ofSet attackEntry) (Attack, error) {
	own := ofSet
	if e.Primary != nil {
		decoder := json.NewDecoder(bytes.NewReader(e.Primary))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&own); err != nil {
			return Attack{}, fmt.Errorf("read its primary: %w", err)
		}
	}
	if own.Mechanic != ofSet.Mechanic {
		return Attack{}, fmt.Errorf("its primary has the mechanic %q, and that of its attack set is %q", own.Mechanic, ofSet.Mechanic)
	}
	if err := own.check(false); err != nil {
		return Attack{}, fmt.Errorf("its primary: %w", err)
	}
	return own.attack(), nil
}

// parse returns the weapon of an entry, whose attack set is one of primaries.
func (e weaponEntry) parse(primaries map[string]attackEntry, isDefault, isLeft bool) (*Weapon, error) {
	if e.Weapon == "" || e.Name == "" {
		return nil, fmt.Errorf("weapon and name (%q) must be given", e.Name)
	}
	if err := e.Damage.check(); err != nil {
		return nil, err
	}
	if e.Stamina <= 0 {
		return nil, errors.New("stamina must be given and more than 0")
	}
	ofSet, exists := primaries[e.AttackSet]
	if !exists {
		return nil, fmt.Errorf("there is no attack set %q", e.AttackSet)
	}
	primary, err := e.attack(ofSet)
	if err != nil {
		return nil, err
	}
	weapon := &Weapon{
		ID: e.Weapon, Name: e.Name, AttackSet: e.AttackSet, Stamina: e.Stamina, Damage: e.Damage, Primary: primary, SetPrimary: ofSet.attack(),
	}
	switch {
	case isDefault && e.Cell != "":
		return nil, errors.New("the default weapon is no item, so it has no cell")
	case isLeft && e.Cell != "":
		return nil, errors.New("a boss leaves it, so it has no cell")
	case !isDefault && !isLeft && len(e.Cell) != 1:
		return nil, fmt.Errorf("cell %q must be one character", e.Cell)
	case !isDefault && !isLeft:
		weapon.Cell = e.Cell[0]
	}
	return weapon, nil
}
