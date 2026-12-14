---
title: Cost and quota
description: How to use less agent quota with the features of hive.
---

# Cost and quota

Each agent uses quota from its provider. Quota is the amount of model use that your plan allows. These features of hive help you use less of it.

## Use cheaper models for bees

Most cells are small and clear. A cheaper model can do them. Set the model of a bee in `hive.yaml`, or with a command:

```sh
hive bee set dev model=MODEL
```

Keep a strong model for the queen, because she plans the work.

## Send each kind of cell to the correct bee

`routes` in `hive.yaml` connects a kind of cell to a bee:

```yaml
routes:
  docs: writer
  code: dev
```

The queen then adds a cell with `--kind`, for example `hive cell add "TITLE" --text "WHAT TO DO" --kind docs`. Each bee name in `routes` must be a bee in `bees`. Give the easy kinds to a bee with a cheap model.

## Set a daily budget for a bee

A budget limits the cells or the minutes of a bee each day:

```sh
hive bee set dev budget.cells_per_day=20
hive bee set dev budget.minutes_per_day=240
```

At 80% the queen gets one message. At 100% new cells of the bee wait until midnight (local time). `hive cell resume ID` starts a waiting cell at once.

## Use schedules, not polling

Polling is a check that an agent does again and again. Each check uses quota. A schedule makes the keeper do the check, and a silent check uses no quota:

```sh
hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"
```

The keeper sends the message only when the command succeeds and its output changes. `hive schedule list` shows each schedule.

## Let hive choose the context

After each cell, the queen must choose `keep`, `compact` or `reset` for the bee. With `--context auto`, the keeper chooses from the next cell of the bee:

```sh
hive cell add "TITLE" --text "WHAT TO DO" --to dev --context auto
```

A short context costs less in each later step of the bee. To use `auto` for each cell, run `hive config set guards.context_default auto`.

## Look at the numbers

`hive report` shows the cells of the last 7 days for each bee: done, blocked, cancelled, and the median time of a cell. Use it to find a bee that is slow or blocks often. `hive report --since 14d` shows 14 days.

Next: [Glossary](glossary.md).
