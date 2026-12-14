---
type: Concept
title: Queen
description: The one agent the human talks to; it queues cells for bees and writes no code.
tags: [roles]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: brief
    resource: ../../brief.md
  - id: adopt
    resource: ../../adopt.go
---

# Definition

The queen is a coding agent (harness `omp` or `agy`) that runs in a Herdr tab. The human chats only with it. It controls bees through the `hive` CLI and writes no code itself. [^brief]

# How a queen starts

- `hive up` spawns it first, then sends it the briefing from `brief.md` (also printed by `hive brief`).
- `hive adopt` turns an already running session into the queen. It renames the Herdr agent to `<project>-queen`, records it with `Adopted: true` and starts the [keeper](/concepts/keeper.md). `hive down` and `hive rm` never close an adopted tab. [^adopt]
- A queen pane can outlive the project's state (for example a reused pane after the state was removed). Then every command that needs the state fails with `project "P" is not up`, and in that pane it says `run: hive adopt`, not `run: hive up`: `hive up` refuses to start a queen while the agent `<project>-queen` runs. Run `hive adopt` there, then `hive up`.

# Constraints

- The config `queen:` block takes `harness`, `model`, `args` and `permissions`. It cannot set `comb`, `dormant` or `reserve` ([config](/components/config.md)).
- "queen" is a reserved name: no [bee](/concepts/bee.md) can use it.
- The keeper sends the queen a prompt for every `done`, `blocked` and `swarm` event. Within `guards.digest_s` (default 20 s; `0` sends each one at once) the keeper merges its notices for the queen into one message: `[hive] digest: N notices (2 done, 1 signal)`, then one line per notice grouped by kind. A lone notice goes as it is. An urgent notice (`ask`, `asking`, `blocked`, `exhausted`, `rogue_commit`) goes in the pass it arrives, with every line already held.

# Other queens

Several hives can run in one Herdr, each with its own queen named `<project>-queen`. `hive queens` lists the other ones (every agent in `herdr agent list` whose name ends in `-queen`, except this hive's queen and the agent in the caller's pane): name, pane, state and the base name of its working directory. `hive tell --queens TEXT` prompts each of them and prints one line per queen (`prompted`, `not found`, `error: ...`); `--dry-run` lists the targets only. `queens.ignore` in hive.yaml (`hive config add queens.ignore NAME`) skips queens by name. No queen name is built in.

[^brief]: Queen briefing
[^adopt]: hive adopt
