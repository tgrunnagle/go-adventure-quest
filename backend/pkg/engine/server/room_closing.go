package server

import (
	"log"
	"time"
)

// A world is closed with its rooms before it is removed, so that nothing gets lost in between (see "Closing a
// room" in docs/architecture/backend/rooms.md).

// removalReason returns why a world is to be removed now, or an empty string if it is not.
func (s *Server) removalReason(w *world) string {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	now := time.Now()
	switch {
	case s.isInactiveLocked(w, now):
		return removedInactive
	case !w.hasPeople():
		return removedEmpty
	case s.isUnattendedLocked(w, now):
		return removedUnattended
	default:
		return ""
	}
}

// removeWorldIfIdle removes the rooms of a world that has a reason to be removed. It is written before, and if
// that fails it stays. No lock may be held.
func (s *Server) removeWorldIfIdle(w *world) {
	if s.removalReason(w) == "" {
		return
	}
	revision, saved := w.saveLast()
	if !saved {
		return
	}
	// In this order. Who joins records its activity first, so it either shows in the reason, or arrives after
	// the mark
	mark := &worldMark{revision: revision, arrivals: w.arrivalCount()}
	reason := s.removalReason(w)
	if reason == "" || !w.close(mark) {
		return
	}
	s.roomManager.RemoveGameRoom(w.first().ID)
	s.forgetWorld(w)
	for _, zone := range w.zones {
		s.siem.roomRemoved(zone, reason)
		log.Printf("Removed game room %s: %s", zone.ID, reason)
	}
}

// forgetWorld drops what the server records of the rooms of a world that it removed.
func (s *Server) forgetWorld(w *world) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	for _, zone := range w.zones {
		s.forgetRoomLocked(zone.ID)
	}
}
