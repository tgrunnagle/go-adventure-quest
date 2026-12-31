package server

import (
	"encoding/json"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/quest"
)

// partyPage is a connection whose messages are noted as they come. Only the test may write to it.
type partyPage struct {
	*playerClient
	id string

	lock    sync.Mutex
	types   map[string]int
	parties []receivedParty
}

type receivedParty struct {
	at  time.Time
	raw json.RawMessage
}

// note reads a connection from now on until it is closed.
func (c *playerClient) note(id string) *partyPage {
	p := &partyPage{playerClient: c, id: id, types: make(map[string]int)}
	_ = c.ws.SetReadDeadline(time.Time{})
	go func() {
		for {
			var message types.Message
			if err := c.ws.ReadJSON(&message); err != nil {
				return
			}
			p.lock.Lock()
			p.types[message.Type]++
			if message.Type == "Party" {
				p.parties = append(p.parties, receivedParty{time.Now(), message.Payload})
			}
			p.lock.Unlock()
		}
	}()
	return p
}

func (p *partyPage) received() (parties []receivedParty, messages map[string]int) {
	p.lock.Lock()
	defer p.lock.Unlock()
	return slices.Clone(p.parties), maps.Clone(p.types)
}

// nextParty reads a connection up to its next Party message.
func (c *playerClient) nextParty() types.Party {
	c.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		message, ok := c.read(time.Until(deadline))
		if !ok {
			break
		}
		if message.Type == "Party" {
			return decodeParty(c.t, message.Payload)
		}
	}
	c.t.Fatal("no Party came")
	return types.Party{}
}

// partyWhere reads a connection up to a Party message that meets a condition.
func (c *playerClient) partyWhere(what string, condition func(map[string]types.PartyMember) bool) types.Party {
	c.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if party := c.nextParty(); condition(byName(party)) {
			return party
		}
	}
	c.t.Fatalf("no Party says that %s", what)
	return types.Party{}
}

func decodeParty(t *testing.T, raw json.RawMessage) types.Party {
	t.Helper()
	var party types.Party
	if err := json.Unmarshal(raw, &party); err != nil {
		t.Fatalf("Party %s: %v", raw, err)
	}
	return party
}

func byName(party types.Party) map[string]types.PartyMember {
	members := make(map[string]types.PartyMember)
	for _, member := range party.Players {
		members[member.Name] = member
	}
	return members
}

// checkPartyFields checks that a message has nobody but the players of the given names, and of each only what the page may
// know: the place of the heroes in its zone, and of all others no more than the name and the zone. It returns the names.
func checkPartyFields(t *testing.T, raw json.RawMessage, zoneName string, names []string) []string {
	t.Helper()
	var party map[string]json.RawMessage
	var players []map[string]any
	if err := json.Unmarshal(raw, &party); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(party["players"], &players); err != nil || len(party) != 2 || party["seq"] == nil {
		t.Fatalf("the message is %s, want seq and players", raw)
	}
	var got []string
	for _, player := range players {
		name := player["name"].(string)
		got = append(got, name)
		if !slices.Contains(names, name) {
			t.Errorf("in %s, the message has %v, who is no player", zoneName, player)
		}
		want := []string{"isSpectator", "name", "zone"}
		if player["zone"] == zoneName && player["isSpectator"] == false {
			want = []string{"dead", "id", "isSpectator", "name", "x", "y", "zone"}
		}
		if fields := slices.Sorted(maps.Keys(player)); !slices.Equal(fields, want) {
			t.Errorf("in %s, %v has the fields %v, want %v", zoneName, player["name"], fields, want)
		}
	}
	return got
}

