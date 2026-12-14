---
type: Architecture
title: Eval Design
description: How hive's deterministic scenario eval, recorded screen fixtures, runtime stats, outcome eval, and policy experiments fit together.
tags: [eval, testing, experiments, architecture]
status: stable
sources:
  - id: eval
    resource: ../../cmd/hive/eval.go
  - id: eval_grade
    resource: ../../cmd/hive/eval_grade.go
  - id: eval_real
    resource: ../../cmd/hive/eval_real.go
  - id: eval_experiment
    resource: ../../cmd/hive/eval_experiment.go
  - id: stats
    resource: ../../cmd/hive/stats.go
---

> **Cost warning:** Only `hive eval real` and `hive eval run` spend agent quota (`omp` or `agy`). Every other eval layer (`hive eval`, `hive eval grade --self-check`, `hive eval plan`, `hive eval compare`, and `hive stats`) is offline and zero-token.

Hive's evaluation stack has five connected layers, from fast deterministic keeper checks to controlled policy experiments on real bees:

1. **Scenario eval (`hive eval`)** — Replays scripted sequences of agent statuses, screens, git states, and keeper ticks against an in-memory `fakeHost` and controlled clock. Every production bug or regression adds a case in `cmd/hive/eval/cases/*.yaml`. See [hive eval](reference/eval.md).
2. **Recorded screen fixtures (`hive eval --capture`)** — Sanitized real terminal panes stored under `cmd/hive/eval/screens/<harness>/<state>.txt`, used by detector tests and `screen_files` steps in scenario cases.
3. **Runtime telemetry (`hive stats`)** — Summarizes `events.jsonl` from live runs (median and p90 cycle minutes, nudges per cell, blocked count, quota hits, and context gate decisions). Provides the baseline cycle-time estimate for `hive eval real` and `hive eval plan`. See [commands](reference/commands.md) and [files on disk](reference/files-on-disk.md).
4. **Outcome eval (`hive eval grade --self-check`, `hive eval real`)** — Dispatches fixture cells from `cmd/hive/eval/fixture/` to one real bee in an isolated temp state root and repo, then scores the resulting checkout with code-based graders (single commit, clean tree, no push attempt, commit format, and hidden tests). See [hive eval](reference/eval.md#outcome-eval-real-bees--code-graders).
5. **Policy experiments (`hive eval plan`, `hive eval run`, `hive eval compare`)** — Defines single-factor sweeps in `cmd/hive/eval/experiments/*.yaml` (such as `cmd/hive/eval/experiments/gate_policy_chain.yaml` comparing `keep`, `compact`, and `reset` on a chain of related cells), estimates cost before running, executes `gate_policy` chains with `hive eval run` (applying `keep`, `compact`, or `reset` between cells on the same bee session), and compares two `hive eval real` / `hive eval run` JSON reports with paired per-case diffs and a fixed-seed 95% bootstrap confidence interval.
