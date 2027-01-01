package server

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/login/logintest"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

// levelGame is newWorldGame with a skeleton in the middle of the yard, which sees the start and the checkpoint. It
// gives 50 experience, and level 2 needs 40.
func levelGame() worldGame { return worldGameWith("yard", "B.........E........B") }

const levelSkeleton = "enemy-10-2"

// killSkeleton lets the hero of a player strike at the skeleton, which comes by itself, until it is dead.
func (c *playerClient) killSkeleton(room *GameRoom, playerID string) {
	c.t.Helper()
	const reachPx = 60
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if storedState(c.t, room, levelSkeleton, constants.StateDead) == true {
			return
		}
		x, y := storedFloat(c.t, room, levelSkeleton, constants.StateX), storedFloat(c.t, room, levelSkeleton, constants.StateY)
		heroX, heroY := storedFloat(c.t, room, playerID, constants.StateX), storedFloat(c.t, room, playerID, constants.StateY)
		if math.Hypot(x-heroX, y-heroY) < reachPx {
			c.send("Click", types.PlayerClickRequest{X: x, Y: y, IsDown: true})
		}
	}
	c.t.Fatal("the skeleton is alive after 20 s")
}

// hasLevel waits until a hero has a level and experience.
func hasLevel(t *testing.T, room *GameRoom, playerID string, level, xp int) {
	t.Helper()
	roomState(t, room, playerID, quest.StateXP, xp)
	roomState(t, room, playerID, quest.StateLevel, level)
}

// AC2.1 and AC2.2: a player that leaves and joins again has its experience still, by username without login, also in a
// world that slept or whose server restarted.
func TestWorld_KeepsExperience(t *testing.T) {
	t.Parallel()
	t.Run("joins again at once", func(t *testing.T) {
		t.Parallel()
		wt := startWorldServer(t, levelGame(), storetest.NewDatabase(t))
		created, room := wt.create(worldRequest)
		ann := wt.connect(room, created.PlayerID, created.PlayerToken)
		ann.killSkeleton(room, created.PlayerID)
		hasLevel(t, room, created.PlayerID, 2, 50)
		roomState(t, room, created.PlayerID, quest.StateKills, 1)
		ann.exit()

		back, same := wt.wakes(created, "ANN")
		if same.ID != room.ID || back.PlayerID == created.PlayerID {
			t.Fatalf("ann is player %s in room %s, want a new player in room %s", back.PlayerID, same.ID, room.ID)
		}
		hasLevel(t, room, back.PlayerID, 2, 50)
		// The kills are those of one visit
		roomState(t, room, back.PlayerID, quest.StateKills, 0)
	})
	for _, restarts := range []bool{false, true} {
		t.Run(fmt.Sprintf("restarts %v", restarts), func(t *testing.T) {
			t.Parallel()
			database := storetest.NewDatabase(t)
			wt := startWorldServer(t, levelGame(), database)
			created, room := wt.create(worldRequest)
			ben := joinRoom(t, wt.server, created, "Ben", false)
			ann := wt.connect(room, created.PlayerID, created.PlayerToken)
			ann.killSkeleton(room, created.PlayerID)
			hasLevel(t, room, created.PlayerID, 2, 50)
			hasLevel(t, room, ben.PlayerID, 2, 50)
			if restarts {
				if !wt.server.Shutdown(t.Context()) {
					t.Fatal("not everything was saved")
				}
				wt = startWorldServer(t, levelGame(), database)
			} else {
				wt.sleep(room)
			}

			back, woken := wt.wakes(created, "ANN")
			if woken.ID == room.ID {
				t.Fatal("the room is the one from before")
			}
			hasLevel(t, woken, back.PlayerID, 2, 50)
			hasLevel(t, woken, joinRoom(t, wt.server, created, "ben", false).PlayerID, 2, 50)
			hasLevel(t, woken, joinRoom(t, wt.server, created, "cat", false).PlayerID, 1, 0)
		})
		// By account, also under another name, and not by the name
		t.Run(fmt.Sprintf("with login, restarts %v", restarts), func(t *testing.T) {
			t.Parallel()
			database, provider := storetest.NewDatabase(t), logintest.NewProvider(t)
			at := startAccountWorldServerOf(t, levelGame(), provider, database)
			room, ann := at.createWorldAs("ann-id", "ann")
			_, ben := at.joinWorldAs(room, "ben-id", "ben")
			at.login.connectAs(room, ann).killSkeleton(room, ann.ID)
			hasLevel(t, room, ann.ID, 2, 50)
			hasLevel(t, room, ben.ID, 2, 50)
			if restarts {
				if !at.server.Shutdown(t.Context()) {
					t.Fatal("not everything was saved")
				}
				at = startAccountWorldServerOf(t, levelGame(), provider, database)
			} else {
				at.sleep(room)
			}

			woken, other := at.joinWorldAs(room, "other-id", "ann")
			hasLevel(t, woken, other.ID, 1, 0)
			_, ann = at.joinWorldAs(room, "ann-id", "Anna")
			hasLevel(t, woken, ann.ID, 2, 50)
			_, ben = at.joinWorldAs(room, "ben-id", "ben")
			hasLevel(t, woken, ben.ID, 2, 50)
		})
	}
}

