#!/usr/bin/env bash
# One-shot Litestream restore and checks, in the pinned memba image, as the
# image's `memba` user. Nothing here serves traffic or runs a server.
#
#   restore.sh --env <bucket.env> --out <dir>/memba.db [--timestamp <RFC3339>]
#       List the generations, restore into <out>, then run
#       `memba integrity-check --require-schema` and `memba db-stats`.
#   restore.sh --env <bucket.env> --list
#       List the generations of the replica (`litestream generations`).
#   restore.sh --env <bucket.env> --smoke <new scratch dir>
#       Backup smoke test (needs sqlite3 on the host): replicate a throwaway
#       DB for SMOKE_SECONDS (default 120) under the bucket path
#       smoke-test/<id>, list its generations, restore it and check it.
#
# Options: --image <repo>@sha256:<hex> (default: MEMBA_IMAGE_REPO and
# MEMBA_DIGEST read from the .env next to this script, plain NAME=value lines
# without quotes, as in .env.example).
#
# The bucket env file may hold other names: only BUCKET_NAME,
# AWS_ENDPOINT_URL_S3, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and AWS_REGION
# reach the container. Restore and --list only read the bucket. Only --smoke
# writes, and only under smoke-test/<id>, never under the live `memba` path.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
bucket_names='BUCKET_NAME|AWS_ENDPOINT_URL_S3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY|AWS_REGION'

usage() {
  sed -n '2,21p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

die() {
  echo "restore: $*" >&2
  exit 1
}

mode='' env_file='' out='' timestamp='' image='' smoke_dir='' smoke_config=''
while [ "$#" -gt 0 ]; do
  case $1 in
    --env) env_file=${2:?}; shift 2 ;;
    --out) mode=restore; out=${2:?}; shift 2 ;;
    --list) mode=list; shift ;;
    --smoke) mode=smoke; smoke_dir=${2:?}; shift 2 ;;
    --timestamp) timestamp=${2:?}; shift 2 ;;
    --image) image=${2:?}; shift 2 ;;
    -h | --help) usage ;;
    *) die "unknown argument: $1" ;;
  esac
done
[ -n "$mode" ] || usage
[ -n "$env_file" ] || die "--env <bucket.env> is required"
[ -f "$env_file" ] || die "no such env file: $env_file"
[ -z "$timestamp" ] || [ "$mode" = restore ] || die "--timestamp goes with --out only"
[ -z "$timestamp" ] ||
  [[ $timestamp =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$ ]] ||
  die "--timestamp must be RFC3339, such as 2026-12-21T09:30:00Z: $timestamp"
command -v docker >/dev/null || die "missing command: docker"
[ "$mode" = list ] || [ "$(id -u)" -eq 0 ] || die "--out and --smoke must run as root (they set file owners)"

# Image: pinned by digest, never a tag.
# Same precedence as Compose: an exported variable beats the .env file.
if [ -z "$image" ]; then
  digest=${MEMBA_DIGEST:-} repo=${MEMBA_IMAGE_REPO:-}
  if [ -f "$here/.env" ]; then
    [ -n "$digest" ] || digest=$(sed -n 's/^MEMBA_DIGEST=//p' "$here/.env" | tail -n 1)
    [ -n "$repo" ] || repo=$(sed -n 's/^MEMBA_IMAGE_REPO=//p' "$here/.env" | tail -n 1)
  fi
  [ -n "$digest" ] || die "no --image, and no MEMBA_DIGEST exported or in $here/.env"
  image="${repo:-ghcr.io/samouraiworld/memba-backend}@$digest"
fi
[[ $image =~ @sha256:[0-9a-f]{64}$ ]] || die "image must be pinned by digest: $image"

uid=$(docker run --rm --network none --entrypoint id "$image" -u memba)
gid=$(docker run --rm --network none --entrypoint id "$image" -g memba)
[[ $uid =~ ^[1-9][0-9]*$ && $gid =~ ^[1-9][0-9]*$ ]] ||
  die "could not read a non-root memba uid/gid from $image"
# generations() relies on how Litestream 0.3.13 reports a bucket it cannot
# read. Another version must be checked first, then allowed here.
litestream_version=$(docker run --rm --network none --entrypoint litestream "$image" version)
[ "$litestream_version" = v0.3.13 ] ||
  die "$image has Litestream $litestream_version; restore.sh is checked for v0.3.13 only"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 0700 "$work"

# Only the five bucket names, so no other secret reaches the container.
grep -E "^($bucket_names)=" "$env_file" >"$work/bucket.env" || true
for name in BUCKET_NAME AWS_ENDPOINT_URL_S3 AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY; do
  grep -qE "^$name=.+" "$work/bucket.env" || die "$env_file has no value for $name"
done

# A short-lived container with the same isolation as the service.
run() {
  docker run "${keep:---rm}" ${cname:+--name "$cname"} --user "$uid:$gid" --read-only --cap-drop ALL \
    --security-opt no-new-privileges:true --pids-limit 256 --memory 1g \
    --tmpfs /tmp:size=64m,mode=1777,noexec,nosuid,nodev "$@"
}

