package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/netip"
	"strings"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/util"

	"github.com/google/uuid"
)

// A world is a place with a code and a password, which outlasts its rooms (see
// docs/architecture/backend/worlds.md). It is awake while it has a room, and otherwise asleep: only in the
// store.

// worldVersion is the version of the format of worldDocument.
const worldVersion = 1

// worldDocument is what is saved of a world.
type worldDocument struct {
	Version         int    `json:"version"`
	Name            string `json:"name"`
	Password        string `json:"password"`
	Map             string `json:"map"`
	ScriptedEnemies bool   `json:"scriptedEnemies"`
	// State is that of the rules, which alone read it
	State json.RawMessage `json:"state"`
}

var (
	// errOnlyTrainingWatched is the refusal of a join as a spectator to a room that is no training room, awake or
	// asleep. Clients get its text
	errOnlyTrainingWatched = errors.New("Only a training room can be watched") //nolint:staticcheck // ST1005: sent to the client
	// errRoomNotFound is the refusal of a join with the code of no room and no world
	errRoomNotFound = errors.New("room not found")
	// errDatabaseUnavailable is the refusal of what needs the database while it cannot be used
	errDatabaseUnavailable = errors.New("the database cannot be used now")
	// errServerStopping is the refusal of a room because the server is shutting down
	errServerStopping = errors.New("the server is stopping")
)

// cannotOpenError is the error of a world that this server does not know how to open. The world stays as it
// is.
type cannotOpenError struct {
	// reason is only for who knows the password, and otherwise empty
	reason string
}

func (e *cannotOpenError) Error() string {
	if e.reason == "" {
		return "This world cannot be opened"
	}
	return "This world cannot be opened: " + e.reason
}

// roomWorld is the world of a room. Its fields but revision never change.
type roomWorld struct {
	saver           *worldSaver
	rules           engine.SavedRuleset
	mapType         game_maps.MapType
	scriptedEnemies bool
	// revision is the number of the last document of the world. It is guarded by the room's simLock
	revision int64
}

// WithWorldStore makes the server save the rooms that are no training rooms as worlds in store. It cannot be
// combined with WithPeers: only one server may use a store.
func WithWorldStore(store engine.WorldStore) ServerOption {
	return func(s *Server) {
		s.worlds = newWorldSaver(store)
	}
}

// startWorlds starts the workers that save worlds, if the server has a store.
func (s *Server) startWorlds() {
	if s.worlds == nil {
		return
	}
	s.roomManager.addWorldCodes(s.worlds.store.Codes()...)
	go s.worlds.run()
	go s.worlds.runChecks()
}

// DatabaseTaken returns a channel that is closed once another server has taken over the database. Whoever
// runs the server has to stop it then. Without a store it never is.
func (s *Server) DatabaseTaken() <-chan struct{} {
	if s.worlds == nil {
		return nil
	}
	return s.worlds.taken
}

// Shutdown stops every world, so that nothing changes any more, and writes what waits, until ctx ends. It
// reports whether all is written. The server is of no use after it.
func (s *Server) Shutdown(ctx context.Context) bool {
	if s.worlds == nil {
		return true
	}
	rooms, openings := s.roomManager.stopOpening()
	for _, room := range rooms {
		if room.world != nil {
			room.close(nil)
		}
	}
	// A create that is under way still has to delete the world that it has saved
	allEnded := true
	for _, opening := range openings {
		select {
		case <-opening.done:
		case <-ctx.Done():
			allEnded = false
		}
	}
	saved := s.worlds.flush(ctx, "") && allEnded
	s.worlds.stop()
	return saved
}

// isWorld reports whether the rooms of a create are worlds.
func (s *Server) isWorld(room *GameRoom) bool {
	_, canSave := room.rules.(engine.SavedRuleset)
	return s.worlds != nil && canSave && !room.IsTrainingMode() && !room.IsStepped()
}

// maxRooms is the most rooms, not counting stepped ones, that the server may have.
func (s *Server) maxRooms() int {
	if s.trainingStepAPIEnabled {
		return math.MaxInt
	}
	return MaxRooms
}

