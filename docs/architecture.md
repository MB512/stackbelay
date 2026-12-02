# Architecture

How StackBelay works today. Reasons and alternatives live in the GitHub
issues; an issue number is given where the reason guards against a likely
mistake.

## Components

```
 Browser ──HTTP──> manager (container, long-running)
                     │  web UI, auth, RBAC, scheduler, SQLite
                     │  creates job spec + starts worker via Docker socket
                     ▼
                  worker (container, one-shot, started per job)
                     │  backup / restore / update / ... pipelines
                     ├── docker compose (stop/start/up/ps/...)
                     └── restic (backup/restore/snapshots, append-only safe)
```

Both are binaries from the same image (`/app/manager`, `/app/worker`). The
image contains `restic` (>= 0.17), `docker-cli` and the `docker compose`
plugin.

The worker is a separate container so that

- the manager's own stack can be backed up and restored: the worker is not
  part of any compose project it stops;
- a crashing or restarting manager does not kill a running job.

Everything that changes a stack runs in a worker. The manager only runs
read-only commands itself (see `docs/security.md`).

## Configuration

Environment variables only.

| Variable | Meaning |
|---|---|
| `STACKS_ROOT` | absolute stacks root, mounted at the same path as on the host (required) |
| `STACKBELAY_HOSTNAME` | Docker host name, used for `restic --host` (required); notifications use it up to the first dot |
| `STACKBELAY_SECRET_KEY` / `STACKBELAY_SECRET_KEY_FILE` | 32-byte key, base64; at most one; neither: `<data>/secret.key`, see "Secret key" |
| `STACKBELAY_DATA_DIR` | database and job directories, default `/data` |
| `STACKBELAY_LISTEN` | listen address, default `:8080` |
| `STACKBELAY_SESSION_TTL` | session lifetime, default `12h` |
| `STACKBELAY_ALLOW_INSECURE_HTTP` | accept logins over plain HTTP (testing without TLS proxy), default `false` |
| `STACKBELAY_WORKER_IMAGE` | image for workers, default: the manager's own image (required outside a container) |
| `STACKBELAY_MAX_JOBS` | jobs running at the same time across all stacks, default `3` |
| `STACKBELAY_MAX_DOWNTIMES` | jobs that may keep a stack stopped at the same time, default `1`, see "Downtime slots" |
| `STACKBELAY_DOWNTIME_TIMEOUT` | limit for stop -> final snapshot (at least `1m`), default `1h` |
| `STACKBELAY_LOCK_WAIT` | how long restic waits for a repository lock (`--retry-lock`, up to `24h`), default `30m`, `0` = fail at once |
| `STACKBELAY_JOB_TIMEOUT` | hard limit for one job (at least `1m`), default `48h` |
| `STACKBELAY_JOB_LOG_RETENTION` | job directories of jobs finished longer ago are deleted (at least `24h`), default `2160h`, `0` = keep |
| `STACKBELAY_CLEANUP_IMAGE_MIN_AGE` | host cleanup keeps younger dangling images, whole hours, default `168h` |
| `STACKBELAY_ENABLE_SHELL` | admin-only container shells, default `false`, see "Container shell" |
| `STACKBELAY_LOG_LEVEL` | `debug`, `info`, `warn`, `error` |
| `TZ` | zone of cron schedules and of all times in the UI; the zone database is built in; an unknown zone is an error |

The worker gets `STACKS_ROOT`, `STACKBELAY_HOSTNAME`, the three timeouts
and the log level from the manager (see "Worker container").

The database file has mode 0600. `/healthz` checks the database; the
image's `HEALTHCHECK` runs `manager healthcheck` against
`STACKBELAY_LISTEN`.

### Mounts

Manager:

- `STACKS_ROOT` at the **same absolute path** as on the host, so relative
  paths in compose files resolve identically for the host daemon.
- `/var/run/docker.sock`.
- `/data` (database and job directories). It lives in the manager's own
  stack folder, so it is part of the self-backup.

Worker (started by the manager):

- `STACKS_ROOT` at the same path, read-write. Mount the **parent**, not
  single stack folders: a restore replaces directory contents.
- `/var/run/docker.sock`, `/job` (its job directory), a shared restic cache
  volume, and read-only the manager's `/root/.docker` (or its
  `config.json`) if the manager has one, for private registries.
- Runs as root (ownership and permissions on backup and restore). Files it
  writes into the job directory get the directory's owner.

**Docker Desktop with WSL integration is not supported for jobs:** it
translates bind-mount paths per container, so a stack the worker stops
through the raw socket cannot be started again. Use Docker Engine.

### Secret key

The key encrypts repository and ntfy credentials in the database
(AES-256-GCM, `internal/secrets`). Sources, in this order:

1. `STACKBELAY_SECRET_KEY` (base64) or `STACKBELAY_SECRET_KEY_FILE` (path).
   Both set is an error; an existing `<data>/secret.key` is then ignored
   with a warning.
2. `<STACKBELAY_DATA_DIR>/secret.key`.

The data-dir key file is generated **only on a fresh install** (no key
source, no `secret.key`, no `stackbelay.db`), with `O_EXCL`, mode 0600 and
fsync; its path (never the key) is logged. A database without a key makes
the manager refuse to start: a new key would make the stored credentials
unreadable. A key file readable by group or others is accepted with a
warning.

