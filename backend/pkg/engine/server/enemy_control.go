package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/util"

	"github.com/google/uuid"
)

// The Bot Service can control the enemies of a room: the actors that no player plays. The server
// asks it to, for each room with trainedEnemies that a person is connected to, and gives it a control
// token. The service connects as the room's controller with that token, gets every update of the
// whole map, and sends actions. Nobody waits for it: an enemy without inputs follows its script.
//
// A controller is a connection of the room, but no player or spectator, and nothing it does counts as
// activity.

// enemyControlSettings are the times of the enemy control, which tests shorten, and who is asked.
type enemyControlSettings struct {
	// checkInterval is how often the server looks which rooms need a controller
	checkInterval time.Duration
	// requestInterval is the time between two requests for the same room
	requestInterval time.Duration
	// silenceTimeout is how long a controller may send nothing before it counts as gone
	silenceTimeout time.Duration
	// serviceURL returns the URL of the Bot Service
	serviceURL func() string
}

func newEnemyControlSettings() enemyControlSettings {
	return enemyControlSettings{
		checkInterval:   time.Second,
		requestInterval: 10 * time.Second,
		silenceTimeout:  15 * time.Second,
		serviceURL:      getBotServiceURL,
	}
}

// enemyControlLog is what the log last said of who controls the enemies of a room.
type enemyControlLog int

const (
	loggedNothing enemyControlLog = iota
	loggedControlled
	loggedScripted
)

// enemyControl is what the server knows of the controller of one room. It is guarded by serverLock.
type enemyControl struct {
	// token is the control token of the last request, or "" once it has been used
	token string
	// controller is the connection that controls the room's enemies, or nil
	controller *Connection
	// heardAt is when the controller last sent something, or took control
	heardAt time.Time
	// nextRequest is when the server may ask for a controller again
	nextRequest time.Time
	logged      enemyControlLog
}

// logScripted logs that the enemies of a room follow their script, unless the log says so already.
func (c *enemyControl) logScripted(roomID, reason string) {
	if c.logged != loggedScripted {
		c.logged = loggedScripted
		log.Printf("The enemies of room %s follow their script: %s", roomID, reason)
	}
}

func (c *enemyControl) logControlled(roomID string) {
	if c.logged != loggedControlled {
		c.logged = loggedControlled
		log.Printf("The Bot Service controls the enemies of room %s", roomID)
	}
}

// runEnemyControl looks regularly which rooms need a controller.
func (s *Server) runEnemyControl() {
	for {
		time.Sleep(s.enemyControl.checkInterval)
		s.checkEnemyControl()
	}
}

// checkEnemyControl drops the controllers that have gone silent, and asks the Bot Service for one for
// each room that needs it.
func (s *Server) checkEnemyControl() {
	for _, roomID := range s.roomManager.GetGameRoomIDs() {
		s.dropSilentController(roomID, time.Now())
		if token, needed := s.nextControlRequest(roomID, time.Now()); needed {
			go func() {
				if err := s.requestControl(roomID, token); err != nil {
					s.noteFailedControlRequest(roomID, err)
				}
			}()
		}
	}
}

// dropSilentController closes the connection of a room's controller that has sent nothing for longer than
// silenceTimeout.
func (s *Server) dropSilentController(roomID string, now time.Time) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	control := s.enemyControls[roomID]
	if control != nil && control.controller != nil && now.Sub(control.heardAt) > s.enemyControl.silenceTimeout {
		s.loseControllerLocked(control.controller, "its controller went silent")
	}
}

// nextControlRequest returns the token of a request for a controller of a room, and whether one is
// due now. The token replaces the one before.
func (s *Server) nextControlRequest(roomID string, now time.Time) (string, bool) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()

	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists || !room.trainedEnemies {
		return "", false
	}
	control := s.enemyControls[roomID]
	if (control != nil && control.controller != nil) || !s.hasConnectedPersonLocked(roomID) {
		return "", false
	}
	if control == nil {
		control = &enemyControl{}
		s.enemyControls[roomID] = control
	}
	if now.Before(control.nextRequest) {
		return "", false
	}
	if control.token != "" {
		control.logScripted(roomID, "the Bot Service did not take control")
	}
	control.token = uuid.New().String()
	control.nextRequest = now.Add(s.enemyControl.requestInterval)
	return control.token, true
}

// controlRequest is the body of the Bot Service's POST /enemies/control.
type controlRequest struct {
	RoomID       string `json:"room_id"`
	ControlToken string `json:"control_token"`
}

