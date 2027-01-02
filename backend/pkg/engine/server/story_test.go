package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

const (
	firstGoal = "Cross the Moor and end what stirs in the Crypt"
	// oskGoal is the one after the fall of the Warden
	oskGoal = "Follow the bells into the Drowned Parish"
)

// storyWorld returns the world of testdata/world_crypt_without_boss.json (see partyWorld) on a manual clock, with the hero
// watcher in the Vale and, in the Crypt, the heroes ben, cat and dan of the file. With a server it is saved there.
func storyWorld(t *testing.T, saving *Server) (vale, crypt *GameRoom, clock *simclock.ManualClock) {
	t.Helper()
	file, err := os.ReadFile("testdata/world_crypt_without_boss.json")
	if err != nil {
		t.Fatal(err)
	}
	var document worldDocument
	if err := json.Unmarshal(file, &document); err != nil {
		t.Fatal(err)
	}
	clock = simclock.NewManualClock()
	vale, err = NewGameRoom(quest.Quest{}, newName("vale"), "party", "PASSWORD", "ABCD", quest.MapVale, WithClock(clock), withZones(),
		withScriptedEnemies(), withSavedState(&engine.WorldState{Zones: document.Zones, Heroes: document.Heroes}))
	if err != nil {
		t.Fatal(err)
	}
	if saving != nil {
		if _, err := vale.world.startSaving(saving.worlds, 0); err != nil {
			t.Fatal(err)
		}
	}
	crypt = zone(t, vale, quest.MapCrypt)
	addPlayer(t, vale, "watcher")
	for _, id := range []string{"ben", "cat", "dan"} {
		addPlayer(t, crypt, id)
	}
	return vale, crypt, clock
}

// fellWarden lets the heroes in the Crypt kill the Warden, and returns after the tick in which it dies.
func fellWarden(t *testing.T, crypt *GameRoom, clock *simclock.ManualClock) {
	t.Helper()
	tickUntil(t, crypt, clock, "the Warden dies", func() bool {
		warden := roomObject(t, crypt, cryptWarden).GetState()
		if warden[constants.StateDead] == true {
			return true
		}
		for _, id := range []string{"ben", "cat", "dan"} {
			keys, strikes := againstWarden(roomObject(t, crypt, id).GetState(), warden)
			for key, isDown := range keys {
				applyEvent(crypt, actionEvent(t, crypt, id, keyAction(key, isDown)))
			}
			if strikes {
				applyEvent(crypt, actionEvent(t, crypt, id, types.Action{
					Type: "click", X: warden[constants.StateX].(float64), Y: warden[constants.StateY].(float64), IsDown: true}))
			}
		}
		return false
	})
}

// checkFallenInEveryZone lets the Warden fall in the Crypt of a world, and looks at the goals of a hero in its Vale and of
// one in the Vale of another world.
func checkFallenInEveryZone(t *testing.T, saving *Server) {
	t.Helper()
	vale, crypt, clock := storyWorld(t, saving)
	other, _, otherClock := storyWorld(t, saving)
	tickRoom(vale, clock)
	if goal := storedState(t, vale, "watcher", quest.StateGoal); goal != firstGoal {
		t.Fatalf("before the fight the goal in the Vale is %q", goal)
	}
	fellWarden(t, crypt, clock)
	if goal := storedState(t, crypt, "ben", quest.StateGoal); goal != oskGoal {
		t.Errorf("in the tick in which the Warden falls the goal in the Crypt is %q", goal)
	}
	for range 2 {
		tickRoom(vale, clock)
		tickRoom(other, otherClock)
	}
	if goal := storedState(t, vale, "watcher", quest.StateGoal); goal != oskGoal {
		t.Errorf("2 ticks after the Warden fell the goal in the Vale is %q", goal)
	}
	for range 50 {
		tickRoom(other, otherClock)
	}
	if goal := storedState(t, other, "watcher", quest.StateGoal); goal != firstGoal {
		t.Errorf("in another world the goal in the Vale is %q", goal)
	}
}

// AC1.1: the rules of another zone know within 2 of their ticks that a boss has fallen, and those of another world never.
// no e2e because it counts ticks.
func TestStory_FallenInEveryZone(t *testing.T) {
	t.Parallel()
	checkFallenInEveryZone(t, nil)
}

// AC1.1, for worlds that are saved in a database.
func TestWorld_FallenInEveryZone(t *testing.T) {
	t.Parallel()
	wt := startWorldServer(t, quest.Quest{}, storetest.NewDatabase(t))
	checkFallenInEveryZone(t, wt.server)
}

// AC1.2: whoever wakes a world in which the Warden has fallen has the goal after that in every zone, though he is back in his
// hall: after a restart of the server that he fell on, and in a world of version 9 or 10. no e2e because the browser tests
// share one server.
func TestWorld_FallenBosses(t *testing.T) {
	t.Parallel()
	// check wakes the world, in which ann comes to the Crypt and a new hero to the Vale
	check := func(t *testing.T, wt *worldTest, saved CreateGameHTTPResponse) {
		t.Helper()
		ann, crypt := wt.wakes(saved, "ann")
		eve, vale := wt.wakes(saved, "eve")
		if crypt.Map().GetType() != quest.MapCrypt || vale.Map().GetType() != quest.MapVale {
			t.Fatalf("the heroes are on the maps %s and %s", crypt.Map().GetType(), vale.Map().GetType())
		}
		if warden := roomObject(t, crypt, cryptWarden).GetState(); warden[constants.StateDead] != false || warden[constants.StateHealth] != 1000 {
			t.Errorf("the Warden is %v, want it back with all its health", warden)
		}
		for id, room := range map[string]*GameRoom{ann.PlayerID: crypt, eve.PlayerID: vale} {
			if goal := storedState(t, room, id, quest.StateGoal); goal != oskGoal {
				t.Errorf("at the join the goal on the map %s is %q", room.Map().GetType(), goal)
			}
		}
		moor := zone(t, crypt, quest.MapMoor)
		addPlayer(t, moor, "fay")
		if goal := storedState(t, moor, "fay", quest.StateGoal); goal != oskGoal {
			t.Errorf("the goal in the Moor is %q", goal)
		}
	}

	t.Run("restart", func(t *testing.T) {
		t.Parallel()
		database, saved := partyWorld(t)
		first := startWorldServer(t, quest.Quest{}, database)
		first.killWarden(saved)
		if !first.server.Shutdown(t.Context()) {
			t.Fatal("the first server could not save its worlds")
		}
		check(t, startWorldServer(t, quest.Quest{}, database), saved)
	})
	for _, version := range []int{9, 10} {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			database, saved := partyWorld(t)
			storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = replace(replace(document::text, '"version":8', '"version":%d'), '"openGates"', '"bossesLeft":["warden"],"openGates"')::json`, version))
			wt := startWorldServer(t, quest.Quest{}, database)
			if document := wt.document(saved.RoomCode); !strings.Contains(document, fmt.Sprintf(`"version":%d,"items"`, version)) ||
				strings.Count(document, `"bossesLeft":["warden"]`) != 1 {
				t.Fatalf("the saved world is %s", document)
			}
			check(t, wt, saved)
		})
	}
}
