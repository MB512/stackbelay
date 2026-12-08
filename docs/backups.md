# Backups

![Backups tab of a stack](images/backups.png)

A *stack* is a directory under `STACKS_ROOT` with a compose file
(`compose.yaml`, `compose.yml`, `docker-compose.yml` or
`docker-compose.yaml`). StackBelay backs up the whole directory, including
bind-mounted data inside it, with the stack stopped. The backup is
therefore consistent without database-specific dumps.

Not backed up: bind mounts outside the stack directory and named volumes.

## Getting started

1. Open the UI through your reverse proxy, log in as `admin` with the
   password from the log and set a new one.
2. **Admin** -> **Repositories**: add a repository (name, location,
   password). If nothing exists at the location yet, **Initialize
   repository** creates it.
3. Per stack, **Settings**: choose the repository, add a backup schedule
   and grant user rights.
4. **Back up now** on the stack's Status tab. The job page shows progress
   and the live log.

## How a backup works

1. `metadata.txt` is written into the stack directory: image digests and
   which services run. A restore uses it to start the same services, with
   the same image versions if you want.
2. **Snapshot while the stack runs** (`pre-stop`). Not consistent, but it
   moves most of the data, so the next step is fast.
3. `docker compose stop`.
4. **Final snapshot** (`final`): the consistent one. Only the changes since
   the pre-stop snapshot are read.
5. `docker compose start`. This happens **in every case**, also when the
   backup fails, is cancelled or times out.

The downtime is only steps 3 to 5. It is limited by
`STACKBELAY_DOWNTIME_TIMEOUT`; when that runs out, the snapshot is aborted
and the stack is started again.

![Job page with live log](images/job-log.png)

## Repositories

Admins manage repositories in one place, and each stack picks one.
Several stacks and hosts may share a repository; restic keeps them apart by
path and host. Changing a repository (e.g. a new location per year) applies
to every stack using it from its next job on.

![Repositories admin page](images/repositories.png)

| Type | Location | Credentials |
|---|---|---|
| REST server | `rest:https://backup.example.com/user/repo` | user and password in separate fields, never in the URL |
| S3 | `s3:https://s3.example.com/bucket/path` | access key id, secret key, region |
| Other | any restic location (e.g. `b2:`, `azure:`, `gs:`) | restic's environment variables for that backend |

SFTP and local paths are not supported: the worker containers have no SSH
keys and no mounts for them.

Passwords and secret keys are stored encrypted and never sent back to the
browser; an empty field keeps the stored value.

**Locks.** While the repository owner runs `forget`, `prune` or `check`
(e.g. [BelayPoint](https://github.com/MB512/belaypoint)), the repository is
locked. Backups wait up to `STACKBELAY_LOCK_WAIT`; a backup that still
finds it locked ends **before** stopping the stack.

## Schedules

Per stack, on the Settings tab: cron expressions such as `0 3 * * *` or
`@daily`, in the time zone `TZ`. Each schedule can be switched on and off.
Jobs are queued; one job per stack runs at a time, at most
`STACKBELAY_MAX_JOBS` in total, and at most `STACKBELAY_MAX_DOWNTIMES`
stacks are stopped at the same time. Missed runs are not repeated.

![Settings tab with schedules](images/schedules.png)

## Snapshots and sizes

The Backups tab lists the stack's snapshots with the data each one
**added** and how long it took, plus the stack size at the last backup.
Pre-stop snapshots are hidden by default. **Calculate** measures the size
on disk.

## Backing up StackBelay itself

Backups run in a short-lived **worker container**, separate from the
manager. StackBelay can therefore back up and restore its own stack like
any other: the worker stops the manager, takes the snapshot and starts it
again. Its database and `data/secret.key` are part of that backup
(protected by the repository password). To keep the key out of every
backup, see [Hardening](hardening.md#keep-the-secret-key-out-of-the-backups).

## Configuration

| Variable | Meaning |
|---|---|
| `STACKBELAY_MAX_JOBS` | jobs running at the same time, default `3` |
| `STACKBELAY_MAX_DOWNTIMES` | stacks stopped by jobs at the same time, default `1` |
| `STACKBELAY_DOWNTIME_TIMEOUT` | limit from stop to final snapshot, default `1h` |
| `STACKBELAY_LOCK_WAIT` | wait for a locked repository, default `30m`, `0` = fail at once |
| `STACKBELAY_JOB_TIMEOUT` | hard limit for one job, default `48h` |
| `STACKBELAY_BACKUP_MAX_AGE` | the overview reports older backups, default `48h` |
| `TZ` | time zone of the schedules, e.g. `Europe/Berlin` |

All variables: [Configuration](configuration.md). Internals:
[Architecture](architecture.md#backup-pipeline).
