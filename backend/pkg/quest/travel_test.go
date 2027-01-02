package quest

import (
	"math"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
)

// travel asks for the way to a fire.
func (r *testRoom) travel(hero *Actor, fireID string) {
	r.t.Helper()
	r.act(hero, types.Action{Type: "travel", Target: fireID})
}

// traveller adds a hero that has touched both fires of a travelRoom and that of the other zone, and stands 36 px from the
// west one.
func (r *testRoom) traveller(id string) *Actor {
	r.t.Helper()
	hero := r.join(id)
	hero.fires = []fire{{"home", homeFire}, {"test", eastFire}}
	r.put(hero, westX-CheckpointTouchPx, fireY)
	r.run(tick)
	if hero.checkpoint == nil || hero.checkpoint.GetID() != westFire {
		r.t.Fatalf("the hero has the checkpoint %v, want the west fire", hero.checkpoint)
	}
	return hero
}

// AC1.2: a hero has the same health, stamina, mana, items and cooldowns after it has travelled, in its zone and to another
// one, does nothing any more, and comes back to life at the fire that it travelled to. no e2e because it needs exact
// numbers.
func TestTravel_KeepsWhatItHas(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, to string
		fireX    float64
		fireY    float64
	}{{"in its zone", eastFire, eastX, fireY}, {"to another zone", homeFire, 610, 110}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room := travelRoom(t, false, nil)
			hero := room.traveller("ann")
			room.master(hero, Bow)
			hero.health = 41
			hero.staminaLeft, hero.staminaBackFrom = 60, room.clock.Now().Add(10*time.Second)
			hero.setMana(40)
			hero.coolDown(levels.skill("bash"), time.Minute)
			hero.stats = actorStats{kills: 3, deaths: 2, damage: 70}
			room.act(hero, types.Action{Type: "guard", IsDown: true})
			room.run(tick)
			if !hero.guardUp {
				t.Fatal("the hero has no guard up")
			}
			stamina, mana, stats := hero.stamina(), hero.mana(), hero.stats

			room.travel(hero, tt.to)
			departures := room.departures()
			at, now := room, hero
			if tt.to == homeFire {
				if len(departures) != 1 || departures[0].PlayerID != "ann" || departures[0].To != "home" || departures[0].Passage != "" {
					t.Fatalf("the departures are %+v, want one to home", departures)
				}
				room.leave("ann")
				at = travelRoom(t, true, nil)
				at.saved = room.saved
				at.clock.Advance(time.Hour) // Its clock is another one
				now = at.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Luggage: departures[0].Luggage}})
			} else if len(departures) != 0 {
				t.Fatalf("the hero leaves by %+v, want it to stay in its zone", departures)
			}
			if now.distanceTo(tt.fireX, tt.fireY) > SpawnSpacingPx+1 {
				t.Errorf("the hero is at (%v, %v), want beside the fire at (%v, %v)", now.x, now.y, tt.fireX, tt.fireY)
			}
			if now.dead || now.health != 41 || now.stamina() != stamina || math.Abs(now.mana()-mana) > 0.1 || now.stats != stats || now.weapon() != Bow {
				t.Errorf("the hero has %d health, stamina %v, mana %v, %+v and the %s, want 41, %v, %v, %+v and the bow",
					now.health, now.stamina(), now.mana(), now.stats, now.weapon().ID, stamina, mana, stats)
			}
			if left := now.cooldownsLeft()[levels.skill("bash")]; left <= time.Minute-time.Second || left > time.Minute {
				t.Errorf("%v of the cooldown is left, want nearly a minute", left)
			}
			if now.guardUp {
				t.Error("the guard is still up")
			}
			// It does not go through the passage that is on the straight way
			for range 5 {
				if got := at.departures(); len(got) != 0 {
					t.Fatalf("the hero goes on by %+v", got)
				}
			}
			if state := now.GetState(); state[StateCheckpoint] != tt.to || state[constants.StateDead] != false {
				t.Errorf("the state is %v, want the checkpoint %s", state, tt.to)
			}

			at.put(now, 410, 410)
			now.health = 0
			at.run(Hero.Respawn + 2*tick)
			if now.dead || now.distanceTo(tt.fireX, tt.fireY) > SpawnSpacingPx+1 {
				t.Errorf("after its death the hero is dead: %v, at (%v, %v), want alive at the fire that it travelled to", now.dead, now.x, now.y)
			}
		})
	}
}

