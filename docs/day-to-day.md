---
title: Day to day
description: A normal working day with a hive, from the first message to the last integrated cell.
---

# Day to day

Once your hive runs, your day is simple: you work with the queen. She is your main working session. You tell her what you want, in your own language, and she turns it into cells for the bees. You focus on what to build. The queen reviews finished cells and integrates accepted work. You can check each result and decide what comes next.

## Giving work

Talk to the queen the way you would talk to a colleague who knows the project. Big or small, vague or precise, all of it works:

> **You:** Before the release: the signup form accepts empty names, the changelog is missing last week's fixes, and I'd like a second pair of eyes on the new payment code.
>
> **Queen:** Three cells:
> - #31 to `dev`: reject empty names in the signup form, with a test.
> - #32 to `writer`: add last week's fixes to the changelog.
> - #33 to `reviewer`: review the payment code and write a report. No commit, just the report.
>
> Each bee has its own comb, so all three start now. I'll tell you when they come back.

She writes each cell with enough detail for the bee, because bees do not see your chat with her. If your goal is unclear, she asks first.

## When a bee needs something

Bees do not come to you directly. When a bee stops to ask a question, the keeper notices it waiting and tells the queen. She answers it herself when the answer is in the project. When it needs your judgment, she asks you in the chat, with the options, what each one means, and what she recommends:

> **Queen:** `dev` asks how to treat a name made only of spaces. Options: (a) reject it like an empty name, (b) trim it and accept what is left. I recommend (a): it matches the email field. This is easy to change later.
>
> **You:** a
>
> **Queen:** Done, `dev` carries on.

A bee can also send the queen a note on its own, for example "the tests were already failing on main before my change". She reads it and decides what to do.

If you are away from your desk, hive shows a desktop notice when a cell is blocked or a decision waits for you.

## Following a bee

Every bee has its own Herdr tab. Switch to it any time to watch it read files, run tests and commit. If you would rather not switch tabs, ask the queen:

> **You:** What is `dev` doing right now?
>
> **Queen:** It is on #31. It has changed the form check and is running the signup tests.

You can also step in. Type into a bee's tab and it answers you like any agent session. The cell still has to end in exactly one commit, so keep your detour small. When something needs a longer discussion, ask the queen to talk it through with the bee: she can send it a message and relay its answer, so the decision ends up in her context too.

## When work comes back

The keeper checks each finished cell before anyone calls it done: one new commit, nothing left uncommitted, no push. Then the queen tells you:

> **Queen:** #31 is done: one commit on `dev`'s branch, `fix: reject empty names in signup`. #32 is done too. #33 is still running.

The queen reviews the commits and integrates each accepted change into main. You can check the results and decide what to build next. Pushing stays your call: the bees cannot push, and the queen does not push unless you tell her to.

When a cell gets stuck instead, the keeper reminds the bee twice and then blocks the cell. The queen tells you why and what she proposes: resume it, change it, or drop it.

## Leaving for a while

Before a long break, you can turn on forage, the autopilot: "Queen, turn on forage." While forage is on, she decides questions that are easy to undo, and notes how to undo each one. Questions that cannot be undone (deleting data, changing the stack, anything outside the project) always wait for you.

When you come back, say so:

> **You:** I'm back. What happened?
>
> **Queen:** One thing waits for you: `dev` wants to rename the `user_name` column, which I did not decide. While you were away I chose (b) for the date picker question, undo: revert commit 9e2d1f0. Cells #34 to #37 are done, #38 is blocked on a failing test on main.

## Starting the next day

The queen, the bees and the keeper keep running as long as Herdr and your computer do. After a restart, open an `omp` session in the project again and say "make this session the queen". She takes over the existing `hive.yaml` and brings the keeper and the bees back up, and each bee reuses its comb. A cell that was running when its bee went away can end up blocked; ask the queen to resume it.

If the queen herself spends too long doing work instead of handing it out, the keeper reminds her. [Queen watch](queen-watch.md) explains why.

## By hand

Everything above also works from a terminal, if you like to see it directly:

| Command | What it does |
|---|---|
| `hive status` | Every bee, and the cells of the last 24 hours. |
| `hive read BEE --plain` | The recent conversation of one bee. |
| `hive tell BEE "TEXT"` | Sends a bee a message. |
| `hive cell cancel ID` | Cancels the cell. For a running cell, hive sends Escape to the working bee unless you add `--keep-running`. |
| `hive stop BEE` | Sends Escape to a working bee without cancelling its cell. The cell stays running until the bee works again. |
| `hive cell pause ID` | Holds a running cell, so it is not marked done while the bee is idle. `hive cell resume ID` releases it. |
| `hive bee rename OLD NEW` | Gives an idle bee a new name. Its cells, history, session and comb stay. The comb folder and branch keep the old name. |
| `hive answer ID CHOICE` | Answers a decision that waits for you. |
| `hive forage on` / `off` | Turns the autopilot on or off. |
| `hive harvest` | What happened while you were away. |
| `hive doctor` | Lists problems, each with the command that fixes it. |
| `hive eval --capture BEE` | Saves a copy of the bee’s screen in `cmd/hive/eval/screens/` for testing. |

`hive help` lists every command.

Next: [Messages](messages.md) and [When things go wrong](when-things-go-wrong.md).
