package quest

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// lay puts a new item in the room, as if the map had it.
func (r *testRoom) lay(id string, weapon *Weapon, x, y float64) *Item {
	item := newItem(id, weapon, x, y)
	r.rules.items = append(r.rules.items, item)
	r.AddObject(item)
	return item
}

// arm lets a hero hold a new item with a weapon and fight with it.
func (r *testRoom) arm(hero *Actor, weapon *Weapon) *Item {
	item := r.lay("item-of-"+hero.GetID(), weapon, hero.x, hero.y)
	item.giveTo(hero)
	hero.equipped = item
	return item
}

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
	long, great, mace := melee, melee, melee
	long.Windup, long.Recovery, long.ReachPx = 240*ms, 460*ms, 46
	great.Windup, great.Recovery, great.ReachPx, great.HalfArcRad = 350*ms, 650*ms, 60, 1.3
	mace.Windup, mace.Recovery, mace.ReachPx, mace.HalfArcRad = 420*ms, 780*ms, 50, 1.2
	if len(items) != 4 {
		t.Fatalf("%d weapons besides the sword, want 4", len(items))
	}
	for _, tt := range []struct{ got, want Weapon }{
		{*sword, Weapon{ID: "sword", Name: "Sword", AttackSet: "melee", Stamina: 15, Damage: DamageRange{22, 28}, Primary: melee, SetPrimary: melee}},
		{*items[0], Weapon{ID: "longsword", Name: "Longsword", Cell: 'L', AttackSet: "melee", Stamina: 26, Damage: DamageRange{34, 56}, Primary: long, SetPrimary: melee}},
		{*items[1], Weapon{ID: "bow", Name: "Bow", Cell: 'W', AttackSet: "ranged", Stamina: 12, Damage: DamageRange{12, 18}, Primary: ranged, SetPrimary: ranged}},
		{*items[2], Weapon{ID: "greatsword", Name: "Greatsword", AttackSet: "melee", Stamina: 38, Damage: DamageRange{50, 90}, Primary: great, SetPrimary: melee}},
		{*items[3], Weapon{ID: "mace", Name: "Mace", AttackSet: "melee", Stamina: 46, Damage: DamageRange{70, 100}, Primary: mace, SetPrimary: melee}},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %+v, want %+v", tt.want.ID, tt.got, tt.want)
		}
	}

	for _, tt := range []struct {
		name, old, new string
		want           []string
	}{
		{"no attack set", `"max": 18}, "attackSet": "ranged"`, `"max": 18}`, []string{`"bow"`, "attack set"}},
		{"unknown attack set", `"max": 18}, "attackSet": "ranged"`, `"max": 18}, "attackSet": "magic"`, []string{`"bow"`, `"magic"`}},
		{"no primary", `"primary": {"mechanic": "sweep"`, `"second": {"mechanic": "sweep"`, []string{`"melee"`, `"primary"`}},
		{"unknown mechanic", `"mechanic": "shot"`, `"mechanic": "spell"`, []string{`"ranged"`, `"primary"`, `"spell"`}},
		{"no number of a shot", `, "boltRangePx": 360`, ``, []string{`"ranged"`, `"primary"`, "boltRangePx"}},
		{"no number of a sweep", `"reachPx": 34, `, ``, []string{`"melee"`, `"primary"`, "reachPx"}},
		{"number of a sweep in a shot", `"boltRadiusPx": 5`, `"reachPx": 5, "boltRadiusPx": 5`, []string{`"ranged"`, "reachPx"}},
		{"distance of the script", `"boltRadiusPx": 5`, `"startPx": 5, "boltRadiusPx": 5`, []string{`"ranged"`, "startPx"}},
		{"distance that the script keeps", `"reachPx": 34`, `"keepAwayPx": 5, "reachPx": 34`, []string{`"melee"`, "keepAwayPx"}},
		{"damage of a set", `"reachPx": 34`, `"damage": 5, "reachPx": 34`, []string{`"melee"`, "damage"}},
		{"no damage", `"damage": {"min": 34, "max": 56}, `, ``, []string{`"longsword"`, "damage"}},
		{"a single damage", `{"min": 34, "max": 56}`, `34`, []string{"damage"}},
		{"least damage of 0", `"min": 34`, `"min": 0`, []string{`"longsword"`, "min"}},
		{"least damage below 0", `"min": 34`, `"min": -3`, []string{`"longsword"`, "min"}},
		{"no least damage", `"min": 34, `, ``, []string{`"longsword"`, "min"}},
		{"most damage under the least", `"max": 56`, `"max": 33`, []string{`"longsword"`, "max"}},
		{"no most damage", `, "max": 56`, ``, []string{`"longsword"`, "max"}},
		{"no stamina", `, "stamina": 12`, ``, []string{`"bow"`, "stamina"}},
		{"primary with another mechanic", `"windupMs": 240`, `"mechanic": "shot", "windupMs": 240`, []string{`"longsword"`, `"shot"`, `"sweep"`}},
		{"primary with the numbers of another mechanic", `"windupMs": 240`, `"boltRangePx": 300, "windupMs": 240`, []string{`"longsword"`, "boltRangePx"}},
		{"primary with a damage", `"windupMs": 240`, `"damage": 5, "windupMs": 240`, []string{`"longsword"`, "damage"}},
		{"primary with a distance of the script", `"windupMs": 240`, `"startPx": 5, "windupMs": 240`, []string{`"longsword"`, "startPx"}},
		{"primary with a misspelt number", `"windupMs": 240`, `"windup": 240`, []string{`"longsword"`, "windup"}},
		{"primary with no time", `"windupMs": 240`, `"windupMs": 0`, []string{`"longsword"`, "windupMs"}},
		{"primary with a reach below 0", `"reachPx": 60`, `"reachPx": -1`, []string{`"greatsword"`, "reachPx"}},
		{"no name", `"name": "Bow", `, ``, []string{`"bow"`, "name"}},
		{"no cell", `"cell": "W", `, ``, []string{`"bow"`, "cell"}},
		{"cell of an enemy", `"cell": "W"`, `"cell": "A"`, []string{`"bow"`, "cell"}},
		{"cell of the blocks", `"cell": "W"`, `"cell": "B"`, []string{`"bow"`, "cell"}},
		{"cell of checkpoints", `"cell": "W"`, `"cell": "C"`, []string{`"bow"`, "cell"}},
		{"cell of another weapon", `"cell": "W"`, `"cell": "L"`, []string{`"bow"`, "cell"}},
		{"cell of one that a boss leaves", `"name": "Greatsword"`, `"name": "Greatsword", "cell": "G"`, []string{`"greatsword"`, "cell"}},
		{"none of what a boss leaves", `"weapon": "greatsword"`, `"cell": "G", "weapon": "club"`, []string{`"warden"`, `"greatsword"`}},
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

// AC1.2: what a sweep takes depends on the weapon alone. TestMelee_ReachArcFactionAndWalls has the rest.
func TestWeapon_Damage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		weapon *Weapon
		want   int
	}{{nil, 25}, {Longsword, 35}} {
		room, hero := field(t, empty(60, 40), "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		room.settle(enemy, 400, 400)
		room.put(hero, 440, 400)
		wantWeapon, wantEquipped := "sword", ""
		if tt.weapon != nil {
			wantEquipped = room.arm(hero, tt.weapon).GetID()
			wantWeapon = tt.weapon.ID
		}
		hits := ofType(room.attack(hero, enemy), EventActorHit)
		if len(hits) != 1 || hits[0].Data["damage"] != tt.want || enemy.health != Skeleton.MaxHealth-tt.want {
			t.Errorf("%s: hits %v, health %d, want one hit of %d", wantWeapon, hits, enemy.health, tt.want)
		}
		if state := hero.GetState(); state[StateWeapon] != wantWeapon || state[StateEquipped] != wantEquipped {
			t.Errorf("the state says weapon %v, item %v, want %q and %q", state[StateWeapon], state[StateEquipped], wantWeapon, wantEquipped)
		}
	}
}

