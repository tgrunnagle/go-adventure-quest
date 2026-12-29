package quest

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

func (r *testRoom) pickup(hero *Actor) { r.act(hero, types.Action{Type: "pickup"}) }

func (r *testRoom) equip(hero *Actor, id string) {
	r.act(hero, types.Action{Type: "equip", Target: id})
}

func (r *testRoom) drop(hero *Actor, id string) {
	r.act(hero, types.Action{Type: "drop", Target: id})
}

// itemIs fails the test unless clients get that an item lies or last lay at a place and who holds it.
func itemIs(t *testing.T, what string, item *Item, x, y float64, owner string) {
	t.Helper()
	state := item.GetState()
	if state["x"] != x || state["y"] != y || state[StateOwner] != owner {
		t.Errorf("%s: %s is at (%v, %v) of %q, want (%v, %v) of %q", what, item.GetID(), state["x"], state["y"], state[StateOwner], x, y, owner)
	}
}

// The nearest item in reach that no wall hides is picked up, one with each action.
func TestPickup_NearestInReach(t *testing.T) {
	t.Parallel()
	wall := empty(60, 40)
	for y := range 38 {
		wall = with(wall, 20, y, 'B') // From x = 400 to 420
	}
	room, hero := field(t, wall, "")
	room.put(hero, 440, 400)
	hidden := room.lay("hidden", Bow, 390, 400) // Out of reach, but not of a hero beside the wall
	far, near := room.lay("far", Bow, 475, 400), room.lay("near", Longsword, 440, 430)
	outside := room.lay("outside", Bow, 440, 441)
	room.put(hero, 435, 400)
	hidden.x = 399
	for _, want := range []*Item{near, far} {
		if room.pickup(hero); want.holder != nil {
			t.Fatal("an item is held before the tick")
		}
		if room.run(tick); want.holder != hero {
			t.Fatalf("the hero does not hold %s", want.GetID())
		}
	}
	room.pickup(hero)
	if room.run(tick); hidden.holder != nil || outside.holder != nil {
		t.Error("the hero holds an item that is behind a wall or out of its reach")
	}
	if hero.weapon() != Sword {
		t.Error("a pickup equips the item")
	}
	itemIs(t, "held", near, 440, 430, "ann")
	if at := near.GetBoundingShape().GetCenter(); at.X != hero.x || at.Y != hero.y {
		t.Errorf("the place of a held item is %v, want that of its hero", at)
	}
}

// Of items at one place the one with the smallest ID is picked up, whatever their order in the room.
func TestPickup_SamePlace_SmallestID(t *testing.T) {
	t.Parallel()
	for _, ids := range [][]string{{"a", "b"}, {"b", "a"}} {
		room, hero := field(t, empty(60, 40), "")
		room.put(hero, 440, 400)
		for _, id := range ids {
			room.lay(id, Bow, 450, 400)
		}
		room.pickup(hero)
		room.run(tick)
		for _, item := range room.rules.items {
			if held := item.holder == hero; held != (item.GetID() == "a") {
				t.Errorf("items %v: whether the hero holds %s is %v", ids, item.GetID(), held)
			}
		}
	}
}

// Clients get an item only when it changes, however much its hero walks.
func TestItem_SentOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "")
	item := room.lay("bow", Bow, hero.x, hero.y)
	sent := func() int {
		room.clock.Advance(tick)
		count := 0
		for _, object := range room.rules.AfterTick(room.objects).Updated {
			if object == game_objects.GameObject(item) {
				count++
			}
		}
		return count
	}
	sent()
	room.key(hero, "W", true)
	for _, tt := range []struct {
		what   string
		action func()
		want   int
	}{
		{"nothing", func() {}, 0},
		{"pickup", func() { room.pickup(hero) }, 1},
		{"a step", func() {}, 0},
		{"equip", func() { room.equip(hero, "bow") }, 0},
		{"drop", func() { room.drop(hero, "bow") }, 1},
		{"after it", func() {}, 0},
	} {
		tt.action()
		if got := sent(); got != tt.want {
			t.Errorf("%s: the item is sent %d times, want %d", tt.what, got, tt.want)
		}
	}
}

