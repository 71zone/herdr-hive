---
title: Day to day
description: Your part, the queen's part, the bees' part, and a cheat sheet of commands.
---

# Day to day

## What you do

- **Give goals.** Tell the queen what you want, in plain words. You do not need to write cells yourself.
- **Answer questions.** The queen asks you when she cannot decide. A bee can also ask a question. The queen answers it or sends it to you.
- **Approve.** Read the commits of done cells. You decide what to merge and what to push. Hive never pushes.

When the queen must ask you, she uses `hive decide`. You see a `decision waiting` notice. Answer with `hive answer ID CHOICE`.

Forage is the autopilot mode. With `hive forage on`, the queen decides the questions that she can undo. Questions that she cannot undo always wait for you. When you come back, `hive harvest` shows what happened while you were away.

## What the queen does

- She splits a goal into cells and adds them with `hive cell add`.
- She answers bee questions with `hive answer`.
- She reads the messages from the keeper and acts on them. See [Messages](messages.md).
- After a bee finishes a cell, she chooses what happens to the bee's context. The context is the conversation that the agent remembers.

The queen does not write code. When she works too long without a cell, the keeper warns her. See [Queen watch](queen-watch.md).

## What the bees do

- A bee does one cell at a time, in its comb (its own copy of the project).
- A bee makes exactly one commit for each cell. The keeper checks this.
- When a bee stops before it finishes, the keeper reminds it 2 times. Then the keeper blocks the cell.

## Cheat sheet

| Command | What it does |
|---|---|
| `hive status` | Shows each bee and the cells of the last 24 h. |
| `hive cell list` | Shows only the cells. Add `--all` for every cell. |
| `hive tell BEE TEXT` | Sends a message to a bee. |
| `hive answer BEE TEXT` | Answers the question of a bee with the status `asking`. |
| `hive keep BEE` | Keeps the context of an idle bee as it is. |
| `hive compact BEE` | Makes the context of an idle bee shorter. Use it when the next cell is related. |
| `hive reset BEE` | Starts a new session for an idle bee. Use it when the next cell is a new topic. |
| `hive doctor` | Finds problems and prints the command that fixes each one. |
| `hive report` | Prints a summary of the last 7 days. |
| `hive update` | Installs the newest release of hive. |

`hive help COMMAND` shows all flags of a command.

Next: [Messages](messages.md) and [When things go wrong](when-things-go-wrong.md).
