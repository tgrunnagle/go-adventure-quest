package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// settingsPathSuffix is the last segment of the path of the settings endpoint under
// /api/rooms/{id}.
const settingsPathSuffix = "/settings"

// maxSettingsBodyBytes is the largest body of a change of settings that is read.
const maxSettingsBodyBytes = 1 << 20

// ChangeSettingsHTTPResponse is the response of a change of settings.
type ChangeSettingsHTTPResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// writeSettingsResponse writes a response of a change of settings.
func writeSettingsResponse(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	writeJSON(w, ChangeSettingsHTTPResponse{Success: status == http.StatusOK, Error: message})
}

// extractSettingsPathParams extracts roomId from /api/rooms/{roomId}/settings.
func extractSettingsPathParams(path string) (roomID string, ok bool) {
	const prefix = "/api/rooms/"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, settingsPathSuffix) {
		return "", false
	}
	roomID = strings.TrimSuffix(strings.TrimPrefix(path, prefix), settingsPathSuffix)
	return roomID, roomID != "" && !strings.Contains(roomID, "/")
}

// changeSettingsHTTPRequest is the body of a change of settings. RoomName tells a name left out,
// which keeps the room's, from an empty one, which is refused.
type changeSettingsHTTPRequest struct {
	RoomName *string `json:"roomName"`
}

// HandleChangeSettings handles PUT /api/rooms/{roomId}/settings: the game master changes the
// room's settings. It checks the request in the order of HandleAddBot: the method, the token
// (401), the room (404, after passing the request on to the pod that holds it), a token of nobody
// in the room (403) and of a player that is not the game master (403), a training room (409), and
// then the body (400). The refusals for the token are denied accesses. A change is in effect at
// once and sends a full update; one that changes nothing sends nothing.
func (s *Server) HandleChangeSettings(w http.ResponseWriter, r *http.Request) {
	roomID, pathOK := extractSettingsPathParams(r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "PUT, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Player-Token")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPut {
		writeSettingsResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if !pathOK {
		writeSettingsResponse(w, http.StatusBadRequest, "Invalid URL format. Expected: /api/rooms/{roomId}"+settingsPathSuffix)
		return
	}

	playerToken := playerTokenFromHeaders(r)
	if playerToken == "" {
		s.reportMissingToken(r, deniedChangeSettings, roomID)
		writeSettingsResponse(w, http.StatusUnauthorized, "Player token is required (provide via X-Player-Token header or Authorization: Bearer header)")
		return
	}
	room, exists := s.roomManager.GetGameRoom(roomID)
	if !exists {
		if s.passOn(w, r, nil, roomKeyID, roomID) {
			return
		}
		writeSettingsResponse(w, http.StatusNotFound, "Room not found")
		return
	}
	player, isGameMaster := room.gameMasterByToken(playerToken)
	if player == nil {
		s.reportDenied(s.limits.clientOf(r), deniedChangeSettings, deniedInvalidToken, room)
		writeSettingsResponse(w, http.StatusForbidden, "Player token is not authorized for this room")
		return
	}
	refuseNotGameMaster := func() {
		s.reportDenied(s.limits.clientOf(r), deniedChangeSettings, deniedNotGameMaster, room)
		writeSettingsResponse(w, http.StatusForbidden, notGameMasterMessage)
	}
	if !isGameMaster {
		refuseNotGameMaster()
		return
	}
	if room.IsTrainingMode() {
		writeSettingsResponse(w, http.StatusConflict, "A training room has no settings")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxSettingsBodyBytes)
	var req changeSettingsHTTPRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeSettingsResponse(w, http.StatusBadRequest, "Invalid request format")
		return
	}
	changed := false
	if req.RoomName != nil {
		if err := validateRoomName(*req.RoomName); err != nil {
			writeSettingsResponse(w, http.StatusBadRequest, err.Error())
			return
		}
		var err error
		// The role may have passed since the check above
		if changed, err = room.rename(player.ID, *req.RoomName); errors.Is(err, errRoomClosed) {
			writeSettingsResponse(w, http.StatusNotFound, "Room not found")
			return
		} else if err != nil {
			refuseNotGameMaster()
			return
		}
	}

	s.serverLock.Lock()
	s.recordActivityLocked(room.ID, player.IsBot)
	s.serverLock.Unlock()
	// What the change did is shown to the whole world at once
	if changed {
		for _, zoneID := range room.world.zoneIDs() {
			s.queueFullUpdate(zoneID)
		}
	}
	writeSettingsResponse(w, http.StatusOK, "")
}