// AC2.3: whoever joined first gets it, whoever asked first.
func TestPickup_SameTick_OneOwner(t *testing.T) {
	t.Parallel()
	for _, order := range [][]int{{0, 1}, {1, 0}} {
		room, ann := field(t, empty(60, 40), "")
		heroes := []*Actor{ann, room.join("ben")}
		item := room.lay("bow", Bow, 400, 400)
		room.put(heroes[0], 430, 400)
		room.put(heroes[1], 401, 400) // Nearer, which does not count
		for _, i := range order {
			room.pickup(heroes[i])
		}
		room.run(tick)
		itemIs(t, fmt.Sprintf("asked in the order %v", order), item, 400, 400, "ann")
		if item.holder != ann {
			t.Error("the holder is not the hero that the state names")
		}
	}
}

// AC2.4: an action during an attack waits for its end. Only the newest is kept.
func TestEquip_DuringAttack_Waits(t *testing.T) {
	t.Parallel()
	begin := func(weapon *Weapon) (*testRoom, *Actor, *Actor, *Item) {
		room, hero := field(t, empty(60, 40), "E")
		enemy := room.enemy(0)
		enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
		room.settle(enemy, 400, 400)
		room.put(hero, 440, 400)
		item := room.arm(hero, weapon)
		if weapon == Bow {
			hero.equipped = nil // Begins with the sword
		}
		room.act(hero, types.Action{Type: "click", X: enemy.x, Y: enemy.y, IsDown: true})
		room.run(tick)
		if hero.swing() != SwingWindup {
			t.Fatalf("the hero is in %q, want its wind-up", hero.swing())
		}
		return room, hero, enemy, item
	}

	// From the sword to the bow, with the next attack pressed before this one ends
	room, hero, enemy, bow := begin(Bow)
	room.equip(hero, bow.GetID())
	room.run(300 * time.Millisecond)
	if enemy.health != Skeleton.MaxHealth-25 || hero.weapon() != Sword {
		t.Errorf("in the attack: health %d with the weapon %s, want a blow of the sword", enemy.health, hero.weapon().ID)
	}
	room.key(hero, "SPACE", true)
	room.run(80 * time.Millisecond)
	if hero.swing() != SwingRecovery || hero.weapon() != Sword {
		t.Fatalf("the hero is in %q with the weapon %s just before the end of the attack", hero.swing(), hero.weapon().ID)
	}
	room.run(tick)
	if hero.swing() != SwingWindup || hero.weapon() != Bow {
		t.Fatalf("the hero is in %q with the weapon %s after the attack, want the next one with the bow", hero.swing(), hero.weapon().ID)
	}
	if room.untilSwing(hero, SwingRecovery); len(room.bolts()) != 1 {
		t.Error("the attack that was pressed meanwhile did not shoot")
	}

	// Dropping the longsword does not make its blow weaker, and it falls where the hero is then
	room, hero, enemy, longsword := begin(Longsword)
	room.drop(hero, longsword.GetID())
	room.run(300 * time.Millisecond)
	if enemy.health != Skeleton.MaxHealth-35 || longsword.holder != hero || hero.weapon() != Longsword {
		t.Errorf("in the attack: health %d, want a blow of 35 by a hero that holds the longsword", enemy.health)
	}
	room.run(120 * time.Millisecond)
	itemIs(t, "after the attack", longsword, hero.x, hero.y, "")
	if hero.weapon() != Sword {
		t.Error("the hero does not have the sword after it dropped its weapon")
	}

	// The newest action replaces the one that waits
	room, hero, _, bow = begin(Bow)
	room.equip(hero, bow.GetID())
	room.drop(hero, bow.GetID())
	room.equip(hero, "")
	if room.run(time.Second); hero.weapon() != Sword || bow.holder != hero {
		t.Error("an action that a newer one replaced was applied")
	}

	// In a tick so long that the blow falls and the attack ends in it, the blow has its weapon still
	room, hero, enemy, _ = begin(Longsword)
	room.equip(hero, "")
	room.clock.Advance(time.Second)
	room.rules.AfterTick(room.objects)
	if enemy.health != Skeleton.MaxHealth-35 || hero.weapon() != Sword {
		t.Errorf("after one long tick: health %d with the weapon %s, want a blow of 35 and then the sword", enemy.health, hero.weapon().ID)
	}
}

