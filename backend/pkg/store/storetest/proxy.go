package storetest

import (
	"io"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"
)

// Proxy passes connections on to a database, until a test cuts them or holds back what clients send.
type Proxy struct {
	// URL is that of the database through the proxy
	URL string

	target   string
	listener net.Listener

	lock  sync.Mutex
	isCut bool
	conns map[*proxied]bool
}

// proxied is one connection of a client through the proxy.
type proxied struct {
	client, database net.Conn
	lock             sync.Mutex
	// held is what the client has sent since isHeld is true
	isHeld bool
	held   []byte
	// left is closed when the client has closed its side
	left chan struct{}
	// done is closed when the database has ended its side
	done chan struct{}
}

// NewProxy starts a proxy in front of a database, which ends with the test.
func NewProxy(t *testing.T, databaseURL string) *Proxy {
	t.Helper()
	through, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{target: through.Host, listener: listener, conns: make(map[*proxied]bool)}
	through.Host = listener.Addr().String()
	p.URL = through.String()
	go p.accept()
	t.Cleanup(func() {
		_ = listener.Close()
		p.Cut()
	})
	return p
}

func (p *Proxy) accept() {
	for {
		client, err := p.listener.Accept()
		if err != nil {
			return
		}
		go p.pass(client)
	}
}

func (p *Proxy) pass(client net.Conn) {
	database, err := net.Dial("tcp", p.target)
	if err != nil {
		_ = client.Close()
		return
	}
	c := &proxied{client: client, database: database, left: make(chan struct{}), done: make(chan struct{})}
	p.lock.Lock()
	if p.isCut {
		c.close()
	}
	p.conns[c] = true
	p.lock.Unlock()

	go func() {
		// To the client, which may be gone while the database still has work of it
		_, _ = io.Copy(client, database)
		_, _ = io.Copy(io.Discard, database)
		_ = client.Close()
		close(c.done)
	}()
	c.toDatabase()
	c.close()
	p.lock.Lock()
	delete(p.conns, c)
	p.lock.Unlock()
}

func (c *proxied) close() {
	_ = c.client.Close()
	_ = c.database.Close()
}

// toDatabase passes on what the client sends, or keeps it while it is held back, until the client closes.
func (c *proxied) toDatabase() {
	buffer := make([]byte, 64<<10)
	for {
		n, err := c.client.Read(buffer)
		if err != nil {
			close(c.left)
		}
		c.lock.Lock()
		isHeld := c.isHeld
		if isHeld {
			c.held = append(c.held, buffer[:n]...)
		} else if _, writeErr := c.database.Write(buffer[:n]); err == nil {
			err = writeErr
		}
		c.lock.Unlock()
		if err != nil {
			if isHeld {
				<-c.done
			}
			return
		}
	}
}

// release sends on what was held back, as the last thing that the database gets, and waits until it is done.
func (c *proxied) release() {
	c.lock.Lock()
	_, _ = c.database.Write(c.held)
	_ = c.database.(*net.TCPConn).CloseWrite()
	c.lock.Unlock()
	<-c.done
}

// AwaitGivenUp waits until the clients of all connections that are held back have closed them. One that gives up first
// asks the database, on another connection, to cancel what it waits for. After a release that could hit the late write.
func (p *Proxy) AwaitGivenUp(t *testing.T) {
	t.Helper()
	p.lock.Lock()
	var held []*proxied
	for c := range p.conns {
		c.lock.Lock()
		if c.isHeld {
			held = append(held, c)
		}
		c.lock.Unlock()
	}
	p.lock.Unlock()
	timeout := time.After(20 * time.Second)
	for _, c := range held {
		select {
		case <-c.left:
		case <-timeout:
			t.Fatal("a client whose connection is held back does not give up")
		}
	}
}

// Cut closes all connections, and new ones at once, until Restore.
func (p *Proxy) Cut() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.isCut = true
	for c := range p.conns {
		c.close()
	}
}

// Restore ends a Cut.
func (p *Proxy) Restore() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.isCut = false
}

// Hold holds back what the clients of the connections that are open now send from here on. The returned
// function reports how many bytes that is so far. release sends them on, also those of a client that has given
// up, ends the connections and waits until the database is done with them.
func (p *Proxy) Hold() (heldBytes func() int, release func()) {
	p.lock.Lock()
	defer p.lock.Unlock()
	var held []*proxied
	for c := range p.conns {
		c.lock.Lock()
		c.isHeld = true
		c.lock.Unlock()
		held = append(held, c)
	}
	heldBytes = func() int {
		total := 0
		for _, c := range held {
			c.lock.Lock()
			total += len(c.held)
			c.lock.Unlock()
		}
		return total
	}
	return heldBytes, func() {
		for _, c := range held {
			c.release()
		}
	}
}
