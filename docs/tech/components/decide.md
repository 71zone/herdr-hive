---
type: Component
title: cmd/hive/decide.go
description: Decision logging, the forage rule, answers, and the harvest renderer.
tags: [decisions]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/decide.go
sources:
  - id: decide
    resource: ../../../cmd/hive/decide.go
---

# Functions

| Function | Purpose |
|---|---|
| `Decide` | Validate the request and append a decision. With forage on and `Reversible`, it is decided at once with the recommended option, `by: auto`. Otherwise `pending`. |
| `Answer` | Record the human's choice for a pending decision, `by: human`. Fails for an unknown or already decided id. |
| `RenderDecisions` | The text of `decisions.md`. |
| `Harvest` | The report text. |

The rules and the flow are in [forage](../concepts/forage.md) and [harvest](../concepts/harvest.md). `cmdDecide` and `cmdAnswer` in [main](main.md) rewrite `decisions.md` after every change.
