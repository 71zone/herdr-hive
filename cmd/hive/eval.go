package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

//go:embed eval/cases/*.yaml eval/screens/*/*.txt
var evalCasesFS embed.FS

type EvalCase struct {
	Name        string             `yaml:"name"`
	Description string             `yaml:"description,omitempty"`
	Tags        []string           `yaml:"tags,omitempty"`
	Config      EvalConfig         `yaml:"config,omitempty"`
	Bees        map[string]EvalBee `yaml:"bees,omitempty"`
	NoQueen     bool               `yaml:"no_queen,omitempty"`
	Adopt       bool               `yaml:"adopt,omitempty"`
	// QueenTranscript is a path relative to the repo that herdr reports as
	// the queen's omp transcript (agent_session.value); write it with step
	// files.
	QueenTranscript string     `yaml:"queen_transcript,omitempty"`
	Cells           []EvalCell `yaml:"cells,omitempty"`
	FaultTick       int        `yaml:"fault_tick,omitempty"`
	FaultCell       int        `yaml:"fault_cell,omitempty"`
	MustNotTrigger  []string   `yaml:"must_not_trigger,omitempty"`
	Script          []EvalStep `yaml:"script"`
	Ticks           int        `yaml:"ticks,omitempty"`
	Expect          EvalExpect `yaml:"expect"`
}

type EvalConfig struct {
	Bees        map[string]BeeSpec  `yaml:"bees,omitempty"`
	Repos       []string            `yaml:"repos,omitempty"`
	Quota       map[string][]string `yaml:"quota,omitempty"`
	ContextGate *bool               `yaml:"context_gate,omitempty"`
	Guards      Guards              `yaml:"guards,omitempty"`
}

type EvalBee struct {
	Harness     string   `yaml:"harness,omitempty"`
	CWD         string   `yaml:"cwd,omitempty"`
	Comb        string   `yaml:"comb,omitempty"`
	Branch      string   `yaml:"branch,omitempty"`
	Subs        []string `yaml:"subs,omitempty"`
	Status      string   `yaml:"status,omitempty"`
	Exhausted   bool     `yaml:"exhausted,omitempty"`
	ContextGate string   `yaml:"context_gate,omitempty"`
}

type EvalCell struct {
	ID               int               `yaml:"id"`
	Title            string            `yaml:"title"`
	Bee              string            `yaml:"bee"`
	After            []int             `yaml:"after,omitempty"`
	Status           string            `yaml:"status,omitempty"`
	Base             string            `yaml:"base,omitempty"`
	SubBases         map[string]string `yaml:"sub_bases,omitempty"`
	SawWorking       bool              `yaml:"saw_working,omitempty"`
	Nudges           int               `yaml:"nudges,omitempty"`
	Verify           *string           `yaml:"verify,omitempty"`
	Allow            []string          `yaml:"allow,omitempty"`
	Deny             []string          `yaml:"deny,omitempty"`
	DispatchedOffset string            `yaml:"dispatched_offset,omitempty"`
	NoCommit         bool              `yaml:"no_commit,omitempty"`
	Report           string            `yaml:"report,omitempty"`
	Context          string            `yaml:"context,omitempty"`
	Parallel         bool              `yaml:"parallel,omitempty"`
}

// EvalDoneCell closes a cell by hand, like hive cell done ID --commit SHA.
type EvalDoneCell struct {
	ID     int    `yaml:"id"`
	Commit string `yaml:"commit,omitempty"`
}

type EvalStep struct {
	Tick          int                   `yaml:"tick,omitempty"`
	Advance       string                `yaml:"advance,omitempty"`
	Status        map[string]string     `yaml:"status,omitempty"`
	Screens       map[string]string     `yaml:"screens,omitempty"`
	ScreenFiles   map[string]string     `yaml:"screen_files,omitempty"`
	ReadErrors    map[string][]string   `yaml:"read_errors,omitempty"`
	Git           map[string]EvalGit    `yaml:"git,omitempty"`
	ConfigEdit    *EvalConfig           `yaml:"config_edit,omitempty"`
	ConfigCmds    []string              `yaml:"config_cmds,omitempty"`   // `bee ...`, `config ...` or `cell add ...` hive commands, split on spaces, run against hive.yaml before the tick
	ScheduleCmds  []string              `yaml:"schedule_cmds,omitempty"` // `every ...`, `at ...` or `schedule ...` hive commands, split on spaces, run at the tick's time before the pass
	ContextGate   []EvalGateAction      `yaml:"context_gate,omitempty"`
	Answer        []EvalAnswerAction    `yaml:"answer,omitempty"`
	RestartKeeper bool                  `yaml:"restart_keeper,omitempty"`
	AddCells      []EvalCell            `yaml:"add_cells,omitempty"`
	CancelCells   []int                 `yaml:"cancel_cells,omitempty"`
	DoneCells     []EvalDoneCell        `yaml:"done_cells,omitempty"`
	DropGuard     []string              `yaml:"drop_guard,omitempty"`
	Verify        map[string]EvalVerify `yaml:"verify,omitempty"`
	StayBlocked   map[string]bool       `yaml:"stay_blocked,omitempty"`
	Files         map[string]string     `yaml:"files,omitempty"`        // path relative to the repo -> content, written before the pass with mtime = the tick's time
	RemoveFiles   []string              `yaml:"remove_files,omitempty"` // paths relative to the repo, removed before the pass
}

type EvalVerify struct {
	DelayTicks int    `yaml:"delay_ticks,omitempty"`
	ExitCode   int    `yaml:"exit_code,omitempty"`
	Output     string `yaml:"output,omitempty"`
	TimedOut   bool   `yaml:"timed_out,omitempty"`
}

type EvalGit struct {
	Commits    int               `yaml:"commits"`
	FromMain   int               `yaml:"from_main,omitempty"` // more commits since base that main reaches; the keeper does not count them
	Head       string            `yaml:"head,omitempty"`
	FullHead   string            `yaml:"full_head,omitempty"`
	Dirty      bool              `yaml:"dirty,omitempty"`
	Subject    string            `yaml:"subject,omitempty"`
	Files      []string          `yaml:"files,omitempty"`
	Added      []string          `yaml:"added,omitempty"`
	Sizes      map[string]int64  `yaml:"sizes,omitempty"`
	Diff       string            `yaml:"diff,omitempty"`
	RemoteRefs map[string]string `yaml:"remote_refs,omitempty"`
	// RemoteReflog is the reflog of each remote-tracking ref, newest first, as
	// "SHA SUBJECT" lines (git reflog show --format="%H %gs" REF).
	RemoteReflog map[string][]string `yaml:"remote_reflog,omitempty"`
	// Picks are commits of --after cells of other bees the comb lacks: the
	// keeper cherry-picks them at dispatch. With PickConflict the pick
	// conflicts in those files.
	Picks        []string `yaml:"picks,omitempty"`
	PickConflict []string `yaml:"pick_conflict,omitempty"`
}

