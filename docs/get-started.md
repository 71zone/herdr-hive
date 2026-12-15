---
title: Get started
description: What you need, how to install hive, and your first hour with a queen.
---

# Get started

This page takes you from nothing to a running hive with a queen and two bees, and walks you through your first goal. Plan on about fifteen minutes. Most of it is answering the queen's questions.

## What you need

- **macOS or Linux**, on arm64 or amd64.
- **[Herdr](https://herdr.dev).** Herdr is the terminal app that hosts every agent in its own tab. Hive cannot start, read or prompt agents without it, so the queen must run inside Herdr too.
- **git**, and a project that is a git repository with at least one commit. Bees work in git worktrees, and a worktree needs a commit to start from.
- **An agent harness, ideally `omp`.** A harness is the agent program each session runs. Hive supports `omp` and `agy` (the Antigravity CLI), and it works best with `omp`. With an `agy` queen or `agy` bees you lose a few things:
  - The queen watch, which reminds a queen who starts doing the work herself, runs only for an `omp` queen.
  - Hive can see which model a bee really runs only from an `omp` session. For an `agy` bee it trusts the model the bee was started with, so it cannot catch a bee that switched models.
  - Reading just a bee's last answer (`hive read BEE --last-message`) and setting a thinking level with `--thinking` are `omp` only.
- **Quota with your model provider.** Every bee is a full agent session and uses your plan's quota. [Cost and quota](cost-and-quota.md) shows how to keep that down.

A common mix is an `omp` queen and `omp` bees, with one dormant `agy` bee as a backup for when your main provider runs out of quota.

## Install hive

You need `curl`, `tar` and either `sha256sum` or `shasum`. You do not need a GitHub account or the `gh` command. Run this once in any terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
```

It puts `hive` in `~/.local/bin` (it tells you if that folder is not on your `PATH`) and installs the hive skill for `omp`. The skill is what teaches an agent session how to be a queen. You do not need to learn the `hive` commands: the queen runs them. You will see them scroll by in her tab, and that is all.

The installer checks the download before it replaces `hive`. If the release is still building, try again in a few minutes.

## Promote a session to queen

1. Open Herdr and start an `omp` session in your project's folder. Use a strong model for this session: the queen plans all the work, and she keeps the model you start her with.
2. Type: **make this session the queen**.

She checks that she runs inside Herdr and can find `hive`, then sets the project up. That creates a `hive.yaml` file that describes your hive, and a `.hive/` folder that she and the bees share for specs, reports and notes. She adds `.hive/` to your `.gitignore`, so you will see that small change in git.

## Tell her which bees you want

Next she asks you a few questions, usually in one or two forms with her suggestions already filled in. A typical round:

> **Queen:** Which bees should this project have?
>
> **You:** One bee to write code and one for docs. Both on omp. And a backup on agy for the coder, in case my omp quota runs out.
>
> **Queen:** Here is the plan:
> - `dev`: omp, own comb, backup `dev-backup`.
> - `writer`: omp, own comb.
> - `dev-backup`: agy, own comb, dormant (it only starts when `dev` runs out of quota).
>
> Forage (autopilot for small, reversible decisions while you are away): on or off?
>
> **You:** Off for now.

She writes the bees into `hive.yaml`, checks the file, and starts the hive. A new Herdr tab opens for each bee that is not dormant, and she shows you a status table with every bee and its branch.

The questions are worth a moment of thought:

- **Comb or no comb.** Give a comb to every bee that writes code. A bee without a comb works in your own checkout, and only one cell at a time can run there.
- **A backup on another harness.** When a bee's provider says the quota is used up, the keeper moves its open cells to the backup (the reserve), which carries on from the last commit. If both bees use the same provider, one quota stop stops both.
- **Dormant.** A dormant bee costs nothing until it is needed.

## Your first goal

Now just say what you want, in your own words and your own language:

> **You:** The invoice page shows dates like 12/14/26. Show them as 2026-12-14, and add a test so it stays that way.
>
> **Queen:** That's one cell for `dev`: change the date format on the invoice page and add a test. Queued as #1.

Switch to the `dev` tab if you are curious. You will see the bee read the cell, open files, run the tests, and make a commit. You do not have to watch. When it is done, the keeper tells the queen, and she tells you:

> **Queen:** #1 is done. `dev` made one commit, `fix: show invoice dates as YYYY-MM-DD`, on branch `hive/dev-20261214-101500`. The tests pass. Do you want to look at it, or shall I queue the next thing?

The queen reviews the commit and integrates it into main. You can inspect the result and decide what to build next. Nothing is pushed. That part stays with you.

## If something does not start

Ask the queen: "something looks wrong, can you check?" She runs `hive doctor`, which lists each problem with the command that fixes it, and applies the safe fixes. [When things go wrong](when-things-go-wrong.md) covers the common cases.

## By hand

You can run every step yourself in a terminal, if you prefer. Inside a Herdr agent session, `hive adopt` registers that session as the queen. `hive bee add NAME --harness omp --comb` adds a bee, `hive config check` validates `hive.yaml`, and `hive up` starts the keeper and the bees. `hive help` lists every command.

Next: [Day to day](day-to-day.md).
