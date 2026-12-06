# hive — Shared Storyboard (Slides & 3-Minute Video)

Single source of truth for the Google Slides deck and the 180-second silent (on-screen text only) developer intro video.

---

## Palette & Type

Both builders (Google Slides and video) follow these tokens.

### Colors (Honey / Wax / Deep Brown)

| Token | Hex | Role |
|---|---|---|
| Wax Cream | `#FFF8EB` | Primary light slide/frame background |
| Warm Comb | `#F5E6C8` | Secondary card fill, subtle hex grid strokes |
| Honey Amber | `#E59A1D` | Primary accent, active hexagons, highlights |
| Deep Amber | `#C47A08` | Borders, active badges, motion trails |
| Deep Brown | `#2B1D0E` | Primary text, dark-mode title/closing background |
| Roast Brown | `#5C4024` | Secondary body text, subtitles, muted labels |
| Sage Leaf | `#3D7A4A` | `done` state, clean commit, push-guard pass |
| Rust Alert | `#B8432E` | `blocked` / exhausted state, `git push` block |

### Typography

- **Primary Sans Font (Google Slides & Video):** `Inter` (fallback: `Arial`)
- **Command / Code Snippets:** `JetBrains Mono` (fallback: `Roboto Mono`), used only inside terminal/CLI pills.

| Role | Size (Slides / 1080p Video) | Weight |
|---|---|---|
| Hero Title | `64 pt` | Bold (`700`) |
| Scene Heading | `40 pt` | Bold (`700`) |
| Big On-Screen Statement | `28–32 pt` | SemiBold (`600`) |
| Card / Hex Label | `18–20 pt` | Medium (`500`) |
| Caption / Badge | `14–16 pt` | Regular (`400`) |
| CLI Pill | `18 pt` | Regular (`400`) |

---

## Timing Summary (180 s Total)

| # | Scene | Window | Duration |
|---|---|---|---|
| 1 | Title | `0–6 s` | `6 s` |
| 2 | The Problem | `6–20 s` | `14 s` |
| 3 | The Idea | `20–36 s` | `16 s` |
| 4 | Twelve Words | `36–56 s` | `20 s` |
| 5 | One Cell, One Commit | `56–74 s` | `18 s` |
| 6 | Safe by Default | `74–90 s` | `16 s` |
| 7 | When a Bee Runs Dry | `90–108 s` | `18 s` |
| 8 | Walk Away | `108–124 s` | `16 s` |
| 9 | Meta-Workspaces | `124–138 s` | `14 s` |
| 10 | Under the Hood | `138–152 s` | `14 s` |
| 11 | Try It | `152–168 s` | `16 s` |
| 12 | Close | `168–180 s` | `12 s` |

---

## Scenes

### Scene 1 — `title`: hive
- **On-screen text (9 words):**
  **hive**
  One queen. Many bees. Every task ends in a commit.
- **Visual:**
  Deep Brown (`#2B1D0E`) background with a faint honeycomb lattice (`#5C4024` at 20% opacity). Seven interlocking hexagons sit center-left: one large Honey Amber (`#E59A1D`) queen hexagon surrounded by six Warm Comb (`#F5E6C8`) bee hexagons. At `1 s`, the queen hex pulses once (`#E59A1D` to `#C47A08`) and light ripples outward across the six outer hexagons.
- **Video:** `0–6 s` (`6 s`) — Transition: cross-dissolve (`0.5 s`) into Scene 2.
- **Slide:**
  - *Layout hint:* Dark hero title slide; cluster of 7 hexagons on the left, title and tagline aligned left on the right.
  - *Speaker notes:* Running one coding agent in a terminal is easy, but running five at once quickly turns into copy-paste chaos. hive is a single static Go binary that coordinates a fleet of coding agents inside Herdr tabs. You talk to one queen, and every unit of work lands as a clean git commit.

### Scene 2 — `problem`: The Problem
- **On-screen text (15 words):**
  **Five tabs. Five agents.**
  You are the router, the reviewer, and the babysitter.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. Five stacked rectangular terminal-tab cards in Warm Comb (`#F5E6C8`) with `#5C4024` borders jitter slightly out of alignment. Tiny Rust Alert (`#B8432E`) notification dots blink on three tabs at staggered intervals while a dashed cursor arrow darts frantically between them, failing to keep up.
