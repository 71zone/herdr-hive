# herdr-hive

A small Go orchestrator for coding agents running in [Herdr](https://herdr.dev) tabs, with a bee-hive vocabulary. You talk to one agent, the **queen**. She queues work for worker agents, the **bees**. `hive` dispatches the work, checks that each piece ends in exactly one commit, blocks `git push`, and moves work to a backup bee when a harness runs out of quota. With **forage** on, the queen decides reversible questions herself and logs them for you to review when you return. The binary is named `hive`.

- **hive**: one project's whole setup: the queen, the bees, the cells, and the `hive.yaml` that describes them.
- **queen**: the agent you chat with. She queues cells, answers bee questions and makes decisions; she writes no code. A session you already run can become the queen with `hive adopt`.
- **bee**: a worker agent in its own Herdr tab. It takes one cell at a time. Defined under `bees:` in `hive.yaml`.
- **harness**: the agent program a bee runs: `omp` or `agy`.
- **comb**: a bee's own git worktree and branch (`hive/<bee>-<time>`). A bee with `comb: true` commits without touching other bees' files.
- **cell**: one small task that ends in exactly one commit. States: `todo`, `running`, `done`, `blocked`.
- **reserve**: the bee that takes over a bee's cells when that bee runs out of quota (`reserve: <bee>`). Pick a different harness, so one quota stop does not stop both.
- **dormant**: a bee that does not start with `hive up`; it starts only when needed, for example as a reserve (`dormant: true`).
- **swarm**: the move of cells from a bee that ran out of quota to its reserve. The reserve starts from the old bee's last commit.
- **forage**: autopilot (`hive forage on`). The queen decides reversible questions herself; irreversible ones always wait for you.
- **harvest**: the summary of what happened while you were away: what needs you, what forage decided, finished and blocked cells (`hive harvest`).
- **keeper**: the background loop (`hive keeper`, started as a background process by `hive up`; its log is `keeper.log` in the state directory). It dispatches cells, checks commits, nudges or blocks bees, and detects quota.

Documentation site: <https://71zone.github.io/herdr-hive/>, with guides for the person who runs a hive ([docs/](docs/index.md)) and the technical reference ([docs/tech/](docs/tech/index.md)).

## Install

macOS and Linux (arm64 and amd64). The installer picks the latest release, checks its sha256, and puts `hive` in `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/71zone/herdr-hive/main/install.sh | sh
```

Options: `HIVE_VERSION=v0.2.0` pins a tag, `HIVE_INSTALL_DIR=DIR` changes the target, `sh -s -- --skill omp` also installs the agent skill. `GITHUB_TOKEN` (or `gh auth login`) is optional: it only lifts GitHub's anonymous API rate limit.

## Update

```sh
hive update            # replace this binary with the latest release (sha256 checked)
hive update --check    # only report
```

`hive up` and `hive status` also print a one-line notice when a newer release exists. They ask GitHub at most once per day and install nothing. Set `HIVE_NO_UPDATE_CHECK=1` to turn the notice off. A binary built from source (`hive version` prints `dev`) refuses `hive update` unless you pass `--force`.

## Build from source

```sh
go build -o hive .
```

Dependencies are committed in `vendor/`, so builds need no network. After a dependency change run `go mod tidy && go mod vendor`.

Run `scripts/check.sh` before a commit: it runs the CI gates (gofmt, `go vet`, `go test -race`, shellcheck, and `golangci-lint` with `.golangci.yml` when installed) offline. The tests run as on the CI runner: a fresh copy of the tree, empty `HOME`, no git config or identity, no herdr or hive variables, `TZ=UTC` ([release](docs/tech/reference/release.md#ci)).

## Release

Releases are automatic and follow [Conventional Commits](https://www.conventionalcommits.org):

1. Merge PRs to `main`. Use a conventional PR title (`feat: ...`, `fix(scope): ...`, `feat!: ...` for a breaking change); CI rejects other titles. With squash merge the title becomes the commit message.
2. `release-please` keeps one PR open, "chore(main): release X.Y.Z", with the new version and `CHANGELOG.md`. `feat` raises the minor version, `fix` and `perf` the patch version. While the version is below 1.0.0 a breaking change raises the minor version.
3. Merge that PR. It creates the tag and the GitHub release.
4. The `assets` job builds offline (`scripts/dist.sh`, only `vendor/` and the local Go toolchain) for darwin and linux on arm64 and amd64, then attaches `hive_<version>_<os>_<arch>.tar.gz`, `checksums.txt` and `install.sh` to the release. `install.sh` and `hive update` read those files.

Repo settings the workflow needs: Settings, Actions, General, "Allow GitHub Actions to create and approve pull requests". CI does not run on the release PR itself, because PRs opened with the default `GITHUB_TOKEN` do not trigger workflows. Use a personal access token in the `release-please` step if you need that check. For a few minutes after a release is created the assets are still uploading; the installer and `hive update` then say the build is missing, and a retry works.

Build the assets locally: `scripts/dist.sh 0.1.0` writes `dist/`.

## Promote a session to queen

Install the skill once, then tell any agent session in Herdr "make this session the queen":

```sh
hive skill install --to omp      # or --to claude, or a skills directory
```

The agent runs `hive adopt`, asks you which bees you want (with its question tool), writes `hive.yaml` through `hive bee add`, and runs `hive up`. `hive down` releases the queen but never closes its tab.

Several hives can share one Herdr. `hive queens [--json]` lists the queens of the other hives (agents named `*-queen`); `hive tell --queens "TEXT"` prompts each one and prints `prompted`, `not found` or `error` per queen (`--dry-run` lists them only). `hive config add queens.ignore NAME-queen` leaves a queen out.

## Use by hand

```sh
cp hive.example.yaml <project>/hive.yaml   # edit bees, queen, reserve
hive config check
hive up                                    # queen + keeper (background) + bees
hive status
hive doctor                                # one line per problem with the command that fixes it
hive doctor --fix                          # also apply the safe fixes (keeper, stale skill, merged orphan combs, idle bees on another model)
hive release --cell 41 --close 17 --dry-run # the release plan; --yes runs it (pick, check, push, CI, merge, update)
hive harvest                                # decisions made while you were away
hive stats                                  # cycle time, nudges, quota hits, gate decisions
hive stats --since 24h --bee dev --json     # filtered telemetry as JSON
hive report                                 # markdown summary of the last 7 days (--since 14d|all, --json)
```

Config schema: `hive config schema` (also `schema/hive.schema.json`).

## Eval

Run the deterministic keeper scenario eval (offline, zero LLM calls):

```sh
hive eval                     # run all embedded cases
hive eval --list              # list cases and tags
hive eval --tag quota         # filter by tag
hive eval --json              # JSON summary with metrics
hive eval --capture BEE       # save a sanitized screen fixture under eval/screens/
hive eval grade --self-check  # zero-token check: good.patch passes, bad.patch fails
hive eval real --bee-harness omp --model M --cases 01_clamp --trials 1 --dry-run  # preview real-bee eval plan
hive eval plan gate_policy_chain  # print experiment run matrix and cost estimate without running bees
hive eval run gate_policy_chain --dry-run  # preview gate_policy chain experiment without running bees
hive eval compare A.json B.json   # paired comparison with fixed-seed 95% bootstrap CI
```

> **Cost warning:** `hive eval real` and `hive eval run` start real `omp` or `agy` bees and **use agent quota**. Both refuse to run without `--yes` and print an estimate (`cases x trials x median cycle minutes from hive stats`) plus `this uses agent quota` before starting (`eval run` also enforces `--max-runs 40` by default, answers up to 2 bee questions per cell, and excludes `aborted` cells from rates). Always preview experiments with `hive eval plan` or `--dry-run` first.

Every real incident must add one case under `eval/cases/`. Detector tests and `screen_files` steps use sanitized screen fixtures under `eval/screens/<harness>/<state>.txt` (`agy/quota.txt` is a labeled real `agy` sample; `omp/quota.txt` is marked `[unverified: no real omp quota screen captured]`). See [docs/tech/eval-design.md](docs/tech/eval-design.md) for the full eval design and [docs/tech/reference/eval.md](docs/tech/reference/eval.md) for the case format, outcome eval fixture (`eval/fixture/`), and experiment workflow.

## Shared hive dir (.hive/)

The queen and every bee share one directory, `.hive/` at the project root (the workspace root of a meta-workspace). `hive adopt` and `hive up` create it and add `.hive/` to `.gitignore` once. Every bee tab has `$HIVE_DIR`, and each comb has a `.hive` link to the same directory, so there is no copy per comb and no comb ever reads as dirty because of it.

| Path | Use |
|---|---|
| `.hive/log.md` | Append-only log: `hive log add "text"` writes `- <UTC time> <bee or queen>: text`. |
| `.hive/specs/` | Cell specs: `hive cell add T --to BEE --spec NAME` reads `.hive/specs/NAME(.md)`; `--text "..."` gives a short spec inline (`--text -` reads stdin). `.hive/specs/_common.md`, when it exists, goes before every spec (`cells.preamble` names another file, `--no-preamble` leaves it out); `hive cell show ID` prints the final spec. |
| `.hive/reports/` | A `--no-commit` cell without `--report` writes `.hive/reports/cell-<id>.md` (`hive cell show ID` prints it). |
| `.hive/signals/` | `hive signal send "text"` writes a note; the keeper tells the queen in one line. |
| `.hive/out/` | Other files and artifacts. |

A project that used the older `.orca/` convention runs `hive migrate orca` (`--dry-run` first): it moves the files into `.hive/` without replacing any file and keeps their modification times, leaves `.orca/MOVED.md`, and lists the `AGENTS.md`, `CLAUDE.md` and skill files that still mention `.orca`. After that the keeper reminds a bee that writes into `.orca/` to use `.hive/` instead (`guards.legacy_dir`). The mapping is in [docs/tech/concepts/hive-dir.md](docs/tech/concepts/hive-dir.md).

## Schedules

The keeper can send a message or add a cell on a timer, so no session has to poll:

```sh
hive every 10m --when 'gh run list --limit 1 --json conclusion -q .[0].conclusion' --tell queen "CI result changed"
hive at +2h --tell queen "check the release PR"
hive at --cron "0 9 * * 1-5" --cell "triage new issues" --to dev --spec triage
hive schedule list            # rm ID | pause ID | resume ID
```

- `--when CMD` runs `sh -c CMD` at each fire. The job sends only when CMD exits 0 and, when CMD prints output, only when that output differs from the last one sent (the output is appended). Otherwise it stays silent and costs no tokens.
- A message waits until its target is idle (the queen: also no other keeper prompt in that pass; a bee: also no running cell) and merges with the job's later fires while it waits.
- Repeats run at most once a minute. Each job sends at most `guards.schedule_max_per_hour` messages or cells per hour (default 6).
- Jobs live in the keeper state and survive a restart: a one-shot job missed while the keeper was down fires once when it starts; missed repeats are skipped, not backfilled. `--cron` uses local time and numeric fields only.

Details: [docs/tech/concepts/schedule.md](docs/tech/concepts/schedule.md).

## Meta-workspaces (child repos that the parent ignores)

If `repo` is a workspace that only holds child git repos and lists them in `.gitignore`, a plain git worktree would not contain them. Set `repos` in `hive.yaml`:

```yaml
repo: ~/Projects/my-workspace
repos: [auto]          # every direct subdirectory with its own .git; or list them: [web, api]
# repos: [auto, ~/Projects/shared-lib]   # plus an external repo outside the workspace
```

- Every comb then gets a worktree of each child repo at the same relative path, on the same branch name, so a bee sees and edits all of them. `hive adopt` sets `repos: [auto]` for you when it finds child repos.
- A cell must end in exactly one commit in every repo it touched (the workspace or any child), with clean trees. A cell that touches nothing counts as "no commit". A cell that should leave no commit (an audit, a report) is added with `hive cell add ... --no-commit [--report FILE]`: the bee is told not to commit, and the cell is done when the bee reports done. Without `--report` the report goes to `.hive/reports/cell-<id>.md`.
- `hive status` and `hive cell list` show open cells (todo, running, blocked) and the cells finished in the last 24 hours, then `N older cells hidden, --all to show`; `--all`, `--status a,b`, `--since DUR` and `-n N` pick others.
- `hive read BEE --plain` prints the conversation text without icon glyphs, separator lines, prompt frame or status bar; `--last-message` prints only an omp bee's last finished answer.
- `hive bee add NAME ... --arg ARG` (repeatable) saves harness arguments as `args:`; `--thinking LEVEL` sets omp's thinking level (refused for agy, which takes `--arg --effort=LEVEL`).
- Change `hive.yaml` with commands instead of an editor: `hive bee set BEE model=M reserve=R`, `hive bee rm BEE [--comb]` (refused while the bee works, has running cells, or is another bee's reserve or a route target unless `--force`), `hive bee list`, `hive bee sync [BEE]` (restarts idle bees whose session runs another model than `hive.yaml`), `hive config get|set|unset KEY`, `hive config add|remove KEY VALUE` for lists, and `hive config answer add|list|rm` for `guards.auto_answers`. Keys are dotted (`guards.stall_min`) and checked against the schema; every change is validated, printed as a diff, and written atomically, keeping comments; `--dry-run` only prints the diff.
- Routes send a kind of cell to one bee: `hive config set routes.research researcher`, then `hive cell add T --kind research --text "..."` goes to `researcher`. `--to` wins over `--kind`; an unknown kind fails and lists the known ones. `hive config check` refuses a route to a bee that is not in `bees:` (a dormant bee is fine).
- `hive cell add ... --json` prints `{"id":N,"bee":"BEE"}` for scripts. `hive cell list` (and `hive status`) notes `waiting on cancelled #N` on a todo cell whose `--after` target is cancelled (`cell add` and `cell resume` warn about it), and shows a `BRANCH` column next to the commit of done cells: the bee's comb branch to merge.
- Bees without a comb already work in the real directories; `repos` makes hive check the children too.
- A child with no commit yet is left out of new combs (it prints a note). Child repos added later appear in combs created afterwards. A child of `repos:` that is a git repo inside an existing comb (cloned or worktreed there by hand) is checked too, from the cell's dispatch on.
- `hive cell done ID [--commit SHA|REPO:SHA]` closes a running or blocked cell by hand; cells waiting on it with `--after` then run. A cancelled cell never satisfies `--after`. `hive cell show ID` prints every field of a cell. A cell with `--after` on a cell of another comb bee starts with that cell's commits cherry-picked into its comb (`imported:` in `cell show`); on a conflict or a dirty comb the cell is blocked with a note naming the dependency, repo and files: fix the comb, then `hive cell resume ID`.
- An absolute path (or `~/...`) in `repos` adds an **external repo** that lives outside `repo`. A comb gives it a worktree next to the comb, at `<comb>--<name>`, on the comb branch; the cell prompt tells the bee that path. Its commits count for the cell, `hive status` shows them, and `hive rm BEE --comb` removes that worktree and branch too. A bee without a comb works in the external repo itself.
- `hive status` shows the newest commit among a bee's repos; a commit from a child or external repo is labelled `<name>: <sha> <subject>`. The queen row reads the main repo (`repo`) and its child repos, not the queen's current directory.
- `hive rm BEE --comb` removes every comb worktree from its owning repository and deletes that comb branch in each repo. It refuses dirty worktrees unless `--force` is set.
- `hive rm BEE` without `--comb` keeps the comb, and the next `hive spawn BEE` (or `hive up`) reuses the newest kept comb of that bee when it is clean and has a worktree on the comb branch for every child and external repo; it prints `hive: reusing comb DIR (branch B)`, or why it did not and makes a new one.
- A new comb has no gitignored files (for example `node_modules`). `combs.setup` in `hive.yaml`, a command or a list, runs once in each repo dir of a new comb before the bee starts, with `HIVE_MAIN_TREE` (that repo's main checkout) and `HIVE_COMB` set; a non-zero exit fails comb creation and shows the output. Node: `combs: {setup: '[ ! -d "$HIVE_MAIN_TREE/node_modules" ] || ln -s "$HIVE_MAIN_TREE/node_modules" node_modules'}`. A reused comb and `hive comb sync` do not run it again.
- `hive comb list` prints every comb of the project: directory, bee, branch, size on disk, commits not reachable from the main branch of each repo (`alpha:2`), and `live (BEE)` or `orphan` (no bee in the state records it, e.g. after `hive rm` or `hive down`). `hive comb gc` removes each orphan comb from every repo that owns part of it, only when all its commits are reachable from main (`main`, else `master`, else `origin/HEAD`, else the checked-out branch); otherwise it prints the commits at risk and keeps the comb. A comb with uncommitted changes is kept unless `--force`. `gc` also runs `git worktree prune` in every owning repo and deletes leftover comb branches (`hive/<bee>-<time>`) that nothing has checked out and main fully contains.
- A comb branch does not follow main. Before a cell starts on an idle comb bee, the keeper moves each repo of its comb that is behind main onto main, as `hive comb sync BEE` does (`comb_synced` event). When a repo cannot move (uncommitted changes, or commits main lacks), the keeper tells the queen once per bee and state with a `comb_behind` event that says why, before the cell starts on the older base; `hive cell add --require-fresh` blocks the cell instead. `hive status` prints `* BEE: <repo>: comb N commits behind main`. `hive comb sync BEE` moves each repo of the comb onto main when that repo holds no commit main lacks (by patch id, so cherry-picks count as merged) and its tree is clean; a detached HEAD moves to main's tip and stays detached. It prints one line per repo, moved or `blocked <repo>: <why>` (for a detached HEAD with unmerged commits: the commits at risk and the commands to keep or drop them); a blocked repo does not stop the others, and the exit code is non-zero only when a repo is blocked.
- Commits that a bee brings in from main during a cell (`git merge --ff-only main`) do not count toward the cell's one commit; the keeper counts only commits main does not reach, and never suggests `git reset --soft` over them.
- When a child repo leaves `repos:` or its worktree disappears from a bee's comb, the keeper drops it from that bee on its next pass with one `child_dropped` event instead of blocking the cell.

- The keeper merges its notices for the queen within `guards.digest_s` (default 20 s, `0` turns it off) into one message, one line each grouped by kind with counts, so a burst of finished cells wakes the queen once. `ask`, `blocked`, `exhausted` and `rogue_commit` notices go at once, with the lines already held.
- Queen watch: for an `omp` queen the keeper reads her session transcript from a stored offset and counts her tool calls since her last cell-protocol call (`hive cell`, `tell`, `keep`, ...) or real user turn. At the 6th it sends her one reminder to delegate with `hive cell add`, at the 21st it interrupts her (Escape) and sends one warning to stop and delegate (`guards.queen_watch`: `warm_after`, `burnt_after`, `mode: warn|log|off`, `burnt_action: interrupt|notify`). The messages hold only counters and bee names; `hive doctor` shows whether the watch is on.

## Limits

- Hard guards: `git push` is blocked in every worker bee's tab (`HIVE_PUSH_GUARD=1`; never blocks the human or the queen). For `lefthook` repos and combs, `hive guard install` writes `lefthook-local.yml` (excluded via `.git/info/exclude`) instead of overriding `core.hooksPath`, and `spawn` automatically installs the guard into every new or reused comb (failing closed and removing a new comb on error); for `husky`, plain, or hookless repos, `core.hooksPath` in bee tabs chains to any existing project hooks. A cell is done only when its comb is clean with exactly one new commit.
- Soft rules (the brief tells agents, nothing enforces them): stay inside the comb, never touch secrets, never deploy. Agents run with permissions skipped by default, so run hive on projects you trust agents with.
- Two bees that share one checkout see each other's dirty files. Give bees that commit their own comb (`comb: true`).
- After a swarm to a reserve bee, the reserve restarts the cell from the failed bee's last commit. Uncommitted work is lost. To go back to the first bee after its quota resets, run `hive revive BEE` (keeps its comb; any blocked cells stay blocked).
- After each finished cell, the keeper gates the bee until the queen runs `hive compact BEE`, `hive reset BEE`, or `hive keep BEE` (disable with `context_gate: false` in `hive.yaml`). `compact` and `reset` wait up to 15 s while the bee still reads `working` (it often does for a few seconds after it reports done), then fail with `must be idle or done` and exit non-zero. `keep` sends nothing to the pane, so it never waits: on a bee that still reads `working` it returns at once, and the keeper clears the gate at the bee's first idle tick, before any cell starts. The commands never prompt and work the same without a TTY (backgrounded or redirected); check the exit code, because a redirect hides the error text. Set a context policy once to skip the prompt: `context: keep|compact|reset|auto` on the bee in `hive.yaml`, `hive cell add ... --context keep|compact|reset|auto` for one cell (the cell wins), or `guards.context_default` for every bee without one; the keeper then runs it itself when the bee is idle and only logs a `gate_*` event. `auto` picks one from the bee's next queued cell once the bee is idle: `compact` when that cell has `--after` the finished cell or shares its title topic (the word before the first `:`) or spec directory, `keep` when the finished cell itself follows a cell of the same bee (mid-chain), `reset` when no cell is queued or the next one is unrelated; `hive cell show` prints the decision (`gate: auto -> compact because next cell #N depends on it`). Without any policy the queen decides, as before. If `model` in `hive.yaml` changed since the bee's pane started, `hive reset BEE` restarts its harness on the configured model (same comb and branch, or the shared tree for a bee without a comb) and prints `restarted BEE on model M (was M0)`; otherwise it prints `pane not restarted: ...` with the reason (the pane already runs that model, or hive has no launch record for it); `compact` and `keep` keep the old model and warn.
- Contract guards (`guards:` in `hive.yaml`, plus `hive cell add ... --verify CMD --allow GLOBS --deny GLOBS`) check scope (`allow`/`deny`), commit subject format, max added file size, secrets in added diff lines (reporting file and rule only; use `guards.secret_allow` for false positives in fixtures/docs), and an optional non-blocking `verify` command (run in the bee's comb root, or the repo root for comb-less bees; relative paths resolve against it) before a cell is marked `done`.
- Run guards watch bees while running and after `hive cell cancel ID`: cancel lock checks comb bees only (non-comb bees share the checkout with the queen/human) and emits `rogue_commit` + gates an idle comb bee (`hive keep BEE` to clear) if it commits while idle (no gate for commits in a blocked cell; `late_commit` FYI to the queen within 2 min after a cell finishes; `branch_moved` event only when the comb reflog shows just rebase/fast-forward/merge/reset, i.e. the queen integrated the branch); ask proxy watches `agent_status=blocked` for `guards.ask_after_s` (default 10s), pauses the cell timeout clock, tests `guards.auto_answers` rules in order (unless the screen matches the hard-coded safety list `(?i)permission|delete|force|credential|password|secret|token|api key|sudo|rm -rf`, or `max_per_cell` is reached; on match, sends `keys` or `text`, emits `ask_auto`, marks `answered_by=auto:<rule>`, and tells the queen one FYI line), and otherwise emits `ask_pending` once, shows `asking` in `hive status`, reminds once after `guards.ask_remind_min` (default 10m), lets you inspect with `hive ask list` / `hive ask show ID`, and lets the queen answer via `hive answer BEE (TEXT | --decision ID | --keys KEY...)`; `guards.busy` (default `agy` background-task footer; `omp` has no default, `[unverified: no omp busy indicator captured]`) skips nudges and freezes start grace while busy (`busy` event once per cell; depends on a screen pattern and can miss other harnesses); `guards.quiet_s` (default 30s) requires unchanged screen text before nudging; `guards.cell_timeout_min` (default 30, 0 = off; per cell `hive cell add --timeout MIN`) warns the queen at 80%, never blocks while the bee reads `working`, and blocks past the limit only when the bee is stalled (stall guard fired) or idle without a good commit; `hive cell resume ID` puts a blocked cell back to `running` on its live bee (or `todo` if it never dispatched) and resets the guard that blocked it; `guards.stall_min` (default 10) notifies once on unchanged screens (including bees stuck busy); offline `refs/remotes/*` snapshots detect bypassed pushes (`push_detected`) and block, counting only a ref whose reflog shows a push and that is the bee branch's own remote ref or now carries the cell's commits (the queen's fetch, pull or push of `origin/main` / `origin/HEAD` never blocks; a push to the branch a comb-less bee shares with the queen is a `push_unclear` warning, one message per cell when it stops running, never a block); hook integrity warns once if a repo guard disappears; and `hive up` / `hive bee add` / keeper warn once per bee (`shared_tree`, disable with `guards.shared_tree: false`) when bees without a comb share a repo or the queen's checkout.
- `hive cell cancel ID` does not stop a bee that is `working`: it prints a warning that the bee keeps running. `--stop` sends Escape to the bee's pane to interrupt it. A commit the bee still makes after such a cancel is a `cancelled_commit` event (queen told, no context gate), not `rogue_commit`.
- `--verify CMD` runs with `sh -c` in the bee's working directory at its `HEAD` once the bee is idle with one good commit and the other guards pass, so commits of earlier cells are in the tree, also those of `--after` cells of other bees, which the keeper cherry-picks into the comb at dispatch: make it test only what the cell changed. A failure or timeout nudges the bee with the last 20 output lines; after 2 reminders the cell is blocked. `hive cell show ID` prints the last verify result and output, and `hive cell done ID --commit SHA` closes a cell whose failure is not its own.
- hive does not remember answers the queen gave by hand; `hive reset BEE` clears the bee's context, so the bee may ask the same question again. Write such answers as `guards.auto_answers` rules; `hive config schema` shows an example.
- A bee without a comb triggers one `shared_tree` warning; it is not repeated for a bee already warned for. `bees.<bee>.shared_tree: false` silences it for one bee (for example a read-only bee).
- Slow cells and bee budgets: a running cell past `guards.slow_factor` (default 3) times the median duration of its bee's last 10 done cells gives the queen one `slow` notice (needs 5 done cells; never blocks). `budget: {cells_per_day: N, minutes_per_day: M}` on a bee caps its work per local day, counted from the cell start and end times hive records (no token usage): one notice at 80%, and at 100% its new cells stay `todo` with a `budget:` note until local midnight, `hive bee set BEE budget.cells_per_day=N`, or `hive cell resume ID`.
- The keeper runs one cell at a time per working tree (bees without a comb, or bees in the same comb): a cell waits with the note `waiting: tree shared with #N` and starts when `#N` finishes. `hive cell add --parallel` starts it anyway; the commit-count and scope checks are then off for it and for every cell running in that tree with it, and no bee is told to squash, amend or revert. Give each bee a comb to run cells in parallel with every check.
- `hive adopt` derives a valid project name from the directory when `--name` is not given (`2fa-workspace` becomes `p-2fa-workspace`) and prints it. In a pane that already runs `<project>-queen` while the project is not up, commands say `run: hive adopt`, not `run: hive up`.

## License

GPL-3.0-or-later. See [LICENSE](./LICENSE). Anyone can use, change and share hive; changed versions that are distributed must stay open under the same license.
