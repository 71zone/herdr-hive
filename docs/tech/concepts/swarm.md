---
type: Concept
title: Reserve and swarm
description: When a bee runs out of quota, its open cells move to a named reserve bee.
tags: [quota, failover]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: engine
    resource: ../../../cmd/hive/engine.go
  - id: config
    resource: ../../../cmd/hive/config.go
---

# Terms

- **Reserve:** the `reserve: <bee>` field of a bee. It names the bee that takes over.
- **Swarm:** the move itself.
- **Dormant:** a bee with `dormant: true` starts only when needed, such as a reserve.

# Detection

While a cell runs and the bee is not `working`, the keeper reads the last 15 lines of the bee's screen. It waits 45 seconds after a dispatch or a reminder while the bee has not yet been seen `working`: the screen still shows the previous answer. To avoid false hits from the bee's own replies or tool output, `QuotaHit` ignores lines inside code fences (` ``` ` or `~~~`), diffs (`diff --git`, `@@`, numbered diff lines), quoted tool output (`●`, `⎿`, box-drawing borders), and lines starting with `+`, `-`, or `>` (with optional indentation). If a pattern for the bee's harness matches the remaining error lines, the bee is marked `exhausted`.

A finished answer can hold the same words, so a match is ignored while the running cell's work is there: exactly one commit and a clean tree, or, for a `--no-commit` cell, a report written since dispatch. The keeper asks the screen again before it nudges or blocks the cell for a failed check (verify command, contract guard). In a shared tree (`--parallel`) a commit may belong to another cell, so a match always counts there. A "resets in 94h" style text is kept as a note. [^config]

| Harness | Default patterns (case-insensitive) |
|---|---|
| agy | `quota (reached\|exceeded)`; only at column 0: the dialog title `Quota limit reached  (PLAN)` or `Out of AI credits  (PLAN)`, and the banner `⚠ You've reached your PLAN quota limit.` |
| omp | `usage limit`, `quota (reached\|exceeded\|will reset)`, `exceeded your current quota`, `insufficient[_ ]quota`, `exhausted your capacity`, `out of credits`, `spending[- ]limit` |

Add patterns per harness with the `quota:` map in [hive.yaml](../reference/hive-yaml.md). Plain "rate limit" is excluded on purpose: it is transient and omp retries it. The omp patterns are not yet verified against a real omp screen (`cmd/hive/eval/screens/omp/quota.txt` is marked `[unverified: no real omp quota screen captured]`; use `hive eval --capture BEE --state quota` when a real omp quota screen appears).

# The swarm

For every `todo` or `running` cell of the exhausted bee, except a paused or stopped one (it keeps its bee and hold: `hive revive BEE` then `hive cell resume ID`, or cancel it), the keeper:
1. starts the reserve through `SpawnFrom`, with the failed bee's branch as comb base, so a new reserve comb continues from its commits;
2. sets the cell back to `todo`, resets nudges and the state of the old dispatch (`base`, dispatch time, shared-tree marks), sets `from` and a note;
3. emits a `swarm` event: the queen gets a prompt and the desktop gets a notice.

With no reserve, a reserve that is also exhausted, or a start error, the cells become `blocked` with the reason. [^engine]

A reserve that already runs, or reuses a kept comb, does not start from that branch. So the swarm also records the commits of the failed bee's comb branch that its main branch lacks (`carried` in the [state](../components/state.md)), and the keeper cherry-picks the missing ones into the reserve's comb when it dispatches the cell, like [commits of `--after` cells](cell.md#commits-of---after-cells-of-other-bees): a dirty tree or a conflict blocks the cell with a note. Commits that are only on a detached HEAD of the comb are carried too, and the swarm message names them. A reserve without a comb works in the project repo, where nothing is picked: the swarm message says how many commits stay on the failed bee's branch. Uncommitted work stays in the failed bee's comb.

# Limits

Run `hive revive BEE` when the quota is back to clear `exhausted` and keep the bee's comb; any cells already marked `blocked` stay blocked until re-queued. (`hive rm BEE` and `hive spawn BEE` also start a fresh session; the spawn reuses the kept comb when it is clean.)

[^config]: defaultQuota and QuotaHit
[^engine]: swarm and reserveFor
