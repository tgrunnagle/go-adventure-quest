package quest

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
)

const tick = 20 * time.Millisecond

// The enemies of the data file
var (
	Skeleton, Archer, Brute = enemyKind("skeleton"), enemyKind("archer"), enemyKind("brute")
	Marauder, Hunter        = enemyKind("marauder"), enemyKind("hunter")
	Shieldbearer, Warden    = enemyKind("shieldbearer"), enemyKind("warden")
	Osk                     = enemyKind("osk")
)

// The weapons that heroes have in the tests. Their least and most damage are equal, so that each test can say what a blow
// does. Those of the data file are in realWeapons
var (
	Sword, Longsword = withDamage(defaultWeapon, 25), withDamage(itemWeapon("longsword"), 35)
	Bow, Greatsword  = withDamage(itemWeapon("bow"), 15), withDamage(itemWeapon("greatsword"), 50)
	Mace             = withDamage(itemWeapon("mace"), 70)
)

// withDamage gives a weapon of the rules one damage, before any test runs.
func withDamage(weapon *Weapon, damage int) *Weapon {
	weapon.Damage = DamageRange{Min: damage, Max: damage}
	return weapon
}

// attackOf returns the attack of a weapon of the tests with its damage.
func attackOf(weapon *Weapon) *Attack {
	attack := weapon.Primary
	attack.Damage = weapon.Damage.Min
	return &attack
}

// realWeapons are the weapons as the data file has them, with their ranges of damage, by ID.
var realWeapons = func() map[string]*Weapon {
	sword, items := mustParseItems(itemsFile)
	weapons := map[string]*Weapon{sword.ID: sword}
	for _, weapon := range items {
		weapons[weapon.ID] = weapon
	}
	return weapons
}()

func itemWeapon(id string) *Weapon {
	i := slices.IndexFunc(itemWeapons, func(weapon *Weapon) bool { return weapon.ID == id })
	if i < 0 {
		panic("no such weapon: " + id)
	}
	return itemWeapons[i]
}

func enemyKind(id string) Kind {
	i := slices.IndexFunc(enemyKinds, func(kind Kind) bool { return kind.ID == id })
	if i < 0 {
		panic("no such kind: " + id)
	}
	return enemyKinds[i]
}

// testRoom is a room without a server.
type testRoom struct {
	t       testing.TB
	options engine.Options
	clock   *simclock.ManualClock
	gameMap game_maps.Map
	random  *rand.Rand
	objects []game_objects.GameObject
	rules   *rules
	deaths  []string
	// saved is what the rules have saved of each hero that has something, by whose it is
	saved map[engine.Owner]json.RawMessage
	// keepsakes are what they return of each hero that left, and leftAt when that was
	keepsakes map[engine.Owner]*engine.Keepsake
	leftAt    map[engine.Owner]time.Time
	// passages are those that lead anywhere, and first is the first map of the world if it is not this one
	passages []game_maps.Passage
	first    game_maps.MapType
	// otherMaps are those of the other zones of the world
	otherMaps []game_maps.Map
	// savedZones and zonesRevision are what SavedZones returns
	savedZones    map[game_maps.MapType]json.RawMessage
	zonesRevision int64
}

// newTestRoom returns a room on a map with the rows of a layout. '@' is where heroes start.
func newTestRoom(t testing.TB, options engine.Options, rows ...string) *testRoom {
	t.Helper()
	startX, startY := 0, 0
	for y, row := range rows {
		if x := strings.IndexByte(row, '@'); x >= 0 {
			startX, startY = x, y
		}
	}
	catalog := game_maps.NewCatalog(fstest.MapFS{
		"test.json": {Data: fmt.Appendf(nil, `{"map_name": "Test", "layout_file": "test.txt", "view_size": {"x": %d, "y": %d},
			"screen_size": {"x": 10, "y": 8}, "spawn_indices": [{"x": %d, "y": %d}]}`, len(rows[0]), len(rows), startX, startY)},
		"test.txt": {Data: []byte(strings.Join(rows, "\n"))},
	})
	gameMap, err := catalog.Load("test")
	if err != nil {
		t.Fatal(err)
	}
	return roomOn(t, options, gameMap)
}

func roomOn(t testing.TB, options engine.Options, gameMap game_maps.Map) *testRoom {
	room := &testRoom{t: t, options: options, clock: simclock.NewManualClock(), gameMap: gameMap,
		random:    rand.New(rand.NewSource(1)), //nolint:gosec // G404: the test needs repeatable draws
		saved:     make(map[engine.Owner]json.RawMessage),
		keepsakes: make(map[engine.Owner]*engine.Keepsake), leftAt: make(map[engine.Owner]time.Time)}
	room.rules = Quest{}.NewRuleset(room).(*rules)
	return room
}

func (r *testRoom) RoomID() string                           { return "room" }
func (r *testRoom) Options() engine.Options                  { return r.options }
func (r *testRoom) Clock() game_objects.Clock                { return r.clock }
func (r *testRoom) Map() game_maps.Map                       { return r.gameMap }
func (r *testRoom) Passages() []game_maps.Passage            { return r.passages }
func (r *testRoom) FirstMap() game_maps.MapType              { return cmp.Or(r.first, r.gameMap.GetType()) }
func (r *testRoom) ZoneMaps() []game_maps.Map                { return append(r.otherMaps, r.gameMap) }
func (r *testRoom) Intn(n int) int                           { return r.random.Intn(n) }
func (r *testRoom) Objects() []game_objects.GameObject       { return r.objects }
func (r *testRoom) AddObject(object game_objects.GameObject) { r.objects = append(r.objects, object) }
func (r *testRoom) ReportDeath(playerID, _ string)           { r.deaths = append(r.deaths, playerID) }

func (r *testRoom) SavedZones() (map[game_maps.MapType]json.RawMessage, int64) {
	return r.savedZones, r.zonesRevision
}

// RemoveObject takes out a bolt or an item, the only things that the rules may remove.
func (r *testRoom) RemoveObject(id string) {
	r.t.Helper()
	i := slices.IndexFunc(r.objects, func(object game_objects.GameObject) bool { return object.GetID() == id })
	if i < 0 {
		r.t.Fatalf("the rules removed %s, which is not in the room", id)
	}
	if objectType := r.objects[i].GetObjectType(); objectType != ObjectTypeBolt && objectType != ObjectTypeItem {
		r.t.Fatalf("the rules removed a %s", objectType)
	}
	r.objects = slices.Delete(r.objects, i, i+1)
}

// apply lets an event that makes or destroys an object do that, as the engine does.
func (r *testRoom) apply(event *game_objects.GameEvent) {
	r.t.Helper()
	switch event.EventType {
	case game_objects.EventObjectCreated:
		r.AddObject(event.Data["object"].(game_objects.GameObject))
	case game_objects.EventObjectDestroyed:
		r.RemoveObject(event.Data["objectID"].(string))
	}
}

// bolts returns the bolts that the room has.
func (r *testRoom) bolts() []*Bolt {
	var bolts []*Bolt
	for _, object := range r.objects {
		if bolt, ok := object.(*Bolt); ok {
			bolts = append(bolts, bolt)
		}
	}
	return bolts
}

func (r *testRoom) join(id string) *Actor {
	return r.enter(engine.Join{PlayerID: id, Name: id, Username: id})
}

// enter adds the hero of a join, with what is saved for its player, as the engine does.
func (r *testRoom) enter(join engine.Join) *Actor {
	owner := engine.NewOwner(join.Account, join.Username)
	join.Saved = r.saved[owner]
	if keepsake := r.keepsakes[owner]; keepsake != nil && r.clock.Now().Sub(r.leftAt[owner]) < keepsake.For {
		join.Keepsake, join.KeptFor = keepsake, r.clock.Now().Sub(r.leftAt[owner])
	}
	delete(r.keepsakes, owner)
	hero := r.rules.NewPlayer(join).(*Actor)
	r.AddObject(hero)
	return hero
}

// save takes over what the rules say has changed of the heroes.
func (r *testRoom) save() engine.Changes {
	r.t.Helper()
	changes, err := r.rules.Save()
	if err != nil {
		r.t.Fatal(err)
	}
	for owner, hero := range changes.Heroes {
		if hero == nil {
			delete(r.saved, owner)
		} else {
			r.saved[owner] = hero
		}
	}
	return changes
}

// act sends an action of a player, as the engine does.
func (r *testRoom) act(hero *Actor, action types.Action) {
	r.t.Helper()
	event, err := r.rules.ParseAction(hero.GetID(), action)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, object := range r.objects {
		if slices.Contains(object.GetEventTypes(), event.EventType) {
			object.Handle(event, r.objects)
		}
	}
}