litestream() { # <dir mounted on /restore> <config in the container> <command> <args...>
  local dir=$1 config=$2 command=$3
  shift 3
  run --env-file "$work/bucket.env" -v "$dir:/restore" \
    ${smoke_config:+-v "$smoke_config:/etc/litestream-smoke.yml:ro"} \
    --entrypoint litestream "$image" "$command" -config "$config" "$@"
}

# `litestream generations` needs a file at the DB path. In the container that
# path is on an empty tmpfs, so an empty placeholder is made there (never
# over an existing file). Its "lag" column is then meaningless: read "end".
# Litestream 0.3.13 logs a replica it cannot read (AccessDenied, a wrong
# endpoint or another S3 error) at level ERROR, by default on stdout next to
# the table, and still exits 0. So both streams pass through awk, which prints
# each line as it comes and exits 1 if one is an ERROR log line.
generations() { # <dir mounted on /restore> <config in the container> <db path in the container>
  local rc=(0 0)
  # shellcheck disable=SC2016 # $0 and $1 expand in the container shell.
  run --env-file "$work/bucket.env" -v "$1:/restore" \
    ${smoke_config:+-v "$smoke_config:/etc/litestream-smoke.yml:ro"} \
    --tmpfs "/data:size=1m,uid=$uid,gid=$gid,mode=0700" \
    --entrypoint sh "$image" -c '[ -e "$1" ] || : >"$1"; exec litestream generations -config "$0" "$1"' "$2" "$3" 2>&1 |
    awk '{ print; fflush() } /level=ERROR|"level":"ERROR"/ { bad = 1 } END { exit bad }' ||
    rc=("${PIPESTATUS[@]}")
  [ "${rc[0]}" -eq 0 ] || die "litestream generations failed (exit ${rc[0]})"
  [ "${rc[1]}" -eq 0 ] || die "litestream could not list the generations (error above)"
}

memba() { # <dir mounted on /restore> <db file name> <memba args...>
  local dir=$1 db=$2
  shift 2
  run --network none -e "DB_PATH=/restore/$db" -v "$dir:/restore" \
    --entrypoint /app/memba "$image" "$@"
}

# A directory for the restored file: owned by memba, not used by a container.
prepare_dir() {
  local dir=$1
  if [ -d "$dir" ]; then
    [ "$(stat -c %u "$dir")" = "$uid" ] ||
      die "$dir is not owned by uid $uid (setup-volume.sh sets the owner of data directories)"
  else
    [ -d "$(dirname "$dir")" ] || die "parent of $dir does not exist"
    install -d -m 0700 -o "$uid" -g "$gid" "$dir"
  fi
  # On its own line, so a failed `docker ps` stops the script (set -e) instead
  # of reading as "no container".
  local real running
  real=$(realpath -e -- "$dir")
  # Both spellings: Compose records the source path as written, unresolved.
  running=$(docker ps -q --filter "volume=$dir" --filter "volume=$real")
  [ -z "$running" ] ||
    die "a running container mounts $dir; stop it first (docker compose down)"
}

sidecars_empty() { # <db path>
  local f
  for f in "$1-wal" "$1-journal"; do
    [ ! -s "$f" ] || return 1
  done
}

