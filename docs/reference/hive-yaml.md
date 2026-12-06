---
type: Config Reference
title: hive.yaml
description: Every field of the project config file.
tags: [config, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../schema/hive.schema.json
sources:
  - id: config
    resource: ../../config.go
---

The file sits at the project repo root. hive finds it by walking up from the current directory. Validation rules are in [config](/components/config.md). Editors can use the schema: `# yaml-language-server: $schema=https://raw.githubusercontent.com/71zone/herdr-hive/main/schema/hive.schema.json`.

# Top level

| Key | Required | Meaning |
|---|---|---|
| `version` | yes | Always `1`. |
| `project` | yes | Name. Used for the state directory, agent names and tab labels. |
| `repo` | yes | Absolute path (or `~/...`) of the project git repo. |
| `workspace` | no | Herdr workspace id. Default: `$HERDR_WORKSPACE_ID`. |
| `repos` | no | `[auto]` or relative child repo paths. See [meta-workspace](/concepts/meta-workspace.md). |
| `combs.root` | no | Where [combs](/concepts/comb.md) go. |
| `combs.base` | no | Git ref a new comb starts from. |
| `queen` | yes | A bee spec without `comb`, `dormant`, `reserve`. |
| `bees` | no | Map of name to bee spec. |
| `quota` | no | Map of harness to extra out-of-quota regexes ([swarm](/concepts/swarm.md)). |
| `context_gate` | no | Pause a bee after each finished cell until `compact`, `reset`, or `keep` (default `true`). |

# Bee spec

| Key | Meaning |
|---|---|
| `harness` | `omp` or `agy`. Required. |
| `model` | Passed as `--model`. |
| `args` | Extra arguments, appended last. |
| `permissions` | `yolo` (default) or `ask`. |
| `comb` | Give the bee its own worktree. |
| `dormant` | Do not start with `hive up`. |
| `reserve` | Bee that takes over on quota failure. |

# Example

```yaml
version: 1
project: my-app
repo: ~/Projects/my-app
repos: [auto]
queen:
  harness: omp
  model: anthropic/claude-sonnet-5-5
bees:
  implementer:
    harness: agy
    comb: true
    reserve: backup-implementer
  backup-implementer:
    harness: omp
    comb: true
    dormant: true
```