- **Video:** `6–20 s` (`14 s`) — Transition: slide-up wipe (`0.5 s`) as the scattered tabs snap into a hex grid.
- **Slide:**
  - *Layout hint:* Split layout; chaotic overlapping tab cards on the left, two-line headline on the right.
  - *Speaker notes:* When you open multiple coding agents in separate tabs, every agent asks you questions, collides on the same working tree, and stops silently when it hits a quota wall. You end up spending your time switching tabs, checking `git status`, and reminding agents to commit. Instead of writing software, you become the human message bus between terminal windows.

### Scene 3 — `idea`: The Idea
- **On-screen text (16 words):**
  **One chat for you. Separate tabs for bees.**
  A background keeper checks every 3 seconds.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. A large Honey Amber (`#E59A1D`) hexagon labeled `queen` sits on the left. Three smaller Warm Comb (`#F5E6C8`) hexagons labeled `bee` sit on the right inside Herdr tab frames. A rotating Deep Amber (`#C47A08`) gear-hexagon labeled `keeper · 3 s` sits between them, sending crisp amber pulse lines from `queen` to each `bee`.
- **Video:** `20–36 s` (`16 s`) — Transition: zoom-out (`0.5 s`) revealing the full vocabulary grid.
- **Slide:**
  - *Layout hint:* Hub-and-spoke diagram; queen hex on left, keeper pulse in center, three bee tab cards on right.
  - *Speaker notes:* hive splits orchestration from execution by giving you a single chat with the queen. The queen queues small tasks while each bee works inside its own Herdr tab with its own harness. Meanwhile, a background keeper loops every 3 seconds to dispatch queued work and verify finished commits.

### Scene 4 — `twelve-words`: Twelve Words
- **On-screen text (14 words):**
  **Twelve words. One vocabulary.**
  queen · bee · comb · cell · reserve · dormant · swarm · forage · harvest · keeper · harness · hive
- **Visual:**
  Wax Cream (`#FFF8EB`) background. A 4×3 honeycomb grid of twelve hexagons in Warm Comb (`#F5E6C8`) with Deep Amber (`#C47A08`) outlines. Each hexagon illuminates in Honey Amber (`#E59A1D`) one by one in a wave (`0.8 s` per word), displaying its word in Deep Brown (`#2B1D0E`) bold type, then settles into a clean flat grid.
- **Video:** `36–56 s` (`20 s`) — Transition: center `cell` hexagon expands (`0.5 s`) into Scene 5.
- **Slide:**
  - *Layout hint:* 4×3 honeycomb grid of 12 labeled hexagons centered below a short top title.
  - *Speaker notes:* The entire system fits in twelve plain bee words, so there is no sprawling config language to memorize. A cell is one task, a comb is an isolated git worktree, and a harness is the underlying agent CLI such as `omp` or `agy`. Reserves, swarms, forage, and harvest handle quota failover and unattended runs using the exact same vocabulary.

### Scene 5 — `one-cell-one-commit`: One Cell, One Commit
- **On-screen text (17 words):**
  **One cell, one commit.**
  45 s grace. Up to 2 nudges. Clean tree or blocked.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. A horizontal pipeline of four hexagons connected by arrows: `todo` (`#F5E6C8`) → `running` (`#E59A1D`) → `verify` (`#C47A08`) → `done` (`#3D7A4A`). A small branch loop above `verify` shows `nudge 1/2` returning to `running`, and a downward branch shows `blocked` (`#B8432E`). A small git commit pill (`1 commit · clean`) lights up in Sage Leaf (`#3D7A4A`).
- **Video:** `56–74 s` (`18 s`) — Transition: horizontal slide left (`0.5 s`) into Scene 6.
- **Slide:**
  - *Layout hint:* Horizontal state-machine flow across the middle with three stat pills (`3 s tick`, `45 s grace`, `max 2 nudges`) along the bottom.
  - *Speaker notes:* When the keeper dispatches a cell, it records the bee's starting HEAD and waits a 45-second grace period before judging an idle screen. Once the bee finishes, the keeper verifies that the working tree is clean and holds exactly one new commit. If the tree is dirty or empty, the keeper nudges the bee up to two times before marking the cell blocked.

