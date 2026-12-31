package server

import (
	"encoding/json"
	"fmt"
	"log"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/util"

	"github.com/google/uuid"
)

// The rooms of a world are its zones, and players go from one to another through the passages of the maps (see
// docs/architecture/backend/zones.md). A player leaves in one hold of the simLock of one room and joins in one of
// the other. In between it is on its way: a member of the world that is in no room.

// withZones makes the room the first zone of a world that has all zones to which passages lead.
func withZones() RoomOption {
	return func(c *roomConfig) {
		c.hasZones = true
	}
}

// inWorld makes the room a further zone of a world.
func inWorld(w *world) RoomOption {
	return func(c *roomConfig) {
		c.world = w
	}
}

// addZones makes the other rooms of the world of a new room, with the options of that one.
func (r *GameRoom) addZones(game engine.Game, tickConfig *TickConfig, options []RoomOption) error {
	zones, err := game.Maps().Zones(r.world.mapType)
	if err != nil {
		return fmt.Errorf("failed to find the zones of the world: %w", err)
	}
	options = append(options[:len(options):len(options)], inWorld(r.world))
	for _, zone := range zones[1:] {
		room, err := NewGameRoomWithTickConfig(game, uuid.New().String(), r.world.name, r.Password, r.RoomCode, zone, tickConfig, options...)
		if err != nil {
			return err
		}
		r.world.zones = append(r.world.zones, room)
	}
	return nil
}

// zoneOn returns the room of the world on a map, or nil if it has none.
func (w *world) zoneOn(mapType game_maps.MapType) *GameRoom {
	for _, zone := range w.zones {
		if zone.Map().GetType() == mapType {
			return zone
		}
	}
	return nil
}

// letGoLocked lets a player leave for another zone, and reports whether it did: not while the world closes, nor if
// somebody has just taken the player's place. The arrival follows on a goroutine of its own. The caller must hold
// simLock, and have saved what has changed.
func (r *GameRoom) letGoLocked(departure engine.Departure) bool {
	to := r.world.zoneOn(departure.To)
	if to == nil || to == r {
		return false
	}
	r.LockObject.Lock()
	defer r.LockObject.Unlock()
	m := r.world.setOnItsWay(departure.PlayerID, r)
	if m == nil {
		return false
	}
	r.removePlayerObject(departure.PlayerID)
	delete(r.Players, departure.PlayerID)
	r.updateGameMasterLocked()
	go r.world.arrive(m, r, to, &engine.Arrival{Passage: departure.Passage, Luggage: departure.Luggage})
	return true
}

// setOnItsWay makes a member of the world that is in a room one that is on its way, and returns it, or nil if it may
// not go now. The caller holds both locks of the room.
func (w *world) setOnItsWay(playerID string, from *GameRoom) *member {
	w.lock.Lock()
	defer w.lock.Unlock()
	m := w.members[playerID]
	if m == nil || m.zone != from || w.closing != nil {
		return nil
	}
	m.zone, m.settled = nil, make(chan struct{})
	return m
}

// arrive ends the way of a player from one room to another. No lock may be held.
func (w *world) arrive(m *member, from, to *GameRoom, arrival *engine.Arrival) {
	if err := to.takeIn(m, nil, arrival); err != nil {
		// Somebody has taken its place meanwhile, or the server stops
		to.siem.playerLeft(from, m.player.ID)
		log.Printf("Player %s left on its way from room %s to room %s: %q", m.player.ID, from.ID, to.ID, err) //nolint:gosec // G706: the IDs are the server's own, and %q escapes the name in the error
		return
	}
	if w.playerMoved != nil {
		w.playerMoved(m.player, from, to)
	}
}

// playerMoved shows that a player has gone from one room to another, and lets its connections follow. No lock may
// be held.
func (s *Server) playerMoved(player *ConnectedPlayer, from, to *GameRoom) {
	s.siem.playerMoved(from, to, player.ID)
	var connections []*Connection
	s.serverLock.Lock()
	s.recordActivityLocked(to.ID, player.IsBot)
	for _, zone := range to.world.zones {
		for _, conn := range s.connectionsByRoom[zone.ID] {
			if conn.PlayerID == player.ID {
				connections = append(connections, conn)
			}
		}
	}
	s.serverLock.Unlock()
	s.queueFullUpdates([]string{from.ID, to.ID})
	// Each on a goroutine of its own, as one may not read
	for _, conn := range connections {
		go s.followPlayer(conn, to.world)
	}
}

