---
type: Config Reference
title: hive.yaml
description: Every field of the project config file.
tags: [config, reference]
generated: { by: omp/claude-sonnet-5-5, at: 2026-12-07T00:00:00Z }
status: stable
resource: ../../../cmd/hive/schema/hive.schema.json
sources:
  - id: config
    resource: ../../../cmd/hive/config.go
---

The file sits at the project repo root. hive finds it by walking up from the current directory. Validation rules are in [config](../components/config.md). Editors can use the schema: `# yaml-language-server: $schema=https://raw.githubusercontent.com/71zone/herdr-hive/main/cmd/hive/schema/hive.schema.json`.

Change it with commands, not by hand: `hive bee add|rm|set` for bees and `hive config set|unset|add|remove|answer` for every other key. They check keys against the schema, validate the result, print the diff, and write atomically; see [editing hive.yaml](commands.md#editing-hiveyaml). `hive config get KEY` prints a value or its default.

# Top level

| Key | Required | Meaning |
|---|---|---|
| `version` | yes | Always `1`. |
| `project` | yes | Name. Used for the state directory, agent names and tab labels. |
| `repo` | yes | Absolute path (or `~/...`) of the project git repo. |
| `workspace` | no | Herdr workspace id. Default: `$HERDR_WORKSPACE_ID`. |
| `repos` | no | `[auto]`, relative child repo paths, and absolute (or `~/`) paths of external repos outside `repo`. See [meta-workspace](../concepts/meta-workspace.md). |
| `combs.root` | no | Where [combs](../concepts/comb.md) go. |
| `combs.base` | no | Git ref a new comb starts from. |
| `combs.setup` | no | Shell command, or list of commands, run once in each repo dir of a new comb before the bee starts, with `HIVE_MAIN_TREE` (that repo's main checkout) and `HIVE_COMB` set; a non-zero exit fails comb creation. Not run on reuse, `hive comb sync` or `hive reset`. See [comb setup](../concepts/comb.md#setup) for a Node example. |
| `queen` | yes | A bee spec without `comb`, `dormant`, `reserve`, `context`. |
| `bees` | no | Map of name to bee spec. |
| `routes` | no | Map of cell kind to bee: `hive cell add --kind KIND` sends the cell to `routes.KIND` (`--to` wins when both are given). Each kind is a name (`^[a-z][a-z0-9_-]{0,31}$`); each bee must be in `bees` (a dormant one is fine). Set one with `hive config set routes.research researcher`. |
| `cells.preamble` | no | File whose text `hive cell add` and a scheduled `--cell` job put before every cell's spec, a blank line between (the rules every bee shares). A relative path is relative to `repo`. Unset: `.hive/specs/_common.md` when it exists. A missing file fails `cell add` (a scheduled job adds no cell and logs `schedule_error`); `--no-preamble` leaves it out for one cell. |
| `queens.ignore` | no | Herdr agent names (each ends in `-queen`) of other hives' queens that `hive queens` and `hive tell --queens` skip. See [queen](../concepts/queen.md#other-queens). |
| `release.check` | no | Shell command `hive release` runs in step 3 (via `/bin/sh -c`). Unset: `/bin/sh scripts/check.sh` when the repo has that file; empty: no check. |
| `release.eval` | no | Also run `hive eval` in step 3 of `hive release` (default `false`). |
| `release.auto` | no | Let `hive release` push and merge (step 4 onward) without `--yes` (default `false`). |
| `release.timeout_min` | no | Minutes each wait of `hive release` may take: the push runs, the release PR, its merge, its runs and its assets (default 30, at least 1). |
| `quota` | no | Map of harness to extra out-of-quota regexes ([swarm](../concepts/swarm.md)). |
| `context_gate` | no | Pause a bee after each finished cell until `compact`, `reset`, or `keep` (default `true`). A bee's `context` policy applies even when this is `false`. |
| `guards` | no | Contract guards checked after a bee reports done (verify, scope, commit format, size, secrets). |

# Bee spec

| Key | Meaning |
|---|---|
| `harness` | `omp` or `agy`. Required. |
| `model` | Passed as `--model` when hive starts the harness. A change applies to a running bee at its next `hive reset BEE` (or `hive rm BEE` + `hive up`); `compact` and `keep` keep the old model. |
| `args` | Extra arguments, appended last (`hive bee add --arg`). An omp `--thinking` value must be one of `off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, `auto`; agy has no `--thinking` (its reasoning flag is `--effort`), so `--thinking` in an agy bee's args fails validation. |
| `permissions` | `yolo` (default) or `ask`. |
| `comb` | Give the bee its own worktree. |
| `dormant` | Do not start with `hive up`. |
| `reserve` | Bee that takes over on quota failure. |
| `verify` | Per-bee override for `guards.verify` (`""` disables it for this bee). |
| `shared_tree` | `false` turns off the shared_tree warning for this bee only, for example a read-only bee that shares the queen's checkout on purpose. `guards.shared_tree: false` turns it off for every bee. It does not change dispatch: cells of bees that share a tree run one at a time unless added with `--parallel`; give each bee a comb to run them in parallel with every check. |
| `context` | `keep`, `compact`, `reset` or `auto`: the keeper applies it itself after each cell once the bee is idle, with no prompt to the queen; `auto` picks one from the bee's next queued cell. Omit it to use `guards.context_default`, or to keep the prompt when that is unset. `hive cell add --context` overrides it for one cell. See [bee](../concepts/bee.md#context-gate). |
| `budget` | Daily cap on this bee's work: `{cells_per_day: N, minutes_per_day: M}` (either may be left out; `0` is no limit). Counted per local calendar day from the cell start and end times hive records, never provider token usage: cells dispatched today, and minutes the bee's cells ran today (a running cell up to now, a done or cancelled cell up to when it finished; a blocked cell counts once it is done or cancelled). At 80% of a limit the queen gets one `budget_notice`. At 100% the keeper keeps the bee's new cells `todo` with a note starting `budget:` (one `budget_held` event per cell, one notice to the queen per bee) until local midnight, until the budget is raised (`hive bee set BEE budget.cells_per_day=N`), or until `hive cell resume ID` starts one cell anyway. A running cell is never stopped. Not allowed on the queen. |

# Guards

Every guard is deterministic and runs after the one-commit, clean-tree check passes. A violation nudges the bee (telling it to `git commit --amend` when the commit must change), at most twice, then marks the cell `blocked`.

| Key | Default | Meaning |
|---|---|---|
| `guards.verify` | `""` | Shell command run asynchronously in the bee checkout. |
| `guards.verify_timeout_s` | `300` | Timeout in seconds for `verify` and `--when` commands, including every process they start. |
| `guards.allow` | `[]` | Default allowed globs for changed files. |
| `guards.deny` | `["hive.yaml", "lefthook-local.*", ".husky/**"]` | Denied globs (`[]` disables). |
| `guards.commit_format` | `^(feat|fix|docs|chore|refactor|test|perf|build|ci|style)(\([^)]+\))?!?: [a-z]` | Subject regexp, max 72 chars (`""` disables). |
| `guards.max_file_mb` | `5` | Max size in MB for added files (`0` disables). |
| `guards.secrets` | `true` | Scan added lines for private keys, AWS/GitHub/Slack tokens, and `.env` files. Reports name only file and rule, never matched text. |
| `guards.secret_allow` | `[]` | Globs of paths skipped by the secret scanner. |
| `guards.cell_timeout_min` | `30` | Minutes a cell may run (tells queen once at 80%; `0` disables; `hive cell add --timeout MIN` overrides it per cell). Past the limit the cell is `blocked` only when the bee is stalled (stall guard fired, see `stall_min`) or idle without a good commit; a `working` bee keeps its cell. |
| `guards.stall_min` | `10` | Minutes of unchanged screen text before a `stall` event; the queen is told once per cell (`0` disables; never blocks). |
| `guards.slow_factor` | `3` | Tell the queen once per cell (`slow` event) when a running cell has run this many times the median duration (dispatch to done) of its bee's last 10 done cells. Needs at least 5 done cells of that bee; never blocks (`0` disables). It catches a cell that is slow for its bee while the screen still changes, which `stall_min` and a fixed `cell_timeout_min` miss. |
| `guards.busy` | `agy: ["(?i)\\b\\d+ task\\(s\\)"]` | Per-harness regexes matched against the last 15 screen lines (after code-fence/quote filtering) to skip nudges and freeze the start grace while a background task runs (`busy` event emitted once per cell). `omp` has no default (`[unverified: no omp busy indicator captured]`). Busy detection depends on a screen pattern and can miss other harnesses. |
| `guards.quiet_s` | `30` | Seconds of unchanged screen text required before sending a nudge (`0` disables). |
| `guards.ask_after_s` | `10` | Seconds a bee must stay `agent_status=blocked` before emitting `ask_pending` and notifying the queen (`0` triggers immediately). |
| `guards.ask_remind_min` | `10` | Minutes before sending one desktop reminder if a bee question stays unanswered (`0` disables). |
| `guards.shared_tree` | `true` | Warn once per bee when non-comb bees share a checkout (`false` disables; `bees.<bee>.shared_tree: false` disables it for one bee). The keeper runs one cell at a time per working tree either way. |
| `guards.auto_answers` | `[]` | Ordered list of `{name, harness?, match, keys \| text, max_per_cell?}` rules tested against a pending question's saved screen before notifying the queen (`max_per_cell` defaults to `2`). Manage them with `hive config answer add|list|rm`. |
| `guards.legacy_dir` | on after `hive migrate orca`, else off | Reject bee writes into `.orca/`: a file there that changed after dispatch gives a `legacy_dir` reminder naming `$HIVE_DIR` (a nudge; blocks after 2). It is on when `.orca/MOVED.md` exists. `false` turns it off; `true` turns it on before a migration. See [hive dir](../concepts/hive-dir.md). |
| `guards.digest_s` | `20` | Seconds the keeper merges its notices for the queen (cell done, `comb_behind`, gate, signal, ...) into one message, one line each grouped by kind with counts (`0` sends each at once). `ask`, `asking`, `blocked`, `exhausted` and `rogue_commit` go at once, with the lines already held. See [keeper](../concepts/keeper.md). |
| `guards.notices` | `queue` | How notices reach an `omp` queen. `queue`: the keeper writes them to the [notice queue](../concepts/queen.md#notice-queue) and the hive omp extension delivers them; when the extension does not read, they are typed into her chat. `prompt`: always typed (`herdr agent prompt`). Other queen harnesses are always prompted. |
| `guards.notice_quiet_s` | `60` | Seconds without a keypress, a message or a finished turn before a queued notice that needs action starts a turn (`0`: as soon as the queen is idle). |
| `guards.queen_watch` | `{warm_after: 5, burnt_after: 20, mode: warn, burnt_action: interrupt}` | Queen watch for an `omp` queen: the keeper reads her session transcript (`agent_session.value` of `herdr agent list`) from a stored byte offset and counts her tool calls since her last cell-protocol call (a bash command with `hive cell`, `tell`, `answer`, `keep`, `compact`, `reset`, `comb`, `signal`, `every`, `at`, `schedule` or `release`) or real user turn; `wait`, `todo`, `retain`, `recall` and `reflect` neither count nor reset. At call `warm_after + 1` she gets one reminder of the cell protocol, at `burnt_after + 1` one warning to stop and delegate, after an Escape with `burnt_action: interrupt` (`notify` only warns; no Escape while a tool call of hers is running). Each level fires once per streak and at most once per 5 minutes; `0` turns a level off. `mode: log` writes only a `queen_watch` event; `off` reads nothing. `automation_prefixes` adds prefixes of user messages that are automation, not a user turn (`[hive`, `[issue-ping]` and `[sched` always are). See [queen](../concepts/queen.md#queen-watch). |
| `guards.context_default` | unset | Context policy (`keep`, `compact`, `reset` or `auto`) after each cell of a bee whose cell (`--context`) and bee spec (`context`) set none. Unset, the queen decides, as before. `auto` compacts before a next cell that has `--after` the finished cell or shares its title topic or spec directory, keeps mid-chain, and resets when no cell is queued or the next one is unrelated; `hive cell show` prints the reason. See [bee](../concepts/bee.md#context-gate). |
| `guards.bee_commands` | `deny` | `deny` refuses the queen's commands (every hive command that writes or controls) in a bee session; `allow` lets bees run them. Read from the hive.yaml of the hive that started the bee; a file that cannot be read counts as `deny`. It stops mistakes and is not a security boundary. See [bee command guard](../concepts/bee-commands.md). |
| `guards.schedule_max_per_hour` | `6` | Most messages or cells one `hive every` / `hive at` job sends in any hour (at least `1`). A fire beyond it is dropped, with one `schedule_capped` event per hour. See [schedule](../concepts/schedule.md). |

> **Safety list:** Auto-answer rules never fire when the saved screen matches `(?i)permission|delete|force|credential|password|secret|token|api key|sudo|rm -rf`. Those questions always go to the queen. If no rule matches, `max_per_cell` is reached, or sending the answer fails to release the bee within 15s, the question stays pending for the queen.

Example `guards.auto_answers` rule for an `omp` quota-reserve fallback prompt (`[unverified: omp reserve prompt not captured]`):

```yaml
guards:
  auto_answers:
    - name: omp-reserve-fallback
      harness: omp
      match: "(?i)usage reserve.*fallback"
      keys: ["Enter"]
      max_per_cell: 2
```

hive does not remember the queen's answers. `hive reset BEE` clears the bee's context, so a question the queen answered by hand (for example a skill asking for a project preference) comes back in the next cell. Write the answer as a rule; `hive config schema` shows this example under `auto_answers`:

```yaml
guards:
  auto_answers:
    - name: skill-preference
      harness: omp
      match: "(?i)run the review during or after"   # a phrase from the question's screen
      text: "After"                                  # sent through the harness ask sequence
      max_per_cell: 1
```

Use `text` for a typed answer and `keys` (for example `["Down", "Enter"]`) for a menu. Questions that match the safety list still go to the queen.

> **False-positive risk:** Regex-based secret scanning can match test fixtures, documentation examples, or synthetic keys. Add fixture paths to `guards.secret_allow` or set `guards.secrets: false` if needed.

Run guards are also active by default in the keeper:
- **Cancel lock**: cancelling a running cell (`hive cell cancel`) or finishing a cell records `HEAD`; for comb bees only (non-comb bees share the checkout with the queen and human, so `HEAD` moves there are skipped), if an idle comb bee moves `HEAD` later, `rogue_commit` is emitted, the queen is told once, and the bee's context gate is set to `pending` until `hive keep BEE`. Four moves are not rogue:
  - The bee has a blocked cell: it is still inside that cell, so the keeper only refreshes the recorded `HEAD`.
  - The bee's running cell was cancelled while it was `working` (`hive cell cancel ID --keep-running`, or a bee that did not stop): `cancelled_commit` is emitted and the queen is told once; the commit belongs to no cell, so keep or drop it before the next cell. No context gate. The next dispatch to the bee ends this.
  - The move comes within 2 min after the bee's cell finished: `late_commit` is emitted and the queen gets one FYI line (check the cell commit before you merge it). No context gate.
  - The comb's branch reflog since the recorded `HEAD` holds only `rebase`, `merge` (fast-forward), `pull`, `reset`, `branch` or `fetch` entries, so no commit was made in the comb (the queen integrated the bee branch): `branch_moved` is emitted and the lock moves to the new `HEAD`. No queen notice, no context gate. Any `commit` (or unknown) entry in that range still counts as `rogue_commit`.
- **Push detection & hook integrity**: `refs/remotes/*` are snapshotted at dispatch (offline `git for-each-ref`, no network) and compared while working and on done. Remote-tracking refs are shared by every worktree, so the queen's `git fetch`, `git pull` or `git push` in the main tree moves them too. A moved or created ref counts only for what the bee can cause: the ref's reflog (local, offline) must show a push (`update by push`), not only fetch or pull updates, and the ref must be `refs/remotes/<remote>/<bee-branch>` (the branch checked out where the bee works) or carry commits made since the cell's base. `refs/remotes/<remote>/HEAD` never counts. For a bee with its own comb such a ref emits `push_detected` and blocks the cell; when the reflog is empty (reflogs off) the bee branch's ref or the cell's commits still count. A bee without a comb shares its branch with the queen, so the keeper cannot tell who pushed: it emits a `push_unclear` event once per (repo, ref, sha) and does not block; a push whose commit the cell's base already reaches (for example the queen pushing her earlier commits from the same checkout) is ignored. The queen gets one `push_unclear` message per cell, listing every repo and push, when the cell stops running. A `--no-commit` cell gets no push detection at all. Moves that do not block are taken into the snapshot, so each is judged once. Missing push guards (`hive guard status`) tell the queen once. For a bee without a comb whose commits hive records ([a checkout the bee shares](../concepts/cell.md#a-checkout-the-bee-shares)), a push that holds none of them is nothing.
- **Shared-tree warning**: `hive up`, `hive bee add`, and the keeper warn once per bee (persisted in state, emitting one `shared_tree` event to the queen) if two bees without a comb share a repo or a bee without a comb shares the queen's checkout. Later `hive up` runs and keeper starts do not repeat it for a bee already warned for; `hive bee add BEE` repeats it only for the bee it adds. The mark stays when the bee leaves the state (`hive rm`, `hive down`), so starting it again says nothing new; it is dropped when the bee gets a comb. Set `bees.<bee>.shared_tree: false` to silence one bee (a read-only bee), or `guards.shared_tree: false` to disable it. The warning is only a warning: whatever it says, the keeper runs one cell at a time per working tree, and `hive cell add --parallel` opts a cell out (see [shared tree](../concepts/cell.md#shared-tree)).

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
  researcher:
    harness: omp
routes:
  research: researcher
  browser: researcher
```