// AC1.5: 16 players, two of them in another zone, get at most 4 messages a second each while they walk, and none while
// they stand. No message has a place of a hero in another zone. TestParty_BesideEnemies_NamesOnlyPlayers has the enemies,
// beside which nobody stands for long.
// no e2e because the page does not show what is sent.
func TestParty_OnlyOnChange(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("takes many seconds")
	}
	if raceEnabled {
		// 16 clients also slow down the tests beside it then, some of which wait for a hero to be somewhere in time
		t.Skip("measures how often messages come, which the race detector changes")
	}
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	zoneOf := func(i int) *GameRoom {
		if i < 2 {
			return field
		}
		return yard
	}
	names := []string{"Ann"}
	pages := []*partyPage{}
	for i := range MaxRoomPlayers {
		id, token := created.PlayerID, created.PlayerToken
		if i > 0 {
			name := string(rune('B'+i-1)) + "ob"
			joined := joinRoom(t, st.server, created, name, false)
			id, token = joined.PlayerID, joined.PlayerToken
			names = append(names, name)
		}
		client := st.connect(yard, id, token)
		if zoneOf(i) == field {
			client.walk(yard, id, 200, 110)
			client.goThrough("D", id, field)
			// Away from the passage, or a key that is let go late takes the hero back through it
			client.walk(field, id, 300, 110)
		}
		pages = append(pages, client.note(id))
	}

	const walk = 3 * time.Second
	start := time.Now()
	for i := 0; time.Since(start) < walk; i++ {
		for _, page := range pages {
			page.key([]string{"A", "D"}[i%2], true)
			page.key([]string{"D", "A"}[i%2], false)
		}
		time.Sleep(100 * time.Millisecond)
	}
	end := time.Now()
	for i, page := range pages {
		page.key("A", false)
		page.key("D", false)
		roomState(t, zoneOf(i), page.id, constants.StateDx, 0.0)
	}

	// The last change goes out in the round after it
	time.Sleep(3 * PARTY_INTERVAL)
	stood := make([]int, len(pages))
	for i, page := range pages {
		parties, messages := page.received()
		stood[i] = len(parties)
		walked := 0
		for _, party := range parties {
			if party.at.After(start) && party.at.Before(end) {
				walked++
			}
		}
		// One more, as the time of the walk may begin and end with one
		if most := int(end.Sub(start)/PARTY_INTERVAL) + 1; walked > most || walked < most/2 {
			t.Errorf("page %d got %d messages in %v, want at most %d and not much fewer", i, walked, end.Sub(start), most)
		}
		if messages["GameState"] == 0 {
			t.Errorf("page %d got no GameState", i)
		}
		// All of them came after the page was in its zone
		var named []string
		for _, party := range parties {
			named = checkPartyFields(t, party.raw, zoneOf(i).Map().GetName(), names)
		}
		if !slices.Equal(named, names) {
			t.Errorf("the last message of page %d names %v, want %v", i, named, names)
		}
		// Where everybody stands now
		last := decodeParty(t, parties[len(parties)-1].raw)
		for _, member := range last.Players {
			if member.PartyPlace == nil {
				continue
			}
			x := storedFloat(t, zoneOf(i), member.ID, constants.StateX)
			if off := x - float64(member.X); off < -0.5 || off > 0.5 {
				t.Errorf("page %d has %s at x = %d, and it stands at %v", i, member.Name, member.X, x)
			}
		}
	}
	time.Sleep(6 * PARTY_INTERVAL)
	for i, page := range pages {
		if parties, _ := page.received(); len(parties) != stood[i] {
			t.Errorf("page %d got %d messages while everybody stood", i, len(parties)-stood[i])
		}
	}
}

// AC1.5: no message has anything of an enemy, also in the den, whose archers shoot at the hero.
// no e2e because the page does not show what is sent.
func TestParty_BesideEnemies_NamesOnlyPlayers(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	joinRoom(t, st.server, created, "Ben", false)
	den := zone(t, yard, "den")
	client := st.connect(yard, created.PlayerID, created.PlayerToken)
	client.walk(yard, created.PlayerID, 200, 160)
	client.goThrough("D", created.PlayerID, den)
	ann := client.note(created.PlayerID)

	ann.key("S", true)
	waitUntil(t, "an archer has hit", func() bool {
		return storedState(t, den, ann.id, constants.StateHealth).(int) < quest.Hero.MaxHealth
	})
	time.Sleep(2 * PARTY_INTERVAL)
	parties, _ := ann.received()
	if len(parties) < 2 {
		t.Fatalf("ann got %d messages in the den, want some", len(parties))
	}
	for _, party := range parties {
		if named := checkPartyFields(t, party.raw, den.Map().GetName(), []string{"Ann", "Ben"}); len(named) != 2 {
			t.Errorf("a message names %v, want ann and ben", named)
		}
	}
}