// followPlayer moves a connection to the room that its player is in now, and tells the client. That waits for a
// message that is being written, and what is written to the connection afterwards is of the new room (see
// writeToRoomConnection). It does nothing for a connection that has left the world, and if the player is on its way
// again it does nothing either: the next arrival moves the connection.
func (s *Server) followPlayer(conn *Connection, w *world) {
	zone := s.tellMove(conn, w)
	if zone == nil {
		return
	}
	// Without the WriteMutex, as whoever takes this from the queue waits for it
	s.queueFullUpdate(zone.ID)
	s.sendParty(zone, conn)
}

// tellMove is the part of followPlayer that nothing else may be written in between. It returns the room that the
// connection is in now, or nil if it has not moved or is broken.
func (s *Server) tellMove(conn *Connection, w *world) *GameRoom {
	conn.WriteMutex.Lock()
	defer conn.WriteMutex.Unlock()
	zone, player := s.moveConnection(conn, w)
	if zone == nil {
		return nil
	}
	if err := conn.writeLocked(rejoined(zone, player)); err != nil {
		log.Printf("tellMove: Error sending RejoinGameResponse to connection %s: %v", conn.ID, err)
		return nil
	}
	return zone
}

// moveConnection makes a connection one of the room that its player is in now, and returns that room and the
// player, or nil if the connection stays where it is.
func (s *Server) moveConnection(conn *Connection, w *world) (*GameRoom, *ConnectedPlayer) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	if s.connectionsByRoom[conn.RoomID][conn.ID] != conn || w.zoneByID(conn.RoomID) == nil {
		return nil, nil
	}
	zone, _ := w.zoneNow(conn.PlayerID)
	if zone == nil || zone.ID == conn.RoomID {
		return nil, nil
	}
	player, inRoom := zone.GetPlayer(conn.PlayerID)
	if !inRoom {
		return nil, nil // It has just gone on
	}
	s.dropConnectionLocked(conn)
	s.addConnectionLocked(conn, zone.ID)
	return zone, player
}

// zoneByID returns the room of the world with an ID, or nil.
func (w *world) zoneByID(roomID string) *GameRoom {
	for _, zone := range w.zones {
		if zone.ID == roomID {
			return zone
		}
	}
	return nil
}

// addConnectionLocked makes a connection one of a room, whose party it does not know yet. The caller must hold serverLock.
func (s *Server) addConnectionLocked(conn *Connection, roomID string) {
	conn.RoomID, conn.party = roomID, partyState{}
	if s.connectionsByRoom[roomID] == nil {
		s.connectionsByRoom[roomID] = make(map[string]*Connection)
	}
	s.connectionsByRoom[roomID][conn.ID] = conn
}

// dropConnectionLocked takes a connection out of its room, if it is in one. The caller must hold serverLock.
func (s *Server) dropConnectionLocked(conn *Connection) {
	delete(s.connectionsByRoom[conn.RoomID], conn.ID)
	if len(s.connectionsByRoom[conn.RoomID]) == 0 {
		delete(s.connectionsByRoom, conn.RoomID)
	}
}

// placeOf returns the IDs of the room and of the player of a connection. The room can change at any time, as the
// connection follows its player.
func (s *Server) placeOf(conn *Connection) (roomID, playerID string) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	return conn.RoomID, conn.PlayerID
}

// rejoined returns the message that tells a client which room it is in.
func rejoined(room *GameRoom, player *ConnectedPlayer) types.Message {
	mapSizeX, mapSizeY := room.Map().GetSize()
	var moves any
	if !room.IsTrainingMode() {
		moves = room.rules.Moves()
	}
	return types.Message{
		Type: "RejoinGameResponse",
		Payload: util.Must(json.Marshal(types.RejoinGameResponse{
			Success:      true,
			RoomID:       room.ID,
			RoomName:     room.RoomName(),
			RoomCode:     room.RoomCode,
			RoomPassword: room.Password,
			PlayerName:   player.Name,
			PlayerID:     player.ID,
			MapTheme:     room.Map().GetTheme(),
			Game:         room.gameName,
			MapSizeX:     mapSizeX,
			MapSizeY:     mapSizeY,
			Zone:         string(room.Map().GetType()),
			ZoneName:     room.Map().GetName(),
			Moves:        moves,
		})),
	}
}