case $mode in
  list)
    generations "$work" /etc/litestream.yml /data/memba.db
    ;;

  restore)
    [[ $out == /* ]] || die "--out must be an absolute path"
    dir=$(dirname "$out")
    base=$(basename "$out")
    [[ $base =~ ^[A-Za-z0-9._-]+$ ]] || die "unexpected file name: $base"
    # A memba binary without the db-stats command (before memba#1721) treats
    # `memba db-stats` as a server start on the restored DB. Refuse it.
    run --network none --entrypoint grep "$image" -q \
      'db-stats takes no positional arguments' /app/memba ||
      die "$image has no 'memba db-stats' command; use an image built after memba#1721"
    for f in "$out" "$out-wal" "$out-shm" "$out-journal"; do
      [ ! -e "$f" ] && [ ! -L "$f" ] || die "$f already exists; restore.sh never overwrites"
    done
    prepare_dir "$dir"
    tmp="$base.restore.tmp.$$"
    # Exact names only: "$tmp"* would also match the files of a restore whose
    # PID starts with this one.
    rm_tmp() { rm -f -- "$dir/$tmp" "$dir/$tmp"[-.]*; }
    rm_tmp
    # A failed restore, or one stopped by Ctrl-C, SIGTERM or SIGHUP, stops the
    # restore container first (so it cannot write the file again), then
    # removes its temporary DB. Each step is guarded: under set -e a failed
    # command would skip the rest of the trap. A SIGKILL or a host crash runs
    # no trap: then run `docker rm -f memba-restore-<pid>` and remove
    # $base.restore.tmp.* by hand.
    cname_restore="memba-restore-$$"
    trap 'docker rm -f "$cname_restore" >/dev/null 2>&1 || :; rm -rf "$work" || :; rm_tmp || :' EXIT

    echo "== generations"
    generations "$dir" /etc/litestream.yml /data/memba.db
    echo "== restore into $out"
    start=$(date +%s)
    cname=$cname_restore litestream "$dir" /etc/litestream.yml restore -o "/restore/$tmp" \
      ${timestamp:+-timestamp "$timestamp"} /data/memba.db
    echo "restore took $(($(date +%s) - start)) s"
    [ -f "$dir/$tmp" ] && [ ! -L "$dir/$tmp" ] || die "restore produced no database"
    sidecars_empty "$dir/$tmp" || die "restore left unmerged SQLite sidecars next to $dir/$tmp"

    echo "== integrity-check --require-schema"
    memba "$dir" "$tmp" integrity-check --require-schema
    rm -f "$dir/$tmp-wal" "$dir/$tmp-shm" "$dir/$tmp-journal"
    # A hard link never replaces an existing file: if a DB appeared at $out
    # since the check above, ln fails and that DB is kept. -T: if $out is now
    # a directory, fail instead of linking into it.
    ln -T -- "$dir/$tmp" "$out" || die "$out appeared during the restore; it was not replaced"
    # The temporary name and the sidecars Litestream leaves next to it.
    rm_tmp
    echo "== db-stats"
    memba "$dir" "$base" db-stats
    ls -ln "$out"
    ;;

  smoke)
    command -v sqlite3 >/dev/null || die "--smoke needs sqlite3 on the host"
    command -v setpriv >/dev/null || die "--smoke needs setpriv (util-linux) on the host"
    [[ $smoke_dir == /* ]] || die "--smoke needs an absolute path"
    [ ! -e "$smoke_dir" ] || die "$smoke_dir already exists; give a new scratch directory"
    prepare_dir "$smoke_dir"
    id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
    seconds=${SMOKE_SECONDS:-120}
    [[ $seconds =~ ^[1-9][0-9]*$ ]] || die "SMOKE_SECONDS must be a positive integer"

    # The image's own litestream.yml, with only the DB path and the bucket path
    # changed, so the smoke test proves the same endpoint and key settings.
    smoke_config="$work/litestream-smoke.yml"
    run --network none --entrypoint cat "$image" /etc/litestream.yml >"$work/image-litestream.yml"
    [ "$(grep -c '^  - path: /data/memba.db$' "$work/image-litestream.yml")" = 1 ] &&
      [ "$(grep -c '^        path: memba$' "$work/image-litestream.yml")" = 1 ] ||
      die "the image's litestream.yml has an unexpected layout; update restore.sh"
    sed -e 's|^  - path: /data/memba.db$|  - path: /restore/smoke.db|' \
      -e "s|^        path: memba\$|        path: smoke-test/$id|" \
      "$work/image-litestream.yml" >"$smoke_config"
    chmod 0644 "$smoke_config"

    # The host sqlite3 runs as the memba uid, never as root, inside a
    # directory that uid owns: root never opens or chowns a path there.
    as_memba() { setpriv --reuid "$uid" --regid "$gid" --clear-groups "$@"; }
    db="$smoke_dir/smoke.db"
    as_memba sqlite3 "$db" "PRAGMA journal_mode=WAL; CREATE TABLE smoke (id INTEGER PRIMARY KEY, at TEXT NOT NULL); INSERT INTO smoke (at) VALUES (strftime('%Y-%m-%dT%H:%M:%fZ','now'));" >/dev/null

    name="memba-smoke-$$"
    echo "== replicate to smoke-test/$id for $seconds s"
    keep=-d run --name "$name" --env-file "$work/bucket.env" -v "$smoke_dir:/restore" \
      -v "$smoke_config:/etc/litestream-smoke.yml:ro" \
      --entrypoint litestream "$image" replicate -config /etc/litestream-smoke.yml >/dev/null
    trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
    end=$(($(date +%s) + seconds))
    while [ "$(date +%s)" -lt "$end" ]; do
      sleep 10
      docker ps -q --filter "name=^$name\$" | grep -q . || {
        docker logs "$name" >&2 || true
        die "litestream replicate stopped early"
      }
      as_memba sqlite3 "$db" "INSERT INTO smoke (at) VALUES (strftime('%Y-%m-%dT%H:%M:%fZ','now'));"
    done
    sleep 5
    docker stop -t 60 "$name" >/dev/null
    docker logs "$name" 2>&1 | tail -n 5
    docker rm "$name" >/dev/null
    want=$(as_memba sqlite3 "$db" 'SELECT count(*) FROM smoke;')

    echo "== generations"
    generations "$smoke_dir" /etc/litestream-smoke.yml /restore/smoke.db
    echo "== restore"
    litestream "$smoke_dir" /etc/litestream-smoke.yml restore -o /restore/restored.db /restore/smoke.db
    sidecars_empty "$smoke_dir/restored.db" || die "restore left unmerged SQLite sidecars"
    echo "== integrity-check"
    memba "$smoke_dir" restored.db integrity-check
    got=$(as_memba sqlite3 "$smoke_dir/restored.db" 'SELECT count(*) FROM smoke;')
    [ "$got" = "$want" ] || die "restored $got rows, wrote $want"
    echo "smoke test passed: $got rows restored"
    echo "left in the bucket: smoke-test/$id (delete it; nothing else was written)"
    ;;
esac
