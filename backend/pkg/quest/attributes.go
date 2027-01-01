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
	// Health, Stamina and Mana are added to its full health, its full stamina and its full mana
	Health  int `json:"health"`
	Stamina int `json:"stamina"`
	Mana    int `json:"mana"`
}

// pointsID is what the ID of an attribute or a skill can be, so that the state of a hero can be read (see pointsText).
var pointsID = regexp.MustCompile(`^[a-z]+$`)

func (a Attribute) check(attackSets []string) error {
	give := a.PerPoint
	switch {
	case !pointsID.MatchString(a.ID):
		return errors.New("its ID must be of small letters")
	case a.Name == "":
		return errors.New("name must be given")
	case a.Start <= 0:
		return errors.New("start must be given and more than 0")
	case give.DamagePercent < 0 || give.Health < 0 || give.Stamina < 0 || give.Mana < 0:
		return errors.New("perPoint must have no number below 0")
	case give.DamagePercent+give.Health+give.Stamina+give.Mana == 0:
		return errors.New("perPoint must give something")
	case (give.AttackSet != "") != (give.DamagePercent > 0):
		return errors.New("perPoint must have both of attackSet and damagePercent, or neither")
	case give.AttackSet != "" && !slices.Contains(attackSets, give.AttackSet):
		return fmt.Errorf("no weapon has the attackSet %q", give.AttackSet)
	}
	return nil
}

// attribute returns the place of an attribute in the file, or -1 if there is no such one.
func (p *progression) attribute(id string) int {
	return slices.IndexFunc(p.Attributes, func(a Attribute) bool { return a.ID == id })
}

// points returns how many attribute points a hero has at a level, spent or not.
func (p *progression) points(level int) int {
	return p.PointsPerLevel * (level - 1)
}

// improve adds to the numbers of a hero what the points that it has spent on each attribute and the ranks of its skills
// give, when it fights with a weapon of an attack set.
func (p *progression) improve(n *numbers, spent, ranks []int, attackSet string) {
	percent, health, stamina, guardStamina, manaBack := 100, 100, 100, 100, 100
	for i, points := range spent {
		give := p.Attributes[i].PerPoint
		n.maxHealth += points * give.Health
		n.maxStamina += points * give.Stamina
		n.maxMana += points * give.Mana
		if give.AttackSet == attackSet {
			percent += points * give.DamagePercent
		}
	}
	for i, rank := range ranks {
		give := p.skills[i].PerRank
		health += rank * give.HealthPercent
		stamina += rank * give.StaminaPercent
		guardStamina -= rank * give.GuardStaminaPercent
		manaBack += rank * give.ManaBackPercent
		if give.AttackSet == attackSet {
			percent += rank * give.DamagePercent
		}
	}
	n.damagePercent = percent
	n.damage = percentOf(n.damage, percent)
	n.maxHealth, n.maxStamina = percentOf(n.maxHealth, health), percentOf(n.maxStamina, stamina)
	n.staminaPerDamage = n.staminaPerDamage * float64(max(0, guardStamina)) / 100
	n.manaPerSec = float64(n.maxMana) * p.Mana.PercentPerSec / 100 * float64(manaBack) / 100
}

// percentOf returns so many percent of a number, to the nearest whole number, halves up.
func percentOf(number, percent int) int {
	return (number*percent + 50) / 100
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
// see it with the next tick, and it is saved then too (see noteMovedPoints). What a learned skill needs stays.
func (a *Actor) moveAttributes(event *game_objects.GameEvent) {
	next := slices.Clone(a.spent)
	target, _ := event.Data[dataTarget].(string)
	i := levels.attribute(target)
	switch name := event.Data[dataAction]; {
	case name == actionResetAttributes:
		for i := range next {
			next[i] = levels.neededPoints(i, a.ranks)
		}
	case name == actionRaise && i >= 0 && a.freePoints() > 0:
		next[i]++
	case name == actionLower && i >= 0 && next[i] > levels.neededPoints(i, a.ranks):
		next[i]--
	}
	a.setPoints(next, a.ranks)
}

// setPoints gives a hero other points on its attributes and other ranks, and a slot to what it has learned anew. That
// gives it no health, no stamina and no mana, and takes what is over once less of them is full.
func (a *Actor) setPoints(spent, ranks []int) {
	if slices.Equal(spent, a.spent) && slices.Equal(ranks, a.ranks) {
		return
	}
	// What has come back until now came back to what was full then, and mana as fast as it did then. The rest of the pause
	// stays
	stamina, mana, now := a.stamina(), a.mana(), a.clock.Now()
	before := a.ranks
	a.spent, a.ranks = spent, ranks
	a.fillSlots(before)
	full := a.numbers()
	a.health = min(a.health, full.maxHealth)
	a.staminaLeft = min(stamina, float64(full.maxStamina))
	if a.staminaBackFrom.Before(now) {
		a.staminaBackFrom = now
	}
	a.setMana(mana)
	a.hasMovedPoints = true
}

// noteMovedPoints counts the points of both kinds that a hero has moved, and its slots, as a change to save. Not each
// move does that, since a room saves after every input, and a client can send many between two ticks.
func (a *Actor) noteMovedPoints() {
	a.hasChanged = a.hasChanged || a.hasMovedPoints
	a.hasMovedPoints = false
}

// attributesText returns the points that a hero has spent as clients get them, such as "str:2,con:1" (see pointsText).
func (a *Actor) attributesText() string {
	return pointsText(a.spent, attributeAt)
}

func attributeAt(i int) string { return levels.Attributes[i].ID }

// pointsText returns points by their places in the file as one text: in that order, and without those that are 0. idAt
// returns the ID at a place. It is a text since states are compared, and encoded outside the lock.
func pointsText(points []int, idAt func(int) string) string {
	var parts []string
	for i, n := range points {
		if n > 0 {
			parts = append(parts, idAt(i)+":"+strconv.Itoa(n))
		}
	}
	return strings.Join(parts, ",")
}
