package quest

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go-ws-server/pkg/engine"
)

// Active is what makes a skill an active one: an attack that a player starts, with the weapon that its hero has in
// hand, a taunt, which has no damage and works with any weapon, or a spell, which costs mana in place of stamina and does
// the same with any weapon. The attribute of its tree makes it better (see ActiveSavings and ActiveExtras).
type Active struct {
	// AttackSet is the attack set of the weapons that it works with, or empty for a taunt and a spell
	AttackSet string `json:"attackSet"`
	// Attack has the mechanic, the times and the numbers of the attack, but no damage
	Attack attackEntry `json:"attack"`
	// StaggerMs is how long it staggers whom it harms, or 0
	StaggerMs int `json:"staggerMs"`
	// SlowMs is how long it slows an enemy that it harms, or 0 (see slow.go)
	SlowMs int `json:"slowMs"`
	// Bolts is how many bolts a shot has, 0 for one, and BoltsApartRad the angle between two of them
	Bolts         int     `json:"bolts"`
	BoltsApartRad float64 `json:"boltsApartRad"`
	// GoesThrough is whether the bolts of a shot fly on through the enemies that they harm
	GoesThrough bool `json:"goesThrough"`
	// Stamina or, of a spell, Mana is what a use costs, and CooldownMs how long after its start it cannot start again
	Stamina    int `json:"stamina"`
	Mana       int `json:"mana"`
	CooldownMs int `json:"cooldownMs"`
	// DamagePercent is its damage at rank 1, in percent of that of the weapon, and DamagePercentPerRank is what each
	// further rank adds
	DamagePercent        int `json:"damagePercent"`
	DamagePercentPerRank int `json:"damagePercentPerRank"`
	// Damage is that of a spell at rank 1, whatever the weapon does, and DamagePerRank is what each further rank adds
	Damage        int `json:"damage"`
	DamagePerRank int `json:"damagePerRank"`
	// HealPerRank is what each further rank adds to the heal of a taunt
	HealPerRank int `json:"healPerRank"`
	// Synergy is what the ranks of another skill add, or nil
	Synergy  *Synergy     `json:"synergy"`
	PerPoint ActiveExtras `json:"perPoint"`
}

// Synergy is what each rank of a skill adds to the DamagePercent of another one, or to the Damage of a spell.
type Synergy struct {
	Skill                string `json:"skill"`
	DamagePercentPerRank int    `json:"damagePercentPerRank"`
	DamagePerRank        int    `json:"damagePerRank"`
}

// isSpell reports whether an active skill is a spell.
func (active *Active) isSpell() bool { return active.Mana > 0 }

// ActiveExtras is what each point on the attribute of its tree adds to the attack of an active skill.
type ActiveExtras struct {
	// ReachPx is for a sweep, BoltRangePx for a shot, and Heal and TauntRadiusPx for a taunt. Only whole points of health
	// count
	ReachPx       float64 `json:"reachPx"`
	BoltRangePx   float64 `json:"boltRangePx"`
	Heal          float64 `json:"heal"`
	TauntRadiusPx float64 `json:"tauntRadiusPx"`
	// DamagePercent is for a spell: how much more damage it does, in percent of what its ranks give
	DamagePercent int `json:"damagePercent"`
}

// ActiveSavings is how much shorter the cooldowns of all active skills of a tree are, and how much less they cost, for
// each point on its attribute, in percent.
type ActiveSavings struct {
	CooldownPercent float64 `json:"cooldownPercent"`
	CostPercent     float64 `json:"costPercent"`
}

