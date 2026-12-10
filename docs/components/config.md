---
type: Component
title: config.go
description: Loads and validates hive.yaml; holds the default quota patterns and child repo discovery.
tags: [config]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../config.go
sources:
  - id: config
    resource: ../../config.go
  - id: schema
    resource: ../../schema/hive.schema.json
---

# Role

`LoadConfig` decodes YAML with unknown fields rejected, applies defaults and validates. All errors are listed together. The field list is in [hive.yaml](/reference/hive-yaml.md). The JSON schema in `schema/hive.schema.json` must be kept in sync with the `Config` struct by hand.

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
- `quota` keys are harnesses and its values compile as regexes.

# Other functions

`FindConfig` walks up from a directory. `QuotaHit` matches the screen text ([swarm](/concepts/swarm.md)). `SubRepos` lists child repos, `ExtRepos` external repos, and `WorkRepos` both for a bee without a comb ([meta-workspace](/concepts/meta-workspace.md)).
