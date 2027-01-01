---
type: Component
title: cmd/hive/engine.go
description: The tick that moves every cell one step, and the rules that verify a cell.
tags: [core, state-machine]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/engine.go
sources:
  - id: engine
    resource: ../../../cmd/hive/engine.go
---

# Role

`Tick(host, cfg, state, now)` walks every cell once and returns events. It mutates the state in memory; the caller saves it under the lock ([main](main.md)).

# Constants

| Name | Value | Meaning |
|---|---|---|
| `maxNudges` | 2 | reminders before a cell blocks |
| `startGrace` | 45 s | idle after dispatch without ever working: treat as finished |
| `screenLines` | 15 | lines of screen scanned for quota text |

# Per-bee step

Before the cells, `dropGoneChildren` removes from each bee every repo in `bee.subs` that is no longer in `repos:` (when hive.yaml can be read) or whose directory is gone while its parent directory is there. It leaves `subs`, `ext`, `idle_sub_heads` and the bases of the bee's running cells, with one `child_dropped` event, so a cell no longer blocks on `cannot change to <comb>/<child>`. `addCombChildren` adds the child back when it returns.

# Per-cell step

- `todo` goes to `dispatch`; `running` goes to `check`. The rules are in [cell](../concepts/cell.md).
- `check` order: agent gone leads to block; `working` sets `saw_working` and returns; then the quota scan ([swarm](../concepts/swarm.md); not in the start grace of a bee not yet seen `working`, ignored for delivered work, and repeated before a nudge); then non-idle states return; then the grace period; then `verifyCell`.
- `verifyCell` checks the main repo and every child in `bee.subs` with `verify` (commit count via `git rev-list --count base..HEAD`, tree via `git status --porcelain`). A repo that had no commit at dispatch uses `HEAD` as the range, and a dirty tree alone counts as a problem. A child missing from `sub_bases` is skipped (the cell began before it was known).

# Events

| Type | When | Queen prompted |
|---|---|---|
| `dispatched` | prompt sent | no |
| `nudged` | problem sent to the bee | no |
| `done` | one commit, clean | yes |
| `blocked` | cannot continue | yes, plus a desktop notice |
| `swarm` | cells moved to a reserve | yes, plus a desktop notice |
| `child_dropped` | a child or external repo left `repos:` or its worktree is gone | no |
| `cancelled_commit` | a comb bee committed after its running cell was cancelled while it was `working` (instead of `rogue_commit`; no context gate) | yes |
| `comb_synced` | before a cell starts, a repo of the bee's clean comb with nothing unmerged was moved onto its main branch (as `hive comb sync`) | no |
| `comb_behind` | before a cell starts, a repo of the bee's comb is behind its main branch and cannot sync (`<repo>: comb N commits behind main; sync blocked: <repo>: <why>`); sent once per bee and state, not at every cell. A `--require-fresh` cell is blocked instead | yes |
| `schedule_sent` | held [schedule](../concepts/schedule.md) messages went out to an idle target (one prompt per target) | the message itself |
| `schedule_cell` | a `--cell` job added its cell | no |
| `schedule_capped` | a job reached `guards.schedule_max_per_hour`; further fires are dropped (once per hour) | no |
| `schedule_missed` | a repeat was more than 2 minutes late (keeper down) and skipped to its next time | no |
| `schedule_error` | a `--when` command could not start, or a `--cell` job could not add its cell | no |

Events are appended to `events.jsonl`; the [harvest](../concepts/harvest.md) reads them.

# Queen digest

Each pass starts with `checkNotices` (`notices.go`): while the queen's notice extension reads, `tellQueen` writes to the [notice queue](../concepts/queen.md#notice-queue) and the rest of this section does not apply; else queued files are typed as one prompt.

`tellQueen(kind, msg)` holds each queen notice in `queen_digest` while `guards.digest_s` is on (default 20 s). At the end of the pass, before held schedule messages, `flushDigest` sends the held lines as one prompt once the oldest is `digest_s` old, or at once when one of them is urgent (`ask`, `asking`, `blocked`, `exhausted`, `rogue_commit`; a swarm is `exhausted`). Kinds are the event types (`done`, `comb_behind`, `signal`, `late_commit`, ...), `gate` for context-gate prompts and `ask_auto` for auto-answers. The message is `[hive] digest: N notices (counts per kind)` and one `- <notice>` line per notice, urgent groups first; a lone notice goes as it is. A queen that is missing or cannot be reached gets the digest through `queen_queue`. With `digest_s: 0` each notice goes at once.

# Queen watch

After the digest flush and before held schedule messages, `checkQueenWatch` reads the omp queen's new transcript lines (path from `AgentInfo`, looked up every 30 s), updates the streak in `queen_watch` and, past a level of `guards.queen_watch`, sends the queen the warm or burnt message through `toQueen` (no digest, no idle hold), after `interruptBee(queen)` (Escape only while she is `working`) for a burnt level with `burnt_action: interrupt` and no tool call of hers without a result. Each message is also a `queen_watch` event. See [queen watch](../concepts/queen.md#queen-watch).
