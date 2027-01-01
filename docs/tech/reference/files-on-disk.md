---
type: Reference
title: Files on disk
description: Where hive keeps state, logs, hooks and combs.
tags: [filesystem, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: state
    resource: ../../../cmd/hive/state.go
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
---

# State directory

Root: `$HIVE_STATE_DIR`, else `$XDG_STATE_HOME/hive`, else `~/.local/state/hive`.

| Path | Content |
|---|---|
| `<project>/state.json` | [State](../components/state.md). |
| `<project>/state.lock` | The advisory lock file. |
| `<project>/notices/` | The queen's [notice queue](../concepts/queen.md#notice-queue): one `*.json` per waiting notice (`id, kind, level, text, created, jobs`), `queen` (pane and quiet time, written by the keeper), `consumer` (the extension's heartbeat) and `*.typing` (notices the keeper is typing). |
| `<project>/keeper.pid` | Pid of the live [keeper](../concepts/keeper.md). |
| `<project>/keeper.lock` | Locked by the keeper while it runs; that lock, not the pid, says [it is alive](../concepts/keeper.md#when-it-is-not-running). |
| `<project>/keeper.log` | Keeper output; overwritten at each start. |
| `<project>/events.jsonl` | One JSON event per line (`time, type, msg`, plus optional `cell, bee, from, to, duration_s, nudges`). Types: `bee_renamed` (`from`, `to`; `hive stats`, `report` and `harvest` read the older events of that bee under its new name), `dispatched`, `resent` (the text of a running cell sent to the new session of its bee), `paused` (`hive cell pause`), `imported` (a commit of another bee, of an `--after` cell or carried by a swarm, cherry-picked into the comb at dispatch), `tree_wait` (a todo cell waits because a cell of another bee runs in the same working tree), `tree_shared` (two cells run in one tree at the same time; their commit-count and scope checks are off), `guard_warning` (contract guard findings of such a cell, sent to the queen instead of the bee), `push_unclear` (a push moved the branch a comb-less bee shares with the queen, once per repo, ref and commit; not blocked; the queen gets one message per cell when it stops running), `done`, `nudged`, `blocked`, `quota_hit`, `swarm`, `revive`, `gate_pending`, `gate_compact`, `gate_reset`, `gate_keep`, `illegal_transition` (the keeper refused a cell status or context gate change that is not in the transition table; the cell or bee keeps its old value), `child_dropped` (a child or external repo left `repos:` or its worktree is gone; the keeper stops checking it for that bee), `comb_synced` (before a cell starts, a repo of the bee's clean comb with nothing unmerged moved onto its main branch, as `hive comb sync BEE`), `comb_behind` (before a cell starts, a repo of the bee's comb is behind its main branch and cannot sync: the message says why; once per bee and state), `cancelled_commit` (a bee committed after `hive cell cancel` cancelled its cell while it was working; no context gate), `signal` (a new file in `.hive/signals/`; the queen gets one line, see [hive dir](../concepts/hive-dir.md)), `slow` (a running cell passed `guards.slow_factor` times its bee's median; once per cell), `budget_notice` (a bee reached 80% of its `budget` for the day; once until usage drops below 80%), `budget_held` (a todo cell stays todo because its bee used its daily `budget`; once per cell), `schedule_sent`, `schedule_cell`, `schedule_capped`, `schedule_missed`, `schedule_error` ([schedule](../concepts/schedule.md) jobs; none prompts the queen beyond the scheduled message itself), `queen_watch` (the queen made too many tool calls in a row without a cell: level and count only; see [queen watch](../concepts/queen.md#queen-watch)). |
| `<project>/decisions.md` | Generated list of [decisions](../concepts/forage.md). |
| `hooks/pre-push` | The [push guard](../concepts/push-guard.md) script. |
| `update-check.json` | Time and tag of the last update check. |

# Project directory

The [hive dir](../concepts/hive-dir.md) `<repo>/.hive/` is shared by the queen and every bee (`$HIVE_DIR` in bee tabs; each comb has a `.hive` link to it). It is gitignored.

| Path | Content |
|---|---|
| `.hive/log.md` | Append-only log (`hive log add`). |
| `.hive/specs/` | Cell specs (`hive cell add --spec NAME`). |
| `.hive/reports/` | Reports of `--no-commit` cells (`cell-<id>.md` by default). |
| `.hive/signals/` | Bee notes to the queen (`hive signal send`). |
| `.hive/out/` | Other files; `hive migrate orca` puts the old `research/` and `archive/` here, and `orca-references.md`. |
| `.orca/MOVED.md` | Left by `hive migrate orca`; turns the `legacy_dir` guard on. |

# Elsewhere

- [Combs](../concepts/comb.md): `<combs.root>/<repo>--<bee>-<stamp>`.
- agy trust list: `~/.gemini/antigravity-cli/settings.json` (`trustedWorkspaces`), or `$AGY_SETTINGS`.
- The binary: `~/.local/bin/hive` by default (`install.sh`).
- Skill: `~/.omp/agent/skills/herdr-hive/SKILL.md` or `~/.claude/skills/herdr-hive/SKILL.md`.
