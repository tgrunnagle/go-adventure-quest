// Package store keeps worlds in Postgres. It alone has SQL.
//
// One server uses a database at a time: the one that started last. It writes a new number into the database
// at its start, and each write names the number of the server that makes it, so that nothing of an older
// server arrives after that.
package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"

	"go-ws-server/pkg/engine"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DatabaseURLEnvVar is the environment variable with the URL of the database. Without it nothing is saved.
const DatabaseURLEnvVar = "DATABASE_URL"

// OpenTimeout is how long a server waits at its start for the database.
const OpenTimeout = 30 * time.Second

const (
	// attemptTimeout is how long one attempt to open the database may take, and retryInterval the time
	// between two
	attemptTimeout = 10 * time.Second
	retryInterval  = 500 * time.Millisecond
	// connectTimeout is how long it may take to connect, and pingTimeout to find out that a connection that
	// was idle is dead
	connectTimeout = 3 * time.Second
	pingTimeout    = time.Second
	maxConnections = 8
	// migrationLock is the key of the advisory lock that one server at a time holds while it opens the
	// database
	migrationLock = 7204938801
)

// migrations bring the tables from each version to the next: the first one makes those of version 1. Only
// add to them.
var migrations = []string{
	// server has one row: the version of the tables, and the number of the server that has the database.
	// A world without a document is deleted. Its row holds off a late write until the next server starts.
	// The type is json and not jsonb, which refuses the character 0 that a name can have.
	`CREATE TABLE server (
		only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
		version integer NOT NULL,
		number bigint NOT NULL
	);
	INSERT INTO server (version, number) VALUES (0, 0);
	CREATE TABLE worlds (
		code text PRIMARY KEY,
		revision bigint NOT NULL,
		document json
	);`,
	// Version 2 has the same tables. Its worlds may say whose account a hero is of, which a server of version 1
	// cannot read, so it must not start.
	`SELECT 1`,
}

// errNewerVersion is the refusal of a database that a newer server has used.
var errNewerVersion = errors.New("its tables are of a newer version than this server knows")

// Store is an engine.WorldStore on Postgres.
type Store struct {
	pool *pgxpool.Pool
	// number is that of this server in the database
	number int64
	codes  []string
}

var _ engine.WorldStore = (*Store)(nil)

// Open connects to the database, brings its tables up to date and takes it over from the server that had it.
// It waits up to timeout for the database to be there. No error holds the URL or a part of it.
func Open(ctx context.Context, url string, timeout time.Duration) (*Store, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The error quotes the URL
		return nil, errors.New("the URL of the database is not valid")
	}
	config.MaxConns = maxConnections
	config.PingTimeout = pingTimeout
	config.ConnConfig.ConnectTimeout = connectTimeout
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("the settings in the URL of the database are not valid")
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	s := &Store{pool: pool}
	for {
		err := s.takeOver(ctx)
		if err == nil {
			return s, nil
		}
		if errors.Is(err, errNewerVersion) {
			pool.Close()
			return nil, fmt.Errorf("the database cannot be used: %w", errNewerVersion)
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf("the database was not there after %v: %w", timeout, withoutAddress(err))
		case <-time.After(retryInterval):
		}
	}
}

// takeOver brings the tables up to date, gives this server its number and reads the codes, all in one
// transaction. Its errors may hold the address of the database.
func (s *Store) takeOver(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(migrationLock)); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('server') IS NOT NULL`).Scan(&exists); err != nil {
			return err
		}
		version := 0
		if exists {
			if err := tx.QueryRow(ctx, `SELECT version FROM server`).Scan(&version); err != nil {
				return err
			}
		}
		if version > len(migrations) {
			return errNewerVersion
		}
		for _, migration := range migrations[version:] {
			if _, err := tx.Exec(ctx, migration); err != nil {
				return err
			}
		}
		// This waits for the writes of the server before, and refuses those that come later
		if err := tx.QueryRow(ctx, `UPDATE server SET version = $1, number = number + 1 RETURNING number`, len(migrations)).Scan(&s.number); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM worlds WHERE document IS NULL`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT code FROM worlds`)
		if err != nil {
			return err
		}
		s.codes, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
}

// Close closes the connections to the database.
func (s *Store) Close() {
	s.pool.Close()
}

// Codes returns the codes that worlds had when the store was opened.
func (s *Store) Codes() []string {
	return s.codes
}

// Load returns the document of a world and its revision, or nil if there is no such world.
func (s *Store) Load(ctx context.Context, code string) ([]byte, int64, error) {
	var number int64
	var document *string
	var revision *int64
	err := s.pool.QueryRow(ctx, `
		SELECT server.number, worlds.document::text, worlds.revision
		FROM server LEFT JOIN worlds ON worlds.code = $1 AND worlds.document IS NOT NULL`,
		code).Scan(&number, &document, &revision)
	if err != nil {
		return nil, 0, withoutAddress(err)
	}
	if number != s.number {
		return nil, 0, engine.ErrDatabaseTaken
	}
	if document == nil {
		return nil, 0, nil
	}
	return []byte(*document), *revision, nil
}

// Save writes a document, unless the world has one of this revision or a newer one, and reports whether it
// did. With nil it deletes the world.
func (s *Store) Save(ctx context.Context, code string, revision int64, document []byte) (bool, error) {
	var text *string
	if document != nil {
		text = new(string)
		*text = string(document)
	}
	var owns, saved bool
	// One statement, so that a write that arrives after its connection broke is refused by the same rules.
	// The share lock lets the next server take over only before or after the write
	err := s.pool.QueryRow(ctx, `
		WITH owner AS (
			SELECT number FROM server WHERE number = $1 FOR SHARE
		), written AS (
			INSERT INTO worlds (code, revision, document) SELECT $2::text, $3::bigint, $4::json FROM owner
			ON CONFLICT (code) DO UPDATE SET revision = EXCLUDED.revision, document = EXCLUDED.document
			WHERE worlds.revision < EXCLUDED.revision
			RETURNING code
		)
		SELECT EXISTS (SELECT FROM owner), EXISTS (SELECT FROM written)`,
		s.number, code, revision, text).Scan(&owns, &saved)
	if err != nil {
		return false, withoutAddress(err)
	}
	if !owns {
		return false, engine.ErrDatabaseTaken
	}
	return saved, nil
}

// Check returns engine.ErrDatabaseTaken if another server has taken the database over.
func (s *Store) Check(ctx context.Context) error {
	var number int64
	if err := s.pool.QueryRow(ctx, `SELECT number FROM server`).Scan(&number); err != nil {
		return withoutAddress(err)
	}
	if number != s.number {
		return engine.ErrDatabaseTaken
	}
	return nil
}

// windowsConnectionRefused is what Windows has for ECONNREFUSED (WSAECONNREFUSED).
const windowsConnectionRefused = syscall.Errno(10061)

// withoutAddress returns an error that says what kind of failure err is. The errors of pgx name the host, the
// user and the database, and may quote more.
func withoutAddress(err error) error {
	var refused *pgconn.PgError
	var dns *net.DNSError
	var timeout net.Error
	switch {
	case errors.As(err, &refused):
		return fmt.Errorf("the database answered with the error %s", refused.Code)
	case errors.As(err, &dns):
		return errors.New("the host of the database is not known")
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, windowsConnectionRefused):
		return errors.New("the database refused the connection")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return errors.New("the database did not answer in time")
	default:
		return errors.New("the connection to the database failed")
	}
}
