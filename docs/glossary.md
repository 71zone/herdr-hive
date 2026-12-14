---
title: Glossary
description: The hive words, one line each.
---

# Glossary

- **Hive**: one project's whole setup of a queen, bees and cells. The file `hive.yaml` describes it.
- **Queen**: the agent that you talk to. She plans the work, gives it to bees, and writes no code.
- **Bee**: a worker agent in its own Herdr tab. It does one cell at a time.
- **Harness**: the agent program that a bee or the queen runs, `omp` or `agy`.
- **Cell**: one small job that ends in exactly one commit. Its status is `todo`, `running`, `done`, `blocked` or `cancelled`.
- **Comb**: a bee's own copy of the project, as a git worktree with its own branch.
- **Keeper**: the background program that starts cells, checks commits, and sends messages to the queen.
- **Reserve**: the bee that takes the cells of a bee that ran out of quota.
- **Swarm**: the move of cells from a bee without quota to its reserve.
- **Forage**: the autopilot mode, in which the queen decides the questions that she can undo.
- **Digest**: one message from the keeper that contains some messages together.
- **Queen watch**: the check that warns the queen when she works too long without a cell. See [Queen watch](queen-watch.md).

Back to [Learn hive](index.md).
