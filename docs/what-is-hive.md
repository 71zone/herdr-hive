---
title: What is hive
description: How the queen, the bees, the combs and the keeper work together.
---

# What is hive

Hive lets you run several coding agents on one project while you talk to only one of them. It is a small command-line program, `hive`, that drives agents in [Herdr](https://herdr.dev), a terminal app where each agent runs in its own tab.

## How it works

You start an ordinary agent session in your project and promote it to **queen**. From then on she is the orchestrator: she plans, delegates and reports, but she writes no code herself.

Each piece of work you hand over becomes a **cell**: a small, clear change with a title and a short description. The agents that do the cells are **bees**. Each bee is a separate agent session in its own Herdr tab, and the queen decides which bee takes which cell.

A bee that writes code works in its own **comb**: a git worktree of your project on its own branch. Two bees can edit the same file at the same time without ever seeing each other's half-done changes, and neither touches the checkout you work in.

The **keeper** is a background process that `hive` starts for you. It hands each cell to its bee, checks the result, and sends the queen a short note when a cell is done or stuck. It also guards the bees: it reminds a bee that stops halfway, blocks a cell that does not move, and notices when a bee's model runs out of quota. It even reminds the queen when she starts doing the work herself. That leaves the queen free to orchestrate, and leaves you free to think about what to build.

Every finished cell must be packed into **exactly one commit**. The keeper counts. Zero commits or three commits do not count as done, so the bee is sent back to fix it. That way each change stays whole, and you can read, test or revert it on its own.

```mermaid
flowchart TD
  you([You]) -->|chat in your language| queen[Queen]
  keeper[Keeper] -.->|reminders and reports| queen
  queen -->|cell| beeA[Bee A in comb A]
  queen -->|cell| beeB[Bee B in comb B]
  keeper -.->|watches| beeA
  keeper -.->|watches| beeB
  beeA -->|one commit| integration([Queen integrates into main])
  beeB -->|one commit| integration
```

## One goal, start to finish

Say your hive has two bees: `dev`, which writes code, and `writer`, which writes docs. Both have their own comb.

> **You:** Customers want to export their invoices as CSV. Add a download button on the invoice list, and document it.
>
> **Queen:** I'll split it in three cells:
> - #21 to `dev`: add a CSV export endpoint with a test.
> - #22 to `dev`, after #21: add the download button on the invoice list.
> - #23 to `writer`, after #22: add a "Export to CSV" section to the user guide.
>
> Starting now.

Behind the scenes the queen writes each cell with `hive cell add`. The keeper sends #21 to `dev` at once. #22 and #23 wait for the cells they depend on.

When `dev` finishes #21, the keeper checks that its comb holds exactly one new commit and nothing left uncommitted, then tells the queen:

```text
[hive] cell #21 done (dev): 4f1c2ab feat: add csv export endpoint
```

The queen passes the news to you in plain words and the next cell starts. If `dev` gets stuck on a question ("should the CSV use commas or semicolons?"), the keeper sees the bee waiting and tells the queen. She answers from what she knows about the project, or asks you.

At the end you have three commits on two branches, one per cell. The queen reviews the commits and integrates accepted work into main. You decide what to build and can check each result. Hive never pushes on a bee's behalf.

## What hive enforces, and what it only asks

Some rules are hard guards, enforced by the program:

- A cell is done only with exactly one new commit and a clean working tree. (The exception is a cell the queen marks as "no commit", such as an audit that only writes a report.)
- `git push` is blocked in every bee's tab.
- A bee that stalls gets two reminders; then its cell is blocked and the queen hears why.

Other rules are only instructions in the bee's brief: stay inside your comb, do not touch secrets, do not deploy. Agents run with their permission prompts turned off by default, so use hive on projects you trust agents with.

A bee without a comb works in your real checkout. Hive then runs one cell at a time in that checkout, and warns the queen about it. Give every bee that writes code a comb.

## Next

- Set up your own hive: [Get started](get-started.md).
- See what a normal day looks like: [Day to day](day-to-day.md).
- Look up a word: [Glossary](glossary.md).