// checkActive returns an error if an active skill makes no sense. The skill of its synergy has to be before it.
func (p *progression) checkActive(active *Active, attackSets []string) error {
	if (active.Stamina != 0) == (active.Mana != 0) {
		return errors.New("it must cost one of stamina and mana, more than 0")
	}
	if active.Attack.Mechanic == MechanicTaunt {
		return active.checkTaunt()
	}
	if active.Mana != 0 {
		if err := active.checkSpell(); err != nil {
			return err
		}
		return p.checkSynergy(active)
	}
	if !slices.Contains(attackSets, active.AttackSet) {
		return fmt.Errorf("no weapon has the attackSet %q", active.AttackSet)
	}
	// The client predicts that a hero stands in an attack
	if active.Attack.Mechanic == MechanicCharge {
		return errors.New("a hero has no charge")
	}
	if err := active.Attack.check(false); err != nil {
		return err
	}
	isShot := active.Attack.Mechanic == MechanicShot
	err := checkNumbers("active skill", []number{
		{"stamina", float64(active.Stamina), true}, {"cooldownMs", float64(active.CooldownMs), true},
		{"damagePercent", float64(active.DamagePercent), true}, {"damagePercentPerRank", float64(active.DamagePercentPerRank), true},
		{"damage", float64(active.Damage), false}, {"damagePerRank", float64(active.DamagePerRank), false},
		{"damagePercent in perPoint", float64(active.PerPoint.DamagePercent), false},
	})
	switch {
	case err != nil:
		return err
	case active.SlowMs < 0:
		return errors.New("slowMs must not be less than 0")
	case active.StaggerMs != 0 && millis(active.StaggerMs) < minRecovery:
		return fmt.Errorf("staggerMs must not be less than %d, or a parry could come after it", minRecovery.Milliseconds())
	case active.Bolts != 0 && (!isShot || active.Bolts < 2), (active.Bolts != 0) != (active.BoltsApartRad > 0), active.BoltsApartRad < 0:
		return errors.New("bolts must be more than 1, of a shot and with boltsApartRad, or left out")
	case active.GoesThrough && !isShot:
		return errors.New("only a shot can have goesThrough")
	case active.PerPoint.ReachPx < 0 || active.PerPoint.BoltRangePx < 0:
		return errors.New("perPoint must have no number below 0")
	case active.PerPoint.ReachPx > 0 && isShot, active.PerPoint.BoltRangePx > 0 && !isShot:
		return errors.New("perPoint must have reachPx only for a sweep and boltRangePx only for a shot")
	case active.HealPerRank != 0 || active.PerPoint.Heal != 0 || active.PerPoint.TauntRadiusPx != 0:
		return errors.New("only a taunt can have healPerRank, and heal and tauntRadiusPx in perPoint")
	}
	return p.checkSynergy(active)
}

// checkSynergy returns an error if the synergy of an active skill, if it has one, makes no sense.
func (p *progression) checkSynergy(active *Active) error {
	synergy := active.Synergy
	if synergy == nil {
		return nil
	}
	if p.skill(synergy.Skill) < 0 {
		return fmt.Errorf("its synergy is with the skill %q, which is not before it", synergy.Skill)
	}
	return checkNumbers("synergy of this skill", []number{
		{"damagePercentPerRank", float64(synergy.DamagePercentPerRank), !active.isSpell()},
		{"damagePerRank", float64(synergy.DamagePerRank), active.isSpell()},
	})
}

// checkTaunt returns an error if an active skill that is a taunt makes no sense.
func (active *Active) checkTaunt() error {
	if err := active.Attack.checkTaunt(); err != nil {
		return err
	}
	err := checkNumbers("taunt", []number{
		{"stamina", float64(active.Stamina), true}, {"cooldownMs", float64(active.CooldownMs), true},
		{"healPerRank", float64(active.HealPerRank), true},
		{"damagePercent", float64(active.DamagePercent), false}, {"damagePercentPerRank", float64(active.DamagePercentPerRank), false},
		{"staggerMs", float64(active.StaggerMs), false}, {"slowMs", float64(active.SlowMs), false}, {"bolts", float64(active.Bolts), false}, {"boltsApartRad", active.BoltsApartRad, false},
		{"reachPx", active.PerPoint.ReachPx, false}, {"boltRangePx", active.PerPoint.BoltRangePx, false},
		{"damage", float64(active.Damage), false}, {"damagePerRank", float64(active.DamagePerRank), false},
		{"damagePercent in perPoint", float64(active.PerPoint.DamagePercent), false},
	})
	switch {
	case err != nil:
		return err
	case active.AttackSet != "" || active.Synergy != nil || active.GoesThrough:
		return errors.New("a taunt has no attackSet, as it works with any weapon, no synergy and no goesThrough")
	case active.PerPoint.Heal < 0 || active.PerPoint.TauntRadiusPx < 0:
		return errors.New("perPoint must have no number below 0")
	}
	return nil
}

