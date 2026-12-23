# memba backend: self-hosted deployment

Files to run the memba backend with Docker Compose on any Linux host, behind
the host's nginx. Nothing here is specific to one machine: host values live only
in files that stay on the host (`.env`, `secrets/*.env`).

| File | Purpose |
|---|---|
| `compose.yml` | `memba` (production), `memba-staging` (profile `staging`), `memba-rehearsal` (profile `rehearsal`) |
| `.env.example` | Compose variables: image digest, optional image repository and root path |
| `env/prod.env`, `env/staging.env` | Non-secret container values (from `backend/fly.toml` `[env]`) |
| `env/side-effects-off.env` | Loaded last for staging and rehearsal: every chain write and webhook off |
| `env/rehearsal.env` | Rehearsal only: removes the bucket key and every key the rehearsal does not need |
| `secrets/*.env.example` | Names of the secret values; the real files stay on the host |
| `nginx/acme-http.conf` | Port 80 for every memba host: ACME webroot and HTTPS redirect |
| `nginx/api.memba.club.conf` | TLS vhost of the production API |
| `nginx/wallet-idp.samourai.app.conf`, `nginx/wallet-idp.staging.samourai.app.conf`, `nginx/api.staging.memba.club.conf` | TLS vhosts of both IdP hosts and the staging API, one file per host |
| `setup-volume.sh` | Size-capped ext4 loop volume for one environment's data |
| `restore.sh` | Litestream restore, generation list and backup smoke test |

## Isolation

Each service runs as the image's non-root `memba` user, with a read-only root
filesystem, `cap_drop: ALL`, `no-new-privileges`, CPU, memory and PID limits,
its own bridge network and a port on 127.0.0.1 only. `/tmp` and `/home/memba`
are size-capped tmpfs mounts.

The data directory is the mount point of a loop volume (`setup-volume.sh`).
When the volume is not mounted, the bare directory underneath is root-owned
0700, so `start.sh` cannot read it and the container stops instead of writing
to the host's root disk. Never `chown` the mount point while it is unmounted.
`create_host_path: false` adds one more stop: a missing directory is an error.

**Image requirement.** Production mode off Fly (`MEMBA_ENV=production`,
`MEMBA_API_HOSTS`) and `memba db-stats` exist only in images built after
memba#1721. An older image ignores `MEMBA_ENV`: it would run without the
production checks (`ED25519_SEED` required, unsigned login refused, `/metrics`
closed without `METRICS_BEARER`). Never deploy or roll back to such a digest.
`restore.sh` refuses it; Compose cannot check it.

Limits on a shared host:
- Root on the host can read every secret value (for example with
  `docker inspect`).
- Any local process can reach the 127.0.0.1 ports without nginx, and so can
  send its own `Fly-Client-IP` (rate limits only) or `Host`. Always set
  `METRICS_BEARER`. A firewall rule that lets only the nginx user connect to
  ports 8090-8092 would close this.
A dedicated machine removes both.

## Host layout

```
/srv/memba/                 MEMBA_ROOT (default)
  app/                      this directory, copied from a merged commit
  secrets/  0700 root       prod.env, staging.env, bucket files, rehearsal.env while it lasts (0600 root)
  volumes/  0700 root       <env>.img loop files
  data/<env>/               mounted loop volume, owned by the image's memba user
  rehearsal/                scratch restore target, deleted after use
```

## Install (first time)

Needs Docker with Compose 2.30 or later (for `env_file` `format: raw`),
`age`, `openssl` (rehearsal seed) and `sqlite3` (for the backup smoke test).

1. Create `/srv/memba/{app,secrets,data}` owned by root, `secrets` mode 0700.
2. Copy this directory to `/srv/memba/app/`. Copy `.env.example` to `.env` and set
   `MEMBA_DIGEST` to the digest from the backend image build summary.
3. Pull the image: `docker pull ghcr.io/samouraiworld/memba-backend@sha256:<hex>`.
4. Create the data volumes, as root:
   ```sh
   ./setup-volume.sh prod 10G ghcr.io/samouraiworld/memba-backend@sha256:<hex>
   ./setup-volume.sh staging 2G ghcr.io/samouraiworld/memba-backend@sha256:<hex>
   ```
   The script stops if `findmnt --verify` reports an error anywhere in
   `/etc/fstab`, old lines included (for example a `UUID=` line of a disk that
   is gone): fix those first, it never writes an fstab that fails the check.
   Check `df -h /srv/memba/data/prod` and `systemctl cat docker.service`. The
   drop-in applies at the next Docker start; the script never restarts Docker.
