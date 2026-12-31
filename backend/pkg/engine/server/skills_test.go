package server

import (
	"testing"

	"go-ws-server/pkg/quest"
)

// AC1.5: a skill that there is not, and any of the three actions for an enemy, changes nothing on each way in, and no
// answer repeats what was sent. no e2e because the page does not offer it.
func TestSkills_Refused(t *testing.T) {
	t.Parallel()
	refusesMoves(t, pointMoves{spend: "learn", takeBack: "unlearn", reset: "resetSkills", known: "vigor",
		event: quest.EventSkillInput, state: quest.StateSkills})
}