// checkSpell returns an error if an active skill that is a spell makes no sense.
func (active *Active) checkSpell() error {
	if err := active.Attack.checkSpell(); err != nil {
		return err
	}
	err := checkNumbers("spell", []number{
		{"mana", float64(active.Mana), true}, {"cooldownMs", float64(active.CooldownMs), true},
		{"damage", float64(active.Damage), true}, {"damagePerRank", float64(active.DamagePerRank), true},
		{"damagePercent in perPoint", float64(active.PerPoint.DamagePercent), true},
		{"damagePercent", float64(active.DamagePercent), false}, {"damagePercentPerRank", float64(active.DamagePercentPerRank), false},
		{"healPerRank", float64(active.HealPerRank), false},
		{"staggerMs", float64(active.StaggerMs), false}, {"bolts", float64(active.Bolts), false}, {"boltsApartRad", active.BoltsApartRad, false},
		{"reachPx", active.PerPoint.ReachPx, false}, {"boltRangePx", active.PerPoint.BoltRangePx, false},
		{"heal", active.PerPoint.Heal, false}, {"tauntRadiusPx", active.PerPoint.TauntRadiusPx, false},
	})
	if err != nil {
		return err
	}
	switch {
	case active.SlowMs < 0:
		return errors.New("slowMs must not be less than 0")
	case active.AttackSet != "":
		return errors.New("a spell has no attackSet, as it works with any weapon")
	case active.GoesThrough && (active.Attack.Mechanic != MechanicShot || active.Attack.ExplosionRadiusPx > 0):
		return errors.New("only a shot that does not explode can have goesThrough")
	}
	return nil
}

// checkActivePerPoint returns an error if points on an attribute could make a cooldown or a cost nothing.
func (p *progression) checkActivePerPoint() error {
	most := float64(p.points(p.LastLevel))
	for name, percent := range map[string]float64{
		"cooldownPercent": p.ActivePerPoint.CooldownPercent, "costPercent": p.ActivePerPoint.CostPercent,
	} {
		if percent < 0 || percent*most >= 100 {
			return fmt.Errorf("activePerPoint: %s must be from 0 on, and less than 100 for all points together", name)
		}
	}
	return nil
}

// skillUse is one use of an active skill.
type skillUse struct {
	attack Attack
	// damagePercent is the damage in percent of what the weapon draws, as the attack does not have it. It is 0 for a spell, whose
	// damage is in the attack, and for a skill that harms nobody
	damagePercent int
	// cost is what it costs: mana for a spell, and else stamina
	cost     float64
	cooldown time.Duration
}

// attack returns the attack of the entry, with all but its damage.
func (active *Active) attack(skillID string) Attack {
	attack := active.Attack.attack()
	attack.Skill, attack.Stagger, attack.Slow = skillID, millis(active.StaggerMs), millis(active.SlowMs)
	attack.Bolts, attack.BoltsApartRad, attack.GoesThrough = active.Bolts, active.BoltsApartRad, active.GoesThrough
	return attack
}

// follow adds to the attack of an active skill what the strike of the weapon in hand has more than that of its attack set,
// or takes away what it has less. A half arc is at most a half turn.
func (attack *Attack) follow(weapon *Weapon) {
	own, ofSet := weapon.Primary, weapon.SetPrimary
	attack.Windup += own.Windup - ofSet.Windup
	attack.Recovery += own.Recovery - ofSet.Recovery
	attack.ReachPx += own.ReachPx - ofSet.ReachPx
	attack.BoltRangePx += own.BoltRangePx - ofSet.BoltRangePx
	attack.HalfArcRad = min(math.Pi, attack.HalfArcRad+own.HalfArcRad-ofSet.HalfArcRad)
}

// worksWith reports whether an active skill works with a weapon.
func (active *Active) worksWith(weapon *Weapon) bool {
	return active.AttackSet == "" || active.AttackSet == weapon.AttackSet
}

