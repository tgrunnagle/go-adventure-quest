package game

import "go-ws-server/pkg/engine"

// Team returns the player's team, or engine.NoTeam in a room without teams.
func (p *PlayerGameObject) Team() int {
	return int(p.team.Load())
}

// SetTeam puts the player in team. The team goes into the player's state.
func (p *PlayerGameObject) SetTeam(team int) {
	p.team.Store(int64(team))
	p.SetState(StateTeam, team)
}

// CanHarm reports whether attacker can harm victim: it can, unless the two are teammates. A
// player can always harm itself, and a nil attacker, which is nobody, harms everybody. Arrows
// and stomps ask it.
func CanHarm(attacker, victim *PlayerGameObject) bool {
	if attacker == nil || victim == nil || attacker == victim {
		return true
	}
	team := attacker.Team()
	return team == engine.NoTeam || team != victim.Team()
}

// shooter returns the player that shot the arrow, or nil if it is not a player's.
func (a *ArrowGameObject) shooter() *PlayerGameObject {
	shooter, _ := a.SourcePlayer.(*PlayerGameObject)
	return shooter
}
