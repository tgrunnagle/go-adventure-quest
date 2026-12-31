package server

import (
	"math"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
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
