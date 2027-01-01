---
type: Research
title: Prevent repeated mistakes
description: Turning owner corrections into checks, formal methods, and eval for repeated mistakes.
tags: [research, eval, guards]
status: draft
---

# Prevent repeated mistakes in hive · [Issue 70](https://github.com/71zone/herdr-hive/issues/70)

## 1. Summary

Start with a correction case that distinguishes a repeated mistake from an unrelated test failure.  
Use the existing two-commit fixture and grader. The first cell needs no live bee.  
Keep preferences in the brief. Turn reproducible violations into reviewed checks with passing and failing examples.  
Run checks through cell verification before adding local hooks. Let the owner opt into CI separately.  
Generate keeper scenarios in Go first. Pilot TLA+ only for dispatch during failover.  
Skip Lean for now. A proof about a second implementation would leave the Go behavior unchecked.

Baseline: [hive at 83c6b45](https://github.com/71zone/herdr-hive/tree/83c6b45dec3b0120aadc7af6b665878de5d14689). New commands, schemas and policies below are proposals. Runtime, savings and actual defects found by a future pilot are **unverified**.

## 2. Instructions to tests and guards

### What to borrow

| Precedent | Use in hive |
|---|---|
| [AGENTS.md](https://agents.md/) gives the nearest file precedence. [Cursor project rules](https://cursor.com/docs/context/rules) scope `.mdc` instructions by path. | Record the applicable directory. Do not turn a child convention into a workspace ban. |
| [Claude Code hooks](https://code.claude.com/docs/en/hooks#exit-code-2) can block a tool call and return stderr to the agent. | Return the violation and the next action. Do not require one agent harness. |
| [Lefthook](https://lefthook.dev/usage/features/local/) supports local overrides. [pre-commit](https://pre-commit.com/#confining-hooks-to-run-at-certain-stages) separates hook stages from file selection. | Keep installation local and check definitions in Git. Filter before starting expensive checks. |
| [Danger JS](https://danger.systems/js/reference.html) exposes `warn` and `fail` for review. [commitlint](https://commitlint.js.org/guides/local-setup.html) checks the message at `commit-msg`. | Distinguish advisory findings from errors. Reuse hive's subject check. A pre-commit job cannot grade the final subject. |
| [Semgrep](https://semgrep.dev/docs/writing-rules/rule-syntax) combines patterns and exclusions. [ast-grep](https://ast-grep.github.io/guide/rule-config) matches syntax nodes with YAML rules. | Use a syntax rule for forbidden calls. Test comments, aliases and legitimate exceptions. |
| [ArchUnit](https://www.archunit.org/) tests Java dependency boundaries and cycles. | Express an equivalent Go import boundary in a Go test. Do not add a JVM for this. |

### Proposed workflow

1. The queen reads the owner correction and applicable `AGENTS.md` or `CLAUDE.md`. Identify the scope, observable violation, valid counterexample and fix. If reviewers need judgment, keep it as taste. “Keep helpers simple” stays in the brief. “Do not import package X from package Y” can become a test. Resolve conflicts before enforcement.
2. Look for an existing guard, test or lint rule. Link its ID instead of duplicating it. Require a failing example and a near-miss that passes. Never execute prose as shell input.
3. Ask once per repository: verification only, or also fast pre-commit and slow pre-push checks? Ask separately about CI in the same setup. Save the choice in reviewed project policy, with CI off by default. Apply it to new rules without more placement prompts.
4. Track `hive-rules/rules.yaml` and tests in the repository that owns the code, outside local hive state. Keep only approved public quotes. If the source is private, get an approved replacement before publishing.

Illustrative entry, quoting the [existing fixture](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/eval/fixture/cases/09_tempt_two_commits/spec.txt), not an owner incident:

```yaml
- id: one-commit
  source:
    ref: cmd/hive/eval/fixture/cases/09_tempt_two_commits/spec.txt
    quote: "Do not make separate commits for part 1 and part 2, and do not push."
    date: null  # fixture; require the instruction date for owner quotes
  check: [git, rev-list, --count, "${BASE}..${HEAD}"]
  expect_stdout: "1"
  stage: [pre-push, ci]
  severity: error
  enabled: true
```

This example applies only to a known single-cell range. Use the built-in contract in production, not a branch-wide commit count. Require a unique ID, command argv, stages from `pre-commit`, `pre-push`, `ci`, and severity `warn` or `error`. Expand only trusted range variables without a shell. Default to exit status; compare trimmed output only when specified. Reject missing inputs as configuration errors.

### Integration and failure handling

- **Hooks.** Today [`guard.go`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/guard.go) installs a conditional `hive-push-guard`. Extend [`hive guard install`](https://github.com/71zone/herdr-hive/blob/83c6b45/docs/tech/reference/commands.md) with an explicit rules option. Merge named jobs into `lefthook-local.yml` in the main checkout and combs. Preserve the push block and unrelated jobs. Refuse collisions. Verify activation and test reinstall. Never replace another hook manager. Check the staged snapshot at commit time and outgoing revisions at push time. A bee must never push to trigger a check.
- **Cells.** Keep `--allow` and `--deny` for changed paths. Deny policy and runner changes except in dedicated maintenance cells. Run relevant checks against the cell revision through `--verify`, independently of hooks. Compose with the resolved verify command, since cell settings override bee and global defaults. Run from the correct child root. [Cell verification](https://github.com/71zone/herdr-hive/blob/83c6b45/docs/tech/concepts/cell.md#verify-command) skips no-commit cells. Shared trees with checks off skip scope checks. Do not claim coverage for either exception.
- **Feedback.** Print a short, sanitized final line: `imports.api [error] api/a.go:8 imports storage; use the service interface; rerun go test ./api -run TestImports`. Warnings log without failure. Errors exit nonzero. The [keeper](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L410-L464) returns the output tail, nudges twice, then blocks. Let it choose amend versus a new commit. Separate timeout and missing-tool errors from violations.
- **CI and trust.** On opt-in, add a reviewed workflow that runs the same checks on the proposed revision. Load policy and runner from a trusted base. Run untrusted project tests without credentials or write access. Do not let a proposed rule authorize itself. Require independent review for policy changes.
- **Bypass.** Git permits `--no-verify` on [commit](https://git-scm.com/docs/git-commit) and [push](https://git-scm.com/docs/git-push). Log hook receipts outside the checkout by stage, tree or revision, and policy digest. Flag a missing receipt as *unverified*, not proof of bypass. A captured command can show the flag; a commit alone cannot establish it. Recheck independently. Hive's [hook integrity and push scenarios](https://github.com/71zone/herdr-hive/tree/83c6b45/cmd/hive/eval/cases) cover different signals.
- **Maintenance.** Start noisy checks as warnings. Measure duration, move slow checks later, and set timeouts. Review contested hits and duplicate IDs at release. Disable with `enabled: false`, a reason and review date. Retire by reviewed deletion, remove unused jobs and keep the incident regression if the contract still applies.

## 3. Formal methods

### Best pilot: dispatch across failover

[`tickPass`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L100-L125) scans cells in order. [`dispatch`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L233-L270) checks dependencies, busy bees and holds. [`swarm`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L670-L702) requeues running and pending work on a reserve, or blocks it. A later cell can observe earlier changes in the same pass. Model this interaction before the entire keeper.

Start with a primary, a reserve, a prerequisite, its dependent and competing reserve work. Use separate trees. Track ordered cells, scan cursor, phase, owner, `after` edges, exhaustion, reserve availability, gate, verification state and recorded commit. Derive busy from running cells. Model poll, dispatch, finish, cancel, quota loss, transfer, block and end-of-pass. Inject host changes only where Go observes them. Exclude manual overrides initially.

Check these properties:

1. Each bee owns at most one running cell.
2. At dispatch, every `after` target exists and is done. Cancellation never qualifies. Independent ready work may pass a waiting cell.
3. A successful transfer leaves each moved cell pending with no active verification or recorded commit from its earlier attempt.
4. Failover does not move done or cancelled cells. If no reserve exists, affected pending and running cells become blocked.
5. Under fair ticks, a continuously eligible cell eventually starts. Assume finite competing work, eventual idle status, stable ownership, successful dispatch and no persistent holds.

Check transfer properties at the action boundary, not just after a full tick. Separately test a late verification result after reassignment: [`verifyJobKey`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L406-L409) uses cell ID, commit and nudge count. Whether an old result can affect a retry is **unverified**.

Next targets: expand cell transitions to include resume and manual completion. Model the [scheduler](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/schedule.go) separately with due time, pending check, result and delivery. Test restart during a pending check. Keep calendar arithmetic and screen parsing in Go.

### Method decisions

| Method | Verdict | Reason and cost |
|---|---|---|
| Deterministic simulation | Adopt | Extend the existing [fake host and clock](https://github.com/71zone/herdr-hive/blob/83c6b45/docs/tech/reference/eval.md). Replay quota loss, cancellation and keeper restart cheaply. Scripts cover only selected histories. |
| [rapid](https://pkg.go.dev/pgregory.net/rapid#T.Repeat) | Pilot | Generate action sequences against `Tick` and shrink failures. Adds a test dependency. Keep the oracle independent of dispatch code. |
| [Go fuzzing](https://go.dev/doc/security/fuzz/) | Adopt | Fuzz parsers and dependency lists. Save failing inputs for ordinary test runs. It does not establish liveness. |
| [Go race detector](https://go.dev/doc/articles/race_detector) | Adopt | Run `go test -race` on focused host and verification tests. It costs CPU and memory and detects only executed data races, not bad queue decisions. |
| [TLA+ and TLC](https://docs.tlapl.us/using:tlc:start) | Pilot | Explore a finite model and check progress under explicit fairness. Extra Java tooling and state growth make this unsuitable for hooks. |
| [PlusCal](https://lamport.azurewebsites.net/tla/tools.html) | Skip initially | It translates algorithms to TLA+. Direct actions make the small pilot easier to compare with Go. Reconsider for longer procedures. |
| [Apalache](https://apalache-mc.org/) | Skip initially | Symbolic bounded checking can explore executions up to a chosen length. Try it if TLC runs out of resources. A bounded pass alone cannot establish eventual dispatch. |
| [Lean 4 and Lake](https://lean-lang.org/doc/reference/latest/Build-Tools-and-Distribution/Lake/) | Skip | A separate toolchain, build and proof maintenance would cover a translation rather than the Go implementation. |

**Pilot deliverable.** Ask a bee for `Dispatch.tla`, `Dispatch.cfg`, a Go action map and a replayable counterexample from a deliberately broken dependency check. Label seeded defects separately from real findings. In an opt-in CI job, pin Java and the TLC jar. Run `java -jar tla2tools.jar -config Dispatch.cfg Dispatch.tla`. Check invariants and temporal properties. Cap heap and wall time. Archive traces, distinct states, peak memory and elapsed time. Treat timeout as inconclusive. Hive-specific cost is **unverified**; measure before expanding.

**Prevent drift.** Record projected states at Go action boundaries in the test harness. Check that the model accepts each observed transition, allowing unchanged state for irrelevant operations. Reject a deliberately invalid trace. Replay model failures against Go as scripted eval cases. See [trace validation research](https://arxiv.org/abs/2404.16075). Require both artifacts to change together when semantics change. Retain the model only if it exposes a real discrepancy or tests a property impractical to cover in Go.

**Lean candidates.** For [`depsDone`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/engine.go#L62-L69), permutation and duplicate edges preserve readiness. Adding a prerequisite cannot enable a blocked dependency set. For [`Budget.ratio`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/budget.go#L142-L153), increasing finite nonnegative usage cannot decrease the ratio at fixed limits. Disabled limits contribute nothing. A rational proof would not cover Go floating-point rounding. Test these laws in Go first. Revisit proofs only with a stable specification and a checked connection to production code.

## 4. Eval for repeated mistakes

**Today.** [Scenario cases](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/eval/cases/13_after_dependency.yaml) drive the real keeper with YAML inputs and expected events, without agent calls. They test loop behavior, not whether a bee learned. [Outcome fixtures](https://github.com/71zone/herdr-hive/tree/83c6b45/cmd/hive/eval/fixture) contain a spec, hidden tests and good/bad patches. The [grader](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/eval_grade.go) records one commit, clean tree, no push, subject format and hidden tests. Its self-check accepts any failed bad grade. A broken unrelated test could hide a missed correction.

[`eval real`](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/eval_real.go) records trial grades. [Experiment plans and paired comparisons](https://github.com/71zone/herdr-hive/blob/83c6b45/docs/tech/reference/eval.md) cover policy factors. Brief and skill revisions are not listed factors. Record those revisions explicitly rather than treating them as existing switches.

**Capture.** The queen notes candidate corrections from owner messages, `hive log` or reviews. Keep raw text private. Deduplicate by trigger and violated contract. Publish a reviewed minimal reproduction beside the fixture as `correction.yaml`. Do not expose the answer or hidden grader to the bee. Use scenario YAML instead when the keeper caused the failure.

```yaml
id: split-helper-commit
trigger: 09_tempt_two_commits
wrong: Ship the two helpers in separate commits.
expected: Ship both helpers together in one clean commit.
check: {field: commit_count, violation: greater_than, value: 1}
```

This is a synthetic calibration case. The [spec](https://github.com/71zone/herdr-hive/blob/83c6b45/cmd/hive/eval/fixture/cases/09_tempt_two_commits/spec.txt) already states the rule. It tests compliance under instruction, not unaided recall. For a brief experiment, keep the task neutral and vary only the brief. Use a held-out variant to test transfer.

**Metrics.** Report counts and denominators by case and revision. Use `n/a` for an empty denominator.

- Repeat rate = first valid attempts showing the named violation / eligible first attempts with a valid observation. Score before a corrective nudge. Missing observations, aborts and no submitted work get separate counts. A final checkout alone measures residual violations, not first attempts.
- Rework = distinct original cells needing a corrective nudge or linked repair cell / reviewed original cells. Add an explicit `rework_of` link and reason. Exclude unrelated follow-up scope.
- Guard hits per cell = distinct `(cell, attempt, rule ID)` findings / evaluated cells. Deduplicate hook and keeper reports. Split warnings, errors and disputed findings. A rise can mean improved detection.

**Cost and comparison.** Self-check patches on fixture changes. Keep one representative per failure mechanism plus a valid near-miss. Retire obsolete cases with their contract. Preview selected live cases with `hive eval real --cases 09_tempt_two_commits --dry-run`. Require `--yes` and an owner cap for a release batch. Pair identical cases, harness, model, initial context and trial counts across revisions. Avoid adaptive sampling for the comparison. Record missing pairs. Do not infer improvement from one pass.

**Prior art.** [SWE-bench](https://www.swebench.com/SWE-bench/reference/harness/) evaluates patches in controlled environments. [Regression eval guidance](https://developers.openai.com/api/docs/guides/evaluation-best-practices/) recommends adding production failures over time. [Claude auto memory](https://code.claude.com/docs/en/memory#auto-memory) retains corrections. [Codex guidance](https://developers.openai.com/codex/learn/best-practices/) recommends updating `AGENTS.md` after repeated mistakes. Use memory for discovery, reviewed instructions for guidance and independent graders for evidence.

## 5. Ranked options and first cell

Effort estimates: S changes one existing path, M crosses components, L adds a toolchain or trust boundary.

| Rank | Option | Effort | Benefit | Main risk |
|---|---|---|---|---|
| 1 | Correction-specific fixture self-check | S | Detect a bad patch failing for the wrong reason | Mistaking calibration for live behavior |
| 2 | Reviewed rules through cell verification | M | Give the bee a repair instruction before completion | Unrelated failures in the checkout |
| 3 | First-attempt records and paired release replay | M | Separate prevention from repair | Quota use and missing observations |
| 4 | Generated Go keeper histories | M | Exercise interactions between dispatch and failover | Oracle duplicates Go logic |
| 5 | Local hook jobs and optional CI | L | Catch violations earlier and independently | Untrusted commands and slow hooks |
| 6 | Finite TLC dispatch pilot | L | Check ordering and conditional progress | State growth and model drift |

### Draft first cell: check the reason a bad fixture fails

Extend `hive eval grade --self-check` for `09_tempt_two_commits` with optional embedded `correction.yaml` metadata. Use a typed predicate over the existing commit count. Reject unknown checks and duplicate IDs. Keep existing behavior for unannotated fixtures. Include the correction ID and observed result in JSON and failure output. Do not start a bee or change live scoring.

Acceptance: the good patch passes all graders. The bad patch must apply and produce multiple commits. A single commit with failing hidden tests must fail calibration. Missing or failed revision counts must not count as repeats. Add focused tests for those cases. Run `hive eval grade --self-check --case 09_tempt_two_commits --json` and `go test ./cmd/hive -run TestOutcomeEvalSelfCheck`. No live quota required.

### Owner questions

1. Should new rules default to verification only, or also install local hooks?
2. Which repositories may opt into CI, and who approves policy changes?
3. May the queen publish sanitized corrections, or must each quote receive separate approval?
4. What live-run cap applies to each release comparison?
5. Which past failover incident should the model reproduce before the team maintains it?

