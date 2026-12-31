package server

import (
	"cmp"
	"encoding/json"
	"log"
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
)

// A Party message tells a page who is in its world, and where the heroes in its own zone are, also those that are too
// far away for its updates (see docs/architecture/backend/websocket.md).

// PARTY_INTERVAL is the time between two rounds of Party messages in a world, of which each page gets one at most.
const PARTY_INTERVAL = 250 * time.Millisecond

// hasParty reports whether those in the room get Party messages: not in a training or stepped room.
func (r *GameRoom) hasParty() bool {
	return !r.IsTrainingMode() && !r.IsStepped()
}

// runParty sends the Party messages of a world until its rooms are gone.
func (s *Server) runParty(w *world) {
	ticker := time.NewTicker(s.partyInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			for _, zone := range w.zones {
				s.sendParty(zone, nil)
			}
		case <-w.gone:
			return
		}
	}
}

// sendParty sends a Party message to each page of a room for which something in it has changed. With newcomer, a
// connection that has just come into the room, it sends only that one its first. No lock may be held.
func (s *Server) sendParty(room *GameRoom, newcomer *Connection) {
	if !room.hasParty() || !s.hasPages(room.ID) {
		return
	}
	party, isHere := room.party()
	content, err := json.Marshal(party.Players)
	if err != nil {
		log.Printf("sendParty: Error marshalling the players of room %s: %v", room.ID, err)
		return
	}

	var recipients []*Connection
	s.serverLock.Lock()
	for _, conn := range s.connectionsByRoom[room.ID] {
		// One whose player has gone into another zone follows it in a moment, and must not see this one any more
		if conn.isController || !isHere[conn.PlayerID] || newcomer != nil && conn != newcomer {
			continue
		}
		if conn.takeParty(party.Seq, string(content), newcomer != nil) {
			recipients = append(recipients, conn)
		}
	}
	s.serverLock.Unlock()
	if len(recipients) == 0 {
		return
	}

	payload, err := json.Marshal(party)
	if err != nil {
		log.Printf("sendParty: Error marshalling Party of room %s: %v", room.ID, err)
		return
	}
	for _, conn := range recipients {
		go func() {
			// Ignore write errors - connections may have been closed
			_ = s.writeToRoomConnection(room.ID, conn, types.Message{Type: "Party", Payload: payload})
		}()
	}
}

// hasPages reports whether a room has a connection of a player or spectator.
func (s *Server) hasPages(roomID string) bool {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	for _, conn := range s.connectionsByRoom[roomID] {
		if !conn.isController {
			return true
		}
	}
	return false
}

// partyState is what a connection was last sent of the party in its room. The zero value is nothing.
type partyState struct {
	seq     int64
	content string
	// skipsRound is whether the connection got its first message between two rounds. It then sits out the next one,
	// so that it gets no more than one in the time of a round
	skipsRound bool
}

// takeParty reports whether a connection is to be sent the players with a number, and then notes that it was. isFirst
// is whether this is no round. The caller must hold serverLock.
func (c *Connection) takeParty(seq int64, content string, isFirst bool) bool {
	if !isFirst && c.party.skipsRound {
		c.party.skipsRound = false
		return false
	}
	// A round may have been faster than the first message, or this one is older than what was sent
	if seq < c.party.seq || content == c.party.content {
		return false
	}
	c.party = partyState{seq: seq, content: content, skipsRound: isFirst}
	return true
}

// party returns the next Party message for those in the room, and the IDs of who is in it. Who is on its way between
// two zones is left out until it has arrived. No lock may be held.
func (r *GameRoom) party() (party types.Party, isHere map[string]bool) {
	r.simLock.Lock()
	defer r.simLock.Unlock()
	places := make(map[string]*types.PartyPlace)
	for _, id := range r.playingIDs() {
		if place := r.partyPlace(id); place != nil {
			places[id] = place
		}
	}
	// Nobody leaves the room or comes into it while simLock is held, so the places are those of its members
	return r.world.partyIn(r, places)
}

// partyPlace returns where the hero of a player is, or nil if it has none or that has no place. The caller must hold
// simLock.
func (r *GameRoom) partyPlace(playerID string) *types.PartyPlace {
	object, exists := r.ObjectManager.GetObject(playerID)
	if !exists {
		return nil
	}
	shape := object.GetBoundingShape()
	if shape == nil {
		return nil
	}
	center := shape.GetCenter()
	value, _ := object.GetStateValue(constants.StateDead)
	isDead, _ := value.(bool)
	return &types.PartyPlace{ID: playerID, X: int(math.Round(center.X)), Y: int(math.Round(center.Y)), Dead: isDead}
}

// partyIn is party with the places of the heroes in the room. The number is taken in the same hold of the lock as the
// members are read, so of two messages of a world the one that knows more has the higher number.
func (w *world) partyIn(room *GameRoom, places map[string]*types.PartyPlace) (types.Party, map[string]bool) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.partySeq++
	isHere := make(map[string]bool)
	members := make([]*member, 0, len(w.members))
	for id, m := range w.members {
		if m.zone != nil {
			members = append(members, m)
			isHere[id] = m.zone == room
		}
	}
	// In an order that stays the same as long as nothing changes
	slices.SortFunc(members, func(a, b *member) int {
		return cmp.Or(cmp.Compare(a.player.Name, b.player.Name), cmp.Compare(a.player.ID, b.player.ID))
	})
	players := make([]types.PartyMember, 0, len(members))
	for _, m := range members {
		players = append(players, types.PartyMember{
			Name: m.player.Name, Zone: m.zone.Map().GetName(), IsSpectator: m.player.IsSpectator, PartyPlace: places[m.player.ID],
		})
	}
	return types.Party{Seq: w.partySeq, Players: players}, isHere
}
