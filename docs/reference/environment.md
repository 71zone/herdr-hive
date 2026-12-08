---
type: Reference
title: Environment variables
description: Variables hive reads, and variables it sets for bees.
tags: [environment, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../spawn.go
  - id: update
    resource: ../../update.go
---

# Read by hive

| Variable | Use |
|---|---|
| `HIVE_CONFIG` | Path of hive.yaml when no `--config` is given. |
| `HIVE_STATE_DIR` | State root. |
| `XDG_STATE_HOME` | Fallback state root parent. |
| `HIVE_NO_UPDATE_CHECK` | Any value turns off the daily update notice. |
| `HIVE_UPDATE_API` | GitHub API root, for a mirror or tests. |
| `GITHUB_TOKEN`, `GH_TOKEN` | Optional token for update calls. |
| `HERDR_BIN_PATH` | Path of the `herdr` binary. |
| `HERDR_WORKSPACE_ID` | Default workspace for new tabs. |
| `HERDR_PANE_ID` | The pane `hive adopt` turns into the queen. |
| `AGY_SETTINGS` | Path of agy's settings file. |

# Set for every bee tab

`HIVE_BEE`, `HIVE_STATE_DIR`, `HIVE_CONFIG` (when known), a `PATH` that starts with the hive binary's directory, `HIVE_PUSH_GUARD=1` (worker bees only, never queen), and the three `GIT_CONFIG_*` variables of the [push guard](/concepts/push-guard.md) when no repo in the workspace uses `lefthook` or `husky`.

# Installer only

`HIVE_VERSION`, `HIVE_INSTALL_DIR`, `HIVE_REPO`, `HIVE_UPDATE_API` ([release](/reference/release.md)).
