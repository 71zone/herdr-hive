package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

//go:embed schema/hive.schema.json
var schemaJSON string

//go:embed brief.md
var briefText string

const usage = `hive: run a hive of coding agents in Herdr

Usage: hive <command> [flags]

Setup (from a running agent session):
  adopt [--name P] [--repo DIR]   make this session the queen; creates hive.yaml if missing
  bee add NAME --harness omp|agy [--model M] [--permissions yolo|ask] [--comb] [--dormant] [--reserve BEE]
          [--arg ARG]... [--thinking LEVEL] [--dry-run]
                         add or replace one bee in hive.yaml (validated before it is written);
                         --arg: one harness arg, repeatable (saved as args:); --thinking: omp thinking level
                         (off|minimal|low|medium|high|xhigh|max|auto), refused for agy
  bee rm NAME [--comb] [--force] [--dry-run]
                         remove a bee from hive.yaml and close its pane (like hive rm; --comb removes its comb);
                         refused while it works or has running cells, and while another bee names it as
                         reserve unless --force (which clears that reserve)
  bee rename OLD NEW [--dry-run]
                         rename a bee in hive.yaml (its entry, reserves and routes) and in the state, so its cells,
                         schedules and history follow; its comb keeps its directory and branch, and the session of
                         an idle bee keeps running; refused while the bee works or has a running cell
  bee list [--json]      every bee: name, harness, model, comb, reserve, dormant, context, state; a line under the
                         table for each bee whose session runs another model than hive.yaml (json: running_model)
  bee sync [BEE]         compare the model each bee's session runs (omp transcript, else the launch flag) with
                         hive.yaml and restart idle bees on the configured model, or into the comb hive.yaml
                         now gives them; working bees and the queen are reported, not touched
  bee set NAME KEY=VALUE... [--dry-run]
                         change bee keys (model, reserve, dormant, context, permissions, comb, args, thinking,
                         verify, shared_tree, budget, harness); KEY= removes the key; args takes [a, b] or a,b;
                         thinking=LEVEL sets omp --thinking in args; budget.cells_per_day=N sets one budget
                         key, budget={cells_per_day: N, minutes_per_day: M} sets both
  skill install [--to omp|claude|DIR]   install the herdr-hive skill so agents learn this flow; omp: also the
                         notice extension ~/.omp/agent/extensions/hive-notices.ts
  skill print            print the skill

Bees:
  up [--keeper-only]     start the queen, every bee that is not dormant, and the keeper; --keeper-only
                         starts only the keeper, opens no tab and names the bees that have cells to run
  spawn BEE              start one bee (also dormant bees); no-op if it is alive
  revive BEE             clear an exhausted bee's quota flag (blocked cells stay blocked until hive cell resume)
  compact BEE            compact an idle bee's context and clear its context gate
  reset BEE              start a fresh session for an idle bee (keeps comb) and clear its gate; for omp, it
                         checks the model the new session runs and restarts the pane when it is not hive.yaml's
  keep BEE               leave an idle bee's context as-is and clear its context gate
  status [--all] [--status S,S] [--since DUR] [-n N]
                         bees (agent state, branch, newest commit across its repos, dirty files) and cells;
                         cells: todo, running, blocked, and done or cancelled in the last 24h (--since);
                         --all: every cell; --status: only these statuses; -n: only the last N
  tell BEE TEXT...       send a prompt to a bee
  stop BEE               send Escape to a working bee without changing its cell
  tell --queens [--dry-run] TEXT...
                         send a prompt to the queen of every other hive in herdr (agents named *-queen, not
                         this hive's queen, not queens.ignore); one line per queen: queued (its notice queue,
                         see inbox), prompted, not found or error; --dry-run: list the targets and send nothing
  tell --queens --collect [ID]
                         print the answers to a broadcast, per queen (the latest one without ID)
  reply ID TEXT...       answer a broadcast of another queen (her message names the ID)
  inbox [--json]         the notices that wait for the queen (queued, not typed: omp queens with the hive
                         extension, guards.notices), and whether that extension is reading
  queens [--json]        the queens of other hives in herdr: name, pane, state, cwd base name
  answer BEE (TEXT | --decision ID | --keys KEY...)
                         answer a bee's pending question (status asking)
  ask list               list pending and recent bee questions
  ask show ID            print the full saved screen of a bee question
  read BEE [-n N] [--plain | --last-message]
                         print a bee's recent output; --plain: conversation text only (no icon glyphs,
                         separator lines, prompt frame or status bar); --last-message: the bee's last
                         finished answer (omp bees)
  rm BEE                 close a bee's tab and forget it (--comb also removes its comb; else the next spawn reuses it;
                         --force: also a comb with uncommitted changes, unmerged commits or gitignored files of its own)
  down                   close every bee tab and forget the bees (combs and cells are kept)
  comb list              every comb: dir, bee, branch, size, commits not on main per repo, live or orphan
  comb gc [--force]      remove orphan combs whose commits are all on main (--force: also with uncommitted changes
                         or gitignored files of their own), prune worktrees and delete leftover comb branches in every owning repo
  comb sync BEE          move each repo of the bee's comb onto main when it holds no unmerged commit
                         (cherry-picks and squashes count) and the trees are clean; else print what blocks it

Cells:
  cell add TITLE (--to BEE | --kind KIND) [--spec FILE|NAME | --text TEXT|-] [--no-preamble] [--after ID]... [--verify CMD] [--allow GLOBS] [--deny GLOBS] [--timeout MIN] [--no-commit [--report FILE]] [--context keep|compact|reset|auto] [--parallel] [--require-fresh] [--json]
                         --spec NAME: a bare name that is not a file is read from .hive/specs/NAME (or NAME.md)
                         --text: the spec given inline (- reads it from stdin); not with --spec
                         --kind: the bee is routes.KIND of hive.yaml (--to wins when both are given)
                         the file cells.preamble names (default .hive/specs/_common.md, when it exists) goes before
                         the spec; --no-preamble leaves it out. cell show prints the final spec
                         --commit-repo PATH: the cell may also commit in a git repo outside repos:.
                         --no-commit: the cell makes no commit (audit, report); done when the bee is idle and has
                         written its report: .hive/reports/cell-<id>.md unless --report FILE
                         --context: compact, reset or keep the bee after the cell without asking the queen; auto picks
                         one from the bee's next queued cell (cell show prints the reason)
                         --json: print {"id":N,"bee":"BEE"}
                         --parallel: start even while a cell of another bee runs in the same working tree (by default
                         the keeper holds it: cell list shows "waiting: tree shared with #N"); the commit-count and
                         scope checks are then off for this cell and for every cell running in that tree with it
                         --require-fresh: before a cell starts, the keeper moves an idle bee's clean comb onto main
                         (as hive comb sync); when a repo cannot move (uncommitted changes, commits main lacks) the
                         cell is blocked instead of starting on the older base (without the flag: one comb_behind notice)
                         --verify CMD: once the bee is idle with one good commit and the guards pass, sh -c CMD runs
                         in the bee's working directory (its comb root, or the repo for a comb-less bee) at its HEAD,
                         so earlier cells' commits are in the tree: test only what the cell changed. A failure or
                         timeout (guards.verify_timeout_s) nudges the bee with the last 20 output lines; after 2
                         reminders the cell is blocked. cell show prints the last verify result and output;
                         cell done ID --commit SHA closes a cell whose failure is not its own
  cell cancel ID [--note TEXT] [--keep-running | --stop]
                         send Escape to a running cell's working bee unless --keep-running;
                         --stop is the default and can retry an interrupt after cancellation
  cell pause ID          hold a running cell: it stays running, not done, and the keeper sends its bee nothing;
                         use it before you ask a bee to pause (hive stop BEE holds the cell until the bee works again)
  cell resume ID         unblock a blocked cell: back to running on its live bee (todo if never dispatched);
                         or release a paused or stopped cell; the keeper sends the text again to a new session of the bee; a todo cell held by its bee's daily budget starts anyway
  cell done ID [--commit SHA|REPO:SHA]
                         close a running or blocked cell as done by hand; cells --after it then run
  cell show ID           print every field of one cell
  cell list [--all] [--status S,S] [--since DUR] [-n N]
                         the cells hive status shows, with the same filter flags
  keeper                 foreground loop: dispatch cells, check commits, remind or block
  eval [--tag T] [--case NAME] [--list] [--json]
                         run the deterministic scenario eval suite against the keeper
  eval --capture BEE [--state S] [-n LINES]
                         save a sanitized screen fixture under cmd/hive/eval/screens/
  eval grade --self-check [--case NAME] [--json]
                         grade fixture good.patch and bad.patch in temp repos
  eval real --bee-harness omp|agy [--model M] [--cases a,b] [--trials K] [--adaptive] [--yes] [--dry-run] [--out FILE]
                         run real bees on fixture cases and grade outcomes (uses agent quota)
  eval compare A.json B.json [--json]
                         paired comparison with fixed-seed 95% bootstrap CI
  eval plan EXPERIMENT [--json]
                         print experiment run matrix and cost estimate without running bees
  eval run EXPERIMENT [--yes] [--dry-run] [--out-dir DIR] [--trials K] [--values a,b] [--cases a,b] [--max-runs N]
                         run a gate_policy experiment chain on real bees (uses agent quota)

Schedules (the keeper runs them; jobs live in state and survive a keeper restart):
  every DUR [--when CMD] (--tell queen|BEE TEXT | --cell TITLE --to BEE [--spec FILE|NAME])
                         repeat every DUR (minimum 1m), first after DUR; a repeat more than 2 min late (keeper
                         down) skips to its next time, never backfills. --when CMD: sh -c CMD runs at each fire (in
                         this directory); it sends only on exit 0 and, when CMD prints output, only when the output
                         differs from the last sent (it is appended to the message); otherwise nothing is sent.
                         --tell: the message is held until the target is idle (a bee: also no running cell) and
                         merged with its other held fires; --cell: add that cell instead (not while the last cell
                         it added is still open). guards.schedule_max_per_hour (default 6) caps each job.
                         Prefer this to polling in a session: a silent check costs no tokens
  at (WHEN | --cron "m h dom mon dow") [--when CMD] (--tell queen|BEE TEXT | --cell TITLE --to BEE [--spec FILE|NAME])
                         WHEN: +DUR or an RFC 3339 time; fires once, also when the keeper was down at that time
                         (once on start). --cron: repeat at the cron times in local time (*, N, N-M, */S, N-M/S,
                         lists; no names), like every for missed times
  schedule list [--json] every job: schedule, next time, target, state (waiting, checking, held, paused)
  schedule rm ID         remove a job
  schedule pause ID      stop a job and drop its held message; schedule resume ID starts it again

Shared dir (.hive/ at the project root; $HIVE_DIR in every bee tab):
  log add TEXT           append "- <UTC time> <bee or queen>: TEXT" to .hive/log.md
  signal send TEXT       write .hive/signals/<UTC time>-<bee>.md; the keeper tells the queen in one line
  migrate orca [--dry-run]
                         move .orca/ into .hive/ (log.md, specs, signals, out, logs; research and archive under out/),
                         keep mtimes, never overwrite (a taken name gets a .orca suffix), leave .orca/MOVED.md, and
                         list the files that still mention .orca; .orca/state.json stays

Decisions:
  decide "Q" --options a,b --recommend a --reason WHY (--reversible --undo HOW | --irreversible) [--high-impact]
                         prints "decided: X" or "ask_human #N"
  answer ID CHOICE [--note TEXT]
  forage on|off|status
  harvest [--since last|all|DURATION] [--peek]
  stats [--json] [--since DURATION] [--bee B]
  report [--since DUR|last-week|all] [--md|--json]
                         plain markdown report (default: the last 7 days): cells done, blocked and cancelled per
                         bee, median cell minutes and commits; git tags made in the window when readable; open
                         signals; blocked cells with notes. Paths outside the project are cut to their base name.
                         As a scheduled job: hive every 168h --when "hive report > .hive/reports/weekly.md"
                         --tell queen "weekly report: .hive/reports/weekly.md"
  brief                  print the queen briefing
  help [COMMAND]         print this usage, or one command's usage (also: hive COMMAND --help)

Maintenance:
  update [--check] [--force]   replace this binary with the latest GitHub release (checksum verified)
  version                print the version
  release [--pick SHA...] [--cell ID...] [--subject [SHA=]"type: text"]... [--close N...] [--repo DIR]
          [--pr N] [--from STEP] [--dry-run] [--yes]
                         ship commits of a release-please repo, one printed step at a time, stopping at the first
                         failure with the command that resumes it (--from): 1 fast-forward main to origin/main;
                         2 cherry-pick the commits (--cell: a done cell's commit), each subject conventional or rewritten
                         with --subject; 3 release.check (default: scripts/check.sh if present, via /bin/sh) and
                         hive eval with release.eval; 4 git push; 5 wait for the push runs to end green;
                         6 merge the release-please PR (--squash) and wait for its release assets; 7 for hive
                         itself: hive update, restart the keeper, reinstall the skill; 8 --close: comment
                         "Released in hive vX" and close. Steps 4 on need --yes (or release.auto: true);
                         never force-pushes or skips hooks; 3 and 4 need a clean main, and 4 pushes only a
                         checked HEAD; --dry-run prints the plan only
  doctor [--fix] [--json]
                         check the hive: config, keeper, bee panes, model drift, combs (orphan, dirty, behind main),
                         cells on missing bees, push guard, installed skill, newer release; one line per finding
                         with its severity and the command that fixes it; exit 1 when an error is left;
                         --fix: apply only the safe fixes (start the keeper, reinstall a stale skill, comb gc of
                         clean fully merged orphan combs, restart idle bees on the hive.yaml model) and list
                         what it did

Config:
  config check           validate hive.yaml
  config schema          print the JSON schema of hive.yaml
  config path            print the path of hive.yaml
  config get KEY [--json]
                         print one dotted key (guards.stall_min); its default when hive.yaml does not set it
  config list [--json]   every key hive.yaml sets, one "key = value" per line
  config set KEY VALUE [--dry-run]
  config unset KEY [--dry-run]
  config add KEY VALUE [--dry-run]
  config remove KEY VALUE [--dry-run]
                         change hive.yaml: keys are checked against the schema (an unknown key names the
                         closest one), the result is validated, the diff printed, and hive.yaml is replaced
                         atomically; on any error it stays byte-identical. add/remove: one value of a list
                         (repos, guards.deny, ...); a list that is not set starts from its default
  config answer add --match REGEX (--keys K,K | --text TEXT) [--name ID] [--harness omp|agy] [--max-per-cell N]
  config answer list [--json]
  config answer rm ID [--dry-run]
                         manage guards.auto_answers rules (ID: the rule name; default answer-N); add and rm
                         take --dry-run
  guard status           show push guard status per repo and comb
  guard install          install push guard for lefthook repos and combs
  guard uninstall        remove hive push guard from repo hooks

Flags:
  -c, --config FILE      hive.yaml (default: $HIVE_CONFIG, else the nearest one above the current directory)
  -p, --project NAME     use the config saved by hive up

In a bee tab the commands that write or control are refused: they are the queen's (guards.bee_commands: deny|allow).
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	if len(args) > 0 && isHelpFlag(args[0]) {
		fmt.Print(commandHelp(cmd))
		return
	}
	if msg := refuseBee(os.Args[1:]); msg != "" {
		if asksHelp(args) {
			fmt.Print(commandHelp(cmd))
			return
		}
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
	var err error
	switch cmd {
	case "update":
		err = cmdUpdate(args)
	case "version", "--version", "-v":
		fmt.Println("hive", version)
	case "adopt":
		err = cmdAdopt(args)
	case "bee":
		err = cmdBee(args)
	case "skill":
		err = cmdSkill(args)
	case "up":
		err = cmdUp(args)
	case "spawn":
		err = cmdSpawn(args)
	case "revive":
		err = cmdRevive(args)
	case "compact", "reset", "keep":
		err = cmdContextGate(cmd, args)
	case "status":
		err = cmdStatus(args)
	case "tell":
		err = realIO().tell(args)
	case "stop":
		err = realIO().stop(args)
	case "reply":
		err = cmdReply(args)
	case "queens":
		err = cmdQueens(args)
	case "inbox":
		err = cmdInbox(args)
	case "read":
		err = cmdRead(args)
	case "rm":
		err = cmdRm(args)
	case "down":
		err = cmdDown(args)
	case "comb":
		err = cmdComb(args)
	case "cell":
		err = cmdCell(args)
	case "log":
		err = cmdLog(args)
	case "signal":
		err = cmdSignal(args)
	case "migrate":
		err = cmdMigrate(args)
	case "decide":
		err = cmdDecide(args)
	case "answer":
		err = cmdAnswer(args)
	case "ask":
		err = cmdAsk(args)
	case "forage":
		err = cmdForage(args)
	case "harvest":
		err = cmdHarvest(args)
	case "stats":
		err = cmdStats(args)
	case "report":
		err = cmdReport(args)
	case "brief":
		fmt.Print(briefText)
	case "keeper":
		err = cmdRun(args)
	case "every":
		err = cmdEvery(args)
	case "at":
		err = cmdAt(args)
	case "schedule":
		err = cmdSchedule(args)
	case "eval":
		err = cmdEval(args)
	case "config":
		err = cmdConfig(args)
	case "guard":
		err = cmdGuard(args)
	case "doctor":
		err = cmdDoctor(args)
	case "release":
		err = cmdRelease(args)
	case "help", "-h", "--help":
		if len(args) > 0 {
			fmt.Print(commandHelp(args[0]))
		} else {
			fmt.Print(usage)
		}
	default:
		fmt.Fprintf(os.Stderr, "hive: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if errors.Is(err, flag.ErrHelp) {
		fmt.Print(commandHelp(cmd))
		return
	}
	var fe flagError
	if errors.As(err, &fe) {
		fmt.Fprintf(os.Stderr, "hive: %v\n\n%s", err, commandHelp(cmd))
		os.Exit(2)
	}
	if err != nil {
		err = notUpHint(realHost{}, os.Getenv("HERDR_PANE_ID"), err)
		fmt.Fprintln(os.Stderr, "hive:", err)
		os.Exit(1)
	}
}

func isHelpFlag(a string) bool {
	return a == "-h" || a == "--help" || a == "-help"
}

// commandHelp returns the usage lines of one command (with their indented
// continuation lines) and the common flags; the full usage when the command
// is not listed.
func commandHelp(cmd string) string {
	var b strings.Builder
	lines := strings.Split(usage, "\n")
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if l != "  "+cmd && !strings.HasPrefix(l, "  "+cmd+" ") {
			continue
		}
		b.WriteString(l + "\n")
		for i+1 < len(lines) && strings.HasPrefix(lines[i+1], "   ") {
			i++
			b.WriteString(lines[i] + "\n")
		}
	}
	if b.Len() == 0 {
		return usage
	}
	flags := usage[strings.Index(usage, "\nFlags:\n")+1:]
	return "Usage: hive " + cmd + " ...\n" + b.String() + "\n" + flags
}

// flagError is a bad or unknown flag; main prints the command's usage with it.
type flagError struct{ err error }

func (e flagError) Error() string { return e.err.Error() }
func (e flagError) Unwrap() error { return e.err }

type common struct {
	config, project string
	fs              *flag.FlagSet
}

func newCommon(name string) *common {
	c := &common{fs: flag.NewFlagSet(name, flag.ContinueOnError)}
	c.fs.SetOutput(io.Discard) // main prints the command's usage instead
	c.fs.StringVar(&c.config, "c", "", "")
	c.fs.StringVar(&c.config, "config", "", "")
	c.fs.StringVar(&c.project, "p", "", "")
	c.fs.StringVar(&c.project, "project", "", "")
	return c
}

// parse accepts flags before, between and after positional arguments.
// Everything after "--" is positional, so a value may start with "-".
func (c *common) parse(args []string) ([]string, error) {
	var pos []string
	for {
		if err := c.fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, flagError{err}
		}
		if used := len(args) - c.fs.NArg(); used > 0 && args[used-1] == "--" {
			return append(pos, c.fs.Args()...), nil
		}
		if c.fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, c.fs.Arg(0))
		args = c.fs.Args()[1:]
	}
}

// load resolves and validates the config and returns its absolute path.
func (c *common) load() (*Config, string, error) {
	path, err := c.configPath()
	if err != nil {
		return nil, "", err
	}
	cfg, err := LoadConfig(path)
	return cfg, path, err
}

// configPath resolves the absolute path of hive.yaml without reading it.
func (c *common) configPath() (string, error) {
	path := c.config
	if path == "" && c.project == "" {
		path = os.Getenv("HIVE_CONFIG")
	}
	if path == "" && c.project != "" {
		s, err := View(c.project)
		if err != nil {
			return "", err
		}
		path = s.ConfigPath
	}
	if path == "" {
		cwd, _ := os.Getwd()
		p, err := FindConfig(cwd)
		if err != nil {
			return "", err
		}
		path = p
	}
	return absPath(path), nil
}

func cmdUp(args []string) error {
	c := newCommon("up")
	keeperOnly := c.fs.Bool("keeper-only", false, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	printUpdateNotice()
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if added, err := ensureHiveDir(cfg.Repo, true); err != nil {
		fmt.Fprintf(os.Stderr, "hive: warning: %s: %v\n", hiveDirOf(cfg.Repo), err)
	} else if added {
		fmt.Printf("added .hive/ to %s (commit it)\n", filepath.Join(cfg.Repo, ".gitignore"))
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	if *keeperOnly {
		return upKeeperOnly(realHost{}, cfg, path, os.Getenv("HERDR_PANE_ID"), os.Stdout)
	}
	return upHive(realHost{}, cfg, path)
}

// upHive starts the queen and every bee that is not dormant, then the keeper.
// A bee that fails to start ends the run, but the bees started before it are
// saved and get their keeper, so status, down and a second up know them.
func upHive(h Host, cfg *Config, path string) error {
	names := make([]string, 0, len(cfg.Bees))
	for n, r := range cfg.Bees {
		if !r.Dormant {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	var spawnErr error
	if err := Mutate(cfg.Project, path, true, func(st *State) error {
		for _, w := range sharedTreeWarningsFromConfig(cfg, true, st.SharedTreeWarnedBees) {
			fmt.Fprintln(os.Stderr, "hive: warning: shared_tree:", w)
		}
		for _, bee := range append([]string{"queen"}, names...) {
			w, started, err := Spawn(h, cfg, st, bee)
			if err != nil {
				spawnErr = fmt.Errorf("%s: %w", bee, err)
				break
			}
			verb := "already running"
			if started {
				verb = "started"
				if bee == "queen" {
					briefQueen(h, w)
				}
			}
			fmt.Printf("%-16s %s (%s, tab %s)\n", bee, verb, w.Harness, w.Tab)
		}
		if spawnErr != nil && len(st.Bees) == 0 {
			return spawnErr // nothing to record: the hive is not up
		}
		if cfg.SharedTreeEnabled() {
			if joined := markSharedTreeWarned(st, cfg); joined != "" {
				_ = appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
					Time: time.Now().UTC(),
					Type: "shared_tree",
					Msg:  joined,
				}})
				_ = notifyQueen(h, cfg, st, "shared_tree", "[hive] shared_tree warning: "+joined)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return errors.Join(spawnErr, ensureKeeper(h, cfg, path, os.Stdout))
}

// upKeeperOnly starts the keeper and opens no tab. A queen or bee that still
// runs gets its record and agent name back, so the keeper can reach it. Bees
// that have a cell to run and are not running are only named.
func upKeeperOnly(h Host, cfg *Config, path, selfPane string, out io.Writer) error {
	var down []string
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		if st.Bees["queen"] != nil {
			queen, _ := cfg.BeeByName("queen")
			if _, err := runningQueen(h, cfg, st, queen, selfPane); err != nil {
				return err
			}
		}
		alive := map[string]bool{}
		for _, bee := range sortedBees(st) {
			if bee == "queen" {
				continue
			}
			ok, err := runningBee(h, st.Bees[bee])
			if err != nil {
				return err
			}
			alive[bee] = ok
		}
		for _, t := range st.Cells {
			if (t.Status == CellTodo || t.Status == CellRunning) && !alive[t.Bee] && !contains(down, t.Bee) {
				down = append(down, t.Bee)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := ensureKeeper(h, cfg, path, out); err != nil {
		return err
	}
	sort.Strings(down)
	for _, bee := range down {
		fmt.Fprintf(out, "%-16s not running, but has cells to run: hive spawn %s\n", bee, bee)
	}
	return nil
}

func cmdSpawn(args []string) error {
	c := newCommon("spawn")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive spawn BEE")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	return Mutate(cfg.Project, path, true, func(st *State) error {
		w, started, err := Spawn(realHost{}, cfg, st, pos[0])
		if err != nil {
			return err
		}
		if started {
			fmt.Printf("started %s in tab %s (%s)\n", w.Bee, w.Tab, w.CWD)
		} else {
			fmt.Printf("%s already running\n", w.Bee)
		}
		return nil
	})
}

func cmdStatus(args []string) error {
	c := newCommon("status")
	filt := addCellFilterFlags(c.fs)
	if _, err := c.parse(args); err != nil {
		return err
	}
	if err := filt.check(); err != nil {
		return err
	}
	printUpdateNotice()
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return err
	}
	warnKeeperDown(os.Stderr, st, "no cell is dispatched or checked")
	h := realHost{}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "BEE\tAGENT\tSTATE\tBRANCH\tDIRTY\tLAST COMMIT")
	var drifts, behind []string
	live := map[string]beeLive{}
	for _, name := range sortedBees(st) {
		w := st.Bees[name]
		state := beeState(h, cfg, st, w)
		branch, dirty, last := statusRepos(h, cfg, w)
		live[name] = beeLive{state, dirty}
		agent := w.Harness
		if restored(h, w) {
			agent += "*"
			drifts = append(drifts, restoredNote(w.Bee))
		} else if running, configured, drift := modelDrift(h, cfg, w); drift && state != "gone" {
			agent += "*"
			line := fmt.Sprintf("* %s runs %s; hive.yaml: %s", w.Bee, modelName(running), modelName(configured))
			if w.Bee != "queen" && beeWorking(h, st, w) {
				line += "; " + workingDrift(w.Bee)
			} else {
				line += fmt.Sprintf(" (`hive reset %s` applies it)", w.Bee)
			}
			drifts = append(drifts, line)
		}
		if n := combNote(cfg, st, w); n != "" && state != "gone" {
			drifts = append(drifts, "* "+n)
		}
		if bs := combBehind(h, w); len(bs) > 0 && state != "gone" {
			behind = append(behind, fmt.Sprintf("* %s: %s (`hive comb sync %s` moves it onto main when nothing in it is unmerged)", w.Bee, behindText(bs), w.Bee))
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", w.Bee, agent, state, branch, dirty, last)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, d := range append(drifts, behind...) {
		fmt.Println(d)
	}
	printFilteredCells(st, live, filt, time.Now(), true)
	return nil
}

// statusRepos returns the branch of a bee's main repo, its dirty file count
// summed over every repo it works in, and the newest commit among them. The
// queen row reads the main repo (repo:) and its child and external repos, not
// the queen's own cwd, which may be inside a child repo. A commit from a child
// or external repo is labelled "<name>: ".
func statusRepos(h Host, cfg *Config, w *Bee) (branch, dirty, last string) {
	main, subs := w.CWD, w.Subs
	sd := w.SubDir
	if w.Bee == "queen" && cfg != nil && cfg.Repo != "" {
		main = cfg.Repo
		q := &Bee{CWD: cfg.Repo}
		if s, ext, err := cfg.WorkRepos(); err == nil {
			subs, q.Ext = s, ext
		}
		sd = q.SubDir
	}
	branch, last = "-", "-" // a repo without commits has neither
	if b, err := h.Git(main, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		branch = b
	}
	var newest int64
	for _, rel := range append([]string{""}, subs...) {
		dir := main
		if rel != "" {
			dir = sd(rel)
		}
		l, err := h.Git(dir, "log", "-1", "--format=%ct %h %s")
		if err != nil {
			continue
		}
		ts, rest, _ := strings.Cut(l, " ")
		t, err := strconv.ParseInt(ts, 10, 64)
		if err != nil || (last != "-" && t <= newest) {
			continue
		}
		newest, last = t, rest
		if rel != "" {
			last = rel + ": " + rest
		}
	}
	dirty = "?"
	if out, err := h.Git(main, "status", "--porcelain"); err == nil {
		n := len(nonEmptyLines(out))
		for _, r := range subs {
			if so, err := h.Git(sd(r), "status", "--porcelain"); err == nil {
				n += len(nonEmptyLines(so))
			}
		}
		dirty = strconv.Itoa(n)
	}
	return branch, dirty, last
}

// beeLive is what hive status read of a bee: its state and dirty file count.
type beeLive struct{ State, Dirty string }

func nFiles(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

// liveCellBees reads the state and dirty count of each bee with a running
// cell, and the state of each gated bee with a todo cell, for printCells.
func liveCellBees(h Host, cfg *Config, st *State) map[string]beeLive {
	live := map[string]beeLive{}
	for _, t := range st.Cells {
		w := st.Bees[t.Bee]
		switch {
		case w == nil:
		case t.Status == CellTodo && w.gated(cfg):
			live[t.Bee] = beeLive{State: "gated"}
		case t.Status == CellRunning:
			if _, ok := live[t.Bee]; !ok {
				_, dirty, _ := statusRepos(h, cfg, w)
				live[t.Bee] = beeLive{beeState(h, cfg, st, w), dirty}
			}
		}
	}
	return live
}

// printCells prints the cell table of cells. A running cell whose bee is
// working shows no stale note (the last nudge, e.g. "No commit was made"): the
// bee is still at it, so it shows "uncommitted: N files" when its trees are
// dirty.
func printCells(st *State, cells []*Cell, live map[string]beeLive) {
	branches := false
	for _, t := range cells {
		if t.Branch != "" {
			branches = true
			break
		}
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	head := "CELL\tBEE\tSTATUS\tAFTER\tCOMMIT\t"
	if branches {
		head += "BRANCH\t"
	}
	fmt.Fprintln(tw, head+"TITLE / NOTE")
	for _, t := range cells {
		after := make([]string, len(t.After))
		for i, a := range t.After {
			after[i] = strconv.Itoa(a)
		}
		title := t.Title
		var notes []string
		if t.Status == CellTodo {
			notes = cancelledAfter(st, t.After)
			if live[t.Bee].State == "gated" {
				notes = append(notes, gateWait(st.Bees[t.Bee]))
			}
		}
		if b := live[t.Bee]; t.Status == CellRunning && b.State == "working" {
			if n, err := strconv.Atoi(b.Dirty); err == nil && n > 0 {
				notes = append(notes, "uncommitted: "+nFiles(n))
			}
		} else if t.Note != "" {
			notes = append(notes, t.Note)
		}
		if h := holdText(t); h != "" {
			notes = append(notes, h)
		}
		if len(notes) > 0 {
			title += "  [" + strings.Join(notes, "; ") + "]"
		}
		commit := t.Commit
		if commit == "" && t.NoCommit {
			commit = "(no commit)"
		}
		fmt.Fprintf(tw, "#%d\t%s\t%s\t%s\t%s\t", t.ID, t.Bee, t.Status, strings.Join(after, ","), commit)
		if branches {
			fmt.Fprintf(tw, "%s\t", t.Branch)
		}
		fmt.Fprintln(tw, title)
	}
	tw.Flush()
}

// cancelledAfter returns "waiting on cancelled #N" for each cancelled cell
// in after. A cancelled cell never satisfies --after, so a todo cell after
// one never runs; cancel it and add it again without that --after.
// gateWait says why a todo cell of gated bee w does not start.
func gateWait(w *Bee) string {
	if w.ContextPolicy != "" && w.ContextGateNote == "" { // a note leaves the gate to the queen
		return fmt.Sprintf("waiting: context gate, the keeper runs %s once %s is idle", w.ContextPolicy, w.Bee)
	}
	return fmt.Sprintf("waiting: context gate, run hive compact|reset|keep %s", w.Bee)
}

func cancelledAfter(st *State, after []int) []string {
	var notes []string
	for _, a := range after {
		if dep := st.cell(a); dep != nil && dep.Status == CellCancelled {
			notes = append(notes, "waiting on cancelled #"+strconv.Itoa(a))
		}
	}
	return notes
}

func (x cio) tell(args []string) error {
	c := newCommon("tell")
	queens := c.fs.Bool("queens", false, "")
	dryRun := c.fs.Bool("dry-run", false, "")
	collect := c.fs.Bool("collect", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if *collect {
		if !*queens || *dryRun || len(pos) > 1 {
			return fmt.Errorf("usage: hive tell --queens --collect [ID]")
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		return collectReplies(cfg.Project, strings.Join(pos, ""), x.out)
	}
	if *queens {
		if len(pos) == 0 {
			return fmt.Errorf("usage: hive tell --queens [--dry-run] TEXT [TEXT ...]")
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		return tellQueens(x.h, cfg, os.Getenv("HERDR_PANE_ID"), strings.Join(pos, " "), *dryRun, x.out)
	}
	if *dryRun {
		return fmt.Errorf("--dry-run needs --queens")
	}
	if len(pos) < 2 {
		return fmt.Errorf("usage: hive tell BEE TEXT [TEXT ...]")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return err
	}
	w, err := beeOf(st, pos[0])
	if err != nil {
		return err
	}
	if err := x.h.AgentPrompt(w.Agent, strings.Join(pos[1:], " ")); err != nil {
		return err
	}
	if !slices.ContainsFunc(st.Cells, func(t *Cell) bool { return t.Bee == w.Bee && holdText(t) != "" }) {
		return nil // nothing held: leave the state alone
	}
	return Mutate(cfg.Project, path, false, func(st *State) error {
		releaseStop(st, w.Bee, time.Now().UTC())
		return nil
	})
}

func (x cio) stop(args []string) error {
	c := newCommon("stop")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive stop BEE")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var bee string
	var held []int
	// The project lock is held through the key send, so the keeper cannot see
	// the bee idle before its cell is held.
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		w, err := beeOf(st, pos[0])
		if err != nil {
			return err
		}
		if err := interruptBee(x.h, w); err != nil {
			return err
		}
		bee = w.Bee
		for _, t := range st.Cells {
			if t.Bee == w.Bee && t.Status == CellRunning && t.Hold != holdPaused {
				t.Hold = holdStopped
				held = append(held, t.ID)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	fmt.Fprintf(x.out, "sent Escape to bee %s\n", bee)
	for _, id := range held {
		fmt.Fprintf(x.out, "cell #%d stays running until the bee works again (`hive tell %s TEXT`); `hive cell done %d` or `hive cell cancel %d` closes it\n", id, bee, id, id)
	}
	return nil
}

func cmdRead(args []string) error {
	c := newCommon("read")
	lines := c.fs.Int("n", 60, "")
	plain := c.fs.Bool("plain", false, "")
	last := c.fs.Bool("last-message", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive read BEE [-n LINES] [--plain | --last-message]")
	}
	w, err := c.bee(pos[0])
	if err != nil {
		return err
	}
	if !*plain && !*last {
		cmd := exec.Command(herdrBin(), "agent", "read", w.Agent, "--source", "recent-unwrapped", "--lines", strconv.Itoa(*lines))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	if *last && w.Harness != "omp" {
		return fmt.Errorf("--last-message needs an omp bee: a %s screen marks no end of an answer; use --plain", w.Harness)
	}
	n := *lines
	if *last {
		n = max(n, lastMessageLines)
	}
	screen, err := runAgentRead(herdrBin(), w.Agent, "recent-unwrapped", n)
	if err != nil {
		return err
	}
	if !*last {
		fmt.Println(plainScreen(screen))
		return nil
	}
	msg, ok := lastMessage(screen)
	if !ok {
		return fmt.Errorf("%s: no finished answer in its last %d lines (omp prints a time/token line under each answer)", w.Bee, n)
	}
	fmt.Println(msg)
	return nil
}

// lastMessageLines is the fewest screen lines hive read --last-message
// searches for the last answer.
const lastMessageLines = 200

// bee is the record of a bee of this hive.yaml, for tell, stop and read. The
// state of another hive with the same project name is refused: they would
// reach its panes.
func (c *common) bee(bee string) (*Bee, error) {
	cfg, path, err := c.load()
	if err != nil {
		return nil, err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return nil, err
	}
	if err := ownState(st, path); err != nil {
		return nil, err
	}
	return beeOf(st, bee)
}

// Per-harness interactive commands for context hygiene.
// Verified in omp's builtin-lifecycle.ts (/compact, /new) and agy's CLI (/compact, /clear).
var contextCommands = map[string]struct{ compact, reset string }{
	"omp": {compact: "/compact", reset: "/new"},
	"agy": {compact: "/compact", reset: "/clear"},
}

func cmdContextGate(mode string, args []string) error {
	c := newCommon(mode)
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive %s BEE", mode)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	if mode != "keep" { // keep sends nothing to the pane, so it never waits for it
		if st, err := View(cfg.Project); err == nil {
			if w, err := beeOf(st, pos[0]); err == nil && !beeBusy(st, pos[0]) {
				waitBeeSettled(realHost{}, w.Agent, gateWaitTimeout, gateWaitInterval)
			}
		}
	}
	var note string
	var queued bool
	if err := Mutate(cfg.Project, path, false, func(st *State) (err error) {
		note, queued, err = gateCommand(realHost{}, cfg, st, pos[0], mode)
		return err
	}); err != nil {
		return err
	}
	if queued {
		fmt.Printf("%s %s: %s\n", mode, pos[0], note)
		return nil
	}
	msg := mode + " " + pos[0]
	if note != "" {
		msg += ": " + note
	}
	if err := appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
		Time: time.Now().UTC(),
		Type: "gate_" + mode,
		Bee:  pos[0],
		Msg:  msg,
	}}); err != nil {
		return err
	}
	if strings.HasPrefix(note, "restarted ") || strings.HasPrefix(note, paneKeptPrefix) {
		fmt.Println(note)
	} else if note != "" {
		fmt.Fprintln(os.Stderr, "hive: warning:", note)
	}
	fmt.Printf("%s %s (context gate cleared)\n", mode, pos[0])
	return nil
}

// A bee often reads "working" for a few seconds after it reports done.
// hive keep|reset|compact poll that long before they give up.
var (
	gateWaitTimeout  = 15 * time.Second
	gateWaitInterval = 500 * time.Millisecond
)

// waitBeeSettled polls the agent status while it reads "working", up to
// timeout. It returns the last status seen; contextGateAct reports the error
// when the bee is still not idle or done.
func waitBeeSettled(h Host, agent string, timeout, interval time.Duration) string {
	deadline := time.Now().Add(timeout)
	for {
		status, err := h.AgentStatus(agent)
		if err != nil || status != "working" || !time.Now().Before(deadline) {
			return status
		}
		time.Sleep(interval)
	}
}

// driftNote is the warning for a bee whose pane runs another model than
// hive.yaml configures, with the command that applies the configured one.
func driftNote(name, running, configured string) string {
	return fmt.Sprintf("model in hive.yaml (%s) differs from the running pane of %s (%s); run `hive reset %s` while it is idle to restart it on %s", modelName(configured), name, modelName(running), name, modelName(configured))
}

// paneKeptPrefix starts the note of a reset that sent the harness its reset
// command instead of restarting the pane, with the reason.
const paneKeptPrefix = "pane not restarted: "

// gateCommand is `hive compact|reset|keep BEE`. keep sends nothing to the
// pane, so it neither waits for the bee nor fails while the bee still reads
// working after its cell: with a pending gate and no running cell, keep
// becomes the bee's context policy and the keeper clears the gate at the
// bee's first idle tick, before any cell starts (queued true, note says so).
// Everything else is contextGateAct.
func gateCommand(h Host, c *Config, st *State, name, mode string) (note string, queued bool, err error) {
	if mode == "keep" {
		if w, err := beeOf(st, name); err == nil && w.ContextGate == gatePending && !beeBusy(st, name) {
			if status, err := h.AgentStatus(w.Agent); err == nil && status != "idle" && status != "done" {
				w.ContextPolicy, w.ContextGateNote = "keep", ""
				return fmt.Sprintf("bee reads %s; the keeper clears its context gate once it is idle, before any cell starts", status), true, nil
			}
		}
	}
	note, err = contextGateAct(h, c, st, name, mode)
	return note, false, err
}

// contextGateAct runs compact, reset or keep on an idle bee and clears its
// context gate. When hive.yaml now configures another model than the bee's
// pane was started with, or a comb the bee does not have, reset restarts the
// harness (a fresh session, as reset is) instead of sending its reset
// command, and compact and keep return a warning: they keep the session, so
// they keep its model and tree. The returned note is "" or one line for the user; a restart note
// starts with "restarted ", and a reset that did not restart the pane says
// why after paneKeptPrefix.
func contextGateAct(h Host, c *Config, st *State, name, mode string) (string, error) {
	w, err := beeOf(st, name)
	if err != nil {
		return "", err
	}
	if beeBusy(st, name) {
		if w.ContextGate == "" {
			return "", fmt.Errorf("bee %q already has a running cell (its context gate is already cleared; wait for the cell to finish before running `hive %s`)", name, mode)
		}
		return "", fmt.Errorf("bee %q already has a running cell (cannot %s mid-cell; wait for it to finish, or run `hive cell cancel` first)", name, mode)
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return "", fmt.Errorf("bee %q is gone: %v", name, err)
	}
	if status != "idle" && status != "done" {
		return "", fmt.Errorf("bee %q is %s (must be idle or done); run `hive %s %s` again once it is idle", name, status, mode, name)
	}
	var note string
	restarted := false
	running, configured, drift := modelDrift(h, c, w)
	switch {
	case mode == "reset" && restored(h, w): // /new would keep the process without its guards
		hadComb := w.Comb != ""
		if err := restartBee(h, c, st, w); err != nil {
			return "", fmt.Errorf("restart resumed %s: %w", name, err)
		}
		note, restarted = fmt.Sprintf("restarted %s: it ran a resumed session without hive's launch flags and guards", name), true
		if !hadComb && w.Comb != "" {
			note += "; it now works in comb " + w.Comb
		}
	case mode == "reset" && (drift || combPending(c, w) && !beeHasBlockedCell(st, name)):
		if note, err = restartNote(h, c, st, w, running, configured); err != nil {
			return "", err
		}
		restarted = true
	case drift:
		note = driftNote(name, running, configured)
	case mode == "reset":
		note = paneKeptNote(c, w)
	}
	if n := combNote(c, st, w); n != "" {
		switch {
		case mode == "reset" && !restarted:
			note = paneKeptPrefix + n
		case note == "":
			note = n
		default:
			note += "; " + n
		}
	}
	if (mode == "compact" || mode == "reset") && !restarted {
		cmds, ok := contextCommands[w.Harness]
		if !ok {
			return "", fmt.Errorf("unknown harness %q for %s", w.Harness, name)
		}
		cmd := cmds.compact
		if mode == "reset" {
			cmd = cmds.reset
		}
		// --model applies to the first session of an omp process only, so
		// the session /new starts may run omp's default model: the keeper
		// checks it against the transcript of the session before.
		var check *ResetCheck
		if mode == "reset" && w.Harness == "omp" && c != nil {
			if r, ok := c.BeeByName(name); ok && r.Model != "" {
				if prev := transcriptPath(h, w.Agent); prev != "" {
					check = &ResetCheck{Prev: prev}
				}
			}
		}
		if err := h.AgentPrompt(w.Agent, cmd); err != nil {
			return "", err
		}
		if mode == "reset" {
			w.ResetCheck = check
			w.Started = time.Now().UTC() // a new session, without the text of any cell
		}
	}
	if err := w.gateTransition(""); err != nil {
		return "", err
	}
	w.ContextGateNote, w.ContextPolicy, w.ContextGateCell = "", "", 0
	w.RogueWarned = false
	if w.IdleHEAD != "" || len(w.IdleSubHEADs) > 0 {
		recordBeeIdleHEAD(h, w)
	}
	return note, nil
}

// paneKeptNote says why reset sent its reset command to w's pane instead of
// restarting it: the pane runs the model hive.yaml sets, or hive does not
// know which model it runs. "" without a config or a bee spec.
func paneKeptNote(c *Config, w *Bee) string {
	if c == nil {
		return ""
	}
	r, ok := c.BeeByName(w.Bee)
	if !ok {
		return ""
	}
	if w.Launch == nil {
		return fmt.Sprintf("%shive has no launch record for %s (started by an older hive, or adopted), so the model its pane runs is unknown; to be sure it runs %s, run `hive rm %s` and `hive spawn %s`", paneKeptPrefix, w.Bee, modelName(r.Model), w.Bee, w.Bee)
	}
	return fmt.Sprintf("%s%s already runs %s, the model hive.yaml sets", paneKeptPrefix, w.Bee, modelName(r.Model))
}

func beeState(h Host, cfg *Config, st *State, w *Bee) string {
	state := "gone"
	if s, err := h.AgentStatus(w.Agent); err == nil {
		state = s
	}
	if w.Exhausted {
		return "exhausted"
	}
	if st != nil && st.questionForBee(w.Bee) != nil {
		return "asking"
	}
	if w.gated(cfg) {
		return "gated"
	}
	return state
}

func cmdRevive(args []string) error {
	c := newCommon("revive")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive revive BEE")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		return reviveBee(st, pos[0])
	}); err != nil {
		return err
	}
	if err := appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
		Time: time.Now().UTC(),
		Type: "revive",
		Bee:  pos[0],
		Msg:  "cleared exhausted flag",
	}}); err != nil {
		return err
	}
	fmt.Printf("revived %s (cleared exhausted flag; blocked cells stay blocked; run `hive cell resume ID` for each)\n", pos[0])
	return nil
}

func reviveBee(st *State, name string) error {
	w, err := beeOf(st, name)
	if err != nil {
		return err
	}
	if !w.Exhausted {
		return fmt.Errorf("bee %q is not exhausted", name)
	}
	w.Exhausted = false
	w.ExhaustedNote = ""
	return nil
}

func cmdRm(args []string) error {
	c := newCommon("rm")
	wt := c.fs.Bool("comb", false, "")
	force := c.fs.Bool("force", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive rm BEE [--comb [--force]]")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	return Mutate(cfg.Project, path, false, func(st *State) error {
		w, err := beeOf(st, pos[0])
		if err != nil {
			return err
		}
		return removeBee(realHost{}, cfg, st, w, *wt, *force)
	})
}

func cmdDown(args []string) error {
	c := newCommon("down")
	if _, err := c.parse(args); err != nil {
		return err
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	return Mutate(cfg.Project, path, false, func(st *State) error {
		for _, name := range sortedBees(st) {
			if err := removeBee(realHost{}, cfg, st, st.Bees[name], false, false); err != nil {
				return err
			}
		}
		if pid := keeperPID(cfg.Project); pid != 0 {
			_ = syscall.Kill(pid, syscall.SIGTERM)
			fmt.Println("stopped keeper")
		}
		// A later hive in the queen's pane must not find this queue.
		st.NoticeLive, st.NoticeStaleSince = false, time.Time{}
		return os.RemoveAll(noticesDir(cfg.Project))
	})
}

func removeBee(h Host, cfg *Config, st *State, w *Bee, wt, force bool) error {
	if wt && w.Comb != "" {
		real, _ := filepath.EvalSymlinks(w.Comb) // resolve before the directory disappears
		if err := removeComb(h, cfg.Repo, w.Comb, w.Subs, w.Ext, force, w.Branch); err != nil {
			return err
		}
		if w.Harness == "agy" {
			if err := agyTrust(false, w.Comb, real); err != nil {
				fmt.Fprintln(os.Stderr, "hive: warning: agy trust cleanup:", err)
			}
		}
		fmt.Printf("removed comb %s (branch %s removed)\n", w.Comb, w.Branch)
	} else if w.Comb != "" {
		fmt.Printf("kept comb %s (branch %s): `hive spawn %s` reuses it, `hive comb gc` removes it\n", w.Comb, w.Branch, w.Bee)
	}
	delete(st.Bees, w.Bee)
	if w.Adopted {
		fmt.Printf("released %s (your session keeps running)\n", w.Bee)
		return nil
	}
	if err := h.TabClose(w.Tab); err != nil {
		fmt.Fprintln(os.Stderr, "hive: warning:", err)
	}
	fmt.Printf("closed %s\n", w.Bee)
	return nil
}

func cmdCell(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hive cell add|list|show|cancel|resume|done")
	}
	switch args[0] {
	case "add":
		return realIO().cellAdd(args[1:])
	case "cancel":
		return realIO().cellCancel(args[1:])
	case "pause":
		return realIO().cellPause(args[1:])
	case "resume":
		return cmdCellResume(args[1:])
	case "done":
		return cmdCellDone(args[1:])
	case "show":
		return cmdCellShow(args[1:])
	case "list":
		c := newCommon("cell list")
		filt := addCellFilterFlags(c.fs)
		if _, err := c.parse(args[1:]); err != nil {
			return err
		}
		if err := filt.check(); err != nil {
			return err
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		warnKeeperDown(os.Stderr, st, "no cell is dispatched or checked")
		printFilteredCells(st, liveCellBees(realHost{}, cfg, st), filt, time.Now(), false)
		return nil
	}
	return fmt.Errorf("unknown cell subcommand %q", args[0])
}

func (x cio) cellCancel(args []string) error {
	c := newCommon("cell cancel")
	note := c.fs.String("note", "", "")
	stop := c.fs.Bool("stop", false, "")
	keepRunning := c.fs.Bool("keep-running", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive cell cancel ID [--note TEXT] [--keep-running | --stop]")
	}
	if *stop && *keepRunning {
		return fmt.Errorf("cannot combine --stop and --keep-running")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("cell id %q: %w", pos[0], err)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var bee, warn string
	var retry bool
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		var err error
		if t := st.cell(id); *stop && t != nil && t.Status == CellCancelled {
			retry, bee = true, t.Bee
			return retryInterrupt(x.h, st, t)
		}
		bee, warn, err = cancelCell(x.h, st, id, *note, !*keepRunning)
		return err
	}); err != nil {
		return err
	}
	if retry {
		fmt.Fprintf(x.out, "sent Escape to bee %s for cancelled cell #%d\n", bee, id)
		return nil
	}
	msg := "cancelled"
	if *note != "" {
		msg = *note
	}
	_ = appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
		Time:   time.Now().UTC(),
		Type:   "cancelled",
		CellID: id,
		Bee:    bee,
		Msg:    msg,
	}})
	fmt.Fprintf(x.out, "cell #%d cancelled (%s)\n", id, bee)
	if warn != "" {
		fmt.Fprintln(x.out, warn)
	}
	return nil
}

func (x cio) cellPause(args []string) error {
	c := newCommon("cell pause")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive cell pause ID")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("cell id %q: %w", pos[0], err)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var bee string
	if err := Mutate(cfg.Project, path, false, func(st *State) (err error) {
		bee, err = pauseCell(st, id)
		return err
	}); err != nil {
		return err
	}
	_ = appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
		Time:   time.Now().UTC(),
		Type:   "paused",
		CellID: id,
		Bee:    bee,
		Msg:    "paused",
	}})
	fmt.Fprintf(x.out, "cell #%d paused (%s); it stays running, not done, until `hive cell resume %d`\n", id, bee, id)
	return nil
}

func cmdCellResume(args []string) error {
	c := newCommon("cell resume")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive cell resume ID")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("cell id %q: %w", pos[0], err)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var bee, was, status string
	var waits []string
	var held, before string
	var resend bool
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		var err error
		if t := st.cell(id); t != nil {
			held, before = holdText(t), t.Status
		}
		bee, was, err = resumeCell(realHost{}, st, id, time.Now().UTC())
		if err == nil {
			t := st.cell(id)
			status = t.Status
			resend = status == CellRunning && t.lostSession(st.Bees[bee])
			if status == CellTodo {
				waits = cancelledAfter(st, t.After)
			}
		}
		return err
	}); err != nil {
		return err
	}
	for _, w := range waits {
		fmt.Fprintf(os.Stderr, "hive: warning: cell #%d is %s: a cancelled cell never satisfies --after\n", id, w)
	}
	how := "was blocked: " + was
	switch {
	case strings.HasPrefix(was, budgetNotePrefix):
		how = "starts despite its bee's budget; was held: " + strings.TrimPrefix(was, budgetNotePrefix)
	case held != "":
		how = "was " + held
	case before == CellRunning:
		how = "was running"
	}
	if resend {
		how += "; the keeper sends the cell text to the new session of " + bee
	}
	_ = appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{{
		Time:   time.Now().UTC(),
		Type:   "resumed",
		CellID: id,
		Bee:    bee,
		Msg:    how,
	}})
	fmt.Printf("cell #%d resumed (%s, %s); %s\n", id, bee, status, how)
	return nil
}

func cmdCellDone(args []string) error {
	c := newCommon("cell done")
	commit := c.fs.String("commit", "", "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive cell done ID [--commit SHA|REPO:SHA]")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("cell id %q: %w", pos[0], err)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var ev Event
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		var err error
		if ev, err = doneCell(realHost{}, st, id, *commit, time.Now().UTC()); err != nil {
			return err
		}
		// Under the lock, like the keeper's events: see keeper.pass.
		_ = appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{ev})
		return nil
	}); err != nil {
		return err
	}
	fmt.Printf("cell #%d done by hand (%s): %s\n", id, ev.Bee, ev.Msg)
	return nil
}

func cmdCellShow(args []string) error {
	c := newCommon("cell show")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive cell show ID")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("cell id %q: %w", pos[0], err)
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return err
	}
	t := st.cell(id)
	if t == nil {
		return fmt.Errorf("cell #%d: not found", id)
	}
	fmt.Print(cellDetails(t, st.Bees[t.Bee]))
	return nil
}

// cellDetails renders one cell for hive cell show. A relative report path
// is shown resolved against the bee's working directory too.
func cellDetails(t *Cell, w *Bee) string {
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%-11s %s\n", k+":", v)
		}
	}
	after := make([]string, len(t.After))
	for i, a := range t.After {
		after[i] = "#" + strconv.Itoa(a)
	}
	line("cell", "#"+strconv.Itoa(t.ID))
	line("title", t.Title)
	line("bee", t.Bee)
	line("status", t.Status)
	line("after", strings.Join(after, " "))
	line("commit", t.Commit)
	line("branch", t.Branch)
	line("context", t.Context)
	line("gate", t.Gate)
	line("spec-dir", t.SpecDir)
	if t.NoCommit {
		line("no-commit", "yes (done when the bee is idle and the report is written)")
	}
	if t.Report != "" {
		report := t.Report
		if !filepath.IsAbs(report) && w != nil {
			report += " (" + filepath.Join(w.CWD, report) + ")"
		}
		line("report", report)
	}
	if t.Parallel {
		line("parallel", "yes: may run while another cell works in the same tree; commit-count and scope checks off")
	}
	if len(t.SharedWith) > 0 {
		ids := make([]string, len(t.SharedWith))
		for i, id := range t.SharedWith {
			ids[i] = "#" + strconv.Itoa(id)
		}
		line("shared", "ran in the same tree as "+strings.Join(ids, " ")+" at the same time; commit-count and scope checks off")
	}
	line("imported", importedText(t))
	line("hold", holdText(t))
	line("note", t.Note)
	line("allow", strings.Join(t.Allow, ", "))
	line("deny", strings.Join(t.Deny, ", "))
	if t.Verify != nil {
		line("verify", strconv.Quote(*t.Verify))
	}
	if t.VerifyStatus == "running" {
		line("verify-run", "running since "+t.VerifyStarted.Format(time.RFC3339))
	} else {
		line("verify-run", t.VerifyResult)
	}
	if t.TimeoutMin > 0 {
		line("timeout", strconv.Itoa(t.TimeoutMin)+" min")
	}
	if t.Nudges > 0 {
		line("nudges", strconv.Itoa(t.Nudges))
	}
	if !t.Created.IsZero() {
		line("created", t.Created.Format(time.RFC3339))
	}
	if !t.Dispatched.IsZero() {
		line("dispatched", t.Dispatched.Format(time.RFC3339))
	}
	if !t.Finished.IsZero() {
		line("finished", t.Finished.Format(time.RFC3339))
	}
	if t.VerifyOutput != "" {
		b.WriteString("verify output (last 20 lines):\n" + strings.TrimRight(t.VerifyOutput, "\n") + "\n")
	}
	if t.Spec != "" {
		b.WriteString("spec:\n" + t.Spec + "\n")
	}
	return b.String()
}

type intList []int

func (l *intList) String() string { return fmt.Sprint(*l) }
func (l *intList) Set(v string) error {
	n, err := strconv.Atoi(v)
	if err != nil {
		return err
	}
	*l = append(*l, n)
	return nil
}

type globList []string

func (l *globList) String() string { return strings.Join(*l, ",") }
func (l *globList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if err := validateGlob(p); err != nil {
			return fmt.Errorf("bad glob %q: %w", p, err)
		}
		*l = append(*l, p)
	}
	return nil
}

const cellAddUsage = "usage: hive cell add TITLE (--to BEE | --kind KIND) [--spec FILE|NAME | --text TEXT|-] [--no-preamble] [--after ID]... [--verify CMD] [--allow GLOBS] [--deny GLOBS] [--timeout MIN] [--no-commit [--report FILE]] [--context keep|compact|reset|auto] [--parallel] [--require-fresh] [--json]"

func (x cio) cellAdd(args []string) error {
	c := newCommon("cell add")
	to := c.fs.String("to", "", "target bee name")
	kind := c.fs.String("kind", "", "cell kind; the bee is routes.KIND of hive.yaml")
	specFile := c.fs.String("spec", "", "path to cell spec file")
	text := c.fs.String("text", "", "the spec given inline; - reads it from stdin")
	noPreamble := c.fs.Bool("no-preamble", false, "leave out the preamble (cells.preamble, default .hive/specs/_common.md)")
	verifyCmd := c.fs.String("verify", "", "shell command to run in the bee's comb root (or repo root for comb-less bees); relative paths resolve against it")
	var allowGlobs, denyGlobs globList
	c.fs.Var(&allowGlobs, "allow", "")
	c.fs.Var(&denyGlobs, "deny", "")
	var after intList
	c.fs.Var(&after, "after", "")
	timeoutMin := c.fs.Int("timeout", 0, "cell timeout in minutes (0 = guards.cell_timeout_min)")
	commitRepo := c.fs.String("commit-repo", "", "a git repo outside repos: the cell may commit in")
	noCommit := c.fs.Bool("no-commit", false, "the cell makes no commit; done when the bee is idle and its report is written")
	ctxPolicy := c.fs.String("context", "", "keep|compact|reset|auto the bee's context after the cell, without asking the queen (overrides bees.<bee>.context and guards.context_default)")
	asJSON := c.fs.Bool("json", false, "print {\"id\":N,\"bee\":\"...\"}")
	report := c.fs.String("report", "", "file the bee writes its report to (needs --no-commit)")
	parallel := c.fs.Bool("parallel", false, "run even while another cell runs in the same working tree; commit-count and scope checks off")
	requireFresh := c.fs.Bool("require-fresh", false, "block the cell instead of starting it on a comb behind main that cannot sync")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	c.fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if len(pos) != 1 || (*to == "" && *kind == "") {
		return errors.New(cellAddUsage)
	}
	if *specFile != "" && set["text"] {
		return errors.New("--spec and --text both give the spec; use one")
	}
	if *ctxPolicy != "" && !contains(contextPolicies, *ctxPolicy) {
		return fmt.Errorf("--context %q: must be one of %v", *ctxPolicy, contextPolicies)
	}
	if *report != "" && !*noCommit {
		return fmt.Errorf("--report needs --no-commit (a cell with a commit carries its result in the commit)")
	}
	if *timeoutMin < 0 {
		return fmt.Errorf("--timeout %d: must be >= 0 (0 = guards.cell_timeout_min)", *timeoutMin)
	}
	repoPath := ""
	if *commitRepo != "" {
		if *noCommit {
			return errors.New("--commit-repo and --no-commit exclude each other")
		}
		abs, err := filepath.Abs(*commitRepo)
		if err != nil {
			return err
		}
		if !hasGit(abs) {
			return fmt.Errorf("--commit-repo %s: not a git repo", *commitRepo)
		}
		repoPath = abs
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(x.h, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(x.err, w)
		}
	}
	bee, err := cellBee(cfg, path, *to, *kind)
	if err != nil {
		return err
	}
	hiveDir := hiveDirOf(cfg.Repo)
	spec, specDir := "", ""
	switch {
	case *specFile != "":
		p, err := resolveSpec(*specFile, hiveDir)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		spec, specDir = strings.TrimSpace(string(b)), specTopic(p, hiveDir)
	case set["text"]:
		spec = *text
		if spec == "-" {
			b, err := io.ReadAll(x.in)
			if err != nil {
				return fmt.Errorf("--text -: %w", err)
			}
			spec = string(b)
		}
		if spec = strings.TrimSpace(spec); spec == "" {
			return errors.New("--text: the spec is empty")
		}
	}
	if !*noPreamble {
		pre, err := cellPreamble(cfg)
		if err != nil {
			return err
		}
		spec = withPreamble(pre, spec)
	}
	var t *Cell
	var waits []string
	var queued *State
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		queued = st
		for _, a := range after {
			if st.cell(a) == nil {
				return fmt.Errorf("--after %d: no such cell", a)
			}
		}
		waits = cancelledAfter(st, after)
		t = &Cell{
			Title:        pos[0],
			Spec:         spec,
			SpecDir:      specDir,
			Bee:          bee,
			After:        after,
			Allow:        allowGlobs,
			Deny:         denyGlobs,
			Created:      time.Now().UTC(),
			TimeoutMin:   *timeoutMin,
			NoCommit:     *noCommit,
			CommitRepo:   repoPath,
			Report:       *report,
			Context:      *ctxPolicy,
			Parallel:     *parallel,
			RequireFresh: *requireFresh,
		}
		if set["verify"] {
			v := *verifyCmd
			t.Verify = &v
		}
		if err := st.addCell(t); err != nil {
			return err
		}
		if t.NoCommit && t.Report == "" {
			t.Report = defaultReportPath(hiveDir, t.ID)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, w := range waits {
		fmt.Fprintf(x.err, "hive: warning: cell #%d is %s: a cancelled cell never satisfies --after\n", t.ID, w)
	}
	if t.Parallel {
		fmt.Fprintf(x.err, "hive: warning: cell #%d runs with --parallel: it may run while another cell works in the same tree, so the keeper does not count its commits or check its scope, nor those of a cell running in that tree with it\n", t.ID)
	}
	if t.NoCommit && t.Report == defaultReportPath(hiveDir, t.ID) {
		_ = os.MkdirAll(filepath.Dir(t.Report), 0o755)
	}
	warnKeeperDown(x.err, queued, fmt.Sprintf("cell #%d stays todo", t.ID))
	if *asJSON {
		b, err := json.Marshal(struct {
			ID  int    `json:"id"`
			Bee string `json:"bee"`
		}{t.ID, t.Bee})
		if err != nil {
			return err
		}
		fmt.Fprintln(x.out, string(b))
		return nil
	}
	if t.NoCommit {
		fmt.Fprintf(x.out, "cell #%d added (%s); report: %s\n", t.ID, t.Bee, t.Report)
		return nil
	}
	fmt.Fprintf(x.out, "cell #%d added (%s)\n", t.ID, t.Bee)
	return nil
}

// cellBee is the bee of hive cell add: --to when given, else routes.KIND.
// A --kind with no route is an error even next to --to, so a typo shows.
func cellBee(cfg *Config, path, to, kind string) (string, error) {
	if kind != "" {
		routed, ok := cfg.Routes[kind]
		if !ok {
			known := "none"
			if len(cfg.Routes) > 0 {
				known = strings.Join(sortedKeys(cfg.Routes), ", ")
			}
			return "", fmt.Errorf("--kind %q: no route in %s (known kinds: %s); add one with hive config set routes.%s BEE, or pass --to BEE", kind, path, known, kind)
		}
		if to == "" {
			to = routed
		}
	}
	if _, ok := cfg.Bees[to]; !ok {
		return "", fmt.Errorf("--to %q: not a bee in %s (bees: %s)", to, path, strings.Join(sortedKeys(cfg.Bees), ", "))
	}
	return to, nil
}

func logKeeperLine(logPath, line string) {
	if logPath == "" {
		return
	}
	if errFi, err := os.Stderr.Stat(); err == nil {
		if logFi, err := os.Stat(logPath); err == nil && os.SameFile(errFi, logFi) {
			return // stderr is already keeper.log
		}
	}
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintln(f, line)
	_ = f.Close()
}

func cmdRun(args []string) (retErr error) {
	c := newCommon("keeper")
	every := c.fs.Duration("every", 3*time.Second, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	logPath := keeperLogPath(cfg.Project)
	defer func() {
		if retErr != nil {
			msg := fmt.Sprintf("hive keeper: exiting: %v", retErr)
			fmt.Fprintln(os.Stderr, msg)
			logKeeperLine(logPath, msg)
		}
	}()
	// A keeper of another hive with this name must not claim or notify it.
	if st, err := View(cfg.Project); err == nil {
		if err := ownState(st, path); err != nil {
			return err
		}
	}
	// Catch signals before the claim: whoever sees this keeper can stop it.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	// A closed pane hangs the keeper up; the checks, in process groups of
	// their own, hear nothing. nohup leaves SIGHUP ignored: keep it so.
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(sig, syscall.SIGHUP)
	}
	release, err := claimKeeper(cfg.Project, os.Getpid())
	if err != nil {
		return err
	}
	defer release()
	dropKeeperStopped(cfg.Project)
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	var warned map[string]bool
	if st, err := View(cfg.Project); err == nil {
		warned = st.SharedTreeWarnedBees
		claimNoticePane(realHost{}, cfg.Project, st.Bees["queen"])
	}
	for _, w := range sharedTreeWarningsFromConfig(cfg, true, warned) {
		fmt.Fprintln(os.Stderr, "hive: warning: shared_tree:", w)
	}
	events := filepath.Join(projectDir(cfg.Project), "events.jsonl")
	k := &keeper{
		h:      realHost{},
		path:   path,
		cfg:    cfg,
		events: events,
		log:    os.Stderr,
		out:    os.Stdout,
	}
	fmt.Printf("hive keeper: project %s, every %s (ctrl+c to stop)\n", cfg.Project, *every)
	tick := time.NewTicker(*every)
	defer tick.Stop()
	for {
		if err := k.pass(time.Time{}); err != nil {
			reportKeeperStop(k.h, k.cfg, err)
			return err
		}
		select {
		case <-sig:
			stopVerifies()
			msg := "hive keeper: stopped (signal)"
			fmt.Fprintln(os.Stderr, msg)
			logKeeperLine(logPath, msg)
			reportKeeperStop(k.h, k.cfg, nil)
			return nil
		case <-tick.C:
		}
	}
}

type keeper struct {
	h            Host
	path         string
	cfg          *Config
	events       string
	log          io.Writer
	out          io.Writer
	lastErr      string
	lastQueenErr string
}

// pass reloads the config and runs one Tick, both under the state lock, so
// config and state name the same bees also right after hive bee rename. It
// records the events under the same lock, and a zero now (hive run) is read
// from the clock once the lock is held: hive harvest marks what it has seen
// with the time, so no event dated before that mark may appear later. Invalid
// config reloads keep the last good config and log once per distinct error
// message.
func (k *keeper) pass(now time.Time) error {
	project := k.cfg.Project
	var evs []Event
	var queenIssue string
	var eventsErr error
	err := Mutate(project, k.path, false, func(st *State) error {
		k.reloadConfig()
		if k.cfg.Project != project {
			return nil // hive.yaml names another project now: the next pass runs on its state
		}
		if now.IsZero() {
			now = time.Now().UTC()
		}
		evs, queenIssue = tickPass(k.h, k.cfg, st, now)
		eventsErr = appendEvents(k.events, evs) // the state is saved even if this fails
		return nil
	})
	if err != nil {
		return err
	}
	if queenIssue != "" {
		if queenIssue != k.lastQueenErr {
			k.lastQueenErr = queenIssue
			fmt.Fprintf(k.log, "hive keeper: %s\n", queenIssue)
		}
	} else {
		k.lastQueenErr = ""
	}
	if eventsErr != nil {
		return eventsErr
	}
	for _, e := range evs {
		fmt.Fprintf(k.out, "%s #%d %s: %s\n", e.Type, e.CellID, e.Bee, e.Msg)
	}
	return nil
}

func (k *keeper) reloadConfig() {
	if next, err := LoadConfig(k.path); err != nil {
		msg := strings.ReplaceAll(err.Error(), "\n", "; ")
		if msg != k.lastErr {
			k.lastErr = msg
			fmt.Fprintf(k.log, "hive keeper: config reload failed: %s (keeping last good config)\n", msg)
		}
	} else {
		k.cfg = next
		k.lastErr = ""
	}
}

func appendEvents(path string, evs []Event) (err error) {
	if len(evs) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	enc := json.NewEncoder(f)
	for _, e := range evs {
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return nil
}

func beeOf(st *State, bee string) (*Bee, error) {
	w, ok := st.Bees[bee]
	if !ok {
		return nil, fmt.Errorf("no running bee %q (see: hive status)", bee)
	}
	return w, nil
}

func sortedBees(st *State) []string {
	n := make([]string, 0, len(st.Bees))
	for k := range st.Bees {
		n = append(n, k)
	}
	sort.Strings(n)
	sort.SliceStable(n, func(i, j int) bool { return n[i] == "queen" && n[j] != "queen" })
	return n
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func herdrBin() string {
	if b := os.Getenv("HERDR_BIN_PATH"); b != "" {
		return b
	}
	return "herdr"
}

// briefQueen sends the briefing once the new agent can take input.
func briefQueen(h Host, w *Bee) {
	var err error
	for range 10 {
		if err = h.AgentPrompt(w.Agent, briefText); err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	fmt.Fprintln(os.Stderr, "hive: warning: could not brief the queen (run `hive brief` in its chat):", err)
}

func writeDecisions(st *State) error {
	return os.WriteFile(filepath.Join(projectDir(st.Project), "decisions.md"), []byte(RenderDecisions(st)), 0o644)
}

func cmdDecide(args []string) error {
	c := newCommon("decide")
	opts := c.fs.String("options", "", "")
	rec := c.fs.String("recommend", "", "")
	reason := c.fs.String("reason", "", "")
	undo := c.fs.String("undo", "", "")
	rev := c.fs.Bool("reversible", false, "")
	irr := c.fs.Bool("irreversible", false, "")
	high := c.fs.Bool("high-impact", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	var options []string
	for _, o := range strings.Split(*opts, ",") {
		if o = strings.TrimSpace(o); o != "" {
			options = append(options, o)
		}
	}
	req := DecideReq{strings.Join(pos, " "), options, *rec, *reason, *undo, *rev, *high}
	problems := decideProblems(req)
	if len(pos) > 1 {
		problems = append([]string{fmt.Sprintf("want one quoted question, got %d arguments", len(pos))}, problems...)
	}
	if *rev == *irr {
		problems = append(problems, "say exactly one of --reversible or --irreversible")
	}
	if len(problems) > 0 {
		return decideError(problems)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	return Mutate(cfg.Project, path, false, func(st *State) error {
		d, err := Decide(st, req, time.Now().UTC())
		if err != nil {
			return err
		}
		if err := writeDecisions(st); err != nil {
			return err
		}
		if d.Status == DecisionDecided {
			fmt.Printf("decided: %s\n", d.Chosen)
			return nil
		}
		realHost{}.Notify("hive: decision waiting", d.Question)
		fmt.Printf("ask_human #%d\n", d.ID)
		return nil
	})
}

func cmdAnswer(args []string) error {
	c := newCommon("answer")
	note := c.fs.String("note", "", "")
	decisionID := c.fs.Int("decision", 0, "answer a pending bee question with the chosen option of decision ID")
	keysFlag := c.fs.Bool("keys", false, "send raw herdr key names instead of text")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("usage: hive answer (ID CHOICE [--note TEXT] | BEE (TEXT | --decision ID | --keys KEY...))")
	}
	if id, convErr := strconv.Atoi(strings.TrimPrefix(pos[0], "#")); convErr == nil && *decisionID == 0 && !*keysFlag {
		if len(pos) != 2 {
			return fmt.Errorf("usage: hive answer ID CHOICE [--note TEXT]")
		}
		cfg, path, err := c.load()
		if err != nil {
			return err
		}
		if warns, err := guardWarnings(realHost{}, cfg); err == nil {
			for _, w := range warns {
				fmt.Fprintln(os.Stderr, w)
			}
		}
		return Mutate(cfg.Project, path, false, func(st *State) error {
			d, err := Answer(st, id, pos[1], *note, time.Now().UTC())
			if err != nil {
				return err
			}
			fmt.Printf("decision #%d: %s\n", d.ID, d.Chosen)
			return writeDecisions(st)
		})
	}
	bee := pos[0]
	var text string
	var keys []string
	switch {
	case *keysFlag && *decisionID > 0:
		return fmt.Errorf("cannot combine --keys and --decision")
	case *keysFlag && len(pos) >= 2:
		keys = pos[1:]
	case *decisionID > 0 && len(pos) == 1:
	case !*keysFlag && *decisionID == 0 && len(pos) == 2:
		text = pos[1]
	default:
		return fmt.Errorf("usage: hive answer BEE (TEXT | --decision ID | --keys KEY...)")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	return Mutate(cfg.Project, path, false, func(st *State) error {
		if len(keys) > 0 {
			if err := answerBeeKeys(realHost{}, st, bee, keys, time.Now().UTC()); err != nil {
				return err
			}
		} else if err := answerBee(realHost{}, st, bee, text, *decisionID, time.Now().UTC()); err != nil {
			return err
		}
		fmt.Printf("answered %s\n", bee)
		return nil
	})
}

func cmdAsk(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hive ask list | show ID")
	}
	switch args[0] {
	case "list":
		c := newCommon("ask list")
		pos, err := c.parse(args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 0 {
			return fmt.Errorf("usage: hive ask list")
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		writeAskList(os.Stdout, st)
		return nil
	case "show":
		c := newCommon("ask show")
		pos, err := c.parse(args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return fmt.Errorf("usage: hive ask show ID")
		}
		id, err := strconv.Atoi(strings.TrimPrefix(pos[0], "#"))
		if err != nil || id <= 0 {
			return fmt.Errorf("invalid question id %q", pos[0])
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		return writeAskShow(os.Stdout, st, id)
	}
	return fmt.Errorf("unknown ask subcommand %q (expected list or show)", args[0])
}

func cmdForage(args []string) error {
	c := newCommon("forage")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || !contains([]string{"on", "off", "status"}, pos[0]) {
		return fmt.Errorf("usage: hive forage on|off|status")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	if pos[0] == "status" {
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		fmt.Println(map[bool]string{true: "on", false: "off"}[st.Forage])
		return nil
	}
	on := pos[0] == "on"
	return Mutate(cfg.Project, path, false, func(st *State) error {
		st.Forage = on
		msg := "[hive] forage is OFF. Ask the human, through `hive decide`, for every choice."
		if on {
			msg = "[hive] forage is ON. `hive decide --reversible` now answers itself. Irreversible decisions still wait for the human. The human may be away: keep working, and log every choice with `hive decide`."
		}
		if err := notifyQueen(realHost{}, cfg, st, "forage", msg); err != nil {
			fmt.Fprintln(os.Stderr, "hive: warning: could not tell the queen:", err)
		}
		fmt.Println("forage", pos[0])
		return nil
	})
}

// readEvents reads events.jsonl. The events of a renamed bee carry its new name.
func readEvents(path string) []Event {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var evs []Event
	dec := json.NewDecoder(f)
	for {
		var e Event
		if err := dec.Decode(&e); err != nil {
			renameInEvents(evs)
			return evs
		}
		evs = append(evs, e)
	}
}

func cmdHarvest(args []string) error {
	c := newCommon("harvest")
	since := c.fs.String("since", "last", "")
	peek := c.fs.Bool("peek", false, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if warns, err := guardWarnings(realHost{}, cfg); err == nil {
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, w)
		}
	}
	return harvest(cfg, path, *since, *peek)
}

// harvest prints what happened since the mark and, unless peek, moves it.
func harvest(cfg *Config, path, since string, peek bool) error {
	run := func(st *State) error {
		// Read under the lock: the mark set below must not pass an unread event.
		evs := readEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"))
		var from time.Time
		switch since {
		case "last":
			from = st.HarvestSeen
		case "all":
		default:
			d, err := time.ParseDuration(since)
			if err != nil {
				return fmt.Errorf("--since: want last, all, or a duration like 8h")
			}
			from = time.Now().Add(-d)
		}
		fmt.Print(Harvest(st, evs, from))
		if !peek {
			st.HarvestSeen = time.Now().UTC()
		}
		return nil
	}
	if peek {
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		return run(st)
	}
	return Mutate(cfg.Project, path, false, run)
}

// keeperStartWait is how long ensureKeeper waits for the new keeper to appear.
// Tests set it to 0 to skip the wait.
var keeperStartWait = 5 * time.Second

func keeperLogPath(project string) string {
	return filepath.Join(projectDir(project), "keeper.log")
}

// ensureKeeper starts `hive keeper` as a background process unless one is
// alive, and prints one line about it to out.
func ensureKeeper(h Host, cfg *Config, configPath string, out io.Writer) error {
	if keeperPID(cfg.Project) != 0 {
		fmt.Fprintf(out, "%-16s already running\n", "keeper")
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(projectDir(cfg.Project), 0o755); err != nil {
		return err
	}
	logPath := keeperLogPath(cfg.Project)
	if err := h.Daemon([]string{exe, "keeper", "-c", configPath}, []string{"HIVE_STATE_DIR=" + stateRoot()}, logPath); err != nil {
		return fmt.Errorf("keeper did not start: %w; see %s", err, logPath)
	}
	for deadline := time.Now().Add(keeperStartWait); keeperStartWait > 0; time.Sleep(50 * time.Millisecond) {
		if pid := keeperPID(cfg.Project); pid != 0 {
			fmt.Fprintf(out, "%-16s started (pid %d, log %s)\n", "keeper", pid, logPath)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("keeper did not start; see %s", logPath)
		}
	}
	fmt.Fprintf(out, "%-16s started (log %s)\n", "keeper", logPath)
	return nil
}

func printUpdateNotice() {
	if n := updateNotice(time.Now()); n != "" {
		fmt.Fprintln(os.Stderr, n)
	}
}
