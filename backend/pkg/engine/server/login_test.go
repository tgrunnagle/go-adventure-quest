package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"go-ws-server/pkg/engine/simclock"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/login"
	"go-ws-server/pkg/login/logintest"
	"go-ws-server/pkg/quest"

	"github.com/gorilla/websocket"
)

// loginTest is a server that requires login, with a provider that stands in for Keycloak.
type loginTest struct {
	*siemTest
	provider *logintest.Provider
	// clock is what the login takes the time from
	clock *simclock.ManualClock
}

func newLoginTest(t *testing.T, opts ...ServerOption) *loginTest {
	t.Helper()
	provider := logintest.NewProvider(t)
	clock := simclock.NewManualClock()
	provider.SetClock(clock.Now)
	return &loginTest{siemTest: newLoginServer(t, provider, clock, opts...), provider: provider, clock: clock}
}

// newLoginServer starts a server that takes the access tokens of a provider and has none of its keys.
func newLoginServer(t *testing.T, provider *logintest.Provider, clock *simclock.ManualClock, opts ...ServerOption) *siemTest {
	t.Helper()
	return newSIEMTest(t, append([]ServerOption{WithTrainingStepAPI(false), withProvider(t, provider, clock)}, opts...)...)
}

func withProvider(t *testing.T, provider *logintest.Provider, clock *simclock.ManualClock) ServerOption {
	t.Helper()
	checker, err := login.New(provider.Issuer(), logintest.Audience, "", login.WithClock(clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	return WithLogin(checker)
}

// as returns the headers of a request of an account, and of a player unless playerToken is empty.
func as(accessToken, playerToken string) map[string]string {
	header := map[string]string{"Authorization": "Bearer " + accessToken}
	if playerToken != "" {
		header["X-Player-Token"] = playerToken
	}
	return header
}

// accountPlayer is a player with the access token of its account.
type accountPlayer struct {
	ConnectedPlayer
	access string
}

func playerFrom(t *testing.T, answer peerResponse, access string) *accountPlayer {
	t.Helper()
	if answer.status != http.StatusOK {
		t.Fatalf("got %d %v, want a player", answer.status, answer.body)
	}
	return &accountPlayer{ConnectedPlayer{ID: answer.body["playerId"].(string), Token: answer.body["playerToken"].(string)}, access}
}

func createAs(access, playerName string) peerRequest {
	return peerRequest{http.MethodPost, "/api/createGame", fmt.Sprintf(`{"playerName": %q, "roomName": "room", "mapType": "vale"}`, playerName), as(access, "")}
}

func joinAs(room *GameRoom, access, extra string) peerRequest {
	return peerRequest{http.MethodPost, "/api/joinGame", fmt.Sprintf(`{"roomCode": %q, "roomPassword": %q%s}`, room.RoomCode, room.Password, extra), as(access, "")}
}

// annAndBen creates a room of the account "ann" and lets the account "ben" join it.
func (lt *loginTest) annAndBen() (room *GameRoom, ann, ben *accountPlayer) {
	lt.t.Helper()
	access := lt.provider.Token("ann-id", "ann", nil)
	created := createAs(access, "").do(lt.t, lt.http.URL)
	ann = playerFrom(lt.t, created, access)
	room = mustRoom(lt.t, lt.server, created.body["roomId"].(string))
	lt.t.Cleanup(func() { lt.server.roomManager.RemoveGameRoom(room.ID) })
	access = lt.provider.Token("ben-id", "ben", nil)
	ben = playerFrom(lt.t, joinAs(room, access, "").do(lt.t, lt.http.URL), access)
	return room, ann, ben
}

// rejoinAs sends a RejoinGame for a player with an access token, and returns the answer.
func (c *playerClient) rejoinAs(room *GameRoom, player *accountPlayer, access string) types.RejoinGameResponse {
	c.t.Helper()
	c.send("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: player.ID, PlayerToken: player.Token, AccessToken: access})
	return c.rejoinResponse()
}

// connectAs opens a connection for a player.
func (lt *loginTest) connectAs(room *GameRoom, player *accountPlayer) *playerClient {
	lt.t.Helper()
	c := dial(lt.t, lt.http.URL+"/ws")
	if answer := c.rejoinAs(room, player, player.access); !answer.Success {
		lt.t.Fatalf("RejoinGame: %+v", answer)
	}
	return c
}

// checkLoginRefused checks that an answer is a refusal for its login that a page of another origin can read.
func checkLoginRefused(t *testing.T, answer peerResponse, status int, reason string) {
	t.Helper()
	challenge := ""
	if status == http.StatusUnauthorized {
		challenge = "Bearer"
	}
	if answer.status != status || answer.body["success"] != false || answer.body["error"] == "" || answer.body["reason"] != reason ||
		answer.header.Get("WWW-Authenticate") != challenge || !reflect.DeepEqual(answer.header.Values("Access-Control-Allow-Origin"), []string{"*"}) {
		t.Errorf("got %d %v %v, want %d with the reason %s", answer.status, answer.body, answer.header, status, reason)
	}
}

// expiredToken returns an access token that ran out just now.
func expiredToken(provider *logintest.Provider) string {
	now := provider.Claims("ann-id", "ann", nil)["iat"].(int64)
	return provider.Token("ann-id", "ann", map[string]any{"exp": now - 1})
}

// badTokens returns the access tokens that a server refuses, by what is wrong with them.
func badTokens(t *testing.T, provider *logintest.Provider) map[string]string {
	t.Helper()
	forged := provider.NewKey()
	forged.KeyID = provider.ServedKey().KeyID
	return map[string]string{
		"missing":        "",
		"expired":        expiredToken(provider),
		"ID token":       provider.Token("ann-id", "ann", map[string]any{"aud": "quest-page", "azp": "quest-page", "typ": "ID"}),
		"other issuer":   provider.Token("ann-id", "ann", map[string]any{"iss": "https://other.invalid"}),
		"other audience": provider.Token("ann-id", "ann", map[string]any{"aud": "other"}),
		"other key":      provider.Sign(provider.NewKey(), provider.Claims("ann-id", "ann", nil)),
		"forged key":     provider.Sign(forged, provider.Claims("ann-id", "ann", nil)),
		"none":           logintest.Unsigned(t, provider.Claims("ann-id", "ann", nil)),
	}
}

// AC1.1: no e2e because the page sends no bad token.
func TestLogin_EveryPath(t *testing.T) {
	t.Parallel()
	lt := newLoginTest(t)
	open := newSIEMTest(t, WithTrainingStepAPI(false))
	good := lt.provider.Token("ann-id", "ann", nil)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/maps"},
		{http.MethodPost, "/api/createGame"},
		{http.MethodPost, "/api/joinGame"},
		{http.MethodGet, "/api/training/sessions"},
		{http.MethodPost, "/api/training/step"},
		{http.MethodGet, "/api/rooms/none/state"},
		{http.MethodGet, "/api/rooms/none/stats"},
		{http.MethodPost, "/api/rooms/none/reset"},
		{http.MethodPost, "/api/rooms/none/players/nobody/action"},
		{http.MethodGet, "/api/rooms/none/bots"},
		{http.MethodPost, "/api/rooms/none/bots"},
		{http.MethodDelete, "/api/rooms/none/bots/bot"},
		{http.MethodPut, "/api/rooms/none/settings"},
		{http.MethodGet, "/api/botModels"},
		{http.MethodGet, "/api/unknown"},
		{http.MethodGet, "/api/"},
	}
	bad := badTokens(t, lt.provider)
	for _, request := range requests {
		t.Run(request.method+" "+request.path, func(t *testing.T) {
			t.Parallel()
			for name, token := range bad {
				header := as(token, "player-token")
				if token == "" {
					delete(header, "Authorization")
				}
				t.Run(name, func(t *testing.T) {
					checkLoginRefused(t, peerRequest{request.method, request.path, "{}", header}.do(t, lt.http.URL), http.StatusUnauthorized, "login_required")
				})
			}

			gotStatus, gotBody := rawAnswer(t, request.method, lt.http.URL+request.path, as(good, "player-token"))
			wantStatus, wantBody := rawAnswer(t, request.method, open.http.URL+request.path, map[string]string{"X-Player-Token": "player-token"})
			if gotStatus != wantStatus || gotBody != wantBody {
				t.Errorf("with a valid token: %d %s, want the usual answer: %d %s", gotStatus, gotBody, wantStatus, wantBody)
			}

			// A browser asks first whether it may send the headers, without them
			preflight, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, lt.http.URL+request.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := testClient.Do(preflight)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			allowed := resp.Header.Get("Access-Control-Allow-Headers")
			if resp.StatusCode != http.StatusOK || !strings.Contains(allowed, "Authorization") || !strings.Contains(allowed, "X-Player-Token") ||
				!strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), request.method) || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
				t.Errorf("the preflight got %d %v, want it to allow the request", resp.StatusCode, resp.Header)
			}
		})
	}
	if status, _ := rawAnswer(t, http.MethodGet, lt.http.URL+"/health", nil); status != http.StatusOK {
		t.Errorf("/health got %d without a login, want 200", status)
	}
}

