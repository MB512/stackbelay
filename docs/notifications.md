# Notifications

<img src="images/notification.png" alt="Notification on a phone" width="360">

## Failed jobs

With `STACKBELAY_NTFY_URL` set, every failed job is reported through
[ntfy](https://ntfy.sh). Successful jobs send nothing.

- A job that left a stack **down** is sent with priority *urgent*;
  rolled-back updates and compose changes are named as such.
- Failures close together are grouped into one message.
- Messages contain host, stack, job type, time, the state the stack was
  left in and a short reason. No links, user names, image names or raw
  errors: on a public ntfy server, anyone who knows the topic can read
  them. Use a long, random topic name or a protected topic with a token.
- A failure is kept until it was sent, also across a restart (e.g. while
  StackBelay backs up its own stack).

Test it:

```sh
docker compose exec stackbelay /app/manager notify-test
```

## Heartbeat

Notifications only report failed jobs, so a manager that is down stays
silent. With `STACKBELAY_HEARTBEAT_URL` set, the manager requests that URL
once a minute while it works. A dead man's switch such as
[Healthchecks.io](https://healthchecks.io) (works behind NAT) or an Uptime
Kuma push monitor alerts when the requests stop.

Set the grace period there longer than the manager is stopped during the
backup of its own stack (up to `STACKBELAY_DOWNTIME_TIMEOUT`, usually a few
minutes), e.g. 30 minutes.

Alternatively, an uptime monitor that can reach the manager can watch
`/healthz`.

## Configuration

```yaml
    environment:
      STACKBELAY_NTFY_URL: https://ntfy.sh/my-secret-topic
      STACKBELAY_NTFY_TOKEN: tk_...                # only for protected topics
      STACKBELAY_HEARTBEAT_URL: https://hc-ping.com/<uuid>
```

| Variable | Meaning |
|---|---|
| `STACKBELAY_NTFY_URL` | ntfy topic URL; unset: no notifications |
| `STACKBELAY_NTFY_TOKEN` | ntfy access token, if the topic needs one |
| `STACKBELAY_HEARTBEAT_URL` | requested with GET once a minute; unset: off |
| `STACKBELAY_HOSTNAME` | named in the messages (up to the first dot) |

Internals: [Architecture](architecture.md#notifications).
