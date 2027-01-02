package quest

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/types"
)

// recordedMoves is the file of heroes that move by the rules, with which the client's copy of them
// (frontend/public/Prediction.js) is tested.
const recordedMoves = "testdata/recorded_moves.json"

// recordedOneWay is how long the inputs in the file took to the server. The page that sent them had the states as late.
const recordedOneWay = 75 * ms

type recording struct {
	Name string `json:"name"`
	// Walls are polygons, each a list of points [x, y]
	Walls [][][2]float64 `json:"walls"`
	// Inputs are what arrived, with AtMs, when that was. Every time is in milliseconds from the start
	Inputs []recordedInput `json:"inputs"`
	// States are those of the hero that differ from the one before, each with the time of its tick
	States []map[string]any `json:"states"`
}

type recordedInput struct {
	AtMs   float64 `json:"atMs"`
	SeenMs float64 `json:"seenMs"`
	types.Action
}

// recorded is what a player does in a recording: an action that arrives at a time from the start.
type recorded struct {
	at     time.Duration
	action types.Action
}

func pressed(key string) types.Action  { return types.Action{Type: "key", Key: key, IsDown: true} }
func released(key string) types.Action { return types.Action{Type: "key", Key: key} }
func equipOf(id string) types.Action   { return types.Action{Type: "equip", Target: id} }
func skillOf(id string) types.Action   { return types.Action{Type: "skill", Target: id} }
func rollTo(direction float64) types.Action {
	return types.Action{Type: "dodge", Direction: direction}
}

// wallsOf returns the blocks of a room's map as polygons.
func wallsOf(room *testRoom) [][][2]float64 {
	var walls [][][2]float64
	for _, object := range room.gameMap.GetOrderedObjects() {
		points, isBlock := object.GetStateValue(constants.StatePoints)
		if !isBlock {
			continue
		}
		var wall [][2]float64
		for _, point := range points.([]*geo.Point) {
			wall = append(wall, [2]float64{point.X, point.Y})
		}
		walls = append(walls, wall)
	}
	return walls
}

// recordedState returns the state of a hero as far as it says how it moves, with its times in milliseconds from start.
func recordedState(hero *Actor, start time.Time) map[string]any {
	state := make(map[string]any)
	for _, key := range []string{
		constants.StateX, constants.StateY, constants.StateDx, constants.StateDy, constants.StateRadius, constants.StateDead,
		StateSwing, StateAct, StateStamina, StateWeapon, StateAck, StateWait,
		StateSkills, StateUsedSkill, StateMana, StateAttributes, StateTimes, StatePartMs,
	} {
		state[key], _ = hero.GetStateValue(key)
	}
	for _, key := range []string{StateAckMs, StateEndMs} {
		value, _ := hero.GetStateValue(key)
		at := value.(int64)
		if at != 0 {
			at -= start.UnixMilli()
		}
		state[key] = at
	}
	// The ends of the cooldowns count from the start too
	var cooldowns []string
	for i, skill := range levels.skills {
		if end, exists := hero.cooldowns[i]; exists {
			cooldowns = append(cooldowns, fmt.Sprintf("%s:%d", skill.ID, end.Sub(start).Milliseconds()))
		}
	}
	state[StateCooldowns] = strings.Join(cooldowns, ",")
	return state
}

// record lets a hero do what its player says and returns that with its states. breakAt is when a blow falls that
// breaks its guard, or 0.
func record(t *testing.T, name string, breakAt, d time.Duration, script ...recorded) recording {
	t.Helper()
	return recordOf(t, name, func(*testRoom, *Actor) {}, breakAt, d, script...)
}

// skilled gives a hero the last level, the points that make its cooldowns shortest, and the skills of a weapon.
func skilled(weapon *Weapon) func(room *testRoom, hero *Actor) {
	return func(room *testRoom, hero *Actor) {
		hero.xp = levels.most()
		attribute, skills := "str", []string{"bash", "whirl"}
		if weapon == Bow {
			attribute, skills = "dex", []string{"heavy", "volley"}
			room.arm(hero, weapon)
		}
		room.raise(hero, attribute, 57)
		for _, skill := range skills {
			room.learn(hero, skill, 1)
		}
	}
}

