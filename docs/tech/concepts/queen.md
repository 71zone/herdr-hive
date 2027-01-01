---
type: Concept
title: Queen
description: The one agent the human talks to; it queues cells for bees and writes no code.
tags: [roles]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: brief
    resource: ../../../cmd/hive/brief.md
  - id: adopt
    resource: ../../../cmd/hive/adopt.go
  - id: watch
    resource: ../../../cmd/hive/queenwatch.go
---

# Definition

The queen is a coding agent (harness `omp` or `agy`) that runs in a Herdr tab. The human chats only with it. It controls bees through the `hive` CLI and writes no code itself. [^brief]

# How a queen starts

- `hive up` spawns it first, then sends it the briefing from `cmd/hive/brief.md` (also printed by `hive brief`).
- `hive up` starts no second queen. It finds the running one by the agent name `<project>-queen`, in any pane, and updates the recorded pane and tab. Herdr can drop agent names over a restart: then `hive up` takes an unnamed session of the queen harness, in the queen's directory, in the recorded pane or else in the pane it runs in (never a pane a bee records), and restores the name. A queen found in a pane other than the recorded one counts as adopted. With no such session, it starts a new queen.
- `hive adopt` turns an already running session into the queen. It renames the Herdr agent to `<project>-queen`, records it with `Adopted: true` and starts the [keeper](keeper.md). `hive down` and `hive rm` never close an adopted tab. [^adopt]
- A queen pane can outlive the project's state (for example a reused pane after the state was removed). Then every command that needs the state fails with `project "P" is not up`, and in that pane it says `run: hive adopt`, not `run: hive up`: `hive up` refuses to start a queen while the agent `<project>-queen` runs. Run `hive adopt` there, then `hive up`.

# Constraints

- The config `queen:` block takes `harness`, `model`, `args` and `permissions`. It cannot set `comb`, `dormant` or `reserve` ([config](../components/config.md)).
- "queen" is a reserved name: no [bee](bee.md) can use it.
- The keeper sends the queen a prompt for every `done`, `blocked` and `swarm` event. Within `guards.digest_s` (default 20 s; `0` sends each one at once) the keeper merges its notices for the queen into one message: `[hive] digest: N notices (2 done, 1 signal)`, then one line per notice grouped by kind. A lone notice goes as it is. An urgent notice (`ask`, `asking`, `blocked`, `exhausted`, `rogue_commit`) goes in the pass it arrives, with every line already held.

# Notice queue

For an `omp` queen, keeper notices, signals, schedule messages, guard warnings, `forage` and `shared_tree` messages and another hive's `tell --queens` are files in `<state>/<project>/notices/`, not prompts typed into her chat. The extension `~/.omp/agent/extensions/hive-notices.ts` (written by `hive skill install --to omp`; a queen session that already runs must be restarted) finds the queue whose marker names its Herdr pane and delivers each notice by level:

