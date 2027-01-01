---
title: Queen watch
description: Why hive warns or stops a queen that works too much herself, and how to change it.
---

# Queen watch

The queen must plan and give work to the bees. She must not do the work herself. The queen watch is a check by the keeper that helps her keep to this rule.

## How it works

The keeper counts the tool calls that the queen makes in a row without a cell. A tool call is one action of the agent, for example a file read or a shell command.

- **Warm**: at 6 calls in a row, the queen gets one reminder to give the work to a bee. It does not start a turn of its own.
- **Burnt**: at 21 calls in a row, the keeper interrupts the queen with the Escape key. Then it tells her to stop and give the rest of the work to a bee. If a command of hers still runs, the keeper does not press Escape: it tells her to let the command finish first. If she already ended her turn, the keeper sends only the message.

Each message also names the idle bees. The keeper sends each level one time for each series of calls, and not more than one time in 5 min.

## Why it exists

Work that the queen does herself uses her context and her quota. Her context then fills up, and her answers to you become slow and less exact. A bee does the same work in its own comb, with one commit that the keeper checks.

## What the queen does

She adds a cell with `hive cell add "TITLE" --text "WHAT TO DO" --to BEE` (or `--kind KIND`). Then she waits for the done message.

## What sets the count back to 0

- A hive command of the cell flow, for example `hive cell`, `hive tell`, `hive answer`, `hive keep`, `hive compact`, `hive reset`, `hive signal` or `hive schedule`.
- A message from you to the queen.

Messages from the keeper do not set the count back to 0. The calls `wait`, `todo`, `retain`, `recall` and `reflect` do not count.

## How to make it less strict

Change `guards.queen_watch` in `hive.yaml`:

```yaml
guards:
  queen_watch:
    warm_after: 10       # the reminder comes after 10 calls (0 turns it off)
    burnt_after: 40      # the warning comes after 40 calls (0 turns it off)
    burnt_action: notify # warn, but do not interrupt
```

- `mode: log` sends no message. The keeper only records each level as a hive event.
- `mode: off` turns the queen watch off.

Run `hive config check` after the change. `hive doctor` shows the current settings and count.

## FAQ

- **Is work lost when the keeper interrupts the queen?** No. Her session, her files and her cells stay as they are.
- **Does the watch look at bees?** No. It looks only at the queen.
- **Does it work for each queen?** No. It works only for a queen that runs `omp`.
- **Can the warning come again?** Yes, after a new series of calls and at least 5 min.
- **Does the keeper send what the queen wrote?** No. The messages contain only counts and bee names.

Next: [When things go wrong](when-things-go-wrong.md).