// rawAnswer sends a request with the body {} and returns the status and the body of its answer.
func rawAnswer(t *testing.T, method, url string, header map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range header {
		req.Header.Set(name, value)
	}
	resp, err := testClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body strings.Builder
	if err := resp.Write(&body); err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(body.String(), "\r\n\r\n")
	return resp.StatusCode, text
}

// AC1.2: no e2e because AC2.4 shows the page.
func TestLogin_PlayerTokenOfAnother(t *testing.T) {
	t.Parallel()
	lt := newLoginTest(t)
	room, ann, ben := lt.annAndBen()
	annConnection, benConnection := lt.connectAs(room, ann), lt.connectAs(room, ben)

	base := "/api/rooms/" + room.ID
	requests := []peerRequest{
		{method: http.MethodGet, path: base + "/state"},
		{method: http.MethodGet, path: base + "/stats"},
		{method: http.MethodPost, path: base + "/reset"},
		{method: http.MethodPost, path: base + "/players/" + ann.ID + "/action", body: `{"actions": [{"type": "key", "key": "D", "isDown": true}]}`},
		{method: http.MethodGet, path: base + "/bots"},
		{method: http.MethodPost, path: base + "/bots", body: `{"difficulty": "easy"}`},
		{method: http.MethodDelete, path: base + "/bots/bot"},
		{method: http.MethodPut, path: base + "/settings", body: `{"roomName": "renamed"}`},
	}
	for _, request := range requests {
		t.Run(request.method+" "+request.path[len(base):], func(t *testing.T) {
			with := func(header map[string]string, query string) peerResponse {
				sent := request
				sent.header, sent.path = header, sent.path+query
				return sent.do(t, lt.http.URL)
			}
			wrong := with(as(ann.access, "wrong"), "")
			if wrong.status != http.StatusForbidden && wrong.status != http.StatusUnauthorized {
				t.Fatalf("a wrong player token got %d %v", wrong.status, wrong.body)
			}
			if got := with(as(ben.access, ann.Token), ""); got.status != wrong.status || !reflect.DeepEqual(got.body, wrong.body) {
				t.Errorf("the player token of another account got %d %v, want %d %v", got.status, got.body, wrong.status, wrong.body)
			}
			checkLoginRefused(t, with(as(ann.Token, ""), ""), http.StatusUnauthorized, "login_required")
			for name, access := range map[string]string{"another": ben.access, "its own": ann.access} {
				if got := with(as(access, ""), "?playerToken="+ann.Token); got.status != http.StatusUnauthorized || got.body["reason"] != nil {
					t.Errorf("a player token in the query with %s access token got %d %v, want 401 for the missing player token", name, got.status, got.body)
				}
			}
		})
	}

	if answer := benConnection.rejoinAs(room, ann, ben.access); answer.Success || answer.Error != "Invalid player token" || answer.Reason != "" {
		t.Errorf("RejoinGame as the player of another account: %+v, want the refusal of a wrong player token", answer)
	}
	if answer := benConnection.rejoinAs(room, ann, ann.access+"x"); answer.Success || answer.Reason != types.LoginRequired {
		t.Errorf("RejoinGame with a bad access token: %+v, want the reason login_required", answer)
	}
	if answer := benConnection.rejoinAs(room, ann, ""); answer.Success || answer.Reason != types.LoginRequired {
		t.Errorf("RejoinGame without an access token: %+v, want the reason login_required", answer)
	}

	// Nothing has changed: both play on, on their connections
	if room.RoomName() != "room" || room.GameMasterID() != ann.ID || !hasConnection(room, ann.ID) || !hasConnection(room, ben.ID) {
		t.Errorf("name %q, game master %s, connected %v and %v, want them as before", room.RoomName(), room.GameMasterID(), hasConnection(room, ann.ID), hasConnection(room, ben.ID))
	}
	if dx := storedState(t, room, ann.ID, "dx"); dx != 0.0 {
		t.Errorf("ann moves with %v, want it to stand still", dx)
	}
	annConnection.key("D", true)
	benConnection.key("D", true)
	waitForState(t, room, ann.ID, "dx", quest.Hero.SpeedPxPerSec)
	waitForState(t, room, ben.ID, "dx", quest.Hero.SpeedPxPerSec)

	// The right account is let in everywhere but where the room refuses it for another reason
	for _, request := range requests {
		request.header = as(ann.access, ann.Token)
		if got := request.do(t, lt.http.URL); got.status == http.StatusUnauthorized || got.status == http.StatusForbidden {
			t.Errorf("%s %s of the right account got %d %v", request.method, request.path, got.status, got.body)
		}
	}
}

