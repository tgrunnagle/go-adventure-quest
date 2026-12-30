package server

import (
	"context"
	"errors"
	"log"
	"math"
	"sync"
	"time"

	"go-ws-server/pkg/engine"
)

const (
	// DATABASE_TIMEOUT is how long one use of the database may take. A create, and a join that wakes a world,
	// are refused after it
	DATABASE_TIMEOUT = 3 * time.Second
	// DATABASE_CHECK_INTERVAL is the time between two looks whether another server has the database
	DATABASE_CHECK_INTERVAL = 5 * time.Second
	// databaseRetryInterval is the time after a failed write until the next one
	databaseRetryInterval = time.Second
	// databaseLogInterval is the least time between two lines of the log about a database that cannot be used
	databaseLogInterval = time.Minute
)

// worldWrite is a document of a world that waits to be written, or nil to delete the world.
type worldWrite struct {
	revision int64
	document []byte
}

// worldSaver writes the documents of worlds to the store, one after another on a goroutine of its own. Of
// each world only the newest one waits. A write that fails is tried again until it works or a newer document
// takes its place.
type worldSaver struct {
	store engine.WorldStore

	// lock guards the fields below. Its holder takes no other lock and does not wait for the store
	lock    sync.Mutex
	waiting map[string]worldWrite
	// writing is the code of the world that is being written, or empty
	writing string
	// settled is closed, and replaced, whenever a write has ended
	settled chan struct{}
	// loggedAt is when the log last said that the database cannot be used
	loggedAt time.Time

	// added has a value when something was put into waiting
	added chan struct{}
	// taken is closed once another server has the database. Nothing is written from then on
	taken     chan struct{}
	takenOnce sync.Once
	// stopped is closed when the server has shut down
	stopped  chan struct{}
	stopOnce sync.Once
}

func newWorldSaver(store engine.WorldStore) *worldSaver {
	return &worldSaver{
		store:   store,
		waiting: make(map[string]worldWrite),
		settled: make(chan struct{}),
		added:   make(chan struct{}, 1),
		taken:   make(chan struct{}),
		stopped: make(chan struct{}),
	}
}

// put hands on a document to be written, in place of an older one of the world. It does not wait, so the
// holder of any lock may call it.
func (w *worldSaver) put(code string, write worldWrite) {
	w.lock.Lock()
	if write.revision > w.waiting[code].revision {
		w.waiting[code] = write
	}
	w.lock.Unlock()
	select {
	case w.added <- struct{}{}:
	default:
	}
}

// delete deletes a world, also one that the database may have without the server knowing, or may still get. No
// revision is newer than the one of the delete, so no other write of the world follows it.
func (w *worldSaver) delete(code string) {
	w.put(code, worldWrite{revision: math.MaxInt64})
}

// run writes what waits, until the saver stops or another server has the database.
func (w *worldSaver) run() {
	for {
		code, write, found := w.next()
		if !found {
			select {
			case <-w.added:
				continue
			case <-w.stopped:
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
		_, err := w.store.Save(ctx, code, write.revision, write.document)
		cancel()
		w.settle(code, write, err)
		if err == nil {
			continue
		}
		w.noteFailure(err)
		select {
		case <-time.After(databaseRetryInterval):
		case <-w.taken:
			return
		case <-w.stopped:
			return
		}
	}
}

// next takes a document out of those that wait.
func (w *worldSaver) next() (string, worldWrite, bool) {
	w.lock.Lock()
	defer w.lock.Unlock()
	for code, write := range w.waiting {
		delete(w.waiting, code)
		w.writing = code
		return code, write, true
	}
	return "", worldWrite{}, false
}

// settle ends a write. One that failed waits again, unless there is a newer document.
func (w *worldSaver) settle(code string, write worldWrite, err error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	if _, hasNewer := w.waiting[code]; err != nil && !hasNewer {
		w.waiting[code] = write
	}
	w.writing = ""
	close(w.settled)
	w.settled = make(chan struct{})
}

// flush waits until everything that was put for a world is written, or with an empty code for all worlds. It
// reports whether that is so before the context ends.
func (w *worldSaver) flush(ctx context.Context, code string) bool {
	for {
		w.lock.Lock()
		_, isWaiting := w.waiting[code]
		busy := isWaiting || w.writing == code
		if code == "" {
			busy = len(w.waiting) > 0 || w.writing != ""
		}
		settled := w.settled
		w.lock.Unlock()
		if !busy {
			return true
		}
		select {
		case <-settled:
		case <-w.taken:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

// runChecks looks regularly whether another server has taken the database over, also while nothing is
// written.
func (w *worldSaver) runChecks() {
	ticker := time.NewTicker(DATABASE_CHECK_INTERVAL)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
		case <-w.taken:
			return
		case <-w.stopped:
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), DATABASE_TIMEOUT)
		if err := w.store.Check(ctx); err != nil {
			w.noteFailure(err)
		}
		cancel()
	}
}

// noteFailure logs that the database cannot be used, at most once a minute. If another server has it, that is
// for good.
func (w *worldSaver) noteFailure(err error) {
	if errors.Is(err, engine.ErrDatabaseTaken) {
		w.takenOnce.Do(func() {
			log.Printf("Nothing is saved any more: %v", err)
			close(w.taken)
		})
		return
	}
	w.lock.Lock()
	defer w.lock.Unlock()
	if now := time.Now(); now.Sub(w.loggedAt) >= databaseLogInterval {
		w.loggedAt = now
		log.Printf("The database cannot be used now, so worlds are not saved and none can be made or woken: %v", err)
	}
}

// stop ends the goroutines of the saver. What still waits is lost.
func (w *worldSaver) stop() {
	w.stopOnce.Do(func() { close(w.stopped) })
}
