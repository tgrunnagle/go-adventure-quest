package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"testing/fstest"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
)

// toyGame is a game with nothing of the quest: a walker, which is the player, and a slime, which
// belongs to the room, on a line. Either walks a step a tick in the direction of its last action, and the
// slime kills the walkers that it touches.
type toyGame struct {
	// sight is how far a walker gets updates of, or 0 for the whole line
	sight float64
	// actions gets every action that the rules parse, if it is set
	actions chan types.Action
}

const (
	toyMap          = game_maps.MapType("field")
	toySlimeID      = "slime"
	toyWalkerStart  = 0
	toySlimeStart   = 10
	toyEventWalk    = game_objects.EventType("toy_walk")
	toyEventTouched = game_objects.EventType("toy_touched")
)

func (toyGame) Name() string { return "toy" }

func (toyGame) BotPlayers() bool { return false }

func (toyGame) Maps() *game_maps.Catalog {
	return game_maps.NewCatalog(fstest.MapFS{
		"field.json": {Data: []byte(`{"map_name": "Field", "theme": "field", "layout_file": "field.txt",
			"origin_index": {"x": 0, "y": 0}, "spawn_indices": [{"x": 1, "y": 1}], "view_size": {"x": 4, "y": 3}}`)},
		"field.txt": {Data: []byte("....\n....\nBBBB\n")},
	})
}

func (g toyGame) NewRuleset(room engine.Room) engine.Ruleset {
	room.AddObject(newToyActor(toySlimeID, "slime", toySlimeStart))
	return &toyRules{room: room, sight: g.sight, actions: g.actions}
}

type toyActor struct {
	*game_objects.BaseGameObject
	start, direction, steps, deaths int
}

func newToyActor(id, objectType string, start int) *toyActor {
	actor := &toyActor{BaseGameObject: game_objects.NewBaseGameObject(id, objectType), start: start}
	actor.reset()
	return actor
}

func (a *toyActor) reset() {
	a.direction, a.steps, a.deaths = 0, 0, 0
	a.SetState("position", a.start)
}

func (a *toyActor) position() int {
	position, _ := a.GetStateValue("position")
	return position.(int)
}

func (a *toyActor) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(float64(a.position()), 0), 0)
}

func (a *toyActor) GetEventTypes() []game_objects.EventType {
	return []game_objects.EventType{game_objects.EventGameTick, toyEventWalk}
}

func (a *toyActor) Handle(event *game_objects.GameEvent, _ []game_objects.GameObject) *game_objects.GameObjectHandleEventResult {
	switch {
	case event.EventType == toyEventWalk && event.Data["actor"] == a.GetID():
		a.direction = event.Data["direction"].(int)
	case event.EventType == game_objects.EventGameTick && a.direction != 0:
		a.steps++
		a.SetState("position", a.position()+a.direction)
		return game_objects.NewGameObjectHandleEventResult(true, nil)
	}
	return game_objects.NewGameObjectHandleEventResult(false, nil)
}

type toyRules struct {
	room    engine.Room
	touches int
	sight   float64
	actions chan types.Action
}

type toyRoomState struct {
	Touches int `json:"touches"`
}

func (r *toyRules) NewPlayer(join engine.Join) game_objects.GameObject {
	return newToyActor(join.PlayerID, "walker", toyWalkerStart)
}

func (r *toyRules) PlayerLeft(string) *engine.Keepsake { return nil }

func (r *toyRules) Controls(object game_objects.GameObject) bool {
	_, isActor := object.(*toyActor)
	return isActor
}

func (r *toyRules) walk(actorID string, direction int) *game_objects.GameEvent {
	return game_objects.NewGameEvent(r.room.RoomID(), toyEventWalk, map[string]interface{}{"actor": actorID, "direction": direction}, 1, nil)
}