// In a world of several zones the player token is good for its account alone too, whatever zone the request names and
// the player is in. A connection that has followed its player there belongs to somebody, and stays open.
func TestLogin_OtherZones(t *testing.T) {
	t.Parallel()
	// On a busy machine it takes a while from the opening of a connection to its rejoin
	const nobodyTimeout = 2 * time.Second
	provider, clock := logintest.NewProvider(t), simclock.NewManualClock()
	provider.SetClock(clock.Now)
	st := newGameSIEMTest(t, zonesGame(), WithTrainingStepAPI(false), withProvider(t, provider, clock), withNobodyTimeout(nobodyTimeout))
	lt := &loginTest{siemTest: st, provider: provider, clock: clock}
	removeRooms(t, lt.server)

	access := provider.Token("ann-id", "ann", nil)
	created := peerRequest{http.MethodPost, "/api/createGame", `{"roomName": "room"}`, as(access, "")}.do(t, lt.http.URL)
	ann := playerFrom(t, created, access)
	yard := mustRoom(t, lt.server, created.body["roomId"].(string))
	field := zone(t, yard, "field")
	connection := lt.connectAs(yard, ann)
	connection.goThrough("D", ann.ID, field)
	moved := time.Now()

	other := dial(t, lt.http.URL+"/ws")
	for _, room := range []*GameRoom{yard, field} {
		if answer := other.rejoinAs(room, ann, provider.Token("ben-id", "ben", nil)); answer.Success || answer.Error != "Invalid player token" {
			t.Errorf("another account rejoins the %s: %+v, want the refusal of a wrong player token", room.Map().GetType(), answer)
		}
	}
	if answer := dial(t, lt.http.URL+"/ws").rejoinAs(yard, ann, access); !answer.Success || answer.RoomID != field.ID {
		t.Errorf("the right account rejoins the yard: %+v, want the field", answer)
	}

	time.Sleep(time.Until(moved.Add(nobodyTimeout + 500*time.Millisecond)))
	connection.key("D", true)
	waitForState(t, field, ann.ID, "dx", quest.Hero.SpeedPxPerSec)
}

