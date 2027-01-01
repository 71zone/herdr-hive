---
type: Concept
title: Schedule
description: Messages and cells the keeper sends on a timer (hive every, hive at), with an optional check command, idle hold, dedupe and a rate cap.
tags: [keeper, queen, timer]
generated: { by: omp/claude-opus-5-5, at: 2026-12-14T00:00:00Z }
status: stable
sources:
  - id: schedule
    resource: ../../../cmd/hive/schedule.go
  - id: engine
    resource: ../../../cmd/hive/engine.go
---

# Definition

A schedule job is a message (to the queen or a bee) or a cell that the [keeper](keeper.md) sends on a timer. Jobs are kept in `state.json` (`jobs`), so they survive a keeper restart. [^schedule]

Use a job instead of polling in a session: a queen or bee that loops on `sleep` and a status command spends tokens at every turn, while a job whose check finds nothing new costs no tokens at all.

# Create

| Command | Fires |
|---|---|
| `hive every DUR ...` | Every DUR (minimum `1m`), the first time DUR after the command. |
| `hive at +DUR ...` / `hive at 2026-12-24T09:00:00Z ...` | Once, at that time. The time must be in the future. |
| `hive at --cron "m h dom mon dow" ...` | At each matching minute, in the keeper's local time. Fields take `*`, `N`, `N-M`, `*/S`, `N-M/S` and comma lists; day of month and day of week match like Vixie cron (either one when both are set). Names (`MON`, `JAN`) are not supported. |

Each takes one of:

- `--tell queen|BEE TEXT`: send TEXT as `[hive] schedule #ID: TEXT`.
- `--cell TITLE --to BEE [--spec FILE|NAME]`: add that cell (the spec is read once, when the job is made; a bare NAME is read from `.hive/specs/`). The shared preamble (`cells.preamble`, default `.hive/specs/_common.md`) goes before it, as with `hive cell add`, read at each fire. No new cell while the last cell the job added is still open. A one-shot job that cannot add its cell (an unreadable preamble, a bee no longer in hive.yaml) stays, with the error in `hive schedule list` and one `schedule_error` event, and tries again every keeper pass until it adds the cell or you `rm` it; its `--when` has passed, so that command does not run again.

# Check command

`--when CMD` runs `sh -c CMD` at each fire, in the directory where `hive every` or `hive at` ran, with the `guards.verify_timeout_s` timeout, which stops every process CMD started. It runs in the background; the keeper reads the result on a later pass.

- Exit code not 0: nothing is sent.
- Exit 0 with no output: the message is sent.
- Exit 0 with output: the message is sent only when the output (trimmed, last 20 lines) differs from the output of the last message or cell the job sent. The output is appended to the message, or to the cell spec under ``Output of `CMD`:``.

While a check still runs, the job skips its next fires. A check that a keeper restart lost, or that ends while the job is paused, is dropped: a repeating job runs it again at its next fire, a one-shot runs it again (after `resume`, if paused).

# Delivery

- **Idle hold.** A message waits until its target reads `idle` (or `done`). The queen also must have had no other keeper prompt in the same pass and no queued notices; a bee also must not run a cell. A held job that fires again replaces its message with the newest one, and the count shows as `(fired N times while you were busy; latest)`. The held messages of several jobs for one target go out as one prompt (`[hive] schedule:` and one `#ID: text` line each).
- **Rate cap.** One job sends at most `guards.schedule_max_per_hour` messages or cells (default 6) in any hour. A fire beyond it is dropped, with one `schedule_capped` event per hour.
- **Missed times.** A one-shot job whose time passed while the keeper was down fires once when it starts. A repeat more than 2 minutes late skips to its next time (`schedule_missed` event): it never backfills.

# Manage

`hive schedule list [--json]` shows every job: schedule, next time, target, state (`waiting`, `checking`, `held`, `paused`), messages sent in the last hour and the last error. `hive schedule pause ID` stops a job and keeps its held message, `hive schedule resume ID` sends that message and starts the job again from its next time, `hive schedule rm ID` removes it. A one-shot job removes itself once it fired and delivered.

# Events

`schedule_sent`, `schedule_cell`, `schedule_capped`, `schedule_missed` and `schedule_error` go to `events.jsonl` and the keeper log. None of them prompts the queen; the scheduled message itself is the only prompt. See [engine](../components/engine.md#events).

[^schedule]: checkSchedules, pollJobCheck, jobResult, deliverSchedules
