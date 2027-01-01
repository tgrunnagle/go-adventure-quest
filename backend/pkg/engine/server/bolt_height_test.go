package server

import (
	"fmt"
	"testing"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/quest"
)

// AC2.3: a height that a player sends is limited to 4 to 32, one without it is 18, and a message with one that is no
// number is dropped, so that nothing begins. no e2e because the page sends no such height; the browser test of the
// feature is that of AC1.1 in isometric.spec.js.
func TestQuest_ClickHeight_IsLimited(t *testing.T) {
	t.Parallel()
	const refused = -1.0
	for _, msgType := range []string{"Click", "Action"} {
		for _, tt := range []struct {
			height any // Left out of the message for nil
			want   float64
		}{
			{-5, 4}, {0, 4}, {1000, 32}, {25.5, 25.5}, {nil, 18},
			{"12", refused}, {"high", refused}, {true, refused}, {[]int{12}, refused}, {map[string]int{"px": 12}, refused},
		} {
			t.Run(fmt.Sprintf("%s %v", msgType, tt.height), func(t *testing.T) {
				t.Parallel()
				// Each in a room of its own, as the enemies of the arena come for the hero
				it := newItemTest(t)
				it.pickUpBow()
				it.act(map[string]any{"type": "equip", "target": it.bowID})
				it.wantBow("before the click")
				hero := it.state(it.player.ID)
				x, _ := hero[constants.StateX].(float64)
				y, _ := hero[constants.StateY].(float64)
				payload := map[string]any{"x": x, "y": y + 100, "isDown": true, "button": 0}
				if msgType == "Action" {
					payload["type"] = "click"
				}
				if tt.height != nil {
					payload["height"] = tt.height
				}
				it.numbered(msgType, payload, nil)
				swing := it.state(it.player.ID)[quest.StateSwing]
				if tt.want == refused {
					if swing != "" {
						t.Errorf("the hero is in %q, want nothing to begin", swing)
					}
					return
				}
				if swing != quest.SwingWindup {
					t.Fatalf("the hero is in %q, want its wind-up", swing)
				}
				var bolts []game_objects.GameObject
				tickUntil(t, it.room, it.clock, "an arrow", func() bool {
					bolts = nil
					for _, bolt := range objectsOfType(it.room, quest.ObjectTypeBolt) {
						if it.state(bolt.GetID())[quest.StateFaction] == string(quest.FactionHeroes) {
							bolts = append(bolts, bolt)
						}
					}
					return len(bolts) > 0
				})
				if z := it.state(bolts[0].GetID())[quest.StateZ]; z != tt.want {
					t.Errorf("the arrow flies at %v, want %v", z, tt.want)
				}
			})
		}
	}
}
