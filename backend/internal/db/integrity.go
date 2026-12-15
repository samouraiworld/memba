package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// IntegrityCheck runs SQLite's PRAGMA integrity_check against the database at
// path and returns an error unless it reports exactly "ok".
//
// Used by the container entrypoint (start.sh → `memba integrity-check`) BEFORE
// Litestream starts replicating: a present-but-corrupt /data/memba.db used to
// be trusted as-is ("Database already exists, skipping restore") and its
// corruption replicated forward into the S3 replica, aging out the last good
// snapshot within the retention window. The file must exist — SQLite would
// otherwise CREATE an empty database and report it healthy.
func IntegrityCheck(path string, requireSchema bool) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}

	// mode=ro so the check can never create or mutate anything.
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("integrity check path: %w", err)
	}
	uri := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro"}
	database, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return fmt.Errorf("integrity check open: %w", err)
	}
	defer func() { _ = database.Close() }()
	database.SetMaxOpenConns(1)

	var result string
	if err := database.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("integrity check failed: %s", result)
	}
	if requireSchema {
		// These four tables have existed since migration 001_initial.sql.
		var count int
		if err := database.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table'
			AND name IN ('multisigs', 'user_multisigs', 'transactions', 'signatures')`).Scan(&count); err != nil {
			return fmt.Errorf("check core tables: %w", err)
		}
		if count != 4 {
			return fmt.Errorf("restored database has %d of 4 core Memba tables", count)
		}
	}
	return nil
}
