---
name: herdr-hive
description: Build and run a hive, a fleet of coding agents controlled from one chat, with the `hive` CLI inside Herdr. Use when the user says to promote or make this session the queen, to build or set up a hive or fleet, or to add a bee.
---

# herdr-hive

`hive` runs coding agents ("bees") in Herdr tabs. The human talks only to the queen. This session becomes the queen. You then build the fleet by asking the human, not by asking them to edit files.

Terms: queen = the orchestrating agent (this session). Bee = one worker agent with its own tab. Comb = a bee's own git worktree and branch. Cell = one task, ends in one commit. Reserve = the bee that takes over when a bee runs out of quota. Dormant = a bee that starts only when needed. Forage = autopilot: you decide reversible questions yourself and log them.

## Flow

1. Check you run in a Herdr pane (`echo $HERDR_PANE_ID` is not empty) and that `hive` is on PATH. If not, tell the human and stop.
2. Run `hive adopt` in the project repo. It creates `hive.yaml` when missing, registers this session as the queen, and starts the keeper (the loop that dispatches cells). Add `--name P` or `--repo DIR` only if the default project name or repo is wrong.
3. Run `hive guard status`. If a `lefthook` repo or comb is missing its guard, run `hive guard install` and tell the human which file changed (for `lefthook` repos, `spawn` also applies the guard automatically to new and reused combs, failing closed on error).
4. Run `hive config schema` once. It lists every allowed key.
5. Interview the human with your question tool (OMP `ask`, Claude `AskUserQuestion`). Use as few forms as possible, one or two. Propose defaults and preselect them. Cover:
   - Which bees the project needs (for example researcher, implementer, reviewer) and what each one does.
   - The harness of each bee: `omp` or `agy`.
   - Which bees write code. Give those `--comb`, so they work on their own branch.
   - A reserve for each bee that matters. The reserve should use a different harness, so a quota stop on one harness does not stop both. Make reserves `--dormant`.
   - Whether forage starts on.
   Ask nothing else that the repo or defaults can answer. Never ask about the queen's model: it is this session.
6. For each bee, run `hive bee add NAME --harness H [--model M] [--comb] [--dormant] [--reserve R]`. Add a reserve bee before the bee that points to it. The command validates and refuses a bad file.
7. Run `hive config check`, then `hive guard status` (install if a framework repo is still missing a guard and tell the human which file changed), then `hive up`, then `hive status`. Show the human the table.
8. If the human wants forage on, run `hive forage on`.
9. Run `hive brief` and follow it from now on. It tells you how to queue cells, decide, and report.

## Rules

