package db

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Stats is the data fingerprint compared across hosts during a migration: a
// row count per table and the feed cursor, read without writing anything.
func TestStats_Fixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.db")
	database, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := Migrate(database); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []string{
		`INSERT INTO feed_indexer_state (realm_path, last_processed_block, block_hash, updated_at)
		 VALUES ('gno.land/r/samcrew/memba_feed_v1', 561640, 'deadbeef', '2026-08-10T14:28:26Z')`,
		`INSERT INTO quest_completions (address, quest_id, completed_at) VALUES ('g1a', 'connect-wallet', '2026-07-02T00:00:00Z')`,
		`INSERT INTO quest_completions (address, quest_id, completed_at) VALUES ('g1b', 'connect-wallet', '2026-07-02T00:00:00Z')`,
	}
	for _, q := range seed {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := database.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	stats, err := Stats(path)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got := stats.Tables["quest_completions"]; got != 2 {
		t.Fatalf("quest_completions = %d, want 2", got)
	}
	if got := stats.Tables["feed_indexer_state"]; got != 1 {
		t.Fatalf("feed_indexer_state = %d, want 1", got)
	}
	if got, ok := stats.Tables["feed_posts"]; !ok || got != 0 {
		t.Fatalf("feed_posts = %d (present %v), want an empty table listed", got, ok)
	}
	for name := range stats.Tables {
		if len(name) >= 7 && name[:7] == "sqlite_" {
			t.Fatalf("internal table %s listed", name)
		}
	}
	if len(stats.FeedCursor) != 1 {
		t.Fatalf("feed cursor = %+v, want one realm", stats.FeedCursor)
	}
	c := stats.FeedCursor[0]
	if c.RealmPath != "gno.land/r/samcrew/memba_feed_v1" || c.LastProcessedBlock != 561640 || c.BlockHash != "deadbeef" {
		t.Fatalf("feed cursor = %+v", c)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("stats changed the database file")
	}
}

// A missing file is an error, never a new empty database.
func TestStats_MissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.db")
	if _, err := Stats(path); err == nil {
		t.Fatal("stats on a missing file succeeded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stats created %s: %v", path, err)
	}
}

// A database without the feed tables (pre-feed schema) still reports its
// tables, with an empty feed cursor.
func TestStats_NoFeedTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	database, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := database.Exec(`CREATE TABLE multisigs (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	stats, err := Stats(path)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got, ok := stats.Tables["multisigs"]; !ok || got != 0 {
		t.Fatalf("multisigs = %d (present %v)", got, ok)
	}
	if len(stats.FeedCursor) != 0 {
		t.Fatalf("feed cursor = %+v, want none", stats.FeedCursor)
	}
}
