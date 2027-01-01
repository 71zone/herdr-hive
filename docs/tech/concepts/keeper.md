---
type: Concept
title: Keeper
description: The background process that dispatches cells, checks commits and sends reminders.
tags: [daemon]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: main
    resource: ../../../cmd/hive/main.go
---

# Definition

The keeper is `hive keeper`, a loop that runs `Tick` every 3 seconds (`--every` changes it). Each pass runs under the state lock, appends new events to `events.jsonl` and prints them to the log. [^main]

# Start and stop

- `hive up` and `hive adopt` start it as a **detached background process**: own session (`Setsid`), no terminal, output in `<state>/<project>/keeper.log`. They wait up to 5 seconds for `keeper.pid` to appear with a live keeper.
- Only one keeper runs per project. A second `hive keeper` fails with the pid of the first.
- `hive down` sends SIGTERM to the pid. Ctrl+C stops a foreground run.
- Every exit (error such as `project is not up`, or signal) writes its reason to `keeper.log` and stderr.
- If the queen entry is missing or her pane is gone, the keeper logs once per cause, stays running, and queues queen notices in state until the queen returns.
- For an `omp` queen with the hive extension loaded, notices go to the [notice queue](queen.md#notice-queue) instead of her chat, and the digest below does not apply.
- Else, within `guards.digest_s` (default 20 s; `0` sends each one at once) the keeper merges its notices for the queen into one message: `[hive] digest: N notices (2 done, 1 signal)`, then one line per notice grouped by kind. A lone notice goes as it is. An urgent notice (`ask`, `asking`, `blocked`, `exhausted`, `rogue_commit`) goes in the pass it arrives, with every line already held. Held lines are kept in state (`queen_digest`), so a keeper restart does not lose them.
- For an `omp` queen the keeper reads her session transcript and counts her tool calls without a cell: one reminder at the 6th, one warning (after an Escape) at the 21st (`guards.queen_watch`). See [queen watch](queen.md#queen-watch).
- The keeper does not restart by itself after a reboot. Run `hive up` again, or `hive up --keeper-only` for the keeper without any bee. The keeper then restarts the [bees herdr resumed](bee.md#a-bee-herdr-resumed) without their flags and guards.

# When it is not running

- A keeper holds `keeper.lock` while it runs, and the system drops that lock however the process dies. A `keeper.pid` left by a reboot or a kill does not count, also when another process has that pid now. A keeper of an older hive holds no lock: it counts when the process of that pid is a `keeper` command.
- `hive status` and `hive cell list` warn that no cell is dispatched or checked; `hive cell add` warns that the cell stays todo. `hive doctor` reports it. `hive up --keeper-only` or `hive doctor --fix` starts only a keeper.
- A keeper that stops with an error tells the queen. A keeper that stops by signal (a shutdown, a Herdr restart) leaves a `keeper_stopped` notice in her [notice queue](queen.md#notice-queue) when her extension has read that queue; it types nothing into her chat. The next keeper removes the notice. After `hive down` nobody is told.
- A keeper that is killed outright, or a machine that loses power, leaves no message: the warnings above are how you find out.

# What it does each pass

See [engine](../components/engine.md): dispatch, verify, nudge, block and [swarm](swarm.md). Each pass also fires due [schedule](schedule.md) jobs (before the cells, so a cell a job adds starts in the same pass) and delivers held scheduled messages (after the cells).

[^main]: cmdRun and ensureKeeper
