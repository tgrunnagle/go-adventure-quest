package quest

import (
	"bytes"
	_ "embed" // for kinds.json
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Mechanic is how the blow of an attack reaches others.
type Mechanic string

const (
	// MechanicSweep hits everyone whose circle touches the sector in front of the attacker, at once (see strikesFrom)
	MechanicSweep Mechanic = "sweep"
	// MechanicShot sends a Bolt
	MechanicShot Mechanic = "shot"
	// MechanicCharge moves the attacker straight on, into everyone in its way
	MechanicCharge Mechanic = "charge"
	// MechanicTaunt does no harm: it heals the hero and makes it the target of the enemies around it. Only an active skill
	// can have it (see challenge.go)
	MechanicTaunt Mechanic = "taunt"
	// MechanicChain strikes the nearest enemy ahead, and from there others, one after the other, in one tick. Only a spell
	// can have it (see chain.go)
	MechanicChain Mechanic = "chain"
)

// Kind is what the actors of a kind have in common.
type Kind struct {
	// ID names the kind in the state of an enemy, and Name in the kill feed
	ID, Name   string
	ObjectType string
	Faction    Faction
	// Cell is the character of a map's layout where an enemy of the kind has its home
	Cell      byte
	MaxHealth int
	RadiusPx  float64
	// SpeedPxPerSec is how fast it walks
	SpeedPxPerSec float64
	// ScriptOnly is whether no inputs can control an enemy of the kind. It has a script of its own (see
	// scripts)
	ScriptOnly bool
	// Attack is that of an enemy. A hero has the one of its Weapon, and a boss those of its Boss
	Attack Attack
	// Boss is what only a boss has, and is nil for all others
	Boss *Boss
	// Pause is how long an enemy waits after the end of an attack, or after it became engaged, until its next
	// wind-up can begin
	Pause time.Duration
	// Stamina is that of a hero, or of an enemy with a guard. Other enemies have none
	Stamina Stamina
	// Roll is that of a hero. An enemy does not roll
	Roll Roll
	// Guard is that of a hero, or of an enemy that has one, whose guard blocks but never parries
	Guard Guard
	// Respawn is how long it is dead
	Respawn time.Duration
	// XP is the experience that the death of an enemy gives. A hero gives none
	XP int
}

// Boss is what the kind of a boss has besides: several attacks, of which its script chooses (see boss.go). It never
// changes.
type Boss struct {
	Attacks []Attack
	// LowHealthPause is its Pause at half its health or less
	LowHealthPause time.Duration
	// Leaves is the ID of the weapon that it leaves where it dies the first time in a world
	Leaves string
}

// Attack is a blow at the actors of the other faction. Its direction is that of the actor when the
// wind-up began.
type Attack struct {
	Mechanic Mechanic
	Damage   int
	// Windup is the time before the blow falls, and Recovery the time after it until the actor can
	// do something else. It stands still in both
	Windup, Recovery time.Duration

	// Of a sweep. ReachPx is how far it reaches from the edge of the actor, and HalfArcRad how far to
	// either side of its direction, which a chain has too, for the first that it strikes
	ReachPx, HalfArcRad float64

	// Of a shot. BoltRangePx is how far the bolt flies
	BoltRadiusPx, BoltSpeedPxPerSec, BoltRangePx float64
	// BoltHeightPx is how high over the ground its bolts are drawn, or 0 for boltHeightPx. It decides nothing
	BoltHeightPx float64
	// ExplosionRadiusPx is how far from where the bolt ends it explodes, which only that of a spell can, or 0
	ExplosionRadiusPx float64

	// Of a chain. ChainFirstPx is how far away the first that it strikes can be, ChainNextPx how far the next from the one
	// before, and ChainStrikes how many it strikes at most
	ChainFirstPx, ChainNextPx float64
	ChainStrikes              int

	// Of a charge
	ChargeSpeedPxPerSec float64
	ChargeTime          time.Duration

	// Of an active skill of a hero (see active.go). Skill is its ID. Stagger is how long it staggers whom it harms, or 0,
	// and Slow how long it slows an enemy that it harms, or 0 (see slow.go).
	// Bolts is how many bolts a shot has, 0 for one, and BoltsApartRad the angle between two of them. GoesThrough is whether
	// its bolts fly on through whom they harm
	Skill         string
	Stagger       time.Duration
	Slow          time.Duration
	Bolts         int
	BoltsApartRad float64
	GoesThrough   bool

	// Of a taunt. Heal is how much health it gives, TauntRadiusPx how far away it taunts enemies, and TauntFor how long a
	// taunted one follows its script, whatever its inputs say
	Heal          int
	TauntRadiusPx float64
	TauntFor      time.Duration

	// How the script uses a shot or a charge. StartPx is from how far away it attacks, and KeepAwayPx
	// how near it lets its target come, 0 for as near as it likes. A sweep has neither: the script
	// attacks from inside its ReachPx. MinStartPx is how far away its target has to be at least, which only an
	// attack of a boss can have
	StartPx, KeepAwayPx, MinStartPx float64
}

// ChargePx is how far a charge goes when no wall ends it.
func (a Attack) ChargePx() float64 {
	return a.ChargeSpeedPxPerSec * a.ChargeTime.Seconds()
}

//go:embed kinds.json
var kindsFile []byte

// Hero is what players play, and enemyKinds are the enemies, in the order of the file.
var Hero, enemyKinds = mustParseKinds(kindsFile)

func mustParseKinds(file []byte) (Kind, []Kind) {
	hero, enemies, err := parseKinds(file)
	if err != nil {
		panic(err) // The file is part of the build, and TestKinds_DataFile reads it
	}
	return hero, enemies
}

// kindEntry is a kind in the data file.
type kindEntry struct {
	Kind          string      `json:"kind"`
	Name          string      `json:"name"`
	Cell          string      `json:"cell"`
	MaxHealth     int         `json:"maxHealth"`
	RadiusPx      float64     `json:"radiusPx"`
	SpeedPxPerSec float64     `json:"speedPxPerSec"`
	RespawnMs     int         `json:"respawnMs"`
	XP            int         `json:"xp"`
	ScriptOnly    bool        `json:"scriptOnly"`
	PauseMs       int         `json:"pauseMs"`
	Attack        attackEntry `json:"attack"`
	// Attacks, LowHealthPauseMs and Leaves are of a boss, which has Attacks in place of Attack
	Attacks          []attackEntry `json:"attacks"`
	LowHealthPauseMs int           `json:"lowHealthPauseMs"`
	Leaves           string        `json:"leaves"`
	Stamina          staminaEntry  `json:"stamina"`
	Roll             rollEntry     `json:"roll"`
	Guard            guardEntry    `json:"guard"`
}

type attackEntry struct {
	Mechanic            Mechanic `json:"mechanic"`
	Damage              int      `json:"damage"`
	WindupMs            int      `json:"windupMs"`
	RecoveryMs          int      `json:"recoveryMs"`
	ReachPx             float64  `json:"reachPx"`
	HalfArcRad          float64  `json:"halfArcRad"`
	BoltRadiusPx        float64  `json:"boltRadiusPx"`
	BoltSpeedPxPerSec   float64  `json:"boltSpeedPxPerSec"`
	BoltRangePx         float64  `json:"boltRangePx"`
	ExplosionRadiusPx   float64  `json:"explosionRadiusPx"`
	ChainFirstPx        float64  `json:"chainFirstPx"`
	ChainNextPx         float64  `json:"chainNextPx"`
	ChainStrikes        int      `json:"chainStrikes"`
	ChargeSpeedPxPerSec float64  `json:"chargeSpeedPxPerSec"`
	ChargeMs            int      `json:"chargeMs"`
	StartPx             float64  `json:"startPx"`
	KeepAwayPx          float64  `json:"keepAwayPx"`
	MinStartPx          float64  `json:"minStartPx"`
	Heal                int      `json:"heal"`
	TauntRadiusPx       float64  `json:"tauntRadiusPx"`
	TauntMs             int      `json:"tauntMs"`
}

// parseKinds reads a data file with the hero and the enemies. An error names the kind it is about.
func parseKinds(file []byte) (Kind, []Kind, error) {
	var data struct {
		Hero    kindEntry   `json:"hero"`
		Enemies []kindEntry `json:"enemies"`
	}
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&data); err != nil {
		return Kind{}, nil, fmt.Errorf("read the kinds: %w", err)
	}

	if data.Hero.Attack != (attackEntry{}) {
		return Kind{}, nil, fmt.Errorf("kind %q: its attack is that of its weapon, in items.json", data.Hero.Kind)
	}
	if data.Hero.ScriptOnly {
		return Kind{}, nil, fmt.Errorf("kind %q: only an enemy can be scriptOnly", data.Hero.Kind)
	}
	if data.Hero.isBoss() {
		return Kind{}, nil, fmt.Errorf("kind %q: only an enemy can have attacks, lowHealthPauseMs or leaves", data.Hero.Kind)
	}
	if data.Hero.PauseMs != 0 {
		return Kind{}, nil, fmt.Errorf("kind %q: only an enemy can have pauseMs", data.Hero.Kind)
	}
	if data.Hero.XP != 0 {
		return Kind{}, nil, fmt.Errorf("kind %q: only an enemy can have xp", data.Hero.Kind)
	}
	hero, err := data.Hero.parse(ObjectTypeHero, FactionHeroes)
	if err != nil {
		return Kind{}, nil, err
	}
	if hero.Stamina, err = data.Hero.Stamina.parse(); err != nil {
		return Kind{}, nil, fmt.Errorf("kind %q: %w", data.Hero.Kind, err)
	}
	if hero.Roll, err = data.Hero.Roll.parse(); err != nil {
		return Kind{}, nil, fmt.Errorf("kind %q: %w", data.Hero.Kind, err)
	}
	if hero.Guard, err = data.Hero.Guard.parse(true); err != nil {
		return Kind{}, nil, fmt.Errorf("kind %q: %w", data.Hero.Kind, err)
	}
	enemies := make([]Kind, 0, len(data.Enemies))
	ids, cells := make(map[string]bool), map[string]bool{"B": true, ".": true, string(cellCheckpoint): true}
	for _, entry := range data.Enemies {
		enemy, err := entry.parse(ObjectTypeEnemy, FactionMonsters)
		if err != nil {
			return Kind{}, nil, err
		}
		if entry.XP <= 0 {
			return Kind{}, nil, fmt.Errorf("kind %q: xp must be given and more than 0", entry.Kind)
		}
		enemy.XP = entry.XP
		if entry.Roll != (rollEntry{}) {
			return Kind{}, nil, fmt.Errorf("kind %q: only the hero has a roll", entry.Kind)
		}
		// An enemy spends stamina on nothing but its guard, so it has both or neither
		if entry.Stamina != (staminaEntry{}) || entry.Guard != (guardEntry{}) {
			if enemy.Stamina, err = entry.Stamina.parse(); err != nil {
				return Kind{}, nil, fmt.Errorf("kind %q: %w", entry.Kind, err)
			}
			if enemy.Guard, err = entry.Guard.parse(false); err != nil {
				return Kind{}, nil, fmt.Errorf("kind %q: %w", entry.Kind, err)
			}
		}
		if entry.PauseMs < 0 {
			return Kind{}, nil, fmt.Errorf("kind %q: pauseMs must not be less than 0", entry.Kind)
		}
		enemy.Pause = millis(entry.PauseMs)
		enemy.ScriptOnly = entry.ScriptOnly
		if entry.isBoss() {
			if enemy.Boss, err = entry.parseBoss(); err != nil {
				return Kind{}, nil, fmt.Errorf("kind %q: %w", entry.Kind, err)
			}
		} else {
			if err := entry.Attack.checkOfEnemy(false); err != nil {
				return Kind{}, nil, fmt.Errorf("kind %q: %w", entry.Kind, err)
			}
			if _, exists := scripts[entry.Attack.Mechanic]; entry.ScriptOnly && !exists {
				return Kind{}, nil, fmt.Errorf("kind %q: there is no script for a scriptOnly kind with a %s", entry.Kind, entry.Attack.Mechanic)
			}
			enemy.Attack = entry.Attack.attack()
		}
		if ids[entry.Kind] {
			return Kind{}, nil, fmt.Errorf("kind %q: there are two of it", entry.Kind)
		}
		if len(entry.Cell) != 1 || cells[entry.Cell] {
			return Kind{}, nil, fmt.Errorf("kind %q: cell %q must be one character that means nothing else", entry.Kind, entry.Cell)
		}
		ids[entry.Kind], cells[entry.Cell] = true, true
		enemy.Cell = entry.Cell[0]
		enemies = append(enemies, enemy)
	}
	return hero, enemies, nil
}

