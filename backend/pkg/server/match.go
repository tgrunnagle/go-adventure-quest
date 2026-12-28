package server

import (
	"log"
	"time"

	"go-ws-server/pkg/server/constants"
	"go-ws-server/pkg/server/game_objects"
	"go-ws-server/pkg/server/types"
)

const (
	// MaxRoundsToWin is the most round wins a match can ask for.
	MaxRoundsToWin = 10
	// MaxLavaDelaySec is the longest a stepped room with sudden death can ask its lava to wait
	// after a reset.
	MaxLavaDelaySec = 60

	matchMinPlayers = 2
	// roundCountdown is the time at the start of a round in which nobody can act. The client
	// shows it in three steps (COUNTDOWN_STEP_MS in frontend/public/Constants.js)
	roundCountdown = 1800 * time.Millisecond
	roundTimeLimit = 60 * time.Second
	// With sudden death the lava begins to rise this long into playing, and has covered the room
	// when its time runs out
	lavaDelay = 40 * time.Second
	// lavaRiseTime is how long the lava takes from the lower wrap line of the room to the upper one
	lavaRiseTime  = roundTimeLimit - lavaDelay
	roundOverTime = 3 * time.Second // the client's replay of a winning kill fits in it
	matchOverTime = 6 * time.Second
)

// match is the state of the rounds played in a match room. The room's simulation lock
// guards it.
type match struct {
	// roundsToWin and suddenDeath follow the room's settings in effect, which change at once
	// outside the rounds and at the next round during them
	roundsToWin int
	// suddenDeath makes lava rise in every round
	suddenDeath bool
	phase       types.MatchPhase
	// phaseStart is the sim time at which the phase began
	phaseStart time.Time
	// round is the number of the current or last round, from 1, and 0 while waiting
	round int
	// wins maps a player ID to the rounds that player has won in this match
	wins map[string]int
	// winnerID and winnerName name the player who won the round or match that is over. They are
	// empty in a draw and in the other phases but paused
	winnerID, winnerName string
	// awards are those of the match that is over, and nil in the other phases but paused
	awards []types.MatchAward
	// unsent says that no update has carried the phase yet
	unsent bool
	// roundStarted says that the room has started a round, in this match or an earlier one
	roundStarted bool
	// pausedBy is the game master that paused the match, while paused
	pausedBy string
}

// awardCounts gives the count of each kind of award from a player's stats, in the order an
// update lists the awards.
var awardCounts = []struct {
	kind  string
	count func(PlayerStats) int
}{
	{types.AwardCatches, func(s PlayerStats) int { return s.Catches }},
	{types.AwardStomps, func(s PlayerStats) int { return s.StompKills }},
	{types.AwardShots, func(s PlayerStats) int { return s.ArrowsShot }},
	{types.AwardDashes, func(s PlayerStats) int { return s.Dashes }},
	{types.AwardSelfKills, func(s PlayerStats) int { return s.SelfKills }},
}

// awardee is a player in the room as the awards see it.
type awardee struct {
	id, name string
	stats    PlayerStats
}

// awardsFor returns the awards for players: each kind goes to the one player with the highest
// count. With a tie for it, or a highest count of 0, nobody gets it.
func awardsFor(players []awardee) []types.MatchAward {
	var awards []types.MatchAward
	for _, award := range awardCounts {
		var best *awardee
		bestCount, tied := 0, false
		for i := range players {
			count := award.count(players[i].stats)
			switch {
			case count > bestCount:
				best, bestCount, tied = &players[i], count, false
			case count == bestCount:
				tied = true
			}
		}
		if best != nil && !tied {
			awards = append(awards, types.MatchAward{Kind: award.kind, PlayerID: best.id, Name: best.name, Count: bestCount})
		}
	}
	return awards
}

func newMatch(roundsToWin int, suddenDeath bool) *match {
	return &match{
		roundsToWin: roundsToWin,
		suddenDeath: suddenDeath,
		phase:       types.MatchPhaseWaiting,
		wins:        make(map[string]int),
	}
}

// enter starts a phase, with nobody as the winner.
func (m *match) enter(phase types.MatchPhase, now time.Time) {
	m.phase = phase
	m.phaseStart = now
	m.winnerID, m.winnerName = "", ""
	m.awards = nil
	m.unsent = true
}

// waiting reports whether the match waits for a second player.
func (m *match) waiting() bool {
	return m.phase == types.MatchPhaseWaiting
}

