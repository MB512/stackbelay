# Restore

![Restore page](images/restore.png)

Pick a snapshot on the stack's Backups tab and choose **Restore**. Needs
the restore right on the stack.

## What happens

1. The stack is stopped.
2. A **safety snapshot** (`pre-restore`) of the current state is taken.
   Nobody can skip it: it is the way back if the restore was a mistake.
3. The snapshot is restored **in place**: only files that differ are
   downloaded and rewritten, files that did not exist at backup time are
   removed. A large stack is therefore restored quickly, and an
   interrupted restore continues where it stopped when you run it again.
4. The services that ran at backup time are started again
   (`compose up --force-recreate`; volumes are kept).
5. Their health is checked and reported.

If the restore fails half-way, the stack stays stopped and is marked
*restore incomplete*. Until a restore completes, no backup, update or start
runs on it, so a partly restored stack is never started or backed up as
valid. The job log says how to go on: restore again, or restore the safety
snapshot.

## Image versions

| Option | Starts with |
|---|---|
| Tags (default) | the images the compose file names, as `docker compose up` would |
| Pinned | the exact image digests from backup time (`metadata.txt`) |
| Pinned with tag fallback | the digests; a service whose digest the registry no longer has starts with its tag |

Pinning applies to this one start only; `compose.yml` is never changed. A
later **Up** or update uses the tags again. The Status tab marks pinned
services, and **Unpin now** switches back to the tags. To keep a version
for good, write its digest into the compose file.

Locally built images have no digest and always use the compose file.

## Other options

- **Start the stack after restoring**: switch it off to restore the files
  only; the stack stays stopped.
- **Limit download** in MiB/s, for restores over a slow line.

Restoring snapshots of another host is admin-only, see
[Move a stack to another host](migration.md).

Internals: [Architecture](architecture.md#restore-pipeline).
