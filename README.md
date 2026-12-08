# StackBelay

> Never climb without a belay. Never update without a backup.

Self-hosted web app that backs up Docker Compose stacks to
[restic](https://restic.net) repositories, with the stack stopped so the
backup is consistent, and restores, updates and moves them.

![StackBelay overview](docs/images/overview.png)

## Quick start

You need a Linux host with Docker Engine and the Compose plugin, a TLS
reverse proxy and a restic repository: a
[rest-server](https://github.com/restic/rest-server) (recommended, in
append-only mode, managed e.g. with
[BelayPoint](https://github.com/MB512/belaypoint)) or S3.

`/home/docker/stackbelay/compose.yml`:

```yaml
services:
  stackbelay:
    image: ghcr.io/mb512/stackbelay:0.1
    restart: unless-stopped
    environment:
      STACKS_ROOT: /home/docker
      STACKBELAY_HOSTNAME: myhost
    ports:
      - "127.0.0.1:8080:8080"
    volumes:
      - /home/docker:/home/docker
      - /var/run/docker.sock:/var/run/docker.sock
      - ./data:/data
```

```sh
docker compose up -d
docker compose logs stackbelay | grep "INITIAL ADMIN PASSWORD"
```

Keep a copy of the generated `data/secret.key` outside this host: without
it the stored repository passwords cannot be decrypted. Next steps:
[Backups](docs/backups.md#getting-started).

Version 0.1: use it next to, not instead of, a backup strategy you
already trust until it has proven itself on your hosts.

## Features

- [**Consistent backups**](docs/backups.md) per stack, on a schedule or by
  hand: snapshot while running, short stop, final snapshot, restart in
  every case.
- [**Restore**](docs/restore.md) in place after a safety snapshot,
  optionally with the image versions from backup time.
- [**Updates with rollback**](docs/updates.md): pull, back up, recreate,
  roll back if the services do not come up.
- [**Move stacks between hosts**](docs/migration.md) through a shared
  repository, with a short final downtime.
- [**Overview and status**](docs/overview.md): what needs attention,
  container states, live logs, start and stop.
- [**Users and rights**](docs/users.md) per stack, with audit log.
- [**Notifications**](docs/notifications.md) of failed jobs through ntfy,
  plus a heartbeat.
- [**Admin tools**](docs/admin-tools.md): compose editor with backup,
  container shell, host cleanup.
- [**Append-only safe**](docs/hardening.md#append-only-repositories):
  StackBelay never deletes snapshots, so a compromised host cannot destroy
  its backups.

## Documentation

[Configuration](docs/configuration.md) ·
[Hardening](docs/hardening.md) ·
[Architecture](docs/architecture.md) ·
[Security model](docs/security.md) ·
[Development](docs/development.md) ·
[Changelog](CHANGELOG.md)

Planned features, bugs and design discussions:
[GitHub issues](https://github.com/MB512/stackbelay/issues).

## Related projects

- [restic](https://restic.net): the backup program StackBelay drives
- [rest-server](https://github.com/restic/rest-server): restic's HTTP
  server, with append-only mode
- [BelayPoint](https://github.com/MB512/belaypoint): manages a
  rest-server (users, `forget`, `prune`, `check`), the server-side half
  of StackBelay's backups

## License

[MIT](LICENSE)
