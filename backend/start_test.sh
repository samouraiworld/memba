#!/bin/sh
# Exercise the entrypoint on disposable volumes, with scripted replica outcomes.
set -eu
entrypoint=$(dirname "$0")/start.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' 0
export MEMBA_BIN="$work/memba" LITESTREAM_BIN="$work/litestream" LITESTREAM_CONFIG="$work/test.yml"
export MEMBA_ARCADE_ATTESTER_ENABLED=false
unset MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP

cat >"$MEMBA_BIN" <<'STUB'
#!/bin/sh
set -eu
[ "$1" = integrity-check ]
case "$DB_PATH" in
    "$volume/memba.db") [ "$#" = 1 ] ;;
    "$volume/memba.db.restore.tmp."*)
        [ "$#" = 2 ] && [ "$2" = --require-schema ] || exit 1
        [ ! -e "$volume/memba.db" ]
        echo verified >> "$trace"
        ;;
    *) exit 1 ;;
esac
[ "$(cat "$DB_PATH")" = healthy ]
STUB

cat >"$LITESTREAM_BIN" <<'STUB'
#!/bin/sh
set -eu
case "$1" in
    restore)
        shift
        mode=strict
        if [ "$1" = -if-replica-exists ]; then mode=optional; shift; fi
        [ "$#" = 5 ] && [ "$1" = -config ] && [ "$2" = "$LITESTREAM_CONFIG" ] &&
            [ "$3" = -o ] && [ "$5" = "$DB_PATH" ] || exit 2
        tmp=$4
        case "$tmp" in "$DB_PATH.restore.tmp."*) ;; *) exit 2 ;; esac
        [ ! -e "$DB_PATH" ] && [ ! -e "$tmp" ] || exit 2
        echo "$mode" >> "$trace"
        case "$replica" in
            offline) echo partial > "$tmp"; exit 1 ;;
            absent) [ "$mode" = optional ] ;;
            no-output) exit 0 ;;
            healthy|invalid) echo "$replica" > "$tmp" ;;
            *) exit 2 ;;
        esac
        ;;
    replicate)
        [ "$#" = 5 ] && [ "$2" = -exec ] && [ "$3" = "$MEMBA_BIN" ] &&
            [ "$4" = -config ] && [ "$5" = "$LITESTREAM_CONFIG" ] || exit 2
        [ "$LITESTREAM_MANAGED" = 1 ] && [ "$DB_PATH" = "$volume/memba.db" ] || exit 2
        [ ! -e "$DB_PATH-wal" ] && [ ! -e "$DB_PATH-shm" ] || exit 2
        if [ -e "$DB_PATH" ]; then cat "$DB_PATH" >> "$trace"; else echo empty >> "$trace"; fi
        ;;
    *) exit 2 ;;
esac
STUB
chmod +x "$MEMBA_BIN" "$LITESTREAM_BIN"

new_volume() {
    volume="$work/$1"
    mkdir "$volume"
    DB_PATH="$volume/memba.db"
    trace="$volume/trace"
    export volume DB_PATH trace replica
}

boot() {
    replica=$1
    : > "$trace"
    sh "$entrypoint"
}

refuses_boot() {
    if boot "$1"; then echo "unexpected successful boot: $volume ($1)" >&2; exit 1; fi
    [ ! -e "$DB_PATH" ]
}

expect_trace() {
    actual=$(cat "$trace")
    expected=$(printf '%s\n' "$@")
    if [ "$actual" != "$expected" ]; then
        echo "expected [$expected], got [$actual] on $volume" >&2
        exit 1
    fi
}

new_volume quarantine
echo corrupt > "$DB_PATH"
echo wal > "$DB_PATH-wal"
echo shm > "$DB_PATH-shm"
export MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP=true
refuses_boot offline
expect_trace strict
set -- "$DB_PATH".corrupt-*
[ "$(cat "$1")" = corrupt ]
[ "$(cat "$1-wal")" = wal ]
[ "$(cat "$1-shm")" = shm ]
refuses_boot offline
expect_trace strict
refuses_boot absent
expect_trace strict

new_volume interrupted
unset MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP
echo healthy > "$DB_PATH.restore.tmp.123"
echo stale > "$DB_PATH.restore.tmp.123-wal"
refuses_boot no-output
expect_trace strict
[ ! -e "$DB_PATH.restore.tmp.123" ]
[ ! -e "$DB_PATH.restore.tmp.123-wal" ]

new_volume recovery
touch "$DB_PATH-wal" "$DB_PATH-shm"
refuses_boot invalid
expect_trace strict verified
boot healthy
expect_trace strict verified healthy
boot offline
expect_trace healthy

new_volume fresh
refuses_boot offline
expect_trace strict
refuses_boot absent
expect_trace strict
export MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP=1
refuses_boot offline
expect_trace optional
boot absent
expect_trace optional empty
refuses_boot invalid
expect_trace optional verified
boot healthy
expect_trace optional verified healthy

echo "SQLite startup scenarios passed"