func (r *testRoom) key(hero *Actor, key string, isDown bool) {
	r.act(hero, types.Action{Type: "key", Key: key, IsDown: isDown})
}

// run lets time pass and returns the events of it.
func (r *testRoom) run(d time.Duration) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for range d / tick {
		r.clock.Advance(tick)
		raised := r.rules.AfterTick(r.objects).Events
		for _, event := range raised {
			r.apply(event)
		}
		events = append(events, raised...)
	}
	return events
}

// attack lets a hero strike once towards another actor and waits until it can strike again.
func (r *testRoom) attack(hero, at *Actor) []*game_objects.GameEvent {
	r.act(hero, types.Action{Type: "click", X: at.x, Y: at.y, IsDown: true})
	return r.run(Sword.Primary.Windup + Sword.Primary.Recovery + tick)
}

func (r *testRoom) enemy(i int) *Actor {
	r.t.Helper()
	for _, a := range r.rules.actors {
		if a.brain != nil {
			if i == 0 {
				return a
			}
			i--
		}
	}
	r.t.Fatal("no such enemy")
	return nil
}

// put moves an actor to a place, as for a test that is not about the way there.
func (r *testRoom) put(a *Actor, x, y float64) {
	a.x, a.y = x, y
	r.rules.place(a)
}

func ofType(events []*game_objects.GameEvent, eventType game_objects.EventType) []*game_objects.GameEvent {
	var found []*game_objects.GameEvent
	for _, event := range events {
		if event.EventType == eventType {
			found = append(found, event)
		}
	}
	return found
}

func empty(width, height int) []string {
	rows := make([]string, height)
	for i := range rows {
		rows[i] = strings.Repeat(".", width)
	}
	return rows
}

// with returns the rows with a character in a cell.
func with(rows []string, x, y int, cell byte) []string {
	rows = slices.Clone(rows)
	row := []byte(rows[y])
	row[x] = cell
	rows[y] = string(row)
	return rows
}

func TestHero_EightDirections_SameSpeed(t *testing.T) {
	t.Parallel()
	diagonal := Hero.SpeedPxPerSec / math.Sqrt2
	for keys, want := range map[string][2]float64{
		"W": {0, -Hero.SpeedPxPerSec}, "A": {-Hero.SpeedPxPerSec, 0}, "S": {0, Hero.SpeedPxPerSec}, "D": {Hero.SpeedPxPerSec, 0},
		"WA": {-diagonal, -diagonal}, "WD": {diagonal, -diagonal}, "SA": {-diagonal, diagonal}, "SD": {diagonal, diagonal},
		"": {0, 0}, "AD": {Hero.SpeedPxPerSec, 0}, "DA": {-Hero.SpeedPxPerSec, 0},
	} {
		room := newTestRoom(t, engine.Options{}, with(empty(40, 40), 20, 20, '@')...)
		hero := room.join("ann")
		startX, startY := hero.x, hero.y
		for _, key := range keys {
			room.key(hero, string(key), true)
		}
		room.run(time.Second)
		if math.Abs(hero.x-startX-want[0]) > 0.01 || math.Abs(hero.y-startY-want[1]) > 0.01 {
			t.Errorf("keys %q move by (%v, %v) in 1 s, want %v", keys, hero.x-startX, hero.y-startY, want)
		}
		for _, key := range keys {
			room.key(hero, string(key), false)
		}
		stoppedX := hero.x
		if room.run(time.Second); hero.x != stoppedX {
			t.Errorf("keys %q: the hero walks on without them", keys)
		}
	}
}

func TestHero_Wall_SlidesAlongAndNeverLeavesTheMap(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{},
		"BBBBBBBBBB",
		"B........B",
		"B...@....B",
		"B........B",
		"B........B",
		"BBBBBBBBBB")
	hero := room.join("ann")
	room.key(hero, "D", true)
	room.key(hero, "S", true)
	room.run(3 * time.Second)
	if wantX, wantY := 180-Hero.RadiusPx, 100-Hero.RadiusPx; math.Abs(hero.x-wantX) > 0.01 || math.Abs(hero.y-wantY) > 0.01 {
		t.Errorf("the hero is at (%v, %v), want in the corner (%v, %v)", hero.x, hero.y, wantX, wantY)
	}
	if hero.dx != 0 || hero.dy != 0 {
		t.Errorf("in the corner the state says speed (%v, %v), want 0", hero.dx, hero.dy)
	}
}

func TestMelee_ReachArcFactionAndWalls(t *testing.T) {
	t.Parallel()
	wall := with(empty(20, 20), 11, 10, 'B')
	for _, tt := range []struct {
		name       string
		rows       []string
		offX, offY float64
		want       bool
	}{
		{"in front", empty(20, 20), 50, 0, true},
		{"out of reach", empty(20, 20), 70, 0, false},
		{"beside", empty(20, 20), 0, 50, false},
		{"behind", empty(20, 20), -40, 0, false},
		{"in front, behind a wall", wall, 55, 0, false},
		// 14 px to the edge of the hero, 34 px of reach and 14 px of the skeleton
		{"straight ahead, at the end of the reach", empty(20, 20), 62, 0, true},
		{"straight ahead, past the reach", empty(20, 20), 62.1, 0, false},
		// 1.05 rad of the arc, and the 0.36 that a body of 14 px covers at 40 px
		{"its side in the arc", empty(20, 20), 40 * math.Cos(1.40), 40 * math.Sin(1.40), true},
		{"its side in the arc, on the other side", empty(20, 20), 40 * math.Cos(1.40), -40 * math.Sin(1.40), true},
		{"beside the arc", empty(20, 20), 40 * math.Cos(1.41), 40 * math.Sin(1.41), false},
		{"beside the arc, on the other side", empty(20, 20), 40 * math.Cos(1.41), -40 * math.Sin(1.41), false},
		// The corner of the sector at the end of the reach is 48 px away
		{"at the corner of the arc", empty(20, 20), 61.9 * math.Cos(1.05), 61.9 * math.Sin(1.05), true},
		{"its side past the corner of the arc", empty(20, 20), 61.9 * math.Cos(1.15), 61.9 * math.Sin(1.15), false},
		{"behind, over the middle of the hero", empty(20, 20), -13.9, 0, true},
		{"behind, beside the middle of the hero", empty(20, 20), -14.1, 0, false},
	} {
		room := newTestRoom(t, engine.Options{}, with(with(tt.rows, 1, 1, 'E'), 2, 18, '@')...)
		hero, friend, enemy := room.join("ann"), room.join("ben"), room.enemy(0)
		enemy.kind.SpeedPxPerSec = 0
		room.put(hero, 200, 210)
		room.put(friend, 200+tt.offX, 210+tt.offY)
		room.put(enemy, 200+tt.offX, 210+tt.offY)
		room.act(hero, types.Action{Type: "direction", Direction: 0})
		room.key(hero, "SPACE", true)
		events := ofType(room.run(Sword.Primary.Windup+tick), EventActorHit)

		wantHealth := Skeleton.MaxHealth
		if tt.want {
			wantHealth -= Sword.Damage.Min
		}
		if enemy.health != wantHealth || (len(events) == 1) != tt.want {
			t.Errorf("%s: enemy health %d after %d hits, want %d", tt.name, enemy.health, len(events), wantHealth)
		}
		if friend.health != Hero.MaxHealth {
			t.Errorf("%s: the blow harmed a hero", tt.name)
		}
	}
}

// AC3.1: also for the sweep of an enemy, whichever way it looks.
func TestMelee_SkeletonTouchesHero(t *testing.T) {
	t.Parallel()
	for _, dir := range []float64{0, 1, math.Pi, -math.Pi / 2} {
		// 0.8 rad of its arc, and the 0.36 that the hero covers at 40 px
		for off, want := range map[float64]bool{0: true, 1.15: true, -1.15: true, 1.16: false, -1.16: false, math.Pi: false} {
			room := newTestRoom(t, engine.Options{}, with(with(empty(20, 20), 1, 1, 'E'), 2, 18, '@')...)
			hero, enemy := room.join("ann"), room.enemy(0)
			room.put(enemy, 200, 210)
			room.put(hero, 200+40*math.Cos(dir+off), 210+40*math.Sin(dir+off))
			enemy.dir = dir
			hits := ofType(room.rules.sweep(enemy, enemy.attack()), EventActorHit)
			if (len(hits) == 1) != want || (hero.health < Hero.MaxHealth) != want {
				t.Errorf("%v rad from its direction %v: %d hits, health %d, want a hit: %v", off, dir, len(hits), hero.health, want)
			}
		}
	}
}

