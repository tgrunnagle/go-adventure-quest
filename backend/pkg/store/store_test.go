package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/store/storetest"
)

func open(t *testing.T, url string) *Store {
	t.Helper()
	s, err := Open(t.Context(), url, OpenTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func save(t *testing.T, s *Store, code string, revision int64, document string, want bool) {
	t.Helper()
	var bytes []byte
	if document != "" {
		bytes = []byte(document)
	}
	if saved, err := s.Save(t.Context(), code, revision, bytes); err != nil || saved != want {
		t.Errorf("Save of revision %d = %v, %v, want %v", revision, saved, err, want)
	}
}

func assertHas(t *testing.T, s *Store, code, document string, revision int64) {
	t.Helper()
	got, gotRevision, err := s.Load(t.Context(), code)
	if err != nil || string(got) != document || gotRevision != revision {
		t.Errorf("Load(%s) = %s of revision %d, %v, want %s of %d", code, got, gotRevision, err, document, revision)
	}
}

func TestStore_KeepsTheNewestRevision(t *testing.T) {
	t.Parallel()
	url := storetest.NewDatabase(t)
	s := open(t, url)
	if codes := s.Codes(); len(codes) != 0 {
		t.Errorf("a new database has the codes %q", codes)
	}
	assertHas(t, s, "AAAA", "", 0)
	// The text comes back as it was, also with the character 0, which jsonb refuses
	const second = `{"b": 1, "a":"\u0000"}`
	save(t, s, "AAAA", 2, second, true)
	save(t, s, "AAAA", 1, `{}`, false)
	save(t, s, "AAAA", 2, `{}`, false)
	assertHas(t, s, "AAAA", second, 2)
	save(t, s, "AAAA", 3, `[]`, true)

	// A world that is deleted before it was written stays deleted
	save(t, s, "BBBB", 9, "", true)
	save(t, s, "BBBB", 1, `{}`, false)
	assertHas(t, s, "BBBB", "", 0)

	next := open(t, url)
	if codes := next.Codes(); !slices.Equal(codes, []string{"AAAA"}) {
		t.Errorf("the next server finds the codes %q, want only AAAA", codes)
	}
	assertHas(t, next, "AAAA", `[]`, 3)
	save(t, next, "BBBB", 1, `{}`, true)
}

func TestStore_ServersStartingAtOnce_OneOwns(t *testing.T) {
	t.Parallel()
	url := storetest.NewDatabase(t)
	const servers = 5
	opened := make(chan *Store, servers)
	for range servers {
		go func() {
			s, err := Open(context.Background(), url, OpenTimeout)
			if err != nil {
				t.Errorf("Open: %v", err)
			}
			opened <- s
		}()
	}
	var stores []*Store
	for range servers {
		if s := <-opened; s != nil {
			t.Cleanup(s.Close)
			stores = append(stores, s)
		}
	}
	owners := 0
	for _, s := range stores {
		if err := s.Check(t.Context()); err == nil {
			owners++
		} else if !errors.Is(err, engine.ErrDatabaseTaken) {
			t.Errorf("Check: %v", err)
		}
	}
	if len(stores) != servers || owners != 1 {
		t.Errorf("%d of %d servers started and %d own the database, want all and 1", len(stores), servers, owners)
	}
}

// AC2.5: a server that was replaced is told so by whatever it asks for, and changes nothing.
func TestStore_Replaced_IsRefused(t *testing.T) {
	t.Parallel()
	url := storetest.NewDatabase(t)
	first := open(t, url)
	save(t, first, "AAAA", 1, `"kept"`, true)
	second := open(t, url)
	if saved, err := first.Save(t.Context(), "AAAA", 2, []byte(`"lost"`)); saved || !errors.Is(err, engine.ErrDatabaseTaken) {
		t.Errorf("Save = %v, %v, want %v", saved, err, engine.ErrDatabaseTaken)
	}
	if document, _, err := first.Load(t.Context(), "AAAA"); document != nil || !errors.Is(err, engine.ErrDatabaseTaken) {
		t.Errorf("Load = %s, %v, want %v", document, err, engine.ErrDatabaseTaken)
	}
	assertHas(t, second, "AAAA", `"kept"`, 1)
}

// AC2.5, the late write: one that was under way when its connection broke, and arrives after a newer one,
// changes nothing. Without a newer one it does arrive.
func TestStore_LateWrite(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		// before is what happens before the write arrives
		before       func(t *testing.T, url string, s *Store)
		wantDocument string
		wantRevision int64
	}{
		{"alone", func(*testing.T, string, *Store) {}, `"late"`, 3},
		{"after a newer one", func(t *testing.T, _ string, s *Store) { save(t, s, "AAAA", 4, `"newer"`, true) }, `"newer"`, 4},
		{"after the world was deleted", func(t *testing.T, _ string, s *Store) { save(t, s, "AAAA", 4, "", true) }, "", 0},
		{"after another server started", func(t *testing.T, url string, _ *Store) { open(t, url) }, `"second"`, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			url := storetest.NewDatabase(t)
			proxy := storetest.NewProxy(t, url)
			s := open(t, proxy.URL)
			// The second one uses the statement that the first one has prepared, so the late one is a single message
			save(t, s, "AAAA", 1, `"first"`, true)
			save(t, s, "AAAA", 2, `"second"`, true)

			held, release := proxy.Hold()
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()
			if saved, err := s.Save(ctx, "AAAA", 3, []byte(`"late"`)); err == nil {
				t.Fatalf("a write that the database did not get returned %v", saved)
			}
			if held() == 0 {
				t.Fatal("the proxy holds nothing back")
			}
			proxy.AwaitGivenUp(t)
			tt.before(t, url, s)
			release()

			assertHas(t, open(t, url), "AAAA", tt.wantDocument, tt.wantRevision)
		})
	}
}