// IsMatchRoom reports whether the room plays rounds now. The game master may switch the room
// between free play and a match, so a caller that acts on the answer must check it again under
// simLock, in the same hold as what it does.
func (r *GameRoom) IsMatchRoom() bool {
	return r.matchRoom.Load()
}

// lavaRoseAt returns the sim time at which the lava of the current round, or of the current
// episode of a stepped room, begins to rise, and false if none rises: in a room without sudden
// death, in a match room in any phase but playing, and in a room in free play that is not stepped.
// In a stepped room it rises the room's lava delay after its last reset. The caller must hold
// simLock.
func (r *GameRoom) lavaRoseAt() (time.Time, bool) {
	if m := r.match; m != nil {
		if !m.suddenDeath || m.phase != types.MatchPhasePlaying {
			return time.Time{}, false
		}
		return m.phaseStart.Add(lavaDelay), true
	}
	if !r.IsStepped() || r.settings == nil || !r.settings.SuddenDeath {
		return time.Time{}, false
	}
	return r.episodeStart.Add(r.steppedLavaDelay), true
}

// lavaInfo returns when and where the lava of the current round or episode rises, or nil if none
// does (see lavaRoseAt). The caller must hold simLock.
func (r *GameRoom) lavaInfo() *types.LavaInfo {
	roseAt, rises := r.lavaRoseAt()
	if !rises {
		return nil
	}
	_, canvasSizeY := r.currentMap().GetCanvasSize()
	return &types.LavaInfo{
		StartMs: roseAt.UnixMilli(),
		EndMs:   roseAt.Add(lavaRiseTime).UnixMilli(),
		FromY:   float64(canvasSizeY) + constants.RoomWrapDistancePx,
		ToY:     -constants.RoomWrapDistancePx,
	}
}

// resolveLava lets the lava, once it has begun to rise, kill the players it has reached. In a
// stepped room its surface stays at the top once it got there. The room calls it in each game
// tick, holding simLock.
func (r *GameRoom) resolveLava(roomObjects []game_objects.GameObject) ([]*game_objects.PlayerGameObject, []*game_objects.GameEvent) {
	lava := r.lavaInfo()
	if lava == nil {
		return nil, nil
	}
	roseAt, _ := r.lavaRoseAt()
	elapsed := r.clock.Now().Sub(roseAt)
	if elapsed < 0 {
		return nil, nil
	}
	risen := min(1, elapsed.Seconds()/lavaRiseTime.Seconds())
	surfaceY := lava.FromY + risen*(lava.ToY-lava.FromY)
	return game_objects.ResolveLava(r.ID, roomObjects, surfaceY, roseAt)
}

// advanceMatch moves a match room on to its next phase if the current one has ended. It
// follows every game tick, after all deaths of that tick. The caller must hold simLock.
func (r *GameRoom) advanceMatch() {
	m := r.match
	if m == nil {
		return
	}
	now := r.clock.Now()
	elapsed := now.Sub(m.phaseStart)
	players := r.playerObjects()

	switch m.phase {
	case types.MatchPhaseWaiting:
		if len(players) >= matchMinPlayers {
			r.startMatch(now)
		}
	case types.MatchPhaseCountdown:
		if elapsed >= roundCountdown {
			m.enter(types.MatchPhasePlaying, now)
			r.endCountdown()
		}
	case types.MatchPhasePlaying:
		var living []*game_objects.PlayerGameObject
		for _, player := range players {
			if _, _, alive := player.Location(); alive {
				living = append(living, player)
			}
		}
		switch {
		case len(living) == 1:
			r.winRound(living[0], now)
		case len(living) == 0 || elapsed >= roundTimeLimit:
			m.enter(types.MatchPhaseRoundOver, now)
		}
	case types.MatchPhaseRoundOver:
		if elapsed >= roundOverTime {
			r.applyPendingSettings()
			// A switch to free play ends the match here
			if r.match != nil {
				r.startRound(now)
			}
		}
	case types.MatchPhaseMatchOver:
		if elapsed >= matchOverTime {
			r.endMatchOver(now)
		}
	case types.MatchPhasePaused:
		if r.pauseHolderGone() {
			r.endMatchOver(now)
		}
	}
}

// endMatchOver does what the end of match_over does: it puts the settings that wait in effect, and
// starts a new match, or waits for a second player, unless they switch the room to free play. The
// caller must hold simLock.
func (r *GameRoom) endMatchOver(now time.Time) {
	r.applyPendingSettings()
	if r.match == nil {
		return
	}
	r.startNextMatch(now)
}

