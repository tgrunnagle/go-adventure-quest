package server

import (
	"errors"
	"log"
	"time"
)

// A room is closed before it is removed, so that nothing gets lost in between (see "Closing a room" in
// docs/architecture/backend/rooms.md).

// errRoomNotFound is the refusal of a join with a code that no room has.
var errRoomNotFound = errors.New("room not found")

// roomMark says how far a room had come at some moment (see GameRoom.close).
type roomMark struct {
	// arrivals is GameRoom.arrivals
	arrivals int64
}

// close closes the room for good, so that nothing changes it any more and nobody joins it, and reports
// whether it did. With a mark it does so only if nobody has joined or connected since.
func (r *GameRoom) close(since *roomMark) bool {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	if r.closed {
		return false
	}
	if since != nil && r.arrivals != since.arrivals {
		return false
	}
	r.closed = true
	return true
}

// arrivalCount returns GameRoom.arrivals.
func (r *GameRoom) arrivalCount() int64 {
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	return r.arrivals
}

// removalReason returns why a room is to be removed now, or an empty string if it is not.
func (s *Server) removalReason(room *GameRoom) string {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	now := time.Now()
	switch {
	case s.isInactiveLocked(room, now):
		return removedInactive
	case !room.hasPeople():
		return removedEmpty
	case s.isUnattendedLocked(room, now):
		return removedUnattended
	default:
		return ""
	}
}

// removeRoomIfIdle removes a room that has a reason to be removed. No lock may be held.
func (s *Server) removeRoomIfIdle(room *GameRoom) {
	// In this order. Who joins records its activity first, so it either shows in the reason, or arrives after
	// the mark
	mark := &roomMark{arrivals: room.arrivalCount()}
	reason := s.removalReason(room)
	if reason == "" || !room.close(mark) {
		return
	}
	s.roomManager.RemoveGameRoom(room.ID)
	s.serverLock.Lock()
	s.forgetRoomLocked(room.ID)
	s.serverLock.Unlock()
	s.siem.roomRemoved(room, reason)
	log.Printf("Removed game room %s: %s", room.ID, reason)
}

// joinByCode adds a player to the room with a code. Its errors are errRoomNotFound and those of
// joinWithPassword.
func (s *Server) joinByCode(code, password string, player *ConnectedPlayer) (*GameRoom, error) {
	for {
		room, exists := s.roomManager.GetGameRoomByCode(code)
		if !exists {
			return nil, errRoomNotFound
		}
		if room.isPassword(password) {
			// Before the join, so that the cleanup either sees that somebody comes or closes the room first
			s.serverLock.Lock()
			s.recordActivityLocked(room.ID, player.IsBot)
			s.serverLock.Unlock()
		}
		_, err := joinWithPassword(room, password, player)
		if !errors.Is(err, errRoomClosed) {
			return room, err
		}
		// Whoever closed the room is about to remove it
		<-room.gone
		// The activity that was recorded above, maybe after the room had been forgotten
		s.serverLock.Lock()
		s.forgetRoomLocked(room.ID)
		s.serverLock.Unlock()
	}
}
