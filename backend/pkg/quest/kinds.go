package quest

import (
	"bytes"
	_ "embed" // for kinds.json
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Mechanic is how the blow of an attack reaches others.
type Mechanic string

const (
	// MechanicSweep hits everyone in an arc in front of the attacker, at once
	MechanicSweep Mechanic = "sweep"
	// MechanicShot sends a Bolt
	MechanicShot Mechanic = "shot"
	// MechanicCharge moves the attacker straight on, into everyone in its way
	MechanicCharge Mechanic = "charge"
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
	Attack        Attack
	// Respawn is how long it is dead
	Respawn time.Duration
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
	// either side of its direction
	ReachPx, HalfArcRad float64

	// Of a shot. BoltRangePx is how far the bolt flies
	BoltRadiusPx, BoltSpeedPxPerSec, BoltRangePx float64

	// Of a charge
	ChargeSpeedPxPerSec float64
	ChargeTime          time.Duration

	// How the script uses a shot or a charge. StartPx is from how far away it attacks, and KeepAwayPx
	// how near it lets its target come, 0 for as near as it likes. A sweep has neither: the script
	// attacks from inside its ReachPx
	StartPx, KeepAwayPx float64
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
	Attack        attackEntry `json:"attack"`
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
	ChargeSpeedPxPerSec float64  `json:"chargeSpeedPxPerSec"`
	ChargeMs            int      `json:"chargeMs"`
	StartPx             float64  `json:"startPx"`
	KeepAwayPx          float64  `json:"keepAwayPx"`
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

	hero, err := data.Hero.parse(ObjectTypeHero, FactionHeroes)
	if err != nil {
		return Kind{}, nil, err
	}
	enemies := make([]Kind, 0, len(data.Enemies))
	ids, cells := make(map[string]bool), map[string]bool{"B": true, ".": true, string(cellCheckpoint): true}
	for _, entry := range data.Enemies {
		enemy, err := entry.parse(ObjectTypeEnemy, FactionMonsters)
		if err != nil {
			return Kind{}, nil, err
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

// parse returns the kind of an entry, or an error if its numbers do not fit its mechanic.
func (e kindEntry) parse(objectType string, faction Faction) (Kind, error) {
	if e.Kind == "" || e.Name == "" {
		return Kind{}, fmt.Errorf("kind %q with the name %q: both must be given", e.Kind, e.Name)
	}
	a := e.Attack
	if a.Mechanic != MechanicSweep && a.Mechanic != MechanicShot && a.Mechanic != MechanicCharge {
		return Kind{}, fmt.Errorf("kind %q: unknown mechanic %q", e.Kind, a.Mechanic)
	}
	if err := e.checkNumbers(); err != nil {
		return Kind{}, err
	}
	kind := Kind{
		ID: e.Kind, Name: e.Name, ObjectType: objectType, Faction: faction,
		MaxHealth: e.MaxHealth, RadiusPx: e.RadiusPx, SpeedPxPerSec: e.SpeedPxPerSec, Respawn: millis(e.RespawnMs),
		Attack: Attack{
			Mechanic: a.Mechanic, Damage: a.Damage, Windup: millis(a.WindupMs), Recovery: millis(a.RecoveryMs),
			ReachPx: a.ReachPx, HalfArcRad: a.HalfArcRad,
			BoltRadiusPx: a.BoltRadiusPx, BoltSpeedPxPerSec: a.BoltSpeedPxPerSec, BoltRangePx: a.BoltRangePx,
			ChargeSpeedPxPerSec: a.ChargeSpeedPxPerSec, ChargeTime: millis(a.ChargeMs),
			StartPx: a.StartPx, KeepAwayPx: a.KeepAwayPx,
		},
	}
	// Else it would attack from where it cannot hit
	if a.Mechanic == MechanicShot && a.StartPx > a.BoltRangePx {
		return Kind{}, fmt.Errorf("kind %q: startPx must not be more than boltRangePx", e.Kind)
	}
	if chargePx := kind.Attack.ChargePx(); a.Mechanic == MechanicCharge && a.StartPx > chargePx {
		return Kind{}, fmt.Errorf("kind %q: startPx must not be more than the %v px of the charge", e.Kind, chargePx)
	}
	return kind, nil
}

// checkNumbers returns an error if an entry lacks a number or has one that its mechanic does not use.
func (e kindEntry) checkNumbers() error {
	a := e.Attack
	type number struct {
		name  string
		value float64
		// of are the mechanics that need the number, or none if all do
		of []Mechanic
	}
	numbers := []number{
		{"maxHealth", float64(e.MaxHealth), nil}, {"radiusPx", e.RadiusPx, nil}, {"speedPxPerSec", e.SpeedPxPerSec, nil},
		{"respawnMs", float64(e.RespawnMs), nil}, {"damage", float64(a.Damage), nil},
		{"windupMs", float64(a.WindupMs), nil}, {"recoveryMs", float64(a.RecoveryMs), nil},
		{"reachPx", a.ReachPx, []Mechanic{MechanicSweep}}, {"halfArcRad", a.HalfArcRad, []Mechanic{MechanicSweep}},
		{"boltRadiusPx", a.BoltRadiusPx, []Mechanic{MechanicShot}},
		{"boltSpeedPxPerSec", a.BoltSpeedPxPerSec, []Mechanic{MechanicShot}},
		{"boltRangePx", a.BoltRangePx, []Mechanic{MechanicShot}},
		{"chargeSpeedPxPerSec", a.ChargeSpeedPxPerSec, []Mechanic{MechanicCharge}},
		{"chargeMs", float64(a.ChargeMs), []Mechanic{MechanicCharge}},
		{"startPx", a.StartPx, []Mechanic{MechanicShot, MechanicCharge}},
	}
	var missing, unused []string
	for _, n := range numbers {
		isUsed := n.of == nil || slices.Contains(n.of, a.Mechanic)
		if isUsed && n.value <= 0 {
			missing = append(missing, n.name)
		}
		if !isUsed && n.value != 0 {
			unused = append(unused, n.name)
		}
	}
	// keepAwayPx is not in the table: a shot or a charge may leave it out, and a sweep must
	if a.Mechanic == MechanicSweep && a.KeepAwayPx != 0 {
		unused = append(unused, "keepAwayPx")
	}
	if len(missing) > 0 {
		return fmt.Errorf("kind %q: %s must be given and more than 0", e.Kind, strings.Join(missing, ", "))
	}
	if len(unused) > 0 {
		return fmt.Errorf("kind %q: a %s does not use %s", e.Kind, a.Mechanic, strings.Join(unused, ", "))
	}
	if a.KeepAwayPx < 0 || a.KeepAwayPx > a.StartPx {
		return fmt.Errorf("kind %q: keepAwayPx must be from 0 to startPx", e.Kind)
	}
	return nil
}

func millis(n int) time.Duration {
	return time.Duration(n) * time.Millisecond
}