// startNextMatch starts round 1 of a new match, or waits for a second player when the room has
// fewer than two. The caller must hold simLock.
func (r *GameRoom) startNextMatch(now time.Time) {
	if len(r.playerObjects()) >= matchMinPlayers {
		r.startMatch(now)
	} else {
		r.waitForPlayers(now)
	}
}

// startMatch starts round 1 of a new match. The caller must hold simLock.
func (r *GameRoom) startMatch(now time.Time) {
	r.match.round = 0
	clear(r.match.wins)
	r.LockObject.Lock()
	r.clearPlayerStats()
	r.LockObject.Unlock()
	r.startRound(now)
}

// startRound starts the countdown of the next round of the match, with the players in place.
// The round is on the map the game master chose for it, if any, and else, with map rotation,
// every round but the room's first is on another map. The map is in place before the players are
// placed. The caller must hold simLock.
func (r *GameRoom) startRound(now time.Time) {
	if next := r.nextRoundMap; next != nil {
		r.nextRoundMap = nil
		r.setMap(next)
	} else if r.match.roundStarted {
		r.changeMap()
	}
	r.match.roundStarted = true
	r.match.round++
	r.match.enter(types.MatchPhaseCountdown, now)
	r.restartPlayers()
	for _, player := range r.playerObjects() {
		player.StartCountdown()
	}
}

// endCountdown lets the players act. The caller must hold simLock.
func (r *GameRoom) endCountdown() {
	for _, player := range r.playerObjects() {
		player.EndCountdown()
	}
}

// waitForPlayers ends the match for good, with the player that is left, if any, alive, on the map
// the game master chose for the next round, if any, which the next round keeps. The caller must
// hold simLock.
func (r *GameRoom) waitForPlayers(now time.Time) {
	r.match.round = 0
	clear(r.match.wins)
	r.match.enter(types.MatchPhaseWaiting, now)
	if r.nextRoundMap != nil {
		r.setMap(r.nextRoundMap)
	}
	r.restartPlayers()
}

// winRound gives the round to winner, and the match too if that was the last win it
// needed. The caller must hold simLock.
func (r *GameRoom) winRound(winner *game_objects.PlayerGameObject, now time.Time) {
	m := r.match
	m.wins[winner.GetID()]++
	if m.wins[winner.GetID()] >= m.roundsToWin {
		r.winMatch(winner, now)
		return
	}
	m.enter(types.MatchPhaseRoundOver, now)
	m.winnerID, m.winnerName = winner.GetID(), winner.Name
}

// winMatch ends the match with winner as its winner, and gives the awards of the match. The
// caller must hold simLock, and not LockObject.
func (r *GameRoom) winMatch(winner *game_objects.PlayerGameObject, now time.Time) {
	m := r.match
	m.enter(types.MatchPhaseMatchOver, now)
	m.winnerID, m.winnerName = winner.GetID(), winner.Name
	m.awards = r.matchAwards()
	r.siem.matchWon(r, winner.GetID(), m.round)
	log.Printf("Player %s won the match in room %s after %d rounds", winner.GetID(), r.ID, m.round)
}

// matchAwards returns the awards for the players in the room, from their stats of now, and none
// with awards off. The caller must hold simLock, and not LockObject.
func (r *GameRoom) matchAwards() []types.MatchAward {
	if r.featureOff(FeatureAwards) {
		return nil
	}
	var players []awardee
	for _, player := range r.playerObjects() {
		if stats, ok := r.GetPlayerStats(player.GetID()); ok {
			players = append(players, awardee{id: player.GetID(), name: player.Name, stats: *stats})
		}
	}
	return awardsFor(players)
}

// playerLeftMatch gives the match to the last player left, dead or alive, when a leave ends it.
// That happens before anyone can join: leaving must not save a player from losing. The caller must
// hold simLock.
func (r *GameRoom) playerLeftMatch(playerID string) {
	m := r.match
	if m == nil {
		return
	}
	delete(m.wins, playerID)
	if m.phase != types.MatchPhaseCountdown && m.phase != types.MatchPhasePlaying && m.phase != types.MatchPhaseRoundOver {
		return
	}
	players := r.playerObjects()
	if len(players) != 1 {
		return
	}
	r.winMatch(players[0], r.clock.Now())
	// If the leave came in a countdown, the players that are left can act now
	r.endCountdown()
}

// matchPhaseUnsent reports whether the match entered a phase that no update has carried
// yet. The caller must hold simLock.
func (r *GameRoom) matchPhaseUnsent() bool {
	return r.match != nil && r.match.unsent
}