| Level | Kinds | Delivery |
|---|---|---|
| routine | `done` (another cell waits for it), `comb_behind`, `model`, `restored`, `guard_warning`, `guard_missing`, `tree_shared`, `shared_tree`, `ask_auto`, `slow`, `stall`, `timeout_warning`, `budget`, `late_commit`, `cancelled_commit`, `push_unclear`, `queen_warm` | added to the next turn; starts none |
| action | `review` (a done cell nothing else waits for), `signal`, `gate`, `schedule`, `tell`, `forage`, [`keeper_stopped`](keeper.md#when-it-is-not-running) (the next keeper removes it), and any kind not listed | one merged turn once the queen is idle and the human has been quiet for `guards.notice_quiet_s` |
| urgent | `ask`, `asking`, `blocked`, `exhausted`, `rogue_commit`, `queen_watch` | at once; behind the current run when she is working |

A turn that any level starts, or that you start, takes every waiting notice. Nothing is typed into the composer and unsent text stays there. A notice file is removed only after the model answered with the notice in context, so `/new`, a reload, an aborted turn or a keeper restart does not lose it, and a conversation that already holds it does not get it again. A follow-up that omp drops from its queue on Escape or `hive stop` is sent again; one that omp moves into the history instead (omp 19.9 does) is answered with the next turn. `hive down` removes the queue, and `hive adopt` or a keeper start removes other projects' markers for the queen's pane.

The extension writes a heartbeat (`notices/consumer`) every 2 s. When it is older than 30 s (10 s more for a channel that was just reading), or was never written for the queen's pane, the keeper types the notices as before; queued ones go as one message that says so, with a `notice_fallback` event. `hive inbox` lists what waits and says whether the extension reads; `hive doctor` prints the same line (a warning when it stopped reading). `guards.notices: prompt` turns the queue off.

# Other queens

Several hives can run in one Herdr, each with its own queen named `<project>-queen`. `hive queens` lists the other ones (every agent in `herdr agent list` whose name ends in `-queen`, except this hive's queen and the agent in the caller's pane): name, pane, state and the base name of its working directory. `hive tell --queens TEXT` queues the message for a queen whose [notice extension](#notice-queue) reads (same state directory), else prompts it, and prints one line per queen (`queued`, `prompted`, `not found`, `error: ...`); `--dry-run` lists the targets only. The message ends with `reply: hive reply ID TEXT`: the other queen answers with that command and the sender reads the answers with `hive tell --queens --collect [ID]`. Answers are files in `<state>/.replies/ID/`, so both hives must share the state directory; a queen on an older hive sees the footer as plain text. `queens.ignore` in hive.yaml (`hive config add queens.ignore NAME`) skips queens by name. No queen name is built in.

# Queen watch

The queen delegates; when she does the work herself, the keeper reminds her. For an `omp` queen the keeper reads her session transcript (the path herdr reports in `agent_session.value`) from a byte offset kept in state (`queen_watch`), at most 4 MiB per pass, and never reads the whole file. A shrunk or replaced file resets the offset; calls made before the watch started never count. [^watch]

- Each tool call of hers adds 1 to a streak, except a cell-protocol call, which resets it: a bash command with `hive cell`, `tell`, `answer`, `keep`, `compact`, `reset`, `comb`, `signal`, `every`, `at`, `schedule` or `release` anywhere in it. `wait`, `todo`, `retain`, `recall` and `reflect` neither count nor reset.
- A real user turn resets the streak too. A user message that starts with `[hive`, `[issue-ping]`, `[sched` or a prefix in `guards.queen_watch.automation_prefixes` is automation, not a user turn.
- **warm**: at call `warm_after + 1` (default the 6th) she gets one reminder of the cell protocol: delegate with `hive cell add "TITLE" --text "..." --kind KIND` (or `--to BEE`), and the names of idle bees.
- **burnt**: at call `burnt_after + 1` (default the 21st) she gets one warning that she is overworking and must stop and delegate. With `burnt_action: interrupt` (default) the keeper first sends her Escape while she is `working`, as `hive stop BEE` does to a working bee (a queen who ended her turn gets no key); `notify` only warns. While a tool call of hers is still running (no result in the transcript yet) she gets no Escape: the warning tells her to let the command finish first.
- Each level fires once per streak and at most once per 5 minutes; a reset re-arms both. Queued, the warm reminder is a routine notice (`queen_warm`: it starts no turn) and the burnt warning an urgent one (`queen_watch`). Typed, they skip the digest window and the idle hold of scheduled messages, so they reach a working queen. Each one is also a `queen_watch` event; `mode: log` writes only the event.
- Only counters and bee names leave the keeper: no command, path or text from the transcript goes into a message, event or `hive doctor`.
- A queen of another harness is not watched. A missing or unreadable transcript, or a line of unknown shape, turns the watch off without a message; `hive doctor` prints an `info queen_watch:` line with the state (on with the current streak, or off and why).

[^watch]: The queen watch implementation in `cmd/hive/queenwatch.go`.

[^brief]: Queen briefing
[^adopt]: hive adopt