### Scene 6 — `safe-by-default`: Safe by Default
- **On-screen text (15 words):**
  **Bees never push. Combs never collide.**
  Isolated git worktrees and a pre-push guard hook.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. Two side-by-side panels: left shows two separate Warm Comb (`#F5E6C8`) hexagons (`bee-1`, `bee-2`) branching cleanly off `main` into independent worktree folders. Right shows a Deep Brown (`#2B1D0E`) terminal pill running `git push` hitting a Rust Alert (`#B8432E`) hexagonal shield labeled `pre-push hook: blocked`.
- **Video:** `74–90 s` (`16 s`) — Transition: cross-dissolve (`0.5 s`) into Scene 7.
- **Slide:**
  - *Layout hint:* Two-column comparison cards; isolated comb worktrees on the left, push-guard shield on the right.
  - *Speaker notes:* Bees that edit code run inside their own comb—an isolated git worktree and branch—so two bees never step on each other's uncommitted files. Every bee tab also inherits a git pre-push hook in its environment, ensuring an agent can never push a branch to a remote. You stay in complete control of what leaves your machine.

### Scene 7 — `swarm`: When a Bee Runs Dry
- **On-screen text (18 words):**
  **Quota hit? Swarm to a reserve.**
  Scans last 15 screen lines. Moves open cells to a dormant bee.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. Left hexagon (`bee · agy`) turns Rust Alert (`#B8432E`) as a 15-line screen card slides past with an error block highlighted. Three `cell` dots fly out along a curved Honey Amber (`#E59A1D`) arc into a previously dimmed hexagon (`reserve · omp · dormant`) that wakes up in `#E59A1D` on the same git branch. A small badge at bottom reads `hive revive` to clear `exhausted`.
- **Video:** `90–108 s` (`18 s`) — Transition: wipe right (`0.5 s`) into Scene 8.
- **Slide:**
  - *Layout hint:* Before/after failover diagram; exhausted bee on left, curved swarm arrow across center, waking dormant reserve on right.
  - *Speaker notes:* When an idle bee's last 15 screen lines match an out-of-quota message, the keeper marks it exhausted and triggers a swarm. Any open cells move automatically to a dormant reserve bee—often on a different harness—starting a new comb from the failed bee's last commit. When your quota resets later, `hive revive` clears the exhausted flag without losing the bee's comb.

### Scene 8 — `walk-away`: Walk Away
- **On-screen text (17 words):**
  **Forage decides. Harvest reports.**
  Reversible choices auto-decide and log. Irreversible ones wait for you.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. A split decision fork: `hive decide` enters a Honey Amber (`#E59A1D`) diamond-hex. Top path (`reversible + forage on`) stamps Sage Leaf (`#3D7A4A`) `decided: auto` and keeps bees moving. Bottom path (`irreversible`) pauses at `ask_human #N` (`#C47A08`). On the right, a `hive harvest` summary card unfolds with undo steps.
- **Video:** `108–124 s` (`16 s`) — Transition: slide-up (`0.5 s`) into Scene 9.
- **Slide:**
  - *Layout hint:* Decision-tree flow on the left (`reversible` vs `irreversible`), `hive harvest` summary card on the right.
  - *Speaker notes:* Instead of waking you up for every minor library choice, `hive decide` checks whether a decision is reversible while forage mode is enabled. Reversible choices auto-resolve with their undo instructions logged, while irreversible or high-impact choices wait for your answer. When you return to your desk, `hive harvest` summarizes every decision, event, and undo path in one view.

### Scene 9 — `meta-workspaces`: Meta-Workspaces
- **On-screen text (15 words):**
  **Multi-repo workspaces, one comb.**
  `repos: [auto]` tracks every child repo. One commit per touched repo.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. One outer Warm Comb (`#F5E6C8`) hexagon labeled `workspace` encloses three nested Honey Amber (`#E59A1D`) child hexagons (`web`, `api`, `docs`). Two child hexagons light up with Sage Leaf (`#3D7A4A`) `1 commit` badges while the untouched third stays neutral, showing per-repo verification.