// challenging is skilled for the skills of a weapon and Challenge.
func challenging(weapon *Weapon) func(room *testRoom, hero *Actor) {
	return func(room *testRoom, hero *Actor) {
		skilled(weapon)(room, hero)
		room.learn(hero, "challenge", 1)
	}
}

// casting gives a hero a weapon, the spells, and so much mana and stamina.
func casting(weapon *Weapon, mana, stamina float64) func(room *testRoom, hero *Actor) {
	return func(room *testRoom, hero *Actor) {
		hero.xp = levels.most()
		if weapon != Sword {
			room.arm(hero, weapon)
		}
		room.learn(hero, "firebolt", 1)
		hero.setMana(mana)
		room.setStamina(hero, stamina)
	}
}

// armed gives a hero all weapons that are items, each with the ID of its kind as its own, the last level, Bash, and a point
// on Strength. It has the sword in hand.
func armed(room *testRoom, hero *Actor) {
	for _, weapon := range itemWeapons {
		room.lay(weapon.ID, weapon, hero.x, hero.y).giveTo(hero)
	}
	hero.xp = levels.most()
	room.raise(hero, "str", 1)
	room.learn(hero, "bash", 1)
}

// recordOf is record for a hero that prepare makes ready.
func recordOf(t *testing.T, name string, prepare func(room *testRoom, hero *Actor), breakAt, d time.Duration, script ...recorded) recording {
	t.Helper()
	// A wall to the right of the hero, with a gap, and an enemy that does nothing by itself
	rows := with(with(empty(60, 40), 30, 20, '@'), 58, 38, 'E')
	for y := range 32 {
		if y != 16 && y != 17 {
			rows = with(rows, 40, y, 'B')
		}
	}
	room := newTestRoom(t, engine.Options{}, rows...)
	hero, enemy := room.join("ann"), room.enemy(0)
	enemy.kind.SpeedPxPerSec = 0
	prepare(room, hero)
	start := room.clock.Now()
	sinceStart := func(at time.Time) float64 { return float64(at.Sub(start)) / float64(ms) }

	rec := recording{Name: name, Walls: wallsOf(room)}
	var last string
	note := func() {
		state := recordedState(hero, start)
		encoded, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != last {
			last = string(encoded)
			state["atMs"] = sinceStart(room.clock.Now())
			rec.States = append(rec.States, state)
		}
	}
	room.run(tick)
	note()
	hasBroken := breakAt == 0
	// The page numbers only the inputs that move a hero
	var n types.InputNumber
	for i := range script {
		if slices.Contains([]string{"key", "dodge", "guard", "skill"}, script[i].action.Type) {
			n++
			script[i].action.N = n
		}
	}
	for left := script; room.clock.Now().Sub(start) < d; note() {
		next := room.clock.Now().Add(tick)
		for len(left) > 0 && start.Add(left[0].at).Before(next) {
			room.clock.Advance(start.Add(left[0].at).Sub(room.clock.Now()))
			seen := room.clock.Now().Add(-2 * recordedOneWay)
			room.actSeen(hero, left[0].action, float64(seen.UnixNano())/1e6)
			rec.Inputs = append(rec.Inputs, recordedInput{sinceStart(room.clock.Now()), sinceStart(seen), left[0].action})
			left = left[1:]
		}
		if !hasBroken && room.clock.Now().Sub(start) >= breakAt {
			hasBroken = true
			room.setStamina(hero, 1)
			room.look(hero, 0)
			enemy.doing, enemy.doingUntil, enemy.dir = SwingRecovery, room.clock.Now().Add(time.Hour), math.Pi
			room.put(enemy, hero.x+36, hero.y)
			room.fall(enemy, hero)
		}
		room.clock.Advance(next.Sub(room.clock.Now()))
		room.rules.AfterTick(room.objects)
	}
	return rec
}