// Holding the key or pressing it all the time gives no more blows than the attack takes time for, and
// the hero stands still in one.
func TestMelee_OneBlowAtATime_HeroStandsStill(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(20, 20), 12, 10, 'E'), 1, 1, '@')...)
	hero, enemy := room.join("ann"), room.enemy(0)
	enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
	room.put(hero, enemy.x-40, enemy.y)
	room.act(hero, types.Action{Type: "direction", Direction: 0})
	room.key(hero, "W", true)
	startY := hero.y
	var hits int
	const presses = 100
	for range presses {
		room.key(hero, "SPACE", true)
		hits += len(ofType(room.run(tick), EventActorHit))
	}
	attack := Sword.Primary.Windup + Sword.Primary.Recovery
	if most := int(presses*tick/attack) + 1; hits < most-2 || hits > most {
		t.Errorf("%d blows in %v, want about %d", hits, presses*tick, most)
	}
	if walked := startY - hero.y; walked > 5*Hero.SpeedPxPerSec*tick.Seconds() {
		t.Errorf("the hero walked %v px while it struck", walked)
	}
}

// A hero strikes where it looked when the blow began, and then looks where its player points.
func TestMelee_TurnInABlow_WaitsForItsEnd(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(20, 20), 10, 10, '@')...)
	hero := room.join("ann")
	room.act(hero, types.Action{Type: "direction", Direction: 1})
	room.key(hero, "SPACE", true)
	room.run(tick)
	room.act(hero, types.Action{Type: "direction", Direction: 2})
	if room.run(Sword.Primary.Windup); hero.dir != 1 {
		t.Errorf("the hero turned to %v in its blow", hero.dir)
	}
	if room.run(Sword.Primary.Recovery + tick); hero.dir != 2 {
		t.Errorf("after the blow the hero looks to %v, want 2", hero.dir)
	}
}

// AC1.5 of the stamina: when each blow falls and what it takes is as it was before heroes had stamina.
func TestEnemy_SeesHero_ChasesAndStrikes(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, 'E'), 28, 20, '@')...)
	enemy, hero := room.enemy(0), room.join("ann")
	before := enemy.distanceTo(hero.x, hero.y)
	room.run(time.Second)
	if now := enemy.distanceTo(hero.x, hero.y); now > before-Skeleton.SpeedPxPerSec*0.9 {
		t.Errorf("after 1 s the enemy is %v px away, was %v: it does not come", now, before)
	}
	events := room.run(4 * time.Second)
	if hits := ofType(events, EventActorHit); len(hits) == 0 || hits[0].Data["objectID"] != "ann" || hero.health >= Hero.MaxHealth {
		t.Errorf("the enemy did not strike the hero: %d hits, health %d", len(hits), hero.health)
	}

	room = newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, 'E'), 28, 20, '@')...)
	enemy = room.enemy(0)
	room.join("ann")
	start := room.clock.Now()
	var blows []time.Duration
	for range 6 * time.Second / tick {
		for _, hit := range ofType(room.run(tick), EventActorHit) {
			blows = append(blows, room.clock.Now().Sub(start))
			if hit.Data["damage"] != 20 {
				t.Errorf("a blow takes %v health, want 20", hit.Data["damage"])
			}
		}
	}
	if want := []time.Duration{1980 * time.Millisecond, 3100 * time.Millisecond, 4220 * time.Millisecond, 5340 * time.Millisecond}; !slices.Equal(blows, want) {
		t.Errorf("the blows fall after %v, want %v", blows, want)
	}
	for _, key := range []string{StateStamina, StateMaxStamina} {
		if value, exists := enemy.GetStateValue(key); exists {
			t.Errorf("an enemy has the state %s: %v", key, value)
		}
	}
}

func TestEnemy_HeroUnseen_StaysHome(t *testing.T) {
	t.Parallel()
	behindWall := with(empty(40, 40), 20, 20, 'E')
	for y := range 40 {
		behindWall = with(behindWall, 24, y, 'B')
	}
	for name, room := range map[string]*testRoom{
		"far away":      newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, 'E'), 37, 20, '@')...),
		"behind a wall": newTestRoom(t, engine.Options{}, with(behindWall, 28, 20, '@')...),
	} {
		enemy := room.enemy(0)
		room.join("ann")
		if room.run(5 * time.Second); enemy.distanceTo(enemy.brain.homeX, enemy.brain.homeY) > arrivedPx {
			t.Errorf("%s: the enemy left its home", name)
		}
	}
}

func TestEnemy_HeroGetsAway_GoesHome(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(90, 30), 10, 15, 'E'), 18, 15, '@')...)
	enemy, hero := room.enemy(0), room.join("ann")
	room.run(time.Second)
	if enemy.brain.target != hero {
		t.Fatal("the enemy does not chase the hero")
	}
	room.put(hero, 1700, 300)
	room.run(8 * time.Second)
	if enemy.brain.target != nil || enemy.distanceTo(enemy.brain.homeX, enemy.brain.homeY) > arrivedPx {
		t.Errorf("the enemy is at (%v, %v), want back home", enemy.x, enemy.y)
	}
}

func TestEnemies_ChaseOneHero_KeepApart(t *testing.T) {
	t.Parallel()
	rows := with(empty(40, 40), 30, 20, '@')
	for y := 18; y < 23; y++ {
		rows = with(rows, 20, y, 'E')
	}
	room := newTestRoom(t, engine.Options{}, rows...)
	hero := room.join("ann")
	hero.health = 1 << 20
	room.run(6 * time.Second)
	for i := range 5 {
		for j := range i {
			if a, b := room.enemy(i), room.enemy(j); a.distanceTo(b.x, b.y) < Skeleton.RadiusPx {
				t.Errorf("enemies %d and %d are %v px apart", i, j, a.distanceTo(b.x, b.y))
			}
		}
	}
}

func TestKill_EveryoneWhoHarmed_GetsIt(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, 'E'), 2, 2, '@')...)
	enemy := room.enemy(0)
	enemy.kind.Attack.Damage, enemy.kind.SpeedPxPerSec = 0, 0
	ann, ben := room.join("ann"), room.join("ben")
	room.join("cat")
	room.put(ann, enemy.x-40, enemy.y)
	room.put(ben, enemy.x+40, enemy.y)

	var events []*game_objects.GameEvent
	events = append(events, room.attack(ben, enemy)...)
	for !enemy.dead {
		events = append(events, room.attack(ann, enemy)...)
	}
	died := ofType(events, EventActorDied)
	if len(died) != 1 || !reflect.DeepEqual(died[0].Data["killerIDs"], []string{"ben", "ann"}) {
		t.Fatalf("deaths %v, want one by ben and ann", died)
	}
	if hits, want := len(ofType(events, EventActorHit)), Skeleton.MaxHealth/Sword.Damage.Min; hits != want {
		t.Errorf("the enemy took %d blows, want %d", hits, want)
	}
	stats := room.rules.Stats()
	if stats["ann"]["kills"] != 1 || stats["ben"]["kills"] != 1 || stats["cat"]["kills"] != 0 {
		t.Errorf("kills = %v, want 1 for ann and ben only", stats)
	}
	if kills, _ := ann.GetStateValue(StateKills); kills != 1 {
		t.Errorf("the state of ann says %v kills, want 1", kills)
	}
	if state := room.rules.RoomState(); state != (RoomState{TotalKills: 1}) {
		t.Errorf("room state = %v, want 1 kill", state)
	}

	room.put(ann, 60, 60)
	room.put(ben, 60, 100)
	room.run(Skeleton.Respawn - 2*time.Second)
	if !enemy.dead {
		t.Error("the enemy is back too early")
	}
	room.run(3 * time.Second)
	if enemy.dead || enemy.health != Skeleton.MaxHealth || len(enemy.harmedBy) != 0 {
		t.Error("the enemy did not come back whole")
	}
}