- **Video:** `124–138 s` (`14 s`) — Transition: cross-dissolve (`0.5 s`) into Scene 10.
- **Slide:**
  - *Layout hint:* Nested hexagon diagram on the left (`workspace` containing child repos), two short bullet callouts on the right.
  - *Speaker notes:* Many real projects live in a parent workspace whose subdirectories are separate git repositories ignored by the parent. Setting `repos: [auto]` in `hive.yaml` creates matching worktrees for every child repo inside each bee's comb on the same branch name. When a cell finishes, the keeper verifies that every touched repo has exactly one clean commit.

### Scene 10 — `under-the-hood`: Under the Hood
- **On-screen text (17 words):**
  **No server. No database. Plain files.**
  One static Go binary. `state.json` under `flock` on `state.lock`.
- **Visual:**
  Wax Cream (`#FFF8EB`) background. Three clean file-pill cards in Warm Comb (`#F5E6C8`) with Deep Brown (`#2B1D0E`) monospace labels: `hive.yaml`, `state.json` (with a small lock badge `flock(state.lock)`), and `events.jsonl`. On the left, `hive` CLI and `keeper` daemon hexagons read and write `state.json` safely in alternating turns.
- **Video:** `138–152 s` (`14 s`) — Transition: slide left (`0.5 s`) into Scene 11.
- **Slide:**
  - *Layout hint:* Three-file architecture strip in the center with `CLI` and `keeper` processes flanking `state.json`.
  - *Speaker notes:* There is no background web server, no database daemon, and no proprietary cloud state to debug. The CLI and the keeper are independent processes that coordinate through a single `state.json` file protected by an exclusive `flock` on `state.lock` and atomic renames. Every event is appended to `events.jsonl`, so you can inspect the entire project state with `cat`.

### Scene 11 — `try-it`: Try It
- **On-screen text (15 words):**
  **Up in six commands.**
  `install` → `adopt` → `bee add` → `up` → `cell add` → `status`
- **Visual:**
  Deep Brown (`#2B1D0E`) terminal card centered on Wax Cream (`#FFF8EB`). Six lines type in sequentially (`~2 s` each), highlighted by a Honey Amber (`#E59A1D`) cursor:
  `curl ... | sh` · `hive adopt` · `hive bee add dev --harness omp --comb` · `hive up` · `hive cell add "..." --to dev` · `hive status`.
  A small Sage Leaf (`#3D7A4A`) status table appears at the bottom.
- **Video:** `152–168 s` (`16 s`) — Transition: fade to Deep Brown (`0.5 s`) into Scene 12.
- **Slide:**
  - *Layout hint:* Full-width terminal code block with six numbered command steps and a compact `hive status` preview below.
  - *Speaker notes:* Getting started takes less than a minute inside any existing Herdr session. Run `hive adopt` to turn your current session into the queen, add bees with `hive bee add`, and launch the fleet with `hive up`. From there, queue cells with `hive cell add` and watch progress anytime with `hive status`.

### Scene 12 — `close`: Close
- **On-screen text (18 words):**
  **hive** — `github.com/71zone/herdr-hive`
  GPL-3.0 · `omp` and `agy` · macOS and Linux with Herdr
- **Visual:**
  Deep Brown (`#2B1D0E`) background matching Scene 1. The seven-hexagon cluster returns on the left in Honey Amber (`#E59A1D`) and Warm Comb (`#F5E6C8`), gently breathing. On the right, `hive` appears in `64 pt` bold, followed by the repository URL in a `#F5E6C8` pill and three clean metadata badges (`GPL-3.0`, `omp & agy`, `macOS · Linux · Herdr`). Holds steady for the final `6 s`.
- **Video:** `168–180 s` (`12 s`) — Transition: hold to end (`0.5 s` fade to black at `180 s`).
- **Slide:**
  - *Layout hint:* Dark closing slide mirroring the title slide; hex cluster on the left, repo URL and platform badges on the right.
  - *Speaker notes:* hive is open source under GPL-3.0 and ships as a single static binary for macOS and Linux inside Herdr. It works out of the box with `omp` and `agy` harnesses and has zero runtime dependencies beyond git and Herdr. Check out the repository on GitHub, try it on a multi-task branch, and let the queen run the hive.
