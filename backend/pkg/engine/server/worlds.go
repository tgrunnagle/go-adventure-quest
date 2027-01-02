package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"net/netip"
	"slices"
	"strings"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/util"

	"github.com/google/uuid"
)

// A saved world is a place with a code and a password, which outlasts its rooms (see
// docs/architecture/backend/worlds.md). It is awake while it has rooms, and otherwise asleep: only in the
// store.

// worldVersion is the version of the format of worldDocument.
const worldVersion = 2

// worldDocument is what is saved of a world.
type worldDocument struct {
	Version         int    `json:"version"`
	Name            string `json:"name"`
	Password        string `json:"password"`
	Map             string `json:"map"`
	ScriptedEnemies bool   `json:"scriptedEnemies"`
	// Zones has the state of each zone by its map, and Heroes what each player has, by whose it is. Only the
	// rules read them
	Zones  map[game_maps.MapType]json.RawMessage `json:"zones"`
	Heroes map[engine.Owner]json.RawMessage      `json:"heroes"`
	// State is that of the whole world in a document of format 1, which this server still reads
	State json.RawMessage `json:"state,omitempty"`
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
		if room.world.isSaved() {
			room.world.close(nil)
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

// isWorld reports whether the world of a new room is saved.
func (s *Server) isWorld(room *GameRoom) bool {
	_, canSave := room.world.game.(engine.SavedGame)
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
func (s *Server) createWorld(room *GameRoom, onAdd func()) error {
	code, err := s.reserveFreeCode(room.creator)
	if err != nil {
		return err
	}
	room.world.setCode(code)
	room.world.setPassword(util.GeneratePassword(util.WorldPasswordLength))
	first, err := room.world.startSaving(s.worlds, 0)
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

// openRoom adds the rooms of the world of a room in the place that was kept for them, and starts their tick loops.
// After an error dropOpening must follow.
func (s *Server) openRoom(room *GameRoom, onAdd func()) error {
	// Before anyone can find the room, as the cleanup removes one without activity
	s.serverLock.Lock()
	s.recordActivityLocked(room.ID, false)
	s.serverLock.Unlock()
	s.startTicks(room.world)
	if err := s.roomManager.finishOpening(room, onAdd); err != nil {
		for _, zone := range room.world.zones {
			zone.StopTickLoop()
		}
		room.world.noteGone()
		s.forgetWorld(room.world)
		return err
	}
	return nil
}

// startTicks starts the tick loops of the rooms of a world, whose players from now on move between them and get Party
// messages.
func (s *Server) startTicks(w *world) {
	w.playerMoved = s.playerMoved
	for _, zone := range w.zones {
		zone.StartTickLoop(s.tick)
	}
	if w.first().hasParty() {
		go s.runParty(w)
	}
}

// tick runs a tick of a room on a goroutine of its own.
func (s *Server) tick(room *GameRoom, event *game_objects.GameEvent) {
	go s.processEvent(room, event)
}

// joinByCode adds a player to the world with a code, for a client, wakes it if it is asleep, and returns the room
// that the player is in. It is the first one of the world with an error, or nil if there is none. A spectator with
// the right password is refused unless it is a training room, before anything changes. Its errors are
// errRoomNotFound, errOnlyTrainingWatched, those of joinWithPassword and those of wakeWorld.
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
		zone, err := joinWorldWithPassword(room.world, password, player, nil)
		if err == nil {
			return zone, nil
		}
		if !errors.Is(err, errRoomClosed) {
			return room, err
		}
		// Whoever closed the world is about to remove it, unless something has changed until then
		select {
		case <-room.world.reopened():
		case <-room.world.gone:
			// The activity that was recorded above, maybe after the world had been forgotten
			s.forgetWorld(room.world)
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
	if err := s.openRoom(room, func() { s.siem.worldCreated(room.world) }); err != nil {
		s.roomManager.dropOpening(code, err)
		return nil, err
	}
	log.Printf("A world woke as game room %s", room.ID)
	return room, nil
}

// buildWorld makes the rooms of a world that is asleep, and that nobody else can wake meanwhile, and returns the first.
func (s *Server) buildWorld(ctx context.Context, code, password string, client netip.Prefix) (*GameRoom, error) {
	// Read again: the world may have been awake since the password was checked
	saved, revision, err := s.loadWorld(ctx, code, password)
	if err != nil {
		return nil, err
	}
	if !s.game.Maps().Has(saved.Map) {
		return nil, &cannotOpenError{fmt.Sprintf("this server does not have its map %q", saved.Map)}
	}
	state, err := s.worldState(saved)
	if err != nil {
		return nil, &cannotOpenError{err.Error()}
	}
	if s.login == nil && state.HasAccounts() {
		// Anybody could join under the name of an account
		return nil, &cannotOpenError{"its heroes belong to accounts, and this server has no login"}
	}
	mapType := game_maps.MapType(saved.Map)
	zones, err := s.game.Maps().Zones(mapType)
	if err != nil {
		return nil, err
	}
	for zone := range state.Zones {
		// Nobody could come to what it has
		if !slices.Contains(zones, zone) {
			return nil, &cannotOpenError{fmt.Sprintf("no way leads to its map %q any more", zone)}
		}
	}
	options := []RoomOption{withSIEMEvents(s.siem), withCreator(client), withSavedState(state), withZones()}
	if saved.ScriptedEnemies {
		options = append(options, withScriptedEnemies())
	}
	room, err := NewGameRoom(s.game, uuid.New().String(), saved.Name, saved.Password, code, mapType, options...)
	if err != nil {
		return nil, err
	}
	if _, err := room.world.startSaving(s.worlds, revision); err != nil {
		return nil, err
	}
	return room, nil
}

// worldState returns the state in a document, if the game can play it. The error says why it cannot.
func (s *Server) worldState(saved *worldDocument) (*engine.WorldState, error) {
	game, canSave := s.game.(engine.SavedGame)
	if !canSave {
		return nil, errors.New("the game cannot save its rooms")
	}
	state := &engine.WorldState{Zones: saved.Zones, Heroes: saved.Heroes}
	if saved.Version == 1 {
		var err error
		if state, err = game.SplitWorld(game_maps.MapType(saved.Map), saved.State); err != nil {
			return nil, err
		}
	}
	return state, game.CheckWorld(game.Maps(), state)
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
	if format.Version != 1 && format.Version != worldVersion {
		return nil, 0, &cannotOpenError{fmt.Sprintf("it is saved in the unknown format %d", format.Version)}
	}
	var saved worldDocument
	if err := json.Unmarshal(document, &saved); err != nil {
		return nil, 0, &cannotOpenError{"it cannot be read"}
	}
	return &saved, revision, nil
}

// startSaving makes a world, which nobody else has yet, one that saver saves and whose last document has a
// revision. It returns the document of the next revision, which it does not hand on.
func (w *world) startSaving(saver *worldSaver, revision int64) (worldWrite, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.saver, w.revision = saver, revision
	return w.nextDocumentLocked()
}

// nextDocumentLocked returns a document of the world as it is, with the next revision. The caller must hold
// lock.
func (w *world) nextDocumentLocked() (worldWrite, error) {
	document, err := json.Marshal(worldDocument{ //nolint:gosec // G117: the password is saved, as whoever joins again sees it
		Version: worldVersion, Name: w.name, Password: w.first().Password, Map: string(w.mapType),
		ScriptedEnemies: w.scriptedEnemies, Zones: w.state.Zones, Heroes: w.state.Heroes,
	})
	if err != nil {
		return worldWrite{}, fmt.Errorf("the world cannot be saved: %w", err)
	}
	w.revision++
	return worldWrite{revision: w.revision, document: document}, nil
}

// saveLocked hands on a document of the world to be written, without waiting, and reports whether there is one.
// The caller must hold lock.
func (w *world) saveLocked() bool {
	if !w.isSaved() {
		return false
	}
	write, err := w.nextDocumentLocked()
	if err != nil {
		log.Printf("Room %s: %v", w.first().ID, err) //nolint:gosec // G706: the ID is the server's own, and the error has no text of a client
		return false
	}
	w.saver.put(w.first().RoomCode, write)
	return true
}

// saveChangesLocked tells the room's world what has changed of the state of the rules, and saves that. The caller
// must hold simLock, since before the change.
func (r *GameRoom) saveChangesLocked() {
	rules, canSave := r.rules.(engine.SavedRuleset)
	if !canSave || r.IsTrainingMode() {
		return
	}
	changes, err := rules.Save()
	if err != nil {
		log.Printf("Room %s: the state of the rules cannot be saved: %v", r.ID, err) //nolint:gosec // G706: as above
		return
	}
	if !changes.IsEmpty() {
		r.world.noteChanges(r.Map().GetType(), changes)
	}
}

// saveLastChangesLocked is saveChangesLocked for a room that closes, and so has no next tick.
func (r *GameRoom) saveLastChangesLocked() {
	if rules, canSave := r.rules.(engine.SavedRuleset); canSave {
		rules.NoteChanges()
	}
	r.saveChangesLocked()
}

// noteZone is noteZoneLocked for a caller without the lock.
func (w *world) noteZone(zone game_maps.MapType, state json.RawMessage) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.noteZoneLocked(zone, state)
}

// noteZoneLocked takes over the state of a zone. The caller must hold lock.
func (w *world) noteZoneLocked(zone game_maps.MapType, state json.RawMessage) {
	if before, exists := w.state.Zones[zone]; !exists || !bytes.Equal(before, state) {
		w.zonesRevision++
	}
	w.state.Zones[zone] = state
}

// savedZones returns a copy of what the rules last saved of every zone, and zonesRevision.
func (w *world) savedZones() (map[game_maps.MapType]json.RawMessage, int64) {
	w.lock.Lock()
	defer w.lock.Unlock()
	return maps.Clone(w.state.Zones), w.zonesRevision
}

// noteChanges takes over what has changed in a zone and of its players, as one revision.
func (w *world) noteChanges(zone game_maps.MapType, changes engine.Changes) {
	w.lock.Lock()
	defer w.lock.Unlock()
	if changes.Zone != nil {
		w.noteZoneLocked(zone, changes.Zone)
	}
	for owner, hero := range changes.Heroes {
		if hero == nil {
			delete(w.state.Heroes, owner)
		} else {
			w.state.Heroes[owner] = hero
		}
	}
	w.saveLocked()
}

// saveLast saves the world, changed or not, and waits until that is written. It returns the revision that is
// saved then, and false if it could not be written. No lock may be held. A world without a database has nothing
// to write.
func (w *world) saveLast() (int64, bool) {
	w.lock.Lock()
	if !w.isSaved() {
		defer w.lock.Unlock()
		return w.revision, true
	}
	handedOn := w.closing == nil && w.saveLocked()
	revision := w.revision
	w.lock.Unlock()
	if !handedOn {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
	defer cancel()
	return revision, w.saver.flush(ctx, w.first().RoomCode)
}