type EvalGateAction struct {
	Bee  string `yaml:"bee"`
	Mode string `yaml:"mode"`
}

type EvalAnswerAction struct {
	Bee        string `yaml:"bee"`
	Text       string `yaml:"text,omitempty"`
	DecisionID int    `yaml:"decision_id,omitempty"`
}

type EvalExpect struct {
	Cells             map[int]EvalCellExpect `yaml:"cells,omitempty"`
	Events            []string               `yaml:"events,omitempty"`
	Exhausted         map[string]bool        `yaml:"exhausted,omitempty"`
	ContextGate       map[string]string      `yaml:"context_gate,omitempty"`
	BeeState          map[string]string      `yaml:"bee_state,omitempty"`
	Prompts           []EvalPromptExpect     `yaml:"prompts,omitempty"`
	SentKeys          map[string][]string    `yaml:"sent_keys,omitempty"`
	KeeperLogContains []string               `yaml:"keeper_log_contains,omitempty"`
	StartedModel      map[string]string      `yaml:"started_model,omitempty"` // bee -> model its pane was last started with
}

type EvalCellExpect struct {
	Status       string `yaml:"status,omitempty"`
	Nudges       *int   `yaml:"nudges,omitempty"`
	Bee          string `yaml:"bee,omitempty"`
	From         string `yaml:"from,omitempty"`
	Commit       string `yaml:"commit,omitempty"`
	NoteContains string `yaml:"note_contains,omitempty"`
	Imported     *int   `yaml:"imported,omitempty"` // commits of --after cells of other bees picked into its comb
}

type EvalPromptExpect struct {
	Bee      string   `yaml:"bee"`
	Contains []string `yaml:"contains,omitempty"`
	Exact    []string `yaml:"exact,omitempty"`
}

type EvalFaultDetection struct {
	Case           string `json:"case"`
	FaultTick      int    `json:"fault_tick"`
	DetectedTick   int    `json:"detected_tick"`
	Ticks          int    `json:"ticks"`
	ResolvedTick   int    `json:"resolved_tick,omitempty"`
	TicksToResolve *int   `json:"ticks_to_resolve,omitempty"`
}

type EvalCaseResult struct {
	Name           string   `json:"name"`
	Tags           []string `json:"tags,omitempty"`
	Pass           bool     `json:"pass"`
	Ticks          int      `json:"ticks"`
	FaultTick      int      `json:"fault_tick,omitempty"`
	DetectedTick   int      `json:"detected_tick,omitempty"`
	TicksToDetect  *int     `json:"ticks_to_detect,omitempty"`
	ResolvedTick   int      `json:"resolved_tick,omitempty"`
	TicksToResolve *int     `json:"ticks_to_resolve,omitempty"`
	CascadeRadius  int      `json:"cascade_radius"`
	FalsePositive  bool     `json:"false_positive"`
	Errors         []string `json:"errors,omitempty"`
}

type EvalSummary struct {
	Total           int                  `json:"total"`
	Passed          int                  `json:"passed"`
	Failed          int                  `json:"failed"`
	PassRate        float64              `json:"pass_rate"`
	FaultDetections []EvalFaultDetection `json:"fault_detections,omitempty"`
	CascadeRadius   int                  `json:"cascade_radius"`
	FalsePositives  int                  `json:"false_positives"`
	Cases           []EvalCaseResult     `json:"cases"`
}

func loadEvalCases() ([]EvalCase, error) {
	entries, err := fs.ReadDir(evalCasesFS, "eval/cases")
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var cases []EvalCase
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		b, err := evalCasesFS.ReadFile("eval/cases/" + e.Name())
		if err != nil {
			return nil, err
		}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		var c EvalCase
		if err := dec.Decode(&c); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if c.Name == "" {
			c.Name = strings.TrimSuffix(e.Name(), ".yaml")
		}
		cases = append(cases, c)
	}
	return cases, nil
}