// AC1.1: a bow shoots after its wind-up, in the direction from when that began, at the first enemy in the
// way, through heroes.
func TestBow_ShootsEnemiesOnly(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "EE")
	friend, near, far := room.join("ben"), room.enemy(0), room.enemy(1)
	for _, enemy := range []*Actor{near, far} {
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
	}
	room.put(hero, 200, 400)
	room.put(friend, 300, 400)
	room.settle(near, 400, 400)
	room.settle(far, 450, 400)
	room.arm(hero, Bow)

	room.look(hero, 0)
	room.key(hero, "SPACE", true)
	room.run(tick)
	room.look(hero, 2) // Too late for this shot
	room.run(240 * time.Millisecond)
	if hero.swing() != SwingWindup || len(room.bolts()) != 0 {
		t.Fatalf("after 240 ms the hero is in %q with %d bolts, want its wind-up", hero.swing(), len(room.bolts()))
	}
	room.run(tick)
	bolts := room.bolts()
	if len(bolts) != 1 {
		t.Fatalf("%d bolts after the wind-up, want 1", len(bolts))
	}
	state := bolts[0].GetState()
	if state["dx"] != 420.0 || state["dy"] != 0.0 || state["rad"] != 5.0 || state[StateFaction] != string(FactionHeroes) {
		t.Errorf("the bolt has the state %v, want 420 px/s to the right by the heroes", state)
	}
	hits := ofType(room.run(time.Second), EventActorHit)
	if len(hits) != 1 || hits[0].Data["objectID"] != near.GetID() || hits[0].Data["attackerID"] != "ann" || hits[0].Data["damage"] != 15 {
		t.Errorf("hits %v, want one of 15 on the near enemy", hits)
	}
	if near.health != Skeleton.MaxHealth-15 || far.health != Skeleton.MaxHealth || friend.health != Hero.MaxHealth || hero.health != Hero.MaxHealth {
		t.Errorf("health: near %d, far %d, friend %d, hero %d; want only the near enemy hit", near.health, far.health, friend.health, hero.health)
	}
	if len(room.bolts()) != 0 {
		t.Error("the bolt goes on after its hit")
	}

	// Without anybody in its way it flies its range
	room.put(near, 60, 60)
	room.look(hero, math.Pi)
	room.put(hero, 1000, 600)
	room.act(hero, types.Action{Type: "click", X: 900, Y: 600, IsDown: true})
	room.run(260*time.Millisecond + tick)
	bolt := room.bolts()[0]
	if room.run(time.Second); math.Abs(bolt.x-640) > 0.01 || len(room.bolts()) != 0 {
		t.Errorf("the bolt ends at x = %v, want 640", bolt.x)
	}
}

