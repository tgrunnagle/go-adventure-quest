package server

import (
	"errors"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	// errTooManyRooms is the refusal of a room because too many of its kind exist
	errTooManyRooms = errors.New("too many rooms")
	// errTooManyOpenRooms is the refusal of a room because its creator has too many
	errTooManyOpenRooms = errors.New("too many open rooms of one client")
	// errRoomCodeTaken is the refusal of a room because another room has its code
	errRoomCodeTaken = errors.New("room code taken")
)

type RoomManager struct {
	// gameRooms has the rooms by their IDs, all zones of a world among them
	gameRooms map[string]*GameRoom
	// worlds has the first room of each world, and steppedRooms counts the stepped ones among them. The limits
	// count these
	worlds       map[string]*GameRoom
	steppedRooms int
	// listVersion is the version of the last list that listRooms returned
	listVersion int64
	// openings are the places kept for rooms of worlds that are being saved for the first time or that wake,
	// by the code of the world. They count for the limits as rooms do
	openings map[string]*opening
	// worldCodes has the codes of all worlds, awake or asleep, which no other room gets
	worldCodes map[string]bool
	// stopping is closed when the server shuts down. No opening ends with a room from then on
	stopping chan struct{}
	roomLock sync.Mutex
}

// opening is the place that is kept for the room of a world.
type opening struct {
	// creator is the client that the room counts for
	creator netip.Prefix
	// done is closed when it has ended. Only then may others read room, or err if there is none
	done chan struct{}
	room *GameRoom
	err  error
}

func NewRoomManager() *RoomManager {
	return &RoomManager{
		gameRooms: make(map[string]*GameRoom),
		worlds:    make(map[string]*GameRoom),
		// So that the versions also rise when the server restarts
		listVersion: time.Now().UnixNano(),
		openings:    make(map[string]*opening),
		worldCodes:  make(map[string]bool),
		stopping:    make(chan struct{}),
	}
}

// AddGameRoomBelowLimit adds a room, with the others of its world, which count as one. It
// returns errTooManyRooms if maxRooms rooms of its kind, stepped or not, already exist, and errTooManyOpenRooms if the client that created it
// has MaxOpenRoomsPerClient. Below the limits it returns errRoomCodeTaken if a room with the
// same code or a world with it exists. If the room is added, onAdd runs before anyone can find it. onAdd must not
// use the RoomManager.
func (s *RoomManager) AddGameRoomBelowLimit(room *GameRoom, maxRooms int, onAdd func()) error {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	if err := s.checkLimitsLocked(room.creator, room.IsStepped(), maxRooms); err != nil {
		return err
	}
	if s.isCodeTakenLocked(room.RoomCode) {
		return errRoomCodeTaken
	}
	onAdd()
	s.addLocked(room)
	return nil
}

// checkLimitsLocked returns errTooManyOpenRooms or errTooManyRooms if a client cannot have another room,
// stepped or not, of which there may be maxRooms. The caller must hold roomLock.
func (s *RoomManager) checkLimitsLocked(client netip.Prefix, isStepped bool, maxRooms int) error {
	if s.hasMaxOpenRoomsLocked(client) {
		return errTooManyOpenRooms
	}
	existing := s.steppedRooms
	if !isStepped {
		existing = len(s.worlds) - s.steppedRooms + len(s.openings)
	}
	if existing >= maxRooms {
		return errTooManyRooms
	}
	return nil
}

// isCodeTakenLocked reports whether a room, or a world, has a code. The caller must hold roomLock.
func (s *RoomManager) isCodeTakenLocked(code string) bool {
	_, hasRoom := s.roomByCodeLocked(code)
	return hasRoom || s.openings[code] != nil || s.worldCodes[code]
}

// addWorldCodes keeps codes for the worlds that have them.
func (s *RoomManager) addWorldCodes(codes ...string) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	for _, code := range codes {
		s.worldCodes[code] = true
	}
}

// hasWorldCode reports whether a code is kept for a world.
func (s *RoomManager) hasWorldCode(code string) bool {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	return s.worldCodes[code]
}

// isStopping reports whether the server shuts down. Under roomLock no opening can begin between the answer and
// stopOpening.
func (s *RoomManager) isStopping() bool {
	select {
	case <-s.stopping:
		return true
	default:
		return false
	}
}

// reserve keeps a place for the room of a new world that a client makes. Its errors are errServerStopping and
// those of AddGameRoomBelowLimit. Without one, finishOpening must follow, or dropOpening if there is no room.
func (s *RoomManager) reserve(code string, client netip.Prefix, maxRooms int) error {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	if s.isStopping() {
		return errServerStopping
	}
	if err := s.checkLimitsLocked(client, false, maxRooms); err != nil {
		return err
	}
	if s.isCodeTakenLocked(code) {
		return errRoomCodeTaken
	}
	s.openings[code] = &opening{creator: client, done: make(chan struct{})}
	return nil
}

// startWaking returns the opening of a world that is asleep, and whether it is the caller's: then nobody else
// has begun one, and the same must follow as after reserve. For a world that is awake it returns an
// opening that has ended with its room. Its errors are errServerStopping, errTooManyRooms and
// errTooManyOpenRooms.
func (s *RoomManager) startWaking(code string, client netip.Prefix, maxRooms int) (waking *opening, isMine bool, err error) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	if underway := s.openings[code]; underway != nil {
		return underway, false, nil
	}
	waking = &opening{creator: client, done: make(chan struct{})}
	if room, isAwake := s.roomByCodeLocked(code); isAwake {
		waking.room = room
		close(waking.done)
		return waking, false, nil
	}
	if s.isStopping() {
		return nil, false, errServerStopping
	}
	if err := s.checkLimitsLocked(client, false, maxRooms); err != nil {
		return nil, false, err
	}
	s.openings[code] = waking
	return waking, true, nil
}

