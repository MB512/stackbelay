# Users and rights

![Users admin page](images/users.png)

**Admins** manage users, repositories, schedules and rights, and may do
everything on every stack. Other users see only the stacks they have at
least one right on; everything else answers "not found".

## Rights per stack

| Right | Allows |
|---|---|
| Backup | **Back up now** |
| Restore | restoring the stack's own snapshots |
| Update | update check and updates |
| Operate | up, start, restart, stop, down (no backup) |
| Logs | live container logs (not redacted) |

Rights are granted on the stack's Settings tab (admin). Actions a user may
not run are hidden; actions not possible right now are shown disabled with
the reason.

Admin-only: the compose editor, the container shell, host cleanup,
importing stacks and restoring another host's snapshots.

## Accounts

- On the first start, user `admin` gets a random password, printed once in
  the container log. It must be changed at the first login.
- Passwords: 12 to 256 characters. After 5 failed logins the account is
  locked for a growing time, up to 15 minutes.
- Disabling a user ends their sessions. There is always at least one
  active admin.

## Audit log

**Admin** -> **Audit log** records logins, failed logins, every job
(manual and scheduled), restores, and every change of rights, schedules
and repositories. It never contains secrets.

## Configuration

| Variable | Meaning |
|---|---|
| `STACKBELAY_SESSION_TTL` | session lifetime, default `12h` |

Internals: [Security model](security.md), [Data model](data-model.md).
