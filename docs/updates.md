# Updates with rollback

![Update page](images/update.png)

An update pulls newer images and recreates the services, with a backup
right before and an automatic rollback if the new versions do not come
up. Needs the update right on the stack.

## Update check

**Check for updates** on the Status tab (or **Check now** on the overview
for every stack) asks the registries which digest each tag points to now.
Nothing is pulled. Each service is shown as *up to date*, *update
available*, *unknown*, *not checked* (built locally or pinned in the
compose file) or *pinned* (started by digest after a pinned restore).

## What an update does

1. Pull the images of the running services while the stack keeps running.
   If no image changed, the job ends here: nothing is stopped or backed
   up.
2. Back up as usual: snapshot while running, stop, final snapshot.
3. `docker compose up --force-recreate` with the new images, then wait
   until every service runs and is healthy (5 minutes).
4. If they do not come up: **automatic rollback**, a restore of the
   final snapshot from step 2 with the previous image versions pinned.

A stack with a repository is **only updated with a backup**: if the
repository is unreachable, the update fails before anything changes.

A stack without a repository can still be updated after the explicit
confirmation "no backup and no rollback". If the new version fails, the
stack stays as it is: starting the old images could be wrong after the
new version migrated its data.

Locally built images are not rebuilt.

## Schedules

Update schedules are set on the stack's Settings tab, next to the backup
schedules. Without a repository, the confirmation "no backup and no
rollback" is given when the schedule is created.

## Private registries

The update check, updates and pinned restores need the registry
credentials: see [Configuration](configuration.md#private-registries).

Internals: [Architecture](architecture.md#update-pipeline).
