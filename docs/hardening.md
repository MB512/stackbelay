# Hardening

StackBelay controls Docker through the Docker socket, which is equivalent
to root on the host. Its design keeps web users from turning that into
arbitrary commands (see [Security model](security.md)). The steps below
protect the rest: your backups, the stored credentials and the admin
accounts.

## Append-only repositories

Ransomware that takes over a host also gets the credentials of its
repository. With a normal repository it can then delete or encrypt the
backups as well, and the backups are lost exactly when you need them.

The safest setup is the
[rest-server](https://github.com/restic/rest-server) in **append-only**
mode: clients can add snapshots but never delete or rewrite them. Whatever
happens on the host, the snapshots taken before the attack stay intact.

```yaml
services:
  rest-server:
    image: restic/rest-server
    environment:
      OPTIONS: "--append-only --private-repos"
    volumes:
      - /volume1/restic:/data
```

- `--append-only`: no client can delete or change existing data.
- `--private-repos`: each user can only reach repositories below
  `/<user>/`. Give every host its own rest-server user.

StackBelay never runs `forget`, `prune` or anything else that deletes
snapshots, so it works unchanged with an append-only server. The other
side of that: **retention has to happen on the server**, with a separate
access the clients do not have. Otherwise the repositories only grow.
[BelayPoint](https://github.com/MB512/belaypoint) does exactly that: it
runs next to the rest-server, works on the repository files directly and
runs `forget`, `prune` and `check` on a schedule.

### Retention decides how far back you can go

Append-only protects the snapshots only until the server-side `forget`
removes them. Ransomware is often noticed days or weeks later, and the
snapshots taken in between already contain encrypted files. Choose a
retention that keeps clean snapshots longer than an attack could go
unnoticed, e.g. daily snapshots for weeks and monthly ones for a year.

An attacker with the client's credentials can still **add** snapshots.
A policy that only keeps the last *n* snapshots can be flooded until the
good ones fall out of it. Prefer rules per day, week, month and year, and
watch what `forget` removes (BelayPoint reports it): an unusual number of
removed or new snapshots is a warning sign.

While maintenance holds a lock, backups wait up to `STACKBELAY_LOCK_WAIT`
(default 30 minutes). Plan maintenance windows outside the backup
schedules.

### Other backends

| Backend | Protection against a compromised host |
|---|---|
| rest-server with `--append-only` | snapshots cannot be deleted or changed by clients (recommended) |
| S3 with versioning and Object Lock | deleted or overwritten objects can be recovered within the lock period; the protection depends on the bucket configuration |
| any repository the client can write and delete in | none: whoever controls the host controls its backups |

## TLS and network

- Publish the port on `127.0.0.1` only and put a TLS reverse proxy in front
  of it. StackBelay refuses logins over plain HTTP.
- Never set `STACKBELAY_ALLOW_INSECURE_HTTP=true` outside a first test.
- If possible, do not expose the UI to the internet at all; use a VPN or
  an access-controlled proxy.

## Accounts and rights

- Admins have root-equivalent power (compose editor, optional shell). Keep
  their number small and their passwords strong.
- Give users only the rights they need per stack (see
  [Users and rights](users.md)).
- Leave the container shell off (`STACKBELAY_ENABLE_SHELL` unset) unless
  you need it.

## Keep the secret key out of the backups

By default `data/secret.key` lies inside StackBelay's own stack, so it is
part of that stack's backups (protected by the repository password). That
makes restoring StackBelay simple. To keep the key in no backup at all,
store it outside `STACKS_ROOT`:

```sh
sudo install -d -m 700 /etc/stackbelay
openssl rand -base64 32 | sudo tee /etc/stackbelay/secret.key >/dev/null
sudo chmod 600 /etc/stackbelay/secret.key
```

On an existing installation, move the generated key there instead
(`sudo mv data/secret.key /etc/stackbelay/secret.key`): a new key would not
match the database.

```yaml
    environment:
      STACKBELAY_SECRET_KEY_FILE: /run/secrets/stackbelay.key
    volumes:
      - /etc/stackbelay/secret.key:/run/secrets/stackbelay.key:ro
```

## Keep the passwords somewhere else

A backup is only as good as its password. Store every repository password
(and the secret key) outside the backed-up hosts, e.g. in a password
manager. Without them, neither StackBelay nor restic can read the
snapshots.

## Notifications

On a public ntfy server, anyone who knows the topic can read the messages.
Use a long, random topic or a protected topic with
`STACKBELAY_NTFY_TOKEN`. Messages never contain credentials, links or raw
errors.