// inRoom reports whether an item is an object of the room.
func (r *testRoom) inRoom(item *Item) bool {
	return slices.Contains(r.objects, game_objects.GameObject(item))
}

// Death keeps the items. So does leaving or spectating, for the username, but in a training room it puts
// them on the ground.
func TestItems_DeathAndLeave(t *testing.T) {
	t.Parallel()
	begin := func() (*testRoom, *Actor, *Item, *Item) {
		room, hero := field(t, empty(60, 40), "")
		room.put(hero, 400, 400)
		other := room.lay("other", Longsword, 300, 300)
		other.giveTo(hero)
		return room, hero, room.arm(hero, Bow), other
	}

	room, hero, bow, other := begin()
	hero.health = 0
	room.run(tick)
	if !hero.dead || hero.weapon() != Bow {
		t.Error("the dead hero does not have its weapon")
	}
	room.run(Hero.Respawn + tick)
	if hero.dead || hero.weapon() != Bow || bow.holder != hero || other.holder != hero {
		t.Error("the hero does not come back with its items and its weapon")
	}
	itemIs(t, "after death", other, 300, 300, "ann")

	// An action that waits for an attack is gone with the life of the hero
	room.key(hero, "SPACE", true)
	room.run(tick)
	room.drop(hero, bow.GetID())
	hero.health = 0
	room.run(Hero.Respawn + 2*tick)
	if hero.dead || bow.holder != hero {
		t.Error("the drop that waited when the hero died was applied")
	}

	// A lost connection. An action that waits for an attack is done after it all the same
	room, hero, bow, other = begin()
	room.key(hero, "D", true)
	hero.Handle(room.rules.ReleaseInput("ann"), nil)
	room.run(time.Second)
	if hero.weapon() != Bow || bow.holder != hero || other.holder != hero {
		t.Error("the hero lost items with its connection")
	}
	room.key(hero, "SPACE", true)
	room.run(tick)
	room.equip(hero, other.GetID())
	hero.Handle(room.rules.ReleaseInput("ann"), nil)
	if room.run(tick); hero.swing() == "" || hero.weapon() != Bow {
		t.Fatal("the equip does not wait for the attack")
	}
	room.run(time.Second)
	if hero.weapon() != Longsword || bow.holder != hero || other.holder != hero {
		t.Error("the equip that waited when the connection was lost was not applied, or items are lost")
	}

	for _, dead := range []bool{false, true} {
		room, hero, bow, other = begin()
		hero.checkpoint = newCheckpoint("fire", 700, 500)
		if dead {
			hero.health = 0
			room.run(tick)
		}
		room.drop(hero, bow.GetID())
		room.leave("ann")
		what := fmt.Sprintf("left, dead: %v", dead)
		// Nobody else gets them, wherever the hero was or they lay
		ben := room.join("ben")
		for _, at := range []place{{400, 400}, {300, 300}} {
			room.put(ben, at.x, at.y)
			room.pickup(ben)
			room.run(tick)
		}
		if room.inRoom(bow) || room.inRoom(other) || bow.holder != hero || other.holder != hero {
			t.Errorf("%s: the items are in the room, or another hero has them", what)
		}
		// A new player under the same username, who has an ID of its own
		back := room.rules.NewPlayer(engine.Join{PlayerID: "ann-2", Name: "Ann", Username: "ann"}).(*Actor)
		room.AddObject(back)
		if back.dead || back.health != Hero.MaxHealth || back.distanceTo(700, 500) > SpawnSpacingPx+1 {
			t.Errorf("%s: comes back at (%v, %v) with health %d, want its checkpoint and full health", what, back.x, back.y, back.health)
		}
		room.run(tick)
		if back.weapon() != Bow || back.GetState()[StateCheckpoint] != "fire" || !room.inRoom(bow) || !room.inRoom(other) {
			t.Errorf("%s: whoever comes back does not have the bow in hand, its items and its checkpoint", what)
		}
		itemIs(t, what, bow, bow.x, bow.y, "ann-2")
		itemIs(t, what, other, 300, 300, "ann-2")
		if len(room.rules.away) != 0 {
			t.Errorf("%s: something is still kept for a name that is back", what)
		}

		// Spectating keeps them too, and brings the hero back after the usual time only
		room.leave("ann-2")
		if room.inRoom(bow) || room.inRoom(other) {
			t.Errorf("%s: the items of a spectator are in the room", what)
		}
		back = room.rejoin("ann")
		if room.run(tick); !back.dead {
			t.Errorf("%s: a spectator that plays again is alive at once", what)
		}
		room.run(Hero.Respawn + tick)
		if back.dead || back.weapon() != Bow || bow.holder != back || other.holder != back || back.distanceTo(700, 500) > SpawnSpacingPx+1 {
			t.Errorf("%s: a spectator that plays again does not have its items, weapon and checkpoint", what)
		}
	}

	for _, dead := range []bool{false, true} {
		room, hero, bow, other = begin()
		room.options.Training = true
		if dead {
			hero.health = 0
			room.run(tick)
		}
		room.drop(hero, bow.GetID())
		room.leave("ann")
		what := fmt.Sprintf("left a training room, dead: %v", dead)
		itemIs(t, what, bow, 400, 400, "")
		itemIs(t, what, other, 400, 400, "")
		back := room.rejoin("ann")
		room.run(Hero.Respawn + 2*tick)
		if back.dead || back.weapon() != Sword || bow.holder != nil || other.holder != nil {
			t.Errorf("%s: whoever comes back does not begin with the sword alone", what)
		}
	}
}