// AC3.1 of the stamina: one that dies in a roll comes back with its full stamina, and stands.
func TestHero_Dies_ComesBackAtItsCheckpoint(t *testing.T) {
	t.Parallel()
	rows := with(with(with(empty(60, 40), 5, 5, '@'), 30, 10, 'C'), 50, 30, 'C')
	room := newTestRoom(t, engine.Options{}, rows...)
	hero, friend := room.join("ann"), room.join("ben")
	first, second := room.rules.checkpoints[0], room.rules.checkpoints[1]
	start := room.gameMap.GetRespawnLocations()[0]

	dieAt := func(x, y float64) {
		t.Helper()
		room.put(hero, x, y)
		room.key(hero, "D", false)
		room.setStamina(hero, 26)
		room.dodge(hero, 0)
		if room.run(tick); hero.act() != ActRoll {
			t.Fatal("the hero does not roll")
		}
		hero.health = 0
		if died := ofType(room.run(tick), EventActorDied); len(died) != 1 {
			t.Fatalf("%d deaths, want 1", len(died))
		}
		x = hero.x
		room.key(hero, "D", true)
		if room.run(Hero.Respawn - 2*tick); !hero.dead || hero.x != x {
			t.Fatalf("the hero is not lying where it died before its time")
		}
		room.key(hero, "D", false)
		if room.run(4 * tick); hero.dead || hero.health != Hero.MaxHealth {
			t.Fatal("the hero did not come back whole")
		}
		staminaIs(t, "back to life", hero, 100)
		backX := hero.x
		if act, _ := hero.GetStateValue(StateAct); act != "" {
			t.Errorf("back to life the hero is in %q", act)
		}
		if room.run(4 * tick); hero.x != backX {
			t.Error("back to life the hero goes on with its roll")
		}
	}
	near := func(what string, x, y float64) {
		t.Helper()
		if hero.distanceTo(x, y) > SpawnSpacingPx+1 {
			t.Errorf("%s: the hero comes back at (%v, %v), want near (%v, %v)", what, hero.x, hero.y, x, y)
		}
	}

	dieAt(1000, 700)
	near("without a checkpoint", start.X, start.Y)
	if hero.distanceTo(friend.x, friend.y) < 2*Hero.RadiusPx {
		t.Error("the hero comes back inside another one")
	}
	room.put(hero, first.x+20, first.y)
	room.run(tick)
	dieAt(1000, 700)
	near("after the first checkpoint", first.x, first.y)
	room.put(hero, second.x, second.y-20)
	room.run(tick)
	dieAt(700, 700)
	near("after the second checkpoint", second.x, second.y)
	if id, _ := hero.GetStateValue(StateCheckpoint); id != second.GetID() {
		t.Errorf("the state names the checkpoint %v, want %v", id, second.GetID())
	}
	if deaths := room.rules.Stats()["ann"]["deaths"]; deaths != 3 || len(room.deaths) != 3 {
		t.Errorf("%v deaths in the statistics and %d reported, want 3", deaths, len(room.deaths))
	}
}

// AC3.1 of the stamina: a hero that is reset in a roll has its full stamina, and stands.
func TestReset_PutsEverythingBack(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(with(empty(40, 40), 20, 20, 'E'), 5, 5, '@'), 30, 30, 'C')...)
	hero, enemy := room.join("ann"), room.enemy(0)
	startX, startY := hero.x, hero.y
	room.put(hero, room.rules.checkpoints[0].x, room.rules.checkpoints[0].y)
	room.key(hero, "D", true)
	room.run(time.Second)
	hero.stats.kills = 4
	enemy.health = 0
	room.run(tick)
	room.setStamina(hero, 30)
	room.dodge(hero, 0)
	room.run(tick)
	staminaIs(t, "in a roll", hero, 5)
	room.strikeAhead(hero) // Waits for the end of the roll
	if hero.act() != ActRoll {
		t.Fatal("the hero does not roll")
	}

	room.rules.Reset()
	staminaIs(t, "after the reset", hero, 100)
	if act, _ := hero.GetStateValue(StateAct); act != "" {
		t.Errorf("after the reset the hero is in %q", act)
	}
	if hero.x != startX || hero.y != startY || hero.checkpoint != nil || enemy.dead || enemy.x != enemy.brain.homeX {
		t.Error("the reset did not put hero and enemy back")
	}
	if stats := room.rules.Stats()["ann"]; stats["kills"] != 0 || room.rules.RoomState() != (RoomState{}) {
		t.Errorf("counts after the reset: %v, %v", stats, room.rules.RoomState())
	}
	if room.run(tick); hero.swing() != "" {
		t.Error("a press from before the reset becomes an attack")
	}
	if room.run(time.Second); hero.x != startX {
		t.Error("the hero walks on with a key or a roll from before the reset")
	}
}

func TestPlayerLeft_EnemyForgetsIt(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(with(empty(40, 40), 20, 20, 'E'), 25, 20, '@')...)
	hero, enemy := room.join("ann"), room.enemy(0)
	room.run(200 * time.Millisecond)
	if enemy.brain.target != hero {
		t.Fatal("the enemy does not chase the hero")
	}
	room.rules.PlayerLeft("ann")
	room.run(tick)
	_, hasStats := room.rules.Stats()["ann"]
	if enemy.brain.target != nil || room.rules.ViewArea("ann") != nil || hasStats {
		t.Error("the rules still know a hero that left")
	}
}

func TestInputReleased_HeroStops(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(40, 40), 20, 20, '@')...)
	hero := room.join("ann")
	room.key(hero, "D", true)
	room.run(100 * time.Millisecond)
	hero.Handle(room.rules.ReleaseInput("ann"), nil)
	x := hero.x
	if room.run(time.Second); hero.x != x {
		t.Error("the hero walks on after its player's connection is gone")
	}
}

func TestParseAction_Refused(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(10, 10), 5, 5, '@')...)
	for _, action := range []types.Action{
		{Type: "teleport"}, {Type: "key", Key: "Q"}, {Type: "click", Button: 2, IsDown: true}, {Type: "click", X: 1e300, IsDown: true},
	} {
		if event, err := room.rules.ParseAction("ann", action); err == nil {
			t.Errorf("%+v gives %v, want an error", action, event)
		}
	}
}

// AC1.2 of the slanted view: wherever the hero is, its player is sent every place that a screen of up to 800x450
// can show, with 100 px to spare along x and y, but not one 720 px to the east.
func TestViewArea_FollowsTheHero(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(50, 40), 25, 20, '@')...)
	hero := room.join("ann")
	const spare = 100 - 1e-6
	for _, at := range []geo.Point{{X: 500, Y: 400}, {X: 10, Y: 10}, {X: 990, Y: 10}, {X: 10, Y: 790}, {X: 990, Y: 790}} {
		room.put(hero, at.X, at.Y)
		area := room.rules.ViewArea("ann")
		for _, view := range [][2]float64{{800, 450}, {600, 450}, {800, 335}, {450, 450}} {
			// Over the whole screen with the hero in its middle, both edges included
			for i := range 21 {
				for j := range 21 {
					right, down := view[0]*(float64(i)/20-0.5), view[1]*(float64(j)/20-0.5)
					// The reverse of right = 0.7 (x - y), down = 0.35 (x + y)
					x, y := at.X+(right/0.7+down/0.35)/2, at.Y+(down/0.35-right/0.7)/2
					for _, by := range [][2]float64{{spare, 0}, {-spare, 0}, {0, spare}, {0, -spare}} {
						if !area.Contains(x+by[0], y+by[1]) {
							t.Fatalf("hero at %v: (%v, %v) shows in a view of %v, but the area is %+v", at, x, y, view, *area)
						}
					}
				}
			}
		}
		if area.Contains(at.X+720, at.Y) {
			t.Errorf("hero at %v: a place 720 px to the east is sent in %+v", at, *area)
		}
	}
}

