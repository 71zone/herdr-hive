---
type: Concept
title: Cell
description: One unit of work for one bee that must end in exactly one commit per touched repo.
tags: [work, state-machine]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: engine
    resource: ../../engine.go
  - id: state
    resource: ../../state.go
---

# Definition

A cell has an id, a title, an optional spec, a target bee and optional `after` dependencies. It ends in **exactly one new commit** and a clean working tree, in every repo it touched. The bee is told not to push. [^engine]

# Status

```mermaid
stateDiagram-v2
  [*] --> todo: hive cell add
  todo --> running: keeper dispatches
  running --> running: nudge (max 2)
  running --> done: 1 commit, clean tree
  running --> blocked: 3rd failure, agent gone, git error, guard, timeout
  todo --> blocked: no usable reserve
  blocked --> running: hive cell resume (dispatched)
  blocked --> todo: hive cell resume (never dispatched)
  running --> todo: swarm to reserve
  todo --> todo: swarm to reserve
```

# Dispatch rules

A `todo` cell is dispatched when all of these hold:
- every `after` cell is `done`;
- its bee has no other `running` cell;
- the bee is in the state and not exhausted;
- Herdr reports the bee `idle` or `done`.

On dispatch the keeper records the bee's HEAD as `base` and each child repo's HEAD in `sub_bases` (empty string means no commit yet). It then sends the prompt:

> `[hive cell #N] title` + the spec + the rules (do only this cell; one commit; message `<type>: <lowercase imperative>`; do not push; reply `done`).

# Verification

After the bee stops working the keeper checks the main repo and each child repo in `subs`:

| Commits since base | Tree | Result for that repo |
|---|---|---|
| 0 | clean | untouched, ignored |
| 1 | clean | ok; commit recorded |
| 0 or 2+ | dirty | problem |
| 2+ | clean | problem (squash) |

At least one repo must be touched. A done cell stores the commit id, or `<repo>:<sha>` per touched child, for example `cms:c0ffee1`. Problem texts name the repo: `In cms: There are 2 commits ...`. [^engine]

# Timing rules

- A bee that is idle and never showed `working` is given 45 seconds after dispatch before the keeper treats it as finished.
- A bee blocked on a prompt (status not idle/done/working) is left alone; the human sees it in the tab.
- On a problem the keeper sends `[hive] <problem> Fix that now, then reply done.` and counts a nudge. After 2 nudges the next failure blocks the cell.
- Cell timeout: `guards.cell_timeout_min` (default 30), or `hive cell add --timeout MIN` for one cell. At 80% the queen gets one notice. Past the limit the keeper does not block a bee that reads `working`; it blocks the cell only when the stall guard has fired or the bee is idle without a good commit (no nudge then). A finished cell past the limit is still verified and marked `done`.
- `hive cell resume ID` undoes a block: the note clears, the timeout clock restarts, the stall, busy, hook and nudge state resets, and the push snapshot is taken again. It refuses a cell that is not blocked, or whose bee is gone, dead, exhausted, or runs another cell.

# Fields

See [state](/components/state.md) for the JSON shape. `from` records the bee a cell moved from in a [swarm](/concepts/swarm.md).

[^engine]: Tick, verifyCell, cellPrompt