func (r *toyRules) ParseAction(actorID string, action types.Action) (*game_objects.GameEvent, error) {
	if r.actions != nil {
		r.actions <- action
	}
	switch action.Type {
	case "left":
		return r.walk(actorID, -1), nil
	case "right":
		return r.walk(actorID, 1), nil
	default:
		return nil, fmt.Errorf("no action %q", action.Type)
	}
}

func (r *toyRules) ReleaseInput(playerID string) *game_objects.GameEvent {
	return r.walk(playerID, 0)
}

func (r *toyRules) Moves() any { return nil }

// AfterTick finds the walkers that stand on the slime. A touch is a death, which throws the walker back to
// its start.
func (r *toyRules) AfterTick([]game_objects.GameObject) engine.TickResult {
	var result engine.TickResult
	var slime *toyActor
	for _, object := range r.room.Objects() {
		if actor := object.(*toyActor); slime == nil {
			slime = actor
		} else if actor.position() == slime.position() {
			actor.SetState("position", actor.start)
			actor.deaths++
			r.room.ReportDeath(actor.GetID(), slime.GetID())
			result.Updated = append(result.Updated, actor)
			result.Events = append(result.Events, game_objects.NewGameEvent(r.room.RoomID(), toyEventTouched, map[string]interface{}{"walker": actor.GetID()}, 1, nil))
		}
	}
	return result
}

func (r *toyRules) AfterEvent(event *game_objects.GameEvent) {
	if event.EventType == toyEventTouched {
		r.touches++
	}
}

func (r *toyRules) Reset() {
	r.touches = 0
	for _, object := range r.room.Objects() {
		object.(*toyActor).reset()
	}
}

func (r *toyRules) IsPublicEvent(eventType game_objects.EventType) bool {
	return eventType == toyEventTouched
}

func (r *toyRules) RoomState() any { return toyRoomState{Touches: r.touches} }

func (r *toyRules) Stats() map[string]engine.Stats {
	stats := make(map[string]engine.Stats)
	for _, object := range r.room.Objects() {
		stats[object.GetID()] = toyStats(object.(*toyActor).steps, object.(*toyActor).deaths)
	}
	return stats
}

func (r *toyRules) ViewArea(playerID string) *geo.Box {
	for _, object := range r.room.Objects() {
		if r.sight > 0 && object.GetID() == playerID {
			area := geo.BoxAround(float64(object.(*toyActor).position()), 0, r.sight)
			return &area
		}
	}
	return nil
}

func (r *toyRules) EpisodeOver() bool {
	maxKills := r.room.Options().MaxKills
	return maxKills > 0 && r.touches >= maxKills
}

func toyStats(steps, deaths int) engine.Stats {
	return engine.Stats{"steps": float64(steps), "deaths": float64(deaths)}
}

// newToyRoom is newClockRoom for the toy.
func newToyRoom(t *testing.T, trainingOptions *TrainingOptions, opts ...RoomOption) (*GameRoom, *simclock.ManualClock) {
	t.Helper()
	return newClockRoom(t, toyGame{}, toyMap, trainingOptions, opts...)
}

// touchSlime puts a walker on the slime of a room of the toy and runs a tick, in which it dies.
func touchSlime(t *testing.T, room *GameRoom, walkerID string) {
	t.Helper()
	slime := roomObject(t, room, toySlimeID).(*toyActor)
	roomObject(t, room, walkerID).SetState("position", slime.position())
	applyEvent(room, roomTick(room))
}

// touches returns how many walkers have touched the slime since the last reset.
func touches(room *GameRoom) int {
	room.simLock.Lock()
	defer room.simLock.Unlock()
	return room.rules.RoomState().(toyRoomState).Touches
}

// toyStep is what a step result says of the toy.
type toyStep struct {
	Positions map[string]float64
	Types     map[string]string
	Steps     map[string]float64
	Touches   int
}

