package game

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
)

// testRoom is a room without a server, on the default map.
type testRoom struct {
	options engine.Options
	clock   *simclock.ManualClock
	gameMap game_maps.Map
	random  *rand.Rand
	objects []game_objects.GameObject
	// deaths are the victim and the killer of each death reported
	deaths [][2]string
}

func newTestRules(t *testing.T, options engine.Options) (*ruleset, *testRoom) {
	t.Helper()
	gameMap, err := Archery{}.Maps().Load(MapDefault)
	if err != nil {
		t.Fatal(err)
	}
	room := &testRoom{options: options, clock: simclock.NewManualClock(), gameMap: gameMap, random: rand.New(rand.NewSource(1))} //nolint:gosec // G404: the test needs repeatable draws
	return Archery{}.NewRuleset(room).(*ruleset), room
}

func (r *testRoom) RoomID() string                           { return "room" }
func (r *testRoom) Options() engine.Options                  { return r.options }
func (r *testRoom) Clock() game_objects.Clock                { return r.clock }
func (r *testRoom) Map() game_maps.Map                       { return r.gameMap }
func (r *testRoom) Intn(n int) int                           { return r.random.Intn(n) }
func (r *testRoom) Objects() []game_objects.GameObject       { return r.objects }
func (r *testRoom) AddObject(object game_objects.GameObject) { r.objects = append(r.objects, object) }
func (r *testRoom) ReportDeath(playerID, killerID string) {
	r.deaths = append(r.deaths, [2]string{playerID, killerID})
}
func (r *testRoom) RemoveObject(id string) {
	var kept []game_objects.GameObject
	for _, object := range r.objects {
		if object.GetID() != id {
			kept = append(kept, object)
		}
	}
	r.objects = kept
}

// join adds a player as the engine does.
func (r *testRoom) join(rules *ruleset, id string) *PlayerGameObject {
	player := rules.NewPlayer(engine.Join{PlayerID: id, Name: id})
	r.AddObject(player)
	return player.(*PlayerGameObject)
}

func TestRuleset_RespawnTime(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		options engine.Options
		want    float64
	}{
		"no training":     {want: 5},
		"training":        {options: engine.Options{Training: true}, want: 5},
		"instant respawn": {options: engine.Options{Training: true, InstantRespawn: true}, want: 0},
	} {
		if rules, _ := newTestRules(t, tt.options); rules.respawnTimeSec() != tt.want {
			t.Errorf("%s: %v s, want %v", name, rules.respawnTimeSec(), tt.want)
		}
	}
}

func TestRuleset_SpawnLocation_OccupantDistance_DecidesFreeLocations(t *testing.T) {
	t.Parallel()
	const draws = 100
	rules, room := newTestRules(t, engine.Options{})
	left, right := *room.gameMap.GetRespawnLocations()[0], *room.gameMap.GetRespawnLocations()[1]

	for _, tt := range []struct {
		name      string
		occupants []game_maps.Coords
		want      []game_maps.Coords
	}{
		{name: "no occupants", want: []game_maps.Coords{left, right}},
		{name: "occupant at 100 px", occupants: []game_maps.Coords{{X: left.X + 60, Y: left.Y + 80}}, want: []game_maps.Coords{right}},
		{name: "occupant past 100 px", occupants: []game_maps.Coords{{X: left.X + 60, Y: left.Y + 81}}, want: []game_maps.Coords{left, right}},
		{name: "both occupied", occupants: []game_maps.Coords{left, right}, want: []game_maps.Coords{left, right}},
	} {
		want := make(map[game_maps.Coords]bool)
		for _, location := range tt.want {
			want[location] = true
		}
		drawn := make(map[game_maps.Coords]bool)
		for range draws {
			x, y := rules.spawnLocation(tt.occupants)
			drawn[game_maps.Coords{X: x, Y: y}] = true
		}
		if !reflect.DeepEqual(drawn, want) {
			t.Errorf("%s: drew %v, want %v", tt.name, drawn, want)
		}
	}
}

