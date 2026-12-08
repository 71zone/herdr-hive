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

Effects:
- [Comb](/concepts/comb.md) creation adds a worktree per child on the same branch name.
- A bee without a comb works in the real directories; hive still tracks the children.
- A [cell](/concepts/cell.md) must end in one commit in each repo it touched. A commit in any configured child repo counts as the cell's commit regardless of when the child repo was added or discovered (for comb-less bees, `repos: [auto]` is re-checked on dispatch and verify). There is no shared commit across repos, because git has none.
- `hive status` counts dirty files in children too.
- `hive adopt` writes `repos: [auto]` when it finds child repos. [^config]

[^config]: SubRepos
