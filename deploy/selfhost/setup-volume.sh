#!/usr/bin/env bash
# Create the size-capped data volume of one memba environment.
#
#   setup-volume.sh <env> <size> <image>
#   setup-volume.sh prod 10G ghcr.io/samouraiworld/memba-backend@sha256:<hex>
#
# Steps, each skipped when already done (safe to run again):
#   1. an ext4 filesystem in a loop file ${MEMBA_ROOT}/volumes/<env>.img;
#   2. an /etc/fstab line (with nofail) that mounts it on ${MEMBA_ROOT}/data/<env>;
#   3. a docker.service drop-in (Wants= and After= the mount unit), so Docker
#      starts after the mount at boot. A failed mount never blocks Docker or
#      the boot (fstab `nofail`): the other projects on the host keep running,
#      and memba alone refuses to start, because the bare mount-point
#      directory stays root-owned 0700 and the `memba` user cannot read it;
#   4. the mount point owned by the image's `memba` user, mode 0700.
# It never formats a file that already exists: an existing image file must
# already hold ext4, else the script stops. It never restarts Docker.
set -euo pipefail

usage() {
  echo "usage: $0 <env> <size> <image@sha256:digest>" >&2
  echo "  env: lower-case name such as prod or staging; size: fallocate size such as 10G" >&2
  exit 2
}

die() {
  echo "setup-volume: $*" >&2
  exit 1
}

[ "$#" -eq 3 ] || usage
env_name=$1
size=$2
image=$3

[[ $env_name =~ ^[a-z][a-z0-9-]{0,31}$ ]] || die "invalid env name: $env_name"
[[ $size =~ ^[1-9][0-9]*[MG]$ ]] || die "invalid size: $size (use for example 2G or 512M)"
[[ $image =~ @sha256:[0-9a-f]{64}$ ]] || die "image must be pinned by digest (<repo>@sha256:<hex>)"
[ "$(id -u)" -eq 0 ] || die "must run as root"

for cmd in docker fallocate flock mkfs.ext4 blkid findmnt losetup mount sha256sum systemctl systemd-escape; do
  command -v "$cmd" >/dev/null || die "missing command: $cmd"
done

# One run at a time: two runs would each rewrite /etc/fstab from their own copy.
# /run is root-only, so no other user can plant a link at the lock path.
exec 9>/run/memba-setup-volume.lock
flock -n 9 || die "another setup-volume.sh is running"

root=${MEMBA_ROOT:-/srv/memba}
root=${root%/}
[[ $root =~ ^/[A-Za-z0-9/._-]+$ ]] || die "MEMBA_ROOT must be an absolute path of [A-Za-z0-9/._-]"
img="$root/volumes/$env_name.img"
mnt="$root/data/$env_name"
fstab=/etc/fstab
dropin_dir=/etc/systemd/system/docker.service.d
dropin="$dropin_dir/memba-data-$env_name.conf"

# Owner of the data: the image's own `memba` user, read from the image.
uid=$(docker run --rm --network none --entrypoint id "$image" -u memba)
gid=$(docker run --rm --network none --entrypoint id "$image" -g memba)
[[ $uid =~ ^[1-9][0-9]*$ && $gid =~ ^[1-9][0-9]*$ ]] ||
  die "could not read a non-root memba uid/gid from $image (got '$uid:$gid')"

# No symlink anywhere on the paths: each one must already be its own real path.
for path in "$root" "$img" "$mnt"; do
  [ "$(realpath -m -- "$path")" = "$path" ] || die "$path is or goes through a symlink"
done

