---
type: Concept
title: Bee command guard
description: hive refuses the queen's commands in a bee session (HIVE_ROLE=bee), with guards.bee_commands to turn it off.
tags: [safety, bee, queen, cli]
generated: { by: omp/claude-opus-5-6, at: 2026-12-25T00:00:00Z }
status: stable
sources:
  - id: beeguard
    resource: ../../../cmd/hive/beeguard.go
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: main
    resource: ../../../cmd/hive/main.go
---

# How it works

Every bee tab that hive opens gets `HIVE_ROLE=bee`, `HIVE_BEE=<bee>` and `HIVE_BEE_CONFIG=<hive.yaml of the hive that started it>`: bees with and without a comb, reserve bees, and bees whose pane hive restarts. `hive reset` and `hive compact` that keep the pane keep its environment. The queen's tab never gets `HIVE_ROLE`. [^spawn] A tab that herdr restores after a server restart has none of these variables; hive [restarts the bee](bee.md#a-bee-herdr-resumed) once it is idle.

Before it dispatches a command, `hive` checks `HIVE_ROLE`. In a bee session a queen command prints one line to stderr and exits 1: [^main]

```
hive cell add: this command is for the queen (you are bee dev); send the queen a note with: hive signal send "text"
```

The check comes before any config is loaded, so it does not matter which project the command points at with `HIVE_CONFIG`, `HIVE_STATE_DIR`, `--config` or `--project`.

A keeper started from a bee session (possible with `allow`) does not inherit the three variables, so the keeper and the commands it runs are not taken for a bee.

# Decisions

One rule: commands that write or control are the queen's; commands that read, and a bee's own log line and signal, are open. [^beeguard]

| Command | In a bee session |
|---|---|
| `log add`, `signal send` | open |
| `cell show`, `cell list`, `status`, `read`, `bee list`, `comb list`, `ask list`, `ask show`, `schedule list`, `queens`, `guard status`, `forage status` | open |
| `config get`, `config list`, `config check`, `config schema`, `config path`, `config answer list` | open |
| `report`, `stats`, `brief`, `skill print`, `help`, `version` | open |
| `doctor` | open; refused with `--fix` |
| `eval`, `eval --capture`, `eval grade`, `eval compare`, `eval plan` | open |
| `eval real`, `eval run` | refused (they start real bees); open with `--dry-run` |
| `cell add`, `cell cancel`, `cell pause`, `cell resume`, `cell done` | refused |
| `config set`, `config unset`, `config add`, `config remove`, `config answer add`, `config answer rm` | refused; open with `--dry-run` |
| `bee add`, `bee rename`, `bee rm`, `bee set` | refused; open with `--dry-run` |
| `bee sync`, `up`, `down`, `spawn`, `rm`, `revive`, `reset`, `compact`, `keep`, `stop`, `comb gc`, `comb sync`, `keeper` | refused |
| `tell` | refused; `tell --queens --dry-run` is open |
| `reply` | refused |
| `answer`, `decide`, `forage on`, `forage off` | refused |
| `harvest` | refused, because it moves the harvest mark; open with `--peek` |
| `every`, `at`, `schedule rm`, `schedule pause`, `schedule resume` | refused |
| `adopt`, `guard install`, `guard uninstall`, `skill install` | refused |
| `migrate`, `release` | refused; open with `--dry-run` |
| `update` | refused; open with `--check` |

`--help` always prints the usage. A `--dry-run` counts only when the command would read it as its own flag: not after `--`, and not in the place of another flag's value (`--model --dry-run`).

# Switch

`guards.bee_commands: deny|allow` in [hive.yaml](../reference/hive-yaml.md#guards), default `deny`. hive reads it from the file in `HIVE_BEE_CONFIG`, never from the config that the command names, so a bee cannot get `allow` by pointing `HIVE_CONFIG` at another project. When the variable is not set, or the file cannot be read or is not valid, the answer is `deny`. A change works at once, without a restart of the bee. With `allow`, a bee may run every command, also against another project.

# Limit

This is a guard against mistakes and confused bees, not a security boundary. A bee runs as the same user as the queen. It can unset `HIVE_ROLE`, change `HIVE_BEE_CONFIG`, or edit `hive.yaml` and the state files directly (`guards.deny` keeps `hive.yaml` out of its commits, not out of its reach). hive does not claim to stop a hostile bee.

- A bee that was started by an older hive has no `HIVE_ROLE`. The guard starts for it when its tab is opened again, for example with `hive rm BEE` and `hive spawn BEE`.
- A session that you start by hand in a bee's tab has the variable too. Run `hive adopt` in a pane that hive did not open.

[^beeguard]: The `beeCommands` table and `refuseBee` in `cmd/hive/beeguard.go`.
[^spawn]: The `hiveEnv` function in `cmd/hive/spawn.go`.
[^main]: The `main` function in `cmd/hive/main.go`.
