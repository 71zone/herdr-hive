---
type: Component
title: cmd/hive/config.go
description: Loads and validates hive.yaml; holds the default quota patterns and child repo discovery.
tags: [config]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/config.go
sources:
  - id: config
    resource: ../../../cmd/hive/config.go
  - id: schema
    resource: ../../../cmd/hive/schema/hive.schema.json
  - id: configedit
    resource: ../../../cmd/hive/configedit.go
  - id: configcmd
    resource: ../../../cmd/hive/configcmd.go
---

# Role

`LoadConfig` decodes YAML with unknown fields rejected, applies defaults and validates. All errors are listed together. The field list is in [hive.yaml](../reference/hive-yaml.md). The JSON schema in `cmd/hive/schema/hive.schema.json` must be kept in sync with the `Config` struct by hand.

# Defaults

| Field | Default |
|---|---|
| `combs.root` | `~/Projects/.combs` |
| `combs.base` | `HEAD` |
| `permissions` (queen and bees) | `yolo` |
| `~` in `repo` and `combs.root` | expanded to the home directory |

# Validation rules

- `version` is 1.
- `project` and bee names match `^[a-z][a-z0-9_-]{0,31}$`.
- `repo` is absolute (or starts with `~/`).
- `repos` entries are `auto`, relative paths without `..`, or absolute paths outside `repo` (external repos; `~/` is expanded).
- `harness` is `omp` or `agy`; `permissions` is `yolo` or `ask`.
- The queen cannot use `comb`, `dormant` or `reserve`. No bee is named `queen`.
- A `reserve` names another existing bee.
- Each `routes` kind is a valid name and routes to an existing bee (dormant allowed). `cells.preamble` is not blank.
- `quota` keys are harnesses and its values compile as regexes.
- `combs.setup` is a string or a list of strings; no command is empty.
- Each `queens.ignore` name ends in `-queen` and is listed once.
- `release.timeout_min` is at least 1.

# Other functions

`FindConfig` walks up from a directory. `QuotaHit` matches the screen text ([swarm](../concepts/swarm.md)). `SubRepos` lists child repos, `ExtRepos` external repos, and `WorkRepos` both for a bee without a comb ([meta-workspace](../concepts/meta-workspace.md)).

# Writer

`cmd/hive/configedit.go` is the only code that writes hive.yaml (`hive adopt` for a new file, `hive bee add|rm|rename|set` and `hive config set|unset|add|remove|answer` in `cmd/hive/configcmd.go` for edits). `stageConfig` writes the new bytes to a temp file next to hive.yaml and runs `LoadConfig` on it; only a valid file is renamed over hive.yaml, so a failure leaves it byte-identical. `prepareConfigEdit` edits the `yaml.Node` tree and re-encodes it with the file's indent; `keepLayout` then maps the change back onto the original lines so comments, order and blank lines stay, and falls back to the re-encoded file when the original layout differs or the merge would mean anything else. `lookupKey` walks the embedded schema for dotted keys and suggests the closest key; `parseValue` types a command-line value by the schema.
