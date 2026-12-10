---
type: Concept
title: Comb
description: A bee's private git worktree, with one more worktree per child repo in a meta-workspace.
tags: [git, isolation]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../spawn.go
---

# Definition

A comb is a git worktree that only one bee uses, so bees on the same repo do not collide. A bee gets a comb when its config says `comb: true`. [^spawn]

# Naming and placement

- Path: `<combs.root>/<repo>--<bee>-<UTC yyyymmdd-hhmmss>`. The default root is `~/Projects/.combs`.
- Branch: `hive/<bee>-<UTC stamp>`.
- Start point: `combs.base` (default `HEAD`). A [reserve](/concepts/swarm.md) bee starts from the failed bee's branch.
- hive tries `git coworktree add` first (APFS copy-on-write clone) and falls back to `git worktree add`.

# Child repos

In a [meta-workspace](/concepts/meta-workspace.md) the parent repo cannot hold its children (it gitignores them). hive adds one worktree per child at the same relative path inside the comb, on the same branch name. A child without any commit is skipped with a note on stderr. If any child worktree fails, hive removes what it made and returns an error.

# Removal

`removeComb` removes each child worktree from its owning child repo, then removes the wrapper worktree. It deletes the `hive/<bee>-<UTC>` branch in every repo. `hive rm BEE --comb` and a failed spawn use it; removal prunes missing or broken worktree registrations. Dirty combs still refuse removal unless `--force` is set. For agy bees hive also removes the comb path from agy's trusted workspaces.

[^spawn]: createComb and removeComb