// AC2.2: every shipped map is closed, and everybody stands on free ground. The Vale is larger than the
// screen and full of enemies; the arena is one screen, on which one skeleton, archer and brute see the start.
// AC2.8 of the items: a hero can walk to each of them. AC3.8 of the marauder: nobody sees the start of the
// Ruins, and a hero can meet each of its enemies alone. AC3.3 of the hunter: it is one of them.
func TestShippedMaps(t *testing.T) {
	t.Parallel()
	shipped, err := maps.Names()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Sorted(slices.Values(shipped)), []string{string(MapArena), string(MapCrypt), string(MapMoor), string(MapParish), string(MapRuins), string(MapVale)}) {
		t.Fatalf("the maps are %v", shipped)
	}
	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range shipped {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mapType := game_maps.MapType(name)
			gameMap, err := maps.Load(mapType)
			if err != nil {
				t.Fatal(err)
			}
			room := roomOn(t, engine.Options{}, gameMap)
			checkClosed(t, room)
			if i := slices.IndexFunc(metadata, func(md *game_maps.MapMetadata) bool { return md.MapType == mapType }); i < 0 {
				t.Error("the map has no metadata")
			} else {
				checkFires(t, room, metadata[i])
			}
			if gates := gatesWithoutBoss(room); len(gates) != 0 {
				t.Errorf("the boss of the gates %v is not on the map", gates)
			}
			kinds := make(map[string]int)
			for _, a := range room.rules.actors {
				kinds[a.kind.ID]++
			}
			bosses := 0
			for _, kind := range enemyKinds {
				if kind.Boss != nil {
					bosses++
				}
			}
			enemies := len(room.rules.actors)
			for _, id := range []string{"ann", "ben", "cat", "dan"} {
				room.join(id)
			}
			for i, a := range room.rules.actors {
				if room.rules.solids.Overlaps(a.x, a.y, a.kind.RadiusPx) {
					t.Errorf("%s stands in a wall", a.GetID())
				}
				for _, other := range room.rules.actors[:i] {
					if a.distanceTo(other.x, other.y) < a.kind.RadiusPx+other.kind.RadiusPx {
						t.Errorf("%s stands in %s", a.GetID(), other.GetID())
					}
				}
			}

			items := checkItems(t, room)

			sizeX, sizeY := gameMap.GetSize()
			screenX, screenY := gameMap.GetCanvasSize()
			switch mapType {
			case MapMoor:
				if sizeX < 120*20 || sizeY < 90*20 || screenX != 800 || screenY != 600 {
					t.Errorf("the map has %dx%d px on a screen of %dx%d, want at least 2400x1800 on one of 800x600", sizeX, sizeY, screenX, screenY)
				}
				if enemies < 15 || enemies > 20 || len(kinds) != len(enemyKinds)-bosses {
					t.Errorf("%d enemies, %v, want 15 to 20 with some of each kind but the bosses", enemies, kinds)
				}
				for _, kind := range enemyKinds {
					if kind.Boss != nil && kinds[kind.ID] != 0 {
						t.Errorf("%s is on the Moor", kind.ID)
					}
				}
				if len(room.rules.checkpoints) != 3 {
					t.Errorf("%d checkpoints, want 3", len(room.rules.checkpoints))
				}
				if items["longsword"] != 1 || items["bow"] != 1 || len(items) != 2 {
					t.Errorf("the items are %v, want a longsword and a bow", items)
				}
			case MapCrypt:
				// AC2.3: with any other known theme it would be drawn as another zone
				if theme := room.gameMap.GetTheme(); theme != "crypt" {
					t.Errorf("the theme is %q, want crypt", theme)
				}
				checkCrypt(t, room, enemies)
				if items["longsword"] != 1 || items["bow"] != 1 || len(items) != 2 {
					t.Errorf("the items are %v, want a longsword and a bow", items)
				}
			case MapParish:
				checkParish(t, room, enemies)
				if items["longsword"] != 1 || items["bow"] != 1 || len(items) != 2 {
					t.Errorf("the items are %v, want a longsword and a bow", items)
				}
			case MapVale:
				if enemies != 15 || kinds["skeleton"] < 3 || kinds["archer"] < 3 || kinds["brute"] < 3 || kinds["shieldbearer"] != 2 {
					t.Errorf("%d enemies, %v, want 15 with at least 3 of each older kind and 2 shieldbearers", enemies, kinds)
				}
				// The browser tests count on what the others than the shieldbearer are
				for id, want := range map[string]Kind{
					"enemy-66-14": Shieldbearer, "enemy-30-9": Skeleton, "enemy-24-28": Skeleton, "enemy-12-37": Skeleton, "enemy-5-28": Archer,
				} {
					if i := slices.IndexFunc(room.rules.actors, func(a *Actor) bool { return a.GetID() == id }); i < 0 || room.rules.actors[i].kind != want {
						t.Errorf("the map has no %s that is a %s", id, want.ID)
					}
				}
				if len(room.rules.checkpoints) < 3 {
					t.Errorf("%d checkpoints, want at least 3", len(room.rules.checkpoints))
				}
				if items["longsword"] != 2 || items["bow"] != 2 || len(items) != 2 {
					t.Errorf("the items are %v, want two longswords and two bows", items)
				}
			case MapArena:
				if sizeX != 800 || sizeY != 600 || screenX != 800 || screenY != 600 {
					t.Errorf("the map has %dx%d px on a screen of %dx%d, want one screen of 800x600", sizeX, sizeY, screenX, screenY)
				}
				if enemies != 3 || kinds["skeleton"] != 1 || kinds["archer"] != 1 || kinds["brute"] != 1 {
					t.Errorf("%d enemies, %v, want one of each kind", enemies, kinds)
				}
				if items["longsword"] != 1 || items["bow"] != 1 || len(items) != 2 {
					t.Errorf("the items are %v, want a longsword and a bow", items)
				}
				start := gameMap.GetRespawnLocations()[0]
				for _, a := range room.rules.actors[:enemies] {
					if a.distanceTo(start.X, start.Y) > SightPx || room.rules.solids.Blocks(a.x, a.y, start.X, start.Y) {
						t.Errorf("%s does not see the start", a.GetID())
					}
					if start.X >= screenHalf(screenX) || a.x <= screenHalf(screenX) {
						t.Errorf("the start is at x = %v and %s at %v, want them on two sides", start.X, a.GetID(), a.x)
					}
				}
			case MapRuins:
				if sizeX != 800 || sizeY != 600 || screenX != 800 || screenY != 600 {
					t.Errorf("the map has %dx%d px on a screen of %dx%d, want one screen of 800x600", sizeX, sizeY, screenX, screenY)
				}
				if enemies != 4 || kinds["skeleton"] != 1 || kinds["marauder"] != 2 || kinds["hunter"] != 1 {
					t.Errorf("%d enemies, %v, want a skeleton, two marauders and a hunter", enemies, kinds)
				}
				start := gameMap.GetRespawnLocations()[0]
				seen := func(a *Actor, at place) bool {
					return a.distanceTo(at.x, at.y) <= SightPx && !room.rules.solids.Blocks(a.x, a.y, at.x, at.y)
				}
				for i, a := range room.rules.actors[:enemies] {
					if seen(a, place{start.X, start.Y}) {
						t.Errorf("%s sees the start", a.GetID())
					}
					// On ground that the others do not see
					reached := walkable(room, func(at place) bool {
						return !slices.ContainsFunc(room.rules.actors[:enemies], func(b *Actor) bool { return b != a && seen(b, at) })
					})
					meets := false
					for at := range reached {
						meets = meets || (seen(a, at) && a.distanceTo(at.x, at.y) < 100)
					}
					if !meets {
						t.Errorf("a hero cannot meet enemy %d, %s, alone", i, a.GetID())
					}
				}
				walls := 0
				for _, object := range room.gameMap.GetOrderedObjects() {
					box := object.GetBoundingShape().(*geo.Polygon).Bounds()
					if box.Left <= 0 || box.Top <= 0 || box.Right >= 800 || box.Bottom >= 600 {
						continue // The wall around the map
					}
					walls++
					// Room for a hero to stand at both ends, and all around. Where another wall joins it, it
					// goes on to the far side of that one
					isWall := func(x, y float64) bool { return room.rules.solids.Overlaps(x, y, 1) }
					left, right := box.Left, box.Right
					for isWall(left-10, box.Top+10) {
						left -= 20
					}
					for isWall(right+10, box.Top+10) {
						right += 20
					}
					if max(right-left, box.Bottom-box.Top) < 200 {
						t.Errorf("the wall %+v is shorter than 200 px", box)
					}
					for _, at := range []place{{left - 30, box.Top - 30}, {right + 30, box.Top - 30}, {left - 30, box.Bottom + 30}, {right + 30, box.Bottom + 30}} {
						if room.rules.solids.Overlaps(at.x, at.y, Hero.RadiusPx) {
							t.Errorf("the ground at (%v, %v), at an end of the wall %+v, is not open", at.x, at.y, box)
						}
					}
				}
				if walls < 2 {
					t.Errorf("%d walls, want some to walk around", walls)
				}
			}
		})
	}
}

