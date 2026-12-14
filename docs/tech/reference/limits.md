---
type: Reference
title: Limits and safety boundaries
description: What hive checks, what it asks agents to do, and where its boundaries are.
tags: [safety, limits, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-14T00:00:00Z }
status: stable
sources:
  - id: config
    resource: ../../../cmd/hive/config.go
  - id: spawn
    resource: ../../../cmd/hive/spawn.go
  - id: engine
    resource: ../../../cmd/hive/engine.go
---

# Agent permissions and instructions

The cell brief tells agents to stay inside their comb, avoid secrets and never deploy. These are instructions, not enforced rules. By default, `permissions` is `yolo`: hive starts omp with `--approval-mode=yolo` and agy with `--dangerously-skip-permissions`. Only run hive on projects where you trust agents with those permissions. See [bee permissions](../concepts/bee.md#harness-flags) and [guards](hive-yaml.md#guards).

# Quota failover

When a bee runs out of quota, the keeper starts its reserve on the failed bee's branch and moves unfinished cells to it. The reserve therefore starts from the failed bee's last commit. Uncommitted work is not part of that branch and is lost to the reserve. After the quota resets, `hive revive BEE` clears the first bee's exhausted state so it can take new cells; it does not move swarmed cells back, and blocked cells remain blocked. See [reserve and swarm](../concepts/swarm.md) and [`hive revive`](commands.md#bees).

For shared-tree behavior, see [combs](../concepts/comb.md) and [shared trees](../concepts/cell.md#shared-tree). Project-name derivation and adoption in an existing queen pane are covered under [`hive adopt`](commands.md#setup) and [queen sessions](../concepts/queen.md).