// A hero that travels within its zone ends its conversation, and does first what its player wanted with an item in the same
// tick: what it drops stays at the fire that it leaves.
func TestTravel_EndsWhatItDoes(t *testing.T) {
	t.Parallel()
	room := travelRoom(t, false, nil)
	entries, err := parseNPCs([]byte(strings.ReplaceAll(guideNPC, `"cell": {"x": 20, "y": 20}`, `"cell": {"x": 9, "y": 12}`)), room.gameMap)
	if err != nil {
		t.Fatal(err)
	}
	room.rules.placeNPCs(entries)
	hero := room.traveller("ann")
	room.talk(hero, guideID)
	room.run(tick)
	if hero.GetState()[StateTalk] == "" {
		t.Fatal("the hero has no conversation")
	}
	bow := room.lay("bow", Bow, hero.x, hero.y)
	room.pickup(hero)
	if room.run(tick); bow.holder != hero {
		t.Fatal("the hero does not hold the bow")
	}
	room.drop(hero, "bow")
	room.travel(hero, eastFire)
	room.run(tick)
	if hero.distanceTo(eastX, fireY) > SpawnSpacingPx+1 || hero.GetState()[StateTalk] != "" {
		t.Errorf("the hero is at x = %v with the conversation %v, want none beside the east fire", hero.x, hero.GetState()[StateTalk])
	}
	itemIs(t, "dropped before the travel", bow, westX-CheckpointTouchPx, fireY, "")
}

// A hero touches a fire, and can travel from it, at all eight places of the first ring in which heroes arrive there. At some
// of them rounding makes the distance to this fire a bit more than 36 px.
func TestTravel_FromTheFirstRing(t *testing.T) {
	t.Parallel()
	for i := range 8 {
		room := travelRoom(t, false, nil)
		hero := room.join("ann")
		hero.fires = []fire{{"test", eastFire}}
		angle := 2 * math.Pi * float64(i) / 8
		room.put(hero, westX+SpawnSpacingPx*math.Cos(angle), fireY+SpawnSpacingPx*math.Sin(angle))
		room.run(tick)
		if got := hero.GetState()[StateCheckpoint]; got != westFire {
			t.Errorf("at place %d the hero has the checkpoint %v, want the west fire", i, got)
		}
		room.travel(hero, eastFire)
		room.run(tick)
		if hero.distanceTo(eastX, fireY) > SpawnSpacingPx+1 {
			t.Errorf("from place %d the hero is at (%v, %v), want beside the east fire", i, hero.x, hero.y)
		}
	}
}

