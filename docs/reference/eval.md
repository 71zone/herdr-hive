---
type: Reference
title: hive eval
description: Deterministic scenario eval for the keeper loop, case format, metrics, and incident rule.
tags: [eval, testing, reference]
status: stable
sources:
  - id: eval
    resource: ../../eval.go
  - id: eval_test
    resource: ../../eval_test.go
---

`hive eval` runs deterministic scenario cases against the real [keeper](/components/main.md) (`keeper.pass` and `Tick`) using an in-memory `fakeHost` and a controlled clock. It makes zero LLM calls and spawns zero real bees.

# Rule

**Every real incident must add one case** under `eval/cases/`. When a bug or regression happens in production, capture the failing sequence of agent statuses, screen text, and git facts as a YAML case before or alongside the fix so it never regresses.

# Running the eval

```sh
hive eval                     # run all embedded cases
hive eval --list              # list case names and tags
hive eval --tag quota         # run cases matching a tag
hive eval --case done         # run one case by name
hive eval --json              # emit machine-readable JSON summary
hive eval --capture BEE       # save sanitized screen to eval/screens/<harness>/<state>.txt
```

Exit code is `0` when all matched cases pass and `1` when any case fails.

The Go test suite also runs all embedded cases (`TestEvalSuite`) plus a sensitivity check (`TestEvalSensitivityAlwaysOneCleanCommit`) that forces git verification to report one clean commit and asserts that the commit-count and dirty-tree cases fail.

# Metrics

Both human output and `--json` report:

* **Pass rate**: passed / total cases.
* **Fault-to-detection ticks**: for cases with `fault_tick`, how many ticks elapsed from `fault_tick` until the keeper emitted `nudged`, `blocked`, or `swarm`.
* **Cascade radius**: number of *other* cells whose status changed to `blocked` or moved (`from != ""`) because of the fault.
* **False positives**: cases marked `must_not_trigger` (`quota`, `nudge`) that unexpectedly triggered `swarm`/`exhausted` or `nudged`.

# Writing a case

Cases live in `eval/cases/*.yaml` and are embedded into the binary with `go:embed`.

```yaml
name: my_case
description: Short summary of what is tested.
tags: [verify, regression]
fault_tick: 3                 # optional 1-based tick when a fault occurs
fault_cell: 1                 # optional primary faulted cell id (default 1)
must_not_trigger: [quota, nudge]

config:
  repos: [api, web]           # optional meta-workspace child repos
  context_gate: true          # optional override
  bees:
    dev: {harness: omp, permissions: yolo, comb: true, reserve: bk}
    bk:  {harness: agy, permissions: yolo, comb: true, dormant: true}

cells:                        # optional initial cells (defaults to 1 todo cell)
  - {id: 1, title: work, bee: dev}

script:
  - tick: 1
    status: {dev: idle}
  - tick: 2
    advance: 1s               # duration added to the fake clock before this tick
    status: {dev: working}
  - tick: 3
    status: {dev: idle}
    screens: {dev: "screen text"}
    screen_files: {dev: omp/idle.txt}   # optional: load embedded fixture from eval/screens/
    git:
      dev: {commits: 1, head: abc1234, dirty: false}

expect:
  cells:
    1: {status: done, commit: abc1234, nudges: 0}
  events: [dispatched, done]
  exhausted: {dev: false}
  context_gate: {dev: pending}
```

Optional per-tick script actions:
* `config_edit`: rewrites `hive.yaml` before the tick to test live config reload.
* `context_gate`: runs `compact`, `reset`, or `keep` on a bee before the tick.
* `restart_keeper: true`: rebuilds the `keeper` from saved `state.json` and `hive.yaml` before the tick.
* `add_cells`: appends new cells to state before the tick.

# Screen fixtures

Detector tests and `screen_files` steps load embedded fixtures from `eval/screens/<harness>/<state>.txt`:

* Use `hive eval --capture BEE [--state STATE] [-n LINES]` to capture a bee's screen, sanitize home paths (`/Users/...` and `/home/...` -> `/home/user`) and email addresses (`<email>`), and write `eval/screens/<harness>/<state>.txt`. It refuses to run on the queen's own pane.
* `agy/idle.txt` and `omp/idle.txt` are recorded from live idle panes.
* `agy/quota.txt` is a labeled hand-written fixture copied from a real `agy` quota screen (`config.go` / `quota_test.go`).
* `omp/quota.txt` is marked `[unverified: no real omp quota screen captured]` in `eval/screens/README.md` until a real `omp` quota screen is captured with `hive eval --capture`.
