package server

import (
	"fmt"
	"testing"

	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

// AC1.5: a skill that there is not, and any of the three actions for an enemy, changes nothing on each way in, and no
// answer repeats what was sent. AC1.10 of the active skills: nor does the use of a skill that there is not, or of a
// passive one, or by an enemy. no e2e because the page does not offer it.
func TestSkills_Refused(t *testing.T) {
	t.Parallel()
	t.Run("points", func(t *testing.T) {
		t.Parallel()
		refusesMoves(t, pointMoves{spend: "learn", takeBack: "unlearn", reset: "resetSkills", known: "vigor",
			event: quest.EventSkillInput, state: quest.StateSkills})
	})
	t.Run("use", func(t *testing.T) {
		t.Parallel()
		refusesMoves(t, pointMoves{spend: "skill", known: "bash", unknown: []string{"edge", "vigor"},
			event: quest.EventUseSkillInput, state: quest.StateCooldowns})
	})
}

// AC4.2: a restarted server gives each player its ranks back, also when a move of a point was the last thing that
// happened, and worlds from before there were skills open with all skill points free. no e2e because the browser tests
// share one server.
func TestWorld_KeepsSkills(t *testing.T) {
	t.Parallel()
	learn := func(skill string) types.Action { return types.Action{Type: "learn", Target: skill} }
	hasSkills := func(t *testing.T, room *GameRoom, playerID, skills string) {
		t.Helper()
		roomState(t, room, playerID, quest.StateSkills, skills)
	}

	t.Run("restart", func(t *testing.T) {
		t.Parallel()
		database := storetest.NewDatabase(t)
		wt := startWorldServer(t, levelGame(), database)
		created, room := wt.create(worldRequest)
		ben := joinRoom(t, wt.server, created, "Ben", false)
		ann, benClient := wt.connect(room, created.PlayerID, created.PlayerToken), wt.connect(room, ben.PlayerID, ben.PlayerToken)
		ann.killSkeleton(room, created.PlayerID)
		hasLevel(t, room, ben.PlayerID, 2, 50)
		ann.action(learn("vigor"))
		benClient.action(learn("breath"))
		hasSkills(t, room, created.PlayerID, "vigor:1")
		hasSkills(t, room, ben.PlayerID, "breath:1")
		if !wt.server.worlds.flush(t.Context(), created.RoomCode) {
			t.Fatal("the world was not saved")
		}

		// The last thing before the server stops, without a tick after it
		room.StopTickLoop()
		applyEvent(room, actionEvent(t, room, ben.PlayerID, types.Action{Type: "resetSkills"}))
		applyEvent(room, actionEvent(t, room, ben.PlayerID, learn("edge")))
		if !wt.server.Shutdown(t.Context()) {
			t.Fatal("not everything was saved")
		}
		wt = startWorldServer(t, levelGame(), database)
		back, woken := wt.wakes(created, "ANN")
		hasSkills(t, woken, back.PlayerID, "vigor:1")
		roomState(t, woken, back.PlayerID, quest.StateMaxHealth, 108)
		hasSkills(t, woken, joinRoom(t, wt.server, created, "ben", false).PlayerID, "edge:1")
		hasSkills(t, woken, joinRoom(t, wt.server, created, "cat", false).PlayerID, "")
	})

	for version := 1; version <= 8; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			wt, back, woken := wakesOlder(t, version)
			// What versions 6 to 8 have stays: 6 is from before there were gates, 7 from before there were active
			// skills and 8 from before there were bosses, but not from before there were skills
			attributes, skills := "", ""
			if version >= 5 {
				attributes = "str:2"
			}
			if version >= 6 {
				skills = "edge:1"
			}
			hasSkills(t, woken, back.PlayerID, skills)
			hasAttributes(t, woken, back.PlayerID, attributes)
			// Level 3 from version 4 on gives 2 points. The others have no experience, and level 2 after the skeleton
			client, want := wt.connect(woken, back.PlayerID, back.PlayerToken), "vigor:2"
			if version < 4 {
				client.killSkeleton(woken, back.PlayerID)
				hasLevel(t, woken, back.PlayerID, 2, 50)
				want = "vigor:1"
			} else if version >= 6 {
				want = "edge:1,vigor:1"
			}
			for range 3 {
				client.action(learn("vigor"))
			}
			hasSkills(t, woken, back.PlayerID, want)
		})
	}
}
