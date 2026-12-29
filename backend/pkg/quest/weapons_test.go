package quest

import (
	"strings"
	"testing"
	"time"
)

// AC1.5: the numbers of every weapon, and errors that name the entry that is wrong.
func TestItems_DataFile(t *testing.T) {
	t.Parallel()
	sword, items, err := parseItems(itemsFile, enemyKinds)
	if err != nil {
		t.Fatal(err)
	}
	const ms = time.Millisecond
	melee := Attack{Mechanic: MechanicSweep, Windup: 140 * ms, Recovery: 260 * ms, ReachPx: 34, HalfArcRad: 1.05}
	ranged := Attack{Mechanic: MechanicShot, Windup: 250 * ms, Recovery: 350 * ms, BoltRadiusPx: 5, BoltSpeedPxPerSec: 420, BoltRangePx: 360}
	withDamage := func(attack Attack, damage int) Attack {
		attack.Damage = damage
		return attack
	}
	if len(items) != 2 {
		t.Fatalf("%d weapons besides the sword, want 2", len(items))
	}
	for _, tt := range []struct{ got, want Weapon }{
		{*sword, Weapon{ID: "sword", Name: "Sword", AttackSet: "melee", Primary: withDamage(melee, 25)}},
		{*items[0], Weapon{ID: "longsword", Name: "Longsword", Cell: 'L', AttackSet: "melee", Primary: withDamage(melee, 35)}},
		{*items[1], Weapon{ID: "bow", Name: "Bow", Cell: 'W', AttackSet: "ranged", Primary: withDamage(ranged, 15)}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %+v, want %+v", tt.want.ID, tt.got, tt.want)
		}
	}

	for _, tt := range []struct {
		name, old, new string
		want           []string
	}{
		{"no attack set", `"damage": 15, "attackSet": "ranged"`, `"damage": 15`, []string{`"bow"`, "attack set"}},
		{"unknown attack set", `"damage": 15, "attackSet": "ranged"`, `"damage": 15, "attackSet": "magic"`, []string{`"bow"`, `"magic"`}},
		{"no primary", `"primary": {"mechanic": "sweep"`, `"second": {"mechanic": "sweep"`, []string{`"melee"`, `"primary"`}},
		{"unknown mechanic", `"mechanic": "shot"`, `"mechanic": "spell"`, []string{`"ranged"`, `"primary"`, `"spell"`}},
		{"no number of a shot", `, "boltRangePx": 360`, ``, []string{`"ranged"`, `"primary"`, "boltRangePx"}},
		{"no number of a sweep", `"reachPx": 34, `, ``, []string{`"melee"`, `"primary"`, "reachPx"}},
		{"number of a sweep in a shot", `"boltRadiusPx": 5`, `"reachPx": 5, "boltRadiusPx": 5`, []string{`"ranged"`, "reachPx"}},
		{"distance of the script", `"boltRadiusPx": 5`, `"startPx": 5, "boltRadiusPx": 5`, []string{`"ranged"`, "startPx"}},
		{"distance that the script keeps", `"reachPx": 34`, `"keepAwayPx": 5, "reachPx": 34`, []string{`"melee"`, "keepAwayPx"}},
		{"damage of a set", `"reachPx": 34`, `"damage": 5, "reachPx": 34`, []string{`"melee"`, "damage"}},
		{"no damage", `"damage": 35, `, ``, []string{`"longsword"`, "damage"}},
		{"no name", `"name": "Bow", `, ``, []string{`"bow"`, "name"}},
		{"no cell", `"cell": "W", `, ``, []string{`"bow"`, "cell"}},
		{"cell of an enemy", `"cell": "W"`, `"cell": "A"`, []string{`"bow"`, "cell"}},
		{"cell of the blocks", `"cell": "W"`, `"cell": "B"`, []string{`"bow"`, "cell"}},
		{"cell of checkpoints", `"cell": "W"`, `"cell": "C"`, []string{`"bow"`, "cell"}},
		{"cell of another weapon", `"cell": "W"`, `"cell": "L"`, []string{`"bow"`, "cell"}},
		{"cell of the sword", `"name": "Sword"`, `"name": "Sword", "cell": "S"`, []string{`"sword"`, "cell"}},
		{"weapon twice", `"weapon": "bow"`, `"weapon": "longsword"`, []string{`"longsword"`, "two"}},
		{"no such default", `"defaultWeapon": "sword"`, `"defaultWeapon": "fist"`, []string{`"fist"`}},
		{"misspelt number", `"halfArcRad"`, `"halfArc"`, []string{"halfArc"}},
	} {
		changed := strings.Replace(string(itemsFile), tt.old, tt.new, 1)
		if changed == string(itemsFile) {
			t.Fatalf("%s: %q is not in the file", tt.name, tt.old)
		}
		_, _, err := parseItems([]byte(changed), enemyKinds)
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