// parse returns the kind of an entry, without its attack.
func (e kindEntry) parse(objectType string, faction Faction) (Kind, error) {
	if e.Kind == "" || e.Name == "" {
		return Kind{}, fmt.Errorf("kind %q with the name %q: both must be given", e.Kind, e.Name)
	}
	err := checkNumbers("kind", []number{
		{"maxHealth", float64(e.MaxHealth), true}, {"radiusPx", e.RadiusPx, true},
		{"speedPxPerSec", e.SpeedPxPerSec, true}, {"respawnMs", float64(e.RespawnMs), true},
	})
	if err != nil {
		return Kind{}, fmt.Errorf("kind %q: %w", e.Kind, err)
	}
	return Kind{
		ID: e.Kind, Name: e.Name, ObjectType: objectType, Faction: faction,
		MaxHealth: e.MaxHealth, RadiusPx: e.RadiusPx, SpeedPxPerSec: e.SpeedPxPerSec, Respawn: millis(e.RespawnMs),
	}, nil
}

// isBoss reports whether an entry has anything that only a boss can have.
func (e kindEntry) isBoss() bool {
	return e.Attacks != nil || e.LowHealthPauseMs != 0 || e.Leaves != ""
}

// parseBoss returns what only the kind of a boss has. That there is a weapon that it leaves is for parseItems to check.
func (e kindEntry) parseBoss() (*Boss, error) {
	switch {
	case !e.ScriptOnly:
		return nil, errors.New("only a scriptOnly kind can have attacks, lowHealthPauseMs and leaves")
	case e.Attack != (attackEntry{}):
		return nil, errors.New("it must have either attack or attacks")
	case len(e.Attacks) < 2:
		return nil, errors.New("attacks must have at least two, or it could not change between them")
	case e.LowHealthPauseMs <= 0 || e.LowHealthPauseMs > e.PauseMs:
		return nil, errors.New("lowHealthPauseMs must be more than 0 and not more than pauseMs")
	case e.Leaves == "":
		return nil, errors.New("leaves must name the weapon that it leaves")
	}
	boss := &Boss{LowHealthPause: millis(e.LowHealthPauseMs), Leaves: e.Leaves}
	mechanics := make(map[Mechanic]bool)
	for i, attack := range e.Attacks {
		if err := attack.checkOfEnemy(true); err != nil {
			return nil, fmt.Errorf("attack %d (%s): %w", i+1, attack.Mechanic, err)
		}
		// Its player tells the attacks apart by the mechanic, and its script has no use for a shot
		if attack.Mechanic == MechanicShot || mechanics[attack.Mechanic] {
			return nil, fmt.Errorf("attacks can have one sweep and one charge, and it has a %s", attack.Mechanic)
		}
		mechanics[attack.Mechanic] = true
		boss.Attacks = append(boss.Attacks, attack.attack())
	}
	return boss, nil
}

