package game

import (
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/simclock"
)

func TestCanHarm_Teams_SparesOnlyTeammates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                     string
		attackerTeam, victimTeam int
		self, nobody             bool
		want                     bool
	}{
		{name: "without teams", attackerTeam: engine.NoTeam, victimTeam: engine.NoTeam, want: true},
		{name: "an opponent", attackerTeam: engine.Team1, victimTeam: engine.Team2, want: true},
		{name: "a teammate", attackerTeam: engine.Team2, victimTeam: engine.Team2, want: false},
		{name: "itself", attackerTeam: engine.Team1, self: true, want: true},
		{name: "by nobody", victimTeam: engine.Team1, nobody: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock := simclock.NewManualClock()
			attacker := newTestPlayer(t, clock, 0, 100, 100)
			victim := newTestPlayer(t, clock, 0, 200, 100)
			if tt.attackerTeam != engine.NoTeam {
				attacker.SetTeam(tt.attackerTeam)
			}
			if tt.victimTeam != engine.NoTeam {
				victim.SetTeam(tt.victimTeam)
			}
			switch {
			case tt.self:
				victim = attacker
			case tt.nobody:
				attacker = nil
			}
			if got := CanHarm(attacker, victim); got != tt.want {
				t.Errorf("CanHarm() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPlayerGameObject_SetTeam_InState(t *testing.T) {
	t.Parallel()
	player := newTestPlayer(t, simclock.NewManualClock(), 0, 100, 100)
	if _, exists := player.GetState()[StateTeam]; exists {
		t.Fatal("a player without a team has a team in its state")
	}
	player.SetTeam(engine.Team2)
	if got := player.GetState()[StateTeam]; got != engine.Team2 {
		t.Errorf("team in state = %v, want %d", got, engine.Team2)
	}
	if got := player.Team(); got != engine.Team2 {
		t.Errorf("Team() = %d, want %d", got, engine.Team2)
	}
}
