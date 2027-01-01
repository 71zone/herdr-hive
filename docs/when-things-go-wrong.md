---
title: When things go wrong
description: Common problems, what they mean, and what to do.
---

# When things go wrong

Run `hive doctor` first. It prints one line for each problem, with the command that fixes it. `hive doctor --fix` applies only the safe fixes.

## A bee is idle too long

- **Symptom**: `hive status` shows the bee as idle, but its cell is still running.
- **Meaning**: the bee stopped before it made its commit. The keeper reminds it 2 times, then blocks the cell. When the cell is older than 30 min, the keeper blocks it at once.
- **What to do**: read the bee with `hive read BEE --plain`. Then send it a message with `hive tell BEE "TEXT"`.

## A cell is blocked

- **Symptom**: a `blocked` message, or the status `blocked` in `hive cell list`.
- **Meaning**: the keeper stopped the cell. `hive cell show ID` shows the reason.
- **What to do**: fix the cause, then run `hive cell resume ID`. To close the cell, run `hive cell done ID` or `hive cell cancel ID`.

## A bee was restarted while it had a cell

After `hive rm BEE` and `hive spawn BEE`, a machine restart, or `hive reset BEE`, the new session does not know the cell. Hive sends the cell to it again when the bee is idle. If the cell is `blocked`, run `hive cell resume ID` first.

## A bee lost its model or guards after a restart

After a restart, Herdr resumes each agent without the flags and variables that hive set. Such a bee can run another model, and it can push. The keeper restarts it when it is idle and sends its running cell again. Run `hive up` to start the keeper. `hive status` shows the bees that are not restarted yet.

## A bee keeps working after cancellation

`hive cell cancel ID` sends Escape to a working bee only when the cell is running. `--keep-running` skips that step.

To retry, run `hive cell cancel ID --stop`. Hive will not interrupt a newer cell. Check `hive status` before you use `hive stop BEE`: it interrupts the bee's current work without cancelling a cell. The cell stays running, not done, until the bee works again, for example after `hive tell BEE "TEXT"`. Escape cannot undo earlier actions.

## You need a bee to pause

For example, before you restart the machine. Run `hive cell pause ID`, then ask the bee to stop. The cell stays running, not done. To continue, run `hive cell resume ID`, then tell the bee to go on.

## A command is refused in a bee's tab

- **Symptom**: `hive COMMAND: this command is for the queen (you are bee BEE); ...`.
- **Meaning**: the command ran in the tab of a bee. Only the queen can add cells, change `hive.yaml`, or start and stop bees. Nothing changed.
- **What to do**: tell the queen what you want, or run the command in a tab that hive did not open for a bee. To let bees run these commands, run `hive config set guards.bee_commands allow`. This check stops mistakes. It does not stop an agent that wants to go around it.
- **After an update**: a bee that was already open does not have this check. Run `hive rm BEE`, then `hive spawn BEE`, when the bee is idle.

## A comb is behind

- **Symptom**: a `comb_behind` message.
- **Meaning**: main has new commits, but hive cannot move the bee's comb onto main. The comb has changes that are not on main.
- **What to do**: merge or drop the bee's old work. Then run `hive comb sync BEE`.

## The queen was interrupted

- **Symptom**: the queen stops, and a `queen watch (burnt)` message shows.
- **Meaning**: she made 21 tool calls in a row without a cell. No work is lost.
- **What to do**: let her give the work to a bee. To make the check less strict, see [Queen watch](queen-watch.md).

## A bee runs the wrong model

- **Symptom**: `hive bee list`, `hive status` or `hive doctor` shows a line such as `BEE runs MODEL; hive.yaml: MODEL`.
- **Meaning**: the bee's session runs a model that is not the model in `hive.yaml`. After the keeper resets a bee, it applies the `hive.yaml` model itself.
- **What to do**: run `hive bee sync BEE`. It restarts an idle bee on the correct model. When the bee works, the line says so, and hive does not stop the bee. Run the command again when the bee is idle.

## You want to update hive

- **Symptom**: `hive status` or `hive up` prints a line that starts with `hive VERSION is available`.
- **Meaning**: a new version of hive exists. After `hive update`, the running keeper continues on the old version.
- **What to do**:
  1. Run `hive update`.
  2. Wait until no cell runs. Then run `hive down`. This stops the keeper and closes the bee tabs.
  3. Tell the queen to run `hive adopt` and `hive up`. This starts the keeper and the bees on the new version.
  4. Run `hive doctor`. It finds a skill that is older than the new version.

## The keeper is not running

- **Symptom**: cells stay `todo`, and no messages come. `hive status`, `hive cell add` and `hive cell list` warn that the keeper is not running, and `hive doctor` reports it. An `omp` queen with the hive extension can also get `[hive] the keeper stopped`.
- **Meaning**: the background program stopped.
- **What to do**: run `hive doctor --fix` or `hive up --keeper-only`. Both start only the keeper. `hive up` also starts every bee that is not dormant.

## The computer is slow because of heavy jobs

- **Symptom**: the computer is slow while bees build or run tests.
- **Meaning**: each bee runs its own builds and tests at the same time.
- **What to do**:
  - Tell the bees to run only the tests of the code they change. Put this rule in `.hive/specs/_common.md`. Hive adds this file before each cell.
  - Use fewer bees. `hive bee set BEE dormant=true` keeps a bee off at the next `hive up`.

Next: [Messages](messages.md).