// AC1.3: a bolt in flight keeps its damage and its side, and its shooter gets the kill while it is there.
func TestBolt_ShooterChanged_KeepsDamage(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		change   func(room *testRoom, hero *Actor, bow *Item)
		wantKill bool
	}{
		{"nothing", func(*testRoom, *Actor, *Item) {}, true},
		{"drops the bow", func(room *testRoom, hero *Actor, bow *Item) {
			hero.doing = "" // The attack is over
			room.act(hero, types.Action{Type: "drop", Target: bow.GetID()})
			if room.run(tick); hero.weapon() != Sword {
				room.t.Fatal("the hero still has the bow")
			}
		}, true},
		{"dies", func(room *testRoom, hero *Actor, _ *Item) {
			hero.health = 0
			if room.run(tick); !hero.dead {
				room.t.Fatal("the hero lives")
			}
		}, true},
		{"leaves", func(room *testRoom, _ *Actor, _ *Item) { room.leave("ann") }, false},
	} {
		room, hero := field(t, empty(60, 40), "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		room.settle(enemy, 500, 400)
		room.put(hero, 200, 400)
		enemy.health = 15
		bow := room.arm(hero, Bow)
		room.act(hero, types.Action{Type: "click", X: enemy.x, Y: enemy.y, IsDown: true})
		room.untilSwing(hero, SwingWindup)
		room.untilSwing(hero, SwingRecovery)
		tt.change(room, hero, bow)
		if len(room.bolts()) != 1 {
			t.Fatalf("%s: %d bolts in flight, want 1", tt.name, len(room.bolts()))
		}
		events := room.run(time.Second)
		if hits := ofType(events, EventActorHit); len(hits) != 1 || hits[0].Data["damage"] != 15 || !enemy.dead {
			t.Errorf("%s: hits %v, want one of 15 that kills", tt.name, hits)
		}
		stats, isThere := room.rules.Stats()["ann"]
		if isThere != tt.wantKill || (isThere && (stats["kills"] != 1 || stats["damage"] != 15)) {
			t.Errorf("%s: the statistics of the shooter are %v", tt.name, stats)
		}
		if room.rules.RoomState() != (RoomState{TotalKills: 1}) {
			t.Errorf("%s: the room counts %v", tt.name, room.rules.RoomState())
		}
	}
}

