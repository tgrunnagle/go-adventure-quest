package server

import (
	"go-ws-server/pkg/engine"
	"log"
)

// setSpectator makes a person of the room a spectator or a player, and reports whether that
// changed its role. The person keeps its place, its connection and the role of game master.
//
// To spectator, its player object goes by the rules of a leave. To player, it gets a new object by
// the rules of a join, which are told that it spectated.
//
// It does nothing for somebody who is not in the room any more, a bot player, or in a training,
// stepped or closed room. The check and the switch are one hold of simLock, so nobody who has left meanwhile
// gets an object, which nobody could remove.
func (r *GameRoom) setSpectator(playerID string, isSpectator bool) bool {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	defer r.saveChangesLocked()

	if r.closed || r.IsTrainingMode() || r.IsStepped() {
		return false
	}
	player, inRoom := r.GetPlayer(playerID)
	if !inRoom || player.IsBot || player.IsSpectator == isSpectator {
		return false
	}

	if isSpectator {
		r.removePlayerObject(playerID, true)
	}
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	player.IsSpectator = isSpectator
	if isSpectator {
		log.Printf("Player %s spectates in room %s", playerID, r.ID)
		return true
	}

	r.AddObject(r.rules.NewPlayer(engine.Join{PlayerID: playerID, Name: player.Name, Username: username(player.Name), Saved: r.world.savedHero(player.Name), FromSpectator: true}))
	log.Printf("Spectator %s plays in room %s", playerID, r.ID)
	return true
}