// AC1.6: the file has what the rules do now. After a change of them, write it anew with UPDATE_RECORDED_MOVES=1, and see
// that the client still predicts it (frontend/tests/prediction.test.mjs).
func TestMoves_Recorded(t *testing.T) {
	t.Parallel()
	file := struct {
		OneWayMs   int64       `json:"oneWayMs"`
		Moves      Moves       `json:"moves"`
		Recordings []recording `json:"recordings"`
	}{recordedOneWay.Milliseconds(), heroMoves, []recording{
		record(t, "a walk with turns", 0, 1200*ms,
			recorded{100 * ms, pressed("D")}, recorded{313 * ms, pressed("S")}, recorded{507 * ms, released("D")},
			recorded{700 * ms, pressed("W")}, recorded{905 * ms, released("W")}, recorded{1000 * ms, released("S")}),
		record(t, "a key changes in a roll", 0, 1600*ms,
			recorded{100 * ms, pressed("A")}, recorded{305 * ms, rollTo(math.Pi)}, recorded{500 * ms, pressed("S")},
			recorded{520 * ms, released("A")}, recorded{1400 * ms, released("S")}),
		record(t, "an attack in the recovery of the one before", 0, 1500*ms,
			recorded{100 * ms, pressed("A")}, recorded{300 * ms, strikeKey}, recorded{645 * ms, strikeKey},
			recorded{1300 * ms, released("A")}),
		record(t, "a press that is forgotten", 0, 1500*ms,
			recorded{100 * ms, pressed("A")}, recorded{300 * ms, strikeKey}, recorded{420 * ms, strikeKey},
			recorded{1300 * ms, released("A")}),
		record(t, "a guard and then a roll", 0, 1900*ms,
			recorded{100 * ms, pressed("A")}, recorded{200 * ms, guardDown}, recorded{503 * ms, rollTo(-math.Pi / 2)},
			recorded{1500 * ms, guardUp}, recorded{1700 * ms, released("A")}),
		record(t, "a roll in a roll, that waits", 0, 2000*ms,
			recorded{103 * ms, rollTo(math.Pi)}, recorded{710 * ms, rollTo(math.Pi / 2)}, recorded{800 * ms, pressed("D")},
			recorded{1800 * ms, released("D")}),
		record(t, "along a wall and into its gap", 0, 2800*ms,
			recorded{100 * ms, pressed("D")}, recorded{700 * ms, pressed("W")}, recorded{1505 * ms, rollTo(-math.Pi / 4)},
			recorded{2600 * ms, released("W")}, recorded{2660 * ms, released("D")}),
		record(t, "a blow breaks the guard", 600*ms, 2400*ms,
			recorded{100 * ms, pressed("A")}, recorded{200 * ms, guardDown}, recorded{803 * ms, rollTo(0)}, recorded{1500 * ms, guardUp},
			recorded{1600 * ms, guardDown}, recorded{1900 * ms, guardUp}, recorded{2200 * ms, released("A")}),
		record(t, "a guard pressed in a stagger", 600*ms, 2600*ms,
			recorded{100 * ms, pressed("A")}, recorded{200 * ms, guardDown}, recorded{800 * ms, guardUp}, recorded{900 * ms, guardDown},
			recorded{2300 * ms, guardUp}, recorded{2400 * ms, released("A")}),
		// Bash starts at 320 ms, and 2860 ms later its cooldown is over
		recordOf(t, "a skill, and a press just before the end of its cooldown", skilled(Sword), 0, 4400*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("bash")}, recorded{1505 * ms, skillOf("bash")},
			recorded{3097 * ms, skillOf("bash")}, recorded{4200 * ms, released("A")}),
		recordOf(t, "a skill, and a press too long before the end of its cooldown", skilled(Sword), 0, 4400*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("bash")}, recorded{3063 * ms, skillOf("bash")},
			recorded{4200 * ms, released("A")}),
		recordOf(t, "another skill in the recovery of one, and then a strike", skilled(Sword), 0, 2600*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("bash")}, recorded{935 * ms, skillOf("whirl")},
			recorded{1525 * ms, strikeKey}, recorded{2400 * ms, released("A")}),
		recordOf(t, "the skills of a bow, and one for another weapon", skilled(Bow), 0, 3000*ms,
			recorded{100 * ms, pressed("S")}, recorded{303 * ms, skillOf("heavy")}, recorded{1131 * ms, skillOf("volley")},
			recorded{2100 * ms, skillOf("bash")}, recorded{2800 * ms, released("S")}),
		recordOf(t, "Challenge with a sword, a press in its cooldown, and a strike", challenging(Sword), 0, 2200*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("challenge")}, recorded{1103 * ms, skillOf("challenge")},
			recorded{1405 * ms, strikeKey}, recorded{2000 * ms, released("A")}),
		recordOf(t, "Challenge with a bow", challenging(Bow), 0, 2200*ms,
			recorded{100 * ms, pressed("S")}, recorded{303 * ms, skillOf("challenge")}, recorded{805 * ms, skillOf("heavy")},
			recorded{2000 * ms, released("S")}),
		// The cooldown is over as the second comes, but there is mana for the first alone
		recordOf(t, "a spell, and one that there is too little mana for", casting(Sword, 15, 50), 0, 3400*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("firebolt")}, recorded{2105 * ms, skillOf("firebolt")},
			recorded{3200 * ms, released("A")}),
		recordOf(t, "a spell without stamina, and one in its recovery, in its cooldown", casting(Bow, 100, 0), 0, 2200*ms,
			recorded{100 * ms, pressed("S")}, recorded{203 * ms, skillOf("firebolt")}, recorded{705 * ms, skillOf("firebolt")},
			recorded{2000 * ms, released("S")}),
		// It has 12 mana at 367 ms, and the press counts until 403 ms
		recordOf(t, "a spell that waits for its mana", casting(Sword, 10.9, 100), 0, 1600*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("firebolt")}, recorded{1400 * ms, released("A")}),
		recordOf(t, "a strike just after a change of weapon, and one after the change back", armed, 0, 3000*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, equipOf("longsword")}, recorded{325 * ms, strikeKey},
			recorded{1703 * ms, equipOf("")}, recorded{1725 * ms, strikeKey}, recorded{2800 * ms, released("A")}),
		// The server changes the weapon at the end of the strike, and then Bash begins with the greatsword
		recordOf(t, "a change of weapon and Bash, both asked for in a strike", armed, 0, 2800*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, strikeKey}, recorded{403 * ms, equipOf("greatsword")},
			recorded{663 * ms, skillOf("bash")}, recorded{2600 * ms, released("A")}),
		recordOf(t, "a point moved in Bash, and then Bash taken back", armed, 0, 2200*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, equipOf("longsword")}, recorded{403 * ms, skillOf("bash")},
			recorded{503 * ms, types.Action{Type: "raise", Target: "str"}}, recorded{603 * ms, types.Action{Type: "unlearn", Target: "bash"}},
			recorded{2000 * ms, released("A")}),
		recordOf(t, "a point moved and Bash taken back between two attacks", armed, 0, 2800*ms,
			recorded{100 * ms, pressed("A")}, recorded{303 * ms, skillOf("bash")}, recorded{1203 * ms, types.Action{Type: "lower", Target: "str"}},
			recorded{1303 * ms, types.Action{Type: "unlearn", Target: "bash"}}, recorded{1403 * ms, equipOf("greatsword")},
			recorded{1603 * ms, strikeKey}, recorded{2700 * ms, released("A")}),
	}}
	i := slices.IndexFunc(file.Recordings, func(rec recording) bool { return rec.Name == "a change of weapon and Bash, both asked for in a strike" })
	if !slices.ContainsFunc(file.Recordings[i].States, func(state map[string]any) bool {
		return state[StateUsedSkill] == "bash" && state[StateWeapon] == "greatsword" && state[StateSwing] == SwingWindup
	}) {
		t.Error("the hero never begins Bash with the greatsword that it asked for in its strike")
	}
	var lines strings.Builder
	encode := func(value any) string {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(encoded)
	}
	// A line for each recording and each state, so that a diff of the file shows which have changed. The keys of a state
	// are sorted, and it splits them before ack: a key that sorts before that one has to take its place here
	lines.WriteString(strings.NewReplacer(`"recordings":[{`, "\"recordings\":[\n{", `},{"name"`, "},\n{\"name\"", `"states":[`, "\"states\":[\n", `},{"ack"`, "},\n{\"ack\"").Replace(encode(file)))
	lines.WriteString("\n")
	if os.Getenv("UPDATE_RECORDED_MOVES") != "" {
		if err := os.WriteFile(recordedMoves, []byte(lines.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(recordedMoves)
	if err != nil {
		t.Fatal(err)
	}
	var had, has struct {
		Moves      Moves
		Recordings []recording
	}
	if err := json.Unmarshal(want, &had); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines.String()), &has); err != nil {
		t.Fatal(err)
	}
	if encode(had.Moves) != encode(has.Moves) {
		t.Errorf("the file has the moves %+v, want %+v", had.Moves, has.Moves)
	}
	if len(had.Recordings) != len(has.Recordings) {
		t.Fatalf("the file has %d recordings, want %d", len(had.Recordings), len(has.Recordings))
	}
	for i, rec := range has.Recordings {
		if len(had.Recordings[i].States) != len(rec.States) {
			t.Errorf("%s: the file has %d states, want %d", rec.Name, len(had.Recordings[i].States), len(rec.States))
			continue
		}
		for j, state := range rec.States {
			for key, value := range state {
				old := had.Recordings[i].States[j][key]
				number, isNumber := value.(float64)
				oldNumber, _ := old.(float64)
				// Another processor may round another way
				if (isNumber && math.Abs(number-oldNumber) > 1e-6) || (!isNumber && old != value) {
					t.Errorf("%s: state %d has %s %v in the file, want %v", rec.Name, j, key, old, value)
				}
			}
		}
	}
}