// AC1.3: a hero travels only from a fire to another one that it has touched, while it does nothing and no enemy is after
// it. no e2e because it needs single ticks and exact places.
func TestTravel_Refused(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		to   string
		// before happens right before the action
		before func(room *testRoom, hero *Actor)
		// travels is whether it travels all the same, to show that the other cases have only one thing against it
		travels bool
	}{
		{"from 36 px", eastFire, func(*testRoom, *Actor) {}, true},
		{"from 36 px to another zone", homeFire, func(*testRoom, *Actor) {}, true},
		{"from 37 px", eastFire, func(room *testRoom, hero *Actor) { room.put(hero, westX-CheckpointTouchPx-1, fireY) }, false},
		{"from 37 px to another zone", homeFire, func(room *testRoom, hero *Actor) { room.put(hero, westX-CheckpointTouchPx-1, fireY) }, false},
		{"dead", eastFire, func(room *testRoom, hero *Actor) { hero.health = 0; room.run(tick) }, false},
		{"in an attack", eastFire, func(room *testRoom, hero *Actor) { room.key(hero, "SPACE", true); room.run(tick) }, false},
		{"in a roll", eastFire, func(room *testRoom, hero *Actor) { room.dodge(hero, 0); room.run(tick) }, false},
		{"staggered", eastFire, func(_ *testRoom, hero *Actor) { hero.stagger(time.Second) }, false},
		{"to one that it has not touched", eastFire, func(_ *testRoom, hero *Actor) { hero.fires = []fire{{"test", westFire}, {"home", homeFire}} }, false},
		{"to an unknown one", "checkpoint-1-1", func(*testRoom, *Actor) {}, false},
		{"to none", "", func(*testRoom, *Actor) {}, false},
		{"to the one where it is", westFire, func(*testRoom, *Actor) {}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			room := travelRoom(t, false, nil)
			hero := room.traveller("ann")
			tt.before(room, hero)
			x, checkpoint := hero.x, hero.checkpoint
			room.travel(hero, tt.to)
			departures := room.departures()
			hasGone := len(departures) != 0 || hero.distanceTo(x, fireY) > 200
			if hasGone != tt.travels || (hero.checkpoint != checkpoint) != tt.travels {
				t.Fatalf("the hero is at x = %v with the checkpoint %s and the departures %+v, want it to travel: %v", hero.x, hero.checkpoint.GetID(), departures, tt.travels)
			}
			if tt.travels {
				return
			}
			// The request is dropped: it does not wait for a better moment
			hero.dead, hero.health, hero.doing = false, Hero.MaxHealth, ""
			room.put(hero, westX, fireY)
			if got := room.departures(); len(got) != 0 || hero.distanceTo(westX, fireY) > 100 {
				t.Errorf("later the hero is at x = %v with the departures %+v, want it not to travel", hero.x, got)
			}
		})
	}

	t.Run("within 3 s of the last time", func(t *testing.T) {
		t.Parallel()
		room := travelRoom(t, false, nil)
		hero := room.traveller("ann")
		room.travel(hero, eastFire)
		room.run(tick)
		for _, to := range []string{westFire, homeFire} {
			room.travel(hero, to)
			if got := room.departures(); len(got) != 0 || hero.checkpoint.GetID() != eastFire {
				t.Fatalf("at once the hero travels on to %s", to)
			}
		}
		for room.run(TravelEvery - 4*tick); hero.distanceTo(westX, fireY) > 100; room.run(tick) {
			if !room.clock.Now().Before(hero.travels.againFrom) {
				t.Fatal("after 3 s the hero still cannot travel")
			}
			room.travel(hero, westFire)
		}
		if late := room.clock.Now().Sub(hero.travels.againFrom); late != -TravelEvery {
			t.Errorf("it travels %v before it may again, want right after 3 s", -late)
		}
	})

	t.Run("within 3 s in the other zone", func(t *testing.T) {
		t.Parallel()
		room := travelRoom(t, false, nil)
		hero := room.traveller("ann")
		room.travel(hero, homeFire)
		// The room keeps it for a while. Only then the 3 s begin
		var luggage any
		for range int(5 * time.Second / tick) {
			got := room.departures()
			if len(got) != 1 || got[0].To != "home" || hero.checkpoint.GetID() != homeFire {
				t.Fatalf("the departures are %+v, with the checkpoint %s, want the hero to go on trying", got, hero.checkpoint.GetID())
			}
			luggage = got[0].Luggage
		}
		room.leave("ann")
		home := travelRoom(t, true, nil)
		home.saved = room.saved
		home.clock.Advance(time.Hour)
		came := home.enter(engine.Join{PlayerID: "ann", Name: "ann", Username: "ann", Arrival: &engine.Arrival{Luggage: luggage}})
		home.run(TravelEvery - 2*tick)
		home.travel(came, eastFire)
		if got := home.departures(); len(got) != 0 {
			t.Errorf("before 3 s are over the hero leaves by %+v", got)
		}
		home.run(2 * tick)
		home.travel(came, eastFire)
		if got := home.departures(); len(got) != 1 || got[0].To != "test" {
			t.Errorf("after 3 s the departures are %+v, want one back", got)
		}
	})

	for name, ends := range map[string]func(room *testRoom, skeleton *Actor){
		"until the enemy is dead": func(room *testRoom, skeleton *Actor) { skeleton.health = 0; room.run(tick) },
		// It sees nobody from where it is, and gives up as the hero was too far away for a moment
		"until the enemy gives up": func(room *testRoom, skeleton *Actor) {
			hero := skeleton.brain.target
			room.put(hero, 750, 550)
			room.run(tick)
			room.put(hero, westX, fireY)
			room.run(tick)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room := travelRoom(t, false, map[[2]int]byte{{10, 26}: 'E'})
			hero, other := room.traveller("ann"), room.traveller("ben")
			skeleton := room.enemy(0)
			if hero.GetState()[StateHunted] != false {
				t.Fatal("the hero is hunted before an enemy has seen it")
			}
			skeleton.brain.target, skeleton.brain.seenAt = hero, room.clock.Now()
			room.travel(hero, eastFire)
			room.run(tick)
			if hero.distanceTo(westX, fireY) > 100 || hero.GetState()[StateHunted] != true {
				t.Errorf("with an enemy after it the hero is at x = %v and hunted: %v", hero.x, hero.GetState()[StateHunted])
			}
			if other.GetState()[StateHunted] != false {
				t.Error("the other hero is hunted too")
			}
			ends(room, skeleton)
			if skeleton.brain.target == hero && !skeleton.dead {
				t.Fatal("the enemy is still after the hero")
			}
			if hero.GetState()[StateHunted] != false {
				t.Error("the hero is still hunted")
			}
			room.travel(hero, eastFire)
			if room.run(tick); hero.distanceTo(eastX, fireY) > SpawnSpacingPx+1 {
				t.Errorf("the hero is at x = %v, want it to travel now", hero.x)
			}
		})
	}
}

