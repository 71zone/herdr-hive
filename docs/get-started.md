---
title: Get started
description: Install hive, make a queen, add a bee, and run your first cell.
---

# Get started

You need [Herdr](https://herdr.dev), git, and an agent program that hive supports: `omp` or `agy`. Hive runs on macOS and Linux.

## 1. Install hive

Run the installer. It puts `hive` in `~/.local/bin`. It also installs the hive skill for `omp`, which teaches an agent the hive commands:

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh -s -- --skill omp
```

## 2. Make a queen

The queen is the agent you talk to. She plans the work and gives it to the bees.

1. Open an agent session in Herdr, in the folder of your project.
2. Tell the agent: "make this session the queen".

The agent runs `hive adopt`. This command creates `hive.yaml` when it does not exist. It also starts the keeper, the background program that runs the cells.

## 3. Add a bee

A bee is a worker agent in its own Herdr tab. The queen asks you which bees you want, and adds them with `hive bee add`. A minimal `hive.yaml` with one queen and one bee looks like this:

```yaml
version: 1
project: my-app
repo: ~/Projects/my-app
queen:
  harness: omp

bees:
  dev:
    harness: omp
    comb: true
```

- `repo` must be an absolute path or start with `~/`.
- `comb: true` gives the bee its own copy of the project. The copy is a git worktree with its own branch.

Run `hive config check` after each change to `hive.yaml`. It prints `ok` when the file is correct.

## 4. Start the hive

Run `hive up`. It starts the queen, the keeper, and each bee that is not dormant. A dormant bee starts only when hive needs it.

## 5. Your first cell

A cell is one small job that ends in exactly one commit. Tell the queen your goal in plain words. The queen splits the goal into cells and adds them. She uses a command like this:

```sh
hive cell add "fix the date format" --to dev --text "Show dates as YYYY-MM-DD on the invoice page."
```

The keeper starts the cell on the bee `dev`. When the bee makes its commit, the keeper checks it and tells the queen.

## 6. See the progress

- `hive status` shows each bee, and the cells of the last 24 h.
- `hive cell list` shows only the cells.
- `hive cell show ID` shows all data of one cell.
- `hive read dev --plain` shows the recent text from the bee `dev`.

Next: [Day to day](day-to-day.md) and [Messages](messages.md).
