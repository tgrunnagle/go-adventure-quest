package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store/storetest"
)

const yardFire = "checkpoint-14-2"

// AC1.4 of #124: the fires that a hero has touched are there in another zone, after an exit and after a restart. A world of
// each version from before fires were kept opens, and its hero has its checkpoint as the only one, and all else as it was.
// no e2e because the browser tests share one server, and no page can make an older world.
func TestWorld_KeepsFires(t *testing.T) {
	t.Parallel()
	t.Run("exit, zone and restart", func(t *testing.T) {
		t.Parallel()
		database := storetest.NewDatabase(t)
		first := startWorldServer(t, zonesGame(), database)
		created, yard := first.create(zonesRequest)
		field := zone(t, yard, "field")
		ann := first.connect(yard, created.PlayerID, created.PlayerToken)
		ann.walk(yard, created.PlayerID, 290, 70)
		roomState(t, yard, created.PlayerID, quest.StateFires, yardFire)
		ann.walk(yard, created.PlayerID, 290, 110)
		ann.goThrough("D", created.PlayerID, field)
		roomState(t, field, created.PlayerID, quest.StateFires, yardFire)
		ann.walk(field, created.PlayerID, 410, 110)
		const both = yardFire + "," + fieldFire
		roomState(t, field, created.PlayerID, quest.StateFires, both)
		ann.goThrough("A", created.PlayerID, yard)
		roomState(t, yard, created.PlayerID, quest.StateFires, both)

		ann.exit()
		back := joinRoom(t, first.server, created, "ann", false)
		roomState(t, field, back.PlayerID, quest.StateFires, both)
		first.sleep(field)

		second := startWorldServer(t, zonesGame(), database)
		again, woken := second.wakes(created, "ann")
		roomState(t, woken, again.PlayerID, quest.StateFires, both)
		roomState(t, woken, again.PlayerID, quest.StateCheckpoint, fieldFire)
	})

	for version := 1; version <= 12; version++ {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			t.Parallel()
			wt, back, woken := wakesOlder(t, version)
			roomState(t, woken, back.PlayerID, quest.StateCheckpoint, "checkpoint-14-5")
			roomState(t, woken, back.PlayerID, quest.StateFires, "checkpoint-14-5")
			if version < 10 {
				return
			}
			roomState(t, woken, back.PlayerID, quest.StateXP, 160)
			roomState(t, woken, back.PlayerID, quest.StateAttributes, "str:2")
			roomState(t, woken, back.PlayerID, quest.StateSkills, "edge:1")
			wt.sleep(woken)
		})
	}

	t.Run("version 10 with slots", func(t *testing.T) {
		t.Parallel()
		_, back, woken := wakesSaved(t, `"version":2,"zones":{"yard":{"version":10,"items":[]}},"heroes":{"username:ANN":{"version":10,"zone":"yard","checkpoint":"checkpoint-14-5",
			"xp":805,"attributes":{"str":10},"skills":{"bash":1,"whirl":1},"slots":["","whirl","","bash"],"items":[{"id":"item-4-4","kind":"longsword"}],"equipped":"item-4-4"}}`)
		for key, want := range map[string]any{
			quest.StateFires: "checkpoint-14-5", quest.StateCheckpoint: "checkpoint-14-5", quest.StateXP: 805, quest.StateAttributes: "str:10",
			quest.StateSkills: "bash:1,whirl:1", quest.StateBar: ",whirl,,bash", quest.StateEquipped: worldSword,
		} {
			roomState(t, woken, back.PlayerID, key, want)
		}
	})

	t.Run("a fire that no map has any more", func(t *testing.T) {
		t.Parallel()
		_, back, woken := wakesSaved(t, `"version":2,"zones":{"yard":{"version":13,"items":[]}},"heroes":{"username:ANN":{"version":13,"zone":"yard","checkpoint":"checkpoint-14-5",
			"fires":[{"zone":"yard","id":"checkpoint-1-1"},{"zone":"gone","id":"checkpoint-2-2"},{"zone":"yard","id":"checkpoint-14-5"}]}}`)
		roomState(t, woken, back.PlayerID, quest.StateFires, "checkpoint-14-5")
	})
}

// GET /api/maps lists the fires of each map, with the IDs that they have in the rooms and their names.
func TestHandleGetMaps_Fires(t *testing.T) {
	t.Parallel()
	server := NewServer(quest.Quest{})
	rr := doJSON(t, server.HandleGetMaps, http.MethodGet, "/api/maps", nil, nil)
	var response GetMapsResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int)
	for _, m := range response.Maps {
		if m.Fires == nil {
			t.Errorf("the map %s has no list of fires", m.Type)
		}
		counts[m.Type] = len(m.Fires)
		created := createFreeRoom(t, server, m.Type)
		room := mustRoom(t, server, created.RoomID)
		for _, fire := range m.Fires {
			if object := roomObject(t, room, fire.ID); object.GetObjectType() != quest.ObjectTypeCheckpoint || fire.Name == "" {
				t.Errorf("the map %s lists %+v, which is a %s", m.Type, fire, object.GetObjectType())
			}
		}
	}
	if want := (map[string]int{"vale": 5, "moor": 3, "crypt": 2, "parish": 2, "arena": 0, "ruins": 0}); fmt.Sprint(counts) != fmt.Sprint(want) {
		t.Errorf("the maps have %v fires, want %v", counts, want)
	}
}
