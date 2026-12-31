package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/server"
	"go-ws-server/pkg/engine/types"
	"go-ws-server/pkg/login"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/store"
	"go-ws-server/pkg/store/storetest"
)

// serverProcessEnvVar makes the test binary run the server instead of tests, as a process that a test can kill.
const serverProcessEnvVar = "TEST_SERVER_PROCESS"

func TestMain(m *testing.M) {
	if os.Getenv(serverProcessEnvVar) == "" {
		os.Exit(m.Run())
	}
	stopSignal, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	srv, err := newServer(os.Getenv)
	if err == nil {
		var httpServers []listeningServer
		if httpServers, err = listen([]*http.Server{loopbackServer(srv)}); err == nil {
			err = serve(stopSignal, srv, httpServers)
		}
	}
	stop()
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}

// loopbackServer serves clients of srv on a free port of the loopback interface.
func loopbackServer(srv *server.Server) *http.Server {
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	return newHTTPServer("127.0.0.1:0", mux)
}

// startServing runs serve with srv on a free port until stopSignal ends or the test does. It returns the address,
// and the channel on which the error of serve comes.
func startServing(t *testing.T, stopSignal context.Context, srv *server.Server) (string, <-chan error) {
	t.Helper()
	httpServers, err := listen([]*http.Server{loopbackServer(srv)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = httpServers[0].Close() })
	ended := make(chan error, 1)
	go func() { ended <- serve(stopSignal, srv, httpServers) }()
	return httpServers[0].listener.Addr().String(), ended
}

// environment returns a getenv with these variables, and with login turned off.
func environment(variables map[string]string) func(string) string {
	return func(name string) string {
		if name == login.DisabledEnvVar {
			return "true"
		}
		return variables[name]
	}
}

// AC2.1: no e2e because no server runs then.
func TestNewServer_DatabaseRefused(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	storetest.Exec(t, database, "CREATE TABLE server (only_row boolean, version integer, number bigint)")
	storetest.Exec(t, database, "INSERT INTO server VALUES (true, 3, 7)")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := listener.Addr().String()
	_ = listener.Close()

	for _, tt := range []struct {
		name string
		url  string
		// peers is the host of the peers
		peers     string
		want      string
		afterWait bool
	}{
		{"not there", "postgres://keeper:hunter2@" + nobody + "/realm", "", "the database was not there after 30s: the database refused the connection", true},
		{"newer version", database, "", "its tables are of a newer version than this server knows", false},
		{"not a URL", "postgres://keeper:hunter2@" + nobody + "/realm?connect_timeout=soon", "", "the URL of the database is not valid", false},
		{"peers", "postgres://keeper:hunter2@" + nobody + "/realm", "peers.invalid.", "BACKEND_PEERS_HOST cannot both be set", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			began := time.Now()
			srv, err := newServer(environment(map[string]string{store.DatabaseURLEnvVar: tt.url, server.PeersHostEnvVar: tt.peers}))
			took := time.Since(began)
			if srv != nil || err == nil {
				t.Fatalf("server %v, error %v, want no server and an error", srv, err)
			}
			if !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), store.DatabaseURLEnvVar) {
				t.Errorf("the error is %q, want the reason %q", err, tt.want)
			}
			for _, secret := range []string{"hunter2", "keeper", "realm", "postgres:", "127.0.0.1"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the error %q has %q of the URL", err, secret)
				}
			}
			if waited := took > store.OpenTimeout-time.Second; waited != tt.afterWait || took > store.OpenTimeout+5*time.Second {
				t.Errorf("the refusal took %v", took)
			}
		})
	}
}