// A game other than the quest runs in a room of the server, from the API that creates it to the
// one that trains bots, and its enemy takes actions as the player does.
func TestToyGame_TwoActors_RunThroughAPIs(t *testing.T) {
	t.Parallel()
	s := NewServer(toyGame{}, WithTrainingStepAPI(true))
	rr := doJSON(t, s.HandleCreateGame, http.MethodPost, "/api/createGame", CreateGameHTTPRequest{
		PlayerName: "walker", RoomName: "toy", MapType: "field", TrainingMode: true, Stepped: true, MaxKills: 1,
	}, nil)
	var created CreateGameHTTPResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil || !created.Success {
		t.Fatalf("create a room of the toy: status %d, body %s", rr.Code, rr.Body.String())
	}
	walkerID := created.PlayerID
	room := mustRoom(t, s, created.RoomID)

	post := func(ticks int, entry TrainingStepRoomRequest) TrainingStepRoomResult {
		t.Helper()
		entry.RoomID, entry.PlayerToken = created.RoomID, created.PlayerToken
		rr := doJSON(t, s.HandleTrainingStep, http.MethodPost, "/api/training/step",
			TrainingStepRequest{TicksPerStep: ticks, Rooms: []TrainingStepRoomRequest{entry}}, nil)
		var response struct{ Rooms []TrainingStepRoomResult }
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || len(response.Rooms) != 1 {
			t.Fatalf("step: status %d, body %s", rr.Code, rr.Body.String())
		}
		return response.Rooms[0]
	}
	step := func(ticks int, entry TrainingStepRoomRequest) toyStep {
		t.Helper()
		result := post(ticks, entry)
		if result.Error != "" {
			t.Fatalf("step refused: %s", result.Error)
		}
		got := toyStep{Positions: map[string]float64{}, Types: map[string]string{}, Steps: map[string]float64{},
			Touches: int(result.RoomState.(map[string]any)["touches"].(float64))}
		for id, state := range result.ObjectStates {
			if position, isActor := state["position"].(float64); isActor {
				got.Positions[id], got.Types[id] = position, state["objectType"].(string)
			}
		}
		for id, stats := range result.PlayerStats {
			got.Steps[id] = stats["steps"]
		}
		return got
	}
	want := func(walker, slime, walkerSteps, slimeSteps float64, touches int) toyStep {
		return toyStep{
			Positions: map[string]float64{walkerID: walker, toySlimeID: slime},
			Types:     map[string]string{walkerID: "walker", toySlimeID: "slime"},
			Steps:     map[string]float64{walkerID: walkerSteps, toySlimeID: slimeSteps},
			Touches:   touches,
		}
	}
	act := func(id, action string) TrainingStepRoomRequest {
		return TrainingStepRoomRequest{Actions: map[string][]types.Action{id: {{Type: action}}}}
	}
	check := func(name string, got, want toyStep) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}

	check("no action", step(2, TrainingStepRoomRequest{}), want(0, 10, 0, 0, 0))
	check("only the slime walks", step(4, act(toySlimeID, "left")), want(0, 6, 0, 4, 0))
	check("the walker walks too", step(2, act(walkerID, "right")), want(2, 4, 2, 6, 0))
	if room.IsTrainingComplete() {
		t.Error("the episode is over before a touch")
	}
	check("they touch at 3", step(1, TrainingStepRoomRequest{}), want(0, 3, 3, 7, 1))
	if !room.IsTrainingComplete() {
		t.Error("the episode is not over after a touch")
	}

	for name, entry := range map[string]TrainingStepRoomRequest{
		"an action that the toy does not have": act(toySlimeID, "key"),
		"an actor that is not there":           act("nobody", "left"),
		"a block":                              act("block-0-2", "left"),
	} {
		if result := post(1, entry); result.ErrorCode != TrainingStepErrorInvalid {
			t.Errorf("%s: error code %q (%s), want %q", name, result.ErrorCode, result.Error, TrainingStepErrorInvalid)
		}
	}

	check("reset", step(1, TrainingStepRoomRequest{Reset: true}), want(0, 10, 0, 0, 0))
}
