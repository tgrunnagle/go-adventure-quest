package server

import (
	"log"
	"time"
)

// LOST_PLAYER_TIMEOUT is how long a player or spectator may be without a connection before it leaves its
// room. It leaves a person time to reload the page or get their connection back.
const LOST_PLAYER_TIMEOUT = 60 * time.Second

// PLAYER_CHECK_INTERVAL is how often the server looks for players that have been without a connection for too
// long: for LOST_PLAYER_TIMEOUT, or as game masters for GameMasterTimeout.
const PLAYER_CHECK_INTERVAL = time.Second

// removeLostPlayers removes the players and spectators that have been without a connection for
// LOST_PLAYER_TIMEOUT, as if they had left, and returns their IDs. Bot players have rules of their own, and in a
// training or stepped room nobody is removed, as clients may drive it over HTTP alone.
//
// That a player has no connection and that it is no member any more are one hold of the lock of the world. So a
// rejoin (see claimConnection) either comes first, and the player stays, or finds it gone.
func (r *GameRoom) removeLostPlayers() []string {
	if r.IsTrainingMode() || r.IsStepped() {
		return nil
	}
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	if r.closed {
		return nil
	}

	lost := r.world.forgetLost(r)
	for _, id := range lost {
		r.removePlayerObject(id, false)
		delete(r.Players, id)
		r.siem.playerLeft(r, id)
	}
	if len(lost) > 0 {
		r.updateGameMasterLocked()
		r.saveChangesLocked()
	}
	return lost
}

// forgetLost takes the members out of the world that are in a room and have been without a connection for
// LOST_PLAYER_TIMEOUT, but no bot players, and returns their IDs. The caller holds both locks of the room, which it
// takes them out of too.
func (w *world) forgetLost(room *GameRoom) []string {
	w.lock.Lock()
	defer w.lock.Unlock()
	now := w.now()
	var lost []string
	for id, m := range w.members {
		if m.zone != room || m.player.IsBot || m.player.connected || now.Sub(m.player.lostConnectionAt) < LOST_PLAYER_TIMEOUT {
			continue
		}
		delete(w.members, id)
		lost = append(lost, id)
	}
	return lost
}

// runPlayerChecks does, every PLAYER_CHECK_INTERVAL, what is due for players without a connection.
func (s *Server) runPlayerChecks() {
	for {
		time.Sleep(PLAYER_CHECK_INTERVAL)
		s.checkGameMasters()
		s.checkLostPlayers()
	}
}

// checkLostPlayers removes the players that have been without a connection for too long from all rooms, and
// shows that to the others.
func (s *Server) checkLostPlayers() {
	for _, roomID := range s.roomManager.GetGameRoomIDs() {
		room, exists := s.roomManager.GetGameRoom(roomID)
		if !exists {
			continue
		}
		lost := room.removeLostPlayers()
		if len(lost) == 0 {
			continue
		}
		log.Printf("Removed %d players without a connection from room %s", len(lost), roomID)
		s.queueFullUpdate(roomID)
		s.spectatorUpdateQueue <- SpectatorUpdateQueueItem{RoomID: roomID}
	}
}
