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
  - id: beerename
    resource: ../../../cmd/hive/beerename.go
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

`Spawn` ([spawn](../components/spawn.md)) is idempotent: a bee whose Herdr agent is alive is left alone. Herdr can drop agent names over a restart: an unnamed session of the bee's harness in its recorded pane and directory is that bee, and gets the name back. A bee whose agent is gone starts again and reuses its comb if the directory still exists. [^spawn]

- `hive up` starts the queen and every bee that is not `dormant`.
- `hive up --keeper-only` starts the [keeper](keeper.md) and no bee.
- `hive spawn BEE` starts one bee, dormant ones too.
- A swarm starts a dormant reserve by itself ([swarm](swarm.md)).
- `hive rm BEE` closes the tab and forgets the bee. `--comb` also removes the comb and its `hive/<bee>-<UTC>` branch in every repo. Dirty combs and combs with commits that are not [on main](comb.md#on-main) require `--force`. Without `--comb` the comb stays, and the next `hive spawn BEE` reuses it ([comb](comb.md)).
- `hive down` closes every bee tab and stops the keeper. Combs and cells are kept.

# Rename

`hive bee rename OLD NEW [--dry-run]` gives a bee a new name and keeps everything else. The bee must be idle (or have no open tab) and have no running cell. [^beerename]

| Place | What happens |
|---|---|
| hive.yaml | the `bees:` key, and each `reserve` and `routes` value that names the bee; comments and key order stay, and the file is validated before the write |
| state | the bee record, `bee` and `from` of every cell (queued cells dispatch under the new name), questions, schedules, shared-tree marks; the rename itself is recorded in `renames` |
| `events.jsonl` | one `bee_renamed` event; older events are not rewritten, but `hive stats`, `hive report` and `hive harvest` read them under the new name |
| Herdr | the agent (`<project>-NEW`) and the tab label (`<project>/NEW`); the session keeps running |
| comb | nothing moves. The directory and the `hive/OLD-<UTC>` branch keep the old name, because a running session works in that directory and it may hold uncommitted changes or unmerged commits. The state links the comb, and combs kept by `hive rm`, to the new name |
| `HIVE_BEE` in the open tab | keeps the old name, because the environment of a running process cannot change. Signals and log lines from that tab carry the old name. The command says so and does not restart the bee; `hive rm NEW` and `hive spawn NEW` open a new tab (this ends the session; a comb with uncommitted changes is not [reused](comb.md#reuse), so commit first) |
| free text | notes, signals, `log.md` lines and cell specs written before the rename keep the old name |

The command holds the state lock from the first check to the last write, and the keeper reads hive.yaml under the same lock, so a running keeper never mixes the two names. The order is Herdr agent, hive.yaml, state. When a step fails, the steps before it are undone and the error says what is left. A tab label that Herdr refuses is only a warning.

Without a state file (before the first `hive up`) only hive.yaml changes.

# Harness flags

`permissions: yolo` (default) adds `--approval-mode=yolo` for `omp` and `--dangerously-skip-permissions` for `agy`. `ask` adds nothing. `model` becomes `--model M`. `args` are appended last.

# Running model

`--model` applies to the first session of an omp process only. After `/new` (`hive reset`) a pane can run omp's default model while the launch record still names the configured one. So hive reads the model a bee really runs from its omp session transcript (the JSONL file herdr names in `agent_session.value` of `herdr agent list`): the newest `model_change` entry (`"model": "provider/id"`) or assistant message (`provider` and `model`) in the last 256 KiB. `model_usage` lines (side calls such as titles) do not count. With no transcript, another harness, or no model entry, the running model is unknown and hive uses the model the pane was started with; it never guesses.

Drift is a running model that does not match `model` in hive.yaml. The match ignores the provider prefix, a `:thinking` or `:speed` suffix, case, a `claude-` prefix, and `.` versus `-`, and a family name matches its versions: `anthropic/claude-opus-5-5` matches `claude-opus-5-5` and `opus`, `sonnet-5.5` matches `sonnet-5-5`. A bee with no `model` in hive.yaml is compared with its launch record only. `hive status`, `hive bee list` and `hive doctor` show drift, also for a working bee: they read its session read-only and add that the hive.yaml model applies when it is idle (`hive bee sync BEE`; doctor offers no safe fix for it then). `hive reset`, `hive bee sync` and `hive doctor --fix` restart an idle bee on the configured model.

A reset that sends `/new` (`hive reset`, or the keeper's context policy, issue 66) leaves a model check to the keeper. omp writes a session's transcript with its first assistant message, so right after `/new` the model is unknown: the bee's next cell goes out, and the check waits without a message to the queen (issue 77). Once the transcript names a model, the configured one ends the check. Another one restarts the pane on the configured model (`syncBee`, as `hive bee sync`) when the bee is idle; a working bee is restarted after its cell, before the next one. A bee with a blocked cell is not restarted, since the restart loses the session that cell resumes in: its next cells wait until the blocked cell is resumed and done, closed or cancelled, and the queen is told once. A `model_check` event records each result. This runs only for an omp bee with `model` in hive.yaml whose transcript herdr names.

## A bee herdr resumed

After its server restarts, for example after a machine reset, herdr opens a new shell in each pane and resumes the agent there with `omp --resume=PATH` or `agy --conversation ID`. Nothing hive set remains: not the `--model`, permission or `args` flags, and not the tab's variables, so the [bee command guard](bee-commands.md) and the [push guard](push-guard.md) are off and `hive` may not be on `PATH`. Variables cannot be added to a running process.

hive reads the arguments of the pane's process (`herdr pane process-info`). A bee it started whose process has a resume flag that hive did not pass (`--resume`, `--restore`, `--session`, `--conversation` or `--continue`) counts as resumed. The keeper restarts such a bee in a new tab as soon as its pane is idle or done, with the flags and variables hive.yaml gives now (`restored` event and queen notice). The comb, branch and cells stay: a running cell [goes to the new session again](cell.md#a-new-session), a blocked one stays blocked until `hive cell resume`. The conversation does not carry over. A working bee, a bee whose cell is being verified and the queen are not restarted; `hive status`, `hive bee list` and `hive doctor` name them. `hive bee sync`, `hive reset` and `hive doctor --fix` restart an idle resumed bee too.

# State kept per bee

Name, agent, harness, pane, tab, cwd, comb path, branch, child and external repos (`subs`, `ext`), start time, `adopted`, `exhausted` and an exhausted note, and the context gate ([state](../components/state.md)). [^state]

# Context gate

After a cell finishes (with `context_gate` on, or when a context policy applies) or after a `rogue_commit`, the bee's context gate is `pending` and the keeper dispatches nothing to it until `hive compact|reset|keep BEE` clears it. `hive status` and `hive cell list` say so on each todo cell of that bee. The gate belongs to the bee in the state: `hive rm BEE` drops it with the bee, so a respawned bee starts without one. The gate is `""` or `pending` and changes only through one table in `cmd/hive/state.go` (`gateTransitions`); a change not in it is refused. The table below is generated from it.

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
[^beerename]: `beeRename` and `renameBee` in `cmd/hive/beerename.go`.