// finishOpening adds a room, with the others of its world, in the place that was kept for its code. onAdd is
// that of AddGameRoomBelowLimit.
// While the server stops it adds nothing and returns errServerStopping, and dropOpening must follow.
func (s *RoomManager) finishOpening(room *GameRoom, onAdd func()) error {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	if s.isStopping() {
		return errServerStopping
	}
	onAdd()
	s.addLocked(room)
	s.endOpeningLocked(room.RoomCode, room, nil)
	return nil
}

// dropOpening gives up the place that was kept for a code, because of err.
func (s *RoomManager) dropOpening(code string, err error) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	s.endOpeningLocked(code, nil, err)
}

// endOpeningLocked ends an opening with a room or an error; the caller must hold roomLock.
func (s *RoomManager) endOpeningLocked(code string, room *GameRoom, err error) {
	ended := s.openings[code]
	ended.room, ended.err = room, err
	close(ended.done)
	delete(s.openings, code)
}

// stopOpening lets no opening begin from now on and makes those under way end without a room. It
// returns the first room of each world that there is and those openings. It may be called once.
func (s *RoomManager) stopOpening() ([]*GameRoom, []*opening) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	close(s.stopping)
	return slices.Collect(maps.Values(s.worlds)), slices.Collect(maps.Values(s.openings))
}

// HasMaxOpenRooms reports whether MaxOpenRoomsPerClient rooms that client created exist. It never
// does for the zero value, which is everyone while the client limits are off.
func (s *RoomManager) HasMaxOpenRooms(client netip.Prefix) bool {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	return s.hasMaxOpenRoomsLocked(client)
}

// hasMaxOpenRoomsLocked is HasMaxOpenRooms for a caller that holds roomLock.
func (s *RoomManager) hasMaxOpenRoomsLocked(client netip.Prefix) bool {
	if !client.IsValid() {
		return false
	}
	open := 0
	for _, room := range s.worlds {
		if room.creator == client {
			open++
		}
	}
	for _, opening := range s.openings {
		if opening.creator == client {
			open++
		}
	}
	return open >= MaxOpenRoomsPerClient
}

// addLocked adds a room with the others of its world; the caller must hold roomLock.
func (s *RoomManager) addLocked(room *GameRoom) {
	first := room.world.first()
	if old, exists := s.worlds[first.ID]; exists && old.IsStepped() {
		s.steppedRooms--
	}
	s.worlds[first.ID] = first
	if first.IsStepped() {
		s.steppedRooms++
	}
	for _, zone := range room.world.zones {
		s.gameRooms[zone.ID] = zone
	}
}

// RemoveGameRoom stops and removes a room, with the others of its world, and reports whether it was there.
func (s *RoomManager) RemoveGameRoom(roomID string) bool {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	room, exists := s.gameRooms[roomID]
	if exists {
		for _, zone := range room.world.zones {
			// Stop the room's tick loop before removing
			zone.StopTickLoop()
			delete(s.gameRooms, zone.ID)
		}
		delete(s.worlds, room.world.first().ID)
		if room.IsStepped() {
			s.steppedRooms--
		}
		room.world.noteGone()
	}
	return exists
}

func (s *RoomManager) GetGameRoom(roomID string) (*GameRoom, bool) {
	s.roomLock.Lock()
	room, exists := s.gameRooms[roomID]
	s.roomLock.Unlock()
	return room, exists
}

// GetGameRoomByCode returns the first room of the world with a code.
func (s *RoomManager) GetGameRoomByCode(roomCode string) (*GameRoom, bool) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	return s.roomByCodeLocked(roomCode)
}

// roomByCodeLocked is GetGameRoomByCode for a caller that holds roomLock.
func (s *RoomManager) roomByCodeLocked(roomCode string) (*GameRoom, bool) {
	roomCode = strings.ToUpper(roomCode)
	for _, room := range s.worlds {
		if room.RoomCode == roomCode {
			return room, true
		}
	}
	return nil, false
}

func (s *RoomManager) GetGameRoomIDs() []string {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()

	var ids []string
	for id := range s.gameRooms {
		ids = append(ids, id)
	}
	return ids
}

// listWorlds returns every world.
func (s *RoomManager) listWorlds() []*world {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()
	worlds := make([]*world, 0, len(s.worlds))
	for _, room := range s.worlds {
		worlds = append(worlds, room.world)
	}
	return worlds
}

// listRooms returns the ID and code of every room, and a version that is higher with each
// call. Both come from one hold of roomLock, so a list with a higher version is never older.
func (s *RoomManager) listRooms() (version int64, rooms []roomEntry) {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()

	s.listVersion++
	rooms = make([]roomEntry, 0, len(s.gameRooms))
	for _, room := range s.gameRooms {
		rooms = append(rooms, roomEntry{ID: room.ID, Code: room.RoomCode})
	}
	return s.listVersion, rooms
}

// GetTrainingRooms returns all active training game rooms.
func (s *RoomManager) GetTrainingRooms() []*GameRoom {
	s.roomLock.Lock()
	defer s.roomLock.Unlock()

	var rooms []*GameRoom
	for _, room := range s.gameRooms {
		if room.IsTrainingMode() {
			rooms = append(rooms, room)
		}
	}
	return rooms
}
