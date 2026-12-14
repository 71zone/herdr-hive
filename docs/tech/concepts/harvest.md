---
type: Concept
title: Harvest
description: The summary of what happened while the human was away.
tags: [autopilot, reporting]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: decide
    resource: ../../../cmd/hive/decide.go
---

# Output sections

`hive harvest` prints, in this order:

1. **NEEDS YOU**: pending decisions, always shown.
2. **DECIDED BY FORAGE, HIGH IMPACT: review these**: auto decisions flagged high impact, with the undo step.
3. **DECIDED BY FORAGE**: the other auto decisions.
4. **CELLS DONE**: `done` events since the cut-off.
5. **CELLS BLOCKED**: all blocked cells, always shown.
6. A count of open cells, or "Nothing happened."

# Cut-off

`--since last` (default) uses the time of the previous harvest. `all` shows everything. A duration such as `8h` looks back from now. `--peek` prints without moving the "last" marker. [^decide]

Events come from `events.jsonl` ([files on disk](../reference/files-on-disk.md)); decisions and cells come from [state](../components/state.md).

[^decide]: The `Harvest` function in `cmd/hive/decide.go`.