// The maps of a world of several zones: each is larger than the screen, each passage leads back and can be walked to
// from the start of the first map, no enemy sees where one comes in, and no ID is there twice.
func TestShippedMaps_Zones(t *testing.T) {
	t.Parallel()
	shipped, err := maps.Names()
	if err != nil {
		t.Fatal(err)
	}
	worlds := 0
	for _, name := range shipped {
		zones, err := maps.Zones(game_maps.MapType(name))
		if err != nil {
			t.Fatal(err)
		}
		if len(zones) == 1 {
			continue
		}
		worlds++
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			passages := make(map[game_maps.MapType]map[string]game_maps.Passage)
			homes := make(map[string]game_maps.MapType)
			for _, zone := range zones {
				gameMap, err := maps.Load(zone)
				if err != nil {
					t.Fatal(err)
				}
				sizeX, sizeY := gameMap.GetSize()
				if screenX, screenY := gameMap.GetCanvasSize(); sizeX <= screenX || sizeY <= screenY {
					t.Errorf("%s has %dx%d px on a screen of %dx%d", zone, sizeX, sizeY, screenX, screenY)
				}
				passages[zone] = make(map[string]game_maps.Passage)
				room := roomOn(t, engine.Options{}, gameMap)
				for _, object := range room.objects {
					if other, exists := homes[object.GetID()]; exists {
						t.Errorf("%s and %s both have %s", other, zone, object.GetID())
					}
					homes[object.GetID()] = zone
				}
				// Gates with a lever stay closed, and those of a boss are open, as they are once it has fallen
				for _, gate := range room.rules.gates {
					room.rules.bossesLeft = append(room.rules.bossesLeft, gate.boss)
				}
				room.rules.openBossGates()
				hall := gameMap.GetHall()
				// The start of a map that is not the first is where one comes in, so all ways begin at a passage
				reached := walkable(room, func(place) bool { return true })
				for _, passage := range gameMap.GetPassages() {
					passages[zone][passage.ID] = passage
					for _, at := range []game_maps.Coords{passage.Center, passage.Arrival} {
						if !reached[place{at.X, at.Y}] {
							t.Errorf("no hero can walk to (%v, %v) of the passage %s of %s", at.X, at.Y, passage.ID, zone)
						}
					}
					if math.Hypot(passage.Arrival.X-passage.Center.X, passage.Arrival.Y-passage.Center.Y) <= PassageTouchPx {
						t.Errorf("one comes in on the passage %s of %s", passage.ID, zone)
					}
					if hall != nil && hall.Contains(passage.Arrival.X, passage.Arrival.Y) {
						t.Errorf("one comes in through %s of %s in the hall of a boss", passage.ID, zone)
					}
					for _, a := range room.rules.actors {
						if a.distanceTo(passage.Arrival.X, passage.Arrival.Y) <= SightPx && !room.rules.solids.Blocks(a.x, a.y, passage.Arrival.X, passage.Arrival.Y) {
							t.Errorf("%s sees who comes in through %s of %s", a.GetID(), passage.ID, zone)
						}
					}
				}
			}
			for zone, ofZone := range passages {
				for id, passage := range ofZone {
					if back := passages[passage.ToMap][passage.ToPassage]; back.ToMap != zone || back.ToPassage != id {
						t.Errorf("the passage %s of %s leads to %s of %s, which leads to %s of %s", id, zone, passage.ToPassage, passage.ToMap, back.ToPassage, back.ToMap)
					}
				}
			}
		})
	}
	// The world of the game can begin on any of its maps
	if worlds != 4 {
		t.Errorf("%d maps have passages, want the Vale, the Moor, the Crypt and the Parish", worlds)
	}
}

// AC1.1: a hero runs from the start of the Vale to the passage without a wound.
func TestVale_WayToTheMoor(t *testing.T) {
	t.Parallel()
	gameMap, err := maps.Load(MapVale)
	if err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, engine.Options{}, gameMap)
	room.passages, room.first = gameMap.GetPassages(), MapVale
	hero, to, began := room.join("ann"), gameMap.GetPassages()[0].Center, room.clock.Now()
	room.key(hero, "S", true)
	for hero.y < to.Y {
		room.run(tick)
	}
	room.key(hero, "S", false)
	room.key(hero, "A", true)
	for hero.distanceTo(to.X, to.Y) > PassageTouchPx {
		if room.run(tick); room.clock.Now().Sub(began) > 5*time.Second {
			t.Fatalf("the hero is at (%v, %v) after 5 s", hero.x, hero.y)
		}
	}
	if hero.health != Hero.MaxHealth {
		t.Errorf("the hero has health %d, want all", hero.health)
	}
}

// checkItems fails the test if a hero cannot walk from the start to an item of the map, and returns how
// many there are of each kind.
func checkItems(t *testing.T, room *testRoom) map[string]int {
	t.Helper()
	reached := walkable(room, func(place) bool { return true })
	items := make(map[string]int)
	for _, item := range room.rules.items {
		items[item.weapon.ID]++
		// All places of the search are middles of cells or edges between them, and items lie in middles
		if !reached[place{item.x, item.y}] {
			t.Errorf("no hero can walk from the start to %s at (%v, %v)", item.GetID(), item.x, item.y)
		}
	}
	return items
}

// walkable returns the places, 10 px apart, to which a hero can walk from the start over ground that is
// allowed.
func walkable(room *testRoom, isAllowed func(at place) bool) map[place]bool {
	start := room.gameMap.GetRespawnLocations()[0]
	return walkableFrom(room, place{start.X, start.Y}, isAllowed)
}

// walkableFrom is walkable from another place. The value of each place is true.
func walkableFrom(room *testRoom, from place, isAllowed func(at place) bool) map[place]bool {
	reached := make(map[place]bool)
	for at := range waysFrom(room, from, isAllowed) {
		reached[at] = true
	}
	return reached
}

// waysFrom returns how many steps of 10 px along the axes a hero has to go from a place to each one that it can walk to.
func waysFrom(room *testRoom, from place, isAllowed func(at place) bool) map[place]int {
	const stepPx = 10.0
	steps := map[place]int{from: 0}
	for next := []place{from}; len(next) > 0; next = next[1:] {
		for _, to := range []place{
			{next[0].x - stepPx, next[0].y}, {next[0].x + stepPx, next[0].y},
			{next[0].x, next[0].y - stepPx}, {next[0].x, next[0].y + stepPx},
		} {
			if _, isKnown := steps[to]; !isKnown && isAllowed(to) && !room.rules.solids.Overlaps(to.x, to.y, Hero.RadiusPx) {
				steps[to] = steps[next[0]] + 1
				next = append(next, to)
			}
		}
	}
	return steps
}

func screenHalf(size int) float64 { return float64(size) / 2 }

// checkClosed fails the test if the map of a room is open anywhere on its edge.
func checkClosed(t *testing.T, room *testRoom) {
	t.Helper()
	sizeX, sizeY := room.gameMap.GetSize()
	const cellPx = int(constants.BlockSizeUnitPixels)
	walls := make(map[[2]int]bool)
	for _, mark := range room.gameMap.GetMarks('B') {
		walls[[2]int{mark.Column, mark.Row}] = true
	}
	columns, rows := sizeX/cellPx, sizeY/cellPx
	for x := range columns {
		for y := range rows {
			if isEdge := x == 0 || y == 0 || x == columns-1 || y == rows-1; isEdge && !walls[[2]int{x, y}] {
				t.Errorf("the wall around the map is open at cell (%d, %d)", x, y)
			}
		}
	}
}

// AC1.4 of #28: whatever goes straight at the edge of a shipped map from inside stops at its wall, also in
// one long step: heroes and enemies, which slide, and charges and bolts, which end there.
func TestSolids_MapEdge(t *testing.T) {
	t.Parallel()
	shipped, err := maps.Names()
	if err != nil {
		t.Fatal(err)
	}
	radii := map[string]float64{
		"hero": Hero.RadiusPx, "skeleton": Skeleton.RadiusPx, "archer": Archer.RadiusPx, "brute": Brute.RadiusPx,
		"marauder": Marauder.RadiusPx, "bolt": Archer.Attack.BoltRadiusPx,
	}
	for _, name := range shipped {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gameMap, err := maps.Load(game_maps.MapType(name))
			if err != nil {
				t.Fatal(err)
			}
			room := roomOn(t, engine.Options{}, gameMap)
			sizeX, sizeY := gameMap.GetSize()
			const wall = constants.BlockSizeUnitPixels
			right, bottom := float64(sizeX)-wall, float64(sizeY)-wall
			for what, radius := range radii {
				for _, edge := range []struct {
					name             string
					alongX, alongY   bool
					x, y, wayX, wayY float64
				}{
					{name: "left", alongY: true, x: wall + radius, wayX: -1},
					{name: "right", alongY: true, x: right - radius, wayX: 1},
					{name: "top", alongX: true, y: wall + radius, wayY: -1},
					{name: "bottom", alongX: true, y: bottom - radius, wayY: 1},
				} {
					stopped := 0
					for along := wall + radius; along <= max(right, bottom)-radius; along += 5 {
						// Where it must stop, and a place 40 px before that
						x, y := edge.x, edge.y
						if edge.alongX {
							x = along
						} else {
							y = along
						}
						fromX, fromY := x-40*edge.wayX, y-40*edge.wayY
						if x > right-radius || y > bottom-radius || room.rules.solids.Overlaps(fromX, fromY, radius) || room.rules.solids.Blocks(fromX, fromY, x, y) {
							continue
						}
						for _, length := range []float64{45, 3000} {
							atX, atY := room.rules.solids.Slide(fromX, fromY, radius, length*edge.wayX, length*edge.wayY)
							if math.Hypot(atX-x, atY-y) > 0.01 {
								t.Fatalf("%s: a %s slides %v px from (%v, %v) to (%v, %v), want (%v, %v)", edge.name, what, length, fromX, fromY, atX, atY, x, y)
							}
							atX, atY, free := room.rules.travel(fromX, fromY, radius, length*edge.wayX, length*edge.wayY)
							if free || math.Hypot(atX-x, atY-y) > 0.01 {
								t.Fatalf("%s: a %s flies %v px from (%v, %v) to (%v, %v), free %v, want it to end at (%v, %v)", edge.name, what, length, fromX, fromY, atX, atY, free, x, y)
							}
						}
						stopped++
					}
					if stopped < 20 {
						t.Errorf("%s: a %s was tried at %d places only", edge.name, what, stopped)
					}
				}
			}
		})
	}
}