// AC1.6: those in a training room, players and spectators, and an enemy controller get no Party.
// no e2e because training has no browser path.
func TestParty_NotInTraining(t *testing.T) {
	t.Parallel()
	// The server would draw another control token for the den once a player is there
	st := startZones(t, withoutEnemyControl())
	const watched = 5 * PARTY_INTERVAL

	training := zonesRequest
	training.TrainingMode, training.MapType = true, "den"
	created, room := st.create(training)
	joined := decodeJoin(t, st.joinAs(created, "watcher", true))
	pages := map[string]*partyPage{
		"a player in training":    st.connect(room, created.PlayerID, created.PlayerToken).note(created.PlayerID),
		"a spectator of training": st.connect(room, joined.PlayerID, joined.PlayerToken).note(joined.PlayerID),
	}

	created, yard := st.create(zonesRequest)
	den := zone(t, yard, "den")
	// Beside the controller, so that a Party goes out in its room
	player := st.connect(yard, created.PlayerID, created.PlayerToken)
	player.walk(yard, created.PlayerID, 200, 160)
	player.goThrough("D", created.PlayerID, den)
	pages["an enemy controller"] = st.connectController(den, issueControlToken(st.server, den)).note("")
	live := player.note(created.PlayerID)

	pages["a player in training"].key("D", true)
	live.key("S", true)
	time.Sleep(watched)
	for who, page := range pages {
		if _, messages := page.received(); messages["Party"] != 0 || messages["GameState"] == 0 {
			t.Errorf("%s got the messages %v, want a GameState and no Party", who, messages)
		}
	}
	if parties, _ := live.received(); len(parties) < 2 {
		t.Errorf("the player beside the controller got %d Party messages, want some", len(parties))
	}
}

// withoutPartyRounds leaves only the Party messages that are sent out of turn.
func withoutPartyRounds() ServerOption {
	return func(s *Server) { s.partyInterval = time.Hour }
}

// A page gets a Party when it connects and when it comes into another zone, without waiting for a round.
func TestParty_ConnectAndZoneChange_AtOnce(t *testing.T) {
	t.Parallel()
	st := startZones(t, withoutPartyRounds())
	created, yard := st.create(zonesRequest)
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	if got := byName(ann.nextParty())["Ann"]; got.Zone != "The yard" || got.PartyPlace == nil {
		t.Errorf("after the connect ann gets %+v, want her place in the yard", got)
	}
	ann.walk(yard, created.PlayerID, 200, 110)
	ann.goThrough("D", created.PlayerID, zone(t, yard, "field"))
	if got := byName(ann.nextParty())["Ann"]; got.Zone != "The field" || got.PartyPlace == nil {
		t.Errorf("after the passage ann gets %+v, want her place in the field", got)
	}
}

// Between the move of a hero into another zone and that of its connection, that gets no Party of the zone before.
func TestParty_PlayerHasLeftTheZone_GetsNone(t *testing.T) {
	t.Parallel()
	st := startZones(t, withoutPartyRounds())
	created, yard := st.create(zonesRequest)
	st.connect(yard, created.PlayerID, created.PlayerToken).nextParty()
	// sends does a round, and reports whether ann's connection was sent something in it
	sends := func() bool {
		lastSeq := func() int64 {
			st.server.serverLock.Lock()
			defer st.server.serverLock.Unlock()
			for _, conn := range st.server.connectionsByRoom[yard.ID] {
				return conn.party.seq
			}
			t.Fatal("ann has no connection in the yard")
			return 0
		}
		before := lastSeq()
		st.server.sendParty(yard, nil)
		return lastSeq() != before
	}
	sends() // It sits this one out
	joinRoom(t, st.server, created, "Ben", false)
	if !sends() {
		t.Fatal("ann in the yard is not told of ben")
	}

	yard.world.lock.Lock()
	yard.world.members[created.PlayerID].zone = zone(t, yard, "field")
	yard.world.lock.Unlock()
	if sends() {
		t.Error("ann, who is in the field, got a Party of the yard")
	}
}