// requestControl asks the Bot Service to control the enemies of a room. Without an error it will
// connect, but has not yet.
func (s *Server) requestControl(roomID, token string) error {
	// A request that takes as long as the next one is due would only pile up
	ctx, cancel := context.WithTimeout(context.Background(), s.enemyControl.requestInterval)
	defer cancel()
	body := util.Must(json.Marshal(controlRequest{RoomID: roomID, ControlToken: token}))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.enemyControl.serviceURL()+"/enemies/control", bytes.NewReader(body))
	if err != nil {
		return errors.New("the URL of the Bot Service is invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := botServiceClient.Do(req) //nolint:gosec // G704: the host is fixed by BOT_SERVICE_URL
	if err != nil {
		return fmt.Errorf("the Bot Service cannot be reached: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("the Bot Service answered with status %d", resp.StatusCode)
	}
	return nil
}

func (s *Server) noteFailedControlRequest(roomID string, err error) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	// The room may be gone, and a request that timed out may still have led to a controller
	if control := s.enemyControls[roomID]; control != nil && control.controller == nil {
		control.logScripted(roomID, err.Error())
	}
}

// handleControlEnemies makes a connection the controller of a room's enemies, if it has the room's
// control token. The answer comes before any update.
func (s *Server) handleControlEnemies(conn *Connection, req types.ControlEnemiesRequest) {
	// Updates of the room wait for it, and so come after the answer
	conn.WriteMutex.Lock()
	defer conn.WriteMutex.Unlock()

	response := types.ControlEnemiesResponse{}
	room, err := s.takeControl(conn, req)
	if err != nil {
		response.Error = err.Error()
	} else {
		response.Success = true
		response.MapSizeX, response.MapSizeY = room.Map().GetSize()
	}
	if err := conn.writeLocked(types.Message{Type: "ControlEnemiesResponse", Payload: util.Must(json.Marshal(response))}); err != nil {
		log.Printf("handleControlEnemies: Error sending ControlEnemiesResponse to connection %s: %v", conn.ID, err)
	}
	if response.Success {
		s.queueFullUpdate(room.ID)
	}
}

// takeControl makes conn the controller of the room it asks for and uses up the control token, or
// returns why it may not.
func (s *Server) takeControl(conn *Connection, req types.ControlEnemiesRequest) (*GameRoom, error) {
	if conn.RoomID != "" {
		return nil, errors.New("Connection is already in a room") //nolint:staticcheck // ST1005: sent to the client, like the errors of RejoinGame
	}
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	// Under the lock, so that a room that is removed meanwhile is not taken for a wrong token
	room, exists := s.roomManager.GetGameRoom(req.RoomID)
	if !exists {
		// No denied access: a room can end between the request to the Bot Service and its answer
		return nil, errors.New("Room not found") //nolint:staticcheck // ST1005: as above
	}

	control := s.enemyControls[room.ID]
	if req.ControlToken == "" || control == nil || subtle.ConstantTimeCompare([]byte(control.token), []byte(req.ControlToken)) != 1 {
		reason := deniedInvalidToken
		if req.ControlToken == "" {
			reason = deniedMissingToken
		}
		s.reportDenied(conn.client, deniedControl, reason, room)
		return nil, errors.New("Invalid control token") //nolint:staticcheck // ST1005: as above
	}
	control.token = ""
	if control.controller != nil {
		s.loseControllerLocked(control.controller, "another controller takes over")
	}
	control.controller, control.heardAt = conn, time.Now()
	conn.RoomID, conn.PlayerID = room.ID, ""
	conn.isController = true
	// Nothing that it does keeps the room alive, as with a bot player
	conn.isBot = true
	if s.connectionsByRoom[room.ID] == nil {
		s.connectionsByRoom[room.ID] = make(map[string]*Connection)
	}
	s.connectionsByRoom[room.ID][conn.ID] = conn
	control.logControlled(room.ID)
	return room, nil
}

// handleActorActions applies the actions that the controller of a room sends for its enemies. From
// any other connection it does nothing. It drops what it cannot apply: an ID that is no enemy, the
// actions of an enemy that gets too many or malformed ones, and an action that the game does not know.
func (s *Server) handleActorActions(conn *Connection, req types.ActorActionsRequest) {
	if !s.hearController(conn) {
		return
	}
	room, exists := s.roomManager.GetGameRoom(conn.RoomID)
	if !exists || len(req.Actors) == 0 {
		return
	}
	var events []*game_objects.GameEvent
	for _, actorID := range room.enemyIDs() {
		var actions []types.Action
		if raw, named := req.Actors[actorID]; !named || json.Unmarshal(raw, &actions) != nil || len(actions) > MaxTrainingStepActionsPerActor {
			continue
		}
		for _, action := range actions {
			if event, err := room.rules.ParseAction(actorID, action); err == nil {
				events = append(events, event)
			}
		}
	}
	if len(events) > 0 {
		s.processEvent(room, events...)
	}
}

// hearController notes that a controller sent something, and reports whether the connection is the
// current controller of its room.
func (s *Server) hearController(conn *Connection) bool {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	control := s.enemyControls[conn.RoomID]
	if control == nil || control.controller != conn {
		return false
	}
	control.heardAt = time.Now()
	return true
}

// loseController is loseControllerLocked for a caller that does not hold serverLock.
func (s *Server) loseController(conn *Connection, reason string) {
	s.serverLock.Lock()
	defer s.serverLock.Unlock()
	s.loseControllerLocked(conn, reason)
}

// loseControllerLocked takes a controller out of its room and closes its connection. Its enemies get no
// more inputs, so their script takes over. The caller must hold serverLock.
func (s *Server) loseControllerLocked(conn *Connection, reason string) {
	delete(s.connectionsByRoom[conn.RoomID], conn.ID)
	if len(s.connectionsByRoom[conn.RoomID]) == 0 {
		delete(s.connectionsByRoom, conn.RoomID)
	}
	_ = conn.connection.Close()
	if control := s.enemyControls[conn.RoomID]; control != nil && control.controller == conn {
		control.controller = nil
		control.logScripted(conn.RoomID, reason)
	}
}

// forgetEnemyControlLocked closes the connection of the controller of a room that was removed, and
// drops its control token. The caller must hold serverLock.
func (s *Server) forgetEnemyControlLocked(roomID string) {
	control := s.enemyControls[roomID]
	delete(s.enemyControls, roomID)
	if control != nil && control.controller != nil {
		s.loseControllerLocked(control.controller, "the room is gone")
	}
}

// enemyIDs returns the IDs of the actors that take actions and that no player plays, in the order they are in
// the room.
func (r *GameRoom) enemyIDs() []string {
	return slices.DeleteFunc(r.controllable(), func(id string) bool {
		_, isPlayer := r.GetPlayer(id)
		return isPlayer
	})
}
