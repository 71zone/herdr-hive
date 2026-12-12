---
type: Concept
title: Meta-workspace
description: A parent directory that holds several child git repos; bees work and are verified in each child.
tags: [git, multi-repo]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: config
    resource: ../../config.go
  - id: engine
    resource: ../../engine.go
---

# Problem

A parent repo can list its children in `.gitignore`. Its worktree then has none of them, and a bee in a comb cannot edit them.

# Solution

Set `repos` in [hive.yaml](/reference/hive-yaml.md):

- `repos: [auto]`: every direct, non-dot subdirectory with its own `.git`.
- `repos: [web, api]`: named relative paths inside `repo`. A path without `.git` is an error.
- `repos: [auto, ~/src/shared-lib]`: an absolute path (or `~/...`) outside `repo` is an **external repo**. Its name is its directory name; it must not clash with a child repo or another external repo. An absolute path inside `repo` is an error (write it as a relative path).

Effects:
- [Comb](/concepts/comb.md) creation adds a worktree per child on the same branch name, and one per external repo next to the comb (`<comb>--<name>`). The [cell](/concepts/cell.md) prompt lists each external worktree path.
- A bee without a comb works in the real directories (external repos included); hive still tracks them.
- A [cell](/concepts/cell.md) must end in one commit in each repo it touched. A commit in any configured child repo counts as the cell's commit regardless of when the child repo was added or discovered: for comb-less bees `repos:` is re-checked on dispatch and verify; for comb bees every child of `repos:` that is a git repo inside the comb (a comb worktree, or a clone or worktree put there by hand) is added on dispatch and verify, and its HEAD at dispatch is the base. There is no shared commit across repos, because git has none.
- `hive status` counts dirty files in child and external repos too, and shows the newest commit among all of a bee's repos, labelled `<name>: ` when it is not the main repo. The queen row reads `repo` and its child repos, not the queen's current directory.
- `hive adopt` writes `repos: [auto]` when it finds child repos. [^config]
- A child that leaves `repos:`, or whose worktree is removed from a comb, is dropped from each bee by the next keeper pass with one `child_dropped` event; a running cell goes on with the other repos instead of blocking.
- The [hive dir](/concepts/hive-dir.md) `.hive/` lives at the workspace root, not in a child repo. Every comb links to it at its root, so bees in different combs read and write the same files.

[^config]: SubRepos, ExtRepos, WorkRepos
