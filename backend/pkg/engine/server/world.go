package server

import (
	"encoding/json"
	"maps"
	"sync"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
)

// world is what the rooms of one game share: its name, who is in it, and the newest state of what outlasts it
// (see docs/architecture/backend/worlds.md). Every room is of a world, also one that is not saved and one for
// training.
type world struct {
	// zones are the rooms of the world, the one that it began with first. This and the fields up to lock are set
	// before anyone else has the world, and never change
	zones           []*GameRoom
	mapType         game_maps.MapType
	game            engine.Game
	scriptedEnemies bool
	// saver writes the documents of the world, and is nil if the world is not saved
	saver *worldSaver
	// gone is closed when the rooms of the world have been removed from the server
	gone     chan struct{}
	goneOnce sync.Once
	// playerMoved is called after each arrival of a player from another zone, without a lock, and may be nil
	playerMoved func(player *ConnectedPlayer, from, to *GameRoom)

	// lock guards the fields below, and when players connected (see ConnectedPlayer). It comes after the simLock
	// and the LockObject of a room, and before the lock of the saver
	lock sync.Mutex
	// now reads the wall clock, for the connections of the players
	now func() time.Time
	// name is the name of the world, which a game master may change
	name string
	// members are the players and spectators in all zones, and those on their way into one, by their IDs
	members map[string]*member
	// arrivals counts the joins and the connections to players
	arrivals int64
	// partySeq is the number of the last Party message of the world (see party.go)
	partySeq int64
	// revision is the number of the last document of the world
	revision int64
	// state is what the rules last saved of every zone and of every player that has something. It is empty in a
	// training room and for a game that saves nothing
	state engine.WorldState
	// zonesRevision grows each time that the state of a zone becomes another one, also in a world that is not saved
	zonesRevision int64
	// keepsakes are what the rules keep of the players that left, by whose they are. They are not saved
	keepsakes map[engine.Owner]keptThing
	// closing is set from when the world begins to close, and closed if it stays open after all. Nobody comes
	// into a world that has it
	closing chan struct{}
	// isOver is whether a world that closes must not open again, and over is closed then
	isOver bool
	over   chan struct{}
}

// keptThing is what a player left behind at a time of the clock of the first zone.
type keptThing struct {
	keepsake *engine.Keepsake
	at       time.Time
}

// member is a player or spectator of a world.
type member struct {
	player *ConnectedPlayer
	// zone is the room that it is in, or nil while it is on its way into one
	zone *GameRoom
	// settled is closed when its way has ended: it is in a zone then, or no member any more
	settled chan struct{}
}

func newWorld(game engine.Game, name string, mapType game_maps.MapType, scriptedEnemies bool, now func() time.Time) *world {
	return &world{
		game: game, name: name, mapType: mapType, scriptedEnemies: scriptedEnemies, now: now,
		members: make(map[string]*member), gone: make(chan struct{}), over: make(chan struct{}),
		state: engine.WorldState{Zones: make(map[game_maps.MapType]json.RawMessage), Heroes: make(map[engine.Owner]json.RawMessage)},
	}
}

// first returns the room that the world began with.
func (w *world) first() *GameRoom {
	return w.zones[0]
}

// isSaved reports whether the world outlasts its rooms.
func (w *world) isSaved() bool {
	return w.saver != nil
}

// memberCount returns how many players and spectators are in the world or on their way into it.
func (w *world) memberCount() int {
	w.lock.Lock()
	defer w.lock.Unlock()
	return len(w.members)
}

// hasPeople reports whether a player or spectator that is no bot player is in the world.
func (w *world) hasPeople() bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	for _, m := range w.members {
		if !m.player.IsBot {
			return true
		}
	}
	return false
}

// zoneOf returns the room that a player or spectator is in, or nil if it is not in the world. While it is on its
// way it waits for the arrival, so no lock may be held.
func (w *world) zoneOf(playerID string) *GameRoom {
	for {
		zone, settled := w.zoneNow(playerID)
		if zone != nil || settled == nil {
			return zone
		}
		<-settled
	}
}

