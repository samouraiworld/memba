package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runMainEnv makes the test binary run main() instead of the tests, so a test
// can watch the real startup from outside the process.
const runMainEnv = "MEMBA_TEST_RUN_MAIN"

// A production configuration error (productionConfigErrors) stops startup
// before the database is opened or migrated: the database file is left as it
// was found (here: not created at all).
func TestProductionConfigErrorExitsBeforeDatabase(t *testing.T) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		return
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memba.db")

	// Bounded: if the check ever stops exiting, main() would serve forever.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProductionConfigErrorExitsBeforeDatabase$")
	// Later entries win over the inherited ones: production mode off Fly with
	// no ED25519_SEED is a startup error.
	cmd.Env = append(os.Environ(),
		runMainEnv+"=1",
		"DB_PATH="+dbPath,
		"MEMBA_ENV=production",
		"FLY_APP_NAME=",
		"ED25519_SEED=",
		"PORT=0",
	)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("startup: want exit status 1, got %v\n%s", err, out)
	}
	// The exit comes from the production check, not from another early error.
	if !strings.Contains(string(out), "production config error") || !strings.Contains(string(out), "ED25519_SEED") {
		t.Fatalf("startup: want the ED25519_SEED production config error, got:\n%s", out)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("startup touched the database directory: %v\n%s", entries, out)
	}
}
