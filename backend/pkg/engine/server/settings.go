package server

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// errNotGameMaster is the error of a request of the game master from a player that is not the
// game master, as the role may have passed since the request was let in.
var errNotGameMaster = errors.New("not the game master")

// MaxRoomNameLength is the most characters a room name may have, as many as a player name.
const MaxRoomNameLength = MaxPlayerNameLength

// validateRoomName checks a room name that a request to create a game or to change the settings
// asks for: it is required, not only spaces, and has at most MaxRoomNameLength characters.
func validateRoomName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("RoomName is required")
	}
	if utf8.RuneCountInString(name) > MaxRoomNameLength {
		return fmt.Errorf("RoomName must have at most %d characters", MaxRoomNameLength)
	}
	return nil
}

// RoomName returns the name of the room's world, which a game master may change while it runs.
func (r *GameRoom) RoomName() string {
	r.world.lock.Lock()
	defer r.world.lock.Unlock()
	return r.world.name
}

// rename gives the room's world a name, which must be valid, for the player with the ID given, and reports
// whether that changed it. Only the game master of the room may do so. The check of the game master and the
// change are one hold of simLock. A room that is about to be removed keeps its name: the error is
// errRoomClosed.
func (r *GameRoom) rename(playerID string, name string) (bool, error) {
	r.simLock.Lock()
	defer r.simLock.Unlock()

	if r.closed {
		return false, errRoomClosed
	}
	if r.GameMasterID() != playerID {
		return false, errNotGameMaster
	}
	return r.world.rename(name), nil
}

// rename gives the world a name, saves that, and reports whether it changed the name.
func (w *world) rename(name string) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	if name == w.name {
		return false
	}
	w.name = name
	w.saveLocked()
	return true
}
