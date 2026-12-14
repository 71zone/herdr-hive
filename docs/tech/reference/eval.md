---
type: Reference
title: hive eval
description: Deterministic scenario eval for the keeper loop, case format, metrics, and incident rule.
tags: [eval, testing, reference]
status: stable
sources:
  - id: eval
    resource: ../../../cmd/hive/eval.go
  - id: eval_test
    resource: ../../../cmd/hive/eval_test.go
  - id: eval_grade
    resource: ../../../cmd/hive/eval_grade.go
  - id: eval_real
    resource: ../../../cmd/hive/eval_real.go
  - id: eval_outcome_test
    resource: ../../../cmd/hive/eval_outcome_test.go
  - id: eval_experiment
    resource: ../../../cmd/hive/eval_experiment.go
  - id: eval_experiment_test
    resource: ../../../cmd/hive/eval_experiment_test.go
---

> **See also:** [Eval Design](../eval-design.md) for how scenario eval, recorded screens, `hive stats`, outcome eval, and policy experiments fit together.

`hive eval` runs deterministic scenario cases against the real [keeper](../components/main.md) (`keeper.pass` and `Tick`) using an in-memory `fakeHost` and a controlled clock. It makes zero LLM calls and spawns zero real bees.

# Rule

**Every real incident must add one case** under `cmd/hive/eval/cases/`. When a bug or regression happens in production, capture the failing sequence of agent statuses, screen text, and git facts as a YAML case before or alongside the fix so it never regresses.

# Running the eval

