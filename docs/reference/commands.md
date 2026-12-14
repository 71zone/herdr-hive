---
type: CLI Reference
title: hive commands
description: Every hive subcommand with its flags.
tags: [cli, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: main
    resource: ../../main.go
---

Global flags: `-c, --config FILE` and `-p, --project NAME` (see [main](/components/main.md) for lookup order). Flags may come before, between or after arguments; everything after `--` is an argument, so a value may start with `-` (`hive config set bees.dev.args -- --tools,read`).

Help: `hive help COMMAND` or `hive COMMAND --help` (also `-h`) prints that command's usage lines and exits 0. An unknown or bad flag prints the error and the command's usage, and exits 2.

# Setup

| Command | Effect |
|---|---|
| `adopt [--name P] [--repo DIR]` | Make this session the [queen](/concepts/queen.md). Creates hive.yaml if missing. Creates the shared [hive dir](/concepts/hive-dir.md) `.hive/` at the repo root, appends `.hive/` to `.gitignore` when no line names it (once; commit it), and prints the path. Without `--name` the project name comes from the repo directory: lowercase, invalid characters to `-`, a `p-` prefix when it does not start with a letter, at most 32 characters (`2fa-workspace` becomes `p-2fa-workspace`); adopt prints the name it chose. An invalid `--name` fails with the rule (starts with a lowercase letter, at most 32 characters of `a-z`, `0-9`, `_`, `-`). |
| `bee add NAME --harness omp\|agy [--model M] [--permissions yolo\|ask] [--comb] [--dormant] [--reserve BEE] [--arg ARG]... [--thinking LEVEL] [--dry-run]` | Add or replace a [bee](/concepts/bee.md) in hive.yaml. `--arg` adds one harness argument (repeatable, in order; saved as `args:`), e.g. `--arg --tools --arg read,bash`. `--thinking LEVEL` adds omp's `--thinking LEVEL` (`off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, `auto`); it is refused for agy, which has no `--thinking` flag (pass its `--effort=LEVEL` with `--arg`). A bad level, `--thinking` twice, or any invalid field writes nothing. When it replaces a live bee with another model, it notes that the pane still runs the old model and names `hive reset BEE` to apply it. Writes through the [hive.yaml writer](#editing-hiveyaml). |
| `bee rm NAME [--comb] [--force] [--dry-run]` | Remove a bee from hive.yaml for good (`hive rm` only closes the pane, so `hive up` starts the bee again). Refused while the bee reads `working` or has a `running` cell. Refused, listing them, while other bees name it as `reserve`; `--force` removes it anyway and clears their `reserve`. Then closes its pane like `hive rm`: `--comb` removes its [comb](/concepts/comb.md) (`--force` also when dirty); without `--comb` the comb is kept for `hive comb gc`. Warns about its `todo` and `blocked` cells, which nothing will run: cancel them. |
| `bee list [--json]` | The queen and every bee: name, harness, model, comb, reserve, dormant, context, and state (the `hive status` state of a live bee, `down` otherwise). |
| `bee set NAME KEY=VALUE... [--dry-run]` | Change keys of one bee (or the queen): any [bee spec](/reference/hive-yaml.md#bee-spec) key (`model`, `reserve`, `dormant`, `context`, `permissions`, `comb`, `args`, `verify`, `shared_tree`, `harness`) and `thinking`. `KEY=` removes the key. `args` takes `[a, b]` or `a,b`. `thinking=LEVEL` replaces any `--thinking` in `args` with `--thinking LEVEL` (omp only; `thinking=` removes it). All pairs apply as one change. An unknown key names the closest one; a key without `=` shows the right form (`model X` gives `write it as model=X`). A new `model` on a live bee prints the same note as `bee add`. |
| `skill install [--to omp\|claude\|DIR]` / `skill print` | Install or print the agent skill. |
| `config check` / `config schema` / `config path` | Validate hive.yaml / print its JSON schema / print its path. |
| `config get KEY [--json]` | Print one dotted key (`guards.stall_min`, `bees.dev.model`, `guards.auto_answers.0.match`): a scalar as its value, a section or list as YAML. A key hive.yaml does not set prints its schema default (stderr says so); without a default it fails. `--json` prints `{"key","value","default"}`. |
| `config list [--json]` | Every key hive.yaml sets, one `key = value` per line (lists of values on one line); `--json` prints the file as JSON. |
| `config set KEY VALUE` / `config unset KEY` [`--dry-run`] | Set or remove one dotted key. The value is typed by the schema (`true`/`false`, numbers, enums; a list as `[a, b]` or `a,b`). Sections and `guards.auto_answers` are refused with the command to use instead. |
| `config add KEY VALUE` / `config remove KEY VALUE` [`--dry-run`] | Add one value to, or remove it from, a list (`repos`, `guards.deny`, `guards.allow`, `guards.secret_allow`, `quota.omp`, ...). A list hive.yaml does not set starts from its default (`guards.deny`: `hive.yaml`, `lefthook-local.*`, `.husky/**`), so adding keeps the defaults. Removing the last value removes the key, except where an empty list means something (`guards.deny: []` turns deny off). |
| `config answer add --match REGEX (--keys K,K \| --text TEXT) [--name ID] [--harness omp\|agy] [--max-per-cell N] [--dry-run]` | Append a `guards.auto_answers` rule. `--keys` is comma-separated. The ID is `--name`, else `answer-N`. |
| `config answer list [--json]` / `config answer rm ID [--dry-run]` | List the rules (ID, harness, max per cell, match, answer) / remove one by ID. |
| `guard status` | Show [push guard](/concepts/push-guard.md) framework, install state, and file per repo and comb. |
| `guard install` | Install the push guard for `lefthook` (`lefthook-local.yml`) in the main checkout and existing combs. |
| `guard uninstall` | Remove the `lefthook-local.yml` guard entry (or legacy `.husky/pre-push` hive block). |

# Editing hive.yaml

`bee add|rm|set` and `config set|unset|add|remove|answer` share one writer. It checks each key against `schema/hive.schema.json` (an unknown key fails with the closest valid one, also across sections: `stall_min` names `guards.stall_min`), applies the change to the YAML tree, validates the whole result as hive loads it (`hive config check` rules) in a temp file next to hive.yaml, prints the change as a unified diff, and renames the temp file over hive.yaml. Any error, or a hand edit of hive.yaml in the meantime, leaves hive.yaml byte-identical. `--dry-run` prints the diff and writes nothing. A change that changes nothing prints `no change`. The writer holds the project lock, so two commands never interleave and the keeper reads either the old or the new file.

The writer keeps comments, key order, the file's indent, and blank lines. New keys go to the end of their section. When other lines of the file differ from yaml.v3's layout (block lists not indented under their key, flow maps split over lines), the whole file is rewritten in that layout: comments and order stay, blank lines go, and the diff shows it.

# Bees

| Command | Effect |
|---|---|
| `up` | Start the queen (or reuse an adopted queen) and every non-dormant bee, and the [keeper](/concepts/keeper.md). Creates `.hive/` and its `.gitignore` line like `adopt`. Every bee tab gets `$HIVE_DIR`; a comb gets a `.hive` link to the shared directory. If `<project>-queen` is already running in a pane without state, tells you to run `hive adopt` in that pane. |
| `spawn BEE` | Start one bee, also a dormant one. |
| `revive BEE` | Clear an exhausted bee's quota flag (blocked cells stay blocked until `hive cell resume ID`). |
| `compact BEE` | Compact an idle bee's context (`/compact`) and clear its context gate (errors if a cell is already running). Waits up to 15 s while the bee still reads `working`, then fails with `must be idle or done` and the command to run again, and exits non-zero. It never prompts, so it runs the same without a TTY (backgrounded or redirected); a redirect hides the error text, so check the exit code. Keeps the session, so keeps its model: when hive.yaml configures another model, it warns with both models and `hive reset BEE` (`keep` warns the same). |
| `reset BEE` | Start a fresh session (`/new` on omp, `/clear` on agy, keeping its comb) and clear its context gate (errors if a cell is already running). When `model` in hive.yaml differs from the model the bee's pane was started with, it instead closes the bee's tab and starts the harness again with the configured args (`--model`) in a new tab, keeping the comb, branch and cells, and prints `restarted BEE on model M (was M0)`, for a bee with a comb or one that shares the project tree alike. When it does not restart the pane it prints `pane not restarted: ...` and why: the pane already runs the model hive.yaml sets, or hive has no launch record for the bee (started by an older hive, or adopted), so its model is unknown (then `hive rm BEE` and `hive spawn BEE` start it on the configured model). Waits up to 15 s while the bee still reads `working`, like `compact`. |
| `keep BEE` | Leave a bee's context as-is and clear its context gate (errors if a cell is already running). It sends nothing to the pane, so it never waits: when the gate is pending and the bee still reads `working` (as it often does right after its cell), it prints `keep BEE: bee reads working; the keeper clears its context gate once it is idle, before any cell starts`, exits 0, and the keeper clears the gate at the bee's first idle tick (a `gate_keep` event). It never prompts, so it works the same without a TTY (backgrounded or redirected); errors still exit non-zero. |
| `status [--all] [--status S,S] [--since DUR] [-n N]` | Bees and cells. The cell list shows every `todo`, `running` and `blocked` cell and the cells that became `done` or `cancelled` in the last 24 hours, then `N older cells hidden, --all to show` when it hid any. `--all` shows cells of any age, `--status` only the listed statuses, `--since DUR` changes the 24-hour window (a Go duration such as `2h` or `90m`; not with `--all`), `-n N` only the last N of the selected cells; a hidden count then reads `N cells hidden by --status/--since/-n`. A cell that finished before hive recorded finish times uses its newest known time. The last-commit column shows the newest commit among a bee's main, child and external repos, labelled `<name>: ` when it is not the main repo. The queen row reads the main repo (`repo`), not the queen's current directory. A `*` after the harness marks a bee whose pane runs another model than hive.yaml configures; a line under the table names both models. A line under the table also names each comb repo behind its main branch: `* BEE: <repo>: comb N commits behind main`. A running cell whose bee is `working` shows no stale nudge note (such as `No commit was made`); it shows `uncommitted: N files` when the bee's trees are dirty. `cell list` does the same. |
| `tell BEE TEXT...` | Send a prompt to a bee. |
| `tell --queens [--dry-run] TEXT...` | Send TEXT to the queen of every other hive in Herdr: each agent that `herdr agent list` shows with a name ending in `-queen`, except this hive's queen (`<project>-queen`, or the agent in the caller's pane) and the names in `queens.ignore`. Prints one line per queen: `NAME: prompted`, `NAME: not found` (it left Herdr after the list) or `NAME: error: ...`, and exits non-zero when any queen got an error. `--dry-run` prints `NAME: would prompt (pane P, STATE)` for each target and sends nothing. With no other queen it prints `no other queens in herdr`. |
| `queens [--json]` | List the queens `tell --queens` would prompt: name, pane, Herdr state and the base name of the working directory (never the full path). `--json` prints an array of `{"name","pane","state","cwd"}` (`[]` when there is none). |
| `answer BEE (TEXT \| --decision ID \| --keys KEY...)` | Answer a bee waiting on a prompt (`asking` in `hive status`), directly with text, with the chosen option of a `hive decide` decision, or with raw herdr key names (`--keys`) without Escape or typed text. |
| `ask list` | List pending and recent bee questions (`id`, `bee`, `cell`, `status`, `answered-by`, first line). |
| `ask show ID` | Print the full saved screen and metadata of a bee question. |
| `read BEE [-n N] [--plain \| --last-message]` | Print the bee's recent output (the last `N` screen lines, default 60). `--plain` prints only the conversation text: no private-use icon glyphs, no box-drawing separator lines or frame borders, no prompt frame or status bar at the bottom, no omp time/token lines, and blank runs collapsed. `--last-message` prints only the bee's last finished answer: the text above the newest omp time/token line that has any, without the user prompt that opens the turn; it searches at least 200 lines and fails when none is found. It is for omp bees only, because an agy screen marks no end of an answer. |
| `rm BEE [--comb] [--force]` | Close its tab and forget it; `--comb` removes the [comb](/concepts/comb.md) (`--force` also when dirty). Without `--comb` it prints `kept comb DIR (branch B)` and the next `hive spawn BEE` reuses it. The bee stays in hive.yaml, so `hive up` starts it again; `hive bee rm BEE` removes it for good. |
| `down` | Close every bee tab, forget the bees, stop the keeper. |
| `comb list` | One row per [comb](/concepts/comb.md): directory, bee, branch, size, commits not reachable from the main branch of each repo (`REPO:N`, `.` is the comb root, `?` when it cannot be read), and `live (BEE)` or `orphan`. |
| `comb gc [--force]` | Remove every orphan comb whose commits are all reachable from main, in every owning repo (worktrees and comb branch). A comb with commits at risk is kept and they are printed; one with uncommitted changes is kept unless `--force`. Then `git worktree prune` and removal of leftover comb branches that nothing has checked out and main fully contains, in every owning repo. It refuses to run when the project has no state, since then no comb can be told live. |
| `comb sync BEE` | Move every repo of the bee's [comb](/concepts/comb.md) onto that repo's main branch, each on its own, when it is clean and holds no commit main lacks by patch id: the comb branch by fast-forward, or `git reset --keep` when its commits are all cherry-picked to main; a detached HEAD by `git checkout --detach <main>` (stays detached). Prints one line per repo that moved or is blocked (`blocked <repo>: <why>`; for a detached HEAD with unmerged commits, the commits at risk and the commands to keep or drop them); exits non-zero only when a repo is blocked. Refuses while a cell of the bee runs. Records the new HEADs for the cancel lock. |

# Cells

| Command | Effect |
|---|---|
| `cell add TITLE --to BEE [--after ID]... [--spec FILE\|NAME] [--verify CMD] [--allow GLOBS] [--deny GLOBS] [--timeout MIN] [--no-commit [--report FILE]] [--context keep\|compact\|reset] [--parallel] [--require-fresh] [--json]` | Queue a [cell](/concepts/cell.md). Before the cell starts on an idle comb bee, the keeper moves its comb onto main when it can (as `hive comb sync`); `--require-fresh` blocks the cell when a repo of the comb is behind main and cannot move (uncommitted changes, commits main lacks), with the reason and the way on in its note, instead of starting it on the older base ([comb](/concepts/comb.md#behind-main)). The keeper runs one cell at a time per working tree: a cell whose bee shares a tree with a bee that has a running cell waits (`waiting: tree shared with #N`). `--parallel` starts it anyway; it prints a warning, and the commit-count and scope checks are off for it and for every cell running in that tree with it ([shared tree](/concepts/cell.md#shared-tree)). `--timeout` sets this cell's limit in minutes (`0` = `guards.cell_timeout_min`). `--verify` runs in the bee's comb root (or the repo root for comb-less bees); relative paths resolve against it. `--no-commit` makes a cell that leaves no commit (read-only audit, report): the bee is told not to commit, and the cell is `done` when the bee reports done, with no commit check, contract guard or `verify`. `--report FILE` (needs `--no-commit`) tells the bee where to write its report; without it the report goes to `.hive/reports/cell-<id>.md`. The path is recorded on the cell, printed by `cell add` and shown by `cell show`. `--spec NAME` that is not a file reads `.hive/specs/NAME` (or `NAME.md`). `--context` sets the context policy for after this cell (overrides the bee's `context` in hive.yaml; see [bee](/concepts/bee.md)). `--json` prints `{"id":N,"bee":"BEE"}` instead of the text line. A warning goes to stderr when an `--after` target is cancelled. |
| `cell cancel ID [--note TEXT] [--stop]` | Cancel a queued, running, or blocked cell (records `HEAD` on running cells for the comb-only cancel lock). Cancelling does not stop a bee: when the bee reads `working`, cancel prints a warning that it keeps running. `--stop` sends Escape to the bee's pane to interrupt it. Either way the state records that the cell was cancelled while the bee worked, so a commit the bee still makes is a `cancelled_commit` event (the queen is told; no context gate), not `rogue_commit`. The next dispatch to the bee clears that record. |
| `cell resume ID` | Unblock a blocked cell: back to `running` on its bee (or `todo` if it was never dispatched). Clears the block note, restarts the timeout clock, resets the stall, busy, hook and nudge state, and takes a new push snapshot, so the same cause does not block it again at once. Refuses when the cell is not blocked, or its bee is gone, dead, exhausted, or runs another cell. Writes a `resumed` event. Warns when the cell goes back to `todo` and an `--after` target is cancelled. |
| `cell done ID [--commit SHA\|REPO:SHA]` | Close a running or blocked cell as `done` by hand, recording the commit ids given (several: quote them, space-separated, e.g. `"c0ffee1 web:abc1234"`). Cells waiting on it with `--after` run on the next tick. Writes a `done` event. A `cancelled` cell never satisfies `--after`; close it with `cell done` instead of `cell cancel` when its dependents should run. |
| `cell show ID` | Print every field of one cell, the last verify run (`verify-run:` result and commit, and its last 20 output lines), including `--no-commit`, the report path (resolved against the bee's working directory) or the default `.hive/reports/cell-<id>.md`, the branch of a done cell and its `--context`. `parallel:` marks a `--parallel` cell and `shared:` lists the cells that ran in its tree at the same time; both mean the commit-count and scope checks are off for it. |
| `cell list [--all] [--status S,S] [--since DUR] [-n N]` | List cells, with the filter and hidden-cells line of `status`. A todo cell whose `--after` target is cancelled carries the note `waiting on cancelled #N`; one held because a cell of another bee runs in the same working tree carries `waiting: tree shared with #N` until `#N` is no longer running. When a done cell has a branch (the bee's comb branch when it finished), a `BRANCH` column follows `COMMIT`; without one there is no column. `hive status` prints the same list. `cell show ID` prints a `finished:` time once the cell is done or cancelled. It prints `imported:` with the commits of `--after` cells of other bees the keeper cherry-picked into the comb at dispatch ([cell](/concepts/cell.md#commits-of---after-cells-of-other-bees)). |
| `keeper [--every DUR]` | Run the loop in the foreground. `up` normally starts it. |
| `eval [--tag T] [--case NAME] [--list] [--json]` | Run the deterministic scenario [eval](eval.md) against the keeper. |
| `eval --capture BEE [--state S] [-n LINES]` | Save a sanitized screen fixture under `eval/screens/<harness>/<state>.txt` (refuses the queen's pane). |
| `eval grade --self-check [--case NAME] [--json]` | Zero-token check of `eval/fixture/` cases (`good.patch` passes, `bad.patch` fails). |
| `eval real --bee-harness omp\|agy [--model M] [--cases a,b] [--trials K] [--adaptive] [--yes] [--dry-run] [--out FILE]` | Run real bees on `eval/fixture/` cases and grade outcomes (**uses agent quota**; requires `--yes`). |
| `eval compare A.json B.json [--json]` | Paired per-case comparison of two `eval real` JSON reports with a fixed-seed 95% bootstrap CI. |
| `eval plan EXPERIMENT [--json]` | Print the run matrix and quota cost estimate for an `eval/experiments/*.yaml` file without running bees. |
| `eval run EXPERIMENT [--yes] [--dry-run] [--out-dir DIR] [--trials K] [--values a,b] [--cases a,b] [--max-runs N]` | Run a `gate_policy` experiment chain on real bees and write per-value JSON reports (**uses agent quota**; requires `--yes`, capped by `--max-runs`, default 40). |

# Schedules

See [schedule](/concepts/schedule.md). The keeper runs the jobs; they live in `state.json` and survive a keeper restart.

| Command | Effect |
|---|---|
| `every DUR [--when CMD] (--tell queen\|BEE TEXT \| --cell TITLE --to BEE [--spec FILE\|NAME])` | Repeat every DUR (minimum `1m`; `30s` is refused), the first time DUR from now. Prints `schedule #ID added: every DUR, ...; next <UTC time>`. |
| `at (WHEN \| --cron "m h dom mon dow") [--when CMD] (--tell ... \| --cell ...)` | WHEN: `+DUR` or an RFC 3339 time in the future; fires once. `--cron`: repeat at the matching minutes in local time (`*`, `N`, `N-M`, `*/S`, `N-M/S`, lists; no names). |
| `schedule list [--json]` | Every job: id, schedule, next time, target, state (`waiting`, `checking`, `held`, `paused`, messages sent in the last hour, last error), and the message or cell. |
| `schedule rm ID` | Remove a job. |
| `schedule pause ID` / `schedule resume ID` | Stop a job and drop its held message / start it again from its next time. |

`--when CMD` runs `sh -c CMD` at each fire in the current directory; the job sends only on exit 0 and, when CMD prints output, only when that output differs from the last one sent. `--tell` messages wait until the target is idle and merge while they wait; `guards.schedule_max_per_hour` (default 6) caps each job. A missed one-shot fires once when the keeper starts; a missed repeat skips to its next time.

# Shared dir

See [hive dir](/concepts/hive-dir.md). Both commands find `.hive/` from hive.yaml, else `$HIVE_DIR`, and name the writer by `$HIVE_BEE` (`queen` when unset).

| Command | Effect |
|---|---|
| `log add TEXT` | Append `- <UTC RFC 3339 time> <bee or queen>: TEXT` to `.hive/log.md` (line breaks become spaces) and print the line. |
| `signal send TEXT` | Write TEXT to `.hive/signals/<UTC yyyymmddThhmmssZ>-<bee>.md` (`-2`, `-3` ... when the name is taken) and print the path. The keeper tells the queen in one line: `[hive] signal: <file>: <first line> (<path>)`, and logs a `signal` event. |
| `migrate orca [--dry-run]` | Move `.orca/` into `.hive/` (mapping table in [hive dir](/concepts/hive-dir.md)): file by file, keeping mtimes, never replacing a file (a taken name gets a `.orca` suffix and is reported as `renamed`). Leaves other entries and `state.json` in `.orca/` and reports them, writes `.orca/MOVED.md` (which turns the `legacy_dir` guard on), appends `.hive/` to `.gitignore`, and lists the `AGENTS.md`, `CLAUDE.md` and skill files that still mention `.orca` (also in `.hive/out/orca-references.md`). The project root is `repo:` of hive.yaml, else the git root of the current directory. A second run moves nothing. `--dry-run` prints the plan and changes nothing. |

# Decisions

| Command | Effect |
|---|---|
| `decide "Q" --options a,b --recommend a --reason WHY (--reversible --undo HOW \| --irreversible) [--high-impact]` | Prints `decided: X` or `ask_human #N`. Invalid flags are all reported in one error, with the usage line. See [forage](/concepts/forage.md). |
| `answer ID CHOICE [--note TEXT]` | Record the human's choice. |
| `forage on\|off\|status` | Switch autopilot. |
| `harvest [--since last\|all\|DURATION] [--peek]` | See [harvest](/concepts/harvest.md). |
| `stats [--json] [--since DURATION] [--bee B]` | Per-bee and overall telemetry: cells done, median/p90 cycle minutes, nudges/cell, blocked, quota hits, and gate decisions. |
| `brief` | Print the queen briefing. |

# Maintenance

| Command | Effect |
|---|---|
| `update [--check] [--force]` | Replace the binary with the latest release. |
| `version` | Print the version. |
| `doctor [--fix] [--json]` | Check the whole hive in one pass and print one line per finding: `<severity> <check>: <message>; fix: <command>`, then a count line (or `doctor: no problems found`). Checks: hive.yaml loads (`config check`), the state reads, the keeper runs while the hive is up (a dead pid in `keeper.pid` is named), each bee pane is alive, each non-dormant bee in hive.yaml is running and each running bee is still in hive.yaml, the model a pane runs matches hive.yaml, a recorded comb exists, a comb is behind main (`comb sync`), an idle comb bee with no running cell has uncommitted files, orphan combs (`comb list`: fully merged, merged but dirty, or holding commits not on main), open cells for a bee not in hive.yaml and running cells for a bee not in the state, the push guard (`guard status`), the installed herdr-hive skill (omp and claude skill dirs) equals the one in the binary, and a newer release (the cached `update` notice; offline it says nothing). Severities: `error`, `warn`, `info`. `--fix` applies only safe, reversible fixes and prints `fixed <check>: <message>; did: <what>`: start the keeper (as `hive up` does), reinstall a stale skill, and `comb gc` without `--force` (removes only clean orphan combs whose commits are all on main). Every other finding stays a hint. `--json` prints `{"findings":[{severity,check,message,fix,safe,fixed}],"errors","warnings","info","fixed"}`. Exit 1 while an `error` finding is left that `--fix` did not fix. |

Exit codes: 0 success, 1 error, 2 usage error.