// What a message says of heroes near and far, dead ones and spectators, and that a page gets one as it comes into a zone.
func TestParty_WhoAndWhere(t *testing.T) {
	t.Parallel()
	st := startZones(t)
	created, yard := st.create(zonesRequest)
	field := zone(t, yard, "field")
	ann := st.connect(yard, created.PlayerID, created.PlayerToken)
	first := ann.nextParty()
	x, y := storedFloat(t, yard, created.PlayerID, constants.StateX), storedFloat(t, yard, created.PlayerID, constants.StateY)
	want := types.PartyMember{Name: "Ann", Zone: "The yard", PartyPlace: &types.PartyPlace{ID: created.PlayerID, X: int(x), Y: int(y)}}
	if len(first.Players) != 1 || *first.Players[0].PartyPlace != *want.PartyPlace || first.Players[0].Zone != want.Zone {
		t.Fatalf("the first message is %+v, want ann alone at %+v", first, *want.PartyPlace)
	}

	// The server lets nobody watch a world for now, and the message is ready for it
	if _, err := AddPlayerToGame(yard, "Sam", yard.Password, true); err != nil {
		t.Fatal(err)
	}
	joined := joinRoom(t, st.server, created, "Ben", false)
	ben := st.connect(yard, joined.PlayerID, joined.PlayerToken)
	party := ann.partyWhere("ben and sam are here", func(members map[string]types.PartyMember) bool { return len(members) == 3 })
	members := byName(party)
	if sam := members["Sam"]; !sam.IsSpectator || sam.PartyPlace != nil || sam.Zone != "The yard" {
		t.Errorf("sam is %+v, want a spectator in the yard without a place", sam)
	}
	if members["Ben"].PartyPlace == nil || members["Ben"].Dead {
		t.Errorf("ben is %+v, want one with a place who lives", members["Ben"])
	}

	yard.simLock.Lock()
	roomObject(t, yard, joined.PlayerID).SetState(constants.StateDead, true)
	content, _ := yard.world.partyIn(yard, map[string]*types.PartyPlace{joined.PlayerID: yard.partyPlace(joined.PlayerID)})
	yardSeq := content.Seq
	yard.simLock.Unlock()
	if !byName(content)["Ben"].Dead {
		t.Error("a dead hero is not dead in the message")
	}

	ben.walk(yard, joined.PlayerID, 200, 110)
	ben.goThrough("D", joined.PlayerID, field)
	// The first one after the message of the new room
	party = ben.nextParty()
	members = byName(party)
	if members["Ben"].PartyPlace == nil || members["Ben"].Zone != "The field" || members["Ann"].PartyPlace != nil || members["Ann"].Zone != "The yard" {
		t.Errorf("in the field ben gets %+v, want a place of his own alone", members)
	}
	if party.Seq <= yardSeq {
		t.Errorf("the number in the field is %d, want more than %d of the yard", party.Seq, yardSeq)
	}
	party = ann.partyWhere("ben is in the field", func(members map[string]types.PartyMember) bool { return members["Ben"].Zone == "The field" })
	if byName(party)["Ben"].PartyPlace != nil {
		t.Error("in the yard ann gets the place of ben, who is in the field")
	}
}

func TestConnectionTakeParty(t *testing.T) {
	t.Parallel()
	type step struct {
		seq     int64
		content string
		isFirst bool
		want    bool
	}
	for name, steps := range map[string][]step{
		"only what changes":                   {{1, "a", false, true}, {2, "a", false, false}, {3, "b", false, true}},
		"one that is overtaken":               {{2, "b", false, true}, {1, "a", false, false}, {3, "b", false, false}},
		"the round after the first":           {{1, "a", true, true}, {2, "b", false, false}, {3, "b", false, true}},
		"a round that comes before the first": {{1, "a", false, true}, {2, "a", true, false}, {3, "b", false, true}},
	} {
		conn := &Connection{}
		for i, step := range steps {
			if got := conn.takeParty(step.seq, step.content, step.isFirst); got != step.want {
				t.Errorf("%s: step %d is taken: %v, want %v", name, i, got, step.want)
			}
		}
	}
}