**Key check.** After the migrations `store.Open` decrypts the `meta` row
`key_check`; if it fails, startup is refused ("the secret key does not
match this database"). A database without the row gets it written, after
checking that an existing repository secret decrypts. Plaintext and
associated data contain no product name (issue #44).

With the data directory inside the manager's stack, `secret.key` is in that
stack's backups, protected by the repository password. To keep it out, use
`STACKBELAY_SECRET_KEY_FILE` with a file outside `STACKS_ROOT`. Workers
never receive the key.

## Repositories

Repositories are **global** (issue #39): admins add them on the
Repositories admin tab (name, location, password, backend variables), and
each stack picks at most one (`stacks.repository_id`). Several stacks and
hosts may share a repository; restic keeps them apart by path and host
(see "Snapshot cache"). A change applies to every stack using it from its
next job on. Deleting a repository is only possible while no stack uses it
and removes it and its snapshot cache from StackBelay, never anything in
the repository.

**Append-only.** Repositories are expected behind `restic/rest-server` in
append-only mode. StackBelay only uses `init`, `backup`, `restore`,
`snapshots`, `ls`, `cat config` and read-only `check`; never `forget`,
`prune` or `tag`. Retention is the repository owner's job (e.g.
BelayPoint).

**Init.** When the access check after saving reports that no repository
exists (restic exit code 10, `restic.IsNoRepository`), the repository page
offers **Initialize repository** (`restic init`, run by the manager,
audited `repository.init`). restic refuses to init over an existing
repository. This allows e.g. a new repository per year.

**Repository form** (`web/repoform.go`, `static/repoform.js`): types REST
server, S3 and Other (any location plus allow-listed variables,
`restic.BackendEnvVars`). The type is derived from location and variables,
not stored. Secret values (`restic.IsSecretEnvVar`) and the password are
never sent to the browser: an empty field keeps the stored value. A
`user:password` in a `rest:` URL is moved into the REST fields, never
stored in the location. SFTP and local paths are not offered (workers have
no SSH keys or mounts for them).

**Locks** (issue #46). The owner's `forget`/`prune`/`check` lock the
repository exclusively. Workers run restic with `--retry-lock`
(`STACKBELAY_LOCK_WAIT`). If the pre-stop snapshot gives up because of a
lock, the job ends **before** stopping the stack (any other pre-stop
failure only warns). A lock later on waits inside the downtime timeout.
A still-locked repository (exit code 11, `restic.IsLocked`) is reported as
such. The manager's own restic commands do not wait.

## Jobs

Job types: `backup`, `restore`, `update`, `compose-apply`, `stop`,
`start`, `restart`, `up`, `down` (per stack) and `cleanup` (host job, no
stack). States: `queued -> running -> succeeded | failed | cancelled`.

At most one running job per stack (partial unique index, see
`data-model.md`) and at most one queued job per type and stack.

### Job handoff

The manager writes `/data/jobs/<id>/spec.json` (`jobs.Spec`: version, id,
type, stack, options) and starts the worker with `worker run /job`. The
worker validates the spec strictly (unknown fields rejected). Repository
location and credentials are passed as container environment with
`docker run --env NAME` (name only): the values come from the docker CLI's
environment and never appear in a command line or file.

The worker writes into the job directory:

- `status.json` (`jobs.Status`), atomically, at start and end; an invalid
  spec still gets a `failed` status;
- `log.txt`, JSON lines (`log/slog`), credentials redacted;
- `progress.json` while it runs (see "Job progress").

Files, not the database, are the channel, because the manager may be
stopped during a self-backup. On startup `Dispatcher.Reconcile` finishes
jobs whose directory holds a final status and imports job directories the
database does not know (audit `job.import`).

**Self-restore.** Restoring the manager's stack would bring back older job
files and database. So for a restore of the stack containing the jobs
directory (and for an update or compose apply with backup, whose rollback
is such a restore) the spec carries `carry_over_jobs` (e.g. `data/jobs`),
which the restore excludes. The restarted manager then reconciles: the
self-backup in the snapshot is finished from its real result, the restore
and later jobs are imported.

### Dispatcher

`internal/dispatch`, a loop in the manager (every 2 s, and immediately when
a job is queued):

1. For every running job: a final `status.json` finishes it (result into
   the database, audit `job.finish`, container removed **before** the
   result is recorded, snapshot cache refreshed). A worker that stopped
   without final status fails the job.
2. Grant downtime slots.
3. Claim queued jobs (`store.ClaimNextJob`: oldest first, stack free, at
   most `STACKBELAY_MAX_JOBS` running), write `spec.json`, start the
   worker. Start errors fail the job. Jobs that need no repository (stop,
   start, restart, up, down, cleanup, update without backup) get no
   credentials.

A host cleanup runs alone: it starts only when no job runs, and no stack
job starts while it runs or is queued before it.

Job directories of jobs finished longer than
`STACKBELAY_JOB_LOG_RETENTION` ago are deleted at start and every 6 hours
(`CleanupJobDirs`); the job rows stay, the job page says the log was
deleted.

All state is in the database and the job directories, so a manager stopped
by its own backup continues where it left off.

### Downtime slots

Only the part of a job that keeps a stack stopped holds up other stacks
(issue #36). A backup, update or compose apply takes its pre-stop snapshot
first, then writes `downtime-request` into its job directory and waits for
`downtime-granted`, which the dispatcher writes for the oldest waiting jobs
while fewer than `STACKBELAY_MAX_DOWNTIMES` hold one. A slot is held until
the job ends. The state lives only in the job directories
(`jobs.DowntimeState`), so it survives a manager restart. Restores, stop,
start, restart, up, down and cleanup need no slot.

`STACKBELAY_DOWNTIME_TIMEOUT` bounds stop -> final snapshot (waiting for
the slot does not count): when it runs out, the snapshot is aborted, the
stack started again and the job fails.

### Cancel and timeouts

Cancelling a queued job marks it `cancelled`. Cancelling a running job
sends SIGTERM (never SIGKILL) to the worker, which restarts the stack and
reports `cancelled`. On cancel or job timeout a running restic gets SIGINT
(killed after 30 s), so it removes its own lock: in an append-only
repository a client cannot remove a stale lock.

### Worker container

Fixed template, nothing from user input:

```
docker run --detach --name stackbelay-job-<id>
  --label stackbelay.worker=true --label stackbelay.job=<ID>
  --no-healthcheck
  --mount type=bind,source=$STACKS_ROOT,target=$STACKS_ROOT
  --mount type=bind,source=<host docker socket>,target=/var/run/docker.sock
  --mount <host jobs dir>/<ID> -> /job   (bind, or volume with volume-subpath)
  --mount type=volume,source=stackbelay-restic-cache,target=/cache
  [--mount <manager's /root/.docker or /root/.docker/config.json>,readonly]
  --env STACKS_ROOT --env STACKBELAY_HOSTNAME --env RESTIC_CACHE_DIR
  --env STACKBELAY_JOB_TIMEOUT --env STACKBELAY_DOWNTIME_TIMEOUT --env STACKBELAY_LOCK_WAIT [--env STACKBELAY_LOG_LEVEL]
  --env RESTIC_REPOSITORY --env RESTIC_PASSWORD --env <backend variables>
  <image> /app/worker run /job
```

The manager finds the host side of its mounts and its own image by
inspecting its own container. `/data` may be a bind mount or a named volume
(Docker >= 26 for `volume-subpath`). Workers are not created through
compose, so stopping a stack never affects them. The docker CLI gets an
allow-listed environment (`PATH`, `HOME`, `DOCKER_*`) plus the job's
credentials.

### Job progress

The job page shows the current phase ("pre-stop snapshot", "stopping
stack", "restoring", "waiting until healthy", ...; "rollback: " during a
rollback), the services still pending, and for restic transfers and image
pulls a progress bar. A queued job says what it waits for
(`store.QueueState`, same rules as `ClaimNextJob`).

Sources, all feeding `jobs.FileProgress` (writes `progress.json`
atomically, at most once per second; write errors never fail a job):

- restic `--json` status lines of `backup` and `restore`
  (`RESTIC_PROGRESS_FPS=1`);
- `docker compose --progress json` of `pull`, `up` and `start` (layers
  downloaded; steps like "Container web-app-1 Started", which are also
  logged);
- `compose ps` polls during stop and health waits.

restic's stderr lines (retries, lock messages, per-file errors) are logged,
redacted, at most 200 per command; after a minute without output "restic
is still running, no output" is logged every minute.

### Live job log

`GET /jobs/{id}/events?offset=N` streams Server-Sent Events: `line` (one
rendered log line; event id = byte offset in `log.txt`), `details` (the
details section when it changes), `done`. Only complete lines are sent,
polled every 500 ms; a comment every 15 s keeps the connection open. The
page renders the end of the log (up to 512 KiB) and `static/joblog.js`
continues from there, reconnecting with `?offset=` and backoff (it does
not use the HTMX SSE extension because the browser's reconnect gives up on
HTTP errors, e.g. a 502 while the manager is stopped by its own backup).
On SIGTERM the manager ends open streams at once.

## Backup pipeline

1. **Preflight**: stack exists, repository reachable (`restic cat
   config`).
2. **Record state**: per service whether it runs, image reference, image id
   and repo digests (`compose ps`, `docker image inspect`). Write
   `metadata.txt` into the stack folder, so it is in the snapshot.
3. **Pre-stop snapshot** (skipped only if nothing runs): tag `pre-stop`,
   stack still running. Not consistent; it makes the final run fast. A
   failure only warns (except a lock, see "Repositories").
4. **Downtime slot**, then **stop**: `docker compose stop` (not `down`).
5. **Final snapshot**: `restic backup --parent <pre-stop> --tag final`.
   This is the snapshot that counts.
6. **Start (always)**, in a `defer`: `compose start` of the services that
   ran in step 2, then a bounded health wait (unhealthy services are
   reported, the backup does not fail because of them).

Rules: anything after step 4 reaches step 6, also on cancel and timeout. If
`compose start` fails, the job fails loudly and nothing more is attempted.

Self-backup is the same: the worker stops the manager's stack, backs it up
and starts it again; the manager reconciles the job.

Every pipeline reads services through `Pipeline.services`, which leaves out
**orphans** (containers whose service is no longer in the compose file;
compose refuses to start them, issue #26). They are not stopped, started or
recorded; the host cleanup removes stopped ones.

### metadata.txt format

Versioned, tab-separated, one record per line; the restore parses it as
untrusted input (`jobs.ParseMetadata`):

```
# stackbelay-metadata v1
created_at     2026-11-12T20:15:00Z
stack          nextcloud
compose_sha256 <hash of the main compose file>
# service  state    image_ref            repo_digest                      image_id        container_id
app        running  nextcloud:29         nextcloud@sha256:ab12...         sha256:cd34...  9f8e...
db         running  postgres:16          postgres@sha256:ef56...          sha256:7890...  1a2b...
web        exited   -                    -                                sha256:...      ...
```

- `repo_digest` is pullable (`name@sha256:...`); the image id is a local
  identifier for diagnostics only.
- `-` for locally built images (no digest) and services without container.
- The header `# stackvault-metadata v1` (early project name, issue #44) is
  accepted forever: such snapshots stay in append-only repositories.

## Restore pipeline

Every restore runs **in place** (issue #33): only files that differ are
read from the repository, and an interrupted restore continues when run
again.

1. **Preflight**: permission re-checked, snapshot exists and its path is
   validated against the snapshot's own `paths`.
2. **Stop** the stack.
3. **Safety snapshot** of the stopped stack, tag `pre-restore`. Mandatory;
   skipped only for an automatic rollback (its final snapshot is minutes
   old) and when the last restore did not complete.
4. **Restore**: create `.stackbelay-restore-incomplete`, then
   `restic restore <snap>:<snapshot path> --target <root>/<stack> --delete
   --overwrite if-changed --exclude /.stackbelay-restore-incomplete
   [--exclude /<carry_over_jobs>]`. `<snapshot path>` is `paths[0]`, so the
   source host's stacks root does not matter. Then the compose file is
   checked and the stack directory's own owner, mode and mtime are applied
   (`restic ls`); the marker is removed just before the mtime.
5. **Start** the services that ran at snapshot time (`metadata.txt`;
   fallback all, only those the restored compose file defines) with
   `compose up -d --force-recreate` (containers must pick up the restored
   configuration; volumes are kept). Image versions per "Pinning image
   versions on restore". Missing images are pulled first (tags only: a tag
   never moves to a newer image here).
6. **Verify** health; report failures.

Failure handling:

- Before restic writes (stop, safety snapshot): the stack is started again.
- During the restore: the job fails, the stack **stays stopped** with the
  marker; the error says how to go on (restore again, or restore the safety
  snapshot).
- After a complete restore but before the start (e.g. a pinned image
  cannot be pulled): the stack stays stopped with the restored files.

**Incomplete restore** (`stacks.IncompleteMarker`): while the marker
exists, backup, update, compose apply, start, restart and up refuse the
stack (`requireComplete`); stop, down and restore are allowed. Stack pages
show "restore incomplete".

## Restore from another host

Moving a stack from host A to B, or rebuilding a host, through a shared
repository (issue #1).

- **Import stack** (`/admin/import`): the admin picks a configured
  repository or enters a new one. The manager lists its snapshots
  read-only and offers each stack name (last component of a snapshot's
  single path, `stacks.ValidName`) and host. Names with a stack record or a
  directory here are disabled, except a removed stack's record, which the
  import reuses. The choice waits on the server for the confirmation
  (`pendingImports`: 15 minutes, bound to the admin, used once; the page
  only carries a token). Confirming saves a new repository (audit
  `repository.create`), creates the stack record (`CreateImportedStack`:
  not present, source host = chosen host; audit `stack.import`) and fills
  the snapshot cache. Only admins see the stack until permissions are
  granted. The stack keeps its name; the rest of the path may differ.
- **First restore** (`Pipeline.Import`, option `import`): no directory
  exists (`stacks.ImportTarget`), so nothing is stopped and there is no
  safety snapshot. The worker creates the directory with `mkdir` (never
  replaces anything) and the marker and restores as usual; missing images
  from `metadata.txt` are logged. It starts only if asked. A failed import
  keeps what it restored; `ImportTarget` also accepts such a directory (real
  directory with the marker), so running it again continues.
- **Later syncs** are normal restores of the source host's newer
  snapshots, not started; the last one, after the final backup on A, with
  start and pinned images. A large stack moves with ever faster syncs and a
  short final downtime.
- **Source host** (`stacks.source_host`, Settings tab): whose snapshots the
  Backups tab lists and the restore accepts. Restoring another host's
  snapshots is admin-only. Backups always use this host's name.
- **Restore page**: for a stack without directory, no safety snapshot,
  "start" off, pinned versions on; for another host's snapshot "do not
  start" and pinned versions preselected, plus the caveats (UID/GID, ports,
  networks, paths outside the stack directory).
- **Download limit**: restore option `limit_download_kib`, passed to every
  restic command of the job as `--limit-download`.

**Remove stack** (issues #38, #54). Stack records are never deleted. Once
nothing exists at the stack's path, its Settings tab offers **Remove
stack** (admin, `POST /stacks/{name}/forget`, audit `stack.forget`; the
route and action keep the early name). `store.ForgetStack` deletes
permissions and schedules and resets repository, source host, intent and
notification mute; it refuses while the stack is present or has a queued
or running job. A record in that state is **removed** (`Stack.Removed`,
SQL condition `stackRemoved`: no directory, repository, permissions,
schedules, queued or running jobs). A vanished stack that was never set up
is removed too. Removed stacks are left out of `ListStacks` and
`StackSummaries` (so of every list), their pages answer 404, and job lists,
job page and audit log show their name without a link. An import of the
name reuses the record (`store.StackReusable`, same condition). Deleting
the record instead would only lose history and needs table rebuilds of
`jobs` and `audit_log`.

## Pinning image versions on restore

Restore option **image versions** (`pin_images`, worker `--pin-images`):

- *tags* (default): start as `compose.yml` says.
- *pinned*: run the repo digests from `metadata.txt`.
- *pinned with tag fallback* (`tag_fallback`, issue #12): a service whose
  digest the registry no longer has ("manifest unknown",
  `docker.IsImageNotFound`) starts with its tag; network, login and
  permission errors never fall back. Listed on the job page
  (`result.unpinned`). Opt-in, never used by the rollback of an update.

How *pinned* works (`Pipeline.preparePinning`; `compose.yml` is never
modified). Steps 1–3 run after the restore and before the start, so a
failure leaves the stack stopped with the restored files.

1. Parse `metadata.txt` (every field validated; digests must match
   `^[a-z0-9./_-]+@sha256:[0-9a-f]{64}$`).
2. Per service with a digest: `EnsureImage` (keep if present, else
   `docker pull name@sha256:...`). Services without digest use
   `compose.yml` (warned).
3. Write an override file in the worker's temp directory:
   `services.<svc>.image: name@sha256:...`, `pull_policy: never`.
4. `docker compose --project-directory <stack> --file <main>
   [--file <override>] --file <pinned override> up -d --force-recreate`.
   With `--file` compose does no file lookup, so the worker repeats it
   (`stacks.MainFileNames()` and the `compose.override.*` names). A stack
   whose `.env` sets `COMPOSE_FILE` cannot be pinned.

Pinning applies to this one start only (issue #13). A later `compose up`
(by hand or **Up**) uses the tags again. The update check marks pinned
services; **Unpin now** and every update switch back to the tags. To keep a
version, write the digest into `compose.yml`. With "do not start" the
option has no effect; without `metadata.txt` a pinned restore fails before
the start.

## Update pipeline

Job type `update` (`Pipeline.Update`, update right), same queue, lock and
log as every job:

1. With a repository: check it (an unreachable repository fails the job
   before anything changes; a stack with a repository is never updated
   without backup, issue #43). The stack must have running services. Write
   `metadata.txt` (the versions **before** the update).
2. `docker compose pull --ignore-buildable --quiet -- <running services>`
   while the stack runs; failure ends the job with nothing changed. Then per
   running service: does the image the compose file names locally
   (`docker image inspect <ref>`) differ from the container's, or does the
   container run another reference (e.g. pinned by digest)? If no service
   changes, the job succeeds here with `result.unchanged` (no snapshots,
   nothing stopped).
3. With a repository: pre-stop snapshot. Then the downtime slot.
4. `compose stop`.
5. With a repository: final snapshot. Failure in 4–5 (or cancel before 6):
   `compose start` of the old containers, job fails.
6. `compose up --detach --force-recreate -- <running services>`, then wait
   until every service runs and is healthy (5 min; exited or unhealthy
   fails at once). `result.images_changed` lists the services now running
   another image id; their previous image ids go into
   `result.replaced_images` (kept by the host cleanup for a while).
7. Failure in 6:
   - with repository: **automatic rollback** = restore of the final
     snapshot, without safety snapshot, with pinned images (also after a
     cancel during 6; own 2 h limit). `result.rolled_back`.
   - without repository: **no rollback**, not even starting the old images
     (a new version may have migrated data). The stack stays as it is.

Without a repository an update needs the explicit confirmation "no backup
and no rollback" (`JobOptions.NoBackup`; checkbox plus dialog, for
schedules when the schedule is created). If the stack has a repository when
the job starts, it is backed up anyway; without repository and without
confirmation the job fails. Locally built images are not rebuilt.

### Update check

A read-only preview (`docker.CLI.CheckUpdates`), from the Status tab
(update right, CSRF, not audited: it changes nothing) or the overview's
"Check now" (audited `updates.check`):

1. `compose config/ps` and `docker image inspect` of each container's image
   (repo digests, version label, date, platform).
2. `docker buildx imagetools inspect --format '{{json .}}' -- <ref>` per
   image reference (at most 4 at a time, 2 min total): the digest the tag
   points to now. Nothing is pulled. Private registries need the manager's
   Docker client configuration.
3. Per service: *up to date*, *update available*, *unknown*, *not checked*
   (built locally or pinned in the compose file); containers started by
   digest are marked *pinned*.

References are compared normalized (`docker.NormalizeRef`: `nginx` =
`nginx:latest` = `docker.io/library/nginx:latest`), here, in the update
job and when choosing the digest for `metadata.txt`. Results are kept in
memory per stack (lost on restart). At most one check per user and three
in total at a time.

## Stop, start, restart, up, down

Job types queued from the Status tab (operate right), in a worker, with the
per-stack lock, audit and job log; **no backup**, no credentials.

- **Stop**: `compose stop`; never `down`, no `--remove-orphans`.
- **Start**: `compose start` of the services with a container, then a
  health wait (warning only). Defined services without container are
  created with `compose up` for just those. A stack without containers
  fails.
- **Up**: `compose up --detach` as by hand (missing images pulled first).
- **Down**: `compose down`; volumes, images and directory are kept (never
  `--volumes`).
- **Restart**: records the running services, stops, starts them again; the
  start is deferred before the stop. Refused when nothing runs.

The manager's own stack (`dispatch.Template.OwnStack`) has no Stop and no
Down (409): nobody could start it again from the UI. Restart works like a
self-backup.

## Compose editor

Admin-only "Compose" tab (a compose file is root-equivalent on the host).
It edits the main compose file only (not overrides or `.env`), as a plain
`<textarea>`; files over 256 KiB or not UTF-8 are read-only.

"Validate and apply" (`POST /stacks/{name}/compose`):

1. Line breaks normalized. Refused, text kept: empty, too large, not UTF-8,
   unchanged, or the file changed since it was loaded (the form carries its
   SHA-256). Without repository the "no backup and no rollback" checkbox is
   required.
2. The manager validates the text from a temp file **outside** the stack
   directory: `docker compose --project-directory <stack> --file <tmp>
   config --quiet`.
3. A `compose-apply` job is queued; the content goes to `job_compose`, the
   audit entry has checksum and size only. The manager never writes the
   file.

The dispatcher writes the content to `compose.new` in the job directory;
the worker checks its checksum and runs `Pipeline.ComposeApply`, which
shares the update sequence (`runChange`):

- the file on disk must still have the base checksum; it is saved as
  `compose.previous` in the job directory;
- with a repository pre-stop snapshot, stop, final snapshot; without, stop
  only. A stopped stack gets one snapshot and the new file and stays
  stopped;
- the file is replaced atomically (temp file in the stack directory, same
  mode and owner, fsync, rename);
- started: services that ran before and are still defined, plus new ones
  and defined ones without container; waited for: the previously running
  ones. Containers of removed services stay stopped as orphans;
- if they do not come up: rollback with a repository (brings back the old
  file), none without.

## Host cleanup

A host job (`cleanup`, runs alone, issue #19) that removes what updates
and compose changes leave behind. It never uses `docker ... prune`, never
touches volumes and never stops anything. The rules (`jobs.PlanOrphans`,
`jobs.PlanImages`) are shared by the worker and the manager's preview; the
job recomputes them.

1. **Orphan containers** of every discovered stack (after the project
   owner check): stopped ones are removed with `docker container rm -- <id>`
   (no `--force`), running ones logged.
2. **Dangling images** no container uses, unless an update or compose
   apply replaced them within `STACKBELAY_CLEANUP_IMAGE_MIN_AGE`
   (`keep_images` in the spec, from `result.replaced_images`, at most 500)
   or they were pulled or tagged within it. Removed with `docker image rm
   -- <id>` (no `--force`). A rollback that needs a removed version pulls
   it again by digest.

The admin Host tab shows a preview on request (`?preview=1`). Failed
removals are logged and fail the job at the end; the result records what
was removed and the bytes freed.

## Snapshot cache

The manager caches `restic snapshots --json` per repository in the
`snapshots` table (including restic's backup summary). Refreshing is
read-only, so the manager runs restic itself with the credentials in its
child's environment. Triggers: "Refresh" (at most once per 10 s per
stack), after jobs that created snapshots, and when the restore dialog
finds the cache too old. Snapshots gone from the repository are marked
`missing` and cannot be selected. The worker re-verifies the snapshot
before restoring.

A stack's snapshots are those with exactly one path whose last component is
the stack name and `hostname` = this host (or the source host,
`store.StackSnapshots`); the page counts the others it hides.

The Backups tab shows per snapshot the data it **added**
(`data_added_packed`) and the backup duration, and the stack size at the
last backup. **Pre-stop snapshots** are hidden by default (issue #35); a
listed snapshot includes the cost of the pre-stop snapshots before it.
"Show pre-stop snapshots" (`?prestop=1`) lists them; restoring one is
admin-only. **Size on disk** ("Calculate") walks the stack directory
read-only in the manager (bounded: one per stack, two in total, 5 min;
audit `stack.size`).

## Web UI

Server-rendered `html/template` pages (`internal/web/templates`,
`base.html` layout, `partials.html` shared parts) with HTMX for small
updates. Every HTMX form is also a normal form; an HTMX request gets a
fragment instead of a redirect.

- Actions not possible in the current state are shown **disabled** with a
  reason; only what the user has no right to is hidden.
- `static/forms.js` shows a busy spinner on submit and asks `data-confirm`
  questions; forms work without JavaScript.
- All times are shown in the manager's `TZ`; stored values are UTC.
- Light and dark follow `prefers-color-scheme`; colors are CSS variables
  in `static/style.css`.
- Stacks a user may not view, and removed stacks, answer 404. `{name}` must
  pass `stacks.ValidName` and exist in the database.
- Polls (status, admin jobs) send `X-Stackbelay-Poll` and do not extend the
  session. An HTMX request without session gets 401 with `HX-Redirect:
  /login`.
- Static assets are embedded; `{{asset "name"}}` appends a content hash
  (`?v=`), such URLs are cached as `immutable`, others `no-cache` with an
  ETag. Vendored: `htmx-2.0.11.min.js` (0BSD) and xterm.js 6.0.0 with
  addon-fit 0.11.0 (MIT, shell page only), license files next to them. To
  update, replace the file and keep the version in its name. HTMX is
  configured in `base.html` for the strict CSP (no eval, no scripts from
  responses, own origin only).

### Routes

| Route | Who | |
|---|---|---|
| `GET /healthz` | anyone | database check |
| `GET/POST /login`, `POST /logout` | anyone / logged in | session |
| `GET/POST /account/password` | logged in | change own password |
| `GET /` | logged in | overview: needs attention and the stack list |
| `GET /overview/attention` | logged in | attention block (fragment) |
| `POST /overview/check-updates` | logged in | update check of every running stack the user may update (audit `updates.check`) |
| `GET /stacks/{name}/state` | view | State cell (fragment) |
| `GET /stacks/{name}` | view | Status tab |
| `GET /stacks/{name}/status/live` | view | Status tab fragment, polled every 10 s |
| `GET /stacks/{name}/backups` | view | Backups tab |
| `POST /stacks/{name}/snapshots/refresh` | view | refresh the snapshot cache |
| `POST /stacks/{name}/size` | view | calculate the size on disk |
| `POST /stacks/{name}/backup` | backup | queue a backup |
| `POST /stacks/{name}/up`, `/start`, `/restart`, `/stop`, `/down` | operate | queue the job (no stop/down for the own stack) |
| `GET /stacks/{name}/logs`, `/logs/events` | logs | Logs tab and its stream |
| `GET /logs`, `/logs/events` | logs on each chosen stack | global log view and its stream |
| `GET /stacks/{name}/update` | update | update page |
| `POST /stacks/{name}/update/check` | update | update check |
| `POST /stacks/{name}/update` | update | queue an update |
| `GET /stacks/{name}/restore?snapshot=<id>` | restore | restore page |
| `POST /stacks/{name}/restore` | restore | queue a restore |
| `GET /jobs/{id}`, `/jobs/{id}/events` | view on the job's stack (host jobs: admin) | job page and stream |
| `POST /jobs/{id}/cancel` | the right of the job type (compose-apply: admin) | cancel |
| `GET /stacks/{name}/shell`, `/shell/ws` | admin, opt-in | container shell |
| `GET/POST /stacks/{name}/compose` | admin | compose editor, apply |
| `GET /stacks/{name}/settings` | admin | Settings tab |
| `POST /stacks/{name}/repository`, `/permissions`, `/source-host`, `/intent`, `/notify-muted` | admin | stack settings |
| `POST /stacks/{name}/forget` | admin | Remove stack |
| `POST /stacks/{name}/schedules`, `/schedules/enabled`, `/schedules/{id}/enabled`, `/schedules/{id}/delete` | admin | schedules |
| `GET/POST /admin/users`, `POST /admin/users/{id}`, `/admin/users/{id}/password` | admin | users |
| `GET /admin/jobs`, `/admin/jobs/live` | admin | all jobs (fragment polled every 5 s) |
| `GET /admin/host`, `POST /admin/host/cleanup`, `/admin/host/schedules...` | admin | host cleanup and its schedules |
| `GET/POST /admin/repositories`, `/admin/repositories/{id}`, `POST .../init`, `.../delete` | admin | repositories |
| `GET/POST /admin/import`, `POST /admin/import/confirm` | admin | Import stack |
| `GET/POST /admin/notifications`, `POST /admin/notifications/test` | admin | notifications |
| `POST /account/notify-mute` | admin | admin mute |
| `GET /admin/audit` | admin | audit log, 100 per page, `?before=<id>` |

Every state-changing route checks auth, the right, the CSRF token and
writes an audit entry (see `docs/security.md`).

### Overview

The start page shows **needs attention** (loaded lazily,
`notify.BuildAttention`, the same rules as the summary, see "Summary") for
the present stacks the user may view, each item linked to where it is
fixed, plus the stacks in standby. Below it the **stack list**: per stack
the state, the backup group (next scheduled run, repository, last
consistent snapshot, or the newer failed/running backup) and the update
group (next run, last check, last update that changed an image). Times are
relative with the full time as tooltip; job states are dots with a symbol.

Stacks whose directory **vanished** (`present = 0`, `seen_present = 1`) are
hidden unless `?all=1` ("Show stacks without directory (N)"). A stack
imported but never restored here is always listed as `not restored yet`.
Removed stacks are never listed.

The State cell loads lazily (`docker.CLI.StackOverview`: `compose config`,
owner check, `compose ps --all`; cached 5 s per stack, at most 4 loads at
a time):

| State | Meaning |
|---|---|
| missing | the stack directory is gone |
| busy: `<type>` | a job of the stack runs |
| not created | no containers |
| started | every service runs (and is healthy, if it has a healthcheck) |
| stopped | no container runs |
| degraded | some services run, or one is unhealthy or restarting (one-shot services that exited 0 are ignored) |
| legacy (compose v1) | containers from docker-compose v1, see "Stack discovery" |
| unknown | reading the state failed |

### Stack pages

Tabs, each shown only with the right and checked again by its handler:
**Status** (view; containers with state, health, image and update check
result, recent jobs, actions per right, per container links to its logs
and the shell), **Backups** (view), **Logs** (logs), **Compose** and
**Settings** (admin; repository, source host, intent, notification mute,
schedules, permissions, Remove stack). The update and restore pages have no
tab.

### Admin pages

Users, Jobs (running and queued jobs of all stacks, the 50 newest),
Repositories, Notifications, Import stack, Host (host cleanup) and Audit
log.

## Container logs

The Logs tab (logs right) shows the live output of all containers of a
stack; checkboxes filter per container in the browser
(`static/stacklog.js`), lines are ordered by their timestamp. ANSI colors
are converted on the server (`ansiHTML`) into fixed classes with escaped
text, no inline styles; other control sequences are removed.

- The manager runs `docker compose --project-directory <stack dir> logs
  --follow --timestamps --no-color --tail 500` itself (fixed arguments; the
  directory from discovery; after the project owner check).
- `GET /stacks/{name}/logs/events` streams SSE: `line` (event id = line
  timestamp), `end`, `failed`. Reconnects resume with `?since=`. Lines are
  cut at 16 KiB.
- Limits: 4 streams per user, 20 in total (429 beyond).
- Logs are **not** redacted, hence the separate right. A new stream is
  audited (`stack.logs`).

### Global log view

`GET /logs?stack=a&stack=b` (up to 4 stacks with the logs right) merges
their logs into one stream, with the same panel and limits (each stack
counts as one stream) and `--tail 100`. Rights are checked on every
(re)connect.

## Container shell

Opt-in (`STACKBELAY_ENABLE_SHELL=true`) and admin-only; without the
setting the links and routes do not exist.

- `GET /stacks/{name}/shell?container=<id>` shows xterm.js
  (`static/shell.js`) for a running container of the stack.
- `GET /stacks/{name}/shell/ws?container=<id>&csrf=<token>` is the
  WebSocket (`coder/websocket`): admin session, CSRF token, same origin, the
  container must belong to the stack and run.
- The manager runs `docker exec --interactive --tty --env
  TERM=xterm-256color <id> /bin/bash` (or `/bin/sh`) in a pty
  (`creack/pty`). Binary messages carry terminal data; a JSON text message
  resizes.
- The session ends with the shell, the browser, the manager, or within
  30 s after the login is no longer valid. No reconnect.
- Limits: 2 per admin, 10 in total. `shell.start`/`shell.end` are audited;
  keystrokes and output are not recorded.
- The shell page alone allows inline styles (xterm.js); scripts stay
  same-origin.

## Notifications

Push messages through [ntfy](https://ntfy.sh). Admins configure server,
topic, optional auth (stored encrypted) and which events to send on the
Notifications page; off while the topic is empty.

**Outbox.** `store.FinishJob` (and `ImportJob`) writes a `notify_events`
row in the job's transaction. The notifier goroutine reads it every 10 s
and deletes what does not become a message, so messages survive a restart
(e.g. the manager's own backup).

**Events** (`notify.Classify`): job type x failed/succeeded, plus *rolled
back* and *stack left down* (a failed job left services down that ran
before it, `result.services_down`). Cancelled jobs and updates without
change send nothing. Defaults: failures, rollbacks and left-down on,
successes off. Priority: left-down *urgent*, failures and rollbacks *high*.

**Grouping.** The notifier waits until 60 s pass without a new event (at
most 5 min), then sends one message: detailed for one event, one line per
event for several, cut below ntfy's 4 KB.

**Content.** `<emoji> <event> · <stack>`, host, time, the state the job
left the stack in and a classified reason (`notify.Reason`). No links, user
names, image tags, digests or raw errors (`docs/security.md`).

**Delivery.** ntfy JSON; retries with backoff from 1 min to 30 min; events
older than 24 h are dropped.

A stack muted on its Settings tab sends nothing.

### Summary

`notify.Summarizer` (own goroutine) sends a periodic summary on a cron
schedule in `TZ` (default daily 07:00), covering the time since the last
one, even when nothing happened (a missing summary means the manager is
down).

Content (`notify.BuildSummary`): a status line; **attention** for each
present, not muted, not standby stack: incomplete restore, no repository,
newest backup failed, no enabled backup schedule, no consistent backup
within `stale_days` (default 2), degraded, or stopped unless a stop job
stopped it (`store.StoppedOnPurpose`); then stacks with updates available
(the summary runs the update check and hands the results to the web
server). The intent drops what is intended (see "Stack intent"). Then
counts and details for backups, downtime caused by jobs, updates, changes,
restores, security events from the audit log, and data added per
repository. Attention is never cut; the rest is cut below 4 KB.

### Stack monitor

`notify.Monitor` polls every present stack once a minute (read-only
`StackOverview`, no `docker events`), skipping stacks with a running job.
It reports **confirmed transitions** (3 polls in a row, 2 for "started"),
stored in `stack_health` so a restart neither repeats nor misses one:

| Transition | Event |
|---|---|
| any → degraded | `stack.degraded` |
| started → stopped or not created | `stack.stopped` |
| started → unreadable | `stack.unreadable` |
| any → directory missing | `stack.missing` |
| bad → started, after an alert | `stack.recovered` |

No reminders; the first state seen is the baseline. A finished job that
left the stack stopped on purpose, or failed and reported it, sets a new
baseline. If no stack can be read (at least two stacks) for 3 polls, one
host event says Docker cannot be read, and one when it answers again.

### Stack intent

Per stack on the Settings tab (issue #51, audit `stack.intent`):

- **Backup**: *required* (default) or *not needed* (only a failed backup is
  reported).
- **Runs**: *always* (default); *on demand* (stopped is normal; instead of
  a schedule, a backup after each run is expected: "changed since last
  backup"); *standby* (nothing reported, listed with its note).

The monitor sends nothing for standby stacks and no `stack.stopped` for
on-demand ones. Job events are not affected. A disabled schedule is not an
intent ("no backup schedule" stays as a reminder).

### Admin mute

"🔕 Mute" in the header mutes the notifications of the admin's **own**
jobs: jobs created while it is active get `options.notify_muted`, and the
monitor skips stacks those jobs touched. It ends 5 minutes after the
admin's last non-poll request, on "Unmute", or on a manager restart (held
in memory, `notify.Mutes`). Audited (`notify.mute`, `notify.unmute`).

## Scheduler

`internal/scheduler` with `robfig/cron/v3`. A schedule only queues a job
(trigger `schedule`, no user, audit `job.create`); it runs through the same
queue and worker path as a manual job. Each schedule is enabled on its
own.

- Types: **backup**, **update** (on a stack without repository only with
  the stored "no backup and no rollback" confirmation,
  `schedules.no_backup`), **cleanup** (host schedule, Host tab).
- Expressions: 5 fields or descriptors (`@daily`, `@every 6h`); validated
  by `scheduler.Parse`: no seconds, no `TZ=` prefix, `@every` at least
  1 minute, at most 100 characters, must match some date. Evaluated in
  `TZ`.
- `Reload` after every change replaces all entries. `Fire` re-reads the
  schedule and skips it if disabled or deleted, or if a job of that type is
  already queued for the stack.
- Missed runs are not replayed.

## Stack discovery

Every direct subdirectory of `STACKS_ROOT` with a compose file is a stack;
its name is the directory name. The main file is the first regular file
(not a symlink) of `compose.yaml`, `compose.yml`, `docker-compose.yml`,
`docker-compose.yaml` (`stacks.MainFileNames()`). Discovery is the only
source of stack names besides Import stack.

The manager discovers at startup and every minute (`store.SyncStacks`:
new directories present, missing ones not present, changes logged; a
failed scan changes nothing).

**Compose project check.** Compose commands run in the stack directory
without `-f`, so overrides apply as by hand, and the project name is the
directory name (or `name:`). Before touching a stack, `docker.CLI` checks
that every container of that project was created from this directory
(label `com.docker.compose.project.working_dir`), so a same-named project
elsewhere is never touched. Containers of docker-compose v1 (no such label,
`com.docker.compose.version` `1.*`, also under v1's old project name) are
refused with `docker.ErrLegacyCompose`.

## Code structure for tests

The pipelines in `internal/jobs` depend on the interfaces `docker.Client`
and `restic.Runner`; the real implementations (`docker.CLI`, `restic.CLI`)
run the CLIs, tests use fakes. See the interface definitions in
`internal/docker/docker.go` and `internal/restic/restic.go`.

restic never inherits the full environment: it gets an allow-list
(`PATH`, `HOME`, `TMPDIR`, proxy and CA settings, `RESTIC_CACHE_DIR`, ...),
the repository location and its variables (`restic.BackendEnvVars`).
`RESTIC_PASSWORD_COMMAND` is not supported (configuration would become
command execution).

## Worker CLI

```
worker run <job-dir>
worker backup  <stack>
worker restore [--no-start] [--pin-images [--tag-fallback]] [--import] [--limit-download <KiB/s>] <stack> <snapshot-id>
worker update  [--no-backup] <stack>
worker stop|start|restart|up|down <stack>
worker cleanup [--image-min-age <duration>]
```

`run` is the manager's interface; the others are for manual use and
tests. Flags go before arguments. Exit codes: 0 success, 1 job failed, 2
usage or configuration error. Logs are JSON lines on stderr.

Environment: `STACKS_ROOT` (required), `STACKBELAY_HOSTNAME` (set it in a
container: `os.Hostname()` is random there), `RESTIC_REPOSITORY` and
`RESTIC_PASSWORD_FILE`/`RESTIC_PASSWORD` (required except for `update
--no-backup`, stop, start, restart, up, down and cleanup), backend
variables (redacted from output), and `STACKBELAY_JOB_TIMEOUT`,
`STACKBELAY_DOWNTIME_TIMEOUT`, `STACKBELAY_LOCK_WAIT`,
`STACKBELAY_LOG_LEVEL` as for the manager.

End-to-end tests against the local Docker daemon (`scripts/`):
`e2e-local.sh` (worker with a local repository, `KEEP=1` keeps the
files), `e2e-dispatch.sh` (manager with real workers through the web UI),
`e2e-self.sh` (self-backup), `e2e-update.sh` (update and compose apply,
with and without rollback), `e2e-migrate.sh` (moving a stack between two
simulated hosts).
