// Package quest is the co-op RPG: heroes explore a world, or stand in an arena, and
// fight its enemies together.
package quest

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/types"
)

// Name is the name of the game.
const Name = "quest"

// The maps of the game.
const (
	// MapVale is where a world begins. It is larger than the screen, and has the passage to the Moor
	MapVale game_maps.MapType = "vale"
	// MapMoor is the zone west of the Vale. It has the passage to the Crypt
	MapMoor game_maps.MapType = "moor"
	// MapCrypt is the dungeon below the Moor
	MapCrypt game_maps.MapType = "crypt"
	// MapParish is the drowned village behind the hall of the Crypt
	MapParish game_maps.MapType = "parish"
	// MapArena is one screen with a skeleton, an archer and a brute, all of which see the start
	MapArena game_maps.MapType = "arena"
	// MapRuins is one screen with a skeleton, two marauders and a hunter between long walls. None sees the start
	MapRuins game_maps.MapType = "ruins"
)

// The cells that a layout can have besides blocks, the homes of enemies, whose cells kinds.json
// has, and weapons, whose cells items.json has.
const (
	// cellCheckpoint is where heroes that touched it come back to life
	cellCheckpoint = 'C'
)

//go:embed maps
var mapFiles embed.FS

var maps = newMaps()

func newMaps() *game_maps.Catalog {
	files, err := fs.Sub(mapFiles, "maps")
	if err != nil {
		panic(err) // Only for a path that is not valid, and it is a constant
	}
	return game_maps.NewCatalog(files)
}

// Quest is the game.
type Quest struct{}

// Name returns the name of the game.
func (Quest) Name() string { return Name }

// BotPlayers reports that the Bot Service has no bot that plays a hero. It does control enemies.
func (Quest) BotPlayers() bool { return false }

// Maps returns the maps of the game.
func (Quest) Maps() *game_maps.Catalog { return maps }

// NewRuleset returns the rules of a new room, and puts the map's checkpoints, enemies, items and NPCs in it.
func (Quest) NewRuleset(room engine.Room) engine.Ruleset {
	return newRules(room)
}

// The keys of an action. The rest of what a client can send means nothing in this game.
var moveKeys = []string{"W", "A", "S", "D"}

const attackKey = "SPACE"

// errNoSuchAction is the error of an action that the game does not have. Its text goes to clients.
var errNoSuchAction = errors.New("Invalid action. Must be a key (W, A, S, D or SPACE), a left click, a direction, a dodge, a guard, a pickup, an equip, a drop, a raise, a lower, a resetAttributes, a learn, an unlearn, a resetSkills, a skill, an assign, a talk, a choose or a travel") //nolint:staticcheck // ST1005: the error messages of the API start with a capital

