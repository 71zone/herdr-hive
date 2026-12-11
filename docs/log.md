# Update Log

## 2026-12-12
* **Context Policy & Cell UX**: a context policy (`context: keep|compact|reset` per bee in hive.yaml, `hive cell add --context` per cell) lets the keeper clear the context gate itself with no prompt to the queen ([bee](concepts/bee.md), [hive.yaml](reference/hive-yaml.md)); `hive cell add --json`; `hive cell list` notes `waiting on cancelled #N` and shows the branch of done cells; `cell add` and `cell resume` warn about a cancelled `--after` target ([commands](reference/commands.md)).
* **Comb Lifecycle**: `hive spawn BEE` reuses the comb that `hive rm BEE` kept; added `hive comb list` and `hive comb gc [--force]` ([comb](concepts/comb.md), [commands](reference/commands.md)); the keeper drops a child repo that left `repos:` or lost its worktree with one `child_dropped` event instead of blocking the cell ([meta-workspace](concepts/meta-workspace.md), [files-on-disk](reference/files-on-disk.md)).
* **Model Changes Apply on Reset**: hive records the model each bee's pane was started with (`launch` in state); `hive reset BEE` restarts the harness with `--model` from hive.yaml when it differs, `compact`/`keep` and `hive bee add` warn, and `hive status` marks the bee with `*` ([commands](reference/commands.md), [hive.yaml](reference/hive-yaml.md)).
* **Quality Gates**: `scripts/check.sh` runs the CI gates locally (gofmt, `go vet`, `go test -race`, shellcheck, `golangci-lint` when installed); CI runs the same script ([release](reference/release.md)).
* **Transition Tables**: cell status and the bee context gate change only through one table each in `state.go`; an illegal change is refused (CLI error, or an `illegal_transition` event from the keeper). The status diagram in [cell](concepts/cell.md) and the gate table in [bee](concepts/bee.md) are generated from those tables and a test fails when they drift ([files-on-disk](reference/files-on-disk.md)).

## 2026-12-11
* **Child Repo Commits & Cell Done**: a comb bee's commit in a child repo that the comb was made without (added to `repos:` later, or cloned or worktreed into the comb by hand) now counts instead of "No commit was made." ([meta-workspace](concepts/meta-workspace.md)); added `hive cell add --no-commit [--report FILE]`, `hive cell done ID [--commit SHA]` and `hive cell show ID` ([commands](reference/commands.md), [cell](concepts/cell.md)); documented that a cancelled cell does not satisfy `after`; eval actions `cancel_cells` and `done_cells` ([eval](reference/eval.md)).

## 2026-12-10
* **CLI Polish & External Repos**: `hive decide` reports every flag problem in one error; `hive COMMAND --help` and `hive help COMMAND` print usage and exit 0 ([commands](reference/commands.md)); `hive status` shows the newest commit across a bee's repos, labelled by repo, and reads the main repo for the queen row; `repos:` accepts external repo paths with comb worktrees at `<comb>--<name>` ([meta-workspace](concepts/meta-workspace.md), [comb](concepts/comb.md)).
* **Cell Resume & Timeout**: Added `hive cell resume ID` and `hive cell add --timeout MIN` in [commands](reference/commands.md); `guards.cell_timeout_min` no longer blocks a `working` bee, only a stalled or idle one past the limit ([hive.yaml](reference/hive-yaml.md), [cell](concepts/cell.md)).
* **Keeper Noise**: `push_detected` counts only the bee branch's remote ref or a ref carrying the cell's commits; cancel lock adds `late_commit` and `branch_moved` and stays quiet for commits in a blocked cell ([hive.yaml](reference/hive-yaml.md)); `hive keep|reset|compact` wait up to 15 s for a `working` bee ([commands](reference/commands.md)).

## 2026-12-08
* **Auto-Answers & Raw Keys**: Added `hive answer BEE --keys KEY...`, `hive ask list`, `hive ask show ID`, and `guards.auto_answers` (with hard-coded safety list and `ask_auto` event) in [commands](reference/commands.md), [hive.yaml](reference/hive-yaml.md), and `schema/hive.schema.json`.
* **Policy Experiments**: Added `hive eval compare`, `hive eval plan`, `eval/experiments/gate_policy_chain.yaml`, and [Eval Design](../eval-design.md) linking scenario eval, stats, recorded screens, outcome eval, and compare.
* **Outcome Eval**: Added `eval/fixture/` (Go module template + 10 cases with `spec.txt`, `hidden/`, `good.patch`, `bad.patch`), code-based graders, `hive eval grade --self-check`, and `hive eval real` in [eval](reference/eval.md) and [commands](reference/commands.md).
* **Screen Fixtures**: Added recorded screen fixtures under `eval/screens/`, `screen_files` support in [eval](reference/eval.md), and `hive eval --capture BEE` in [commands](reference/commands.md); marked `omp` quota fixture unverified in `eval/screens/README.md` and [swarm](concepts/swarm.md).
* **Run Guards**: Added `cell_timeout_min` and `stall_min` to `guards:` in [hive.yaml](reference/hive-yaml.md), `cell cancel` in [commands](reference/commands.md), cancel lock (`rogue_commit`), offline push detection (`push_detected`), hook integrity (`guard_missing`), and shared-tree warnings (`shared_tree`).
* **Contract Guards**: Added `guards:` block to [hive.yaml](reference/hive-yaml.md) (`verify`, `verify_timeout_s`, `allow`, `deny`, `commit_format`, `max_file_mb`, `secrets`, `secret_allow`), `--verify`/`--allow`/`--deny` on `cell add` in [commands](reference/commands.md), and guard eval cases.
* **Stats & Telemetry**: Added `hive stats` and telemetry event types/fields (`duration_s`, `nudges`, `quota_hit`, `revive`, `gate_*`, `swarm` `from`/`to`) in [commands](reference/commands.md) and [files-on-disk](reference/files-on-disk.md).
* **Eval**: Added [eval reference](reference/eval.md) and `hive eval` command documentation.

## 2026-12-07
* **Initialization**: Wrote the bundle for hive v0.3.0 in the Open Knowledge Format v0.2.
