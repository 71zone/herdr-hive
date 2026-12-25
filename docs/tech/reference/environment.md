---
type: Reference
title: Environment variables
description: Variables hive reads, and variables it sets for bees.
tags: [environment, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: update
    resource: ../../../cmd/hive/update.go
---

# Read by hive

| Variable | Use |
|---|---|
| `HIVE_CONFIG` | Path of hive.yaml when no `--config` is given. |
| `HIVE_STATE_DIR` | State root. |
| `HIVE_DIR` | Shared [hive dir](../concepts/hive-dir.md) for `hive log add` and `hive signal send` when no hive.yaml is found. |
| `HIVE_BEE` | Name that `hive log add` and `hive signal send` write (`queen` when unset). |
| `HIVE_ROLE` | `bee` makes hive refuse the queen's commands ([bee command guard](../concepts/bee-commands.md)). |
| `HIVE_BEE_CONFIG` | The hive.yaml whose `guards.bee_commands` applies in a bee session. |
| `XDG_STATE_HOME` | Fallback state root parent. |
| `HIVE_NO_UPDATE_CHECK` | Any value turns off the daily update notice. |
| `HIVE_DOWNLOAD_BASE` | Trusted release mirror root for the installer, updater and daily check. Defaults to `https://github.com`. See the [release paths](release.md#install). |
| `HERDR_BIN_PATH` | Path of the `herdr` binary. |
| `HERDR_WORKSPACE_ID` | Default workspace for new tabs. |
| `HERDR_PANE_ID` | The pane `hive adopt` turns into the queen. |
| `AGY_SETTINGS` | Path of agy's settings file. |

# Set for every bee tab

`HIVE_BEE`, `HIVE_STATE_DIR`, `HIVE_DIR` (the absolute path of the shared [hive dir](../concepts/hive-dir.md), `<repo>/.hive` in the main tree, the same for every bee), `HIVE_CONFIG` (when known), a `PATH` that starts with the hive binary's directory, `HIVE_PUSH_GUARD=1`, `HIVE_ROLE=bee` and `HIVE_BEE_CONFIG` (these three for worker bees only, never the queen), and the three `GIT_CONFIG_*` variables of the [push guard](../concepts/push-guard.md) when no repo in the workspace uses `lefthook` or `husky`.

An adopted queen runs in a session that hive did not start, so it has no `HIVE_DIR`. Its hive dir is `<repo>/.hive`, which `hive adopt` prints. `hive log add` and `hive signal send` find the directory from hive.yaml and use `HIVE_DIR` only when no hive.yaml is found. They name the writer by `HIVE_BEE` (`queen` when it is not set).

# Installer only

`HIVE_VERSION` pins a release tag. `HIVE_INSTALL_DIR` sets the destination (default `~/.local/bin`). `HIVE_REPO` sets the repository (default `71zone/herdr-hive`). See [release](release.md#install).
