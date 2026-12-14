---
title: What is hive
description: The idea of hive, and who does what.
---

# What is hive

## The idea

A coding agent works well on one small, clear job. Hive gives you a team of agents and keeps each agent on such jobs.

- You talk to one agent only. This agent plans the work and splits it into small jobs.
- Other agents do the jobs. Each agent works in its own copy of the project.
- Each job ends in exactly one git commit. A background program checks this.
- Hive stops each `git push` from the agents. You decide what goes to the remote.
- When an agent runs out of quota, hive moves its jobs to a backup agent.

## The words

- **Hive**: one project's whole setup. The file `hive.yaml` describes it.
- **Queen**: the agent you talk to. She plans and sends work, but she writes no code.
- **Bee**: a worker agent in its own Herdr tab. A bee does one cell at a time.
- **Cell**: one small job that ends in exactly one commit.
- **Comb**: a bee's own copy of the project (a git worktree and a branch).
- **Keeper**: a background program. It gives cells to bees, checks the commits, and tells the queen what happened.

The [glossary](glossary.md) has more words.

## Who does what

- **You** give goals, answer questions, and approve the results.
- **The queen** splits a goal into cells, gives each cell to a bee, and reports to you.
- **The bees** do the cells. Each bee makes one commit for each cell.
- **The keeper** starts each cell, checks the result, and reminds or blocks a bee that does not finish.

```mermaid
flowchart LR
  you[You] -->|goal| queen[Queen]
  queen -->|hive cell add| keeper[Keeper]
  keeper -->|starts the cell| bee[Bee in its comb]
  bee -->|one commit| keeper
  keeper -->|done or blocked| queen
  queen -->|result or question| you
```

## Next

- Install hive and start a hive: [Get started](get-started.md).
- See your part of the daily work: [Day to day](day-to-day.md).
