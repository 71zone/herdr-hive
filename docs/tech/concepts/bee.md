---
type: Concept
title: Bee
description: A worker agent in its own Herdr tab, optionally inside its own comb.
tags: [roles]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: state
    resource: ../../../cmd/hive/state.go
---

# Definition

A bee is one coding agent that does [cells](cell.md). It has a name (`^[a-z][a-z0-9_-]{0,31}$`), a harness, and optionally a model, extra args, a [comb](comb.md), a [reserve](swarm.md) and a dormant flag. Config fields are in [hive.yaml](../reference/hive-yaml.md).

# Identity

| Thing | Value |
|---|---|
| Herdr agent name | `<project>-<bee>` |
| Herdr tab label | `<project>/<bee>` |
| Working directory | the comb, or the project `repo` when the bee has no comb |
| Branch | `hive/<bee>-<UTC stamp>` when it has a comb |

# Start and stop

`Spawn` ([spawn](../components/spawn.md)) is idempotent: a bee whose Herdr agent is alive is left alone. A bee whose agent is gone starts again and reuses its comb if the directory still exists. [^spawn]

- `hive up` starts the queen and every bee that is not `dormant`.
- `hive spawn BEE` starts one bee, dormant ones too.
- A swarm starts a dormant reserve by itself ([swarm](swarm.md)).
- `hive rm BEE` closes the tab and forgets the bee. `--comb` also removes the comb and its `hive/<bee>-<UTC>` branch in every repo. Dirty combs require `--force`. Without `--comb` the comb stays, and the next `hive spawn BEE` reuses it ([comb](comb.md)).
- `hive down` closes every bee tab and stops the keeper. Combs and cells are kept.

# Harness flags

`permissions: yolo` (default) adds `--approval-mode=yolo` for `omp` and `--dangerously-skip-permissions` for `agy`. `ask` adds nothing. `model` becomes `--model M`. `args` are appended last.

# Running model

`--model` applies to the first session of an omp process only. After `/new` (`hive reset`) a pane can run omp's default model while the launch record still names the configured one. So hive reads the model a bee really runs from its omp session transcript (the JSONL file herdr names in `agent_session.value` of `herdr agent list`): the newest `model_change` entry (`"model": "provider/id"`) or assistant message (`provider` and `model`) in the last 256 KiB. `model_usage` lines (side calls such as titles) do not count. With no transcript, another harness, or no model entry, the running model is unknown and hive uses the model the pane was started with; it never guesses.

Drift is a running model that does not match `model` in hive.yaml. The match ignores the provider prefix, a `:thinking` or `:speed` suffix, case, a `claude-` prefix, and `.` versus `-`, and a family name matches its versions: `anthropic/claude-opus-5-5` matches `claude-opus-5-5` and `opus`, `sonnet-5.5` matches `sonnet-5-5`. A bee with no `model` in hive.yaml is compared with its launch record only. `hive status`, `hive bee list` and `hive doctor` show drift, also for a working bee: they read its session read-only and add that the hive.yaml model applies when it is idle (`hive bee sync BEE`; doctor offers no safe fix for it then). `hive reset`, `hive bee sync` and `hive doctor --fix` restart an idle bee on the configured model.

The keeper's context policy (`reset`, or `auto` that picks `reset`) does the same as `hive reset` (issue 66): when the old session already runs another model it restarts the pane; otherwise it sends `/new`, holds the bee's next cell, and on later passes reads the new session's transcript. A model other than hive.yaml's restarts the pane on the configured one (`syncBee`, as `hive bee sync`), and a `model_check` event records the result. When no new session model shows within 10 s, the check ends, the cell goes out, and the queen hears `hive could not read the model of the new session of BEE ...`. This runs only for an omp bee with `model` in hive.yaml whose transcript herdr names.

# State kept per bee

Name, agent, harness, pane, tab, cwd, comb path, branch, child and external repos (`subs`, `ext`), start time, `adopted`, `exhausted` and an exhausted note, and the context gate ([state](../components/state.md)). [^state]

# Context gate

After a cell finishes (with `context_gate` on, or when a context policy applies) or after a `rogue_commit`, the bee's context gate is `pending` and the keeper dispatches nothing to it until `hive compact|reset|keep BEE` clears it. The gate is `""` or `pending` and changes only through one table in `cmd/hive/state.go` (`gateTransitions`); a change not in it is refused. The table below is generated from it.

A context policy decides the gate once instead of after every cell: `context: keep|compact|reset|auto` on the bee in `hive.yaml`, `hive cell add ... --context keep|compact|reset|auto` on one cell, or `guards.context_default` for every bee (the cell's value wins, then the bee's, then the default). With a policy the queen gets no prompt. The keeper waits until the bee is idle or done, runs the same action as the command, and writes a `gate_compact`, `gate_reset` or `gate_keep` event. The policy applies even with `context_gate: false`. A `rogue_commit` gate still waits for the queen, and when the action fails the queen gets the usual prompt with the error. Without a policy the queen decides, as before.

`auto` picks the action when the bee is idle, from the bee's first queued cell, by these rules in order:

| Rule | Action |
|---|---|
| No cell is queued for the bee | `reset` |
| The next cell has `--after` the finished cell, and the finished cell has `--after` a cell of the same bee (the bee is mid-chain) | `keep` |
| The next cell has `--after` the finished cell | `compact` |
| The next cell shares the spec directory (below `.hive/specs/`, or the spec file's directory elsewhere; specs directly in `.hive/specs/` share none) or the title topic (the single word before the first `:`, case-insensitive: `auth: add login`) of the finished cell | `compact` |
| Otherwise (the next cell is unrelated) | `reset` |

The keeper records the decision on the finished cell; `hive cell show` prints it as `gate: auto -> compact because next cell #N depends on it`, and the `gate_*` event names the same reason. A cell queued after the decision does not change it.

<!-- BEGIN GENERATED context-gate-transitions: go test ./cmd/hive -run TestTransitionDocs -update -->
```mermaid
stateDiagram-v2
  none --> none: hive compact/reset/keep on a bee with no gate
  none --> pending: a cell finishes (gate on or a context policy), rogue_commit
  pending --> none: hive compact/reset/keep, the keeper applies a context policy
  pending --> pending: rogue_commit while the gate is pending
```

| From | To | Caused by |
|---|---|---|
| none (`""`) | none (`""`) | `hive compact\|reset\|keep` on a bee with no gate |
| none (`""`) | `pending` | a cell finishes (gate on or a context policy), rogue_commit |
| `pending` | none (`""`) | `hive compact\|reset\|keep`, the keeper applies a context policy |
| `pending` | `pending` | rogue_commit while the gate is pending |
<!-- END GENERATED context-gate-transitions -->

[^spawn]: The `Spawn` function in `cmd/hive/spawn.go`.
[^state]: Bee state
