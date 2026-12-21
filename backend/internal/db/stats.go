package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// statsTimeout bounds the read transaction: on a live WAL database an open
// reader holds back checkpoints, so a slow run must end instead of stalling
// Litestream's checkpoints.
const statsTimeout = 60 * time.Second

// StatsReport is a coarse data fingerprint of a database: the row count of
// every table and the feed tailer's cursor. It holds no row content, so it can
// be printed and compared across hosts (for example before and after a restore
// or a move). Equal reports show no table lost or truncated and the feed at the
// same block; they do not prove every row is identical.
type StatsReport struct {
	Tables     map[string]int64 `json:"tables"`
	FeedCursor []FeedCursor     `json:"feed_cursor"`
}

// FeedCursor is one row of feed_indexer_state: the last block the feed tailer
// processed for a realm.
type FeedCursor struct {
	RealmPath          string `json:"realm_path"`
	LastProcessedBlock int64  `json:"last_processed_block"`
	BlockHash          string `json:"block_hash,omitempty"`
}

// Stats reads the StatsReport of the database at path. It opens the file
// read-only (mode=ro, query_only) and reads every count in one transaction,
// so the counts come from one snapshot and no row or page is written. As with
// any WAL reader, SQLite may create the -shm and an empty -wal file next to a
// database that has none; the database file itself is left byte for byte.
// On a truly read-only mount (a read-only volume or snapshot) of a WAL
// database with no -shm file, SQLite cannot create it and the open fails
// with SQLITE_CANTOPEN: run it where the directory is writable, or copy the
// files first. statsTimeout is the deadline of the SQL context every query
// runs under.
// Invoked via `memba db-stats` because the runtime image ships no sqlite3 CLI.
// The file must exist: SQLite would otherwise create an empty database.
func Stats(path string) (StatsReport, error) {
	if _, err := os.Stat(path); err != nil {
		return StatsReport{}, fmt.Errorf("db stats: %w", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return StatsReport{}, fmt.Errorf("db stats path: %w", err)
	}
	uri := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}
	database, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return StatsReport{}, fmt.Errorf("db stats open: %w", err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), statsTimeout)
	defer cancel()
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return StatsReport{}, fmt.Errorf("db stats begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`)
	if err != nil {
		return StatsReport{}, fmt.Errorf("db stats list tables: %w", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return StatsReport{}, fmt.Errorf("db stats list tables: %w", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Close(); err != nil {
		return StatsReport{}, fmt.Errorf("db stats list tables: %w", err)
	}
	if err := rows.Err(); err != nil {
		return StatsReport{}, fmt.Errorf("db stats list tables: %w", err)
	}

	stats := StatsReport{Tables: make(map[string]int64, len(tables)), FeedCursor: []FeedCursor{}}
	hasFeed := false
	for _, table := range tables {
		// Table names come from sqlite_master; quoted as identifiers.
		var n int64
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM "`+strings.ReplaceAll(table, `"`, `""`)+`"`).Scan(&n); err != nil {
			return StatsReport{}, fmt.Errorf("db stats count %s: %w", table, err)
		}
		stats.Tables[table] = n
		if table == "feed_indexer_state" {
			hasFeed = true
		}
	}
	if !hasFeed {
		return stats, nil
	}

	cursor, err := tx.QueryContext(ctx, `SELECT realm_path, last_processed_block, COALESCE(block_hash, '') FROM feed_indexer_state ORDER BY realm_path`)
	if err != nil {
		return StatsReport{}, fmt.Errorf("db stats feed cursor: %w", err)
	}
	defer func() { _ = cursor.Close() }()
	for cursor.Next() {
		var c FeedCursor
		if err := cursor.Scan(&c.RealmPath, &c.LastProcessedBlock, &c.BlockHash); err != nil {
			return StatsReport{}, fmt.Errorf("db stats feed cursor: %w", err)
		}
		stats.FeedCursor = append(stats.FeedCursor, c)
	}
	if err := cursor.Err(); err != nil {
		return StatsReport{}, fmt.Errorf("db stats feed cursor: %w", err)
	}
	return stats, nil
}