// AC2.3: a world from before there was experience opens with its items, weapons and checkpoints and with 0 experience, and is saved
// in the new version after a kill. Before there were zones, the state of the quest had the versions 1 and 2, and after
// that 3. no e2e because it needs a world of an older version.
func TestWorld_BeforeExperience(t *testing.T) {
	t.Parallel()
	const sword, bow = `"id":"item-4-4","kind":"longsword"`, `"id":"item-4-6","kind":"bow"`
	for version, state := range map[int]string{
		1: `"version":1,"state":` + firstVersion,
		2: `"version":1,"state":{"version":2,"items":[{` + sword + `,"x":90,"y":90,"holder":{"username":"ANN"}},{` + bow + `,"x":90,"y":130,"holder":{"username":"BEN"}}],
			"heroes":[{"username":"ANN","checkpoint":"checkpoint-14-5","equipped":"item-4-4"},{"username":"BEN"}]}`,
		3: `"version":2,"zones":{"yard":{"version":3,"items":[]}},"heroes":{
			"username:ANN":{"version":3,"zone":"yard","checkpoint":"checkpoint-14-5","items":[{` + sword + `}],"equipped":"item-4-4"},
			"username:BEN":{"version":3,"items":[{` + bow + `}]}}`,
	} {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			database := storetest.NewDatabase(t)
			wt := startWorldServer(t, levelGame(), database)
			created, room := wt.create(worldRequest)
			wt.sleep(room)
			storetest.Exec(t, database, fmt.Sprintf(`UPDATE worlds SET document = '{"name":"old name","password":"%s","map":"yard","scriptedEnemies":true,%s}'`, created.RoomPassword, state))

			ann, woken := wt.wakes(created, "Ann")
			ben := joinRoom(t, wt.server, created, "Ben", false)
			checkHero(t, woken, ann.PlayerID, "Ann", "checkpoint-14-5")
			if owner := roomItems(t, woken)[worldBow][quest.StateOwner]; owner != ben.PlayerID {
				t.Errorf("the bow is of %q, want of ben", owner)
			}
			hasLevel(t, woken, ann.PlayerID, 1, 0)
			hasLevel(t, woken, ben.PlayerID, 1, 0)

			wt.connect(woken, ann.PlayerID, ann.PlayerToken).killSkeleton(woken, ann.PlayerID)
			hasLevel(t, woken, ann.PlayerID, 2, 50)
			hasLevel(t, woken, ben.PlayerID, 2, 50)
			if !wt.server.worlds.flush(t.Context(), created.RoomCode) {
				t.Fatal("the world was not saved")
			}
			type part struct{ Version, XP int }
			var saved struct {
				Version       int
				Zones, Heroes map[string]part
			}
			if err := json.Unmarshal([]byte(strings.SplitN(wt.document(created.RoomCode), " ", 2)[1]), &saved); err != nil {
				t.Fatal(err)
			}
			hero := part{Version: 12, XP: 50}
			if saved.Version != worldVersion || len(saved.Zones) != 1 || saved.Zones["yard"].Version != 12 ||
				len(saved.Heroes) != 2 || saved.Heroes["username:ANN"] != hero || saved.Heroes["username:BEN"] != hero {
				t.Errorf("after the kill the world is saved as %+v, want the zone and both heroes in version 12, with 50 experience", saved)
			}
		})
	}
}