// createWorld makes a new room, which nobody else has yet, the room of a new world. It draws a code, saves
// the world and adds the room. Its errors are errDatabaseUnavailable, errServerStopping, errNoFreeRoomCode
// and those of AddGameRoomBelowLimit but for a taken code. With an error neither room nor world exists.
func (s *Server) createWorld(room *GameRoom, mapType game_maps.MapType, scriptedEnemies bool, onAdd func()) error {
	code, err := s.reserveFreeCode(room.creator)
	if err != nil {
		return err
	}
	room.RoomCode = code
	room.Password = util.GeneratePassword(util.WorldPasswordLength)
	first, err := room.startWorld(s.worlds, mapType, scriptedEnemies, 0)
	if err != nil {
		s.roomManager.dropOpening(code, err)
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
	defer cancel()
	saved, err := s.worlds.store.Save(ctx, code, first.revision, first.document)
	if err != nil || !saved {
		if err != nil {
			s.worlds.noteFailure(err)
			// The write may have been done, or may still arrive
			s.worlds.delete(code)
		}
		// The code stays taken, as the database may have it
		s.roomManager.addWorldCodes(code)
		s.roomManager.dropOpening(code, errDatabaseUnavailable)
		return errDatabaseUnavailable
	}
	s.roomManager.addWorldCodes(code)
	if err := s.openRoom(room, onAdd); err != nil {
		// In this order, as Shutdown waits for the opening before it writes what waits
		s.worlds.delete(code)
		s.roomManager.dropOpening(code, err)
		return err
	}
	return nil
}

// reserveFreeCode draws a code that no room and no world has, and keeps a place for the room of a new world.
func (s *Server) reserveFreeCode(creator netip.Prefix) (string, error) {
	for range maxRoomCodeDraws {
		code := s.newRoomCode()
		if err := s.roomManager.reserve(code, creator, s.maxRooms()); !errors.Is(err, errRoomCodeTaken) {
			return code, err
		}
	}
	return "", errNoFreeRoomCode
}

// openRoom adds the room of a world in the place that was kept for it, and starts its tick loop. After an error
// dropOpening must follow.
func (s *Server) openRoom(room *GameRoom, onAdd func()) error {
	// Before anyone can find the room, as the cleanup removes one without activity
	s.serverLock.Lock()
	s.recordActivityLocked(room.ID, false)
	s.serverLock.Unlock()
	room.StartTickLoop(s.tick)
	if err := s.roomManager.finishOpening(room, onAdd); err != nil {
		room.StopTickLoop()
		s.serverLock.Lock()
		s.forgetRoomLocked(room.ID)
		s.serverLock.Unlock()
		return err
	}
	return nil
}

// tick runs a tick of a room on a goroutine of its own.
func (s *Server) tick(room *GameRoom, event *game_objects.GameEvent) {
	go s.processEvent(room, event)
}

// joinByCode adds a player to the room with a code, for a client, and wakes the world with that code if it is
// asleep. A spectator with the right password is refused unless it is a training room, before anything changes.
// Its errors are errRoomNotFound, errOnlyTrainingWatched, those of joinWithPassword and those of wakeWorld.
func (s *Server) joinByCode(code, password string, client netip.Prefix, player *ConnectedPlayer) (*GameRoom, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
	defer cancel()
	for {
		room, exists := s.roomManager.GetGameRoomByCode(code)
		if !exists {
			var err error
			if room, err = s.wakeWorld(ctx, code, password, client, player.IsSpectator); err != nil {
				return nil, err
			}
		}
		if room.isPassword(password) {
			if player.IsSpectator && !room.IsTrainingMode() {
				return room, errOnlyTrainingWatched
			}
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
		select {
		case <-room.gone:
			// The activity that was recorded above, maybe after the room had been forgotten
			s.serverLock.Lock()
			s.forgetRoomLocked(room.ID)
			s.serverLock.Unlock()
		case <-s.roomManager.stopping:
			return nil, errServerStopping
		}
	}
}

// wakeWorld returns the room of the world with a code, and makes it if the world is asleep and the password
// is right, but not for a spectator. However many join at once, one of them makes the room and the others wait
// for it. The room counts for the client that made it. Its errors are errRoomNotFound, errWrongRoomPassword,
// errOnlyTrainingWatched, errDatabaseUnavailable, errServerStopping, a cannotOpenError, errTooManyRooms and
// errTooManyOpenRooms.
func (s *Server) wakeWorld(ctx context.Context, code, password string, client netip.Prefix, isSpectator bool) (*GameRoom, error) {
	code = strings.ToUpper(code)
	if s.worlds == nil || !s.roomManager.hasWorldCode(code) {
		return nil, errRoomNotFound
	}
	// Checked before a place is kept, which would refuse others theirs
	if _, _, err := s.loadWorld(ctx, code, password); err != nil {
		return nil, err
	}
	if isSpectator {
		return nil, errOnlyTrainingWatched
	}

	waking, isMine, err := s.roomManager.startWaking(code, client, s.maxRooms())
	if err != nil {
		return nil, err
	}
	if !isMine {
		select {
		case <-waking.done:
			return waking.room, waking.err
		case <-ctx.Done():
			return nil, errDatabaseUnavailable
		}
	}
	room, err := s.buildWorld(ctx, code, password, client)
	if err != nil {
		s.roomManager.dropOpening(code, err)
		return nil, err
	}
	if err := s.openRoom(room, func() { s.siem.roomCreated(room, string(room.world.mapType)) }); err != nil {
		s.roomManager.dropOpening(code, err)
		return nil, err
	}
	log.Printf("A world woke as game room %s", room.ID)
	return room, nil
}

// buildWorld makes the room of a world that is asleep, and that nobody else can wake meanwhile.
func (s *Server) buildWorld(ctx context.Context, code, password string, client netip.Prefix) (*GameRoom, error) {
	// Read again: the world may have been awake since the password was checked
	saved, revision, err := s.loadWorld(ctx, code, password)
	if err != nil {
		return nil, err
	}
	if !s.game.Maps().Has(saved.Map) {
		return nil, &cannotOpenError{fmt.Sprintf("this server does not have its map %q", saved.Map)}
	}
	mapType := game_maps.MapType(saved.Map)
	options := []RoomOption{withSIEMEvents(s.siem), withCreator(client), withSavedState(saved.State)}
	if saved.ScriptedEnemies {
		options = append(options, withScriptedEnemies())
	}
	room, err := NewGameRoom(s.game, uuid.New().String(), saved.Name, saved.Password, code, mapType, options...)
	if err != nil {
		return nil, err
	}
	// startWorld makes it the room of a world, or refuses if the game cannot save it
	if _, err := room.startWorld(s.worlds, mapType, saved.ScriptedEnemies, revision); err != nil {
		return nil, err
	}
	if s.login == nil && room.world.rules.HasAccounts() {
		// Anybody could join under the name of an account
		return nil, &cannotOpenError{"its heroes belong to accounts, and this server has no login"}
	}
	return room, nil
}

// loadWorld reads a world from the store for a client that gives a password. Only with the right one does it say
// why a world cannot be opened. Its errors are errRoomNotFound, errWrongRoomPassword, errDatabaseUnavailable
// and a cannotOpenError.
func (s *Server) loadWorld(ctx context.Context, code, password string) (*worldDocument, int64, error) {
	document, revision, err := s.worlds.store.Load(ctx, code)
	if err != nil {
		s.worlds.noteFailure(err)
		return nil, 0, errDatabaseUnavailable
	}
	if document == nil {
		return nil, 0, errRoomNotFound
	}
	var format struct {
		Version  int    `json:"version"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(document, &format); err != nil || format.Password == "" {
		// Such as in a format that has it elsewhere
		log.Printf("A world cannot be opened: no password can be read in its document of format %d", format.Version)
		return nil, 0, &cannotOpenError{}
	}
	if !passwordMatches(format.Password, password) {
		return nil, 0, errWrongRoomPassword
	}
	if format.Version != worldVersion {
		return nil, 0, &cannotOpenError{fmt.Sprintf("it is saved in the unknown format %d", format.Version)}
	}
	var saved worldDocument
	if err := json.Unmarshal(document, &saved); err != nil {
		return nil, 0, &cannotOpenError{"it cannot be read"}
	}
	return &saved, revision, nil
}

// startWorld makes a room, which nobody else has yet, that of a world whose last document has a revision. It
// returns the document of the next revision, which it does not hand on.
func (r *GameRoom) startWorld(saver *worldSaver, mapType game_maps.MapType, scriptedEnemies bool, revision int64) (worldWrite, error) {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	rules, canSave := r.rules.(engine.SavedRuleset)
	if !canSave {
		return worldWrite{}, errors.New("the game cannot save its rooms")
	}
	r.world = &roomWorld{saver: saver, rules: rules, mapType: mapType, scriptedEnemies: scriptedEnemies, revision: revision}
	return r.nextDocumentLocked()
}

// nextDocumentLocked returns a document of the world as it is, with the next revision. The caller must hold
// simLock.
func (r *GameRoom) nextDocumentLocked() (worldWrite, error) {
	state, err := r.world.rules.Save()
	if err != nil {
		return worldWrite{}, fmt.Errorf("the state of the rules cannot be saved: %w", err)
	}
	document, err := json.Marshal(worldDocument{ //nolint:gosec // G117: the password is saved, as whoever joins again sees it
		Version: worldVersion, Name: r.name, Password: r.Password, Map: string(r.world.mapType),
		ScriptedEnemies: r.world.scriptedEnemies, State: state,
	})
	if err != nil {
		return worldWrite{}, fmt.Errorf("the world cannot be saved: %w", err)
	}
	r.world.revision++
	return worldWrite{revision: r.world.revision, document: document}, nil
}

// saveLocked hands on a document of the room's world to be written, without waiting, and reports whether
// there is one. The caller must hold simLock.
func (r *GameRoom) saveLocked() bool {
	write, err := r.nextDocumentLocked()
	if err != nil {
		log.Printf("Room %s: %v", r.ID, err) //nolint:gosec // G706: the ID is the server's own, and the error has no text of a client
		return false
	}
	r.world.saver.put(r.RoomCode, write)
	return true
}

// saveChangesLocked saves the room's world if the state of its rules has changed. A room without a world is
// not saved. The caller must hold simLock, since before the change.
func (r *GameRoom) saveChangesLocked() {
	if r.world != nil && r.world.rules.Changed() {
		r.saveLocked()
	}
}

// saveLast saves the room's world, changed or not, and waits until that is written. It returns the revision
// that is saved then, and false if it could not be written. No lock may be held. A room without a world has
// nothing to write.
func (r *GameRoom) saveLast() (int64, bool) {
	if r.world == nil {
		return 0, true
	}
	r.simLock.Lock()
	handedOn := !r.closed && r.saveLocked()
	revision := r.world.revision
	r.simLock.Unlock()
	if !handedOn {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
	defer cancel()
	return revision, r.world.saver.flush(ctx, r.RoomCode)
}