// The client draws a map whose theme it does not know as its default one, so a typo in the file of a map
// would go unnoticed.
func TestShippedMaps_ThemeIsKnownToClient(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("../../../frontend"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("the game client is not next to the backend")
	}
	client, err := os.ReadFile("../../../frontend/public/RoomThemes.js")
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := maps.Metadata()
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range metadata {
		if md.Theme == "" || !strings.Contains(string(client), "\n    "+md.Theme+": {") {
			t.Errorf("map %q has the theme %q, which is not a key of ROOM_THEMES", md.MapName, md.Theme)
		}
	}
}

// seededFight is a scripted fight of four heroes on a map.
type seededFight struct {
	mapType game_maps.MapType
	// nearEnemies are those that the heroes begin at, or if there are none, starts are where they begin
	nearEnemies []string
	starts      []place
	// isDeathless is whether nobody ever dies
	isDeathless bool
	// afterReset is whether the fight is one after a reset, in a room that has been played in
	afterReset bool
}

// play plays the fight, tick by tick. After each tick it calls check with the states of everything
// and the events of the tick.
func (f seededFight) play(t testing.TB, seed int64, ticks int, check func(room *testRoom, tick int, states []map[string]interface{}, events []*game_objects.GameEvent)) {
	gameMap, err := maps.Load(f.mapType)
	if err != nil {
		t.Fatal(err)
	}
	room := roomOn(t, engine.Options{}, gameMap)
	script := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: the test needs repeatable draws
	heroes := []*Actor{room.join("ann"), room.join("ben"), room.join("cat"), room.join("dan")}
	// Both begin at one time of the clock. After the strikes the heroes rest, as a reset leaves the pause of their stamina
	const before = 3 * time.Second
	if f.afterReset {
		for range before / tick / 3 {
			for _, hero := range heroes {
				room.strikeAhead(hero)
			}
			room.run(tick)
		}
		room.run(before - before/3)
		room.rules.Reset()
	} else {
		room.clock.Advance(before)
		room.rules.Reset()
	}
	room.random.Seed(seed)
	// Strikes draw their damage, also those with the sword, as with the weapons of the data file
	for _, item := range room.rules.items {
		item.weapon = realWeapons[item.weapon.ID]
	}
	for _, hero := range heroes {
		room.arm(hero, realWeapons["sword"])
	}
	attributes := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: the test needs repeatable draws
	skills := rand.New(rand.NewSource(seed + 1)) //nolint:gosec // G404: the test needs repeatable draws
	uses := rand.New(rand.NewSource(seed + 4))   //nolint:gosec // G404: the test needs repeatable draws
	var usable []string
	for _, skill := range levels.skills {
		if skill.Active != nil {
			usable = append(usable, skill.ID)
		}
	}
	// spend lets a hero spend its points so that it can use the active skills of its weapon, until it moves them around
	spend := func(hero *Actor) {
		room.act(hero, types.Action{Type: "resetAttributes"})
		room.act(hero, types.Action{Type: "resetSkills"})
		for _, attribute := range []string{"str", "dex", "con", "int"} {
			room.raise(hero, attribute, 10)
		}
		for _, skill := range []string{"vigor", "bulwark", "bulwark", "bash", "whirl", "heavy", "volley", "challenge", "firebolt", "fireball", "icebolt", "nova", "lightning", "chain"} {
			room.learn(hero, skill, 1)
		}
		room.setStamina(hero, 100) // Which the many strikes leave little of
		hero.setMana(100)
	}
	for _, hero := range heroes {
		hero.xp = levels.start(6)
		// So that guards cost less until a hero takes its points back
		room.raise(hero, "con", 10)
		room.learn(hero, "vigor", 1)
		room.learn(hero, "bulwark", 2)
	}
	for i, at := range f.starts {
		room.put(heroes[i], at.x, at.y)
	}
	if f.isDeathless {
		for _, a := range room.rules.actors {
			a.health = 1 << 30
		}
	}
	for i, id := range f.nearEnemies {
		j := slices.IndexFunc(room.rules.actors, func(a *Actor) bool { return a.GetID() == id })
		if j < 0 {
			t.Fatalf("the map has no %s", id)
		}
		home := room.rules.actors[j]
		room.put(heroes[i], home.x+60, home.y+40)
	}
	turnToNearest := func(hero *Actor) {
		var near *Actor
		for _, a := range room.rules.actors {
			if a.kind.Faction != hero.kind.Faction && (near == nil || hero.distanceTo(a.x, a.y) < hero.distanceTo(near.x, near.y)) {
				near = a
			}
		}
		room.look(hero, math.Atan2(near.y-hero.y, near.x-hero.x))
	}
	for i := range ticks {
		hero := heroes[script.Intn(len(heroes))]
		room.key(hero, moveKeys[script.Intn(len(moveKeys))], script.Intn(2) == 0)
		if script.Intn(4) == 0 {
			room.act(hero, types.Action{Type: "direction", Direction: script.Float64() * 6})
			room.key(hero, "SPACE", true)
		}
		if script.Intn(12) == 0 {
			room.dodge(hero, script.Float64()*6)
		}
		if script.Intn(8) == 0 {
			turnToNearest(hero) // So that the guard meets blows
			room.guard(hero, script.Intn(3) > 0)
		}
		if attributes.Intn(10) == 0 {
			hero := heroes[attributes.Intn(len(heroes))]
			room.act(hero, types.Action{
				Type:   []string{"raise", "raise", "raise", "lower", "resetAttributes"}[attributes.Intn(5)],
				Target: levels.Attributes[attributes.Intn(len(levels.Attributes))].ID,
			})
			if f.isDeathless {
				hero.health = 1 << 30 // More than is full, which a point moved has cut
			}
		}
		if skills.Intn(10) == 0 {
			hero := heroes[skills.Intn(len(heroes))]
			room.act(hero, types.Action{
				Type:   []string{"learn", "learn", "learn", "learn", "unlearn", "resetSkills"}[skills.Intn(6)],
				Target: levels.skills[skills.Intn(len(levels.skills))].ID,
			})
			if f.isDeathless {
				hero.health = 1 << 30
			}
		}
		// The skills are for the last part, as they take the stamina that guards need
		if i == ticks*2/3 {
			for j, hero := range heroes {
				hero.xp = levels.start(19)
				if j%2 == 1 {
					hero.equipped.weapon = realWeapons["bow"]
				}
				spend(hero)
			}
		}
		if i > ticks*2/3 && uses.Intn(3) == 0 {
			hero := heroes[uses.Intn(len(heroes))]
			if uses.Intn(4) == 0 {
				spend(hero)
			}
			turnToNearest(hero)
			room.use(hero, usable[uses.Intn(len(usable))])
		}
		events := room.run(tick)
		if f.isDeathless {
			for _, hero := range heroes {
				hero.health = max(hero.health, 1<<29) // Challenge heals to full health, which is less
			}
		}
		states := make([]map[string]interface{}, len(room.objects))
		for j, object := range room.objects {
			states[j] = object.GetState()
		}
		check(room, i, states, events)
	}
}

