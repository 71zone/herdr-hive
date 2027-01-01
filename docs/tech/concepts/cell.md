---
type: Concept
title: Cell
description: One unit of work for one bee that must end in exactly one commit per touched repo.
tags: [work, state-machine]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: engine
    resource: ../../../cmd/hive/engine.go
  - id: state
    resource: ../../../cmd/hive/state.go
  - id: sharedtree
    resource: ../../../cmd/hive/sharedtree.go
---

# Definition

A cell has an id, a title, an optional spec, a target bee and optional `after` dependencies. The spec comes from `--spec FILE|NAME` or inline from `--text` (`-` reads stdin); the shared preamble (`cells.preamble`, default `.hive/specs/_common.md`) goes before it unless `--no-preamble`. The bee is `--to BEE`, or `routes.KIND` of hive.yaml for `--kind KIND`. It ends in **exactly one new commit** and a clean working tree, in every repo it touched. The bee is told not to push. A cell added with `--no-commit` (a read-only audit, a report) is the exception: it makes no commit and is done when the bee is idle and has written its report. [^engine]

# Status

Every status change goes through one table in `cmd/hive/state.go` (`cellTransitions`). A change not in the table is refused and the cell keeps its status: a CLI command fails with `cell #N: illegal status transition "FROM" -> "TO"`, and the keeper writes an `illegal_transition` event instead. `done` and `cancelled` are final. A nudge does not change the status. The diagram and table below are generated from that table.