// attack returns the attack of an entry.
func (e attackEntry) attack() Attack {
	return Attack{
		Mechanic: e.Mechanic, Damage: e.Damage, Windup: millis(e.WindupMs), Recovery: millis(e.RecoveryMs),
		ReachPx: e.ReachPx, HalfArcRad: e.HalfArcRad,
		BoltRadiusPx: e.BoltRadiusPx, BoltSpeedPxPerSec: e.BoltSpeedPxPerSec, BoltRangePx: e.BoltRangePx,
		ExplosionRadiusPx: e.ExplosionRadiusPx,
		ChainFirstPx:      e.ChainFirstPx, ChainNextPx: e.ChainNextPx, ChainStrikes: e.ChainStrikes,
		ChargeSpeedPxPerSec: e.ChargeSpeedPxPerSec, ChargeTime: millis(e.ChargeMs),
		StartPx: e.StartPx, KeepAwayPx: e.KeepAwayPx, MinStartPx: e.MinStartPx,
		Heal: e.Heal, TauntRadiusPx: e.TauntRadiusPx, TauntFor: millis(e.TauntMs),
	}
}

// checkOfEnemy returns an error if the numbers of an entry do not fit an enemy, or a boss.
func (e attackEntry) checkOfEnemy(isBoss bool) error {
	if err := e.check(true); err != nil {
		return err
	}
	if millis(e.RecoveryMs) < minRecovery {
		return fmt.Errorf("recoveryMs must not be less than %d, or a parry could come after it", minRecovery.Milliseconds())
	}
	if isBoss && e.KeepAwayPx != 0 {
		return errors.New("an attack of a boss does not use keepAwayPx")
	}
	if e.MinStartPx != 0 && (!isBoss || e.MinStartPx < 0 || e.MinStartPx > e.StartPx) {
		return errors.New("only an attack of a boss can have minStartPx, from 0 to startPx")
	}
	return nil
}