// Nobody can let an enemy travel. Who sends the inputs of one gets an error.
func TestTravel_EnemyRefused(t *testing.T) {
	t.Parallel()
	room := travelRoom(t, false, map[[2]int]byte{{10, 26}: 'E'})
	if event, err := room.rules.ParseAction(room.enemy(0).GetID(), types.Action{Type: "travel", Target: eastFire}); err == nil {
		t.Errorf("the action gives %v, want an error", event)
	}
}

// A hero that dies while the room keeps it goes the way of the dead, and a reset ends its travel.
func TestTravel_EndsWithTheHero(t *testing.T) {
	t.Parallel()
	room := travelRoom(t, false, nil)
	hero := room.traveller("ann")
	room.travel(hero, homeFire)
	if got := room.departures(); len(got) != 1 {
		t.Fatalf("the departures are %+v", got)
	}
	hero.health = 0
	if got := room.departures(); len(got) != 0 {
		t.Errorf("the dead hero leaves by %+v, want it to wait for its time", got)
	}
	room.run(Hero.Respawn - tick)
	if got := room.departures(); len(got) != 1 || got[0].To != "home" {
		t.Errorf("when its time has come the departures are %+v, want one to the fire that it chose", got)
	}

	room = travelRoom(t, false, nil)
	hero = room.traveller("ann")
	room.travel(hero, homeFire)
	room.run(tick)
	room.rules.Reset()
	if got := room.departures(); len(got) != 0 || hero.checkpoint != nil {
		t.Errorf("after a reset the departures are %+v", got)
	}
}
