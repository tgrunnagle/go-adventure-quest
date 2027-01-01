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
// passive one, or by an enemy. AC2.4 of the slots: nor does one of these for a slot, or a slot that there is not. no e2e
// because the page does not offer it.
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
	t.Run("slots", func(t *testing.T) {
		t.Parallel()
		refusesMoves(t, pointMoves{spend: "assign", known: "bash", unknown: []string{"edge", "vigor"}, slot: 1, wrongSlots: []int{0, 5},
			event: quest.EventAssignInput, state: quest.StateBar, without: ",,,"})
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

	for version := 1; version <= 10; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			wt, back, woken := wakesOlder(t, version)
			// What versions 6 to 10 have stays: 6 is from before there were gates, 7 from before there were active
			// skills, 8 from before there were bosses, 9 from before there were slots and 10 from before there was mana, but not from before
			// there were skills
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

// AC2.5: a restarted server gives each player its slots back, also when a change of them was the last thing that happened,
// and worlds from before there were slots open with the learned active skills in them, in the order of the file. no e2e
// because the browser tests share one server.
func TestWorld_KeepsHotbar(t *testing.T) {
	t.Parallel()
	assign := func(skill string, slot int) types.Action {
		return types.Action{Type: "assign", Target: skill, Slot: slot}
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
		ann.action(types.Action{Type: "learn", Target: "bash"})
		benClient.action(types.Action{Type: "learn", Target: "challenge"})
		roomState(t, room, created.PlayerID, quest.StateBar, "bash,,,")
		roomState(t, room, ben.PlayerID, quest.StateBar, "challenge,,,")
		ann.action(assign("bash", 3))
		roomState(t, room, created.PlayerID, quest.StateBar, ",,bash,")
		if !wt.server.worlds.flush(t.Context(), created.RoomCode) {
			t.Fatal("the world was not saved")
		}

		// The last thing before the server stops, without a tick after it
		room.StopTickLoop()
		applyEvent(room, actionEvent(t, room, ben.PlayerID, assign("challenge", 4)))
		if !wt.server.Shutdown(t.Context()) {
			t.Fatal("not everything was saved")
		}
		wt = startWorldServer(t, levelGame(), database)
		back, woken := wt.wakes(created, "ANN")
		roomState(t, woken, back.PlayerID, quest.StateBar, ",,bash,")
		roomState(t, woken, joinRoom(t, wt.server, created, "ben", false).PlayerID, quest.StateBar, ",,,challenge")
		roomState(t, woken, joinRoom(t, wt.server, created, "cat", false).PlayerID, quest.StateBar, ",,,")
	})

	// Skills came with version 6, so the heroes of the versions before that have nothing to put in their slots
	for version := 1; version <= 9; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			if version < 6 {
				_, back, woken := wakesOlder(t, version)
				roomState(t, woken, back.PlayerID, quest.StateBar, ",,,")
				return
			}
			_, back, woken := wakesSaved(t, fmt.Sprintf(`"version":2,"zones":{"yard":{"version":%[1]d,"items":[]}},"heroes":{"username:ANN":{"version":%[1]d,"xp":480,"skills":{"heavy":1,"edge":1,"bash":1}}}`, version))
			roomState(t, woken, back.PlayerID, quest.StateSkills, "edge:1,bash:1,heavy:1")
			roomState(t, woken, back.PlayerID, quest.StateBar, "bash,heavy,,")
		})
	}
}