// zoneNow returns the room that a player or spectator is in. While it is on its way that is nil, and settled
// is closed when it has arrived. Both are nil if it is not in the world.
func (w *world) zoneNow(playerID string) (zone *GameRoom, settled <-chan struct{}) {
	w.lock.Lock()
	defer w.lock.Unlock()
	m := w.members[playerID]
	if m == nil {
		return nil, nil
	}
	return m.zone, m.settled
}

// isMember reports whether a player or spectator is in the world or on its way into a zone.
func (w *world) isMember(playerID string) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	return w.members[playerID] != nil
}

// authenticate returns the error of claimConnection for a player, a token and the account that sent it, wherever in
// the world the player is.
func (w *world) authenticate(playerID, token, account string) error {
	w.lock.Lock()
	defer w.lock.Unlock()
	m := w.members[playerID]
	if m == nil {
		return errPlayerNotFound
	}
	if !m.player.isProvenBy(token, account) {
		return errInvalidPlayerToken
	}
	return nil
}

// join adds a player to the world, unless it is there already, its username is taken, or the world is full or
// about to be removed. It takes the place of the player with its username, if that one has no connection. It
// comes into zone or, if that is nil, where chooseZone puts it. join returns the room that it is in. No lock may
// be held.
func (w *world) join(playerID string, player *ConnectedPlayer, zone *GameRoom) (*GameRoom, error) {
	m, before, err := w.admit(playerID, player)
	if err != nil {
		return nil, err
	}
	// The place of the one before is taken, and its token worth nothing. Now its object has to go
	var left *GameRoom
	if before != nil {
		<-before.settled
		left = before.zone
	}
	for {
		target := zone
		if target == nil {
			target = w.chooseZone(player)
		}
		if left != nil && left != target {
			left.removeReplaced(before.player)
			left = nil
			continue
		}
		var replaced *ConnectedPlayer
		if left != nil {
			replaced = before.player
		}
		if err := target.takeIn(m, replaced, nil); err != nil {
			return nil, err
		}
		return target, nil
	}
}

// admit makes a player a member that is on its way, and returns it with the member whose place it takes, or nil.
// Both are one hold of the lock, so of several joins with one name one gets the place, and no rejoin comes in
// between (see claimConnection).
func (w *world) admit(playerID string, player *ConnectedPlayer) (m, before *member, err error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	if w.closing != nil {
		return nil, nil, errRoomClosed
	}
	if w.members[playerID] != nil {
		return nil, nil, errPlayerExists
	}
	now := w.now()
	before = w.memberBeforeLocked(player)
	if before != nil && (before.player.connected || !before.player.wasConnected && now.Sub(before.player.lostConnectionAt) < NAME_CONNECT_TIMEOUT) {
		return nil, nil, &nameTakenError{name: before.player.Name}
	}
	if before == nil && len(w.members) >= MaxRoomPlayers {
		return nil, nil, errRoomFull
	}
	if before != nil {
		delete(w.members, before.player.ID)
	}
	// It has no connection yet
	player.joinedAt = time.Now()
	player.connected, player.wasConnected = false, false
	player.lostConnectionAt = now
	player.tookPlace = before != nil
	m = &member{player: player, settled: make(chan struct{})}
	w.members[playerID] = m
	w.arrivals++
	w.claimHeroLocked(player)
	return m, before, nil
}

// claimHeroLocked gives the account of a player the hero of its username, if the account has none and that one is from
// a time without login, and so of no account. From then on it is the account's. It happens in the hold of the lock that
// lets the player in, so of several accounts with one name one gets the hero. The caller must hold lock.
func (w *world) claimHeroLocked(player *ConnectedPlayer) {
	owner, before := player.owner(), engine.Owner{Username: username(player.Name)}
	hero, exists := w.state.Heroes[before]
	if player.account == "" || w.state.Heroes[owner] != nil || !exists {
		return
	}
	for _, m := range w.members {
		if m.player.owner() == before {
			return // Somebody plays it
		}
	}
	delete(w.state.Heroes, before)
	w.state.Heroes[owner] = hero
	w.saveLocked()
}

