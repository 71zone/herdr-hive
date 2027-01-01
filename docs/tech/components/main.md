---
type: Component
title: cmd/hive/main.go
description: Command table, flag handling and the keeper loop.
tags: [cli]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/main.go
sources:
  - id: main
    resource: ../../../cmd/hive/main.go
  - id: doctor
    resource: ../../../cmd/hive/doctor.go
---

# Role

`cmd/hive/main.go` maps each subcommand to a `cmdX` function. Commands are listed in [commands](../reference/commands.md). It also embeds `cmd/hive/schema/hive.schema.json` (`hive config schema`) and `cmd/hive/brief.md` (`hive brief`, and the text sent to a new [queen](../concepts/queen.md)).

# Shared flag handling

Every command builds a `common` with `-c/--config` and `-p/--project`. Config lookup order:
1. `--config FILE`
2. `$HIVE_CONFIG`
3. `--project NAME`: the config path saved in that project's [state](state.md) by `hive up`
4. the nearest `hive.yaml` in the current directory or a parent

Bees get `HIVE_CONFIG` and `HIVE_STATE_DIR` in their environment ([spawn](spawn.md)), so `hive` works inside any bee tab.

Before dispatch, `refuseBee` (`cmd/hive/beeguard.go`) refuses the queen's commands in a bee session with exit 1 ([bee command guard](../concepts/bee-commands.md)). A new command needs an entry in its `beeCommands` table; `TestEveryCommandHasABeeDecision` fails without one.

# Keeper loop

`cmdRun` writes `keeper.pid`, then loops: lock and load state, reload hive.yaml under that lock (so both name the same bees after `hive bee rename`), run [`Tick`](engine.md), save, append events to `events.jsonl`, print them. It stops on SIGINT, SIGTERM or SIGHUP (a closed pane; not when started with SIGHUP ignored, as with `nohup`), ends the running checks and removes the pid file. `ensureKeeper` starts it detached ([keeper](../concepts/keeper.md)).

# Status

`hive status` shows for each bee: harness, Herdr state (`gone` when the agent is missing, `exhausted` when flagged, `gated` when waiting for `compact`/`reset`/`keep`), branch, dirty file count (children included) and the last commit. Cells follow in a second table: open cells and the cells that finished in the last 24 hours, with a `N older cells hidden, --all to show` line (filter flags in [commands](../reference/commands.md)).

# Doctor

`cmd/hive/doctor.go` runs `hive doctor`. It reuses the checks of the other commands (`LoadConfig` for `config check`, `modelDrift` and `combBehind` from `hive status`, `findCombs`/`combParts` from `comb list`, `guardWarnings` from `guard status`, `updateNotice`) and turns each problem into a finding with a severity and a fix command. The three safe fixes run through the same code as their commands: `ensureKeeper`, `installSkill` and `combGC` without `--force` under the project lock. `doctorEnv` carries the host, config loader, skill dirs and keeper starter, so tests run it on the fake host in temp dirs.