5. Write `/srv/memba/secrets/prod.env` with `umask 077`, from
   `secrets/prod.env.example`. Raw format: `NAME=value`, no quotes. A name set
   there wins over `env/prod.env`. Never put a `FLY_*` name in it. Each bucket
   key must be scoped to its own bucket: check that the staging key gets
   `AccessDenied` on the prod bucket before the first staging start
   (`restore.sh --list` exits 1 and prints the error when a key cannot read
   the bucket).
6. nginx. First check that the host already has an explicit `default_server`
   for ports 80 and 443 (`nginx -T | grep default_server`). Without one, the
   first vhost loaded becomes the catch-all, and `api.memba.club.conf` sorts
   before most names. The vhosts listen on IPv4 only; add `listen [::]:...`
   lines only if the names get AAAA records. Then, for each host name:
   ```sh
   install -d /var/www/certbot
   cp nginx/acme-http.conf /etc/nginx/sites-available/memba-acme.conf   # once
   ln -s ../sites-available/memba-acme.conf /etc/nginx/sites-enabled/
   nginx -t && systemctl reload nginx
   certbot certonly --webroot -w /var/www/certbot -d api.memba.club \
     --deploy-hook 'systemctl reload nginx'
   cp nginx/api.memba.club.conf /etc/nginx/sites-available/
   ln -s ../sites-available/api.memba.club.conf /etc/nginx/sites-enabled/
   nginx -t && systemctl reload nginx
   ```
   `certonly` never edits the nginx files. Each vhost file names one host and
   needs only that host's certificate: install the IdP and staging API files
   the same way, each once its own certificate exists.
7. Check the configuration without printing secrets:
   ```sh
   docker compose config --no-env-resolution
   ```
   **Never run `docker compose config` without `--no-env-resolution`**: it
   prints every secret value.

## Deploy by digest

Deploys are manual. Images are referenced as `<repo>@sha256:<hex>`; a tag is
refused.

```sh
cd /srv/memba/app
docker pull ghcr.io/samouraiworld/memba-backend@sha256:<new hex>
# set MEMBA_DIGEST=sha256:<new hex> in .env, keep the old value in a comment
docker compose up -d memba
curl -s http://127.0.0.1:8090/health
```

Stop with `docker compose down memba`, then check that `docker ps -a | grep
memba` shows nothing. The 60 s stop grace lets memba drain and Litestream make
its final sync; never use `docker kill`.

## Backup

`start.sh` in the image runs `litestream replicate`: every write goes to the
bucket in `secrets/<env>.env` under the path `memba` (snapshot daily, WAL kept
7 days). The bucket's versioning and lifecycle rules are set in the provider.

- List generations: `./restore.sh --env /srv/memba/secrets/prod.env --list`.
  The `end` column is the time of the newest replicated WAL. The `lag` column is
  meaningless here (it compares with an empty placeholder).
- Smoke test of a new bucket and key (use the staging key):
  `./restore.sh --env /srv/memba/secrets/staging.env --smoke /srv/memba/smoke`.
  It writes only under `smoke-test/<id>` in the bucket, never under `memba`, and
  prints the prefix to delete afterwards. Delete `/srv/memba/smoke` too.

`restore.sh` passes only the five bucket names to its container, whatever else
the env file holds.

## Restore

```sh
./restore.sh --env /srv/memba/secrets/<bucket>.env --out /srv/memba/rehearsal/memba.db
```