// memberBeforeLocked returns the member that has the hero of a player that joins: the one of its account or, without
// login, of its username. It is nil if there is none, as always in a training room, where neither means anything. The
// caller must hold lock.
func (w *world) memberBeforeLocked(joining *ConnectedPlayer) *member {
	if w.first().IsTrainingMode() {
		return nil
	}
	wanted := joining.owner()
	for _, m := range w.members {
		if m.player.owner() == wanted {
			return m
		}
	}
	return nil
}

// chooseZone returns the room that a player which joins comes into: the zone of its checkpoint, and otherwise the
// first zone.
func (w *world) chooseZone(player *ConnectedPlayer) *GameRoom {
	w.lock.Lock()
	defer w.lock.Unlock()
	if game, canSave := w.game.(engine.SavedGame); canSave {
		if zone := w.zoneOn(game.HeroZone(w.state.Heroes[player.owner()])); zone != nil {
			return zone
		}
	}
	return w.first()
}

// connect records that a player has an open connection, unless its place was taken or nobody comes into the world
// any more. It reports whether it did.
func (w *world) connect(player *ConnectedPlayer) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	if m := w.members[player.ID]; m == nil || m.player != player || w.closing != nil {
		return false
	}
	player.connected, player.wasConnected = true, true
	w.arrivals++
	return true
}

// savedHero returns what is saved for a player, or nil if that is nothing.
func (w *world) savedHero(player *ConnectedPlayer) json.RawMessage {
	w.lock.Lock()
	defer w.lock.Unlock()
	return w.state.Heroes[player.owner()]
}

// keep keeps what a player leaves behind, if that is anything, until it joins again or until it does not count any
// more. The rules get it whichever zone the player comes into.
func (w *world) keep(owner engine.Owner, keepsake *engine.Keepsake) {
	now := w.first().clock.Now()
	w.lock.Lock()
	defer w.lock.Unlock()
	maps.DeleteFunc(w.keepsakes, func(_ engine.Owner, kept keptThing) bool { return now.Sub(kept.at) >= kept.keepsake.For })
	delete(w.keepsakes, owner)
	if keepsake == nil {
		return
	}
	if w.keepsakes == nil {
		w.keepsakes = make(map[engine.Owner]keptThing)
	}
	w.keepsakes[owner] = keptThing{keepsake: keepsake, at: now}
}

// takeKeepsake returns what a player that joins has left behind and how long ago, or nil if there is nothing that still
// counts. Nobody gets it again.
func (w *world) takeKeepsake(owner engine.Owner) (*engine.Keepsake, time.Duration) {
	now := w.first().clock.Now()
	w.lock.Lock()
	defer w.lock.Unlock()
	kept, exists := w.keepsakes[owner]
	delete(w.keepsakes, owner)
	if ago := now.Sub(kept.at); exists && ago < kept.keepsake.For {
		return kept.keepsake, ago
	}
	return nil, 0
}

// forgetHeroes drops what is saved for each player, and what those that left have left behind.
func (w *world) forgetHeroes() {
	w.lock.Lock()
	defer w.lock.Unlock()
	clear(w.state.Heroes)
	clear(w.keepsakes)
}

// settle ends the way of a member in a room, or with nil outside of the world. It reports whether the member may
// come in: somebody may have taken its place meanwhile. The caller holds the simLock and the LockObject of the
// room, so that whoever finds the member there finds it in the room too.
func (w *world) settle(m *member, zone *GameRoom) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	defer close(m.settled)
	if w.members[m.player.ID] != m {
		return false
	}
	if zone == nil {
		delete(w.members, m.player.ID)
		return false
	}
	m.zone = zone
	return true
}

// forget takes a player out of the members, if that has not happened yet, and reports whether it was one. The
// caller holds the simLock of its room, which it takes out too.
func (w *world) forget(playerID string) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	_, wasMember := w.members[playerID]
	delete(w.members, playerID)
	return wasMember
}

// remove takes a player out of the world, after its arrival if it is on its way, and returns the room that it
// was in, or nil if there is none. No lock may be held.
func (w *world) remove(playerID string) *GameRoom {
	for {
		zone := w.zoneOf(playerID)
		if zone == nil || zone.RemovePlayer(playerID) || zone.isClosed() {
			return zone
		}
		// It has gone on into another room
	}
}

