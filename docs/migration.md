# Move a stack to another host

![Import stack](images/import.png)

A repository shared by two hosts is enough to move a stack from host A to
host B, or to rebuild a host after a failure. Both hosts run StackBelay;
B needs access to A's repository.

## Steps

1. **On B: Admin -> Import stack.** Pick a configured repository or enter
   a new one. StackBelay lists the stacks and hosts it finds in the
   snapshots. Choose the stack and A as source host.
2. **First restore on B**, without starting. The stack directory is
   created; nothing that exists is overwritten. Large stacks take a while,
   but A keeps running.
3. **Sync again** as often as you like: restores of A's newer snapshots
   only download what changed, so each sync is faster.
4. **Take over:** back up the stack on A one last time and stop it there,
   then restore that snapshot on B with **Start the stack after restoring** and pinned image
   versions. The downtime is that last backup and the last, small sync.
5. On B, set the stack's **source host** back to B (Settings tab), add a
   schedule and user rights.

Until step 5, the stack's Backups tab on B lists A's snapshots. Backups
made on B always use B's host name.

## Check before taking over

The restore page lists what can differ between hosts:

- user and group ids of the files,
- published ports already in use on B,
- external networks that do not exist on B,
- bind mounts outside the stack directory (not in the backup).

A stack imported but never restored is listed as *not restored yet* on the
overview. **Remove stack** on its Settings tab removes the entry again once
no directory exists.

Internals: [Architecture](architecture.md#restore-from-another-host).