// AC1.7: equal inputs give equal states after every tick, in a game in which every kind of its map attacks.
// AC2.7 of the marauder: also in one with marauders, which find their way and share out the sides of a hero.
// AC2.5 of the hunter: and with a hunter, which finds firing places.
// AC3.2 of the stamina: rolls are among the inputs. AC2.7 of the guard: so are guards, some of which parry.
// AC2.5 of the attributes: and points that heroes move. AC2.6 of the skills: and ranks.
// AC1.12 of the active skills: and those. AC1.8 of Challenge: and that one. AC2.7 of mana: and
// the spells. AC3.5 of Frost and Lightning: and slow enemies, and a chain. no e2e because determinism shows only in a seeded room.
func TestSameInputs_SameGame(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		seededFight
		// objectTypes are those that the game has
		objectTypes []string
	}{
		// A shieldbearer, a skeleton, an archer and a brute
		{seededFight{mapType: MapVale, nearEnemies: []string{"enemy-66-14", "enemy-12-37", "enemy-84-10", "enemy-74-40"}},
			[]string{ObjectTypeHero, ObjectTypeEnemy, ObjectTypeCheckpoint, ObjectTypeBolt, ObjectTypeItem, ObjectTypeNPC}},
		// The first hero begins where both marauders go after it, and the others apart from it, the last one in
		// sight of the hunter. A marauder also has to find a way around a wall. All live on, so that the
		// marauders go on for the whole game
		{seededFight{mapType: MapRuins, starts: []place{{750, 300}, {60, 500}, {340, 300}, {440, 190}}, isDeathless: true},
			[]string{ObjectTypeHero, ObjectTypeEnemy, ObjectTypeBolt, ObjectTypeItem}},
	} {
		t.Run(string(tt.mapType), func(t *testing.T) {
			t.Parallel()
			const ticks = 3000
			played := func(seed int64) [][]map[string]interface{} {
				all := make([][]map[string]interface{}, 0, ticks)
				tt.play(t, seed, ticks, func(_ *testRoom, _ int, states []map[string]interface{}, _ []*game_objects.GameEvent) {
					all = append(all, states)
				})
				return all
			}
			first, other := played(1), played(2)
			tt.afterReset = true
			for tick, states := range played(1) {
				if !reflect.DeepEqual(states, first[tick]) {
					t.Errorf("after a reset with the same seed the game is another one from tick %d on", tick)
					break
				}
			}
			tt.afterReset = false
			damages := make(map[any]bool)
			foundWay, hasSide, hasRaiders, foundPosts := false, false, false, make(map[place]bool)
			hows, attrs, skills := make(map[any]bool), make(map[any]bool), make(map[string]bool)
			hasBulwark, hasTaunted, hasExploded, hasSlowed, hasChained, used := false, false, false, false, false, make(map[any]bool)
			tt.play(t, 1, ticks, func(room *testRoom, tick int, states []map[string]interface{}, events []*game_objects.GameEvent) {
				for _, event := range ofType(events, EventActorHit) {
					if id, _ := event.Data["attackerID"].(string); !strings.HasPrefix(id, "enemy-") {
						damages[event.Data["damage"]] = true
					}
				}
				for _, event := range ofType(events, EventActorDefended) {
					hows[event.Data["how"]] = true
				}
				hasExploded = hasExploded || len(ofType(events, EventExploded)) > 0
				hasChained = hasChained || slices.ContainsFunc(ofType(events, EventChained), func(e *game_objects.GameEvent) bool { return len(e.Data["points"].([][2]float64)) > 2 })
				hasTaunted = hasTaunted || len(ofType(events, EventActorTaunted)) > 0
				hasSlowed = hasSlowed || slices.ContainsFunc(room.rules.actors, (*Actor).isSlow)
				for _, a := range room.rules.actors {
					if a.brain == nil {
						attrs[a.attributesText()], skills[a.skillsText()] = true, true
						hasBulwark = hasBulwark || a.ranks[levels.skill("bulwark")] > 0
					}
					if a.kind.ID == Hunter.ID && a.brain.hasPost {
						foundPosts[a.brain.post] = true
					}
					if a.kind.ID == Marauder.ID {
						hasRaiders = true
						foundWay = foundWay || (a.brain.target != nil && len(a.brain.way) > 0)
						hasSide = hasSide || a.brain.hasSide
					}
				}
				if !t.Failed() && !reflect.DeepEqual(states, first[tick]) {
					t.Errorf("the same inputs give another game after tick %d", tick)
				}
			})
			if hasRaiders && (!foundWay || !hasSide) {
				t.Errorf("a marauder finds a way to a hero: %v, two share out its sides: %v, want both", foundWay, hasSide)
			}
			if hasRaiders && len(foundPosts) < 2 {
				t.Errorf("the hunter has the firing places %v, want several", foundPosts)
			}
			if reflect.DeepEqual(first[ticks-1], other[ticks-1]) {
				t.Error("other inputs give the same game: the script does nothing")
			}
			if len(damages) < 5 {
				t.Errorf("the hits of a hero do %v damage, want many", damages)
			}
			types, kinds, attacks, acts := make(map[any]bool), make(map[any]bool), make(map[any]bool), make(map[any]bool)
			for _, states := range first {
				for _, state := range states {
					types[state["objectType"]] = true
					acts[state[StateAct]] = true
					used[state[StateUsedSkill]] = true
					if state["objectType"] == ObjectTypeEnemy {
						kinds[state[StateKind]] = true
						attacks[state[StateKind]] = attacks[state[StateKind]] || state[StateSwing] == SwingWindup
					}
					if x, isNumber := state[constants.StateX].(float64); !isNumber || math.IsNaN(x) {
						t.Fatalf("%v is at %v", state["id"], x)
					}
				}
			}
			if !acts[ActRoll] || !acts[ActRecover] || !acts[ActGuard] {
				t.Errorf("the actors are in %v, want them to roll and guard", acts)
			}
			// Where heroes die they are away from the enemies for most of the game
			if tt.isDeathless && (!hows[DefenceBlock] || !hows[DefenceBreak] || !hows[DefenceParry] || !acts[ActStagger]) {
				t.Errorf("the guards give %v, and the actors are in %v; want every way to meet a blow, and staggers", hows, acts)
			}
			if tt.isDeathless && !hasTaunted {
				t.Error("no hero taunts an enemy")
			}
			if !hasExploded {
				t.Error("no spell explodes")
			}
			if !hasChained {
				t.Error("no spell goes on from one enemy to another")
			}
			if !hasSlowed {
				t.Error("no spell slows an enemy")
			}
			if len(attrs) < 20 {
				t.Errorf("the heroes have only %d ways to spend their points", len(attrs))
			}
			if len(skills) < 20 || !hasBulwark {
				t.Errorf("the heroes have only %d ways to spend their skill points, and Bulwark: %v", len(skills), hasBulwark)
			}
			for _, skill := range levels.skills {
				if skill.Active != nil && !used[skill.ID] {
					t.Errorf("no hero uses %s", skill.ID)
				}
			}
			for _, objectType := range tt.objectTypes {
				if !types[objectType] {
					t.Errorf("the game has no %s", objectType)
				}
			}
			if len(types) != len(tt.objectTypes) {
				t.Errorf("the game has the types %v, want %v", types, tt.objectTypes)
			}
			for kind := range kinds {
				if !attacks[kind] {
					t.Errorf("no %v attacks", kind)
				}
			}
		})
	}
}

// BenchmarkTick measures a tick of the rules with four heroes among many enemies, and the slowest tick with
// 15 marauders that need a way around walls, which there is or is not, and with 15 hunters that look for a
// firing place, which there is or is not. Of the Crypt it measures the slowest tick with all its enemies after the heroes.
func BenchmarkTick(b *testing.B) {
	b.Run("the Crypt", benchmarkCrypt)
	b.Run("15 marauders with a way around", func(b *testing.B) { benchmarkSiege(b, true) })
	b.Run("15 marauders without a way", func(b *testing.B) { benchmarkSiege(b, false) })
	b.Run("15 hunters with firing places", func(b *testing.B) { benchmarkSurrounded(b, true) })
	b.Run("15 hunters without one", func(b *testing.B) { benchmarkSurrounded(b, false) })
	for _, enemies := range []int{15, 100, 400} {
		b.Run(fmt.Sprintf("%d enemies", enemies), func(b *testing.B) {
			rows := with(empty(200, 200), 100, 100, '@')
			for i := range enemies {
				rows = with(rows, 5+(i%20)*9, 5+(i/20)*9, 'E')
			}
			room := newTestRoom(b, engine.Options{}, rows...)
			for _, id := range []string{"ann", "ben", "cat", "dan"} {
				room.join(id).health = 1 << 30
			}
			room.run(5 * time.Second)
			b.ResetTimer()
			for b.Loop() {
				room.run(tick)
			}
		})
	}
}
