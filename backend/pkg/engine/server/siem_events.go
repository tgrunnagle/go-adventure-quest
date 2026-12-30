package server

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
)

// The names of the SIEM events. With the attribute keys and values below they are a contract
// with the SIEM's dashboards and rules: add to them, but never rename or remove one.
const (
	siemServerStarted = "adventure_quest.server.started"
	siemRoomCreated   = "adventure_quest.room.created"
	siemRoomRemoved   = "adventure_quest.room.removed"
	siemPlayerJoined  = "adventure_quest.player.joined"
	siemPlayerLeft    = "adventure_quest.player.left"
	siemPlayerMoved   = "adventure_quest.player.moved"
	siemPlayerDied    = "adventure_quest.player.died"
	siemAccessDenied  = "adventure_quest.access.denied"
	siemClientLimited = "adventure_quest.client.limited"
)

// The values of the reason attribute of siemRoomRemoved.
const (
	removedInactive = "inactive"
	removedEmpty    = "empty"
	// removedUnattended is a room where no person has had a connection or activity for
	// ROOM_UNATTENDED_TIMEOUT, with bots playing in it or nobody
	removedUnattended = "unattended"
	removedClosed     = "closed"
)

// deniedOperation is what a refused request asked for.
type deniedOperation string

const (
	deniedJoin           deniedOperation = "join"
	deniedRejoin         deniedOperation = "rejoin"
	deniedState          deniedOperation = "state"
	deniedStats          deniedOperation = "stats"
	deniedReset          deniedOperation = "reset"
	deniedAction         deniedOperation = "action"
	deniedAddBot         deniedOperation = "add_bot"
	deniedRemoveBot      deniedOperation = "remove_bot"
	deniedListBots       deniedOperation = "list_bots"
	deniedChangeSettings deniedOperation = "change_settings"
	// deniedControl is control of the enemies of a room
	deniedControl deniedOperation = "control"
	// deniedLogin is any request under /api/ or a RejoinGame, on a server that requires login
	deniedLogin deniedOperation = "login"
)

// deniedReason is why a request was refused.
type deniedReason string

const (
	deniedRoomNotFound   deniedReason = "room_not_found"
	deniedWrongPassword  deniedReason = "wrong_password"
	deniedPlayerNotFound deniedReason = "player_not_found"
	deniedMissingToken   deniedReason = "missing_token"
	deniedInvalidToken   deniedReason = "invalid_token"
	// deniedNotGameMaster is a token of a player of the room that is not its game master, for
	// something only the game master may do
	deniedNotGameMaster deniedReason = "not_game_master"
	// deniedMissingLogin is a request without an access token, and deniedInvalidLogin one whose token
	// proves no account
	deniedMissingLogin deniedReason = "missing_login"
	deniedInvalidLogin deniedReason = "invalid_login"
)

// siemEvents sends SIEM events: records for a security monitoring system about what happens
// in the games. They are not game events (see game_objects.GameEvent), which drive the
// simulation. The zero value sends nothing.
//
// Sending only puts a record into a queue in memory, so it is allowed while a lock is held.
// No event may hold text taken from a request, such as a name, code, password or token, nor
// an ID as a client sent it: the IDs come from the room and player that were found.
type siemEvents struct {
	logger otellog.Logger
}

// newSIEMEvents returns the siemEvents that send to provider, or nothing if it is nil.
func newSIEMEvents(provider otellog.LoggerProvider) siemEvents {
	if provider == nil {
		return siemEvents{}
	}
	return siemEvents{logger: provider.Logger("go-ws-server/pkg/engine/server")}
}

func (e siemEvents) emit(name string, severity otellog.Severity, attributes ...attribute.KeyValue) {
	if e.logger == nil {
		return
	}
	var record otellog.Record
	record.SetEventName(name)
	// For receivers that do not know the event name field
	record.SetBody(attribute.StringValue(name))
	record.SetTimestamp(time.Now())
	record.SetSeverity(severity)
	record.SetSeverityText(severity.String())
	record.AddAttributes(attributes...)
	e.logger.Emit(context.Background(), record)
}

func (e siemEvents) serverStarted() {
	e.emit(siemServerStarted, otellog.SeverityInfo)
}

// roomCreated reports a new room on the map mapName, the name of one of the server's maps.
func (e siemEvents) roomCreated(room *GameRoom, mapName string) {
	e.emit(siemRoomCreated, otellog.SeverityInfo, roomIDAttribute(room), roomModeAttribute(room), attribute.String("room.map", mapName))
}

// worldCreated reports the rooms of a new world, each on its map.
func (e siemEvents) worldCreated(w *world) {
	for _, zone := range w.zones {
		e.roomCreated(zone, string(zone.Map().GetType()))
	}
}