// A reset lets go of all inputs and tells the page so, which lets go of them too when ack falls to 0.
func TestReset_ForgetsNumbers(t *testing.T) {
	t.Parallel()
	room := newTestRoom(t, engine.Options{}, with(empty(60, 40), 30, 20, '@')...)
	hero := room.join("ann")
	numbers := func() (ack, wait types.InputNumber, ackMs int64) {
		values := make(map[string]any)
		for _, key := range []string{StateAck, StateWait, StateAckMs} {
			values[key], _ = hero.GetStateValue(key)
		}
		return values[StateAck].(types.InputNumber), values[StateWait].(types.InputNumber), values[StateAckMs].(int64)
	}
	for i, action := range []types.Action{pressed("D"), strikeKey, strikeKey} {
		action.N = types.InputNumber(i + 1)
		room.act(hero, action)
		room.run(tick)
		if i == 1 {
			room.run(300 * ms) // The next strike waits for the end of this one
		}
	}
	if ack, wait, ackMs := numbers(); ack != 3 || wait != 3 || ackMs == 0 {
		t.Fatalf("before the reset ack is %d at %d and wait %d, want 3 for both", ack, ackMs, wait)
	}
	room.rules.Reset()
	for _, when := range []string{"at the reset", "a tick later"} {
		if ack, wait, ackMs := numbers(); ack != 0 || wait != 0 || ackMs != 0 {
			t.Errorf("%s ack is %d at %d and wait %d, want 0 for all", when, ack, ackMs, wait)
		}
		room.run(tick)
	}
}
