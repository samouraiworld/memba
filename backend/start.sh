#!/bin/sh
set -e

DB=${DB_PATH:-/data/memba.db}
export DB_PATH="$DB"
MEMBA_BIN=${MEMBA_BIN:-./memba}
LITESTREAM_BIN=${LITESTREAM_BIN:-litestream}
LITESTREAM_CONFIG=${LITESTREAM_CONFIG:-/etc/litestream.yml}

# Both cleanup and the quarantine check need to enumerate the volume.
if [ ! -r "$(dirname "$DB")" ]; then
    echo "Cannot inspect database directory for $DB" >&2
    exit 1
fi

# A restore interrupted at any point before rename is disposable.
rm -f "${DB}.restore.tmp"*
if [ -L "$DB" ] || { [ -e "$DB" ] && [ ! -f "$DB" ]; }; then
    echo "Expected a regular database file at $DB" >&2
    exit 1
fi

if [ -f "$DB" ]; then
    if "$MEMBA_BIN" integrity-check; then
        echo "Database passes integrity check"
    else
        TS=$(date -u +%Y%m%d_%H%M%S)
        quarantine="${DB}.corrupt-${TS}"
        while [ -e "$quarantine" ]; do quarantine="${quarantine}.again"; done
        echo "Database failed integrity check. Quarantining $DB to $quarantine before restore." >&2
        # Move the DB first so even an interruption here leaves a quarantine marker.
        mv "$DB" "$quarantine"
        for suffix in -wal -shm -journal; do
            if [ -e "${DB}${suffix}" ]; then mv "${DB}${suffix}" "${quarantine}${suffix}"; fi
        done
    fi
fi

if [ ! -f "$DB" ]; then
    TMP="${DB}.restore.tmp.$$"
    allow_empty=false
    case "${MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP:-}" in
        1|true)
            set -- "${DB}.corrupt-"*
            if [ ! -e "$1" ]; then allow_empty=true; fi
            ;;
    esac

    set -- restore
    if [ "$allow_empty" = true ]; then set -- "$@" -if-replica-exists; fi
    echo "Restoring $DB from replica into $TMP"
    "$LITESTREAM_BIN" "$@" -config "$LITESTREAM_CONFIG" -o "$TMP" "$DB"

    if [ -L "$TMP" ]; then
        echo "Unexpected symlink at restore destination $TMP" >&2
        exit 1
    elif [ -f "$TMP" ]; then
        # Only the main file is renamed. Never validate against unmerged pages.
        if [ -s "${TMP}-wal" ] || [ -s "${TMP}-journal" ]; then
            echo "Restore left unmerged SQLite sidecars at $TMP" >&2
            exit 1
        fi
        DB_PATH="$TMP" "$MEMBA_BIN" integrity-check --require-schema
        rm -f "${DB}-wal" "${DB}-shm" "${DB}-journal"
        mv "$TMP" "$DB"
        rm -f "${TMP}-wal" "${TMP}-shm" "${TMP}-journal"
    elif [ "$allow_empty" = true ] && [ ! -e "$TMP" ]; then
        echo "No replica found. Explicit empty database bootstrap enabled."
        rm -f "${DB}-wal" "${DB}-shm" "${DB}-journal"
    else
        echo "Replica restore produced no database at $TMP" >&2
        exit 1
    fi
fi

# ── BARRICADE attester key ──────────────────────────────────────────────────
# Import the dedicated low-privilege attester key into the ephemeral gnokey
# keyring (HOME = /home/memba, set in the Dockerfile — the same home the Go
# broadcaster resolves), then DROP the mnemonic from the environment so the
# long-lived app process never inherits it. Runs BEFORE the app so the key is
# present before the day-close batcher's first cycle. Idempotent across restarts
# via --force. Only when the attester is enabled + the secret is present; a
# failure just logs and lets the attester self-disable (never blocks boot).
if [ "${MEMBA_ARCADE_ATTESTER_ENABLED:-}" = "1" ] || [ "${MEMBA_ARCADE_ATTESTER_ENABLED:-}" = "true" ]; then
    if [ -n "${ARCADE_ATTESTER_MNEMONIC:-}" ] && command -v gnokey >/dev/null 2>&1; then
        KEY="${MEMBA_ARCADE_ATTESTER_KEY:-arcade-attester}"
        PW="${MEMBA_ARCADE_KEYRING_PW:-arcade}"
        # mnemonic on line 1, then the password twice (confirm) — fed on stdin, so
        # it is never in argv / ps / logs.
        if printf '%s\n%s\n%s\n' "$ARCADE_ATTESTER_MNEMONIC" "$PW" "$PW" \
            | gnokey add -recover -insecure-password-stdin --force "$KEY" >/dev/null 2>&1; then
            echo "arcade attester key '$KEY' imported into the keyring"
        else
            echo "WARNING: arcade attester key import failed — the attester will self-disable"
        fi
        unset ARCADE_ATTESTER_MNEMONIC
    else
        echo "WARNING: MEMBA_ARCADE_ATTESTER_ENABLED set but ARCADE_ATTESTER_MNEMONIC/gnokey missing — attester will self-disable"
    fi
fi

# Belt-and-suspenders: drop the attester mnemonic from the environment
# UNCONDITIONALLY here (not only on the import path) so it can never be inherited
# by the long-lived litestream/app process — e.g. when the secret is set but the
# attester is disabled, or gnokey is absent. The app never reads it.
unset ARCADE_ATTESTER_MNEMONIC

# Litestream owns WAL checkpointing from here on; the app must not checkpoint
# (see litestreamManaged in cmd/memba/main.go).
export LITESTREAM_MANAGED=1

# Run litestream with your app as the subprocess.
exec "$LITESTREAM_BIN" replicate -exec "$MEMBA_BIN" -config "$LITESTREAM_CONFIG"