// isConnected reports whether a player of the world has an open connection.
func (w *world) isConnected(playerID string) bool {
	w.lock.Lock()
	defer w.lock.Unlock()
	m := w.members[playerID]
	return m != nil && m.player.connected
}

// setConnected records which players have an open connection.
func (w *world) setConnected(connected map[string]bool) {
	w.lock.Lock()
	defer w.lock.Unlock()
	now := w.now()
	for id, m := range w.members {
		if m.player.connected && !connected[id] {
			m.player.lostConnectionAt = now
		}
		m.player.connected = connected[id]
		m.player.wasConnected = m.player.wasConnected || m.player.connected
	}
}

// worldMark says how far a world had come at some moment (see world.close).
type worldMark struct {
	revision, arrivals int64
}

// arrivalCount returns world.arrivals.
func (w *world) arrivalCount() int64 {
	w.lock.Lock()
	defer w.lock.Unlock()
	return w.arrivals
}

// close closes the world for good with all of its rooms, so that nothing changes it any more and nobody comes
// into it, and reports whether it did. With a mark it does so only if nothing that is saved has changed since,
// and nobody has joined, connected or is on its way. No lock may be held.
//
// Nobody holds the simLock of two rooms, so the rooms close one after the other. What still changes in one until
// then is saved, and with a mark the world then opens again.
func (w *world) close(since *worldMark) bool {
	w.lock.Lock()
	if since == nil && !w.isOver {
		w.isOver = true
		close(w.over)
	}
	if w.closing != nil {
		w.lock.Unlock()
		if since == nil {
			w.setClosed(true)
		}
		return false
	}
	if since != nil && (w.revision != since.revision || w.arrivals != since.arrivals || w.hasTravellersLocked()) {
		w.lock.Unlock()
		return false
	}
	w.closing = make(chan struct{})
	w.lock.Unlock()

	w.setClosed(true)
	w.lock.Lock()
	staysClosed := since == nil || w.isOver || w.revision == since.revision
	w.lock.Unlock()
	if staysClosed {
		return true
	}
	w.setClosed(false)
	w.lock.Lock()
	defer w.lock.Unlock()
	if w.isOver {
		return false
	}
	close(w.closing)
	w.closing = nil
	return false
}

// setClosed closes each room of the world, or opens them again unless the world is over. What a room that closes has not
// saved yet it saves first.
func (w *world) setClosed(closed bool) {
	for _, zone := range w.zones {
		zone.simLock.Lock()
		if closed {
			zone.saveLastChangesLocked()
		}
		zone.LockObject.Lock()
		w.lock.Lock()
		zone.closed = closed || w.isOver
		w.lock.Unlock()
		zone.LockObject.Unlock()
		zone.simLock.Unlock()
	}
}

// hasTravellersLocked reports whether a member is on its way. The caller must hold lock.
func (w *world) hasTravellersLocked() bool {
	for _, m := range w.members {
		if m.zone == nil {
			return true
		}
	}
	return false
}

// reopened returns a channel that is closed once the world is open again, which it may be already.
func (w *world) reopened() <-chan struct{} {
	w.lock.Lock()
	defer w.lock.Unlock()
	if w.closing != nil {
		return w.closing
	}
	isOpen := make(chan struct{})
	close(isOpen)
	return isOpen
}

// staysOpen waits while the world closes, and reports whether it is open after all. No lock may be held.
func (w *world) staysOpen() bool {
	select {
	case <-w.reopened():
		return true
	case <-w.gone:
	case <-w.over:
	}
	return false
}

// noteGone says that the rooms of the world have been removed.
func (w *world) noteGone() {
	w.goneOnce.Do(func() { close(w.gone) })
}

// setCode gives the world a code, before anyone else has it.
func (w *world) setCode(code string) {
	for _, zone := range w.zones {
		zone.RoomCode = code
	}
}

// setPassword gives the world a password, before anyone else has it.
func (w *world) setPassword(password string) {
	for _, zone := range w.zones {
		zone.Password = password
	}
}

// zoneIDs returns the IDs of the rooms of the world.
func (w *world) zoneIDs() []string {
	ids := make([]string, 0, len(w.zones))
	for _, zone := range w.zones {
		ids = append(ids, zone.ID)
	}
	return ids
}
