---
type: Concept
title: Cell
description: One unit of work for one bee that must end in exactly one commit per touched repo.
tags: [work, state-machine]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: engine
    resource: ../../engine.go
  - id: state
    resource: ../../state.go
---

# Definition

A cell has an id, a title, an optional spec, a target bee and optional `after` dependencies. It ends in **exactly one new commit** and a clean working tree, in every repo it touched. The bee is told not to push. A cell added with `--no-commit` (a read-only audit, a report) is the exception: it makes no commit and is done when the bee reports done. [^engine]

# Status

Every status change goes through one table in `state.go` (`cellTransitions`). A change not in the table is refused and the cell keeps its status: a CLI command fails with `cell #N: illegal status transition "FROM" -> "TO"`, and the keeper writes an `illegal_transition` event instead. `done` and `cancelled` are final. A nudge does not change the status. The diagram and table below are generated from that table.

<!-- BEGIN GENERATED cell-transitions: go test -run TestTransitionDocs -update -->
```mermaid
stateDiagram-v2
  [*] --> todo: hive cell add, the eval harness adds its cell
  todo --> todo: swarm to the reserve bee
  todo --> running: keeper dispatches the cell
  todo --> blocked: dispatch cannot read HEAD, swarm with no reserve
  todo --> cancelled: hive cell cancel
  running --> todo: swarm to the reserve bee
  running --> blocked: 3rd failure, bee or agent gone, git or guard error, timeout, push detected, swarm with no reserve
  running --> done: keeper verifies the commit (or a --no-commit cell reports done), hive cell done
  running --> cancelled: hive cell cancel
  blocked --> todo: hive cell resume (never dispatched)
  blocked --> running: hive cell resume (dispatched before)
  blocked --> done: hive cell done
  blocked --> cancelled: hive cell cancel
```

| From | To | Caused by |
|---|---|---|
| (new) | `todo` | `hive cell add`, the eval harness adds its cell |
| `todo` | `todo` | swarm to the reserve bee |
| `todo` | `running` | keeper dispatches the cell |
| `todo` | `blocked` | dispatch cannot read HEAD, swarm with no reserve |
| `todo` | `cancelled` | `hive cell cancel` |
| `running` | `todo` | swarm to the reserve bee |
| `running` | `blocked` | 3rd failure, bee or agent gone, git or guard error, timeout, push detected, swarm with no reserve |
| `running` | `done` | keeper verifies the commit (or a `--no-commit` cell reports done), `hive cell done` |
| `running` | `cancelled` | `hive cell cancel` |
| `blocked` | `todo` | `hive cell resume` (never dispatched) |
| `blocked` | `running` | `hive cell resume` (dispatched before) |
| `blocked` | `done` | `hive cell done` |
| `blocked` | `cancelled` | `hive cell cancel` |
<!-- END GENERATED cell-transitions -->

# Dispatch rules

A `todo` cell is dispatched when all of these hold:
- every `after` cell is `done` (a `cancelled` cell does not count: a cell that waits on it stays `todo` until you cancel it too, or close the first cell with `hive cell done ID`);
- its bee has no other `running` cell;
- the bee is in the state and not exhausted;
- Herdr reports the bee `idle` or `done`.

On dispatch the keeper records the bee's HEAD as `base` and each child repo's HEAD in `sub_bases` (empty string means no commit yet). A comb bee's child repos are every child of `repos:` that is a git repo inside the comb at that moment, however it got there (a comb worktree, or a clone or worktree added by hand, or a child added to `repos:` after the comb was made). When a repo of the comb is behind its main branch (work merged by other bees or the queen since, for example a cherry-pick of the bee's last commit), the keeper writes one `comb_behind` event, `<repo>: comb N commits behind main` per repo, and tells the queen; `hive comb sync BEE` moves the comb onto main ([comb](/concepts/comb.md)). It then sends the prompt:

> `[hive cell #N] title` + the spec + the shared [hive dir](/concepts/hive-dir.md) line (`$HIVE_DIR`, its `specs/`, `reports/` and `out/`, `hive log add`, `hive signal send`) + the rules (do only this cell; one commit; message `<type>: <lowercase imperative>`; do not push; reply `done`).

