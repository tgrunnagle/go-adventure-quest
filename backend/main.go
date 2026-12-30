package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/server"
	"go-ws-server/pkg/login"
	"go-ws-server/pkg/quest"
	"go-ws-server/pkg/siemexport"
	"go-ws-server/pkg/store"
)

// port is the port the server listens on, and its peers too.
const port = "4000"

func main() {
	srv, err := newServer(os.Getenv)
	if err != nil {
		log.Fatal("The server does not start: ", err)
	}

	httpServers, err := listen(newHTTPServers(srv))
	if err != nil {
		log.Fatal("The server does not start: ", err)
	}

	stopSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(stopSignal, srv, httpServers); err != nil {
		log.Fatal("The server stops: ", err)
	}
}

// shutdownTimeout bounds how long the server writes what waits to be saved before it ends. Docker kills a
// container 10 s after it asked it to stop.
const shutdownTimeout = 5 * time.Second

// listeningServer is an HTTP server with the listener that it is to serve on.
type listeningServer struct {
	*http.Server
	listener net.Listener
}

// listen makes HTTP servers listen on their addresses.
func listen(httpServers []*http.Server) ([]listeningServer, error) {
	var listening []listeningServer
	for _, httpServer := range httpServers {
		listener, err := net.Listen("tcp", httpServer.Addr)
		if err != nil {
			for _, other := range listening {
				_ = other.listener.Close()
			}
			return nil, fmt.Errorf("listen on %s: %w", httpServer.Addr, err)
		}
		listening = append(listening, listeningServer{httpServer, listener})
	}
	return listening, nil
}

// serve runs the HTTP servers of srv until stopSignal ends, and then saves the worlds. It returns an error if
// something else stops the server, or if not everything could be saved.
func serve(stopSignal context.Context, srv *server.Server, httpServers []listeningServer) error {
	failed := make(chan error, len(httpServers))
	for _, httpServer := range httpServers {
		log.Printf("Starting server on %s", httpServer.listener.Addr())
		go func() {
			failed <- fmt.Errorf("serve on %s: %w", httpServer.Addr, httpServer.Serve(httpServer.listener))
		}()
	}
	srv.StartDirectoryRounds(context.Background())

	select {
	case err := <-failed:
		return err
	case <-srv.DatabaseTaken():
		// It would only play on what nobody will see again
		return engine.ErrDatabaseTaken
	case <-stopSignal.Done():
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if !srv.Shutdown(ctx) {
		return fmt.Errorf("not every world could be saved within %v", shutdownTimeout)
	}
	log.Print("The server stops: it was asked to")
	return nil
}

// newHTTPServers returns the HTTP servers that serve srv: the one that clients use, and with
// peers one more that only the peers use.
func newHTTPServers(srv *server.Server) []*http.Server {
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	servers := []*http.Server{newHTTPServer(":"+port, mux)}
	if srv.HasPeers() {
		internalMux := http.NewServeMux()
		srv.RegisterInternalRoutes(internalMux)
		servers = append(servers, newHTTPServer(":"+server.RoomDirectoryPort, internalMux))
	}
	return servers
}

// newServer returns the game server that the environment variables read by getenv ask for.
func newServer(getenv func(string) string) (*server.Server, error) {
	trainingStepAPIEnabled := getenv(server.TrainingStepAPIEnvVar) == "true"
	checker, err := login.FromEnvironment(getenv)
	if err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	if checker != nil && trainingStepAPIEnabled {
		return nil, fmt.Errorf("%s=true needs %s=true: nothing that trains can sign in", server.TrainingStepAPIEnvVar, login.DisabledEnvVar)
	}
	limitOptions, err := server.ClientLimitOptions(getenv(server.RateLimitProxyHopsEnvVar))
	if err != nil {
		return nil, fmt.Errorf("client limits: %w", err)
	}
	options := append([]server.ServerOption{
		server.WithTrainingStepAPI(trainingStepAPIEnabled),
		server.WithPeers(getenv(server.PeersHostEnvVar), port),
	}, limitOptions...)
	if checker == nil {
		log.Printf("Login is off (%s=true): everybody who reaches the server can play, under any name", login.DisabledEnvVar)
	} else {
		log.Printf("Login is required, with the provider at %s", getenv(login.IssuerEnvVar))
		options = append(options, server.WithLogin(checker))
	}
	if databaseURL := getenv(store.DatabaseURLEnvVar); databaseURL == "" {
		log.Printf("Nothing is saved: %s is not set, so a game ends with its room", store.DatabaseURLEnvVar)
	} else {
		if getenv(server.PeersHostEnvVar) != "" {
			return nil, fmt.Errorf("%s and %s cannot both be set: one server at a time uses a database", store.DatabaseURLEnvVar, server.PeersHostEnvVar)
		}
		worlds, err := store.Open(context.Background(), databaseURL, store.OpenTimeout)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", store.DatabaseURLEnvVar, err)
		}
		options = append(options, server.WithWorldStore(worlds))
	}
	options = append(options, siemexport.ServerOptions(getenv(siemexport.EndpointEnvVar))...)
	srv := server.NewServer(quest.Quest{}, options...)
	if trainingStepAPIEnabled {
		log.Printf("Training step API enabled (%s=true): stepped and accelerated rooms and POST /api/training/step are available, and the limit of %d rooms is off", server.TrainingStepAPIEnvVar, server.MaxRooms)
	}
	return srv, nil
}

// readHeaderTimeout bounds how long a client may take to send its request headers.
const readHeaderTimeout = 10 * time.Second

// newHTTPServer returns the server main runs, listening on addr and serving h.
//
// Only ReadHeaderTimeout is set, so a client that sends its headers slowly cannot hold a
// connection open. ReadTimeout, WriteTimeout and IdleTimeout stay at zero: with ReadTimeout
// at zero net/http clears the read deadline once the headers are read, and the WebSocket
// upgrade clears deadlines after the hijack, so long-lived /ws connections are not cut.
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
	}
}
