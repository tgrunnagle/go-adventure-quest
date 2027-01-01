package quest

import (
	"errors"
	"fmt"
	"slices"

	"go-ws-server/pkg/engine/game_objects"
)

// SkillTree is a group of skills, some of which need another one first.
type SkillTree struct {
	Name string `json:"name"`
	// Attribute is the ID of the attribute that makes the active skills of the tree better
	Attribute string  `json:"attribute"`
	Skills    []Skill `json:"skills"`
}

// Skill is something that a hero can learn. Each skill point in it is a rank. That of a passive skill makes the hero
// better all the time, and that of an active one the attack that it is.
type Skill struct {
	// ID names the skill in actions and states and in what is saved, and Name is for people
	ID   string `json:"skill"`
	Name string `json:"name"`
	// LastRank is how many ranks it has
	LastRank int `json:"lastRank"`
	// PerRank is what a passive skill gives, and Active what an active one is, or nil for a passive one
	PerRank PerRank `json:"perRank"`
	Active  *Active `json:"active"`
	// Needs are what a hero has to have for any rank of it
	Needs []Need `json:"needs"`
}

// PerRank is what a rank of a passive skill gives a hero, in percent but for SlowMs. The damage adds up with that of attributes, and the
// others work on what the attributes give.
type PerRank struct {
	// AttackSet and DamagePercent are how much more damage it does with the weapons of that attack set
	AttackSet     string `json:"attackSet"`
	DamagePercent int    `json:"damagePercent"`
	// HealthPercent and StaminaPercent are how much more full health and full stamina it has
	HealthPercent  int `json:"healthPercent"`
	StaminaPercent int `json:"staminaPercent"`
	// GuardStaminaPercent is how much less stamina a blocked blow costs
	GuardStaminaPercent int `json:"guardStaminaPercent"`
	// ManaBackPercent is how much more mana comes back in a second
	ManaBackPercent int `json:"manaBackPercent"`
	// SlowMs is how much longer its slows last, in milliseconds
	SlowMs int `json:"slowMs"`
	// SpellPercent is how much more damage the spells of its tree do. It adds up with that of the attribute
	SpellPercent int `json:"spellPercent"`
}

// Need is either a value of an attribute or a rank of another skill.
type Need struct {
	Attribute string `json:"attribute"`
	Value     int    `json:"value"`
	Skill     string `json:"skill"`
	Rank      int    `json:"rank"`
}

// checkSkills reads the skills out of their trees, and returns an error that names the first one that makes no sense.
func (p *progression) checkSkills(attackSets []string) error {
	if p.SkillPointsPerLevel <= 0 {
		return errors.New("skillPointsPerLevel must be given and more than 0")
	}
	if len(p.SkillTrees) == 0 {
		return errors.New("skillTrees must be given")
	}
	for i, tree := range p.SkillTrees {
		if tree.Name == "" || len(tree.Skills) == 0 {
			return fmt.Errorf("skill tree %q: it must have a name and skills", tree.Name)
		}
		attribute := p.attribute(tree.Attribute)
		if attribute < 0 {
			return fmt.Errorf("skill tree %q: its attribute %q is not there", tree.Name, tree.Attribute)
		}
		for _, skill := range tree.Skills {
			if err := skill.check(attackSets); err != nil {
				return fmt.Errorf("skill %q: %w", skill.ID, err)
			}
			if p.skill(skill.ID) >= 0 {
				return fmt.Errorf("skill %q: there are two of it", skill.ID)
			}
			for _, need := range skill.Needs {
				if err := p.checkNeed(need); err != nil {
					return fmt.Errorf("skill %q: %w", skill.ID, err)
				}
			}
			if skill.Active != nil {
				if err := p.checkActive(skill.Active, attackSets); err != nil {
					return fmt.Errorf("skill %q: %w", skill.ID, err)
				}
			}
			p.skills = append(p.skills, skill)
			p.attributeOf, p.treeOf = append(p.attributeOf, attribute), append(p.treeOf, i)
		}
	}
	return p.checkActivePerPoint()
}