// AC2.6: actions that make no sense change nothing.
func TestItemActions_Refused(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "E")
	enemy, friend := room.enemy(0), room.join("ben")
	enemy.kind.SpeedPxPerSec, enemy.kind.Attack.Damage = 0, 0
	room.settle(enemy, 800, 700)
	room.put(hero, 400, 400)
	room.put(friend, 200, 400)
	held := room.arm(friend, Bow)
	ground := room.lay("ground", Longsword, 440.5, 400)
	atEnemy := room.lay("at-enemy", Longsword, enemy.x, enemy.y)

	check := func(what string) {
		t.Helper()
		room.run(tick)
		if held.holder != friend || friend.equipped != held || ground.holder != nil || atEnemy.holder != nil || hero.equipped != nil {
			t.Fatalf("%s changed something", what)
		}
		itemIs(t, what, ground, 440.5, 400, "")
	}
	room.pickup(hero)
	check("a pickup out of reach")
	for _, target := range []string{held.GetID(), ground.GetID(), "", "nothing", hero.GetID()} {
		if target != "" {
			room.equip(hero, target)
			check("equip " + target)
		}
		room.drop(hero, target)
		check("drop " + target)
	}
	for _, name := range []string{"pickup", "equip", "drop"} {
		room.act(enemy, types.Action{Type: name, Target: atEnemy.GetID()})
		check(name + " of an enemy")
	}
	if enemy.brain.controlled {
		t.Error("an action with items takes an enemy from its script")
	}
	hero.health = 0
	room.run(tick)
	room.put(hero, 440.5, 400)
	room.pickup(hero)
	check("a pickup of a dead hero")
	friend.health = 0
	room.run(tick)
	room.drop(friend, held.GetID())
	check("a drop of a dead hero")
	room.equip(friend, "")
	check("an equip of a dead hero")
	if room.run(Hero.Respawn + 2*tick); hero.dead || held.holder != friend || friend.equipped != held {
		t.Error("an action of a dead hero was applied when it came back")
	}

	const sent = "summon-<b>"
	_, err := room.rules.ParseAction("ann", types.Action{Type: sent, Target: sent})
	if err != errNoSuchAction { //nolint:errorlint // It must be this very text, which repeats nothing
		t.Errorf("an unknown type gives the error %v", err)
	}
}

