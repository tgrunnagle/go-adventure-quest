package server

import (
	"log"
	"time"
)

// A room is closed before it is removed, so that nothing gets lost in between (see "Closing a room" in
// docs/architecture/backend/rooms.md).

// roomMark says how far a room had come at some moment (see GameRoom.close).
type roomMark struct {
	// revision is that of the room's world, or 0 without one
	revision int64
	// arrivals is GameRoom.arrivals
	arrivals int64
}

// close closes the room for good, so that nothing changes it any more and nobody joins it, and reports
// whether it did. With a mark it does so only if nothing that is saved has changed since, and nobody has
// joined or connected.
func (r *GameRoom) close(since *roomMark) bool {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	if r.closed {
		return false
	}
	if since != nil && (r.arrivals != since.arrivals || r.world != nil && r.world.revision != since.revision) {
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

// removeRoomIfIdle removes a room that has a reason to be removed. Its world is written before, and if that
// fails the room stays. No lock may be held.
func (s *Server) removeRoomIfIdle(room *GameRoom) {
	if s.removalReason(room) == "" {
		return
	}
	revision, saved := room.saveLast()
	if !saved {
		return
	}
	// In this order. Who joins records its activity first, so it either shows in the reason, or arrives after
	// the mark
	mark := &roomMark{revision: revision, arrivals: room.arrivalCount()}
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
