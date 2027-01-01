---
type: Component
title: cmd/hive/adopt.go, cmd/hive/skill.go, cmd/hive/update.go
description: Setup commands (adopt, bee add, skill) and the checksum-verified self-update.
tags: [setup, release]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
sources:
  - id: adopt
    resource: ../../../cmd/hive/adopt.go
  - id: skill
    resource: ../../../cmd/hive/skill.go
  - id: update
    resource: ../../../cmd/hive/update.go
---

# adopt

`hive adopt` runs inside a Herdr pane (`$HERDR_PANE_ID`). It reads the session's harness and directory, finds the repo root with `git rev-parse --show-toplevel`, and writes a minimal `hive.yaml` if none exists. A `hive.yaml` above that root belongs to another folder (a meta-workspace, seen from its child repo): adopt uses it and says so, but writes the repo its own when `--name` names another project or `--repo` names a directory that is not its `repo:`. It then renames the agent, records the [queen](../concepts/queen.md) and starts the [keeper](../concepts/keeper.md). It refuses when the config says the queen runs another harness, or when another pane holds the agent name `<project>-queen`. A dead recorded queen pane does not block it. `--name` sets the project name; the default is the repo directory name, lowercased.

# bee add

`hive bee add NAME --harness ...` reads the raw config, sets or replaces one bee and writes the file back. Validation runs before the write.

# skill

`hive skill install [--to omp|claude|DIR]` writes `<dir>/herdr-hive/SKILL.md`. Targets: `omp` is `~/.omp/agent/skills`, `claude` is `~/.claude/skills`. `--to omp` also writes `hive-notices.ts` into `extensions/` beside that skills directory. `hive skill print` prints it. The skill text is embedded from `cmd/hive/skills/herdr-hive/SKILL.md`.

# update

1. Follow the public `releases/latest` redirect with a HEAD request. Read the tag from the final URL. No command reads a GitHub token for updates.
2. Compare versions. A `dev` build refuses unless `--force`. `--check` only reports.
3. Download `hive_<version>_<os>_<arch>.tar.gz` and `checksums.txt`. Refuse to install on a SHA-256 mismatch.
4. Write the binary next to the current one and rename it over (atomic).

Other commands print a one-line notice when a newer version exists. It asks GitHub at most once per 24 hours with a 2 second timeout, and a failure counts as a check. `HIVE_NO_UPDATE_CHECK` turns it off. [^update]

[^update]: The `updateNotice` function in `cmd/hive/update.go`.
