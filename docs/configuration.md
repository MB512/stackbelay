# Configuration

## Requirements

- Linux host with Docker Engine and the Compose plugin. Docker Desktop is
  not supported for jobs (see [Architecture](architecture.md#mounts)).
- All stacks below one directory (`STACKS_ROOT`), one directory per stack.
- One or more restic repositories: rest-server, S3 or another restic
  backend except SFTP and local paths (see
  [Backups](backups.md#repositories)).
- A TLS reverse proxy in front of the web UI. StackBelay speaks plain HTTP
  and refuses logins without TLS.

Not supported: Windows hosts, Kubernetes, retention (`forget`/`prune`, see
[Hardening](hardening.md#append-only-repositories)).

## Full example

[`deploy/compose.example.yml`](../deploy/compose.example.yml) shows every
optional setting, commented.

## Mounts

| Mount | Why |
|---|---|
| `STACKS_ROOT`, at the **same path** inside and outside | the workers and `docker compose` must see the stacks where the Docker daemon sees them |
| `/var/run/docker.sock` | to run compose and start worker containers; equivalent to root on the host |
| `./data:/data` | database and job logs; inside StackBelay's own stack directory, so it is part of its backups |

## Environment variables

| Variable | Meaning |
|---|---|
| `STACKS_ROOT` | absolute stacks root, mounted at the same path in the container (required) |
| `STACKBELAY_HOSTNAME` | name of this Docker host, recorded in every snapshot and named in notifications (required) |
| `STACKBELAY_SECRET_KEY_FILE` / `STACKBELAY_SECRET_KEY` | 32-byte key, base64; at most one. Default: `<STACKBELAY_DATA_DIR>/secret.key`, generated on the first start |
| `STACKBELAY_DATA_DIR` | database and job files, default `/data` |
| `STACKBELAY_LISTEN` | listen address, default `:8080` |
| `STACKBELAY_SESSION_TTL` | session lifetime, default `12h` |
| `STACKBELAY_ALLOW_INSECURE_HTTP` | accept logins over plain HTTP (testing only), default `false` |
| `STACKBELAY_WORKER_IMAGE` | image for worker containers, default: the manager's own image |
| `STACKBELAY_JOB_TIMEOUT` | hard limit for one job, e.g. `72h`, default `48h`; a job running longer is stopped (the stack is restarted as after any failure) |
| `STACKBELAY_MAX_JOBS` | jobs running at the same time across all stacks (disk and network load), default `3` |
| `STACKBELAY_MAX_DOWNTIMES` | jobs that may keep a stack stopped at the same time, default `1`: a backup or update takes its snapshot while the stack runs and only then waits for this slot |
| `STACKBELAY_DOWNTIME_TIMEOUT` | limit for the time a backup or update keeps a stack stopped until its final snapshot, default `1h`; when it runs out, the stack is started again (the job fails) |
| `STACKBELAY_LOCK_WAIT` | how long a job waits while the repository is locked by maintenance (e.g. a prune by BelayPoint), default `30m`, `0` = fail at once |
| `STACKBELAY_JOB_LOG_RETENTION` | logs of jobs finished longer ago are deleted (the job list keeps the jobs), default `2160h` (90 days), `0` keeps them forever |
| `STACKBELAY_CLEANUP_IMAGE_MIN_AGE` | host cleanup keeps images replaced by an update less than this long ago, whole hours, default `168h` |
| `STACKBELAY_ENABLE_SHELL` | `true` gives admins a shell in stack containers, default `false` |
| `STACKBELAY_NTFY_URL` | ntfy topic URL for failed jobs; unset: no notifications |
| `STACKBELAY_NTFY_TOKEN` | ntfy access token, if the topic needs one |
| `STACKBELAY_HEARTBEAT_URL` | requested with GET once a minute while the manager works, e.g. a Healthchecks.io ping URL; unset: off |
| `STACKBELAY_BACKUP_MAX_AGE` | the overview lists a stack whose last good backup is older, default `48h` |
| `STACKBELAY_LOG_LEVEL` | `debug`, `info`, `warn`, `error` |
| `TZ` | time zone of the schedules and of all times shown, e.g. `Europe/Berlin` (default UTC); an unknown zone stops the start |

## Secret key

On the first start StackBelay generates `data/secret.key` (mode 0600). It
encrypts the stored repository passwords. **Keep a copy outside the
host.** Without it the passwords cannot be decrypted, and StackBelay
refuses to start with a database whose key is missing or wrong instead of
creating a new one.

To keep the key out of StackBelay's own backups, see
[Hardening](hardening.md#keep-the-secret-key-out-of-the-backups).

## Private registries

To pull images from a private registry (updates, pinned restores, the
update check), give the manager a Docker client configuration with the
registry credentials, read-only. The manager passes the same mount to
every worker.

```sh
sudo DOCKER_CONFIG=/etc/stackbelay/docker docker login registry.example.com
```

```yaml
    volumes:
      - /etc/stackbelay/docker:/root/.docker:ro
```

The file must contain the credentials itself (`"auths"`): credential
helpers such as `credsStore: desktop` or `pass` do not exist inside the
containers.

## Image tags

`ghcr.io/mb512/stackbelay` for linux/amd64 and linux/arm64. It contains the
manager (web UI, scheduler) and the worker.

| Tag | Meaning |
|---|---|
| `<major>.<minor>.<patch>`, `<major>.<minor>`, `latest` | releases |
| `dev` | untested development build, moved to each new one (the UI shows `dev-<commit>`); not for production |