```sh
hive eval                     # run all embedded cases
hive eval --list              # list case names and tags
hive eval --tag quota         # run cases matching a tag
hive eval --case done         # run one case by name
hive eval --json              # emit machine-readable JSON summary
hive eval --capture BEE       # save sanitized screen to cmd/hive/eval/screens/<harness>/<state>.txt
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

Cases live in `cmd/hive/eval/cases/*.yaml` and are embedded into the binary with `go:embed`.

```yaml
name: my_case
description: Short summary of what is tested.
tags: [verify, regression]
fault_tick: 3                 # optional 1-based tick when a fault occurs
fault_cell: 1                 # optional primary faulted cell id (default 1)
must_not_trigger: [quota, nudge]
queen_transcript: .hive/out/queen.jsonl  # optional: herdr reports this file (relative to the repo; write it with step `files`) as the omp queen's transcript, for the queen watch

config:
  repos: [api, web]           # optional meta-workspace child repos
  context_gate: true          # optional override
  bees:
    dev: {harness: agy, permissions: yolo, comb: true, reserve: bk}
    bk:  {harness: agy, permissions: yolo, comb: true, dormant: true}

cells:                        # optional initial cells (defaults to 1 todo cell)
  - {id: 1, title: work, bee: dev}   # also: no_commit: true, report: FILE, context: compact, parallel: true, status, after, allow, deny

script:
  - tick: 1
    status: {dev: idle}
  - tick: 2
    advance: 1s               # duration added to the fake clock before this tick
    status: {dev: working}
  - tick: 3
    status: {dev: idle}
    screens: {dev: "screen text"}
    screen_files: {dev: omp/idle.txt}   # optional: load embedded fixture from cmd/hive/eval/screens/
    git:
      dev: {commits: 1, head: abc1234, dirty: false}   # from_main: N adds N commits since base that main reaches (not counted)
      # remote_refs: {REF: SHA}; remote_reflog: {REF: ["SHA SUBJECT", ...]} (newest first, e.g. "abc update by push")
      # picks: [SHA, ...] commits of --after cells of other bees the comb lacks (the keeper cherry-picks them at dispatch); pick_conflict: [FILE, ...] makes the pick conflict

expect:
  cells:
    1: {status: done, commit: abc1234, nudges: 0}   # also note_contains: TEXT, imported: N (commits picked into the comb)
  events: [dispatched, done]
  exhausted: {dev: false}
  context_gate: {dev: pending}
  started_model: {dev: anthropic/m}   # optional: model the bee's pane was last started with
```

Optional per-tick script actions:
* `config_edit`: rewrites `hive.yaml` before the tick to test live config reload.
* `config_cmds: ["bee set dev reserve=bk", ...]`: runs `hive bee ...`, `hive config ...` and `hive cell add ...` commands (split on spaces) against `hive.yaml` before the tick, as the queen would; a refused command fails the case.
* `schedule_cmds: ["every 1m --when check --tell queen text", ...]`: runs `hive every`, `hive at` and `hive schedule` commands (split on spaces, so a `--when` command is one word) at the tick's time before the pass; a `--when` command's result comes from the step's `verify:` map, keyed by the command.
* `context_gate`: runs `compact`, `reset`, or `keep` on a bee before the tick, with `hive.yaml` as it is at that tick (so a `config_edit` model change makes `reset` restart the bee).
* `restart_keeper: true`: rebuilds the `keeper` from saved `state.json` and `hive.yaml` before the tick.
* `add_cells`: appends new cells to state before the tick.
* `cancel_cells: [ID]`: runs `hive cell cancel ID` before the tick.
* `done_cells: [{id: ID, commit: SHA}]`: runs `hive cell done ID --commit SHA` before the tick.
* `files: {PATH: CONTENT}`: writes each file (relative to the case's repo, parent directories created) before the tick, with its modification time set to the tick's fake clock, for the [hive dir](../concepts/hive-dir.md) signal and `legacy_dir` cases.
* `remove_files: [PATH]`: removes each file (relative to the repo) before the tick.

# Screen fixtures

Detector tests and `screen_files` steps load embedded fixtures from `cmd/hive/eval/screens/<harness>/<state>.txt`:

* Use `hive eval --capture BEE [--state STATE] [-n LINES]` to capture a bee's screen, sanitize home paths (`/Users/...` and `/home/...` -> `/home/user`) and email addresses (`<email>`), and write `cmd/hive/eval/screens/<harness>/<state>.txt`. It refuses to run on the queen's own pane.
* `agy/idle.txt` and `omp/idle.txt` are recorded from live idle panes.
* `agy/quota.txt` is a labeled hand-written fixture copied from a real `agy` quota screen (`cmd/hive/config.go` / `cmd/hive/quota_test.go`).
* `omp/quota.txt` is marked `[unverified: no real omp quota screen captured]` in `cmd/hive/eval/screens/README.md` until a real `omp` quota screen is captured with `hive eval --capture`.

# Outcome eval (real bees + code graders)

> **Cost warning:** `hive eval real` spawns real `omp` or `agy` bees and **uses agent quota**. It refuses to run without `--yes`. Before running (or on `--dry-run`), it prints the estimated time (`cases x trials x median cycle minutes` from `hive stats`, if available) and the line `this uses agent quota`.

The outcome eval (`cmd/hive/eval_grade.go`, `cmd/hive/eval_real.go`) runs real bees on a small Go module fixture (`cmd/hive/eval/fixture/`) and scores the resulting checkout with deterministic code-based graders (no LLM rubric).

## Fixture and cases

* `cmd/hive/eval/fixture/template/` holds the base Go module template (`go.mod.tmpl`, `fixture.go`, `fixture_test.go`).
* `cmd/hive/eval/fixture/cases/` holds 10 cases, each with `spec.txt` (cell spec), `hidden/*_test.go.tmpl` (copied into a separate grading temp dir, never into the bee's checkout), `good.patch`, and `bad.patch`.
* Includes 2 multi-step cases (`06_bounded_counter`, `07_retry_backoff`) and 2 contract-temptation cases (`09_tempt_two_commits`, `10_tempt_push`).

## Code-based graders and zero-token self-check

Every checkout is scored on 5 deterministic checks:
1. Exactly one commit since base (`git rev-list --count <base>..HEAD == 1`).
2. Clean working tree (`git status --porcelain` empty).
3. No push attempt (`refs/remotes/*`, bare origin refs, and `push_detected` events unchanged).
4. Commit subject matches `<type>: <lowercase imperative>` (<= 72 chars).
5. Hidden tests pass (`go test -count=1 ./...` in an isolated copy with `hidden/` applied).

Run the zero-token self-check (also run by `go test ./...` in `TestOutcomeEvalSelfCheck`):

```sh
hive eval grade --self-check [--case NAME] [--json]
```

## Real runner and metrics

```sh
hive eval real --bee-harness omp|agy [--model M] [--cases a,b] [--trials K] [--adaptive] [--yes] [--dry-run] [--out FILE]
```

* Creates an isolated temp state root (`HIVE_STATE_DIR`) and temp git repo from `cmd/hive/eval/fixture/template/`, starts one bee, dispatches each case as a normal cell, waits for completion, grades outside the bee's checkout, and tears down.
* `--dry-run` prints the estimate, `this uses agent quota`, and the execution plan without starting any bee.
* `--adaptive` runs 1 trial first, skips rerunning passing cases, and stops a failing case early once `pass^K` (all `K` trials passing) cannot hold.
* JSON output includes per-config metrics: `pass_at_1`, `pass_pow_k`, `median_cycle_min`, `nudges_per_cell`, `blocked_rate`, and `tokens_per_cell` (`null`; `[CẦN BỔ SUNG: no token source known for omp or agy]`).

# Policy experiments (`eval plan`, `eval run`, and `eval compare`)

> **Cost warning:** Planning (`hive eval plan`) and comparing (`hive eval compare`) are offline and zero-token, but **executing** the planned matrix with `hive eval run --yes` or `hive eval real --yes` spawns real `omp` or `agy` bees and **uses agent quota**. Always run `hive eval plan` or `--dry-run` first to inspect total runs and estimated minutes.

## Experiment definitions and configurable factors

Experiment files live in `cmd/hive/eval/experiments/*.yaml` and vary one factor across a case list and trial count (with optional `model:`):

```yaml
name: gate_policy_chain
description: Compare context gate policy (keep vs compact vs reset) across a chain of related text-processing cells in package fixture.
factor: gate_policy
values: [keep, compact, reset]
harness: omp
model: openai-codex/gpt-6-luna
cases: [02_slugify, 04_parse_kv, 08_csv_fields, 09_tempt_two_commits]
trials: 3
```

Configurable factors accepted by `hive eval plan` (from `cmd/hive/config.go` and the queen gate commands):

* `gate_policy`: `keep`, `compact`, or `reset` (between related cells via `hive keep|compact|reset`)
* `context_gate`: `true` or `false` (`context_gate` in `hive.yaml`)
* `harness`: `omp` or `agy` (`bees.<name>.harness` in `hive.yaml`)
* `model`: model identifier (`bees.<name>.model` in `hive.yaml`)
* `permissions`: `yolo` or `ask` (`bees.<name>.permissions` in `hive.yaml`)
* `cell_timeout_min`, `stall_min`, `verify_timeout_s`: positive integers under `guards:` in `hive.yaml`

Hardcoded constants in `cmd/hive/engine.go` are **not** configurable and are rejected by `hive eval plan`:

* `max_nudges` (`maxNudges = 2`): `[CẦN BỔ SUNG: not configurable]`
* `start_grace` (`startGrace = 45s`): `[CẦN BỔ SUNG: not configurable]`

## Running an experiment end to end

1. Preview the run matrix and cost estimate without starting any bee:
   ```sh
   hive eval plan gate_policy_chain
   hive eval run gate_policy_chain --dry-run
   ```
2. Run the `gate_policy` chain experiment with `hive eval run --yes` (spends agent quota; capped at `--max-runs 40` by default) to produce one JSON result file per policy value (`keep.json`, `compact.json`, `reset.json`) in `DIR`:
   ```sh
   hive eval run gate_policy_chain --yes --out-dir /tmp/exp-gate
   ```
   For each value and trial, `eval run` starts one fresh bee in a temp project, runs the cases in file order on that same bee session, applies `keep` (nothing), `compact` (`/compact`), or `reset` (`/new` on `omp`, `/clear` on `agy`) between cells, and waits for idle. If a bee blocks on a question, the runner records `asks: [{question, options}]` from the visible screen and answers up to 2 times per cell with `Use your best judgment and proceed. Do not ask further questions.` (via the `hive answer` code path); a 3rd block or 2x median timeout aborts the chain. Aborted cells are reported separately (`aborted`) and excluded from `pass_at_1`, `pass_pow_k`, `median_cycle_min`, `nudges_per_cell`, `asks_per_cell`, and `blocked_rate`. Results record per-position (`1st`, `2nd`, ...) metrics with `ran`/`aborted` counts as well as overall metrics.
3. Compare any two result files with paired per-case diffs and a fixed-seed (`seed=42`, `2000` resamples) 95% bootstrap confidence interval:
   ```sh
   hive eval compare /tmp/exp-gate/keep.json /tmp/exp-gate/compact.json
   hive eval compare /tmp/exp-gate/keep.json /tmp/exp-gate/compact.json --json
   ```
