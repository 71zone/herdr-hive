---
type: Component
title: cmd/hive/host.go and cmd/hive/herdr.go
description: The Host interface, its real implementation, and the Herdr CLI wrapper.
tags: [integration, testing]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/host.go
sources:
  - id: host
    resource: ../../../cmd/hive/host.go
  - id: herdr
    resource: ../../../cmd/hive/herdr.go
---

# Host

The engine and the commands talk to the world only through `Host`. `realHost` runs the `herdr` binary (`$HERDR_BIN_PATH`, else `herdr` on PATH) and `git`. Tests inject a fake.

| Method | Real implementation |
|---|---|
| `TabCreate` | `herdr tab create --workspace W --cwd D --label L --env K=V ...` |
| `TabClose`, `TabRename` | `herdr tab close`, `herdr tab rename` |
| `AgentStart` | `herdr agent start NAME --kind K --pane P -- args` |
| `AgentStatus` | `herdr agent get`, field `agent_status` |
| `AgentPrompt` | `herdr agent prompt NAME TEXT` |
| `AgentRead` | `herdr agent read --source recent-unwrapped --lines 4n` (falling back to `--source visible` on `agent_not_idle` or when blocked), keeps the last `n` non-blank lines |
| `AgentInfo`, `AgentList`, `AgentRename` | `herdr agent get`, `herdr agent list`, `herdr agent rename` |
| `Git` | `git -C dir args`, output trimmed |
| `PaneRun` | `herdr pane run` |
| `Daemon` | start a detached process with `Setsid`, output to a log file |
| `Notify` | macOS `osascript` notification; best effort |

# Herdr envelope

`herdr()` decodes `{"result": ...}` or `{"error": {code, message}}` from Herdr's JSON output. `agentInfo` keeps both fields of a Herdr agent record: `agent` is the harness type (`omp`, `agy`) and `name` is the agent name (`<project>-queen`, `<project>-<bee>`). Code that matches agents by name (`hive queens`, `hive tell --queens`, `hive adopt`) reads `name`, never `agent`. `agentInfo.Kind()` returns the harness from `agent_session.agent` first, then `agent`.

# Platform

Notifications use `osascript`, so they work on macOS only. Windows is not supported.
