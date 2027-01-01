---
type: Overview
title: Architecture
description: How hive is built and how one cell travels from the queen to a commit.
tags: [architecture, overview]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: engine
    resource: ../../cmd/hive/engine.go
  - id: spawn
    resource: ../../cmd/hive/spawn.go
  - id: main
    resource: ../../cmd/hive/main.go
---

# What hive is

hive is a single static Go binary (`hive`). It runs a **hive** of coding agents inside [Herdr](https://herdr.dev), a terminal multiplexer. The human chats with one [queen](concepts/queen.md). The queen queues [cells](concepts/cell.md). [Bees](concepts/bee.md) do the work in their own Herdr tabs. A background [keeper](concepts/keeper.md) dispatches cells and checks the result.

hive has no server and no database. State is one JSON file per project. Herdr holds the agents; git holds the work.

# Runtime picture

```mermaid
flowchart LR
  human([human]) <-->|chat| queen[queen tab]
  queen -->|hive cell add / tell / decide| cli[hive CLI]
  cli <-->|flock| state[(state.json)]
  keeper[keeper daemon] <-->|flock, every 3s| state
  keeper -->|agent prompt / read / status| herdr[Herdr]
  herdr --- bee1[bee tab] & bee2[bee tab]
  bee1 & bee2 -->|one commit per cell| git[(git repo / combs)]
  keeper -->|git rev-list, status| git
  keeper -->|done / blocked / swarm| queen
```

The CLI and the keeper are separate processes. They never talk directly. They meet in `state.json` under an exclusive lock ([state](components/state.md)).

# Life of a cell

1. The queen runs `hive cell add "title" --to BEE`. The cell is `todo` ([cell](concepts/cell.md)).
2. On its next pass the keeper finds the cell has its dependencies done and its bee idle. It records the bee's HEAD (and each child repo's HEAD) and prompts the bee. The cell is `running`.
3. The bee works and replies `done`.
4. When the bee stops working, the keeper counts commits since the recorded HEAD and checks for a clean tree.
5. Exactly one commit and a clean tree: the cell is `done`, and the queen gets a message. Otherwise the keeper nudges the bee, up to 2 times, then marks the cell `blocked`.
6. If the bee's screen shows an out-of-quota message and the cell's work is missing or fails a check, the keeper starts a [swarm](concepts/swarm.md): the bee's open cells move to its reserve bee.

The full rules are in [engine](components/engine.md).

# Layers

| Layer | File | Owns |
|---|---|---|
| CLI | [main](components/main.md) | Command parsing, keeper loop, status output |
| Engine | [engine](components/engine.md) | The tick: dispatch, verify, nudge, swarm |
| Spawn | [spawn](components/spawn.md) | Bee start, combs, push guard, agy trust |
| Decisions | [decide](components/decide.md) | decide, answer, forage, harvest |
| State | [state](components/state.md) | JSON file, lock, atomic save |
| Config | [config](components/config.md) | `hive.yaml` load, validation, quota patterns |
| Host | [host](components/host.md) | The only door to Herdr, git, desktop notices |

Everything the engine needs from the outside goes through the `Host` interface, so tests replace Herdr and git with a fake.

# Design rules

- **One cell, one commit.** The commit is the unit of review and of undo ([cell](concepts/cell.md)).
- **Bees never push.** A pre-push hook blocks it ([push guard](concepts/push-guard.md)).
- **Bees do not run queen commands.** `hive` refuses write and control commands in a bee tab ([bee command guard](concepts/bee-commands.md)). Like the push guard, it stops mistakes, not intent.
- **The human talks to one agent.** Choices pass through `hive decide` so a later [harvest](concepts/harvest.md) can show what was decided and how to undo it.
- **State is plain files.** Everything under the [state directory](reference/files-on-disk.md) can be read with `cat`.
