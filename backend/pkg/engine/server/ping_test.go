package server

import (
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// silentProxy passes the bytes of connections on to a server, both ways, until it falls silent: then it
// drops them, and closes nothing, as a network does when a laptop sleeps.
type silentProxy struct {
	url    string
	silent atomic.Bool
	// lastPassed is when it last passed bytes on to the server, in nanoseconds since started: the wall
	// clock may step
	started    time.Time
	lastPassed atomic.Int64
}

// newSilentProxy returns a proxy for the server at url.
func newSilentProxy(t *testing.T, url string) *silentProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	p := &silentProxy{url: "http://" + listener.Addr().String(), started: time.Now()}
	pass := func(from, to net.Conn, toServer bool) {
		buffer := make([]byte, 32<<10)
		for {
			n, err := from.Read(buffer)
			if err != nil {
				return
			}
			if p.silent.Load() {
				continue
			}
			if toServer {
				p.lastPassed.Store(int64(time.Since(p.started)))
			}
			if _, err := to.Write(buffer[:n]); err != nil {
				return
			}
		}
	}
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
			if err != nil {
				_ = client.Close()
				return
			}
			t.Cleanup(func() { _, _ = client.Close(), server.Close() })
			go pass(client, server, true)
			go pass(server, client, false)
		}
	}()
	return p
}

// readOn reads what comes to the client and drops it, which answers the pings of the server too.
func (c *playerClient) readOn() {
	go func() {
		for {
			if _, _, err := c.ws.ReadMessage(); err != nil {
				return
			}
		}
	}()
}

// hasConnection reports whether a player of a room has an open connection.
func hasConnection(room *GameRoom, playerID string) bool {
	room.LockObject.Lock()
	defer room.LockObject.Unlock()
	player, inRoom := room.Players[playerID]
	room.world.lock.Lock()
	defer room.world.lock.Unlock()
	return inRoom && player.connected
}

// AC2.1: the times of the server, 20 times shorter. no e2e because it takes a silent network.
func TestConnection_Silent_IsClosed(t *testing.T) {
	t.Parallel()
	const faster = 20
	if WEBSOCKET_PING_INTERVAL != 10*time.Second || WEBSOCKET_SILENCE_TIMEOUT != 30*time.Second {
		t.Errorf("a ping every %v and an end after %v of silence, want 10s and 30s", WEBSOCKET_PING_INTERVAL, WEBSOCKET_SILENCE_TIMEOUT)
	}
	const timeout, limit = WEBSOCKET_SILENCE_TIMEOUT / faster, 45 * time.Second / faster
	st := newSIEMTest(t, withPingTimes(WEBSOCKET_PING_INTERVAL/faster, timeout))
	created, room := st.create(freePlayRequest)
	joined := joinRoom(t, st.server, created, "watcher", true)
	other := joinRoom(t, st.server, created, "other", false)

	watcher := st.connect(room, joined.PlayerID, joined.PlayerToken)
	watcher.readOn()
	watchesSince := time.Now()
	proxy := newSilentProxy(t, st.http.URL)
	player := &ConnectedPlayer{ID: created.PlayerID, Token: created.PlayerToken}
	connectPlayer(t, proxy.url+"/ws", room, player).readOn()

	// It answers pings only, for longer than the timeout
	time.Sleep(timeout + timeout/2)
	if !hasConnection(room, player.ID) {
		t.Fatal("a connection that answers pings was closed")
	}
	proxy.silent.Store(true)
	silentAt := time.Now()
	for hasConnection(room, player.ID) {
		if time.Since(silentAt) > 2*limit {
			t.Fatalf("the silent connection is still there after %v", 2*limit)
		}
		time.Sleep(time.Millisecond)
	}
	if silence := time.Since(proxy.started) - time.Duration(proxy.lastPassed.Load()); silence < timeout || silence >= limit {
		t.Errorf("the connection was closed %v after the last thing came from it, want from %v to %v", silence, timeout, limit)
	}
	if !hasConnection(room, joined.PlayerID) || time.Since(watchesSince) < 2*timeout {
		t.Error("the connection that only watches and answers pings was closed")
	}

	// The player stays in the room, and can come back with its token. Its name can join too, right after the
	// connection was closed
	proxy.silent.Store(false)
	second := &ConnectedPlayer{ID: other.PlayerID, Token: other.PlayerToken}
	connectPlayer(t, proxy.url+"/ws", room, second).readOn()
	assertRefused(t, st.joinAs(created, "other", false), http.StatusConflict, "other is playing in this game")
	proxy.silent.Store(true)
	waitUntil(t, "the other silent connection is closed", func() bool { return !hasConnection(room, second.ID) })
	assertStatus(t, st.joinAs(created, "Other", false), http.StatusOK)
	again := connectPlayer(t, st.http.URL+"/ws", room, player)
	if !hasConnection(room, player.ID) {
		t.Error("the player could not rejoin with its token")
	}
	again.disconnect(room, player.ID)
}