For a `--no-commit` cell the rules say instead: this cell makes no commit, do not commit, do not push, and write the report to `--report FILE` (relative to the bee's working directory), else to `.hive/reports/cell-<id>.md`. The default is in the gitignored hive dir; a report left in the comb makes its tree dirty for the bee's next cell.

# Verification

After the bee stops working the keeper checks the main repo and each child repo in `subs` (children found in the comb since dispatch are added, as above). A `--no-commit` cell skips this check and the contract guards and `verify`: it is `done` as soon as the bee is idle after its turn.

| Cell commits since base | Tree | Result for that repo |
|---|---|---|
| 0 | clean | untouched, ignored |
| 1 | clean | ok; commit recorded |
| 0 or 2+ | dirty | problem |
| 2+ | clean | problem (squash) |

A cell commit is one since `base` that the repo's main branch (`main`, else `master`, else `origin/HEAD`), read at check time, does not reach. Commits a bee brought in from main during the cell (`git merge --ff-only main`, or a merge after the queen merged its last cell) do not count, and the contract guards diff only the cell's commit. A repo checked out on its main branch itself counts every commit since `base`. When commits from main were left out the problem text says how many (`3 commits from main are not counted`) and asks the bee to squash only its own commits; it never suggests `git reset --soft <base>`, which would fold main's commits into the cell's commit.

## Verify command

`--verify CMD` on `hive cell add` (else `bees.<bee>.verify`, else `guards.verify`) runs last:

- **When.** Each time the bee is idle (or done) after its turn and the cell passes the commit count and the contract guards. It does not run while the bee is `working`, and it runs again after each nudge once the bee commits again.
- **Where.** `sh -c CMD` in the bee's working directory (its comb root, or the repo root for a comb-less bee), at the bee's current `HEAD`. That tree holds every commit of the comb branch, so commits of earlier cells (for example the cell named in `--after`) are tested too.
- **How long.** It runs in the background, so other bees go on; `guards.verify_timeout_s` (default 300) stops it.
- **On failure** (non-zero exit or timeout). The bee is nudged with the command, the exit code and the last 20 output lines, and asked to fix it and amend its commit. After 2 nudges the next failure blocks the cell; the block note names `hive cell done ID --commit SHA` and `hive cell show ID`.
- **Result.** `hive cell show ID` prints `verify-run:` (`passed (exit 0)`, `failed (exit N)` or `timed out after Ns`, with the commit) and the last 20 output lines of the last run.

Make `--verify` test only what the cell changed (its package, its test file). A command that runs every test fails the cell for tests it did not touch, and the bee cannot fix them. When that happens, check the cell's commit yourself and close it with `hive cell done ID --commit SHA`.

At least one repo must be touched. A done cell stores the commit id, or `<repo>:<sha>` per touched child, for example `cms:c0ffee1`. Problem texts name the repo: `In cms: There are 2 commits ...`. [^engine]

# Timing rules

- A bee that is idle and never showed `working` is given 45 seconds after dispatch before the keeper treats it as finished.
- A bee blocked on a prompt (status not idle/done/working) is left alone; the human sees it in the tab.
- On a problem the keeper sends `[hive] <problem> Fix that now, then reply done.` and counts a nudge. After 2 nudges the next failure blocks the cell.
- Cell timeout: `guards.cell_timeout_min` (default 30), or `hive cell add --timeout MIN` for one cell. At 80% the queen gets one notice. Past the limit the keeper does not block a bee that reads `working`; it blocks the cell only when the stall guard has fired or the bee is idle without a good commit (no nudge then). A finished cell past the limit is still verified and marked `done`.
- `hive cell resume ID` undoes a block: the note clears, the timeout clock restarts, the stall, busy, hook and nudge state resets, and the push snapshot is taken again. It refuses a cell that is not blocked, or whose bee is gone, dead, exhausted, or runs another cell.
- `hive cell done ID [--commit SHA|REPO:SHA]` closes a running or blocked cell as `done` by hand and records the commit ids you give (several ids: quote them, space-separated). Its note reads `done by hand (was <status>)`, the bee's HEADs are recorded for the cancel lock, and a `done` event is written. Cells that wait on it with `after` are dispatched on the next tick, as after a normal finish. No context gate is set.

# Fields

See [state](/components/state.md) for the JSON shape. `from` records the bee a cell moved from in a [swarm](/concepts/swarm.md).

[^engine]: Tick, verifyCell, cellPrompt
