package quest

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// AC1.8: the numbers of the hero and each enemy, and errors that name the kind that is wrong. AC1.4 of the
// marauder: one of them is a script-only kind whose attack has no script, a charge.
func TestKinds_DataFile(t *testing.T) {
	t.Parallel()
	hero, enemies, err := parseKinds(kindsFile)
	if err != nil {
		t.Fatal(err)
	}
	const ms = time.Millisecond
	warden, osk := enemies[6], enemies[7]
	wantBoss := &Boss{LowHealthPause: 500 * ms, Leaves: "greatsword", Attacks: []Attack{
		{Mechanic: MechanicSweep, Damage: 30, Windup: 600 * ms, Recovery: 700 * ms, ReachPx: 44, HalfArcRad: 1.2},
		{
			Mechanic: MechanicCharge, Damage: 40, Windup: 900 * ms, Recovery: 1300 * ms,
			ChargeSpeedPxPerSec: 450, ChargeTime: 600 * ms, MinStartPx: 120, StartPx: 270,
		},
	}}
	if !reflect.DeepEqual(warden.Boss, wantBoss) {
		t.Errorf("the Warden has %+v, want %+v", warden.Boss, wantBoss)
	}
	wantBoss = &Boss{LowHealthPause: 1000 * ms, Leaves: "mace", Attacks: []Attack{
		{Mechanic: MechanicSweep, Damage: 40, Windup: 800 * ms, Recovery: 1200 * ms, ReachPx: 54, HalfArcRad: 1.6},
		{
			Mechanic: MechanicCharge, Damage: 35, Windup: 800 * ms, Recovery: 1200 * ms,
			ChargeSpeedPxPerSec: 450, ChargeTime: 400 * ms, MinStartPx: 110, StartPx: 180,
		},
	}}
	if !reflect.DeepEqual(osk.Boss, wantBoss) {
		t.Errorf("Mother Osk has %+v, want %+v", osk.Boss, wantBoss)
	}
	warden.Boss, osk.Boss = nil, nil // The rest is compared below
	for _, tt := range []struct {
		got, want Kind
	}{
		{hero, Kind{
			ID: "hero", Name: "Hero", ObjectType: ObjectTypeHero, Faction: FactionHeroes,
			MaxHealth: 100, RadiusPx: 14, SpeedPxPerSec: 170, Respawn: 3 * time.Second,
			Stamina: Stamina{Max: 100, PerSec: 40, Pause: 800 * ms},
			Roll:    Roll{Stamina: 25, SpeedPxPerSec: 270, IFrames: 300 * ms, Moving: 400 * ms, Recovery: 250 * ms},
			Guard:   Guard{SpeedPxPerSec: 85, HalfArcRad: 1.2, StaminaPerDamage: 1.5, Break: 800 * ms, Parry: 160 * ms, ParryEvery: 500 * ms, ParryStagger: 1500 * ms},
		}},
		{enemies[0], Kind{
			ID: "skeleton", Name: "Skeleton", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'E',
			MaxHealth: 150, RadiusPx: 14, SpeedPxPerSec: 95, Respawn: 45 * time.Second, XP: 50,
			Attack: Attack{Mechanic: MechanicSweep, Damage: 20, Windup: 450 * ms, Recovery: 650 * ms, ReachPx: 28, HalfArcRad: 0.8},
		}},
		{enemies[1], Kind{
			ID: "archer", Name: "Archer", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'A',
			MaxHealth: 75, RadiusPx: 14, SpeedPxPerSec: 110, Respawn: 45 * time.Second, XP: 40,
			Attack: Attack{
				Mechanic: MechanicShot, Damage: 15, Windup: 600 * ms, Recovery: 900 * ms,
				BoltRadiusPx: 5, BoltSpeedPxPerSec: 320, BoltRangePx: 400, StartPx: 220, KeepAwayPx: 140,
			},
		}},
		{enemies[2], Kind{
			ID: "brute", Name: "Brute", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'R',
			MaxHealth: 300, RadiusPx: 22, SpeedPxPerSec: 70, Respawn: 45 * time.Second, XP: 100,
			Attack: Attack{
				Mechanic: MechanicCharge, Damage: 35, Windup: 800 * ms, Recovery: 1200 * ms,
				ChargeSpeedPxPerSec: 450, ChargeTime: 500 * ms, StartPx: 200,
			},
		}},
		{enemies[3], Kind{
			ID: "marauder", Name: "Marauder", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'M',
			MaxHealth: 100, RadiusPx: 14, SpeedPxPerSec: 125, Respawn: 45 * time.Second, XP: 40, ScriptOnly: true,
			Attack: Attack{Mechanic: MechanicSweep, Damage: 15, Windup: 400 * ms, Recovery: 500 * ms, ReachPx: 28, HalfArcRad: 0.8},
		}},
		{enemies[4], Kind{
			ID: "hunter", Name: "Hunter", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'H',
			MaxHealth: 75, RadiusPx: 14, SpeedPxPerSec: 120, Respawn: 45 * time.Second, XP: 50, ScriptOnly: true,
			Attack: Attack{
				Mechanic: MechanicShot, Damage: 15, Windup: 600 * ms, Recovery: 700 * ms,
				BoltRadiusPx: 5, BoltSpeedPxPerSec: 320, BoltRangePx: 400, StartPx: 240, KeepAwayPx: 140,
			},
		}},
		{enemies[5], Kind{
			ID: "shieldbearer", Name: "Shieldbearer", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'S',
			MaxHealth: 100, RadiusPx: 14, SpeedPxPerSec: 80, Respawn: 45 * time.Second, XP: 60, Pause: 1500 * ms,
			Attack:  Attack{Mechanic: MechanicSweep, Damage: 20, Windup: 500 * ms, Recovery: 800 * ms, ReachPx: 28, HalfArcRad: 0.8},
			Stamina: Stamina{Max: 100, PerSec: 25, Pause: 800 * ms, UnderGuard: true},
			Guard:   Guard{SpeedPxPerSec: 80, HalfArcRad: 1.2, StaminaPerDamage: 1.5, Break: 1500 * ms},
		}},
		{warden, Kind{
			ID: "warden", Name: "The Warden", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'K',
			MaxHealth: 1000, RadiusPx: 26, SpeedPxPerSec: 85, Respawn: 45 * time.Second, XP: 500, ScriptOnly: true, Pause: 1200 * ms,
		}},
		{osk, Kind{
			ID: "osk", Name: "Mother Osk", ObjectType: ObjectTypeEnemy, Faction: FactionMonsters, Cell: 'O',
			MaxHealth: 1200, RadiusPx: 26, SpeedPxPerSec: 70, Respawn: 45 * time.Second, XP: 800, ScriptOnly: true, Pause: 1800 * ms,
			Stamina: Stamina{Max: 140, PerSec: 25, Pause: 800 * ms, UnderGuard: true},
			Guard:   Guard{SpeedPxPerSec: 50, HalfArcRad: 1.2, StaminaPerDamage: 1.5, Break: 2 * time.Second},
		}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %+v, want %+v", tt.want.ID, tt.got, tt.want)
		}
	}
	if len(enemies) != 8 || Brute.Attack.ChargePx() != 225 {
		t.Errorf("%d enemies and a charge of %v px, want 8 and 225", len(enemies), Brute.Attack.ChargePx())
	}

	// An enemy may attack from as far away as its bolt or charge goes
	for _, tt := range []struct{ old, new string }{
		{`"startPx": 220`, `"startPx": 400`}, {`"startPx": 200`, `"startPx": 225`},
	} {
		changed := strings.Replace(string(kindsFile), tt.old, tt.new, 1)
		if changed == string(kindsFile) {
			t.Fatalf("%s is not in the file", tt.old)
		}
		if _, _, err := parseKinds([]byte(changed)); err != nil {
			t.Errorf("%s: %v", tt.new, err)
		}
	}

	for _, tt := range []struct {
		name, old, new string
		want           []string
	}{
		{"unknown mechanic", `"mechanic": "shot"`, `"mechanic": "spell"`, []string{`"archer"`, `"spell"`}},
		{"no mechanic", `"mechanic": "charge", `, ``, []string{`"brute"`, "mechanic"}},
		{"no health", `"maxHealth": 150, `, ``, []string{`"skeleton"`, "maxHealth"}},
		{"no number of a shot", `"boltRangePx": 400,`, ``, []string{`"archer"`, "boltRangePx"}},
		{"no number of a charge", `, "chargeMs": 500`, ``, []string{`"brute"`, "chargeMs"}},
		{"no number of a sweep", `"reachPx": 28, `, ``, []string{`"skeleton"`, "reachPx"}},
		{"attack of the hero", `"respawnMs": 3000`, `"respawnMs": 3000, "attack": {"mechanic": "sweep"}`, []string{`"hero"`, "items.json"}},
		{"no stamina of the hero", `"max": 100, `, ``, []string{`"hero"`, "stamina", "max"}},
		{"no recovery of the roll", `, "recoveryMs": 250}`, `}`, []string{`"hero"`, "roll", "recoveryMs"}},
		{"i-frames after the roll", `"iframesMs": 300`, `"iframesMs": 401`, []string{`"hero"`, "roll", "iframesMs"}},
		{"roll of an enemy", `"name": "Archer", `, `"name": "Archer", "roll": {"stamina": 1}, `, []string{`"archer"`, "roll"}},
		{"stamina of an enemy", `"name": "Archer", `, `"name": "Archer", "stamina": {"max": 1}, `, []string{`"archer"`, "stamina"}},
		{"no arc of the guard", `"halfArcRad": 1.2, `, ``, []string{`"hero"`, "guard", "halfArcRad"}},
		{"no time to parry", `"parryMs": 160, `, ``, []string{`"hero"`, "guard", "parryMs"}},
		{"a guard of more than a turn", `"halfArcRad": 1.2`, `"halfArcRad": 3.2`, []string{`"hero"`, "guard", "halfArcRad"}},
		{"guard of an enemy without stamina", `"name": "Archer", `, `"name": "Archer", "guard": {"breakMs": 1}, `, []string{`"archer"`, "stamina"}},
		{"stamina of an enemy without a guard", `"name": "Archer", `, `"name": "Archer", "stamina": {"max": 1, "perSec": 1, "pauseMs": 1}, `, []string{`"archer"`, "guard"}},
		{"parry of an enemy", `"breakMs": 1500`, `"breakMs": 1500, "parryMs": 160`, []string{`"shieldbearer"`, "guard", "parryMs"}},
		{"pause of the hero", `"respawnMs": 3000`, `"respawnMs": 3000, "pauseMs": 1`, []string{`"hero"`, "pauseMs"}},
		{"recovery shorter than a hold", `"recoveryMs": 650`, `"recoveryMs": 249`, []string{`"skeleton"`, "recoveryMs", "250"}},
		{"negative pause", `"pauseMs": 1500`, `"pauseMs": -1`, []string{`"shieldbearer"`, "pauseMs"}},
		{"negative number", `"damage": 35`, `"damage": -35`, []string{`"brute"`, "damage"}},
		{"keeps away from where it attacks", `"keepAwayPx": 140`, `"keepAwayPx": 240`, []string{`"archer"`, "keepAwayPx"}},
		{"shoots from beyond the range", `"startPx": 220`, `"startPx": 401`, []string{`"archer"`, "startPx", "boltRangePx"}},
		{"charges from beyond its end", `"startPx": 200`, `"startPx": 226`, []string{`"brute"`, "startPx", "225"}},
		{"script distances of a sweep", `"reachPx": 28`, `"startPx": 100, "keepAwayPx": 90, "reachPx": 28`, []string{`"skeleton"`, "startPx", "keepAwayPx"}},
		{"number of a sweep in a shot", `"boltRadiusPx": 5`, `"reachPx": 28, "boltRadiusPx": 5`, []string{`"archer"`, "reachPx"}},
		{"number of a shot in a charge", `"chargeMs": 500`, `"boltRangePx": 400, "chargeMs": 500`, []string{`"brute"`, "boltRangePx"}},
		{"cell of the blocks", `"cell": "A"`, `"cell": "B"`, []string{`"archer"`, "cell"}},
		{"cell of another kind", `"cell": "R"`, `"cell": "A"`, []string{`"brute"`, "cell"}},
		{"kind twice", `"kind": "brute"`, `"kind": "archer"`, []string{`"archer"`, "two"}},
		{"a taunt", `"mechanic": "charge"`, `"mechanic": "taunt"`, []string{`"brute"`, "only an active skill"}},
		{"script-only with a charge", `"cell": "R"`, `"cell": "R", "scriptOnly": true`, []string{`"brute"`, "scriptOnly", "charge"}},
		{"script-only hero", `"respawnMs": 3000`, `"respawnMs": 3000, "scriptOnly": true`, []string{`"hero"`, "scriptOnly"}},
		{"attacks of the hero", `"respawnMs": 3000`, `"respawnMs": 3000, "attacks": []`, []string{`"hero"`, "attacks"}},
		{"what a hero leaves", `"respawnMs": 3000`, `"respawnMs": 3000, "leaves": "bow"`, []string{`"hero"`, "leaves"}},
		{"attacks that inputs could control", `"cell": "K", "scriptOnly": true`, `"cell": "K"`, []string{`"warden"`, "scriptOnly"}},
		{"attack and attacks", `"attacks": [`, `"attack": {"mechanic": "sweep"}, "attacks": [`, []string{`"warden"`, "either"}},
		{"one of attacks", `{"mechanic": "sweep", "damage": 30, "windupMs": 600, "recoveryMs": 700, "reachPx": 44, "halfArcRad": 1.2},`, ``, []string{`"warden"`, "two"}},
		{"attacks that look the same", `"attacks": [`, `"attacks": [{"mechanic": "sweep", "damage": 1, "windupMs": 1, "recoveryMs": 700, "reachPx": 4, "halfArcRad": 1},`, []string{`"warden"`, "one sweep"}},
		{"no pause at low health", `, "lowHealthPauseMs": 500`, ``, []string{`"warden"`, "lowHealthPauseMs"}},
		{"longer pause at low health", `"lowHealthPauseMs": 500`, `"lowHealthPauseMs": 1201`, []string{`"warden"`, "lowHealthPauseMs"}},
		{"pause at low health of another", `"name": "Archer", `, `"name": "Archer", "lowHealthPauseMs": 1, `, []string{`"archer"`, "lowHealthPauseMs"}},
		{"boss that leaves nothing", `, "leaves": "greatsword"`, ``, []string{`"warden"`, "leaves"}},
		{"wrong number in attacks", `"minStartPx": 120, "startPx": 270`, `"minStartPx": 120`, []string{`"warden"`, "attack 2 (charge)", "startPx"}},
		{"charges from nowhere", `"minStartPx": 120`, `"minStartPx": 271`, []string{`"warden"`, "minStartPx"}},
		{"least distance of another", `"startPx": 200`, `"minStartPx": 100, "startPx": 200`, []string{`"brute"`, "minStartPx"}},
		{"boss that keeps away", `"minStartPx": 120`, `"keepAwayPx": 120`, []string{`"warden"`, "keepAwayPx"}},
		{"recovery of a boss shorter than a hold", `"recoveryMs": 1300`, `"recoveryMs": 249`, []string{`"warden"`, "attack 2 (charge)", "recoveryMs"}},
		{"misspelt number", `"radiusPx": 22`, `"radius": 22`, []string{"radius"}},
	} {
		changed := strings.Replace(string(kindsFile), tt.old, tt.new, 1)
		if changed == string(kindsFile) {
			t.Fatalf("%s: %q is not in the file", tt.name, tt.old)
		}
		_, _, err := parseKinds([]byte(changed))
		if err == nil {
			t.Errorf("%s: no error", tt.name)
			continue
		}
		for _, part := range tt.want {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("%s: the error %q does not name %s", tt.name, err, part)
			}
		}
	}
}
