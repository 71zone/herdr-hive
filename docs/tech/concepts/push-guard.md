---
type: Concept
title: Push guard
description: A framework-aware pre-push guard that blocks git push in worker bee tabs without breaking project hooks.
tags: [safety, git]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-08T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: guard
    resource: ../../../cmd/hive/guard.go
---

# How it works

Worker bee tabs receive `HIVE_PUSH_GUARD=1` (and `HIVE_BEE=<bee>`). The queen and human never receive `HIVE_PUSH_GUARD=1`, so their pushes are never blocked. [^spawn]

When `HIVE_PUSH_GUARD=1` is set, the pre-push guard prints `hive: git push is blocked for agents` to stderr and exits 1. Detection runs per repo (the workspace root and every child repo in `repos:`): [^guard]

1. **lefthook** (`lefthook.{yml,yaml,json}`, `.lefthook.*`, `lefthook-local.*`): `hive guard install` adds a `hive-push-guard` command (`priority: 1`) under `pre-push.commands` in `lefthook-local.yml` for the main checkout and every existing comb, and excludes `lefthook-local.yml` via `.git/info/exclude` (which covers all worktrees). `Spawn` also installs the guard automatically into every new comb (and child-repo worktree) as well as reused combs before starting the bee tab, failing closed (aborting spawn and removing a new comb) if installation fails. `core.hooksPath` is not overridden.
2. **husky / plain / none**: `hive` writes `<state root>/hooks/pre-push` (plus commit-hook chainers) and injects `GIT_CONFIG_*` (`core.hooksPath`) into bee tabs. When `HIVE_PUSH_GUARD` is unset, the scripts chain to the repo's own configured `core.hooksPath` (such as `.husky/_`) or `hooks/` directory. This works across worktrees without modifying tracked `.husky/` files.

# Commands

`hive guard status`, `hive guard install`, and `hive guard uninstall` inspect, install, or remove the guard per repo and comb. `hive up` warns if a `lefthook` repo or comb has no guard installed. [^guard]

# Limit

A tab that herdr restores after a server restart has no `HIVE_PUSH_GUARD`; hive [restarts the bee](bee.md#a-bee-herdr-resumed) in a new tab once it is idle, and until then it can push.

It stops accidents, not intent. An agent can unset the variables on purpose. The queen briefing also says "Never git push". The [bee command guard](bee-commands.md), which refuses the queen's `hive` commands in bee tabs, has the same limit.

[^spawn]: The `pushGuardEnv` function in `cmd/hive/spawn.go`.
[^guard]: The `cmdGuard` function in `cmd/hive/guard.go`.
