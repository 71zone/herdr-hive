---
title: Glossary
description: Every hive word, in one line each, to look up when you need it.
---

# Glossary

The words hive uses, in alphabetical order. [What is hive](what-is-hive.md) shows how they fit together.

- **Bee**: a worker agent in its own Herdr tab. It takes one cell at a time from the queen.
- **Cell**: one small piece of work that ends in exactly one commit. Its status is `todo`, `running`, `done`, `blocked` or `cancelled`.
- **Comb**: a bee's own copy of the project: a git worktree on its own branch, named `hive/<bee>-<time>`. When you rename a bee, its comb keeps the old name.
- **Digest**: one message from the keeper that bundles several notes that arrived close together.
- **Dormant**: a bee that does not start with the hive. It starts only when needed, for example as a reserve.
- **Forage**: the autopilot. While it is on, the queen decides questions that are easy to undo, and logs them for you.
- **Harness**: the agent program a session runs: `omp` or `agy`.
- **Harvest**: the summary of what happened while you were away: what waits for you, what forage decided, and which cells finished or got stuck.
- **Herdr**: the terminal app that runs every agent in its own tab. Hive needs it.
- **Hive**: one project's whole setup: the queen, the bees, the cells, and the `hive.yaml` file that describes them.
- **hive.yaml**: the file that lists the queen, the bees and the settings of a hive. The queen edits it for you.
- **Keeper**: the background process that hands cells to bees, checks their commits, nudges stuck bees, and reports to the queen.
- **Queen**: the agent session you talk to. She plans the work, writes the cells and hands them to bees. She writes no code.
- **Queen watch**: the keeper's check that reminds a queen who works too long without handing out a cell. See [Queen watch](queen-watch.md).
- **Reserve**: the backup bee that takes over a bee's cells when that bee runs out of quota.
- **Schedule**: a timer the keeper runs to send a message or add a cell, so no agent has to keep checking.
- **Swarm**: the move of cells from a bee that ran out of quota to its reserve.

Back to the [start page](index.md).