func filterEvalCases(cases []EvalCase, tag, name string) []EvalCase {
	if tag == "" && name == "" {
		return cases
	}
	var out []EvalCase
	for _, c := range cases {
		if name != "" && c.Name != name {
			continue
		}
		if tag != "" && !slices.Contains(c.Tags, tag) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func runEvalSuite(cases []EvalCase, wrapHost func(*fakeHost) Host) EvalSummary {
	sum := EvalSummary{Total: len(cases)}
	for _, c := range cases {
		res := runEvalCase(c, wrapHost)
		sum.Cases = append(sum.Cases, res)
		if res.Pass {
			sum.Passed++
		} else {
			sum.Failed++
		}
		if res.TicksToDetect != nil || res.TicksToResolve != nil {
			ticks := 0
			if res.TicksToDetect != nil {
				ticks = *res.TicksToDetect
			}
			sum.FaultDetections = append(sum.FaultDetections, EvalFaultDetection{
				Case:           res.Name,
				FaultTick:      res.FaultTick,
				DetectedTick:   res.DetectedTick,
				Ticks:          ticks,
				ResolvedTick:   res.ResolvedTick,
				TicksToResolve: res.TicksToResolve,
			})
		}
		sum.CascadeRadius += res.CascadeRadius
		if res.FalsePositive {
			sum.FalsePositives++
		}
	}
	if sum.Total > 0 {
		sum.PassRate = float64(sum.Passed) / float64(sum.Total)
	}
	return sum
}

func runEvalCase(c EvalCase, wrapHost func(*fakeHost) Host) EvalCaseResult {
	res := EvalCaseResult{Name: c.Name, Tags: c.Tags}
	fail := func(msg string, args ...any) EvalCaseResult {
		res.Pass = false
		res.Errors = append(res.Errors, fmt.Sprintf(msg, args...))
		return res
	}

	tmpDir, err := os.MkdirTemp("", "hive-eval-*")
	if err != nil {
		return fail("mkdtemp: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	prevStateDir, hadStateDir := os.LookupEnv("HIVE_STATE_DIR")
	prevAgy, hadAgy := os.LookupEnv("AGY_SETTINGS")
	prevWS, hadWS := os.LookupEnv("HERDR_WORKSPACE_ID")
	prevDelay := startRetryDelay
	prevKeeperWait := keeperStartWait
	prevAnswerPoll, prevAnswerTimeout := answerPollInterval, answerWaitTimeout
	defer func() {
		restoreEnv("HIVE_STATE_DIR", prevStateDir, hadStateDir)
		restoreEnv("AGY_SETTINGS", prevAgy, hadAgy)
		restoreEnv("HERDR_WORKSPACE_ID", prevWS, hadWS)
		startRetryDelay = prevDelay
		keeperStartWait = prevKeeperWait
		answerPollInterval = prevAnswerPoll
		answerWaitTimeout = prevAnswerTimeout
	}()

	startRetryDelay = 0
	keeperStartWait = 0
	answerPollInterval = time.Millisecond
	answerWaitTimeout = 10 * time.Millisecond
	_ = os.Setenv("HIVE_STATE_DIR", filepath.Join(tmpDir, "state"))
	agyPath := filepath.Join(tmpDir, "agy.json")
	_ = os.Setenv("AGY_SETTINGS", agyPath)
	_ = os.Setenv("HERDR_WORKSPACE_ID", "eval-ws")
	if err := os.WriteFile(agyPath, []byte("{}"), 0o644); err != nil {
		return fail("write agy settings: %v", err)
	}

	repoDir := filepath.Join(tmpDir, "repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		return fail("mkdir repo: %v", err)
	}
	for _, r := range c.Config.Repos {
		if r != "auto" {
			if err := os.MkdirAll(filepath.Join(repoDir, r, ".git"), 0o755); err != nil {
				return fail("mkdir subrepo %s: %v", r, err)
			}
		}
	}

	cfgPath := filepath.Join(repoDir, "hive.yaml")
	if err := writeEvalConfig(cfgPath, repoDir, filepath.Join(tmpDir, "combs"), c.Config); err != nil {
		return fail("write config: %v", err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return fail("load config: %v", err)
	}

	f := newFake()
	f.screens = map[string]string{}
	f.gitOut["rev-parse HEAD"] = "base111"
	if !c.NoQueen {
		f.status["eval-queen"] = "idle"
	}
	if c.Adopt {
		info := &agentInfo{Agent: "omp", Name: "eval-queen", Status: "idle", PaneID: "w1:p1", TabID: "w1:t1", CWD: repoDir, WorkspaceID: "w1"}
		info.AgentSession.Agent = cfg.Queen.Harness
		f.infos = map[string]*agentInfo{"w1:p1": info, "eval-queen": info}
		f.gitOut["rev-parse --show-toplevel"] = repoDir
		if _, err := adopt(f, adoptOpts{Pane: "w1:p1", ConfigPath: cfgPath}); err != nil {
			return fail("adopt: %v", err)
		}
		f.status["eval-queen"] = "idle"
	}
	if c.QueenTranscript != "" {
		if f.infos == nil {
			f.infos = map[string]*agentInfo{}
		}
		info := f.infos["eval-queen"]
		if info == nil {
			info = &agentInfo{Agent: "omp", Name: "eval-queen", Status: "idle"}
			f.infos["eval-queen"] = info
		}
		info.AgentSession.Agent, info.AgentSession.Kind = "omp", "path"
		info.AgentSession.Value = filepath.Join(repoDir, filepath.FromSlash(c.QueenTranscript))
	}
	stayBlocked := map[string]bool{}
	f.sendKeyFn = func(name string, keys ...string) error {
		if stayBlocked[name] {
			return nil
		}
		if f.status[name] == "blocked" {
			f.status[name] = "idle"
		}
		return nil
	}

	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	if err := Mutate(cfg.Project, cfgPath, true, func(st *State) error {
		if !c.NoQueen && !c.Adopt {
			st.Bees["queen"] = &Bee{Bee: "queen", Agent: "eval-queen", Harness: cfg.Queen.Harness, CWD: cfg.Repo}
		}
		if c.Adopt {
			w, started, err := Spawn(f, cfg, st, "queen")
			if err != nil {
				return fmt.Errorf("up after adopt: %w", err)
			}
			if started || w == nil || !w.Adopted {
				return fmt.Errorf("expected adopted queen reuse, got started=%v w=%+v", started, w)
			}
		}
		if len(c.Bees) > 0 {
			for name, eb := range c.Bees {
				harness := eb.Harness
				if harness == "" {
					if spec, ok := cfg.Bees[name]; ok {
						harness = spec.Harness
					} else {
						harness = "omp"
					}
				}
				cwd := eb.CWD
				switch cwd {
				case "":
					cwd = "/wt/" + name
				case "$REPO":
					cwd = cfg.Repo
				case "$TEMP":
					cwd = filepath.Join(tmpDir, "bees", name)
					if err := os.MkdirAll(cwd, 0o755); err != nil {
						return err
					}
				}
				comb := eb.Comb
				if comb == "" && cwd != cfg.Repo {
					comb = cwd
				}
				branch := eb.Branch
				if branch == "" && comb != "" {
					branch = "hive/" + name + "-1"
				}
				agent := "eval-" + name
				st.Bees[name] = &Bee{
					Bee: name, Agent: agent, Harness: harness,
					CWD: cwd, Comb: comb, Branch: branch, Subs: eb.Subs,
					Exhausted: eb.Exhausted, ContextGate: eb.ContextGate,
				}
				status := eb.Status
				if status == "" {
					status = "idle"
				}
				f.status[agent] = status
				for _, sub := range eb.Subs {
					f.dirOut[filepath.Join(cwd, sub)+"|rev-parse HEAD"] = sub + "-base"
				}
			}
		} else {
			names := make([]string, 0, len(cfg.Bees))
			for n, spec := range cfg.Bees {
				if !spec.Dormant {
					names = append(names, n)
				}
			}
			sort.Strings(names)
			for _, name := range names {
				spec := cfg.Bees[name]
				agent := "eval-" + name
				cwd := "/wt/" + name
				comb := cwd
				branch := "hive/" + name + "-1"
				if !spec.Comb {
					cwd, comb, branch = cfg.Repo, "", ""
				}
				subs, _ := cfg.SubRepos()
				st.Bees[name] = &Bee{
					Bee: name, Agent: agent, Harness: spec.Harness,
					CWD: cwd, Comb: comb, Branch: branch, Subs: subs,
					Launch: &BeeLaunch{Model: spec.Model, Args: agentArgs(spec)},
				}
				f.status[agent] = "idle"
				for _, sub := range subs {
					f.dirOut[filepath.Join(cwd, sub)+"|rev-parse HEAD"] = sub + "-base"
				}
			}
		}

		maxID := 0
		if len(c.Cells) > 0 {
			for _, ec := range c.Cells {
				cell := toStateCell(ec, now)
				st.Cells = append(st.Cells, cell)
				if cell.ID > maxID {
					maxID = cell.ID
				}
			}
		} else {
			defaultBee := firstWorkerBee(st)
			cell := &Cell{ID: 1, Title: "eval cell", Bee: defaultBee, Created: now}
			if err := cell.transition(CellTodo); err != nil {
				return err
			}
			st.Cells = []*Cell{cell}
			maxID = 1
		}
		st.NextCellID = maxID + 1
		return nil
	}); err != nil {
		return fail("init state: %v", err)
	}

	var h Host = f
	if wrapHost != nil {
		h = wrapHost(f)
	}

	var logBuf, outBuf bytes.Buffer
	eventsPath := filepath.Join(projectDir(cfg.Project), "events.jsonl")
	k := &keeper{
		h:      h,
		path:   cfgPath,
		cfg:    cfg,
		events: eventsPath,
		log:    &logBuf,
		out:    &outBuf,
	}

	totalTicks := c.Ticks
	if len(c.Script) > totalTicks {
		totalTicks = len(c.Script)
	}
	if totalTicks == 0 {
		return fail("case has 0 ticks")
	}
	res.Ticks = totalTicks

	stepByTick := map[int]EvalStep{}
	for idx, s := range c.Script {
		t := s.Tick
		if t == 0 {
			t = idx + 1
		}
		stepByTick[t] = s
	}

	var preFaultStatus map[int]string
	detectedTick := 0
	resolvedTick := 0
	faultCell := c.FaultCell
	if faultCell == 0 {
		faultCell = 1
	}
	prevEventCount := 0

	for tickNum := 1; tickNum <= totalTicks; tickNum++ {
		step := stepByTick[tickNum]
		if step.Advance != "" {
			d, err := time.ParseDuration(step.Advance)
			if err != nil {
				return fail("tick %d: invalid advance %q: %v", tickNum, step.Advance, err)
			}
			now = now.Add(d)
		} else if tickNum > 1 {
			now = now.Add(time.Second)
		}

		if step.ConfigEdit != nil {
			if err := writeEvalConfig(cfgPath, repoDir, filepath.Join(tmpDir, "combs"), *step.ConfigEdit); err != nil {
				return fail("tick %d: config_edit: %v", tickNum, err)
			}
		}
		for _, line := range step.ConfigCmds {
			if err := runEvalConfigCmd(h, cfgPath, line); err != nil {
				return fail("tick %d: config_cmds %q: %v", tickNum, line, err)
			}
		}
		for _, line := range step.ScheduleCmds {
			if err := runEvalScheduleCmd(h, cfgPath, line, now); err != nil {
				return fail("tick %d: schedule_cmds %q: %v", tickNum, line, err)
			}
		}

		if step.RestartKeeper {
			reloadedCfg, err := LoadConfig(cfgPath)
			if err != nil {
				return fail("tick %d: restart_keeper load config: %v", tickNum, err)
			}
			k = &keeper{
				h:      h,
				path:   cfgPath,
				cfg:    reloadedCfg,
				events: eventsPath,
				log:    &logBuf,
				out:    &outBuf,
			}
		}

		if len(step.AddCells) > 0 {
			if err := Mutate(cfg.Project, cfgPath, false, func(st *State) error {
				for _, ec := range step.AddCells {
					cell := toStateCell(ec, now)
					st.Cells = append(st.Cells, cell)
					if cell.ID >= st.NextCellID {
						st.NextCellID = cell.ID + 1
					}
				}
				return nil
			}); err != nil {
				return fail("tick %d: add_cells: %v", tickNum, err)
			}
		}

		if len(step.DoneCells) > 0 {
			if err := Mutate(cfg.Project, cfgPath, false, func(st *State) error {
				for _, dc := range step.DoneCells {
					ev, err := doneCell(h, st, dc.ID, dc.Commit, now)
					if err != nil {
						return err
					}
					if err := appendEvents(eventsPath, []Event{ev}); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return fail("tick %d: done_cells: %v", tickNum, err)
			}
		}

		if len(step.CancelCells) > 0 {
			if err := Mutate(cfg.Project, cfgPath, false, func(st *State) error {
				for _, id := range step.CancelCells {
					bee, _, err := cancelCell(h, st, id, "", false)
					if err != nil {
						return err
					}
					if err := appendEvents(eventsPath, []Event{{
						Time:   now,
						Type:   "cancelled",
						CellID: id,
						Bee:    bee,
						Msg:    "cancelled",
					}}); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return fail("tick %d: cancel_cells: %v", tickNum, err)
			}
		}

		if len(step.ContextGate) > 0 {
			cur, err := LoadConfig(cfgPath) // hive compact|reset|keep read hive.yaml as it is now
			if err != nil {
				return fail("tick %d: context_gate load config: %v", tickNum, err)
			}
			if err := Mutate(cfg.Project, cfgPath, false, func(st *State) error {
				for _, act := range step.ContextGate {
					if _, _, err := gateCommand(h, cur, st, act.Bee, act.Mode); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return fail("tick %d: context_gate: %v", tickNum, err)
			}
		}

		if len(step.Answer) > 0 {
			if err := Mutate(cfg.Project, cfgPath, false, func(st *State) error {
				for _, act := range step.Answer {
					if err := answerBee(h, st, act.Bee, act.Text, act.DecisionID, now); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return fail("tick %d: answer: %v", tickNum, err)
			}
		}

		stSnap, err := View(cfg.Project)
		if err != nil {
			return fail("tick %d: view state: %v", tickNum, err)
		}

		for _, bee := range step.DropGuard {
			if w, ok := stSnap.Bees[bee]; ok && w != nil {
				if err := os.WriteFile(filepath.Join(w.CWD, "lefthook.yml"), []byte("pre-push:\n  commands:\n"), 0o644); err != nil {
					return fail("tick %d: drop_guard: %v", tickNum, err)
				}
			}
		}

		for _, rel := range step.RemoveFiles {
			if err := os.Remove(filepath.Join(repoDir, filepath.FromSlash(rel))); err != nil {
				return fail("tick %d: remove_files %s: %v", tickNum, rel, err)
			}
		}
		for _, rel := range sortedKeys(step.Files) {
			p := filepath.Join(repoDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return fail("tick %d: files %s: %v", tickNum, rel, err)
			}
			if err := os.WriteFile(p, []byte(step.Files[rel]), 0o644); err != nil {
				return fail("tick %d: files %s: %v", tickNum, rel, err)
			}
			if err := os.Chtimes(p, now, now); err != nil {
				return fail("tick %d: files %s: %v", tickNum, rel, err)
			}
		}

		for bee, stay := range step.StayBlocked {
			stayBlocked[evalAgentName(stSnap, bee)] = stay
		}
		for bee, status := range step.Status {
			agent := evalAgentName(stSnap, bee)
			if status == "gone" {
				delete(f.status, agent)
			} else {
				f.status[agent] = status
			}
		}
		for bee, rel := range step.ScreenFiles {
			b, err := evalCasesFS.ReadFile("eval/screens/" + filepath.ToSlash(rel))
			if err != nil {
				return fail("tick %d: screen_files[%s] (%s): %v", tickNum, bee, rel, err)
			}
			f.screens[evalAgentName(stSnap, bee)] = string(b)
		}
		for bee, screen := range step.Screens {
			f.screens[evalAgentName(stSnap, bee)] = screen
		}
		for bee, msgs := range step.ReadErrors {
			if f.readErrs == nil {
				f.readErrs = map[string][]error{}
			}
			agent := evalAgentName(stSnap, bee)
			for _, m := range msgs {
				f.readErrs[agent] = append(f.readErrs[agent], fmt.Errorf("%s", m))
			}
		}
		for key, g := range step.Git {
			applyEvalGit(f, stSnap, key, g)
		}
		for cmd, v := range step.Verify {
			if f.verifyRes == nil {
				f.verifyRes = map[string]fakeVerifyResult{}
			}
			f.verifyRes[cmd] = fakeVerifyResult{
				delayTicks: v.DelayTicks,
				exitCode:   v.ExitCode,
				output:     v.Output,
				timedOut:   v.TimedOut,
			}
		}

		if c.FaultTick == tickNum {
			preFaultStatus = map[int]string{}
			for _, cell := range stSnap.Cells {
				preFaultStatus[cell.ID] = cell.Status
			}
		}

		if err := k.pass(now); err != nil {
			return fail("tick %d: keeper pass: %v", tickNum, err)
		}

		evs := readEvents(eventsPath)
		if c.FaultTick > 0 && tickNum >= c.FaultTick && detectedTick == 0 {
			for _, ev := range evs[prevEventCount:] {
				if ev.Type == "nudged" || ev.Type == "blocked" || ev.Type == "swarm" {
					detectedTick = tickNum
					break
				}
			}
		}
		if c.FaultTick > 0 && tickNum >= c.FaultTick && resolvedTick == 0 {
			if stAfter, err := View(cfg.Project); err == nil {
				for _, cell := range stAfter.Cells {
					if cell.ID == faultCell && (cell.Status == CellDone || cell.Status == CellBlocked || cell.Status == CellCancelled) {
						resolvedTick = tickNum
						break
					}
				}
			}
		}
		prevEventCount = len(evs)
	}

	st, err := View(cfg.Project)
	if err != nil {
		return fail("final view: %v", err)
	}
	evs := readEvents(eventsPath)

	if c.FaultTick > 0 {
		res.FaultTick = c.FaultTick
		res.DetectedTick = detectedTick
		if detectedTick > 0 {
			d := detectedTick - c.FaultTick
			res.TicksToDetect = &d
		}
		res.ResolvedTick = resolvedTick
		if resolvedTick > 0 {
			r := resolvedTick - c.FaultTick
			res.TicksToResolve = &r
		}
		for _, cell := range st.Cells {
			if cell.ID == faultCell {
				continue
			}
			prev := preFaultStatus[cell.ID]
			if cell.Status != prev && (cell.Status == CellBlocked || cell.From != "") {
				res.CascadeRadius++
			}
		}
	}

	// False positives check.
	if slices.Contains(c.MustNotTrigger, "quota") {
		for _, ev := range evs {
			if ev.Type == "swarm" {
				res.FalsePositive = true
			}
		}
		for _, w := range st.Bees {
			if w.Exhausted {
				res.FalsePositive = true
			}
		}
	}
	if slices.Contains(c.MustNotTrigger, "nudge") {
		for _, ev := range evs {
			if ev.Type == "nudged" {
				res.FalsePositive = true
			}
		}
	}

	// Grade expectations.
	for id, exp := range c.Expect.Cells {
		cell := st.cell(id)
		if cell == nil {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d missing", id))
			continue
		}
		if exp.Status != "" && cell.Status != exp.Status {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d status=%q, want %q", id, cell.Status, exp.Status))
		}
		if exp.Nudges != nil && cell.Nudges != *exp.Nudges {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d nudges=%d, want %d", id, cell.Nudges, *exp.Nudges))
		}
		if exp.Bee != "" && cell.Bee != exp.Bee {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d bee=%q, want %q", id, cell.Bee, exp.Bee))
		}
		if exp.From != "" && cell.From != exp.From {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d from=%q, want %q", id, cell.From, exp.From))
		}
		if exp.Commit != "" && cell.Commit != exp.Commit {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d commit=%q, want %q", id, cell.Commit, exp.Commit))
		}
		if exp.NoteContains != "" && !strings.Contains(cell.Note, exp.NoteContains) {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d note=%q, want substring %q", id, cell.Note, exp.NoteContains))
		}
		if exp.Imported != nil && len(cell.Imported) != *exp.Imported {
			res.Errors = append(res.Errors, fmt.Sprintf("cell #%d imported=%q, want %d", id, cell.Imported, *exp.Imported))
		}
	}

	if c.Expect.Events != nil {
		gotTypes := make([]string, len(evs))
		for i, ev := range evs {
			gotTypes[i] = ev.Type
		}
		if !slices.Equal(gotTypes, c.Expect.Events) {
			res.Errors = append(res.Errors, fmt.Sprintf("events=%v, want %v", gotTypes, c.Expect.Events))
		}
	}

	for bee, want := range c.Expect.Exhausted {
		w, ok := st.Bees[bee]
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q missing for exhausted check", bee))
			continue
		}
		if w.Exhausted != want {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q exhausted=%v, want %v", bee, w.Exhausted, want))
		}
	}

	for bee, want := range c.Expect.ContextGate {
		w, ok := st.Bees[bee]
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q missing for context_gate check", bee))
			continue
		}
		if w.ContextGate != want {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q context_gate=%q, want %q", bee, w.ContextGate, want))
		}
	}

	for bee, want := range c.Expect.BeeState {
		w, ok := st.Bees[bee]
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q missing for bee_state check", bee))
			continue
		}
		if got := beeState(f, cfg, st, w); got != want {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q state=%q, want %q", bee, got, want))
		}
	}

	for bee, want := range c.Expect.StartedModel {
		w, ok := st.Bees[bee]
		switch {
		case !ok:
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q missing for started_model check", bee))
		case w.Launch == nil:
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q has no launch record, want started_model %q", bee, want))
		case w.Launch.Model != want:
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q started_model=%q, want %q", bee, w.Launch.Model, want))
		}
	}

	for _, pe := range c.Expect.Prompts {
		agent := evalAgentName(st, pe.Bee)
		got := f.promptsTo(agent)
		for _, sub := range pe.Contains {
			found := false
			for _, p := range got {
				if strings.Contains(p, sub) {
					found = true
					break
				}
			}
			if !found {
				res.Errors = append(res.Errors, fmt.Sprintf("bee %q prompts %v missing %q", pe.Bee, got, sub))
			}
		}
		if pe.Exact != nil && !slices.Equal(got, pe.Exact) {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q prompts=%v, want %v", pe.Bee, got, pe.Exact))
		}
	}

	for bee, want := range c.Expect.SentKeys {
		agent := evalAgentName(st, bee)
		prefix := agent + ":"
		var got []string
		for _, sk := range f.sentKeys {
			if strings.HasPrefix(sk, prefix) {
				got = append(got, strings.TrimPrefix(sk, prefix))
			}
		}
		if !slices.Equal(got, want) {
			res.Errors = append(res.Errors, fmt.Sprintf("bee %q sent_keys=%v, want %v", bee, got, want))
		}
	}

	for _, sub := range c.Expect.KeeperLogContains {
		if !strings.Contains(logBuf.String(), sub) {
			res.Errors = append(res.Errors, fmt.Sprintf("keeper log %q missing %q", logBuf.String(), sub))
		}
	}

	for _, sub := range c.Expect.KeeperLogContains {
		if !strings.Contains(logBuf.String(), sub) {
			res.Errors = append(res.Errors, fmt.Sprintf("keeper log %q missing %q", logBuf.String(), sub))
		}
	}

	if res.FalsePositive {
		res.Errors = append(res.Errors, "false positive: triggered forbidden quota or nudge")
	}

	res.Pass = len(res.Errors) == 0
	return res
}

func restoreEnv(k, v string, had bool) {
	if had {
		_ = os.Setenv(k, v)
	} else {
		_ = os.Unsetenv(k)
	}
}

// runEvalConfigCmd runs one `bee ...`, `config ...` or `cell add ...` command
// of a step's config_cmds against the case's hive.yaml, as the queen would.
func runEvalConfigCmd(h Host, cfgPath, line string) error {
	args := strings.Fields(line)
	if len(args) == 0 {
		return fmt.Errorf("empty command")
	}
	x := cio{h: h, in: strings.NewReader(""), out: io.Discard, err: io.Discard}
	rest := append(args[1:], "-c", cfgPath)
	switch args[0] {
	case "bee":
		return x.bee(rest)
	case "config":
		return x.config(rest)
	case "cell":
		if len(rest) > 0 && rest[0] == "add" {
			return x.cellAdd(rest[1:])
		}
	}
	return fmt.Errorf("config_cmds runs bee, config and cell add commands, not %q", strings.Join(args[:min(2, len(args))], " "))
}

// runEvalScheduleCmd runs one hive every|at|schedule command at now.
func runEvalScheduleCmd(h Host, cfgPath, line string, now time.Time) error {
	args := strings.Fields(line)
	if len(args) == 0 {
		return fmt.Errorf("empty command")
	}
	x := cio{h: h, out: io.Discard, err: io.Discard}
	rest := append(args[1:], "-c", cfgPath)
	switch args[0] {
	case jobEvery, jobAt:
		return x.scheduleAdd(args[0], rest, now)
	case "schedule":
		return x.schedule(rest, now)
	}
	return fmt.Errorf("schedule_cmds runs every, at and schedule commands, not %q", args[0])
}

func writeEvalConfig(path, repoDir, combsRoot string, ec EvalConfig) error {
	bees := ec.Bees
	if len(bees) == 0 {
		bees = map[string]BeeSpec{
			"dev": {Harness: "omp", Permissions: "yolo", Comb: true},
		}
	}
	cfg := Config{
		Version:     1,
		Project:     "eval",
		Repo:        repoDir,
		Workspace:   "eval-ws",
		Repos:       ec.Repos,
		Combs:       Combs{Root: combsRoot, Base: "HEAD"},
		Queen:       BeeSpec{Harness: "omp", Permissions: "yolo"},
		Bees:        bees,
		Quota:       ec.Quota,
		ContextGate: ec.ContextGate,
		Guards:      ec.Guards,
	}
	b, err := yaml.Marshal(&cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func toStateCell(ec EvalCell, now time.Time) *Cell {
	status := ec.Status
	if status == "" {
		status = CellTodo
	}
	dispatched := time.Time{}
	if ec.DispatchedOffset != "" {
		if d, err := time.ParseDuration(ec.DispatchedOffset); err == nil {
			dispatched = now.Add(d)
		}
	}
	return &Cell{
		ID:         ec.ID,
		Title:      ec.Title,
		Bee:        ec.Bee,
		After:      ec.After,
		Status:     status,
		Base:       ec.Base,
		SubBases:   ec.SubBases,
		SawWorking: ec.SawWorking,
		Nudges:     ec.Nudges,
		Verify:     ec.Verify,
		Allow:      ec.Allow,
		Deny:       ec.Deny,
		NoCommit:   ec.NoCommit,
		Report:     ec.Report,
		Context:    ec.Context,
		Parallel:   ec.Parallel,
		Created:    now,
		Dispatched: dispatched,
	}
}

func firstWorkerBee(st *State) string {
	var names []string
	for n := range st.Bees {
		if n != "queen" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

func evalAgentName(st *State, bee string) string {
	if w, ok := st.Bees[bee]; ok {
		return w.Agent
	}
	return "eval-" + bee
}

func applyEvalGit(f *fakeHost, st *State, key string, g EvalGit) {
	head := g.Head
	if head == "" {
		if g.Commits > 0 {
			head = "abc1234"
		} else {
			head = "base111"
		}
	}
	porcelain := ""
	if g.Dirty {
		porcelain = " M file.go"
	}
	subject := g.Subject
	if subject == "" {
		subject = "feat: ok"
	}
	filesOut := strings.Join(g.Files, "\n")
	addedList := g.Added
	if len(addedList) == 0 && len(g.Sizes) > 0 {
		for p := range g.Sizes {
			addedList = append(addedList, p)
		}
		sort.Strings(addedList)
	}
	addedOut := strings.Join(addedList, "\n")
	var treeLines []string
	for p, sz := range g.Sizes {
		treeLines = append(treeLines, fmt.Sprintf("100644 blob deadbeef %d\t%s", sz, p))
	}
	sort.Strings(treeLines)
	treeOut := strings.Join(treeLines, "\n")

	var refLines []string
	if len(g.RemoteRefs) > 0 {
		refNames := make([]string, 0, len(g.RemoteRefs))
		for r := range g.RemoteRefs {
			refNames = append(refNames, r)
		}
		sort.Strings(refNames)
		for _, r := range refNames {
			refLines = append(refLines, r+" "+g.RemoteRefs[r])
		}
	}
	refsOut := strings.Join(refLines, "\n")

	if key == "*" || key == "default" {
		f.gitOut["rev-list --count base111..HEAD"] = strconv.Itoa(g.Commits)
		f.gitOut["rev-parse --short HEAD"] = head
		if g.FullHead != "" {
			f.gitOut["rev-parse HEAD"] = g.FullHead
		}
		f.gitOut["status --porcelain"] = porcelain
		f.gitOut["log -1 --format=%s HEAD"] = subject
		f.gitOut["diff --name-only base111..HEAD"] = filesOut
		f.gitOut["diff --name-only --diff-filter=d base111..HEAD"] = filesOut
		f.gitOut["diff --name-only --diff-filter=A base111..HEAD"] = addedOut
		f.gitOut["ls-tree -r -l HEAD"] = treeOut
		f.gitOut["diff -U0 --no-color base111..HEAD"] = g.Diff
		if g.RemoteRefs != nil {
			f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = refsOut
		}
		for ref, lines := range g.RemoteReflog {
			f.gitOut[evalReflogCmd(ref)] = strings.Join(lines, "\n")
		}
		evalFromMain(func(k, v string) { f.gitOut[k] = v }, "base111", head, g, filesOut, addedOut)
		return
	}
	var dir, base string
	if w, ok := st.Bees[key]; ok {
		dir = w.CWD
		base = runningCellBase(st, key, "base111")
		if w.Branch != "" {
			f.dirOut[dir+"|symbolic-ref --short -q HEAD"] = w.Branch
		}
	} else if parts := strings.SplitN(key, "/", 2); len(parts) == 2 {
		if w, ok := st.Bees[parts[0]]; ok {
			dir = filepath.Join(w.CWD, parts[1])
			base = runningCellSubBase(st, parts[0], parts[1], parts[1]+"-base")
		}
	} else {
		for _, w := range st.Bees {
			if w.Bee == "queen" {
				continue
			}
			if slices.Contains(w.Subs, key) {
				dir = w.SubDir(key)
				base = runningCellSubBase(st, w.Bee, key, key+"-base")
				break
			}
		}
	}
	if dir == "" {
		return
	}
	f.dirOut[dir+"|rev-list --count "+base+"..HEAD"] = strconv.Itoa(g.Commits)
	f.dirOut[dir+"|rev-parse --short HEAD"] = head
	if g.FullHead != "" {
		f.dirOut[dir+"|rev-parse HEAD"] = g.FullHead
	}
	f.dirOut[dir+"|status --porcelain"] = porcelain
	f.dirOut[dir+"|log -1 --format=%s HEAD"] = subject
	f.dirOut[dir+"|diff --name-only "+base+"..HEAD"] = filesOut
	f.dirOut[dir+"|diff --name-only --diff-filter=d "+base+"..HEAD"] = filesOut
	f.dirOut[dir+"|diff --name-only --diff-filter=A "+base+"..HEAD"] = addedOut
	f.dirOut[dir+"|ls-tree -r -l HEAD"] = treeOut
	f.dirOut[dir+"|diff -U0 --no-color "+base+"..HEAD"] = g.Diff
	if g.RemoteRefs != nil {
		f.dirOut[dir+"|for-each-ref --format=%(refname) %(objectname) refs/remotes"] = refsOut
	}
	for ref, lines := range g.RemoteReflog {
		f.dirOut[dir+"|"+evalReflogCmd(ref)] = strings.Join(lines, "\n")
	}
	evalFromMain(func(k, v string) { f.dirOut[dir+"|"+k] = v }, base, head, g, filesOut, addedOut)
	evalPicks(f, dir, g)
}

// evalPicks makes the comb at dir lack each of g.Picks: the keeper
// cherry-picks them at dispatch, or the pick conflicts in g.PickConflict.
func evalPicks(f *fakeHost, dir string, g EvalGit) {
	for _, sha := range g.Picks {
		f.dirOut[dir+"|cherry HEAD "+sha+" "+sha+"^"] = "+ " + sha
		f.dirOut[dir+"|log -1 --format=%h --fixed-strings --grep=cherry picked from commit "+sha+" HEAD"] = ""
		if len(g.PickConflict) == 0 {
			f.dirOut[dir+"|cherry-pick "+sha] = ""
			continue
		}
		if f.dirErr == nil {
			f.dirErr = map[string]string{}
		}
		f.dirErr[dir+"|cherry-pick "+sha] = "CONFLICT (content)"
		f.dirOut[dir+"|diff --name-only --diff-filter=U"] = strings.Join(g.PickConflict, "\n")
		f.dirOut[dir+"|cherry-pick --abort"] = ""
	}
}

// evalReflogCmd is the git command line the keeper reads a remote-tracking
// ref reflog with (remoteRefUpdates).
func evalReflogCmd(ref string) string {
	return "reflog show --format=%H %gs " + ref + " --"
}

// evalFromMain puts g.FromMain commits from main between base and HEAD: the
// keeper counts g.Commits and diffs the cell's commit (head^..HEAD) for the
// contract guards.
func evalFromMain(set func(k, v string), base, head string, g EvalGit, filesOut, addedOut string) {
	if g.FromMain == 0 {
		return
	}
	set("rev-list --count "+base+"..HEAD", strconv.Itoa(g.Commits+g.FromMain))
	set("rev-parse --verify --quiet refs/heads/main", "main000")
	set("rev-list --count HEAD ^refs/heads/main ^"+base, strconv.Itoa(g.Commits))
	set("diff --name-only "+head+"^..HEAD", filesOut)
	set("diff --name-only --diff-filter=d "+head+"^..HEAD", filesOut)
	set("diff --name-only --diff-filter=A "+head+"^..HEAD", addedOut)
	set("diff -U0 --no-color "+head+"^..HEAD", g.Diff)
}

func runningCellBase(st *State, bee, fallback string) string {
	for _, c := range st.Cells {
		if c.Bee == bee && c.Status == CellRunning && c.Base != "" {
			return c.Base
		}
	}
	return fallback
}

func runningCellSubBase(st *State, bee, sub, fallback string) string {
	for _, c := range st.Cells {
		if c.Bee == bee && c.Status == CellRunning {
			if b, ok := c.SubBases[sub]; ok && b != "" {
				return b
			}
		}
	}
	return fallback
}

func cmdEval(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "grade":
			return cmdEvalGrade(args[1:])
		case "real":
			return cmdEvalReal(args[1:])
		case "compare":
			return cmdEvalCompare(args[1:])
		case "plan":
			return cmdEvalPlan(args[1:])
		case "run":
			return cmdEvalRun(args[1:])
		}
	}
	c := newCommon("eval")
	tag := c.fs.String("tag", "", "filter cases by tag")
	name := c.fs.String("case", "", "filter cases by name")
	list := c.fs.Bool("list", false, "list available cases")
	asJSON := c.fs.Bool("json", false, "output JSON")
	capture := c.fs.String("capture", "", "capture sanitized screen fixture for BEE")
	state := c.fs.String("state", "", "fixture state name (default: bee status or captured)")
	lines := c.fs.Int("n", 40, "number of lines to capture")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if *capture != "" {
		if len(pos) > 0 {
			return fmt.Errorf("unexpected arguments: %v", pos)
		}
		cfg, _, err := c.load()
		if err != nil {
			return err
		}
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		outPath, err := captureScreen(realHost{}, cfg, st, os.Getenv("HERDR_PANE_ID"), *capture, *state, *lines)
		if err != nil {
			return err
		}
		fmt.Println(outPath)
		return nil
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	cases, err := loadEvalCases()
	if err != nil {
		return err
	}
	cases = filterEvalCases(cases, *tag, *name)
	if *list {
		if *asJSON {
			type item struct {
				Name string   `json:"name"`
				Tags []string `json:"tags,omitempty"`
			}
			var items []item
			for _, c := range cases {
				items = append(items, item{Name: c.Name, Tags: c.Tags})
			}
			return json.NewEncoder(os.Stdout).Encode(items)
		}
		for _, c := range cases {
			fmt.Printf("%-28s [%s]\n", c.Name, strings.Join(c.Tags, ", "))
		}
		return nil
	}
	if len(cases) == 0 {
		return fmt.Errorf("no eval cases matched")
	}

	sum := runEvalSuite(cases, nil)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(sum); err != nil {
			return err
		}
		if sum.Failed > 0 {
			os.Exit(1)
		}
		return nil
	}

	for _, r := range sum.Cases {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Printf("%-4s %-28s (%d ticks)\n", status, r.Name, r.Ticks)
		for _, e := range r.Errors {
			fmt.Printf("     - %s\n", e)
		}
	}
	fmt.Printf("\nSummary: %d/%d passed (%.1f%%), cascade_radius=%d, false_positives=%d\n",
		sum.Passed, sum.Total, sum.PassRate*100, sum.CascadeRadius, sum.FalsePositives)
	if len(sum.FaultDetections) > 0 {
		var parts []string
		var rparts []string
		for _, fd := range sum.FaultDetections {
			parts = append(parts, fmt.Sprintf("%s=%dt", fd.Case, fd.Ticks))
			if fd.TicksToResolve != nil {
				rparts = append(rparts, fmt.Sprintf("%s=%dt", fd.Case, *fd.TicksToResolve))
			}
		}
		fmt.Printf("Fault-to-detection ticks: %s\n", strings.Join(parts, ", "))
		if len(rparts) > 0 {
			fmt.Printf("Fault-to-resolve ticks (ticks_to_resolve): %s\n", strings.Join(rparts, ", "))
		}
	}
	if sum.Failed > 0 {
		os.Exit(1)
	}
	return nil
}

var (
	macHomeRe   = regexp.MustCompile(`/Users/[^/\s:'"` + "`" + `)]+`)
	linuxHomeRe = regexp.MustCompile(`/home/[^/\s:'"` + "`" + `)]+`)
	emailRe     = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// sanitizeScreen removes home directory paths and email addresses from
// captured pane output so fixtures are safe for a public repository.
func sanitizeScreen(s, homeDir string) string {
	if homeDir != "" && homeDir != "/" {
		s = strings.ReplaceAll(s, homeDir, "/home/user")
	}
	s = macHomeRe.ReplaceAllString(s, "/home/user")
	s = linuxHomeRe.ReplaceAllString(s, "/home/user")
	s = emailRe.ReplaceAllString(s, "<email>")
	return s
}

func captureScreen(h Host, cfg *Config, st *State, selfPane, bee, state string, lines int) (string, error) {
	if bee == "" {
		return "", fmt.Errorf("usage: hive eval --capture BEE [--state STATE] [-n LINES]")
	}
	if bee == "queen" {
		return "", fmt.Errorf("refusing to capture the queen's own pane")
	}
	w, err := beeOf(st, bee)
	if err != nil {
		return "", err
	}
	if selfPane != "" && w.Pane == selfPane {
		return "", fmt.Errorf("refusing to capture the queen's own pane (%s)", selfPane)
	}
	if q, ok := st.Bees["queen"]; ok && q.Pane != "" && w.Pane == q.Pane {
		return "", fmt.Errorf("refusing to capture the queen's own pane (%s)", q.Pane)
	}
	if selfPane != "" && w.Pane == "" {
		if info, err := h.AgentInfo(w.Agent); err == nil && info != nil && info.PaneID == selfPane {
			return "", fmt.Errorf("refusing to capture the queen's own pane (%s)", selfPane)
		}
	}
	if lines <= 0 {
		lines = 40
	}
	raw, err := h.AgentRead(w.Agent, lines)
	if err != nil {
		return "", err
	}
	if state == "" {
		if status, err := h.AgentStatus(w.Agent); err == nil && (status == "idle" || status == "working") {
			state = status
		} else {
			state = "captured"
		}
	}
	if strings.ContainsAny(state, `/\`) || state == "." || state == ".." || strings.Contains(state, "..") {
		return "", fmt.Errorf("invalid state name %q", state)
	}
	home, _ := os.UserHomeDir()
	sanitized := sanitizeScreen(raw, home)
	if sanitized != "" && !strings.HasSuffix(sanitized, "\n") {
		sanitized += "\n"
	}
	rel := filepath.Join("cmd", "hive", "eval", "screens", w.Harness, state+".txt")
	outPath := filepath.Join(cfg.Repo, rel)
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(outPath, []byte(sanitized), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}