It lists the generations, restores into a temporary file, runs
`memba integrity-check --require-schema`, renames the file, then prints
`memba db-stats`. It refuses to overwrite a file, to write into a directory a
running container mounts, an image without `db-stats` (before memba#1721) and
an image given by tag. Add `--timestamp <RFC3339>` for a point-in-time
restore. Restore only reads the bucket.

`rehearsal/` sits on the host's root disk, not on a capped volume: check with
`df -h /srv` that it has room for the DB (under 1 GB on Fly in 2026-12) plus
its WAL, and delete it right after the rehearsal.

Rehearsal boot on the restored file (binary only, no Litestream, no bucket key,
every side effect off, port 127.0.0.1:8092). Its secret file is an allow-list
cut from the prod one, never the prod file itself, plus a throwaway
`ED25519_SEED` (prod's seed signs sessions that prod accepts); see
`secrets/rehearsal.env.example`:

```sh
(umask 077
 grep -E '^(CORS_ORIGINS|GNO_CHAIN_ID|MEMBA_ACCEPTED_CHAIN_IDS|GNO_RPC_URL|MEMBA_NATIVE_GNO_RPC_URL|GITHUB_OAUTH_CLIENT_ID|QUEST_ADMIN_ADDRESSES|QUEST_SIGNER_CHAIN_ID|FEED_RPC_URL|FEED_START_BLOCK|INDEXER_GRAPHQL_URL|HOME_SNAPSHOT_RPC_URL|BLOCKPARTY_SEED_CHAIN_ID|BLOCKPARTY_SEED_RPC_URL|MEMBA_ENABLE_NATIVE_GNO_MULTISIG)=' \
  /srv/memba/secrets/prod.env >/srv/memba/secrets/rehearsal.env
 echo "ED25519_SEED=$(openssl rand -hex 32)" >>/srv/memba/secrets/rehearsal.env)
docker compose --profile rehearsal up -d memba-rehearsal
curl -s http://127.0.0.1:8092/health
docker compose --profile rehearsal down memba-rehearsal
rm -rf /srv/memba/rehearsal
rm -f /srv/memba/secrets/rehearsal.env
```

## Rollback

- Image: set `MEMBA_DIGEST` back to the previous digest, then `docker compose
  up -d memba`. Releases that add a DB migration cannot be rolled back this way.
- Data: `docker compose down memba`, move `data/prod/memba.db*` and
  `data/prod/.memba.db-litestream` aside (keep them), then
  `restore.sh --env /srv/memba/secrets/prod.env --out /srv/memba/data/prod/memba.db`
  (with `--timestamp` if needed), then `docker compose up -d memba`. Litestream
  starts a new generation.

## Staging

`memba-staging` runs on port 8091 with its own data volume and
`secrets/staging.env` (its own bucket and key, never a prod value).
`env/side-effects-off.env` is loaded last, so no worker writes to a chain or
posts to a webhook, and the attester mnemonic is empty.

First boot only: the staging bucket has no replica yet, so allow an empty DB
for this one run, wait for the first generation, then start it normally.
`MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP` is never in a file: left on, a later boot
that cannot read the replica would start an empty DB instead of failing.

```sh
docker compose --profile staging run -d --name memba-staging-bootstrap \
  -e MEMBA_ALLOW_EMPTY_DB_BOOTSTRAP=1 memba-staging
./restore.sh --env /srv/memba/secrets/staging.env --list   # repeat until a generation shows
docker stop -t 60 memba-staging-bootstrap && docker rm memba-staging-bootstrap
docker compose --profile staging up -d memba-staging
```

Later starts: `docker compose --profile staging up -d memba-staging`.

## Move to another host

These files hold no host value. The bucket path `memba` takes one writer only:
two running production containers, on one host or two, can make the replica
unrestorable. On the new host:

1. Install as above, without starting `memba`. Move the secret files with
   `age`, never in clear: the IdP `iss`, `sub` and JWKS stay the same only if
   the `MEMBA_IDP_*` values move unchanged.
2. Rehearse: restore into `rehearsal/` and boot `memba-rehearsal`.
3. Switch window: on the old host, `docker compose down memba`, check that
   `docker ps -a | grep memba` shows nothing, and keep it down (no restart
   policy can bring back a removed container). Before the stop, record
   `docker compose exec memba /app/memba db-stats`; after it, `restore.sh
   --list` shows the newest generation's `end` at the time of the stop.
   Then revoke the old host's bucket key in the provider: that, not the
   stopped container, is what fences the single writer, since a revoked key
   cannot write even if the old container comes back. The new host uses its
   own new key, so the old one is never needed again.
4. On the new host, restore into `data/prod` (its `db-stats` must equal the
   record of step 3), `docker compose up -d memba`,
   check `/health`, then switch DNS for `api.memba.club` and the IdP hosts
   together. Writes sent to the old host during DNS propagation fail; that is
   the price of a single writer.