# Root acts on these paths: no other user may own them or write to them, else
# that user could swap a path between the checks and the writes below.
# Checked before install -d, which would silently reset the mode.
root_only() { # <path>
  local owner mode
  owner=$(stat -c %u -- "$1")
  mode=$(stat -c %a -- "$1")
  if [ "$owner" != 0 ] || (((8#$mode & 8#022) != 0)); then
    die "$1 must be owned by root and not writable by group or others (owner $owner, mode $mode)"
  fi
}
for path in "$root" "$root/data" "$root/volumes" "$img"; do
  [ ! -e "$path" ] || root_only "$path"
done
install -d -m 0755 "$root" "$root/data"
install -d -m 0700 "$root/volumes"

# The mount point, checked before anything writes to it or to fstab: a real
# directory (or absent), and either mounted from $img or not mounted and empty.
mounted=false
if [ -L "$mnt" ] || { [ -e "$mnt" ] && [ ! -d "$mnt" ]; }; then
  die "$mnt exists and is not a plain directory"
fi
if findmnt -rn --mountpoint "$mnt" >/dev/null; then
  source_dev=$(findmnt -rn -o SOURCE --mountpoint "$mnt")
  backing=$(losetup -n -O BACK-FILE "$source_dev" 2>/dev/null || true)
  [ "$backing" = "$img" ] || die "$mnt is mounted from $source_dev, not from $img"
  mounted=true
elif [ -d "$mnt" ]; then
  contents=$(ls -A -- "$mnt")
  [ -z "$contents" ] || die "$mnt is not mounted but holds files; move them away first"
fi

# 1. Filesystem. Never mkfs over an existing file.
if [ -e "$img" ]; then
  fstype=$(blkid -p -o value -s TYPE "$img" || true)
  [ "$fstype" = ext4 ] || die "$img exists but holds no ext4 filesystem; inspect it by hand"
  echo "keep: $img already holds ext4 ($(du -h --apparent-size "$img" | cut -f1)); size $size not applied"
else
  # Built under a temporary name, so an interrupted run leaves no half-made image.
  rm -f "$img.tmp"
  fallocate -l "$size" "$img.tmp"
  chmod 0600 "$img.tmp"
  mkfs.ext4 -q -m 0 -L "memba-$env_name" "$img.tmp"
  mv "$img.tmp" "$img"
  echo "made: ext4 in $img ($size)"
fi

# 2. fstab line, added once. The new fstab is written to a temporary file next
# to it, checked by findmnt, then renamed over /etc/fstab in one step: a failed
# check or an interrupted run leaves /etc/fstab as it was.
# nofail: a broken volume must never send the host to emergency mode.
line="$img $mnt ext4 loop,nofail,nodev,nosuid,noexec,noatime 0 0"
install -d -m 0700 "$mnt"
if grep -qxF -- "$line" "$fstab"; then
  echo "keep: fstab line"
else
  if awk -v m="$mnt" '$1 !~ /^#/ && $2 == m { found = 1 } END { exit !found }' "$fstab"; then
    die "$fstab already mounts something else on $mnt"
  fi
  [ -f "$fstab" ] && [ ! -L "$fstab" ] || die "$fstab is not a regular file"
  new_fstab=$(mktemp "$fstab.memba.XXXXXX")
  trap 'rm -f "$new_fstab"' EXIT
  # Mode and owner only: the new fstab gets a new mtime, so tools that watch
  # it (systemd's NeedDaemonReload) see the change.
  cp --preserve=mode,ownership "$fstab" "$new_fstab"
  copied=$(sha256sum <"$new_fstab")
  last=$(tail -c 1 "$new_fstab")
  [ -z "$last" ] || printf '\n' >>"$new_fstab"
  printf '# memba %s data volume (deploy/selfhost/setup-volume.sh)\n%s\n' "$env_name" "$line" >>"$new_fstab"
  if ! findmnt --verify --tab-file "$new_fstab" >&2; then
    die "findmnt --verify rejects $fstab with the new line (or an older line); $fstab is unchanged"
  fi
  made_backup=false
  if [ ! -e "$fstab.pre-memba" ]; then
    # Through a temporary name, so a failed copy never leaves a short backup,
    # and kept only if it holds exactly the content checked above: a copy
    # taken while another tool rewrites fstab is dropped, never kept.
    cp -p "$fstab" "$fstab.pre-memba.tmp"
    if [ "$(sha256sum <"$fstab.pre-memba.tmp")" != "$copied" ]; then
      rm -f "$fstab.pre-memba.tmp"
      die "$fstab changed during this run; it is unchanged by this script, run it again"
    fi
    mv "$fstab.pre-memba.tmp" "$fstab.pre-memba"
    made_backup=true
  fi
  # Another tool may have edited fstab since the copy: refuse rather than drop
  # its change. Checked after the backup, so only the rename below is left in
  # the window; it is no lock against a writer that does not take this
  # script's lock.
  current=$(sha256sum <"$fstab")
  if [ "$current" != "$copied" ]; then
    # A backup made by this run lacks the other tool's change: drop it, so
    # the next run backs up the current fstab instead.
    [ "$made_backup" != true ] || rm -f "$fstab.pre-memba"
    die "$fstab changed during this run; it is unchanged by this script, run it again"
  fi
  mv "$new_fstab" "$fstab"
  trap - EXIT
  echo "made: fstab line (backup in $fstab.pre-memba)"
fi

# Mount it. The mount point was checked above. The bare directory under the
# mount is reset to root 0700 first, whoever made it: if the mount ever fails
# later (nofail), the memba user cannot read or write the host's disk there.
if [ "$mounted" = true ]; then
  echo "keep: $mnt mounted"
else
  chown root:root "$mnt"
  chmod 0700 "$mnt"
  systemctl daemon-reload
  mount "$mnt"
  source_dev=$(findmnt -rn -o SOURCE --mountpoint "$mnt")
  backing=$(losetup -n -O BACK-FILE "$source_dev" 2>/dev/null || true)
  [ "$backing" = "$img" ] || die "after mount, $mnt is mounted from $source_dev, not from $img"
  echo "made: mounted $mnt"
fi

# 3. Docker starts after the mount, at the next Docker start or boot. Wants=,
# not Requires=: a failed memba mount must not stop Docker for every project.
unit=$(systemd-escape --path --suffix=mount "$mnt")
dropin_body="[Unit]
Wants=$unit
After=$unit"
if [ -f "$dropin" ] && [ "$(cat "$dropin")" = "$dropin_body" ]; then
  echo "keep: $dropin"
else
  install -d -m 0755 "$dropin_dir"
  printf '%s\n' "$dropin_body" >"$dropin.tmp"
  chmod 0644 "$dropin.tmp"
  mv "$dropin.tmp" "$dropin"
  systemctl daemon-reload
  echo "made: $dropin (applies at the next Docker start; Docker was not restarted)"
fi

# 4. Owner and mode of the filesystem root.
chown "$uid:$gid" "$mnt"
chmod 0700 "$mnt"

df -h "$mnt"
stat -c 'owner %u:%g mode %a %n' "$mnt"
systemctl cat docker.service | grep -F "$unit"