func TestStore_Errors_HaveNoAddress(t *testing.T) {
	t.Parallel()
	proxy := storetest.NewProxy(t, storetest.NewDatabase(t))
	s := open(t, proxy.URL)
	proxy.Cut()
	_, saveErr := s.Save(t.Context(), "AAAA", 1, []byte(`{}`))
	_, _, loadErr := s.Load(t.Context(), "AAAA")
	for _, err := range []error{saveErr, loadErr, s.Check(t.Context())} {
		if err == nil || errors.Is(err, engine.ErrDatabaseTaken) {
			t.Errorf("without its database the store returns %v", err)
		} else if text := err.Error(); strings.Contains(text, "127.0.0.1") || strings.Contains(text, "postgres") || strings.Contains(text, "test_") {
			t.Errorf("the error %q has a part of the URL", text)
		}
	}
	proxy.Restore()
	save(t, s, "AAAA", 1, `{}`, true)
}

// AC1.8: a database of version 1 keeps its worlds, and says that it is of version 2, which a server that knows only
// version 1 refuses (see TestNewServer_DatabaseRefused).
func TestStore_Version1_IsUpgraded(t *testing.T) {
	t.Parallel()
	url := storetest.NewDatabase(t)
	storetest.Exec(t, url, migrations[0])
	storetest.Exec(t, url, `UPDATE server SET version = 1, number = 7`)
	storetest.Exec(t, url, `INSERT INTO worlds VALUES ('AAAA', 3, '{"a": 1}')`)

	s := open(t, url)
	assertHas(t, s, "AAAA", `{"a": 1}`, 3)
	if codes := s.Codes(); !slices.Equal(codes, []string{"AAAA"}) {
		t.Errorf("the upgraded database has the codes %q, want AAAA", codes)
	}
	var version int
	if err := s.pool.QueryRow(t.Context(), `SELECT version FROM server`).Scan(&version); err != nil || version != 2 {
		t.Errorf("the tables are of version %d, %v, want 2", version, err)
	}
}