// check returns an error if the numbers of an entry do not fit its mechanic, or who attacks, or if it explodes (see
// checkSpell).
func (e attackEntry) check(ofEnemy bool) error {
	if e.ExplosionRadiusPx != 0 {
		return errors.New("only a spell can have explosionRadiusPx")
	}
	return e.checkMechanic(ofEnemy)
}

// checkSpell returns an error if the numbers of an entry do not fit a spell: a sweep, a chain, or a shot, which may explode.
func (e attackEntry) checkSpell() error {
	if e.Mechanic == MechanicChain {
		return e.checkChain()
	}
	switch {
	case e.Mechanic != MechanicShot && e.Mechanic != MechanicSweep:
		return errors.New("a spell must be a shot, a sweep or a chain")
	case e.ExplosionRadiusPx < 0 || e.ExplosionRadiusPx > 0 && e.Mechanic != MechanicShot:
		return errors.New("explosionRadiusPx must not be less than 0, and is for a shot only")
	}
	return e.checkMechanic(false)
}

// checkMechanic returns an error if the numbers of an entry do not fit its mechanic, or who attacks. That of an
// enemy has its damage and how the script uses it. One of an attack set has neither: the weapon has the
// damage. Neither can be a taunt or a chain, which checkTaunt and checkChain check.
func (e attackEntry) checkMechanic(ofEnemy bool) error {
	if e.Mechanic == MechanicTaunt {
		return errors.New("only an active skill can have the mechanic taunt")
	}
	if e.Mechanic == MechanicChain {
		return errors.New("only a spell can have the mechanic chain")
	}
	isSweep, isShot, isCharge := e.Mechanic == MechanicSweep, e.Mechanic == MechanicShot, e.Mechanic == MechanicCharge
	if !isSweep && !isShot && !isCharge {
		return fmt.Errorf("unknown mechanic %q", e.Mechanic)
	}
	numbers := []number{
		{"damage", float64(e.Damage), ofEnemy},
		{"windupMs", float64(e.WindupMs), true}, {"recoveryMs", float64(e.RecoveryMs), true},
		{"reachPx", e.ReachPx, isSweep}, {"halfArcRad", e.HalfArcRad, isSweep},
		{"boltRadiusPx", e.BoltRadiusPx, isShot}, {"boltSpeedPxPerSec", e.BoltSpeedPxPerSec, isShot},
		{"boltRangePx", e.BoltRangePx, isShot},
		{"chargeSpeedPxPerSec", e.ChargeSpeedPxPerSec, isCharge}, {"chargeMs", float64(e.ChargeMs), isCharge},
		{"startPx", e.StartPx, ofEnemy && !isSweep},
		{"heal", float64(e.Heal), false}, {"tauntRadiusPx", e.TauntRadiusPx, false}, {"tauntMs", float64(e.TauntMs), false},
		{"chainFirstPx", e.ChainFirstPx, false}, {"chainNextPx", e.ChainNextPx, false}, {"chainStrikes", float64(e.ChainStrikes), false},
	}
	// Only the shot or charge of an enemy may have keepAwayPx, and it may leave it out
	if !ofEnemy || isSweep {
		numbers = append(numbers, number{"keepAwayPx", e.KeepAwayPx, false}, number{"minStartPx", e.MinStartPx, false})
	}
	if err := checkNumbers(string(e.Mechanic), numbers); err != nil {
		return err
	}
	if e.KeepAwayPx < 0 || e.KeepAwayPx > e.StartPx {
		return errors.New("keepAwayPx must be from 0 to startPx")
	}
	// Else it would attack from where it cannot hit
	if isShot && e.StartPx > e.BoltRangePx {
		return errors.New("startPx must not be more than boltRangePx")
	}
	if chargePx := e.attack().ChargePx(); isCharge && e.StartPx > chargePx {
		return fmt.Errorf("startPx must not be more than the %v px of the charge", chargePx)
	}
	return nil
}