// AC1.3: no e2e because the page sends no name.
func TestLogin_NameOfTheAccount(t *testing.T) {
	t.Parallel()
	lt := newLoginTest(t)
	created := createAs(lt.provider.Token("ann-id", "ann", nil), "somebody").do(t, lt.http.URL)
	ann := playerFrom(t, created, "")
	room := mustRoom(t, lt.server, created.body["roomId"].(string))
	t.Cleanup(func() { lt.server.roomManager.RemoveGameRoom(room.ID) })
	longest := strings.Repeat("é", MaxPlayerNameLength)
	joined := playerFrom(t, joinAs(room, lt.provider.Token("ben-id", longest, nil), `, "playerName": "ann"`).do(t, lt.http.URL), "")
	if names := room.playerNames(); len(names) != 2 || names[ann.ID] != "ann" || names[joined.ID] != longest {
		t.Errorf("the players are %q, want those of the accounts", names)
	}

	refused := []struct {
		name, access, extra, message string
	}{
		{"no name", lt.provider.Token("cy-id", "", map[string]any{"preferred_username": nil}), "", "The account has no username"},
		{"empty name", lt.provider.Token("cy-id", "", nil), "", "The account has no username"},
		{"too long a name", lt.provider.Token("cy-id", longest+"é", nil), "", "PlayerName must have at most 64 characters"},
		{"bot player", lt.provider.Token("cy-id", "cy", nil), `, "isBot": true`, "A bot player cannot join a server that requires login"},
	}
	for _, tt := range refused {
		joinAs(room, tt.access, `, "playerName": "cy"`+tt.extra).do(t, lt.http.URL).checkError(t, http.StatusForbidden, tt.message)
		if tt.extra == "" {
			createAs(tt.access, "cy").do(t, lt.http.URL).checkError(t, http.StatusForbidden, tt.message)
		}
	}
	if names := room.playerNames(); len(names) != 2 {
		t.Errorf("the players are %q, want only the two accounts", names)
	}
}

