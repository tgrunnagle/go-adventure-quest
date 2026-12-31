// Package storetest gives tests a Postgres database of their own, and a proxy in front of one.
package storetest

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// serverEnvVar names the Postgres server that `task be:test:db` starts: a URL of a user who may create
// databases.
const serverEnvVar = "TEST_DATABASE_URL"

// databaseTests are the names of the tests that `task be:test:db` runs. Keep it the same as in
// test/be-test-db.sh.
var databaseTests = regexp.MustCompile(`^Test(World|Zones|Store|NewServer_Database|RoomCode_NotOfSleepingWorld)`)

// NewDatabase returns the URL of a new, empty database, which goes with the test. Without a server the test is
// skipped, as in `task be:test`.
func NewDatabase(t *testing.T) string {
	t.Helper()
	if !databaseTests.MatchString(t.Name()) {
		t.Fatalf("task be:test:db does not run %s: its name has to match %v", t.Name(), databaseTests)
	}
	server := os.Getenv(serverEnvVar)
	if server == "" {
		t.Skipf("needs a database: run task be:test:db, which sets %s", serverEnvVar)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	Exec(t, server, "CREATE DATABASE "+name)
	t.Cleanup(func() { Exec(t, server, "DROP DATABASE "+name+" WITH (FORCE)") })
	database, err := url.Parse(server)
	if err != nil {
		t.Fatal(err)
	}
	database.Path = "/" + name
	return database.String()
}

// Exec runs a statement on a database, over a connection of its own.
func Exec(t *testing.T, databaseURL, statement string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec(ctx, databaseURL, statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func exec(ctx context.Context, databaseURL, statement string) error {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to the database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, statement)
	return err
}