func TestRuleset_ParseAction(t *testing.T) {
	t.Parallel()
	rules, _ := newTestRules(t, engine.Options{})
	for _, tt := range []struct {
		action    types.Action
		wantType  game_objects.EventType
		wantData  map[string]interface{}
		wantError string
	}{
		{action: types.Action{Type: "key", Key: "d", IsDown: true}, wantType: EventPlayerKeyInput,
			wantData: map[string]interface{}{"playerId": "p", "key": "D", "isDown": true}},
		{action: types.Action{Type: "click", X: 3, Y: 4, IsDown: true, Button: 2}, wantType: EventPlayerClickInput,
			wantData: map[string]interface{}{"playerId": "p", "x": 3.0, "y": 4.0, "isDown": true, "button": 2}},
		{action: types.Action{Type: "direction", Direction: 1.5}, wantType: EventPlayerDirection,
			wantData: map[string]interface{}{"playerId": "p", "direction": 1.5}},
		{action: types.Action{Type: "key", Key: "Q"}, wantError: "Invalid key value"},
		{action: types.Action{Type: "teleport"}, wantError: "Invalid action type: teleport"},
	} {
		event, err := rules.ParseAction("p", tt.action)
		if tt.wantError != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Errorf("%+v: error %v, want %q", tt.action, err, tt.wantError)
			}
			continue
		}
		if err != nil {
			t.Errorf("%+v: %v", tt.action, err)
			continue
		}
		if event.EventType != tt.wantType || event.RoomID != "room" || !reflect.DeepEqual(event.Data, tt.wantData) {
			t.Errorf("%+v: event %s of room %q with %v, want %s with %v", tt.action, event.EventType, event.RoomID, event.Data, tt.wantType, tt.wantData)
		}
	}
}

func TestRuleset_Deaths_CountedAndReported(t *testing.T) {
	t.Parallel()
	rules, room := newTestRules(t, engine.Options{Training: true, MaxKills: 3})
	room.join(rules, "a")
	room.join(rules, "b")
	kills := func(id string) (int, int) {
		stats := rules.Stats()[id]
		return int(stats["kills"]), int(stats["deaths"])
	}
	die := func(victim, killer string) {
		rules.AfterEvent(game_objects.NewGameEvent("room", EventPlayerDied, map[string]interface{}{"objectID": victim, "killerID": killer}, 1, nil))
	}

	die("b", "a")
	die("a", "a") // Its own arrow: a death, and nobody's kill
	rules.AfterEvent(game_objects.NewGameEvent("room", EventArrowCaught, map[string]interface{}{"objectID": "a"}, 1, nil))
	if rules.EpisodeOver() {
		t.Error("the episode is over after 2 of 3 deaths")
	}
	die("b", "gone")
	if !rules.EpisodeOver() {
		t.Error("the episode is not over after 3 deaths")
	}
	if got := rules.RoomState(); got != (RoomState{TotalKills: 3}) {
		t.Errorf("room state %+v, want 3 kills", got)
	}
	for id, want := range map[string][2]int{"a": {1, 1}, "b": {0, 2}} {
		if k, d := kills(id); k != want[0] || d != want[1] {
			t.Errorf("%s has %d kills and %d deaths, want %v", id, k, d, want)
		}
	}
	if want := [][2]string{{"b", "a"}, {"a", ""}, {"b", "gone"}}; !reflect.DeepEqual(room.deaths, want) {
		t.Errorf("reported deaths %v, want %v", room.deaths, want)
	}

	// One that left keeps its statistics, one that spectates does not
	rules.PlayerLeft("a", false)
	rules.PlayerLeft("b", true)
	if stats := rules.Stats(); len(stats) != 1 || stats["a"]["kills"] != 1 {
		t.Errorf("stats %v, want those of a only", stats)
	}

	rules.Reset()
	if k, d := kills("a"); k != 0 || d != 0 || rules.RoomState() != (RoomState{}) || rules.EpisodeOver() {
		t.Errorf("after a reset: %d kills and %d deaths of a, room state %+v, want none", k, d, rules.RoomState())
	}
}

func TestRuleset_Reset_KeepsPlayersInOrder(t *testing.T) {
	t.Parallel()
	rules, room := newTestRules(t, engine.Options{})
	first := room.join(rules, "p1")
	room.AddObject(NewArrowGameObject("arrow", first, 100, 100, 1, room.gameMap.WrapPosition, room.clock))
	second := room.join(rules, "p2")

	rules.Reset()

	if !reflect.DeepEqual(room.objects, []game_objects.GameObject{first, second}) {
		t.Errorf("objects %v after the reset, want the two players in the order they joined", room.objects)
	}
	x1, _, _ := first.Location()
	if x2, _, _ := second.Location(); x1 == x2 {
		t.Errorf("both players reset to x = %v", x1)
	}
}
