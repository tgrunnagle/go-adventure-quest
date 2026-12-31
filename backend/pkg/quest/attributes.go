package quest

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go-ws-server/pkg/engine/game_objects"
)

// Attribute is a number of a hero that attribute points raise, each by 1, and that makes others of its numbers better.
type Attribute struct {
	// ID names the attribute in actions and states and in what is saved, and Name is for people
	ID   string `json:"attribute"`
	Name string `json:"name"`
	// Start is what it is without a point
	Start int `json:"start"`
	// PerPoint is what each point gives
	PerPoint PerPoint `json:"perPoint"`
}

// PerPoint is what a point of an attribute gives a hero.
type PerPoint struct {
	// AttackSet and DamagePercent are how much more damage it does with the weapons of that attack set, in percent of
	// theirs
	AttackSet     string `json:"attackSet"`
	DamagePercent int    `json:"damagePercent"`
	// Health and Stamina are added to its full health and its full stamina
	Health  int `json:"health"`
	Stamina int `json:"stamina"`
}

// attributeID is what an ID can be, so that the state of a hero can be read (see attributesText).
var attributeID = regexp.MustCompile(`^[a-z]+$`)

func (a Attribute) check(attackSets []string) error {
	give := a.PerPoint
	switch {
	case !attributeID.MatchString(a.ID):
		return errors.New("its ID must be of small letters")
	case a.Name == "":
		return errors.New("name must be given")
	case a.Start <= 0:
		return errors.New("start must be given and more than 0")
	case give.DamagePercent < 0 || give.Health < 0 || give.Stamina < 0:
		return errors.New("perPoint must have no number below 0")
	case give.DamagePercent+give.Health+give.Stamina == 0:
		return errors.New("perPoint must give something")
	case (give.AttackSet != "") != (give.DamagePercent > 0):
		return errors.New("perPoint must have both of attackSet and damagePercent, or neither")
	case give.AttackSet != "" && !slices.Contains(attackSets, give.AttackSet):
		return fmt.Errorf("no weapon has the attackSet %q", give.AttackSet)
	}
	return nil
}

// attribute returns the place of an attribute in the file, or -1 if there is no such one.
func (p progression) attribute(id string) int {
	return slices.IndexFunc(p.Attributes, func(a Attribute) bool { return a.ID == id })
}

// points returns how many attribute points a hero has at a level, spent or not.
func (p progression) points(level int) int {
	return p.PointsPerLevel * (level - 1)
}

// improve adds to the numbers of a hero what the points that it has spent on each attribute give, when it fights with
// a weapon of an attack set.
func (p progression) improve(n *numbers, spent []int, attackSet string) {
	percent := 100
	for i, points := range spent {
		give := p.Attributes[i].PerPoint
		n.maxHealth += points * give.Health
		n.maxStamina += points * give.Stamina
		if give.AttackSet == attackSet {
			percent += points * give.DamagePercent
		}
	}
	// To the nearest whole number, halves up
	n.damage = (n.damage*percent + 50) / 100
}

// freePoints returns how many attribute points a hero has not spent.
func (a *Actor) freePoints() int {
	free := levels.points(levels.level(a.xp))
	for _, points := range a.spent {
		free -= points
	}
	return free
}

// moveAttributes does an action with attributes now, whatever the hero does, or nothing if it cannot be done. Clients
// see it with the next tick, and it is saved then too (see noteMovedPoints).
func (a *Actor) moveAttributes(event *game_objects.GameEvent) {
	next := slices.Clone(a.spent)
	target, _ := event.Data[dataTarget].(string)
	i := levels.attribute(target)
	switch name := event.Data[dataAction]; {
	case name == actionResetAttributes:
		clear(next)
	case name == actionRaise && i >= 0 && a.freePoints() > 0:
		next[i]++
	case name == actionLower && i >= 0 && next[i] > 0:
		next[i]--
	}
	if slices.Equal(next, a.spent) {
		return
	}
	// What has come back until now came back to what was full then. The rest of the pause stays
	stamina, now := a.stamina(), a.clock.Now()
	a.spent = next
	full := a.numbers()
	a.health = min(a.health, full.maxHealth)
	a.staminaLeft = min(stamina, float64(full.maxStamina))
	if a.staminaBackFrom.Before(now) {
		a.staminaBackFrom = now
	}
	a.hasMovedPoints = true
}

// noteMovedPoints counts the points that a hero has moved as a change to save. Not each move does that, since a room saves
// after every input, and a client can send many between two ticks.
func (a *Actor) noteMovedPoints() {
	a.hasChanged = a.hasChanged || a.hasMovedPoints
	a.hasMovedPoints = false
}

// attributesText returns the points that a hero has spent as clients get them, such as "str:2,con:1": in the order of
// the file, and without attributes that have none. It is a text since states are compared, and encoded outside the lock.
func (a *Actor) attributesText() string {
	var parts []string
	for i, points := range a.spent {
		if points > 0 {
			parts = append(parts, levels.Attributes[i].ID+":"+strconv.Itoa(points))
		}
	}
	return strings.Join(parts, ",")
}