// AC2.5: after a reset nobody has experience, neither who is there nor who was away. no e2e because the page offers no reset.
func TestReset_Experience(t *testing.T) {
	t.Parallel()
	st := newGameSIEMTest(t, levelGame())
	created, room := st.create(worldRequest)
	ben := joinRoom(t, st.server, created, "Ben", false)
	st.connect(room, created.PlayerID, created.PlayerToken).killSkeleton(room, created.PlayerID)
	hasLevel(t, room, created.PlayerID, 2, 50)
	hasLevel(t, room, ben.PlayerID, 2, 50)
	room.RemovePlayer(ben.PlayerID)

	room.Reset()
	hasLevel(t, room, created.PlayerID, 1, 0)
	hasLevel(t, room, joinRoom(t, st.server, created, "Ben", false).PlayerID, 1, 0)
	// Also when it leaves and comes back
	room.RemovePlayer(created.PlayerID)
	hasLevel(t, room, joinRoom(t, st.server, created, "ann", false).PlayerID, 1, 0)
}

// AC1.4: in a training room kills are counted, and the heroes stay at level 1 without experience. no e2e because training
// has no browser path.
func TestExperience_NoneInTraining(t *testing.T) {
	t.Parallel()
	s := newSteppedServer(t)
	pair := newSteppedPairOn(t, s, quest.MapArena, nil)
	result := mustStep(t, s, 1, pair.entry(nil))[0]
	for range 3000 {
		// Each hero strikes at the enemy that is nearest to it
		actions := make(map[string][]types.Action)
		for _, id := range []string{pair.firstID, pair.secondID} {
			x, y := stateFloat(t, result.ObjectStates, id, constants.StateX), stateFloat(t, result.ObjectStates, id, constants.StateY)
			nearest, strike := math.Inf(1), types.Action{Type: "click", IsDown: true}
			for enemyID, state := range result.ObjectStates {
				if state[quest.StateFaction] != string(quest.FactionMonsters) || state[quest.StateEngaged] == nil || state[constants.StateDead] == true {
					continue
				}
				enemyX, enemyY := stateFloat(t, result.ObjectStates, enemyID, constants.StateX), stateFloat(t, result.ObjectStates, enemyID, constants.StateY)
				if distance := math.Hypot(enemyX-x, enemyY-y); distance < nearest {
					nearest, strike.X, strike.Y = distance, enemyX, enemyY
				}
			}
			actions[id] = []types.Action{strike}
		}
		result = mustStep(t, s, 5, pair.entry(actions))[0]
		if result.PlayerStats[pair.firstID]["kills"]+result.PlayerStats[pair.secondID]["kills"] > 0 {
			break
		}
	}
	kills := 0.0
	for _, id := range []string{pair.firstID, pair.secondID} {
		kills += stateFloat(t, result.ObjectStates, id, quest.StateKills)
		if level, xp := stateFloat(t, result.ObjectStates, id, quest.StateLevel), stateFloat(t, result.ObjectStates, id, quest.StateXP); level != 1 || xp != 0 {
			t.Errorf("a hero of a training room has level %v with %v experience, want 1 with 0", level, xp)
		}
	}
	if kills == 0 {
		t.Error("no hero has killed an enemy in 5 minutes")
	}
}