// closedAfter reads a connection until the server closes it, and returns how long after start that was. It fails
// the test after limit.
func (c *playerClient) closedAfter(start time.Time, limit time.Duration) time.Duration {
	c.t.Helper()
	_ = c.ws.SetReadDeadline(start.Add(limit))
	for {
		if _, _, err := c.ws.ReadMessage(); err != nil {
			var timeout interface{ Timeout() bool }
			if errors.As(err, &timeout) && timeout.Timeout() {
				c.t.Errorf("the connection is still open after %v", limit)
			}
			return time.Since(start)
		}
	}
}

// AC1.5: the times of the server, 5 times shorter. no e2e because it takes no page.
func TestLogin_IdleConnection_IsClosed(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for connections to be closed")
	}
	t.Parallel()
	const faster = 5
	if NOBODY_TIMEOUT != 10*time.Second || maxMessageBytes != 64<<10 {
		t.Errorf("a connection of nobody ends after %v and a message has %d bytes at most, want 10s and 64 KB", NOBODY_TIMEOUT, maxMessageBytes)
	}
	const timeout, limit = NOBODY_TIMEOUT / faster, 15 * time.Second / faster
	lt := newLoginTest(t, withNobodyTimeout(timeout))
	room, ann, ben := lt.annAndBen()
	player := lt.connectAs(room, ann)
	player.readOn()
	controller := lt.connectController(room, issueControlToken(lt.server, room))
	controller.readOn()

	// A server that waits for a provider that hangs closes a connection in time too
	hanging := newLoginServer(t, lt.provider, lt.clock, withNobodyTimeout(timeout))
	lt.provider.Hang()

	expired := expiredToken(lt.provider)
	var closing sync.WaitGroup
	checkClosed := func(name, url string, send func(c *playerClient)) {
		start := time.Now()
		c := dial(t, url+"/ws")
		stop := make(chan struct{})
		var sending sync.WaitGroup
		sending.Go(func() {
			for {
				send(c)
				select {
				case <-stop:
					return
				case <-time.After(timeout / 10):
				}
			}
		})
		closing.Go(func() {
			if after := c.closedAfter(start, 2*limit); after < timeout || after >= limit {
				t.Errorf("%s: closed after %v, want from %v to %v", name, after, timeout, limit)
			}
			close(stop)
			sending.Wait()
		})
	}
	// The connection may close while they send
	sendQuietly := func(msgType string, payload any) func(c *playerClient) {
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return func(c *playerClient) { _ = c.ws.WriteJSON(types.Message{Type: msgType, Payload: body}) }
	}
	checkClosed("silent", lt.http.URL, func(*playerClient) {})
	checkClosed("pings", lt.http.URL, func(c *playerClient) {
		_ = c.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second))
	})
	checkClosed("refused login", lt.http.URL, sendQuietly("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: ben.ID, PlayerToken: ben.Token, AccessToken: expired}))
	checkClosed("refused player", lt.http.URL, sendQuietly("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: ann.ID, PlayerToken: ann.Token, AccessToken: ben.access}))
	checkClosed("refused control", lt.http.URL, sendQuietly("ControlEnemies", types.ControlEnemiesRequest{RoomID: room.ID, ControlToken: "wrong"}))
	checkClosed("input of nobody", lt.http.URL, sendQuietly("Key", types.KeyStatusRequest{Key: "D", IsDown: true}))
	checkClosed("provider hangs", hanging.http.URL, sendQuietly("RejoinGame", types.RejoinGameRequest{RoomID: room.ID, PlayerID: ben.ID, PlayerToken: ben.Token, AccessToken: ben.access}))
	closing.Wait()

	if !hasConnection(room, ann.ID) || controllerOf(lt.server, room) == nil {
		t.Error("the connection of a player or an enemy controller was closed")
	}

	for name, c := range map[string]*playerClient{"nobody": dial(t, lt.http.URL+"/ws"), "a player": lt.connectAs(room, ben)} {
		start := time.Now()
		_ = c.ws.WriteMessage(websocket.TextMessage, []byte(`{"type": "Key", "payload": "`+strings.Repeat("x", maxMessageBytes)+`"}`))
		if after := c.closedAfter(start, limit); after >= timeout {
			t.Errorf("after a message over 64 KB, the connection of %s was closed after %v, want at once", name, after)
		}
	}

	// A player that left is nobody, but has the time to come back
	if answer := dial(t, lt.http.URL+"/ws").rejoinAs(room, ben, ben.access); !answer.Success {
		t.Fatalf("RejoinGame: %+v", answer)
	}
	again := lt.connectAs(room, ben)
	again.exit()
	if after := again.closedAfter(time.Now(), 2*limit); after < timeout/2 {
		t.Errorf("the connection was closed %v after its player left, want after %v", after, timeout)
	}
}

// AC1.6: no e2e because the browser tests share one provider.
func TestLogin_ProviderGone(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for a provider that hangs")
	}
	t.Parallel()
	lt := newLoginTest(t)
	const interval, answersWithin = 10 * time.Second, 6 * time.Second
	get := func(url, access string) peerResponse {
		t.Helper()
		start := time.Now()
		answer := peerRequest{method: http.MethodGet, path: "/api/maps", header: as(access, "")}.do(t, url)
		if took := time.Since(start); took > answersWithin {
			t.Errorf("the answer took %v, want at most %v", took, answersWithin)
		}
		return answer
	}
	checkOK := func(what, url, access string) {
		t.Helper()
		if answer := get(url, access); answer.status != http.StatusOK {
			t.Errorf("%s: got %d %v, want 200", what, answer.status, answer.body)
		}
	}
	token := func() string { return lt.provider.Token("ann-id", "ann", nil) }
	room, ann, _ := lt.annAndBen()

	for name, breakDown := range map[string]func(){"gone": lt.provider.Fail, "hangs": lt.provider.Hang} {
		breakDown()
		lt.clock.Advance(interval)
		checkOK("with keys, provider "+name, lt.http.URL, token())
		lt.connectAs(room, &accountPlayer{ann.ConnectedPlayer, token()})

		// A server that starts now has no keys
		late := newLoginServer(t, lt.provider, lt.clock)
		checkLoginRefused(t, get(late.http.URL, token()), http.StatusServiceUnavailable, "login_unavailable")
		if answer := dial(t, late.http.URL+"/ws").rejoinAs(room, ann, token()); answer.Success || answer.Reason != types.LoginUnavailable {
			t.Errorf("RejoinGame without keys, provider %s: %+v, want the reason login_unavailable", name, answer)
		}
		late.assertEvents(t)
		lt.provider.Recover()
		lt.clock.Advance(interval)
		checkOK("once the provider is back", late.http.URL, token())
	}

	// A key that is unknown because the last fetch failed says nothing about the token
	unknown := func() string { return lt.provider.Sign(lt.provider.NewKey(), lt.provider.Claims("ann-id", "ann", nil)) }
	lt.provider.Fail()
	lt.clock.Advance(interval)
	checkLoginRefused(t, get(lt.http.URL, unknown()), http.StatusServiceUnavailable, "login_unavailable")
	lt.provider.Recover()
	lt.clock.Advance(interval)

	before := lt.provider.Fetches.Load()
	var all sync.WaitGroup
	for range 100 {
		access := unknown()
		all.Go(func() { checkLoginRefused(t, get(lt.http.URL, access), http.StatusUnauthorized, "login_required") })
	}
	all.Wait()
	if fetches := lt.provider.Fetches.Load() - before; fetches != 1 {
		t.Errorf("100 tokens with unknown keys caused %d fetches, want 1", fetches)
	}

	old := token()
	lt.provider.Rotate()
	lt.clock.Advance(interval - time.Millisecond)
	checkLoginRefused(t, get(lt.http.URL, token()), http.StatusUnauthorized, "login_required")
	if fetches := lt.provider.Fetches.Load() - before; fetches != 1 {
		t.Errorf("%d fetches within %v, want 1", fetches, interval)
	}
	lt.clock.Advance(time.Millisecond)
	checkOK("the new key", lt.http.URL, token())
	checkLoginRefused(t, get(lt.http.URL, old), http.StatusUnauthorized, "login_required")
}

// AC1.7: no e2e because the deployment has one pod.
func TestLogin_PassedOn(t *testing.T) {
	t.Parallel()
	provider, clock := logintest.NewProvider(t), simclock.NewManualClock()
	provider.SetClock(clock.Now)
	// A pod that takes no token shows that the owner of a room checks again
	strict, err := login.New(provider.Issuer(), "another-audience", "", login.WithClock(clock.Now))
	if err != nil {
		t.Fatal(err)
	}
	pods := startPeersWith(t, [][]ServerOption{{withProvider(t, provider, clock)}, {withProvider(t, provider, clock)}, {WithLogin(strict)}})
	first, owner, strictOwner := pods[0], pods[1], pods[2]

	room, _ := owner.addRoom(t)
	access := provider.Token("ann-id", "ann", nil)
	ann := playerFrom(t, joinAs(room, access, `, "playerName": "somebody"`).do(t, first.url), access)
	if name := room.playerNames()[ann.ID]; name != "ann" {
		t.Errorf("the player is called %q, want ann", name)
	}
	state := peerRequest{method: http.MethodGet, path: "/api/rooms/" + room.ID + "/state", header: as(access, ann.Token)}
	if answer := state.do(t, first.url); answer.status != http.StatusOK || !reflect.DeepEqual(answer.header.Values("Access-Control-Allow-Origin"), []string{"*"}) {
		t.Errorf("state: got %d %v %v, want 200 for any origin", answer.status, answer.body, answer.header)
	}
	state.header = as(provider.Token("ben-id", "ben", nil), ann.Token)
	state.do(t, first.url).checkError(t, http.StatusForbidden, "Player token is not authorized for this room")
	if answer := dial(t, first.url+"/ws?roomId="+room.ID).rejoinAs(room, ann, access); !answer.Success {
		t.Errorf("RejoinGame: %+v, want success", answer)
	}

	strictRoom, _ := strictOwner.addRoom(t)
	checkLoginRefused(t, joinAs(strictRoom, access, "").do(t, first.url), http.StatusUnauthorized, "login_required")
	if answer := dial(t, first.url+"/ws?roomId="+strictRoom.ID).rejoinAs(strictRoom, ann, access); answer.Success || answer.Reason != types.LoginRequired {
		t.Errorf("RejoinGame at an owner that refuses the token: %+v, want the reason login_required", answer)
	}
}

// AC1.8: no e2e because the page shows neither. Not parallel: it reads the log of the process.
func TestLogin_EventsAndLogs(t *testing.T) {
	logged := captureLog(t)
	lt := newLoginTest(t)
	const name = "ann-the-account"
	access := lt.provider.Token("ann-subject", name, nil)
	created := createAs(access, "").do(t, lt.http.URL)
	ann := playerFrom(t, created, access)
	room := mustRoom(t, lt.server, created.body["roomId"].(string))
	t.Cleanup(func() { lt.server.roomManager.RemoveGameRoom(room.ID) })
	ben := &accountPlayer{access: lt.provider.Token("ben-subject", "ben-the-account", nil)}
	connection := lt.connectAs(room, ann)
	secrets := []string{access, ann.Token, ben.access, name, "ben-the-account", "ann-subject", "ben-subject", "another-audience", "other.invalid"}
	records := lt.take()

	denied := func(operation, reason string, room *GameRoom) siemEvent {
		attributes := map[string]any{"operation": operation, "reason": reason}
		if room != nil {
			attributes["room.id"] = room.ID
		}
		return siemEvent{"adventure_quest.access.denied", attributes}
	}
	check := func(want siemEvent) {
		t.Helper()
		taken := lt.take()
		records = append(records, taken...)
		var got []siemEvent
		for _, record := range taken {
			got = append(got, siemEvent{record.EventName(), recordAttributes(&record)})
		}
		if !reflect.DeepEqual(got, []siemEvent{want}) {
			t.Errorf("events %v, want %v", got, want)
		}
	}

	bad := badTokens(t, lt.provider)
	bad["another audience"] = lt.provider.Token("ann-subject", name, map[string]any{"aud": "another-audience"})
	bad["no token"] = "not-a-token-" + ann.Token
	for what, token := range bad {
		if token != "" {
			secrets = append(secrets, token)
		}
		reason := "invalid_login"
		if what == "missing" {
			reason = "missing_login"
		}
		peerRequest{method: http.MethodGet, path: "/api/maps", header: as(token, ann.Token)}.do(t, lt.http.URL)
		check(denied("login", reason, nil))
		connection.rejoinAs(room, ann, token)
		check(denied("login", reason, nil))
	}
	state := peerRequest{method: http.MethodGet, path: "/api/rooms/" + room.ID + "/state", header: as(ben.access, ann.Token)}
	state.do(t, lt.http.URL)
	check(denied("state", "invalid_token", room))
	connection.rejoinAs(room, ann, ben.access)
	check(denied("rejoin", "invalid_token", room))
	// The login of these is good, so their refusal is no denied access, and shows no name either
	longName := strings.Repeat("long-name-", 7)
	nameless := lt.provider.Token("nameless-subject", "", map[string]any{"preferred_username": nil})
	tooLong := lt.provider.Token("long-subject", longName, nil)
	secrets = append(secrets, longName, nameless, tooLong, "nameless-subject", "long-subject")
	for what, request := range map[string]peerRequest{
		"create without a name":  createAs(nameless, "a-name-that-is-asked-for"),
		"join without a name":    joinAs(room, nameless, ""),
		"create with a long one": createAs(tooLong, ""),
		"join with a long one":   joinAs(room, tooLong, ""),
		"join of a bot":          joinAs(room, ben.access, `, "isBot": true`),
	} {
		if answer := request.do(t, lt.http.URL); answer.status != http.StatusForbidden {
			t.Errorf("%s: got %d %v, want 403", what, answer.status, answer.body)
		}
	}
	secrets = append(secrets, "a-name-that-is-asked-for")
	if taken := lt.take(); len(taken) != 0 {
		t.Errorf("%d events for accounts that cannot play, want none", len(taken))
	}
	// A player token that is missing: the error names only the header that counts
	missing := peerRequest{method: http.MethodGet, path: "/api/rooms/" + room.ID + "/state", header: as(ben.access, "")}
	missing.do(t, lt.http.URL).checkError(t, http.StatusUnauthorized, "Player token is required (provide via X-Player-Token header)")
	check(denied("state", "missing_token", room))
	// A message that cannot be read may hold a token too
	connection.send("RejoinGame", map[string]any{"accessToken": access, "roomId": 7})
	connection.send("RejoinGame", access)
	connection.rejoinAs(room, ann, access)
	// Nor does the failure of the provider show one
	lt.provider.Fail()
	lt.clock.Advance(time.Minute)
	peerRequest{method: http.MethodGet, path: "/api/maps", header: as(bad["other key"], "")}.do(t, lt.http.URL)
	waitUntil(t, "the log says that the keys could not be fetched", func() bool { return strings.Contains(logged(), "keys of the login provider") })

	records = append(records, lt.take()...)
	texts := []string{logged()}
	for _, record := range records {
		texts = append(texts, fmt.Sprint(record.EventName(), record.Body(), recordAttributes(&record)))
	}
	for _, text := range texts {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%q is in a log or an event", secret)
			}
		}
	}
}

// The events of refused logins are within the client limit.
func TestLogin_Events_AreLimited(t *testing.T) {
	t.Parallel()
	lt := newLoginTest(t, WithClientLimits(0))
	for range 25 {
		answer := peerRequest{method: http.MethodGet, path: "/api/maps"}.do(t, lt.http.URL)
		checkLoginRefused(t, answer, http.StatusUnauthorized, "login_required")
	}
	counts := map[string]int{}
	for _, event := range lt.takeEvents(t) {
		counts[event.name]++
	}
	if want := map[string]int{"adventure_quest.access.denied": 20, "adventure_quest.client.limited": 1}; !reflect.DeepEqual(counts, want) {
		t.Errorf("events %v, want %v", counts, want)
	}
}