// AC2.3: no e2e because the deployment has a database. Not parallel: it reads the log.
func TestNewServer_WithoutDatabase(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	srv, err := newServer(environment(nil))
	log.SetOutput(os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(logged.String(), "Nothing is saved"); n != 1 {
		t.Errorf("the log says %d times that nothing is saved, want once:\n%s", n, logged.String())
	}
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	_, addr := startTestServer(t, mux)
	w := &worldClient{t: t, addr: addr}
	w.create("arena")
	if len(w.password) != 4 {
		t.Errorf("a room that ends with its game has the password %q, want 4 characters", w.password)
	}
	p := w.join("ben")
	defer p.close()
	p.send("Action", types.Action{Type: "key", Key: "D", IsDown: true})
	p.waitUntil("the hero walks", func() bool { return p.states[p.id][constants.StateDx] == quest.Hero.SpeedPxPerSec })
}

// AC2.5: a server that another one replaces saves nothing any more and stops. TestStore_LateWrite in pkg/store has
// the write that arrives late, each way. no e2e because the deployment has one server.
func TestStore_ReplacedServerAndLateWrite(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	proxy := storetest.NewProxy(t, database)
	first, err := newServer(environment(map[string]string{store.DatabaseURLEnvVar: proxy.URL}))
	if err != nil {
		t.Fatal(err)
	}
	addr, ended := startServing(t, t.Context(), first)

	w := &worldClient{t: t, addr: addr}
	w.create("arena")
	p := w.join("ben")
	defer p.close()
	p.waitUntil("the items are seen", func() bool { return len(p.items()) == arenaItems })

	// The first server's write of a new name is under way when the second one starts, and arrives after that
	held, release := proxy.Hold()
	w.rename("late name")
	for deadline := time.Now().Add(5 * time.Second); held() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the server writes nothing after a rename")
		}
	}
	second, err := store.Open(t.Context(), database, store.OpenTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	replaced := time.Now()
	before, revision, err := second.Load(t.Context(), w.code)
	if err != nil || before == nil {
		t.Fatalf("the second server finds the world %s, %v", before, err)
	}
	release()

	select {
	case err := <-ended:
		if !errors.Is(err, engine.ErrDatabaseTaken) {
			t.Errorf("the first server ended with %v, want %v", err, engine.ErrDatabaseTaken)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the first server still runs after 10 s")
	}
	t.Logf("the first server stopped %v after the second one started", time.Since(replaced))
	after, afterRevision, err := second.Load(t.Context(), w.code)
	if err != nil || !bytes.Equal(after, before) || afterRevision != revision || bytes.Contains(after, []byte("late name")) {
		t.Errorf("the first server changed the world from %s to %s (%v)", before, after, err)
	}
}

// At SIGTERM a server whose database is gone tries for shutdownTimeout to write what waits, and says that it
// could not.
func TestStore_StopWithoutDatabase(t *testing.T) {
	t.Parallel()
	proxy := storetest.NewProxy(t, storetest.NewDatabase(t))
	srv, err := newServer(environment(map[string]string{store.DatabaseURLEnvVar: proxy.URL}))
	if err != nil {
		t.Fatal(err)
	}
	stopSignal, stop := context.WithCancel(t.Context())
	defer stop()
	addr, ended := startServing(t, stopSignal, srv)
	w := &worldClient{t: t, addr: addr}
	w.create("arena")

	proxy.Cut()
	w.rename("never saved")
	stop()
	began := time.Now()
	select {
	case err := <-ended:
		if err == nil || !strings.Contains(err.Error(), "not every world could be saved") {
			t.Errorf("the server ended with %v, want that not every world could be saved", err)
		}
		if took := time.Since(began); took < shutdownTimeout-100*time.Millisecond {
			t.Errorf("the server gave up after %v, want %v", took, shutdownTimeout)
		}
	case <-time.After(shutdownTimeout + 2*time.Second):
		t.Fatal("the server still runs")
	}
}

// AC2.5: also a server that writes nothing notices that it was replaced.
func TestStore_ReplacedServer_Idle(t *testing.T) {
	t.Parallel()
	database := storetest.NewDatabase(t)
	first, err := newServer(environment(map[string]string{store.DatabaseURLEnvVar: database}))
	if err != nil {
		t.Fatal(err)
	}
	_, ended := startServing(t, t.Context(), first)
	second, err := store.Open(t.Context(), database, store.OpenTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	select {
	case err := <-ended:
		if !errors.Is(err, engine.ErrDatabaseTaken) {
			t.Errorf("the first server ended with %v, want %v", err, engine.ErrDatabaseTaken)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the first server still runs after 10 s")
	}
}

// arenaItems is how many items the arena has, and worldItems how many the Vale and the Moor have
// together, which are the zones that the players of the tests go to.
const (
	arenaItems = 2
	worldItems = 6
)

// itemPlace is who holds an item, by name, or where it lies.
type itemPlace struct {
	holder string
	x, y   float64
}

func (p itemPlace) is(other itemPlace) bool {
	return p.holder == other.holder && (p.holder != "" || math.Hypot(p.x-other.x, p.y-other.y) < 0.01)
}

// seen is something that was so from a time on.
type seen[T any] struct {
	at   time.Time
	what T
}

// journal is what happened in a world, as a player in each zone saw it, who reads all of the zone.
type journal struct {
	lock sync.Mutex
	// names has the names of players by their IDs
	names map[string]string
	// items has the places of each item, and equipped the ID of what each player had in hand, by name
	items    map[string][]seen[itemPlace]
	equipped map[string][]seen[string]
	// sent has the actions with an item of each player, by name
	sent map[string][]seen[types.Action]
	// happened counts what players did, and not what was seen for the first time
	happened map[string]int
}

func (j *journal) count(what string) {
	j.lock.Lock()
	defer j.lock.Unlock()
	j.happened[what]++
}

func (j *journal) counted(what string) int {
	j.lock.Lock()
	defer j.lock.Unlock()
	return j.happened[what]
}

// observe notes what has changed in the states of a zone. An item that is gone from them is
// still that of its holder, whose player has left.
func (j *journal) observe(states map[string]map[string]any) {
	j.lock.Lock()
	defer j.lock.Unlock()
	now := time.Now()
	for id, state := range states {
		if name, isHero := j.names[id]; isHero {
			equipped, _ := state[quest.StateEquipped].(string)
			if all := j.equipped[name]; len(all) == 0 || all[len(all)-1].what != equipped {
				j.equipped[name] = append(all, seen[string]{now, equipped})
				if len(all) > 0 {
					j.happened["equip"]++
				}
			}
			continue
		}
		if !strings.HasPrefix(id, "item-") {
			continue
		}
		place := itemPlace{x: state[constants.StateX].(float64), y: state[constants.StateY].(float64)}
		if owner := state[quest.StateOwner].(string); owner != "" {
			name, isKnown := j.names[owner]
			if !isKnown {
				continue // Its join is not answered yet
			}
			place = itemPlace{holder: name}
		}
		if all := j.items[id]; len(all) == 0 || !all[len(all)-1].what.is(place) {
			j.items[id] = append(all, seen[itemPlace]{now, place})
			switch {
			case len(all) == 0: // Only seen for the first time
			case place.holder != "":
				j.happened["pickup"]++
			default:
				j.happened["drop"]++
			}
		}
	}
}

// possible returns what may be saved of something with a history: what it was at a time, and what came later.
func possible[T any](history []seen[T], at time.Time) []T {
	var all []T
	for i, s := range history {
		if s.at.After(at) || i == len(history)-1 || history[i+1].at.After(at) {
			all = append(all, s.what)
		}
	}
	return all
}

// serverProcess is a server in a process of its own.
type serverProcess struct {
	cmd    *exec.Cmd
	addr   string
	exited chan error
}

func startServerProcess(t *testing.T, databaseURL string) *serverProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0]) //nolint:gosec // G204: the test binary itself
	cmd.Env = append(os.Environ(), serverProcessEnvVar+"=1", login.DisabledEnvVar+"=true", store.DatabaseURLEnvVar+"="+databaseURL)
	output, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &serverProcess{cmd: cmd, exited: make(chan error, 1)}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	started := make(chan string, 1)
	go func() {
		lines := bufio.NewScanner(output)
		for lines.Scan() {
			if _, addr, found := strings.Cut(lines.Text(), "Starting server on "); found {
				started <- addr
			}
		}
		s.exited <- cmd.Wait()
	}()
	select {
	case s.addr = <-started:
	case err := <-s.exited:
		t.Fatalf("the server ended at its start: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the server does not start")
	}
	return s
}

