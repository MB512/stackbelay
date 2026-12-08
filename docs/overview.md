# Overview and stack status

## Overview

![Overview](images/overview.png)

The start page shows first what **needs attention**, each item linked to
where it is fixed:

- failed backups, backups older than `STACKBELAY_BACKUP_MAX_AGE`, stacks
  never backed up, without repository or without backup schedule;
- degraded stacks, and stopped ones that nobody stopped on purpose;
- incomplete restores;
- available updates (from the last update check; **Check now** checks
  every running stack).

Below it, every stack with its state (started, stopped, degraded, …), next
scheduled run, last backup and last update.

**Stack intent** (Settings tab) tells the overview what is normal for a
stack: backup *required* or *not needed*; runs *always*, *on demand*
(stopped is fine) or *standby* (listed separately with a note, nothing
reported).

## Status page

![Status tab of a stack](images/status.png)

Per stack: containers with state, health, image and update check result,
recent jobs, and the actions the user has rights for: **Back up now**,
**Update…**, **Up**, **Start**, **Restart**, **Stop**, **Down**. Stop,
start and the others run as jobs, without backup. StackBelay's own stack
has no Stop and Down: nobody could start it again from the UI.

## Container logs

![Logs tab](images/logs.png)

The Logs tab streams the live output of all containers of a stack, with a
filter per container. **Logs** in the menu merges the logs of up to four
stacks into one view. Logs are not redacted, so viewing them is a right of
its own.

## Jobs

Every job has a page with its progress (phase, pending services, transfer
progress) and a live log. **Admin** -> **Jobs** shows running and queued
jobs of all stacks.

## Configuration

| Variable | Meaning |
|---|---|
| `STACKBELAY_BACKUP_MAX_AGE` | a last good backup older than this needs attention, default `48h` |
| `STACKBELAY_JOB_LOG_RETENTION` | job logs are deleted after this, default `2160h` (90 days), `0` keeps them |
| `TZ` | time zone of all times shown |

Internals: [Architecture](architecture.md#web-ui).