// A hero with a checkpoint and nothing else has something to keep too.
func TestLeave_KeepsCheckpoint_WithoutItems(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "")
	hero.checkpoint = newCheckpoint("fire", 700, 500)
	room.leave("ann")

	back := room.rules.NewPlayer(engine.Join{PlayerID: "ann-2", Name: "Ann", Username: "ann"}).(*Actor)
	room.AddObject(back)
	room.run(tick)
	if back.GetState()[StateCheckpoint] != "fire" || back.distanceTo(700, 500) > SpawnSpacingPx+1 {
		t.Errorf("comes back at (%v, %v) with checkpoint %v, want at the fire", back.x, back.y, back.GetState()[StateCheckpoint])
	}
}

// A reset puts the items of a name that is away on the map too, and keeps nothing for the name.
func TestReset_ItemsOfTheAway(t *testing.T) {
	t.Parallel()
	room, hero := field(t, empty(60, 40), "")
	bow := room.lay("bow", Bow, 300, 300)
	bow.giveTo(hero)
	hero.equipped, hero.checkpoint = bow, newCheckpoint("fire", 700, 500)
	bow.x, bow.y = 350, 350
	room.leave("ann")
	room.rules.Reset()
	itemIs(t, "after the reset", bow, 300, 300, "")
	if !room.inRoom(bow) {
		t.Error("the item is not in the room after the reset")
	}
	back := room.join("ann")
	if room.run(tick); back.weapon() != Sword || bow.holder != nil || back.checkpoint != nil {
		t.Error("the name has something of the time before the reset")
	}
}