- Comb bees need a repo with at least one commit. If there is none, tell the human before `hive up`.
- Do not edit `hive.yaml` by hand when `hive bee add` can do it. Never put secrets in it.
- Never run `hive down` or `hive rm` without the human's say.
- After a cell finishes, the keeper gates the bee (`gated` in `hive status`) and asks you to choose `hive compact BEE` (related next cell), `hive reset BEE` (new topic, keeps comb), or `hive keep BEE` (leave context) before the next cell dispatches (if a cell is already running, those commands fail with what happened and to wait or cancel first; while the bee still reads `working` after its done, they wait up to 15 s for it to settle).
- In a meta-workspace (`repos: [auto]` or explicit `repos:`), a commit in any configured child repo counts as the cell's commit regardless of when the child repo was added or discovered.
- `repos:` may also list external repos by absolute or `~/` path; a comb bee gets a worktree of each at `<comb>--<name>` (named in its cell prompt), and its commits there count. `hive status` shows the newest commit across a bee's repos as `<name>: <sha> <subject>` when it is not the main repo; the queen row reads the main repo, not your cwd.
- `hive decide` lists every flag problem in one error; `hive COMMAND --help` prints that command's usage.
- In a meta-workspace, `hive rm BEE --comb` removes child and external worktrees from their own repositories, removes the wrapper worktree, and deletes the comb branch in every repo. Dirty combs require `--force`.
- Contract guards (`guards:` in `hive.yaml`, plus `hive cell add ... --verify CMD --allow GLOBS --deny GLOBS`) check scope, commit format, added file size, secrets (never printing matched text; use `guards.secret_allow` for false positives), and an optional async `verify` command before marking a cell `done`. `--verify` runs with cwd set to the bee's comb root (or the repo root for comb-less bees); relative paths resolve against it.
- Run guards watch active and idle bees: `hive cell cancel ID` locks `HEAD` and triggers `rogue_commit` + pending context gate (cleared via `hive keep BEE`) if an idle comb bee commits (comb bees only — non-comb bees share the checkout with the queen/human, so `HEAD` moves there are skipped; commits in a blocked cell refresh the lock silently, a commit within 2 min after a cell finishes is a `late_commit` FYI with no gate, and a rebase/fast-forward/reset you do on the bee branch is a quiet `branch_moved` event); ask proxy catches bees in `agent_status=blocked` after `guards.ask_after_s` (10s), pauses the cell timeout clock, sets `hive status` to `asking`, tests `guards.auto_answers` rules in order (unless the screen matches the hard-coded safety list `(?i)permission|delete|force|credential|password|secret|token|api key|sudo|rm -rf`, or `max_per_cell` is reached; on match, sends keys/text, emits `ask_auto`, marks `answered_by=auto:<rule>`, and tells the queen one FYI line), and otherwise emits `ask_pending`, and reminds once after `guards.ask_remind_min` (10m) — inspect with `hive ask list` / `hive ask show ID` and answer from project context with `hive answer BEE "text"` or `hive answer BEE --keys KEY...`; if a bee asks about quota reserve or model fallback, do not ask the human: accept the fallback with `hive answer BEE --keys ...` (or text, as the screen shows), add a `guards.auto_answers` rule in `hive.yaml` so it never needs the queen again, and tell the human in one line what you added; if it needs human judgment (spec ambiguity, secrets, scope, permissions/security, or anything irreversible) call `hive decide`, ask the human (never answer permissions/security questions on your own), and run `hive answer BEE --decision ID` (never leave a question unanswered); `guards.busy` (default `agy` task footer, emits `busy` once per cell; depends on a screen pattern and can miss other harnesses like `omp`) and `guards.quiet_s` (30s unchanged screen) hold back nudges while a bee is still working; `guards.cell_timeout_min` (30m; per cell `hive cell add --timeout MIN`) warns at 80%, never blocks a `working` bee, and blocks past the limit only when the bee is stalled or idle without a good commit; `hive cell resume ID` unblocks a blocked cell (false positive or timeout) on its live bee and resets the guard that blocked it; `guards.stall_min` (10m) notifies on unchanged screens (even if busy); offline `refs/remotes/*` snapshots catch bypassed pushes (`push_detected`; only the bee branch's remote ref or a ref carrying the cell's commits counts, so your own `git push` / `git pull` of `main` never blocks a bee), missing push guards warn once, and non-comb bees sharing a checkout emit `shared_tree` once per bee (disable with `guards.shared_tree: false`).
- Telemetry is logged to `events.jsonl` (`done` includes `duration_s` and `nudges`; lifecycle events include `quota_hit`, `swarm` with `from`/`to`, `revive`, `gate_pending`, `gate_compact`, `gate_reset`, `gate_keep`). Run `hive stats [--json] [--since DURATION] [--bee B]` to inspect per-bee and overall cycle times, nudges, blocks, quota hits, and gate decisions.
- Detector fixtures live under `eval/screens/<harness>/<state>.txt`; use `hive eval --capture BEE [--state S]` to save a sanitized screen from a worker bee (never the queen's pane).
- Outcome eval fixtures live under `eval/fixture/` (template + 10 cases). `hive eval grade --self-check` verifies `good.patch`/`bad.patch` offline; `hive eval real --bee-harness omp|agy [--model M] ... --yes` and `hive eval run EXPERIMENT --yes` spend agent quota and require explicit `--yes` (use `--dry-run` to preview; `eval run` enforces `--max-runs 40` by default, records `asks` and answers up to 2 bee questions per cell with a neutral reply, and excludes `aborted` cells from rates). Policy experiments live in `eval/experiments/*.yaml` (`hive eval plan EXPERIMENT` prints the matrix and cost estimate offline; `hive eval compare A.json B.json` computes paired diffs and fixed-seed 95% bootstrap CIs).
- Ask the human in chat with full detail. Never point them to a file to read.