// killedNames are the players of TestWorld_KilledAtRandom.
var killedNames = []string{"ann", "ben", "cat"}

// nearestEnemy returns the ID of the enemy that is nearest to a hero, or otherwise if there is none.
func (p *worldPlayer) nearestEnemy(hero map[string]any, otherwise string) string {
	nearest, least := otherwise, math.Inf(1)
	for id, state := range p.states {
		if state[quest.StateFaction] != string(quest.FactionMonsters) || state[constants.StateDead] == true {
			continue
		}
		distance := math.Hypot(state[constants.StateX].(float64)-hero[constants.StateX].(float64), state[constants.StateY].(float64)-hero[constants.StateY].(float64))
		if distance < least {
			nearest, least = id, distance
		}
	}
	return nearest
}

// play joins under a name and does random things, leaving and coming back now and then, until the server is
// gone.
func (w *worldClient) play(name string, j *journal, random *rand.Rand) {
	for {
		p, err := w.tryJoin(name)
		if err != nil {
			return
		}
		j.lock.Lock()
		j.names[p.id] = name
		j.lock.Unlock()
		if hasLeft := p.playOn(j, random); !hasLeft {
			return
		}
		j.count("leave")
		time.Sleep(100 * time.Millisecond)
	}
}

// theWay is the target of a player that goes to the passage of its zone.
const theWay = "the way"