func (e siemEvents) roomRemoved(room *GameRoom, reason string) {
	e.emit(siemRoomRemoved, otellog.SeverityInfo, roomIDAttribute(room), roomModeAttribute(room), attribute.String("reason", reason))
}

// playerJoined reports a join. isSpectator is the role of the player, which it keeps.
func (e siemEvents) playerJoined(room *GameRoom, playerID string, isSpectator bool) {
	role := "player"
	if isSpectator {
		role = "spectator"
	}
	e.emit(siemPlayerJoined, otellog.SeverityInfo, roomIDAttribute(room), roomModeAttribute(room), playerIDAttribute(playerID), attribute.String("role", role))
}

func (e siemEvents) playerLeft(room *GameRoom, playerID string) {
	e.emit(siemPlayerLeft, otellog.SeverityInfo, roomIDAttribute(room), roomModeAttribute(room), playerIDAttribute(playerID))
}

// playerMoved reports that a player went from one room of its world to another, unless the room that it left has
// reported too many. While events are off, the room keeps no times of them.
func (e siemEvents) playerMoved(from, to *GameRoom, playerID string) {
	if e.logger == nil || !from.moveEvents.allow(from.clock.Now()) {
		return
	}
	e.emit(siemPlayerMoved, otellog.SeverityInfo,
		roomIDAttribute(from), attribute.String("to_room.id", to.ID), roomModeAttribute(from), playerIDAttribute(playerID))
}

// maxRoomEvents is the most events of one kind that a room reports within any roomEventWindow: deaths, and players
// that go into another room. Without it, one client could send any number of events with full rooms that it resets, or
// by walking to and fro.
const (
	maxRoomEvents   = 120
	roomEventWindow = time.Minute
)

// roomEventLimit limits the events of one kind that a room reports. The zero value is ready for use.
type roomEventLimit struct {
	mu sync.Mutex
	// sentAt holds the times of the last maxRoomEvents reports, the oldest at next once it
	// is full
	sentAt []time.Time
	next   int
}

// allow reports whether one more event may be reported now, and counts it if so.
func (l *roomEventLimit) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.sentAt) < maxRoomEvents {
		l.sentAt = append(l.sentAt, now)
		return true
	}
	if now.Sub(l.sentAt[l.next]) < roomEventWindow {
		return false
	}
	l.sentAt[l.next] = now
	l.next = (l.next + 1) % maxRoomEvents
	return true
}

// playerDied reports a death, unless the room has reported too many. The caller must hold
// the room's simulation lock. killerID is the other player who gets a kill for it, or empty.
// A training room reports none: at up to 20x speed they would drown all other events. While
// events are off, the room keeps no times of deaths that nobody would hear of.
func (e siemEvents) playerDied(room *GameRoom, playerID, killerID string) {
	if e.logger == nil || room.IsTrainingMode() || !room.deathEvents.allow(room.clock.Now()) {
		return
	}
	attributes := []attribute.KeyValue{roomIDAttribute(room), roomModeAttribute(room), playerIDAttribute(playerID)}
	if killerID != "" {
		attributes = append(attributes, attribute.String("cause", "opponent"), attribute.String("killer.id", killerID))
	} else {
		attributes = append(attributes, attribute.String("cause", "other"))
	}
	e.emit(siemPlayerDied, otellog.SeverityInfo, attributes...)
}

// accessDenied reports a refused request. room is the room it was for, or nil if there is
// none. Handlers call Server.reportDenied instead, which limits these events.
func (e siemEvents) accessDenied(operation deniedOperation, reason deniedReason, room *GameRoom) {
	attributes := []attribute.KeyValue{attribute.String("operation", string(operation)), attribute.String("reason", string(reason))}
	if room != nil {
		attributes = append(attributes, roomIDAttribute(room))
	}
	e.emit(siemAccessDenied, otellog.SeverityWarn, attributes...)
}

// clientLimited reports that a client went over a limit. It does not say which client: that
// would be an address.
func (e siemEvents) clientLimited(limit clientLimit) {
	e.emit(siemClientLimited, otellog.SeverityWarn, attribute.String("limit", string(limit)))
}

func roomIDAttribute(room *GameRoom) attribute.KeyValue {
	return attribute.String("room.id", room.ID)
}

func roomModeAttribute(room *GameRoom) attribute.KeyValue {
	mode := "free_play"
	if room.IsTrainingMode() {
		mode = "training"
	}
	return attribute.String("room.mode", mode)
}

func playerIDAttribute(playerID string) attribute.KeyValue {
	return attribute.String("player.id", playerID)
}
