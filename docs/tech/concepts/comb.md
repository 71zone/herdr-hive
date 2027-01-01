---
type: Concept
title: Comb
description: A bee's private git worktree, with one more worktree per child repo in a meta-workspace.
tags: [git, isolation]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: comb
    resource: ../../../cmd/hive/comb.go
---

# Definition

A comb is a git worktree that only one bee uses, so bees on the same repo do not collide. A bee gets a comb when its config says `comb: true`. [^spawn]

## A live bee

`comb: true` set on a running bee changes nothing until its pane restarts: `hive status`, `hive bee list` and `hive doctor` say that it still works in the shared tree. `hive reset BEE` (also a `reset` context policy) and `hive bee sync BEE` restart an idle bee in a new comb. The comb starts from `combs.base`, so uncommitted work stays in the shared tree. A bee with a blocked cell stays in the shared tree, where that cell ran, until the cell is done or cancelled. `comb: false` does not move a bee out of its comb.

# Naming and placement

- Path: `<combs.root>/<repo>--<bee>-<UTC yyyymmdd-hhmmss>`. The default root is `~/Projects/.combs`.
- Branch: `hive/<bee>-<UTC stamp>`.
- [`hive bee rename`](bee.md#rename) does not change the path or the branch: the comb keeps the old name and belongs to the renamed bee. `hive comb list` shows the bee's new name.
- Start point: `combs.base` (default `HEAD`). A [reserve](swarm.md) bee starts from the failed bee's branch.
- hive tries `git coworktree add` first (APFS copy-on-write clone) and falls back to `git worktree add`.

# Child repos

In a [meta-workspace](meta-workspace.md) the parent repo cannot hold its children (it gitignores them). hive adds one worktree per child at the same relative path inside the comb, on the same branch name. A child without any commit is skipped with a note on stderr. If any child worktree fails, hive removes what it made and returns an error.

# Shared hive dir

Every comb has `.hive`, a symlink to the project's [hive dir](hive-dir.md) in the main tree, so all bees share one log, one spec folder and one signal folder. The repo's `info/exclude` (shared by all its worktrees) ignores the link, so it never makes the comb dirty, and removing the comb removes only the link.

# External repos

An external repo in `repos` (an absolute or `~/` path outside `repo`) cannot live inside the comb: the wrapper worktree would see it as an untracked directory. hive adds its worktree next to the comb, at `<comb>--<name>`, on the same branch name, and records it in the bee state (`ext`). The cell prompt names that path, so the bee does not edit the original checkout. A repo without a commit is skipped with a note.

# Setup

Gitignored files (installed dependencies, build caches, local env files) are not in a new worktree, so a bee could not run the project's checks there. `combs.setup` in [hive.yaml](../reference/hive-yaml.md) is a shell command, or a list run in order, that hive runs once in each repo dir of a new comb (the wrapper, then each child and external repo), right after it makes the worktrees and before the bee starts. Each run gets `HIVE_MAIN_TREE`, the main checkout of that repo, and `HIVE_COMB`, the comb path. A non-zero exit fails comb creation: hive removes the comb and shows the command, its exit status and the end of its output. hive does not run it again for a reused comb, `hive comb sync` or `hive reset`; only a new comb gets it.

A Node project that shares the main checkout's dependencies:

```yaml
combs:
  setup: '[ ! -d "$HIVE_MAIN_TREE/node_modules" ] || ln -s "$HIVE_MAIN_TREE/node_modules" node_modules'
```

The `[ ! -d ... ] ||` part skips a repo with no `node_modules` in its main checkout. A symlink is a file to git: `.gitignore` must list `node_modules` (or `/node_modules`), not `node_modules/`, or the link makes the comb dirty. For a separate install per comb, use `npm ci` instead; it is slower and uses more disk.

# Removal

`removeComb` removes each child and external worktree from its owning repo, then removes the wrapper worktree. It deletes the `hive/<bee>-<UTC>` branch in every repo. `hive rm BEE --comb` and a failed spawn use it; removal prunes missing or broken worktree registrations. Dirty combs still refuse removal unless `--force` is set. So does a comb with commits that are not [on main](#on-main), in any of its repos (listed), and a comb with [ignored files of its own](#ignored-files). For agy bees hive also removes the comb path from agy's trusted workspaces.

## Ignored files

`git worktree remove` deletes gitignored files without a word. So before `hive rm BEE --comb`, `hive bee rm BEE --comb` and `hive comb gc` remove a comb, hive lists the ignored files and directories in each of its worktrees that would be gone for good, and keeps the comb unless `--force` is set. Nothing is removed then. These do not count:

- what the comb had when hive made it, `combs.setup` and `coworktree` copies included, unless the file changed since. A directory the comb started with counts once the number of files in it, their size or the newest change time differs; a dependency directory (`node_modules`, `bower_components`, `.pnpm-store`, `.venv`, `venv`, `vendor`, `Pods`, `__pycache__`, `.tox`) is not looked into;
- a file with the same content as the one at that path in the main checkout;
- symlinks: removing one deletes nothing.

A comb made by an older hive has no record of what it started with, so only copies of main's files and symlinks are skipped there.

# Reuse

`hive rm BEE` without `--comb` keeps the comb on disk and forgets the bee. The next `hive spawn BEE` (or `hive up`) looks for the bee's kept combs, newest first, and reuses the first one that no bee in the state records, has a clean tree, and has a worktree on the comb branch for every child and external repo that has a commit. It prints `hive: reusing comb DIR (branch B)`, or `hive: not reusing comb DIR: WHY` before it makes a new comb. A [reserve](swarm.md) bee, which starts from another bee's branch, always gets a new comb. [^comb]

# List and clean up

- `hive comb list` shows every comb of the project (worktrees of `repo` named `<repo>--<bee>-<UTC>` on `hive/<bee>-<UTC>`): directory, bee, branch, size on disk (comb plus external worktrees), the number of commits per repo that are not [on main](#on-main), and `live (BEE)` or `orphan`. A comb is live when a bee in the state records it.
- `hive comb gc` removes each orphan comb with `removeComb`, in every repo that owns one of its worktrees (found with `git rev-parse --git-common-dir`, so a child that left `repos:` is still handled). A repo's main branch is `main`, else `master`, else `origin/HEAD`, else its checked-out branch. Every commit of the worktree `HEAD` and of the comb branch must be [on main](#on-main); otherwise gc prints the commits at risk and keeps the comb. Uncommitted changes, and [ignored files of its own](#ignored-files), keep the comb unless `--force`. gc refuses to run when the project has no state file, since every comb would look orphan. A child that is a repository of its own (a clone) keeps the comb too.
- Then gc runs `git worktree prune` in every owning repo and deletes comb branches that no worktree has checked out, no bee records, and main fully contains.

# Behind main

A comb branch does not follow main by itself. After the queen merges or cherry-picks a cell's commit to main, the next cell would start on the old base. So before it dispatches a cell to an idle comb bee, the keeper moves each repo of the comb that is behind main onto main, the same move as `hive comb sync BEE` below (a detached HEAD included), and writes a `comb_synced` event per repo; the cell's base is then main. A repo that cannot move (uncommitted changes, commits main lacks) keeps its base: the keeper writes a `comb_behind` event and tells the queen before the cell starts, naming the repo, how far behind it is and why sync is blocked (`<repo>: comb N commits behind main; sync blocked: <repo>: <why>`). The queen hears each state of the comb once per bee, not at every cell; a new count or blocker is a new state. A cell added with `hive cell add --require-fresh` is blocked instead of starting on the older base; fix the comb, run `hive comb sync BEE`, then `hive cell resume ID`. A cell that runs in the same tree at the time (`--parallel`) leaves the comb as it is. `hive status` prints a line under the table for each repo of the comb that is behind: `<repo>: comb N commits behind main` (`.` is the comb root).

`hive comb sync BEE` moves every repo of the bee's comb onto that repo's main branch, each repo on its own. A repo moves when its tree is clean and it holds no commit main lacks ([on main](#on-main)). On the comb branch the move is a fast-forward, or `git reset --keep <main>` when the branch only holds commits that main already has under other ids. On a detached HEAD (for example a bee that ran `git checkout --detach main` for a read-only cell) it is `git checkout --detach <main>`: the repo stays detached, at main's tip, and no branch is made. A detached HEAD with commits main lacks blocks: the line names each commit at risk and the commands that keep them (`git -C <dir> switch -c hive/<bee>-keep`, then merge that branch) or drop them (`git -C <dir> checkout --detach main`). The output has one line per repo that moved (`<repo>: <branch> moved from X to Y (main)`) or is blocked (`blocked <repo>: <why>`); a blocked repo does not stop the others. The exit code is non-zero only when a repo is blocked, with `synced in part: N moved, M blocked` or `nothing was moved`. It refuses while a cell of the bee is running. After a move it records the new HEADs, so the cancel lock does not take the move for a rogue commit. Nothing is ever reset automatically.

## On main

`comb sync`, `comb gc`, `comb list` and `doctor` count a commit of a comb as on main when one of these holds:

- main reaches it;
- main has a commit with the same patch id (a clean cherry-pick or rebase);
- a commit of main has the line `cherry picked from commit <sha>` (`git cherry-pick -x`), also when you resolved conflicts;
- merging the branch into main would change nothing (`git merge-tree`, git 2.38 or newer): a squash merge, or a port whose patch differs only because the lines around it differ. A branch whose own changes cancel out does not count this way.

A port with resolved conflicts and no `-x` line cannot be recognised: drop it with the command `comb sync` names, or `git reset` in the comb.

[^spawn]: createComb and removeComb
[^comb]: reusableComb, combList, combGC, combBehind, combSync and syncRepo