func (s Skill) check(attackSets []string) error {
	give := s.PerRank
	switch {
	case !pointsID.MatchString(s.ID):
		return errors.New("its ID must be of small letters")
	case s.Name == "":
		return errors.New("name must be given")
	case s.LastRank <= 0:
		return errors.New("lastRank must be given and more than 0")
	case s.Active != nil && give != (PerRank{}):
		return errors.New("it must have one of perRank and active")
	case s.Active != nil:
		return nil // See checkActive
	case give.DamagePercent < 0 || give.HealthPercent < 0 || give.StaminaPercent < 0 || give.GuardStaminaPercent < 0 || give.ManaBackPercent < 0 || give.SlowMs < 0 || give.SpellPercent < 0:
		return errors.New("perRank must have no number below 0")
	case give.DamagePercent+give.HealthPercent+give.StaminaPercent+give.GuardStaminaPercent+give.ManaBackPercent+give.SlowMs+give.SpellPercent == 0:
		return errors.New("perRank must give something")
	case (give.AttackSet != "") != (give.DamagePercent > 0):
		return errors.New("perRank must have both of attackSet and damagePercent, or neither")
	case give.AttackSet != "" && !slices.Contains(attackSets, give.AttackSet):
		return fmt.Errorf("no weapon has the attackSet %q", give.AttackSet)
	}
	return nil
}

// checkNeed checks what a skill needs against the attributes and the skills before it.
func (p *progression) checkNeed(need Need) error {
	if (need.Attribute != "") == (need.Skill != "") {
		return errors.New("a need must have one of attribute and skill")
	}
	if need.Attribute != "" {
		i := p.attribute(need.Attribute)
		switch {
		case i < 0:
			return fmt.Errorf("it needs the attribute %q, which is not there", need.Attribute)
		case need.Value <= p.Attributes[i].Start || need.Value > p.Attributes[i].Start+p.points(p.LastLevel) || need.Rank != 0:
			return fmt.Errorf("it needs %q, whose value must be given, and one that points can reach", need.Attribute)
		}
		return nil
	}
	i := p.skill(need.Skill)
	switch {
	case i < 0:
		return fmt.Errorf("it needs the skill %q, which is not before it", need.Skill)
	case need.Rank <= 0 || need.Rank > p.skills[i].LastRank || need.Value != 0:
		return fmt.Errorf("it needs %q, whose rank must be given, and one that it has", need.Skill)
	}
	return nil
}

// skill returns the place of a skill in the file, or -1 if there is no such one.
func (p *progression) skill(id string) int {
	return slices.IndexFunc(p.skills, func(s Skill) bool { return s.ID == id })
}

// skillPoints returns how many skill points a hero has at a level, spent or not.
func (p *progression) skillPoints(level int) int {
	return p.SkillPointsPerLevel * (level - 1)
}

// meets reports whether a hero with these points on its attributes and these ranks has what a skill needs.
func (p *progression) meets(skill int, spent, ranks []int) bool {
	for _, need := range p.skills[skill].Needs {
		if need.Skill != "" {
			if ranks[p.skill(need.Skill)] < need.Rank {
				return false
			}
		} else if i := p.attribute(need.Attribute); p.Attributes[i].Start+spent[i] < need.Value {
			return false
		}
	}
	return true
}

// neededPoints returns how many points on an attribute the learned skills need.
func (p *progression) neededPoints(attribute int, ranks []int) int {
	needed := 0
	for i, rank := range ranks {
		for _, need := range p.skills[i].Needs {
			if rank > 0 && need.Attribute == p.Attributes[attribute].ID {
				needed = max(needed, need.Value-p.Attributes[attribute].Start)
			}
		}
	}
	return needed
}

// neededRank returns the rank of a skill that the learned skills need.
func (p *progression) neededRank(skill int, ranks []int) int {
	needed := 0
	for i, rank := range ranks {
		for _, need := range p.skills[i].Needs {
			if rank > 0 && need.Skill == p.skills[skill].ID {
				needed = max(needed, need.Rank)
			}
		}
	}
	return needed
}

// freeSkillPoints returns how many skill points a hero has not spent.
func (a *Actor) freeSkillPoints() int {
	free := levels.skillPoints(levels.level(a.xp))
	for _, rank := range a.ranks {
		free -= rank
	}
	return free
}

// moveSkills does an action with skills now, as moveAttributes does one with attributes.
func (a *Actor) moveSkills(event *game_objects.GameEvent) {
	next := slices.Clone(a.ranks)
	target, _ := event.Data[dataTarget].(string)
	i := levels.skill(target)
	switch name := event.Data[dataAction]; {
	case name == actionResetSkills:
		clear(next)
	case name == actionLearn && i >= 0 && next[i] < levels.skills[i].LastRank && a.freeSkillPoints() > 0 && levels.meets(i, a.spent, a.ranks):
		next[i]++
	case name == actionUnlearn && i >= 0 && next[i] > levels.neededRank(i, a.ranks):
		next[i]--
	}
	a.setPoints(a.spent, next)
}

// skillsText returns the ranks of a hero as clients get them, such as "edge:1,vigor:2" (see pointsText).
func (a *Actor) skillsText() string {
	return pointsText(a.ranks, skillAt)
}

func skillAt(i int) string { return levels.skills[i].ID }