// AC2.7: whatever heroes do, no item is made or lost, and each has at most one owner.
func TestItems_RandomRun_NoneMadeOrLost(t *testing.T) {
	t.Parallel()
	const ticks = 3000
	gameMap, err := maps.Load(MapArena)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"ann", "ben", "cat", "dan"}

	// play returns the states after each tick, and how often each thing happened
	play := func(seed int64) ([][]map[string]interface{}, map[string]int) {
		room := roomOn(t, engine.Options{InstantRespawn: true}, gameMap)
		script := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: the test needs repeatable draws
		heroes := make(map[string]*Actor)
		for _, id := range ids {
			heroes[id] = room.join(id)
		}
		began := slices.Clone(room.rules.items)
		start := make([]map[string]interface{}, len(began))
		for i, item := range began {
			start[i] = item.GetState()
		}
		did := make(map[string]int)
		var all [][]map[string]interface{}
		for i := range ticks {
			id := ids[script.Intn(len(ids))]
			hero := heroes[id]
			if hero == nil {
				if script.Intn(10) == 0 {
					heroes[id] = room.rejoin(id)
					did["back"]++
				}
			} else {
				item := began[script.Intn(len(began))]
				waits := hero.itemAction != nil
				switch script.Intn(12) {
				case 0, 1:
					// Beside an item, so that there is something to pick up
					if item.holder == nil && !hero.dead {
						room.put(hero, item.x, item.y)
					}
					room.pickup(hero)
				case 2, 3:
					room.equip(hero, item.GetID())
				case 4:
					room.equip(hero, "")
				case 5:
					room.drop(hero, item.GetID())
				case 6, 7, 8:
					room.look(hero, script.Float64()*6)
					room.key(hero, "SPACE", true)
				case 9:
					room.key(hero, moveKeys[script.Intn(len(moveKeys))], script.Intn(2) == 0)
				case 10:
					if script.Intn(4) == 0 {
						hero.health = 0
						did["die"]++
						if waits {
							did["die waiting"]++
						}
					}
				case 11:
					if script.Intn(4) == 0 {
						room.leave(id)
						heroes[id] = nil
						did["leave"]++
						if waits {
							did["leave waiting"]++
						}
					}
				}
			}
			owned, equipped := make(map[*Item]*Actor), make(map[*Actor]*Item)
			for _, item := range began {
				owned[item] = item.holder
			}
			for _, a := range room.rules.actors {
				equipped[a] = a.equipped
			}
			room.run(tick)

			var states []map[string]interface{}
			var items []*Item
			for _, object := range room.objects {
				states = append(states, object.GetState())
				if item, ok := object.(*Item); ok {
					items = append(items, item)
				}
			}
			all = append(all, states)
			if !slices.Equal(room.rules.items, began) {
				t.Fatalf("seed %d, tick %d: the rules have %d items, want the %d they began with", seed, i, len(room.rules.items), len(began))
			}
			for _, item := range began {
				owner := item.GetState()[StateOwner]
				if (item.holder == nil) != (owner == "") || (item.holder != nil && owner != item.holder.GetID()) {
					t.Fatalf("seed %d, tick %d: %s is of %v, who does not hold it", seed, i, item.GetID(), owner)
				}
				// In the room once, or put away for a name that is not there
				want := 1
				if item.holder != nil && !room.rules.isActor(item.holder) {
					want = 0
					if room.rules.away[item.holder.username] != item.holder || heroes[item.holder.username] != nil {
						t.Fatalf("seed %d, tick %d: %s is of a hero that is gone for good", seed, i, item.GetID())
					}
					did["away"]++
				}
				if got := countOf(items, item); got != want {
					t.Fatalf("seed %d, tick %d: %s is %d times in the room, want %d", seed, i, item.GetID(), got, want)
				}
				if owned[item] == nil && item.holder != nil {
					did["pickup"]++
				} else if owned[item] != nil && item.holder == nil {
					did["drop"]++
				}
			}
			for _, a := range room.rules.actors {
				if a.equipped != nil && a.equipped.holder != a {
					t.Fatalf("seed %d, tick %d: %s fights with an item that it does not hold", seed, i, a.GetID())
				}
				if a.equipped != nil && equipped[a] != a.equipped {
					did["equip"]++
				}
			}
		}

		// Some names are away with items when the reset comes
		for _, id := range ids {
			if heroes[id] == nil {
				heroes[id] = room.rejoin(id)
			}
		}
		began[0].giveTo(heroes[ids[0]])
		room.leave(ids[0])
		room.rules.Reset()
		for i, item := range began {
			if !room.inRoom(item) {
				t.Errorf("seed %d: after the reset %s is not in the room", seed, item.GetID())
			}
			if !reflect.DeepEqual(item.GetState(), start[i]) {
				t.Errorf("seed %d: after the reset an item has the state %v, want %v", seed, item.GetState(), start[i])
			}
		}
		for _, a := range room.rules.actors {
			if a.brain == nil && (a.weapon() != Sword || a.GetState()[StateWeapon] != "sword" || a.itemAction != nil) {
				t.Errorf("seed %d: after the reset %s has the weapon %s", seed, a.GetID(), a.weapon().ID)
			}
		}
		return all, did
	}

	first, did := play(1)
	for _, what := range []string{"pickup", "equip", "drop", "die", "leave", "back", "away", "die waiting", "leave waiting"} {
		if did[what] < 3 {
			t.Errorf("%d times %q in the run, which is too few to show anything", did[what], what)
		}
	}
	second, _ := play(1)
	for i := range first {
		if !reflect.DeepEqual(first[i], second[i]) {
			t.Fatalf("the same seed gives other states after tick %d", i)
		}
	}
	if other, _ := play(2); reflect.DeepEqual(first[ticks-1], other[ticks-1]) {
		t.Error("another seed gives the same game: the script does nothing")
	}
}

func countOf[T comparable](all []T, one T) int {
	count := 0
	for _, other := range all {
		if other == one {
			count++
		}
	}
	return count
}
