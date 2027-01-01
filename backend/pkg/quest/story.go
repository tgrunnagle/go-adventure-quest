package quest

import (
	"encoding/json"
	"log"
	"slices"
)

// readFallen reads which bosses have fallen in the other zones of the world, if a zone has saved something else since it
// last did. What a zone saves of them, bossesLeft, is the only record of that. The room has that of its own zone itself.
func (r *rules) readFallen() {
	zones, revision := r.room.SavedZones()
	if revision == r.zonesRevision {
		return
	}
	r.zonesRevision = revision
	r.fallenElsewhere = nil
	for zone, document := range zones {
		if zone == r.room.Map().GetType() {
			continue
		}
		fallen, err := readBossesLeft(document)
		if err != nil {
			// Never: the rules of the zone made it, or CheckWorld has read it
			log.Printf("Room %s: the bosses that have fallen in a zone are not known: %v", r.room.RoomID(), err) //nolint:gosec // G706: the ID is the server's own, and the error quotes what the server saved
			continue
		}
		r.fallenElsewhere = append(r.fallenElsewhere, fallen...)
	}
}

// readBossesLeft reads the bossesLeft of a savedZone, and nothing else of it.
func readBossesLeft(document json.RawMessage) ([]string, error) {
	var zone struct {
		BossesLeft []string `json:"bossesLeft"`
	}
	if err := decodeSaved(document, &zone, readVersions...); err != nil {
		return nil, err
	}
	return zone.BossesLeft, nil
}

// hasFallen reports whether the boss of a kind has died at least once in the life of the world, also if it is back.
func (r *rules) hasFallen(boss string) bool {
	return slices.Contains(r.bossesLeft, boss) || slices.Contains(r.fallenElsewhere, boss)
}
