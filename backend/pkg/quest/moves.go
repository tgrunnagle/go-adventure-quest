package quest

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go-ws-server/pkg/engine/types"
)

// Moves are the numbers by which a hero moves, for a client that shows what the inputs of its player do before the
// server has answered.
type Moves struct {
	SpeedPxPerSec      float64   `json:"speedPxPerSec"`
	GuardSpeedPxPerSec float64   `json:"guardSpeedPxPerSec"`
	Roll               RollMoves `json:"roll"`
	// AttackSets has the times of the attack of each attack set by its name in items.json, and Skills those of each
	// active skill by its ID. Only a page that was open over the release that brought StateTimes reads them: a weapon can
	// have other times than its set (see timesText)
	AttackSets map[string]AttackMoves `json:"attackSets"`
	Skills     map[string]AttackMoves `json:"skills"`
	// PressMs is how long the press of an attack, a skill or a roll waits until it can begin
	PressMs int64 `json:"pressMs"`
	// MaxDelayMs is how long before its arrival a press can count from, by its seen time
	MaxDelayMs int64 `json:"maxDelayMs"`
}

// RollMoves are the numbers of a roll.
type RollMoves struct {
	SpeedPxPerSec float64 `json:"speedPxPerSec"`
	MovingMs      int64   `json:"movingMs"`
	RecoveryMs    int64   `json:"recoveryMs"`
}

// AttackMoves are the times of an attack, in which a hero stands still.
type AttackMoves struct {
	WindupMs   int64 `json:"windupMs"`
	RecoveryMs int64 `json:"recoveryMs"`
}

// heroMoves are the moves of every hero. Nothing changes them.
var heroMoves = movesOf(Hero, heroWeapons, levels.skills)

func movesOf(hero Kind, weapons []*Weapon, skills []Skill) Moves {
	moves := Moves{
		SpeedPxPerSec: hero.SpeedPxPerSec, GuardSpeedPxPerSec: hero.Guard.SpeedPxPerSec,
		Roll: RollMoves{
			SpeedPxPerSec: hero.Roll.SpeedPxPerSec, MovingMs: hero.Roll.Moving.Milliseconds(), RecoveryMs: hero.Roll.Recovery.Milliseconds(),
		},
		AttackSets: make(map[string]AttackMoves), Skills: make(map[string]AttackMoves), PressMs: pressBuffer.Milliseconds(), MaxDelayMs: maxDelay.Milliseconds(),
	}
	for _, weapon := range weapons {
		moves.AttackSets[weapon.AttackSet] = AttackMoves{
			WindupMs: weapon.SetPrimary.Windup.Milliseconds(), RecoveryMs: weapon.SetPrimary.Recovery.Milliseconds(),
		}
	}
	for _, skill := range skills {
		if skill.Active != nil {
			moves.Skills[skill.ID] = AttackMoves{WindupMs: int64(skill.Active.Attack.WindupMs), RecoveryMs: int64(skill.Active.Attack.RecoveryMs)}
		}
	}
	return moves
}

// timesText returns how long the attacks of a hero take now, with each weapon that it holds among the items of its room,
// and with each of its active skills that works with that weapon, as clients get them. An example is
// "sword:140:260,sword+bash:300:400:3940", in the order of the data files: the wind-up, the recovery, and the cooldown
// of a skill that would start now, in milliseconds.
func (a *Actor) timesText(items []*Item) string {
	var parts []string
	for _, weapon := range heroWeapons {
		if weapon != defaultWeapon {
			held := slices.IndexFunc(items, func(item *Item) bool { return item.holder == a && item.weapon.ID == weapon.ID })
			if held < 0 {
				continue
			}
			weapon = items[held].weapon
		}
		parts = append(parts, fmt.Sprintf("%s:%d:%d", weapon.ID, weapon.Primary.Windup.Milliseconds(), weapon.Primary.Recovery.Milliseconds()))
		for i, rank := range a.ranks {
			if active := levels.skills[i].Active; rank == 0 || active == nil || !active.worksWith(weapon) {
				continue
			}
			use := a.use(i, weapon)
			parts = append(parts, fmt.Sprintf("%s+%s:%d:%d:%d", weapon.ID, levels.skills[i].ID,
				use.attack.Windup.Milliseconds(), use.attack.Recovery.Milliseconds(), use.cooldown.Milliseconds()))
		}
	}
	return strings.Join(parts, ",")
}

// inputAck is what the player of a hero is told of its numbered inputs.
type inputAck struct {
	// arrived is the highest number so far, and shown the one that clients get since the tick at shownAtMs
	arrived, shown types.InputNumber
	shownAtMs      int64
}

// acknowledge tells the player of a hero, from this tick on, of the inputs that have arrived before it.
func (a *Actor) acknowledge() {
	if a.ack.shown != a.ack.arrived {
		a.ack.shown, a.ack.shownAtMs = a.ack.arrived, a.clock.Now().UnixMilli()
	}
}

// endMs returns when what the actor does ends, in milliseconds of the sim clock, or 0 if it does nothing or charges, which ends
// at a wall.
func (a *Actor) endMs() int64 {
	if a.doing == "" || a.doing == SwingStrike {
		return 0
	}
	return a.doingUntil.UnixMilli()
}

// partMs returns how long the part of an attack or a roll that the actor is in takes in all, in milliseconds, or 0 without one,
// in a charge, and in a stagger, which can be cut or made longer. An attack keeps the times that it began with (see begin).
func (a *Actor) partMs() int64 {
	var d time.Duration
	switch a.doing {
	case SwingWindup:
		d = a.attack().Windup
	case SwingRecovery:
		d = a.attack().Recovery
	case ActRoll:
		d = a.kind.Roll.Moving
	case ActRecover:
		d = a.kind.Roll.Recovery
	}
	return d.Milliseconds()
}

// waiting returns the number of the press that waits, or 0 if there is none or if it will be forgotten before the
// hero is free, before the cooldown of its skill is over, or before it has the mana for its spell.
func (a *Actor) waiting() types.InputNumber {
	if a.pressed == nil {
		return 0
	}
	freeAt := a.clock.Now()
	switch a.doing {
	case SwingWindup:
		freeAt = a.doingUntil.Add(a.attack().Recovery)
	case ActRoll:
		freeAt = a.doingUntil.Add(a.kind.Roll.Recovery)
	case SwingRecovery, ActRecover, ActStagger:
		freeAt = a.doingUntil
	}
	if a.pressed.isSkill {
		canFrom := []time.Time{a.cooldowns[a.pressed.skill]}
		if levels.skills[a.pressed.skill].Active.isSpell() {
			canFrom = append(canFrom, a.manaFrom(a.use(a.pressed.skill, a.weapon()).cost))
		}
		for _, at := range canFrom {
			if at.After(freeAt) {
				freeAt = at
			}
		}
	}
	if freeAt.Sub(a.pressed.at) > pressBuffer {
		return 0
	}
	return a.pressed.number
}

// forgetNumbers lets the numbers of the inputs of a hero begin anew, and tells its player at once: the first update
// after a rejoin must not have those of the connection before.
func (a *Actor) forgetNumbers() {
	a.ack = inputAck{}
	if a.pressed != nil {
		a.pressed.number = 0
	}
	a.SetStates(map[string]interface{}{StateAck: a.ack.shown, StateAckMs: a.ack.shownAtMs, StateWait: a.waiting()})
}