// passage returns the state of the passage that a player sees, or nil.
func (p *worldPlayer) passage() map[string]any {
	for _, state := range p.states {
		if state["objectType"] == quest.ObjectTypePassage {
			return state
		}
	}
	return nil
}

// playOn plays until the player leaves, or the server is gone, and returns whether it left. It carries items to and
// fro between the two zones.
func (p *worldPlayer) playOn(j *journal, random *rand.Rand) bool {
	defer p.close()
	messages := make(chan types.Message, 1000)
	go func() {
		defer close(messages)
		for {
			var message types.Message
			if p.ws.ReadJSON(&message) != nil {
				return
			}
			messages <- message
		}
	}()
	defer func() {
		p.close()
		for range messages {
			continue // Lets the reader end
		}
	}()
	act := time.NewTicker(60 * time.Millisecond)
	defer act.Stop()
	target, wasDead, hasDied := "", false, false
	for {
		select {
		case message, isOpen := <-messages:
			if !isOpen {
				return false
			}
			before := p.zone
			if err := p.takeIn(message); err != nil {
				p.t.Error(err)
				return false
			}
			if before != "" && p.zone != before {
				j.count("passage")
			}
			continue
		case <-act.C:
		}
		hero, items, passage := p.states[p.id], p.items(), p.passage()
		if hero == nil || passage == nil {
			continue
		}
		isDead := hero[constants.StateDead] == true
		if isDead && !wasDead {
			j.count("die")
			hasDied = true
		}
		wasDead = isDead
		// The last player seeks death first, as few would find it by chance
		seeksDeath := p.name == killedNames[len(killedNames)-1] && !hasDied
		if !seeksDeath && random.Intn(60) == 0 {
			p.send("ExitGame", types.ExitGameRequest{})
			for message := range messages {
				if message.Type == "ExitGameResponse" {
					return true
				}
			}
			return false
		}
		if p.states[target] == nil || random.Intn(30) == 0 {
			targets := append(slices.Sorted(maps.Keys(items)), theWay)
			target = targets[random.Intn(len(targets))]
		}
		if seeksDeath {
			target = p.nearestEnemy(hero, target)
		}
		// It goes to what it can pick up, and through the passage with what it has
		to := p.states[target]
		if to == nil || to[quest.StateOwner] == p.id {
			to = passage
		}
		dx := to[constants.StateX].(float64) - hero[constants.StateX].(float64)
		dy := to[constants.StateY].(float64) - hero[constants.StateY].(float64)
		for key, isDown := range map[string]bool{"A": dx < -5, "D": dx > 5, "W": dy < -5, "S": dy > 5} {
			p.send("Key", types.KeyStatusRequest{Key: key, IsDown: isDown})
		}
		action := types.Action{}
		switch isMine := items[target][quest.StateOwner] == p.id; {
		case items[target] != nil && !isMine && math.Hypot(dx, dy) < quest.PickupPx:
			action.Type = "pickup"
		case isMine && random.Intn(8) == 0:
			action = types.Action{Type: "drop", Target: target}
		case isMine && random.Intn(4) == 0:
			action = types.Action{Type: "equip", Target: []string{"", target}[random.Intn(2)]}
		default:
			continue
		}
		j.lock.Lock()
		j.sent[p.name] = append(j.sent[p.name], seen[types.Action]{time.Now(), action})
		j.lock.Unlock()
		p.send("Action", action)
	}
}