// checkTaunt returns an error if the numbers of an entry do not fit a taunt.
func (e attackEntry) checkTaunt() error {
	err := checkNumbers(string(MechanicTaunt), []number{
		{"windupMs", float64(e.WindupMs), true}, {"recoveryMs", float64(e.RecoveryMs), true},
		{"heal", float64(e.Heal), true}, {"tauntRadiusPx", e.TauntRadiusPx, true}, {"tauntMs", float64(e.TauntMs), true},
	})
	if err != nil {
		return err
	}
	used := attackEntry{Mechanic: e.Mechanic, WindupMs: e.WindupMs, RecoveryMs: e.RecoveryMs, Heal: e.Heal, TauntRadiusPx: e.TauntRadiusPx, TauntMs: e.TauntMs}
	if e != used {
		return errors.New("a taunt has no numbers of another mechanic, and no damage")
	}
	return nil
}

// checkChain returns an error if the numbers of an entry do not fit a chain.
func (e attackEntry) checkChain() error {
	err := checkNumbers(string(MechanicChain), []number{
		{"windupMs", float64(e.WindupMs), true}, {"recoveryMs", float64(e.RecoveryMs), true}, {"halfArcRad", e.HalfArcRad, true},
		{"chainFirstPx", e.ChainFirstPx, true}, {"chainNextPx", e.ChainNextPx, true}, {"chainStrikes", float64(e.ChainStrikes), true},
	})
	if err != nil {
		return err
	}
	used := attackEntry{
		Mechanic: e.Mechanic, WindupMs: e.WindupMs, RecoveryMs: e.RecoveryMs, HalfArcRad: e.HalfArcRad,
		ChainFirstPx: e.ChainFirstPx, ChainNextPx: e.ChainNextPx, ChainStrikes: e.ChainStrikes,
	}
	if e != used {
		return errors.New("a chain has no numbers of another mechanic, and its damage is that of the spell")
	}
	return nil
}

// number is a number of an entry, and whether the entry needs it or must not have it.
type number struct {
	name   string
	value  float64
	needed bool
}

// checkNumbers returns an error if an entry of what lacks a number or has one that it does not use.
func checkNumbers(what string, numbers []number) error {
	var missing, unused []string
	for _, n := range numbers {
		if n.needed && n.value <= 0 {
			missing = append(missing, n.name)
		}
		if !n.needed && n.value != 0 {
			unused = append(unused, n.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s must be given and more than 0", strings.Join(missing, ", "))
	}
	if len(unused) > 0 {
		return fmt.Errorf("a %s does not use %s here", what, strings.Join(unused, ", "))
	}
	return nil
}

func millis(n int) time.Duration {
	return time.Duration(n) * time.Millisecond
}