<!-- BEGIN GENERATED cell-transitions: go test ./cmd/hive -run TestTransitionDocs -update -->
```mermaid
stateDiagram-v2
  [*] --> todo: hive cell add, the eval harness adds its cell
  todo --> todo: swarm to the reserve bee
  todo --> running: keeper dispatches the cell
  todo --> blocked: dispatch cannot read HEAD or import an --after commit, swarm with no reserve
  todo --> cancelled: hive cell cancel
  running --> todo: swarm to the reserve bee
  running --> blocked: 3rd failure, bee or agent gone, git or guard error, timeout, push detected, swarm with no reserve
  running --> done: keeper verifies the commit (or a --no-commit cell has its report), hive cell done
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
| `todo` | `blocked` | dispatch cannot read HEAD or import an --after commit, swarm with no reserve |
| `todo` | `cancelled` | `hive cell cancel` |
| `running` | `todo` | swarm to the reserve bee |
| `running` | `blocked` | 3rd failure, bee or agent gone, git or guard error, timeout, push detected, swarm with no reserve |
| `running` | `done` | keeper verifies the commit (or a `--no-commit` cell has its report), `hive cell done` |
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

On dispatch the keeper records the bee's HEAD as `base` and each child repo's HEAD in `sub_bases` (empty string means no commit yet). A comb bee's child repos are every child of `repos:` that is a git repo inside the comb at that moment, however it got there (a comb worktree, or a clone or worktree added by hand, or a child added to `repos:` after the comb was made). Before that, a repo of the comb that is behind its main branch (work merged by other bees or the queen since, for example a cherry-pick of the bee's last commit) is moved onto main when it is clean and holds nothing unmerged, as `hive comb sync BEE` does; one that cannot move gets one `comb_behind` notice to the queen with the reason, or blocks a `--require-fresh` cell ([comb](comb.md#behind-main)). It then sends the prompt:

> `[hive cell #N] title` + the spec + the shared [hive dir](hive-dir.md) line (`$HIVE_DIR`, its `specs/`, `reports/` and `out/`, `hive log add`, `hive signal send`) + the rules (do only this cell; one commit; message `<type>: <lowercase imperative>`; do not push; reply `done`).

`--commit-repo PATH` lets a cell commit in a git repo outside `repos:`. The keeper checks that repo like a child repo, and the cell text names it. It cannot be combined with `--no-commit`.

For a `--no-commit` cell the rules say instead: this cell makes no commit, do not commit, do not push, and write the report to `--report FILE` (relative to the bee's working directory), else to `.hive/reports/cell-<id>.md`. The default is in the gitignored hive dir; a report left in the comb makes its tree dirty for the bee's next cell.

## Commits of --after cells of other bees

A comb bee's branch does not hold the commits of another bee's comb. So before the prompt goes out, the keeper brings into the comb the commit of every `after` cell of another bee (and of the cells those wait on, through cells of any bee), oldest finished first, per repo for a meta workspace (`<repo>:<sha>`):

- A commit the comb already holds is skipped: `HEAD` reaches it, a commit of the branch has the same patch id, a commit carries the line `cherry picked from commit <sha>` (a pick by hand with `git cherry-pick -x`), or merging it (or a later dependency built on it) would change nothing, as after a squash.
- A commit the comb lacks is fetched from the comb of the bee that made it, else from the project repo, then applied with `git cherry-pick`. A child repo the bee does not work in is skipped.
- Each pick writes an `imported` event; `hive cell show ID` prints `imported: N commits of other bees: #1 .:abc1234 as 9f8e7d6, ...` (a commit a [swarm](swarm.md) carried over names its bee instead of a cell: `dev .:abc1234 as 9f8e7d6`).
- `base` is read after the picks, so the imported commits are never counted as the cell's commit.
- On a dirty tree in that repo or a conflict, the keeper runs `git cherry-pick --abort`, does not send the cell and blocks it with a note that names the dependency, the repo and the files (`cannot import #1 (.:abc1234, bee a) into the comb of b: cherry-pick conflicts in src/app.go; ...`). Commits picked before stay. Fix the comb (commit or stash the changes; or `git cherry-pick -x <sha>`, resolve and commit; or rebase the comb onto the other bee's branch), then `hive cell resume ID`: the next dispatch picks only what is still missing.

Cells of the same bee and bees without a comb (they work in the project repo, where nothing is picked) get nothing. The import runs only when the cell is dispatched, so it still waits while another cell runs in the same tree ([shared tree](#shared-tree)). A cell that a [swarm](swarm.md) moved also brings the commits of the failed bee's branch this way, before those of `after` cells.

# Verification

After the bee stops working the keeper checks the main repo and each child repo in `subs` (children found in the comb since dispatch are added, as above). A `--no-commit` cell skips this check and the contract guards and `verify`: it is `done` when the bee is idle after its turn and its report file is there, not empty, and written since the cell was dispatched. Without that the bee is reminded like for a missing commit, and after 2 reminders the cell is blocked.

| Cell commits since base | Tree | Result for that repo |
|---|---|---|
| 0 | clean | untouched, ignored |
| 1 | clean | ok; commit recorded |
| 0 or 2+ | dirty | problem |
| 2+ | clean | problem (squash) |

A cell commit is one since `base` that the repo's main branch (`main`, else `master`, else `origin/HEAD`), read at check time, does not reach. Commits a bee brought in from main during the cell (`git merge --ff-only main`, or a merge after the queen merged its last cell) do not count, and the contract guards diff only the cell's commit. A commit the bee made itself still counts when main reaches it, for example because the queen fast-forwarded main before the keeper looked: the reflog of the worktree's `HEAD` tells which commits were made there. Guard findings on such a commit go to the queen as a `guard_warning`, since an amend would rewrite main's history, and several of them are kept as they are, not squashed. A repo checked out on its main branch itself counts every commit since `base`. When commits from main were left out the problem text says how many (`3 commits from main are not counted`) and asks the bee to squash only its own commits; it never suggests `git reset --soft <base>`, which would fold main's commits into the cell's commit.

## A checkout the bee shares

A bee without a comb works in the checkout the queen and you commit in too, so what the keeper finds there is not the bee's by itself. The tab of such a bee has `HIVE_COMMIT_LOG` (`.hive/commits/<bee>`), and hive's `post-commit`, `post-applypatch` (`git am`) and `post-merge` hooks append every commit the bee makes to it; a fast-forward or `git merge --squash` records nothing. The keeper then judges only the bee's own work:

- **Commits.** Only recorded commits count and are checked by the contract guards and the push detection. Commits of the queen or of you never count, are never part of a squash hint, and never fail the scope guard.
- **Fixes that would touch others' commits.** A squash hint names `git reset --soft` only down to the last commit that is not the bee's. When others committed between the bee's commits, the cell is done with all of the bee's commits and the queen gets a `guard_warning`. A guard finding on a commit with others' commits on top goes to the queen as a `guard_warning`, not to the bee.
- **Uncommitted changes.** Paths that had changes before the cell started do not count, nor do paths that match a deny glob (`hive.yaml`, which `hive config set` and `hive bee add` write).
- **Wording.** Every fix asked of such a bee ends with: amend, reset, revert or delete only what you made yourself.

Hive records no commits in a workspace that uses lefthook (hive sets no hooks path there), or for a tab started by an older hive (restart the bee). All commits since `base` then count for the cell, and the squash hint names no `git reset` command.

## Verify command

`--verify CMD` on `hive cell add` (else `bees.<bee>.verify`, else `guards.verify`) runs last:

- **When.** Each time the bee is idle (or done) after its turn and the cell passes the commit count and the contract guards. It does not run while the bee is `working`, and it runs again after each nudge once the bee commits again.
- **Where.** `sh -c CMD` in the bee's working directory (its comb root, or the repo root for a comb-less bee), at the bee's current `HEAD`. That tree holds every commit of the comb branch, so commits of earlier cells are tested too: the bee's own, and those of `after` cells of other bees, which the keeper imported at dispatch ([above](#commits-of---after-cells-of-other-bees)).
- **How long.** It runs in the background, so other bees go on; `guards.verify_timeout_s` (default 300) stops it and every process it started. A process it leaves behind holding its output is not waited for.
- **New commits.** When `verify` passes but the bee committed or amended while it ran, the cell is not done: the keeper checks the new `HEAD` from the start (commit count, guards, `verify`). Files the command writes do not count. `hive cell resume ID` also drops a `verify` that was running.
- **On failure** (non-zero exit or timeout). The bee is nudged with the command, the exit code and the last 20 output lines, and asked to fix it and amend its commit (in a [shared tree](#shared-tree) with checks off: to fix it in a new commit). After 2 nudges the next failure blocks the cell; the block note names `hive cell done ID --commit SHA` and `hive cell show ID`.
- **Result.** `hive cell show ID` prints `verify-run:` (`passed (exit 0)`, `failed (exit N)` or `timed out after Ns`, with the commit) and the last 20 output lines of the last run.

Make `--verify` test only what the cell changed (its package, its test file). A command that runs every test fails the cell for tests it did not touch, and the bee cannot fix them. When that happens, check the cell's commit yourself and close it with `hive cell done ID --commit SHA`.

At least one repo must be touched. A done cell stores the commit id, or `<repo>:<sha>` per touched child, for example `cms:c0ffee1`. Problem texts name the repo: `In cms: There are 2 commits ...`. [^engine]

# Shared tree

Bees without a comb, or bees that work in the same comb, share one working tree: one index, one `HEAD`, one branch. Two cells there at the same time mix their commits and files, so the commit count and the scope guard would charge one cell with the other's work, and their fix (squash, revert, amend) would destroy it. The keeper therefore runs **one cell at a time per tree**:

- **Same tree** means the same working tree path: the top level of the git worktree at the bee's cwd (`git rev-parse --show-toplevel`, symlinks resolved), not the bee name. Each comb is its own tree.
- **Held.** A `todo` cell whose bee shares a tree with a bee that has a `running` cell is not dispatched. Its note reads `waiting: tree shared with #N` (`hive cell list`, `hive status`) and a `tree_wait` event is written once. It starts on the first tick after `#N` is no longer running. A `blocked` cell does not hold the tree.
- **`--parallel`.** `hive cell add --parallel` is the opt-in: the cell is dispatched while another cell runs in its tree. `cell add` prints a warning. The commit-count and scope checks are off for that cell, and for every cell that runs in the tree at the same time; a `tree_shared` event names each pair (also sent to the queen when neither cell was added with `--parallel`), and each cell records the other in `shared_with` (`hive cell show` prints `parallel:` and `shared:`). A blocked cell resumed while another cell runs in its tree is marked the same way, and the queen is told.
- **Checks off.** Such a cell is done once the bee is idle and at least one repo has a commit since `base`: the count, the clean-tree rule and the scope guard are skipped, and the stored commit is `HEAD` (it may hold the other cell's commits). The commit-format, size and secret guards still run, but their findings go to the queen as a `guard_warning` event, never to the bee. A failed `verify` tells the bee to fix it in a new commit. No message to a bee in a shared tree says to squash, amend, revert or delete.

- **Pushes.** Remote-tracking refs are shared by the tree, so a push the queen makes from her pane in the same checkout looks like a push of the bee. When a push moves the bee's branch, or carries commits made during the cell, the keeper writes a `push_unclear` event (once per repo, ref and commit) and never blocks the cell. The queen gets one `[hive] cell #N push_unclear (BEE)` message per cell, listing the repos and pushes, when the cell stops running. It means: someone pushed while the cell ran; if it was not you, check what the bee pushed. A push of commits the cell's base already holds (the queen's earlier work) is ignored, as is a push that holds none of the bee's [recorded commits](#a-checkout-the-bee-shares), and a `--no-commit` cell gets no push detection.

Give each bee its own comb (`comb: true`) when cells must run in parallel and still be checked. [^sharedtree]

# A new session

A bee that hive spawned, restarted or reset after the cell was sent to it does not know the cell: for example after `hive rm BEE` and `hive spawn BEE`, or after a machine restart and `hive up`. The keeper sends the text of a running cell to the new session once the bee is idle, with a line that tells it to check what an earlier session did, and writes a `resent` event. `base` stays, so a commit of the earlier session still counts; the timeout clock and the reminders start over. A cell that was blocked in between (`bee BEE is gone`) gets the text after `hive cell resume ID`. A paused or stopped cell gets it after its hold ends.

# Holds

A held cell stays `running`: its bee gets no other cell, and the keeper does not finish, nudge or verify it. `hive cell show`, `hive cell list` and `hive status` say why.

- `hive cell pause ID` holds the cell until `hive cell resume ID`, whatever the bee does. Use it before you ask a bee to pause, for example before a machine restart.
- `hive stop BEE` holds the cell while the interrupted bee is quiet. The hold ends when `hive tell BEE` prompts it, when the keeper sees it work again after it was quiet, or with `hive cell resume ID`. The timeout clock then restarts: the held time does not count against the cell.

# Timing rules

- A bee that is idle and never showed `working` is given 45 seconds after dispatch before the keeper treats it as finished.
- A bee blocked on a prompt (status not idle/done/working) is left alone; the human sees it in the tab.
- On a problem the keeper sends `[hive] <problem> Fix that now, then reply done.` and counts a nudge. After 2 nudges the next failure blocks the cell.
- Cell timeout: `guards.cell_timeout_min` (default 30), or `hive cell add --timeout MIN` for one cell. At 80% the queen gets one notice. Past the limit the keeper does not block a bee that reads `working`; it blocks the cell only when the stall guard has fired or the bee is idle without a good commit (no nudge then). A finished cell past the limit is still verified and marked `done`.
- Slow cell: a running cell past `guards.slow_factor` (default 3) times the median duration of its bee's last 10 done cells gives the queen one `slow` notice (needs 5 done cells of the bee; never blocks).
- Bee budget: when a bee has used its `budget` for the day (cells dispatched or cell minutes), its new cells stay `todo` with a `budget:` note until local midnight, a raised budget, or `hive cell resume ID`. The queen hears at 80% and again when a cell is held.
- `hive cell resume ID` undoes a block or a hold: the note clears, the timeout clock restarts, the stall, slow, busy, hook and nudge state resets, and the push snapshot is taken again. On a todo cell held by its bee's budget it lets that cell start anyway. A blocked cell whose bee kept its session is not sent again; one whose bee runs a [new session](#a-new-session) is. It refuses a cell that is neither blocked, paused, stopped, held by a budget, nor running while its bee runs a new session, or whose bee is gone, dead, exhausted, or runs another cell.
- `hive cell done ID [--commit SHA|REPO:SHA]` closes a running or blocked cell as `done` by hand and records the commit ids you give (several ids: quote them, space-separated). Its note reads `done by hand (was <status>)`, the bee's HEADs are recorded for the cancel lock, and a `done` event is written. Cells that wait on it with `after` are dispatched on the next tick, as after a normal finish. No context gate is set.

# Fields

See [state](../components/state.md) for the JSON shape. `from` records the bee a cell moved from in a [swarm](swarm.md).

[^engine]: Tick, verifyCell, cellPrompt
[^sharedtree]: holdForTree, markShared, checksOff, checkPushDetected, flushPushUnclear