// playUntilKilled lets everybody play for a random time while the watchers write the journal, and then ends the
// server, with a kill or with SIGTERM. It returns when that was, and the time from which on a change may be lost.
func (w *worldClient) playUntilKilled(process *serverProcess, watchers []*worldPlayer, j *journal, random *rand.Rand, isKill bool) (ended, knownSince time.Time) {
	w.t.Helper()
	var busy sync.WaitGroup
	for _, watcher := range watchers {
		busy.Go(func() {
			for watcher.read() == nil {
				continue // The server needs somebody who reads
			}
		})
		busy.Go(func() {
			for {
				states, err := watcher.zoneStates()
				if err != nil {
					return
				}
				j.observe(states)
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
	for _, name := range killedNames {
		own := rand.New(rand.NewSource(random.Int63())) //nolint:gosec // G404: as above
		busy.Go(func() { w.play(name, j, own) })
	}
	time.Sleep(2*time.Second + time.Duration(random.Int63n(int64(4*time.Second))))
	// The first round goes on until somebody has died, so that it does not depend on chance whether any does
	for deadline := time.Now().Add(30 * time.Second); j.counted("die") == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	ended = time.Now()
	knownSince = ended.Add(-time.Second)
	var err error
	if isKill {
		err = process.cmd.Process.Kill()
	} else {
		knownSince = ended.Add(time.Hour)
		err = process.cmd.Process.Signal(syscall.SIGTERM)
	}
	if err != nil {
		w.t.Fatal(err)
	}
	if err := <-process.exited; !isKill && err != nil {
		w.t.Errorf("after SIGTERM the server ended with %v", err)
	}
	busy.Wait()
	for _, watcher := range watchers {
		watcher.close()
	}
	return ended, knownSince
}

// watch lets a player join for each of the two zones, who stays there. The one of the Moor goes to the fire there
// before anything else, so that it comes back to it if it dies, and also when it joins again.
func (w *worldClient) watch() []*worldPlayer {
	w.t.Helper()
	vale := w.join("watcher")
	scout := w.join("scout")
	press := func(key string, isDown bool) { scout.send("Key", types.KeyStatusRequest{Key: key, IsDown: isDown}) }
	// The column of the fire of the Moor, which is free from the passage on
	const fireX = 2110
	for deadline := time.Now().Add(time.Minute); ; {
		if time.Now().After(deadline) {
			w.t.Fatalf("the scout does not come to the fire of the Moor: %v", scout.states[scout.id])
		}
		hero, passage := scout.states[scout.id], scout.passage()
		if hero != nil {
			x, y := hero[constants.StateX].(float64), hero[constants.StateY].(float64)
			fire, _ := hero[quest.StateCheckpoint].(string)
			isInMoor := scout.zone == string(quest.MapMoor)
			if isInMoor && scout.states[fire] != nil {
				break
			}
			isAtRow := passage != nil && y >= passage[constants.StateY].(float64)
			press("A", isInMoor && x > fireX || !isInMoor && isAtRow)
			press("S", isInMoor && x <= fireX || !isInMoor && !isAtRow)
		}
		if err := scout.read(); err != nil {
			w.t.Fatal(err)
		}
	}
	press("A", false)
	press("S", false)
	return []*worldPlayer{vale, scout}
}

// assertNothingLost lets everybody join the server that was started after the one that ended, and checks that each
// item is there once, and that all is as it was at knownSince or later. It returns the players and the watchers.
func (w *worldClient) assertNothingLost(round int, j *journal, ended, knownSince time.Time) []*worldPlayer {
	w.t.Helper()
	watchers := w.watch()
	players := make(map[string]*worldPlayer)
	owners := make(map[string]string)
	for _, name := range killedNames {
		players[name] = w.join(name)
		owners[players[name].id] = name
	}
	items := make(map[string]map[string]any)
	heroes := make(map[string]map[string]any)
	for _, watcher := range watchers {
		states, err := watcher.zoneStates()
		if err != nil {
			w.t.Fatal(err)
		}
		for id, state := range states {
			if name, isHero := owners[id]; isHero {
				heroes[name] = state
			}
			if !strings.HasPrefix(id, "item-") {
				continue
			}
			if items[id] != nil {
				w.t.Errorf("round %d: %s is in both zones", round, id)
			}
			items[id] = state
		}
	}
	// An action may have been saved without a watcher having seen what it did, also if the player has sent
	// another one since. It excuses only what it does itself
	wasSent := func(name string, action types.Action) bool {
		return slices.ContainsFunc(j.sent[name], func(sent seen[types.Action]) bool {
			return sent.what.Type == action.Type && sent.what.Target == action.Target && ended.Sub(sent.at) < 500*time.Millisecond
		})
	}
	if len(items) != worldItems || len(heroes) != len(killedNames) {
		w.t.Fatalf("round %d: the world has the items %v and the heroes %v, want %d and all", round, slices.Collect(maps.Keys(items)), heroes, worldItems)
	}
	for id, state := range items {
		place := itemPlace{x: state[constants.StateX].(float64), y: state[constants.StateY].(float64)}
		if owner := state[quest.StateOwner].(string); owner != "" {
			place = itemPlace{holder: owners[owner]}
		}
		could := possible(j.items[id], knownSince)
		isKnown := len(could) == 0 || slices.ContainsFunc(could, place.is)
		if place.holder != "" {
			// It has no target, as the server takes the nearest item
			isKnown = isKnown || wasSent(place.holder, types.Action{Type: "pickup"})
		} else {
			isKnown = isKnown || slices.ContainsFunc(killedNames, func(name string) bool { return wasSent(name, types.Action{Type: "drop", Target: id}) })
		}
		if !isKnown {
			w.t.Errorf("round %d: %s came back as %+v, want one of %+v", round, id, place, could)
		}
	}
	for _, name := range killedNames {
		equipped, _ := heroes[name][quest.StateEquipped].(string)
		could := possible(j.equipped[name], knownSince)
		isKnown := len(could) == 0 || slices.Contains(could, equipped) || wasSent(name, types.Action{Type: "equip", Target: equipped})
		if equipped == "" {
			// The drop of what was in hand empties it
			for id := range items {
				wasInHand := slices.Contains(could, id) || wasSent(name, types.Action{Type: "equip", Target: id})
				isKnown = isKnown || wasInHand && wasSent(name, types.Action{Type: "drop", Target: id})
			}
		}
		if !isKnown {
			w.t.Errorf("round %d: %s came back with %q in hand, want one of %q", round, name, equipped, could)
		}
	}
	return append(slices.Collect(maps.Values(players)), watchers...)
}

// AC2.2: a server that is killed at any moment loses at most its last second, and one that is asked to stop
// nothing, while players carry items to and fro between the zones. A watcher sees a change after it was made, so its
// times are late, and never early. no e2e because the deployment cannot stage it.
func TestWorld_KilledAtRandom(t *testing.T) {
	t.Parallel()
	const kills = 10
	seed := time.Now().UnixNano()
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewSource(seed)) //nolint:gosec // G404: no security decision
	database := storetest.NewDatabase(t)
	process := startServerProcess(t, database)
	w := &worldClient{t: t, addr: process.addr}
	w.create("")
	happened := make(map[string]int)

	// The last end is the one by SIGTERM, which Windows does not have
	for round := 0; round <= kills; round++ {
		isKill := round < kills
		if !isKill && runtime.GOOS == "windows" {
			break
		}
		j := &journal{
			names: make(map[string]string), items: make(map[string][]seen[itemPlace]), equipped: make(map[string][]seen[string]),
			sent: make(map[string][]seen[types.Action]), happened: happened,
		}
		ended, knownSince := w.playUntilKilled(process, w.watch(), j, random, isKill)

		process = startServerProcess(t, database)
		w.addr = process.addr
		for _, p := range w.assertNothingLost(round, j, ended, knownSince) {
			p.exit()
		}
	}
	t.Logf("the players did %v", happened)
	for _, what := range []string{"pickup", "drop", "equip", "leave", "die", "passage"} {
		if happened[what] == 0 {
			t.Errorf("no %s in the whole run, which shows too little", what)
		}
	}
}

// worldClient plays in one world, over HTTP and WebSockets.
type worldClient struct {
	t                                 *testing.T
	addr                              string
	roomID, code, password, hostToken string
}

// request sends a request of the host and decodes the answer, which must be a success.
func (w *worldClient) request(method, path string, body, reply any) error {
	return w.requestOf(w.hostToken, method, path, body, reply)
}

// requestOf is request for the player of a token.
func (w *worldClient) requestOf(token, method, path string, body, reply any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, "http://"+w.addr+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("X-Player-Token", token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, content)
	}
	return json.Unmarshal(content, reply)
}

func (w *worldClient) create(mapType string) {
	w.t.Helper()
	var created server.CreateGameHTTPResponse
	if err := w.request(http.MethodPost, "/api/createGame", server.CreateGameHTTPRequest{PlayerName: "host", RoomName: "world", MapType: mapType, ScriptedEnemies: true}, &created); err != nil {
		w.t.Fatal(err)
	}
	w.roomID, w.code, w.password, w.hostToken = created.RoomID, created.RoomCode, created.RoomPassword, created.PlayerToken
}

func (w *worldClient) rename(name string) {
	w.t.Helper()
	var reply map[string]any
	if err := w.request(http.MethodPut, "/api/rooms/"+w.roomID+"/settings", map[string]string{"roomName": name}, &reply); err != nil {
		w.t.Fatal(err)
	}
}

// worldPlayer is a player with a connection.
type worldPlayer struct {
	t               *testing.T
	world           *worldClient
	name, id, token string
	ws              *websocket.Conn
	// zone is the map that the player is on, and roomID its room, once the server has said
	zone, roomID string
	// states are those of the objects that the player knows of, by their IDs
	states map[string]map[string]any
}

// join joins the world under a name, connects and waits for the player's hero.
func (w *worldClient) join(name string) *worldPlayer {
	w.t.Helper()
	p, err := w.tryJoin(name)
	if err != nil {
		w.t.Fatal(err)
	}
	p.waitUntil("the player has its hero", func() bool { return p.states[p.id] != nil })
	return p
}

func (w *worldClient) tryJoin(name string) (*worldPlayer, error) {
	var joined server.JoinGameHTTPResponse
	request := server.JoinGameHTTPRequest{PlayerName: name, RoomCode: w.code, RoomPassword: w.password}
	if err := w.request(http.MethodPost, "/api/joinGame", request, &joined); err != nil {
		return nil, err
	}
	ws, resp, err := websocket.DefaultDialer.Dial("ws://"+w.addr+"/ws", nil)
	if err != nil {
		return nil, err
	}
	_ = resp.Body.Close()
	p := &worldPlayer{t: w.t, world: w, name: name, id: joined.PlayerID, token: joined.PlayerToken, ws: ws, states: make(map[string]map[string]any)}
	p.send("RejoinGame", types.RejoinGameRequest{RoomID: joined.RoomID, PlayerID: joined.PlayerID, PlayerToken: joined.PlayerToken})
	return p, nil
}

func (p *worldPlayer) close() { _ = p.ws.Close() }

// send sends a message. If that fails, so does the next read.
func (p *worldPlayer) send(messageType string, payload any) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		p.t.Error(err)
		return
	}
	_ = p.ws.WriteJSON(types.Message{Type: messageType, Payload: encoded})
}