// AC1.4: an enemy that is shot from out of its sight goes to where the shot came from, and not to where
// its shooter went meanwhile.
func TestEnemy_ShotFromAfar_ChasesShooter(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy := room.enemy(0)
	room.settle(enemy, 300, 400)
	room.put(hero, 640, 400)
	room.arm(hero, Bow)
	if room.run(time.Second); enemy.x != 300 || enemy.brain.target != nil {
		t.Fatal("the enemy sees the hero already")
	}
	room.act(hero, types.Action{Type: "click", X: enemy.x, Y: enemy.y, IsDown: true})
	room.untilSwing(hero, SwingWindup)
	room.untilSwing(hero, SwingRecovery)
	room.put(hero, 640, 780) // Out of its sight for good
	nearest := math.Inf(1)
	var events []*game_objects.GameEvent
	for range 400 {
		events = append(events, room.run(tick)...)
		nearest = min(nearest, enemy.distanceTo(640, 400))
	}
	if len(ofType(events, EventActorHit)) != 1 {
		t.Fatal("the bolt did not hit")
	}
	if nearest > Skeleton.RadiusPx+2 {
		t.Errorf("the enemy comes as near as %v px to where the shooter stood", nearest)
	}

	// Whoever is not there any more is not chased
	room, hero = field(t, empty(60, 40), "E")
	enemy = room.enemy(0)
	room.settle(enemy, 300, 400)
	room.put(hero, 640, 400)
	room.apply(room.rules.loose(aimed(hero, math.Pi), attackOf(Bow))[0])
	room.leave("ann")
	if room.run(2 * time.Second); enemy.health != Skeleton.MaxHealth-15 || enemy.x != 300 {
		t.Errorf("the enemy has health %d and is at x = %v, want hit and at home", enemy.health, enemy.x)
	}
}

func aimed(a *Actor, dir float64) *Actor {
	a.dir = dir
	return a
}

// leave takes a player out of the room, as the engine does: first its object and then the rules' part.
func (r *testRoom) leave(id string) {
	r.t.Helper()
	for _, a := range r.rules.actors {
		// A test may have given it something without the rules
		a.hasChanged = a.hasChanged || a.GetID() == id
	}
	if !r.options.Training {
		r.save()
	}
	r.objects = slices.DeleteFunc(r.objects, func(object game_objects.GameObject) bool { return object.GetID() == id })
	hero := r.rules.actors[slices.IndexFunc(r.rules.actors, func(a *Actor) bool { return a.GetID() == id })]
	r.keepsakes[hero.owner()], r.leftAt[hero.owner()] = r.rules.PlayerLeft(id), r.clock.Now()
}

// rejoin brings back a player that left.
func (r *testRoom) rejoin(id string) *Actor {
	return r.enter(engine.Join{PlayerID: id, Name: id, Username: id})
}
