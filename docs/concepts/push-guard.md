---
type: Concept
title: Push guard
description: A framework-aware pre-push guard that blocks git push in worker bee tabs without breaking project hooks.
tags: [safety, git]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-08T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../spawn.go
  - id: guard
    resource: ../../guard.go
---

# How it works

Worker bee tabs receive `HIVE_PUSH_GUARD=1` (and `HIVE_BEE=<bee>`). The queen and human never receive `HIVE_PUSH_GUARD=1`, so their pushes are never blocked. [^spawn]

When `HIVE_PUSH_GUARD=1` is set, the pre-push guard prints `hive: git push is blocked for agents` to stderr and exits 1. Detection runs per repo (the workspace root and every child repo in `repos:`): [^guard]

1. **lefthook** (`lefthook.{yml,yaml,json}`, `.lefthook.*`, `lefthook-local.*`): `hive guard install` adds a `hive-push-guard` command (`priority: 1`) under `pre-push.commands` in `lefthook-local.yml` and excludes `lefthook-local.yml` via `.git/info/exclude`. New combs copy `lefthook-local.yml`. `core.hooksPath` is not overridden.
2. **husky** (`.husky/` or `core.hooksPath` pointing at it): husky has no per-repo untracked hook file, so `hive guard install --tracked` writes a `# hive-push-guard:start` / `# hive-push-guard:end` block into `.husky/pre-push` and leaves it uncommitted. `core.hooksPath` is not overridden.
3. **plain / none**: `hive` writes `<state root>/hooks/pre-push` and injects `GIT_CONFIG_*` (`core.hooksPath`) into bee tabs. When `HIVE_PUSH_GUARD` is unset, the script chains to the repo's own `pre-push` hook if one exists.

# Commands

`hive guard status`, `hive guard install [--tracked]`, and `hive guard uninstall` inspect, install, or remove the guard per repo. `hive up` warns if a `lefthook` or `husky` repo has no guard installed. [^guard]

# Limit

It stops accidents, not intent. An agent can unset the variables on purpose. The queen briefing also says "Never git push".

[^spawn]: pushGuardEnv
[^guard]: cmdGuard