// matchInfo returns the match state that goes into an update, or nil for a room in free
// play. The caller must hold simLock.
func (r *GameRoom) matchInfo() *types.MatchStateInfo {
	m := r.match
	if m == nil {
		return nil
	}
	info := &types.MatchStateInfo{
		Phase:       m.phase,
		Round:       m.round,
		RoundsToWin: m.roundsToWin,
		WinnerID:    m.winnerID,
		WinnerName:  m.winnerName,
		Scores:      []types.MatchScore{},
		Awards:      m.awards,
		Lava:        r.lavaInfo(),
	}
	if m.phase == types.MatchPhaseCountdown {
		info.CountdownEndMs = m.phaseStart.Add(roundCountdown).UnixMilli()
	}
	for _, player := range r.playerObjects() {
		info.Scores = append(info.Scores, types.MatchScore{PlayerID: player.GetID(), Name: player.Name, Wins: m.wins[player.GetID()]})
	}
	return info
}

// playerObjects returns the room's players in the order they joined. Spectators have no
// object.
func (r *GameRoom) playerObjects() []*game_objects.PlayerGameObject {
	var players []*game_objects.PlayerGameObject
	for _, id := range r.ObjectManager.GetPlayerIDs() {
		obj, _ := r.ObjectManager.GetObject(id)
		if player, ok := obj.(*game_objects.PlayerGameObject); ok {
			players = append(players, player)
		}
	}
	return players
}

// teamMembers returns the players of team in the order they joined. The caller must hold simLock.
func (r *GameRoom) teamMembers(team int) []*game_objects.PlayerGameObject {
	var members []*game_objects.PlayerGameObject
	for _, player := range r.playerObjects() {
		if player.Team() == team {
			members = append(members, player)
		}
	}
	return members
}

// smallerTeam returns the team with fewer players, or Team1 if both have as many: the team of a
// player who joins without naming one. The caller must hold simLock.
func (r *GameRoom) smallerTeam() int {
	if len(r.teamMembers(game_objects.Team2)) < len(r.teamMembers(game_objects.Team1)) {
		return game_objects.Team2
	}
	return game_objects.Team1
}

const (
	// errNoMatch is the error of a pause or resume in free play
	errNoMatch roomConflict = "A room in free play has no match to pause"
	// errTrainingNoMatch is the error of a pause or resume in a training room
	errTrainingNoMatch roomConflict = "A training room has no match to pause"
	// errPauseOutsideMatchOver is the error of a pause in any phase but match_over
	errPauseOutsideMatchOver roomConflict = "A match pauses only at its end"
	// errNotPaused is the error of a resume in any phase but paused
	errNotPaused roomConflict = "The match is not paused"
)

// pauseMatch holds a match room that is in match_over in paused, for the player with the ID
// given, which must be the game master. The check of the game master and of the phase and the
// pause are one hold of simLock. The winner and the awards of the match stay.
func (r *GameRoom) pauseMatch(playerID string) error {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	if r.GameMasterID() != playerID {
		return errNotGameMaster
	}
	m := r.match
	if m == nil {
		return errNoMatch
	}
	if m.phase != types.MatchPhaseMatchOver {
		return errPauseOutsideMatchOver
	}
	m.phase = types.MatchPhasePaused
	m.phaseStart = r.clock.Now()
	m.unsent = true
	m.pausedBy = playerID
	return nil
}

// resumeMatch ends the pause of a match room for the player with the ID given, which must be the
// game master, as the end of match_over would: with a new match, or waiting with fewer than two
// players. The new match plays by the settings of now, with any that waited since match_over.
func (r *GameRoom) resumeMatch(playerID string) error {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	if r.GameMasterID() != playerID {
		return errNotGameMaster
	}
	m := r.match
	if m == nil {
		return errNoMatch
	}
	if m.phase != types.MatchPhasePaused {
		return errNotPaused
	}
	r.endMatchOver(r.clock.Now())
	return nil
}

// pauseHolderGone reports whether the game master that paused the match no longer holds the
// pause: the role has passed, it has left the room, or it has had no connection for
// GameMasterTimeout, also when there is no candidate for the role. The caller must hold simLock,
// and not LockObject.
func (r *GameRoom) pauseHolderGone() bool {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	holder, inRoom := r.Players[r.match.pausedBy]
	if r.gameMasterID != r.match.pausedBy || !inRoom {
		return true
	}
	return !holder.connected && r.now().Sub(holder.lostConnectionAt) >= GameMasterTimeout
}
