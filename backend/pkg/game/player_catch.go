package game

import (
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

const (
	// catchWindow is how long after the press the player catches arrows that touch it.
	catchWindow = time.Duration(PlayerCatchWindowSec*1000) * time.Millisecond
	// catchCooldownMs is the length of the catch cooldown from the press, in milliseconds.
	catchCooldownMs = int64(PlayerCatchCooldownSec * 1000)
)

// startCatch opens the catch window at now, unless one is open or a catch cooldown is
// active. It reports whether it did. The cooldown of a miss starts with the window, and
// a catch ends it.
func (p *PlayerGameObject) startCatch(now time.Time) bool {
	nowMs := now.UnixMilli()
	cooldownUntil, _ := p.GetStateValue(StateCatchCooldownUntil)
	if p.catchOpen(now) || float64(nowMs) < cooldownUntil.(float64) {
		return false
	}
	p.catching = true
	p.catchEnd = now.Add(catchWindow)
	p.SetState(StateCatchCooldownUntil, float64(nowMs+catchCooldownMs))
	return true
}

// catchOpen reports whether the catch window is open at now, its end time included.
func (p *PlayerGameObject) catchOpen(now time.Time) bool {
	return p.catching && !now.After(p.catchEnd)
}

// catchArrow uses up an arrow that touched the player at point during the catch window:
// the player keeps it if it has room. The window stays open, and will leave no cooldown.
func (p *PlayerGameObject) catchArrow(roomID string, arrow *ArrowGameObject, point *geo.Point, now time.Time) *game_objects.GameEvent {
	arrow.ReportCollision(p, point.X, point.Y)
	p.actionCounts.Catches++
	if arrowCount, exists := p.GetStateValue(StateArrowCount); exists && arrowCount.(int) < PlayerMaxArrows {
		p.SetState(StateArrowCount, arrowCount.(int)+1)
	}
	p.SetState(StateCatchCooldownUntil, float64(now.UnixMilli()))
	return game_objects.NewGameEvent(
		roomID,
		EventArrowCaught,
		map[string]interface{}{
			"objectID": p.GetID(),
			"x":        point.X,
			"y":        point.Y,
		},
		1,
		p,
	)
}

// clearCatch ends the catch window and the catch cooldown.
func (p *PlayerGameObject) clearCatch() {
	p.catching = false
	p.SetState(StateCatchCooldownUntil, float64(p.clock.Now().UnixMilli()))
}
