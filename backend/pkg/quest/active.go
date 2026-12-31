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
// hand. The attribute of its tree makes it better (see ActivePerPoint and PerActivePoint).
type Active struct {
	// AttackSet is the attack set of the weapons that it works with
	AttackSet string `json:"attackSet"`
	// Attack has the mechanic, the times and the numbers of the attack, but no damage
	Attack attackEntry `json:"attack"`
	// StaggerMs is how long it staggers whom it harms, or 0
	StaggerMs int `json:"staggerMs"`
	// Bolts is how many bolts a shot has, 0 for one, and BoltsApartRad the angle between two of them
	Bolts         int     `json:"bolts"`
	BoltsApartRad float64 `json:"boltsApartRad"`
	// Stamina is what a use costs, and CooldownMs how long after its start it cannot start again
	Stamina    int `json:"stamina"`
	CooldownMs int `json:"cooldownMs"`
	// DamagePercent is its damage at rank 1, in percent of that of the weapon, and DamagePercentPerRank is what each
	// further rank adds
	DamagePercent        int `json:"damagePercent"`
	DamagePercentPerRank int `json:"damagePercentPerRank"`
	// Synergy is what the ranks of another skill add, or nil
	Synergy  *Synergy       `json:"synergy"`
	PerPoint PerActivePoint `json:"perPoint"`
}

// Synergy is what each rank of a skill adds to the DamagePercent of another one.
type Synergy struct {
	Skill                string `json:"skill"`
	DamagePercentPerRank int    `json:"damagePercentPerRank"`
}

// PerActivePoint is what each point on the attribute of its tree adds to the attack of an active skill.
type PerActivePoint struct {
	// ReachPx is for a sweep, and BoltRangePx for a shot
	ReachPx     float64 `json:"reachPx"`
	BoltRangePx float64 `json:"boltRangePx"`
}

// ActivePerPoint is how much shorter the cooldowns of all active skills of a tree are, and how much less they cost, for
// each point on its attribute, in percent.
type ActivePerPoint struct {
	CooldownPercent float64 `json:"cooldownPercent"`
	StaminaPercent  float64 `json:"staminaPercent"`
}

// checkActive returns an error if an active skill makes no sense. The skill of its synergy has to be before it.
func (p *progression) checkActive(active *Active, attackSets []string) error {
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
	})
	switch {
	case err != nil:
		return err
	case active.StaggerMs != 0 && millis(active.StaggerMs) < minRecovery:
		return fmt.Errorf("staggerMs must not be less than %d, or a parry could come after it", minRecovery.Milliseconds())
	case active.Bolts != 0 && (!isShot || active.Bolts < 2), (active.Bolts != 0) != (active.BoltsApartRad > 0), active.BoltsApartRad < 0:
		return errors.New("bolts must be more than 1, of a shot and with boltsApartRad, or left out")
	case active.PerPoint.ReachPx < 0 || active.PerPoint.BoltRangePx < 0:
		return errors.New("perPoint must have no number below 0")
	case active.PerPoint.ReachPx > 0 && isShot, active.PerPoint.BoltRangePx > 0 && !isShot:
		return errors.New("perPoint must have reachPx only for a sweep and boltRangePx only for a shot")
	}
	if synergy := active.Synergy; synergy != nil {
		if p.skill(synergy.Skill) < 0 {
			return fmt.Errorf("its synergy is with the skill %q, which is not before it", synergy.Skill)
		}
		if synergy.DamagePercentPerRank <= 0 {
			return errors.New("the damagePercentPerRank of its synergy must be given and more than 0")
		}
	}
	return nil
}

// checkActivePerPoint returns an error if points on an attribute could make a cooldown or a cost nothing.
func (p *progression) checkActivePerPoint() error {
	most := float64(p.points(p.LastLevel))
	for name, percent := range map[string]float64{
		"cooldownPercent": p.ActivePerPoint.CooldownPercent, "staminaPercent": p.ActivePerPoint.StaminaPercent,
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
	// stamina is what it costs
	stamina  float64
	cooldown time.Duration
}

// attack returns the attack of the entry, with all but its damage.
func (active *Active) attack(skillID string) Attack {
	attack := active.Attack.attack()
	attack.Skill, attack.Stagger = skillID, millis(active.StaggerMs)
	attack.Bolts, attack.BoltsApartRad = active.Bolts, active.BoltsApartRad
	return attack
}

// use returns the numbers of an active skill of a hero that has learned it, as they are now. As those in numbers, the
// rules read them nowhere else.
func (a *Actor) use(skill int) skillUse {
	active, points := levels.skills[skill].Active, a.spent[levels.attributeOf[skill]]
	percent := active.DamagePercent + (a.ranks[skill]-1)*active.DamagePercentPerRank
	if synergy := active.Synergy; synergy != nil {
		percent += a.ranks[levels.skill(synergy.Skill)] * synergy.DamagePercentPerRank
	}
	attack := active.attack(levels.skills[skill].ID)
	// Rounded once, as in percentOf
	attack.Damage = (a.weapon().Primary.Damage*a.numbers().damagePercent*percent + 5000) / 10000
	attack.ReachPx += float64(points) * active.PerPoint.ReachPx
	attack.BoltRangePx += float64(points) * active.PerPoint.BoltRangePx
	left := func(percent float64) float64 { return (100 - float64(points)*percent) / 100 }
	return skillUse{
		attack:   attack,
		stamina:  float64(active.Stamina) * left(levels.ActivePerPoint.StaminaPercent),
		cooldown: time.Duration(math.Round(float64(millis(active.CooldownMs)) * left(levels.ActivePerPoint.CooldownPercent))),
	}
}

// canUse reports whether a hero can start an active skill now, stamina aside: it has learned it, holds a weapon for it,
// and its cooldown is over.
func (a *Actor) canUse(skill int) bool {
	return a.ranks[skill] > 0 && a.weapon().AttackSet == levels.skills[skill].Active.AttackSet &&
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

// keepCooldowns remembers the cooldowns of a hero that leaves the room, for when it comes back. It forgets those of others
// that are over.
func (r *rules) keepCooldowns(hero *Actor) {
	now := r.room.Clock().Now()
	for owner, cooldowns := range r.cooldowns {
		if !anyRuns(cooldowns, now) {
			delete(r.cooldowns, owner)
		}
	}
	if !anyRuns(hero.cooldowns, now) {
		return
	}
	if r.cooldowns == nil {
		r.cooldowns = make(map[engine.Owner]map[int]time.Time)
	}
	r.cooldowns[hero.owner()] = hero.cooldowns
}

func anyRuns(cooldowns map[int]time.Time, now time.Time) bool {
	for _, end := range cooldowns {
		if now.Before(end) {
			return true
		}
	}
	return false
}
