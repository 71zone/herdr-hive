---
type: Concept
title: Hive dir
description: The shared .hive/ directory at the project root where the queen and every bee keep the log, cell specs, reports, signals and other files.
tags: [files, communication, migration]
generated: { by: omp/claude-opus-5-5, at: 2026-12-12T00:00:00Z }
status: stable
sources:
  - id: hivedir
    resource: ../../../cmd/hive/hivedir.go
  - id: migrate
    resource: ../../../cmd/hive/migrate.go
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
---

# Definition

`.hive/` is one directory at the project root (`repo:` in hive.yaml; the workspace root of a [meta-workspace](meta-workspace.md)). The [queen](queen.md) and every [bee](bee.md) read and write the same files there. There is no copy per [comb](comb.md). [^hivedir]

| Path | Content |
|---|---|
| `.hive/log.md` | Append-only log. `hive log add "text"` appends `- <UTC RFC 3339 time> <bee or queen>: text`. The first `log add` creates it. |
| `.hive/specs/` | Cell specs. `hive cell add --spec NAME` reads `.hive/specs/NAME` (or `NAME.md`) when `NAME` is not a file. |
| `.hive/reports/` | Reports of `--no-commit` cells. Without `--report FILE` a no-commit cell writes to `.hive/reports/cell-<id>.md`; `hive cell show ID` prints the path. |
| `.hive/signals/` | Notes from a bee to the queen. `hive signal send "text"` writes `.hive/signals/<UTC yyyymmddThhmmssZ>-<bee>.md`. |
| `.hive/out/` | Other files and artifacts. |
| `.hive/commits/<bee>` | Commits a bee without a comb made, appended by the git hooks of its tab ([a checkout the bee shares](cell.md#a-checkout-the-bee-shares)). |

# Who creates it

- `hive adopt` and `hive up` create `.hive/` and its subdirectories, and append `.hive/` to the project's `.gitignore` when no line names it (`.hive`, `.hive/`, `/.hive` or `/.hive/`). A second run adds nothing. Commit the `.gitignore` change.
- Every bee start creates the directories too and adds `/.hive` to the repo's `.git/info/exclude`. All worktrees of a repo share that file, so the comb link below is ignored even before the `.gitignore` line is committed.
- A comb gets `<comb>/.hive`, a symlink to the `.hive/` of the main tree. A `.hive` that already exists in the comb is kept.

# Paths in a bee tab

Every tab that hive starts has `$HIVE_DIR`, the absolute path of `.hive/` in the main tree. Bees in combs and bees in the shared checkout get the same value. The cell prompt names it too: specs in `specs/`, reports in `reports/`, other files in `out/`, `hive log add` and `hive signal send`. An adopted queen has no `$HIVE_DIR`: it uses `<repo>/.hive`, which `hive adopt` prints. `hive log add` and `hive signal send` find the directory from hive.yaml and fall back to `$HIVE_DIR`. [^spawn]

# What the keeper ignores

- `.hive` never counts as a change of the cell. The `.gitignore` line and the exclude keep it out of `git status` and `git add -A`, and the dirty-tree check skips a `.hive` entry. The scope guard, the secret scan and commit counting see only the bee's commits, so files in `.hive/` never trip them.
- Removing a comb removes the link, not the shared directory.

# Signals

The [keeper](keeper.md) reads `.hive/signals/` on each pass. Each new file gives one `signal` event and one line to the queen, on the same path as done and blocked notices: `[hive] signal: <file>: <first line> (<path>)`. The first pass of a project only records the files that are there, and a file dated before that pass (for example one that `hive migrate orca` moved in) is recorded with no notice.

# Migration from .orca/

Some projects used an older in-repo convention, `.orca/`, for the same files. `hive migrate orca [--dry-run]` moves it into `.hive/`. [^migrate]

| `.orca/` | `.hive/` |
|---|---|
| `log.md` | `log.md` |
| `specs/` | `specs/` |
| `signals/` | `signals/` |
| `research/` | `out/research/` |
| `archive/` | `out/archive/` |
| `out/` | `out/` |
| `logs/` | `logs/` |
| `state.json` | not migrated (hive keeps its own state) |

- It moves file by file with a rename, so each file keeps its modification time.
- It never replaces a file. When the target name is taken, the file gets a `.orca` suffix before its extension (`a.md` becomes `a.orca.md`, then `a.orca-2.md`), and the output says `renamed`. `research/` and `archive/` are moved before `out/`, so they keep their plain names.
- Other entries of `.orca/` stay where they are, and the output lists them.
- It writes `.orca/MOVED.md` with the table above and appends `.hive/` to `.gitignore`.
- It lists every `AGENTS.md`, `CLAUDE.md` and skill file (a `.md` file below a `skills/` directory, child repos included) that still mentions `.orca`, and writes the list to `.hive/out/orca-references.md`. The queen of the project edits those files.
- A second run moves nothing and prints `nothing left to move`. `--dry-run` prints the same plan and changes nothing.

# legacy_dir guard

Once `.orca/MOVED.md` exists, the keeper rejects bee writes into `.orca/`: a file there (at the project root or in the bee's working directory) that changed after the cell was dispatched gives a `legacy_dir` reminder that names `$HIVE_DIR` and the right subdirectory. It counts as a nudge, like a contract guard. `.orca/MOVED.md` does not count. `guards.legacy_dir: false` turns it off, and `true` turns it on before a migration ([hive.yaml](../reference/hive-yaml.md)).

[^hivedir]: ensureHiveDir, linkHiveDir, hiveLogAdd, signalSend, checkSignals and legacyDirProblem
[^migrate]: migrateOrca, planOrca and orcaReferences
[^spawn]: hiveEnv and startBee
