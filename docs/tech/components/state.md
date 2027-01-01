---
type: Data Model
title: state.json
description: "The per-project JSON state: bees, cells, decisions and the forage flag."
tags: [state, data-model]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/state.go
sources:
  - id: state
    resource: ../../../cmd/hive/state.go
---

# Storage

One file per project: `<state root>/<project>/state.json` ([files on disk](../reference/files-on-disk.md)). The root is `$HIVE_STATE_DIR`, else `$XDG_STATE_HOME/hive`, else `~/.local/state/hive`.

# Concurrency

`Mutate` takes an exclusive `flock` on `state.lock`, loads the file, runs the change, and writes it back through a temp file plus rename. `View` loads under the same lock without saving. The CLI and the [keeper](../concepts/keeper.md) therefore never write at the same time. A missing state is an error ("not up", run `hive up`) except for `up` and `adopt`, which create it. When the command runs in a Herdr pane that already runs the agent `<project>-queen`, the error says `run: hive adopt` instead and why: `hive up` would not start a second queen there, and `hive adopt` makes that session the queen without a restart.

# Top level

| Field | Type | Meaning |
|---|---|---|
| `project` | string | project name |
| `config_path` | string | absolute path of the hive.yaml in use |
| `bees` | map | name to [bee](../concepts/bee.md) record |
| `cells` | list | all [cells](../concepts/cell.md) |
| `next_cell_id` | int | next cell id |
| `forage` | bool | [forage](../concepts/forage.md) switch |
| `decisions` | list | all decisions |
| `next_decision_id` | int | next decision id |
| `harvest_seen` | time | cut-off for `harvest --since last` |
| `notice_live`, `notice_stale_since` | bool, time | whether the queen's notice extension reads the queue, and when its heartbeat was first found stale |
| `queen_digest` | list | queen notices held for the next digest (`guards.digest_s`): `kind, text` |
| `queen_digest_since` | time | when the oldest held notice came |
| `jobs` | list | [schedule](../concepts/schedule.md) jobs: `id, kind` (`every`, `at`, `cron`), `every_s, cron, when, dir, tell, text, cell` (`title, to, spec`), `next, paused, created, fired, runs, checking` (host key of a running `--when` command), `last_output` (dedupe), `sent` (deliveries of the last hour, for the cap), `pending, pending_n` (held message and fires merged into it), `capped_at, last_cell, error` |
| `next_job_id` | int | last schedule job id given out |
| `queen_watch` | object | [queen watch](../concepts/queen.md#queen-watch) cursor and streak: `path, ino, offset` of the queen's transcript, `primed, skip_partial`, `running` (ids of her tool calls without a result), `streak`, `warm_sent, burnt_sent` (this streak), `warm_at, burnt_at` (for the 5 minute gap), `checked_at` (last herdr lookup), `off` (why the watch is off; `""` on) |
| `renames` | list | bee renames, oldest first: `from, to, at` ([rename](../concepts/bee.md#rename)). A comb made before `at` under the name `from` belongs to `to` |

# Bee record

`bee, agent, harness, pane, tab, cwd, comb, branch, subs, ext, started, adopted, launch, exhausted, exhausted_note, context_gate, context_gate_note, context_policy, context_gate_cell, behind_noted, budget_noticed, budget_held, reset_check, commit_log`. `reset_check` (`prev`, `drift`) is set after a reset sent `/new`, until the keeper has read the new session's model ([running model](../concepts/bee.md#running-model)); `drift` marks a session on another model than hive.yaml's, whose bee is restarted once idle with no blocked cell and gets no cell before that (`blocked_told`: the queen heard that a blocked cell holds the restart). `context_policy` is the `keep`, `compact`, `reset` or `auto` the keeper runs itself on the pending gate (`context_gate_cell` is the finished cell `auto` decides from) (also set by `hive keep` on a bee that still reads `working`). `behind_noted` is the last `comb_behind` state the queen was told (repos, counts and why sync was blocked), so the same state is not sent again. `budget_noticed` and `budget_held`: the queen heard the bee reached 80% and 100% of its `budget`; each clears when usage drops below that mark (a new day, a raised budget). `launch` holds the `model` and `args` hive started the harness with; it is absent in state from older versions and for an adopted session, which means unknown.

# Cell record

`id, title, spec, bee, after, status, hold, report_before, session, base, sub_bases, commit, branch, context, gate, spec_dir, no_commit, report, parallel, require_fresh, shared_with, imported, pre_dirty, note, from, nudges, saw_working, slow_warned, budget_override, created, dispatched, timeout_min, finished` (`finished`: when the cell became `done` or `cancelled`; `hold`: a running cell left open, `paused`, `stopped` or `stopped_idle`; `report_before`: mtime of the report file of a `--no-commit` cell at dispatch; `session`: the bee's `started` of the session that got the cell text, so a [new session](../concepts/cell.md#a-new-session) gets it again; `slow_warned`: the queen heard the cell runs past `guards.slow_factor` times its bee's median; `budget_override`: `hive cell resume` on a cell held by its bee's budget, so it starts anyway; `gate`: how an `auto` context policy decided after the cell, `auto -> MODE because REASON`; `spec_dir`: the directory of the `--spec` file, below `.hive/specs/` when it is there, `""` for a spec directly in `.hive/specs/`; `parallel`: added with `--parallel`; `require_fresh`: added with `--require-fresh`, blocked instead of starting on a comb behind main that cannot sync; `shared_with`: cells that ran in the same working tree at the same time, which turns the cell's commit-count and scope checks off; `imported`: commits of `--after` cells of other bees cherry-picked into the comb at dispatch, as `#<dep> <repo>:<sha> as <new sha>`). Status is `todo`, `running`, `done`, `blocked` or `cancelled`; it changes only along the edges listed in [cell](../concepts/cell.md) (`cellTransitions` in `cmd/hive/state.go`).

# Decision record

`id, time, question, options, recommend, reason, undo, reversible, high_impact, status, chosen, by, note, decided`. Status is `pending` or `decided`; `by` is `auto` or `human`.