// ParseAction returns the input event of an action: W, A, S and D move, a direction turns the hero,
// SPACE attacks where it looks and a left click attacks where it points. pickup, equip and drop are for
// items. dodge rolls in a direction, guard holds the guard up, raise, lower and resetAttributes move attribute
// points, and learn, unlearn and resetSkills skill points, which only a hero can. skill uses an active skill, and
// assign puts one in a slot, which also only a hero can. talk begins a conversation with an NPC or, without a target, ends
// it, and choose picks a choice in it, again only for a hero. travel takes a hero to a fire that it has
// touched. The seen time of an action means nothing in a training room, which every stepped room is.
func (r *rules) ParseAction(actorID string, action types.Action) (*game_objects.GameEvent, error) {
	data := map[string]interface{}{dataPlayerID: actorID}
	if action.SeenMs != nil && !r.isTraining {
		data[dataSeenMs] = *action.SeenMs
	}
	if action.N > 0 {
		data[dataNumber] = action.N
	}
	switch action.Type {
	case "key":
		key := strings.ToUpper(action.Key)
		if key == attackKey {
			data[dataIsDown] = action.IsDown
			return r.event(EventAttackInput, data), nil
		}
		if !slices.Contains(moveKeys, key) {
			return nil, errNoSuchAction
		}
		data[dataKey] = key
		data[dataIsDown] = action.IsDown
		return r.event(EventMoveInput, data), nil

	case "click":
		if action.Button != 0 {
			return nil, errNoSuchAction
		}
		if !isPlace(action.X) || !isPlace(action.Y) {
			return nil, fmt.Errorf("Invalid position of a click: %v, %v", action.X, action.Y) //nolint:staticcheck // ST1005: as above
		}
		data["x"], data["y"] = action.X, action.Y
		data[dataHeight] = shotHeight(action.Height)
		data[dataIsDown] = action.IsDown
		return r.event(EventAttackInput, data), nil

	case "direction":
		data[dataDirection] = math.Remainder(action.Direction, 2*math.Pi)
		return r.event(EventTurnInput, data), nil

	case actionDodge:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy cannot dodge") //nolint:staticcheck // ST1005: as above
		}
		data[dataDirection] = math.Remainder(action.Direction, 2*math.Pi)
		return r.event(EventDodgeInput, data), nil

	case actionGuard:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy cannot guard") //nolint:staticcheck // ST1005: as above
		}
		data[dataIsDown], data[dataIsRepeat] = action.IsDown, action.IsRepeat
		return r.event(EventGuardInput, data), nil

	case actionPickup, actionEquip, actionDrop:
		data[dataAction], data[dataTarget] = action.Type, action.Target
		return r.event(EventItemInput, data), nil

	case actionRaise, actionLower, actionResetAttributes:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy has no attributes") //nolint:staticcheck // ST1005: as above
		}
		if action.Type != actionResetAttributes && levels.attribute(action.Target) < 0 {
			return nil, errors.New("Invalid action. There is no such attribute") //nolint:staticcheck // ST1005: as above
		}
		data[dataAction], data[dataTarget] = action.Type, action.Target
		return r.event(EventAttributeInput, data), nil

	case actionLearn, actionUnlearn, actionResetSkills:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy has no skills") //nolint:staticcheck // ST1005: as above
		}
		if action.Type != actionResetSkills && levels.skill(action.Target) < 0 {
			return nil, errors.New("Invalid action. There is no such skill") //nolint:staticcheck // ST1005: as above
		}
		data[dataAction], data[dataTarget] = action.Type, action.Target
		return r.event(EventSkillInput, data), nil

	case actionSkill:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy has no skills") //nolint:staticcheck // ST1005: as above
		}
		if i := levels.skill(action.Target); i < 0 || levels.skills[i].Active == nil {
			return nil, errors.New("Invalid action. There is no such active skill") //nolint:staticcheck // ST1005: as above
		}
		data[dataTarget] = action.Target
		data[dataHeight] = shotHeight(action.Height)
		return r.event(EventUseSkillInput, data), nil

	case actionAssign:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy has no slots") //nolint:staticcheck // ST1005: as above
		}
		if action.Slot < 1 || action.Slot > slotCount {
			return nil, errors.New("Invalid action. There is no such slot") //nolint:staticcheck // ST1005: as above
		}
		if action.Target != "" && !levels.isActive(action.Target) {
			return nil, errors.New("Invalid action. There is no such active skill") //nolint:staticcheck // ST1005: as above
		}
		data[dataTarget], data[dataSlot] = action.Target, action.Slot
		return r.event(EventAssignInput, data), nil

	case actionTalk, actionChoose:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy cannot talk") //nolint:staticcheck // ST1005: as above
		}
		data[dataAction], data[dataTarget] = action.Type, action.Target
		return r.event(EventTalkInput, data), nil

	case actionTravel:
		if r.enemyIDs[actorID] {
			return nil, errors.New("Invalid action. An enemy cannot travel") //nolint:staticcheck // ST1005: as above
		}
		data[dataTarget] = action.Target
		return r.event(EventTravelInput, data), nil

	default:
		return nil, errNoSuchAction
	}
}

// isPlace reports whether v can be a coordinate: with larger ones the arithmetic of directions
// overflows.
func isPlace(v float64) bool {
	return math.Abs(v) < 1e9
}

// ReleaseInput returns the event that releases every key a player holds, and its guard.
func (r *rules) ReleaseInput(playerID string) *game_objects.GameEvent {
	return r.event(EventInputReleased, map[string]interface{}{dataPlayerID: playerID})
}

// Moves returns the heroMoves.
func (r *rules) Moves() any { return heroMoves }

func (r *rules) event(eventType game_objects.EventType, data map[string]interface{}) *game_objects.GameEvent {
	return game_objects.NewGameEvent(r.room.RoomID(), eventType, data, 1, nil)
}
