package quest

import (
	"bytes"
	_ "embed" // for progression.json
	"encoding/json"
	"errors"
	"fmt"
)

// progression is how experience gives levels, and levels attribute points and skill points. A hero begins at level 1.
type progression struct {
	// LastLevel is the highest level
	LastLevel int `json:"lastLevel"`
	// XPFactor times L times (L + 1) is the experience from level L to the next
	XPFactor int `json:"xpFactor"`
	// PointsPerLevel is how many attribute points each level after the first gives (see attributes.go)
	PointsPerLevel int `json:"pointsPerLevel"`
	// SkillPointsPerLevel is how many skill points it gives (see skills.go)
	SkillPointsPerLevel int         `json:"skillPointsPerLevel"`
	Attributes          []Attribute `json:"attributes"`
	// Mana is that of every hero (see mana.go)
	Mana Mana `json:"mana"`
	// ActivePerPoint is what points on the attribute of a tree give its active skills (see active.go)
	ActivePerPoint ActiveSavings `json:"activePerPoint"`
	SkillTrees     []SkillTree   `json:"skillTrees"`
	// skills are those of all trees, in the order of the file, treeOf the places of their trees, and attributeOf those of
	// the attributes of these
	skills              []Skill
	treeOf, attributeOf []int
}

//go:embed progression.json
var progressionFile []byte

var levels = mustParseProgression(progressionFile)

func mustParseProgression(file []byte) progression {
	attackSets := []string{defaultWeapon.AttackSet}
	for _, weapon := range itemWeapons {
		attackSets = append(attackSets, weapon.AttackSet)
	}
	p, err := parseProgression(file, attackSets)
	if err != nil {
		panic(err) // The file is part of the build, and TestProgression_DataFile reads it
	}
	return p
}

// parseProgression reads the data file of the levels, the attributes and the skills, which can make the weapons of some attack sets
// better. An error names the entry it is about.
func parseProgression(file []byte, attackSets []string) (progression, error) {
	var p progression
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return progression{}, fmt.Errorf("read the progression: %w", err)
	}
	if p.LastLevel < 2 {
		return progression{}, errors.New("progression: lastLevel must be given and at least 2")
	}
	if p.XPFactor <= 0 {
		return progression{}, errors.New("progression: xpFactor must be given and more than 0")
	}
	if p.PointsPerLevel <= 0 {
		return progression{}, errors.New("progression: pointsPerLevel must be given and more than 0")
	}
	if len(p.Attributes) == 0 {
		return progression{}, errors.New("progression: attributes must be given")
	}
	for i, attribute := range p.Attributes {
		if err := attribute.check(attackSets); err != nil {
			return progression{}, fmt.Errorf("progression: attribute %q: %w", attribute.ID, err)
		}
		if p.attribute(attribute.ID) != i {
			return progression{}, fmt.Errorf("progression: attribute %q: there are two of it", attribute.ID)
		}
	}
	if err := p.Mana.check(); err != nil {
		return progression{}, fmt.Errorf("progression: %w", err)
	}
	if err := p.checkSkills(attackSets); err != nil {
		return progression{}, fmt.Errorf("progression: %w", err)
	}
	return p, nil
}

// start returns the experience in all with which a level begins.
func (p *progression) start(level int) int {
	xp := 0
	for l := 1; l < level; l++ {
		xp += p.XPFactor * l * (l + 1)
	}
	return xp
}

// level returns the level that a hero with some experience has.
func (p *progression) level(xp int) int {
	level := 1
	for level < p.LastLevel && xp >= p.start(level+1) {
		level++
	}
	return level
}

// most returns the experience at which it stops: that of the last level.
func (p *progression) most() int {
	return p.start(p.LastLevel)
}

// gain gives a hero experience, but no more than the last level needs.
func (a *Actor) gain(xp int) {
	if next := min(a.xp+xp, levels.most()); next != a.xp {
		a.xp = next
		a.hasChanged = true
	}
}
