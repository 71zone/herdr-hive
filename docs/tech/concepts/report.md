---
type: Concept
title: Report
description: A plain markdown summary of a window of hive work (default the last 7 days), to read or post, also as the body of a scheduled job.
tags: [reporting, schedule]
generated: { by: omp/claude-opus-5-5, at: 2026-12-14T00:00:00Z }
status: stable
sources:
  - id: report
    resource: ../../../cmd/hive/report.go
  - id: stats
    resource: ../../../cmd/hive/stats.go
  - id: decide
    resource: ../../../cmd/hive/decide.go
---

# Definition

`hive report [--since DUR|last-week|all] [--md|--json]` prints what the hive did in a window as plain markdown (`--md`, the default) or JSON (`--json`). Unlike [harvest](harvest.md) it moves no marker and changes no state, so it can run as often as needed. [^report]

# Window

| `--since` | Window |
|---|---|
| `last-week` (default) | The 7 days before now. |
| `Nd` | The N days before now, e.g. `14d`. |
| a Go duration | e.g. `36h`. |
| `all` | All history. |

# Sections

1. **Bees**: a table with one row per bee in hive.yaml (and any other bee in the events) and an `overall` row: cells done, blocked and cancelled in the window, median cell minutes, and commits. The counts and the median come from the same code as `hive stats`, so the two agree for the same window. Blocked counts `blocked` events (a cell blocked twice counts twice). [^stats]
2. **Commits**: the commit of each cell that became done in the window: cell, bee, short SHA (`REPO:SHA` for a child repo) and title.
3. **Releases**: git tags made in the window, in the project repo (`.`) and each repo of `repos:`. The section is left out when no repo's tags can be read.
4. **Open signals**: every file still in `.hive/signals/`, with its first line.
5. **Blocked cells**: every cell blocked now, whatever the window, with its note (the same cells harvest shows). [^decide]

An empty section says `None.`.

# Paths and names

The report names bees, cells and repos, nothing else. In titles, notes and signals the project repo's path becomes relative, a comb's path becomes `comb:BEE`, an external repo's path its name, and any other absolute or `~/` path is cut to `…/<base name>`. Times are UTC.

# As a scheduled job

Write the report to the shared dir and point the queen at it once a week:

```sh
hive every 168h --when "hive report > .hive/reports/weekly.md" --tell queen "weekly report: .hive/reports/weekly.md"
```

The check command prints nothing, so the message goes at every fire (see [schedule](schedule.md#check-command)). `--cell TITLE --to BEE` instead of `--tell` hands the report to a bee as a cell.

[^report]: buildReport, writeReportMarkdown, parseReportSince, cmdReport
[^stats]: computeStats
[^decide]: blockedCells