// use returns the numbers of an active skill of a hero that has learned it, as they are now with a weapon that it works
// with. As those in numbers, the rules read them nowhere else.
func (a *Actor) use(skill int, weapon *Weapon) skillUse {
	active, points := levels.skills[skill].Active, a.spent[levels.attributeOf[skill]]
	attack := active.attack(levels.skills[skill].ID)
	cost, damagePercent := active.Stamina, 0
	if active.isSpell() {
		cost = active.Mana
		damage := active.Damage + (a.ranks[skill]-1)*active.DamagePerRank
		if synergy := active.Synergy; synergy != nil {
			damage += a.ranks[levels.skill(synergy.Skill)] * synergy.DamagePerRank
		}
		percent := 100 + points*active.PerPoint.DamagePercent
		for i, rank := range a.ranks {
			if levels.treeOf[i] == levels.treeOf[skill] {
				percent += rank * levels.skills[i].PerRank.SpellPercent
			}
		}
		attack.Damage = percentOf(damage, percent)
	} else {
		percent := active.DamagePercent + (a.ranks[skill]-1)*active.DamagePercentPerRank
		if synergy := active.Synergy; synergy != nil {
			percent += a.ranks[levels.skill(synergy.Skill)] * synergy.DamagePercentPerRank
		}
		damagePercent = percent
	}
	if attack.Slow > 0 {
		for i, rank := range a.ranks {
			attack.Slow += time.Duration(rank) * millis(levels.skills[i].PerRank.SlowMs)
		}
	}
	if active.AttackSet != "" {
		attack.follow(weapon)
	}
	attack.ReachPx += float64(points) * active.PerPoint.ReachPx
	attack.BoltRangePx += float64(points) * active.PerPoint.BoltRangePx
	attack.Heal += (a.ranks[skill]-1)*active.HealPerRank + int(float64(points)*active.PerPoint.Heal)
	attack.TauntRadiusPx += float64(points) * active.PerPoint.TauntRadiusPx
	lessBy := func(percent float64) float64 { return (100 - float64(points)*percent) / 100 }
	return skillUse{
		attack:        attack,
		damagePercent: damagePercent,
		cost:          float64(cost) * lessBy(levels.ActivePerPoint.CostPercent),
		cooldown:      time.Duration(math.Round(float64(millis(active.CooldownMs)) * lessBy(levels.ActivePerPoint.CooldownPercent))),
	}
}

// canUse reports whether a hero can start an active skill now, stamina and mana aside: it has learned it, holds a
// weapon for it, if it needs one, and its cooldown is over.
func (a *Actor) canUse(skill int) bool {
	return a.ranks[skill] > 0 && levels.skills[skill].Active.worksWith(a.weapon()) &&
		!a.clock.Now().Before(a.cooldowns[skill])
}

// coolDown starts the cooldown of a skill, and forgets those that are over (see cooldownsText).
func (a *Actor) coolDown(skill int, d time.Duration) {
	now := a.clock.Now()
	if a.cooldowns == nil {
		a.cooldowns = make(map[int]time.Time)
	}
	for i, end := range a.cooldowns {
		if !now.Before(end) {
			delete(a.cooldowns, i)
		}
	}
	a.cooldowns[skill] = now.Add(d)
}

// cooldownsText returns when the cooldowns of a hero end, in milliseconds of the sim clock and in the order of the file,
// as clients get them, such as "bash:1234,heavy:5678". It changes only as a skill starts, so one that is over since then
// is still in it.
func (a *Actor) cooldownsText() string {
	var parts []string
	for i := range levels.skills {
		if end, exists := a.cooldowns[i]; exists {
			parts = append(parts, levels.skills[i].ID+":"+strconv.FormatInt(end.UnixMilli(), 10))
		}
	}
	return strings.Join(parts, ",")
}

// usedSkill returns the ID of the active skill whose attack a hero is in, or "".
func (a *Actor) usedSkill() string {
	if a.swing() == "" {
		return ""
	}
	return a.attack().Skill
}

// cooldownsLeft is how long cooldowns of a hero still last, by the places of their skills in the file.
type cooldownsLeft map[int]time.Duration

// cooldownsLeft returns how long those of a hero that run still last, for another room or a later join.
func (a *Actor) cooldownsLeft() cooldownsLeft {
	now := a.clock.Now()
	left := make(cooldownsLeft)
	for skill, end := range a.cooldowns {
		if now.Before(end) {
			left[skill] = end.Sub(now)
		}
	}
	return left
}

// goOnCoolingDown gives a new hero the cooldowns that it had some time ago, but those that have ended since.
func (a *Actor) goOnCoolingDown(left cooldownsLeft, ago time.Duration) {
	a.cooldowns = make(map[int]time.Time)
	for skill, d := range left {
		if d > ago {
			a.cooldowns[skill] = a.clock.Now().Add(d - ago)
		}
	}
}

// keepsake returns what the world keeps of them for the next join of the player, or nil if none runs.
func (left cooldownsLeft) keepsake() *engine.Keepsake {
	if len(left) == 0 {
		return nil
	}
	var longest time.Duration
	for _, d := range left {
		longest = max(longest, d)
	}
	return &engine.Keepsake{What: left, For: longest}
}