// read waits for the next message and takes it in.
func (p *worldPlayer) read() error {
	var message types.Message
	if err := p.ws.ReadJSON(&message); err != nil {
		return err
	}
	return p.takeIn(message)
}

func (p *worldPlayer) takeIn(message types.Message) error {
	if message.Type == "RejoinGameResponse" {
		var response types.RejoinGameResponse
		if err := json.Unmarshal(message.Payload, &response); err != nil {
			return err
		}
		if !response.Success {
			return fmt.Errorf("%s cannot connect: %s", p.name, response.Error)
		}
		p.zone, p.roomID = response.Zone, response.RoomID
		clear(p.states)
	}
	if message.Type != "GameState" {
		return nil
	}
	var update types.GameUpdate
	if err := json.Unmarshal(message.Payload, &update); err != nil {
		return err
	}
	if update.FullUpdate {
		clear(p.states)
	}
	for id, state := range update.ObjectStates {
		if state == nil {
			delete(p.states, id)
			continue
		}
		if p.states[id] == nil {
			p.states[id] = make(map[string]any)
		}
		maps.Copy(p.states[id], state)
	}
	return nil
}

// exit leaves the world, waits until the name is free, and closes the connection.
func (p *worldPlayer) exit() {
	p.t.Helper()
	defer p.close()
	p.send("ExitGame", types.ExitGameRequest{})
	_ = p.ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		var message types.Message
		if err := p.ws.ReadJSON(&message); err != nil {
			p.t.Fatalf("waiting for the answer to an exit: %v", err)
		}
		if message.Type == "ExitGameResponse" {
			return
		}
	}
}

func (p *worldPlayer) waitUntil(what string, condition func() bool) {
	p.t.Helper()
	_ = p.ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	for !condition() {
		if err := p.read(); err != nil {
			p.t.Fatalf("waiting until %s: %v", what, err)
		}
	}
	_ = p.ws.SetReadDeadline(time.Time{})
}

// zoneStates returns the states of all objects in the zone of the player, who itself gets only those that are near.
func (p *worldPlayer) zoneStates() (map[string]map[string]any, error) {
	var reply server.GetRoomStateResponse
	err := p.world.requestOf(p.token, http.MethodGet, "/api/rooms/"+p.roomID+"/state", nil, &reply)
	return reply.ObjectStates, err
}

// items returns the states of the items that the player knows of.
func (p *worldPlayer) items() map[string]map[string]any {
	items := make(map[string]map[string]any)
	for id, state := range p.states {
		if strings.HasPrefix(id, "item-") {
			items[id] = state
		}
	}
	return items
}
