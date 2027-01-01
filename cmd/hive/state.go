package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Bee struct {
	Bee     string             `json:"bee"`
	Agent   string             `json:"agent"` // herdr agent name
	Harness string             `json:"harness"`
	Pane    string             `json:"pane"`
	Tab     string             `json:"tab"`
	CWD     string             `json:"cwd"`
	Comb    string             `json:"comb,omitempty"` // path, when the bee owns one
	Branch  string             `json:"branch,omitempty"`
	Subs    []string           `json:"subs,omitempty"`    // child repos (relative to CWD) and external repo names the bee also works in
	Ext     map[string]ExtRepo `json:"ext,omitempty"`     // external repos among Subs: owner repo and working dir
	Started time.Time          `json:"started"`           // when its harness session began: spawn, adopt, restart or hive reset
	Adopted bool               `json:"adopted,omitempty"` // an existing session made queen; hive never closes its tab
	Launch  *BeeLaunch         `json:"launch,omitempty"`  // how hive started the harness; nil = unknown (older state, adopted session)

	Exhausted       bool              `json:"exhausted,omitempty"` // out of quota; cells go to the bee's reserve
	ExhaustedNote   string            `json:"exhausted_note,omitempty"`
	ContextGate     string            `json:"context_gate,omitempty"` // "" or gatePending after a cell finishes; set only by gateTransition
	ContextGateNote string            `json:"context_gate_note,omitempty"`
	ContextPolicy   string            `json:"context_policy,omitempty"`    // keep|compact|reset|auto the keeper applies itself to the pending gate; "" = the queen decides
	ContextGateCell int               `json:"context_gate_cell,omitempty"` // the finished cell an auto policy decides from
	IdleHEAD        string            `json:"idle_head,omitempty"`
	IdleSubHEADs    map[string]string `json:"idle_sub_heads,omitempty"`
	RogueWarned     bool              `json:"rogue_warned,omitempty"`
	CommitLog       string            `json:"commit_log,omitempty"`  // file the git hooks of the bee's tab record its commits in (no comb)
	FinishedAt      time.Time         `json:"finished_at,omitempty"` // when its last cell finished; starts the late_commit window
	// CancelledWorking is the cell cancelled while this bee was working on it:
	// a commit the bee makes after that is cancelled_commit, not rogue_commit.
	// The next dispatch clears it.
	CancelledWorking int `json:"cancelled_working,omitempty"`
	LastDispatch     int `json:"last_dispatch,omitempty"` // survives a later move of that cell to a reserve
	// BehindNoted is the last comb_behind notice the queen got for this bee
	// (repos, counts and why sync was blocked); the same state is not told
	// again. "" once the comb is on main.
	BehindNoted string `json:"behind_noted,omitempty"`
	// BudgetNoticed and BudgetHeld are set once the queen heard that the bee
	// reached 80% and 100% of its budget (bees.<bee>.budget); each clears
	// when usage drops below that mark again (the day rolls over, or the
	// budget is raised).
	BudgetNoticed bool `json:"budget_noticed,omitempty"`
	BudgetHeld    bool `json:"budget_held,omitempty"`
	// ResetCheck is set when a reset sent /new to an omp bee with a model in
	// hive.yaml: the keeper checks the new session's model once omp has
	// written its transcript (checkResetModel).
	ResetCheck *ResetCheck `json:"reset_check,omitempty"`
}

// ResetCheck is the pending model check after /new: Prev is the transcript
// of the session before it. Drift is set when the new session runs another
// model than hive.yaml's and the bee could not be restarted (working, or a
// blocked cell): its next cell waits for the restart. BlockedTold is set
// once the queen heard that a blocked cell holds the restart.
type ResetCheck struct {
	Prev        string `json:"prev,omitempty"`
	Drift       bool   `json:"drift,omitempty"`
	BlockedTold bool   `json:"blocked_told,omitempty"`
}

// SubDir is the directory where the bee works on sub: its external repo dir,
// or the child repo under its working directory.
func (w *Bee) SubDir(sub string) string {
	if e, ok := w.Ext[sub]; ok {
		return e.Dir
	}
	return filepath.Join(w.CWD, sub)
}

// Cell statuses. (*Cell).transition is the only production code that sets
// Cell.Status; cellTransitions lists the edges it allows.
const (
	CellTodo      = "todo"
	CellRunning   = "running"
	CellDone      = "done"
	CellBlocked   = "blocked"
	CellCancelled = "cancelled"
)

// Cell.Hold: why the keeper does not finish, nudge or verify a running cell.
const (
	holdPaused       = "paused"       // hive cell pause: until hive cell resume
	holdStopped      = "stopped"      // hive stop sent Escape; the bee was not seen quiet since
	holdStoppedQuiet = "stopped_idle" // ... seen quiet: its next work or hive tell ends the hold
)

// cellTransitions is every allowed cell status change: from -> to -> what
// causes it. From "" is a cell that is not in the state yet. done and
// cancelled are final. docs/tech/concepts/cell.md is generated from this table
// (go test ./cmd/hive -run TestTransitionDocs -update), so keep the causes short and
// free of ";" (they are mermaid edge labels).
var cellTransitions = map[string]map[string]string{
	"": {
		CellTodo: "`hive cell add`, the eval harness adds its cell", // State.addCell
	},
	CellTodo: {
		CellTodo:      "swarm to the reserve bee",                                                     // tick.swarm
		CellRunning:   "keeper dispatches the cell",                                                   // tick.dispatch
		CellBlocked:   "dispatch cannot read HEAD or import an --after commit, swarm with no reserve", // tick.dispatch, tick.swarm
		CellCancelled: "`hive cell cancel`",                                                           // cancelCell
	},
	CellRunning: {
		CellTodo:      "swarm to the reserve bee",                                                                          // tick.swarm
		CellDone:      "keeper verifies the commit (or a `--no-commit` cell has its report), `hive cell done`",             // tick.finishCell, doneCell
		CellBlocked:   "3rd failure, bee or agent gone, git or guard error, timeout, push detected, swarm with no reserve", // tick.block
		CellCancelled: "`hive cell cancel`",                                                                                // cancelCell
	},
	CellBlocked: {
		CellTodo:      "`hive cell resume` (never dispatched)",  // resumeCell
		CellRunning:   "`hive cell resume` (dispatched before)", // resumeCell
		CellDone:      "`hive cell done`",                       // doneCell
		CellCancelled: "`hive cell cancel`",                     // cancelCell
	},
	CellDone:      {},
	CellCancelled: {},
}

// gatePending is a bee's context gate after a cell finished or a rogue
// commit: the keeper dispatches nothing to it until hive compact|reset|keep.
const gatePending = "pending"

// gateTransitions is every allowed context gate change, like
// cellTransitions; docs/tech/concepts/bee.md is generated from it.
var gateTransitions = map[string]map[string]string{
	"": {
		"":          "`hive compact|reset|keep` on a bee with no gate",             // contextGateAct
		gatePending: "a cell finishes (gate on or a context policy), rogue_commit", // tick.finishCell, tick.checkCancelLock
	},
	gatePending: {
		"":          "`hive compact|reset|keep`, the keeper applies a context policy", // contextGateAct
		gatePending: "rogue_commit while the gate is pending",                         // tick.checkCancelLock
	},
}

// TransitionError is a refused status change; the status stays as it was.
type TransitionError struct {
	What     string // "cell #3" or "bee dev"
	Field    string // "status" or "context gate"
	From, To string
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("%s: illegal %s transition %q -> %q", e.What, e.Field, e.From, e.To)
}

// transition sets the cell status to to when cellTransitions allows it. A
// cell that becomes done or cancelled records when (hive status hides it
// once it is older than --since).
func (c *Cell) transition(to string) error {
	if _, ok := cellTransitions[c.Status][to]; !ok {
		return &TransitionError{What: fmt.Sprintf("cell #%d", c.ID), Field: "status", From: c.Status, To: to}
	}
	c.Status = to
	if to == CellDone || to == CellCancelled {
		c.Finished = time.Now().UTC()
	}
	return nil
}

// gateTransition sets the bee's context gate to to when gateTransitions
// allows it.
func (w *Bee) gateTransition(to string) error {
	if _, ok := gateTransitions[w.ContextGate][to]; !ok {
		return &TransitionError{What: "bee " + w.Bee, Field: "context gate", From: w.ContextGate, To: to}
	}
	w.ContextGate = to
	return nil
}

type Cell struct {
	ID                 int                          `json:"id"`
	Title              string                       `json:"title"`
	Spec               string                       `json:"spec,omitempty"`
	SpecDir            string                       `json:"spec_dir,omitempty"` // topic of the --spec file: its directory (below .hive/specs/ when there); "" for no spec or one directly in .hive/specs/
	Bee                string                       `json:"bee"`
	After              []int                        `json:"after,omitempty"`
	Status             string                       `json:"status"`                   // set only by transition
	Base               string                       `json:"base,omitempty"`           // HEAD of the bee when the cell was dispatched
	SubBases           map[string]string            `json:"sub_bases,omitempty"`      // same for each child repo; "" = no commit yet
	Commit             string                       `json:"commit,omitempty"`         // the one commit the cell produced
	Branch             string                       `json:"branch,omitempty"`         // the bee's comb branch when the cell finished
	Context            string                       `json:"context,omitempty"`        // hive cell add --context: keep|compact|reset|auto after the cell; overrides bees.<bee>.context
	Gate               string                       `json:"gate,omitempty"`           // how an auto context policy decided after the cell: "auto -> MODE because REASON"
	NoCommit           bool                         `json:"no_commit,omitempty"`      // hive cell add --no-commit: done when the bee reports done
	Report             string                       `json:"report,omitempty"`         // hive cell add --report: file the bee writes its report to
	Parallel           bool                         `json:"parallel,omitempty"`       // hive cell add --parallel: may run while another cell runs in its tree; commit-count and scope checks off
	RequireFresh       bool                         `json:"require_fresh,omitempty"`  // hive cell add --require-fresh: block instead of starting on a comb behind main that cannot sync
	SharedWith         []int                        `json:"shared_with,omitempty"`    // cells that ran in the same tree at the same time; commit-count and scope checks off
	Imported           []string                     `json:"imported,omitempty"`       // commits of other bees cherry-picked into the comb at dispatch
	Carried            []string                     `json:"carried,omitempty"`        // commits a swarm moved with the cell, "sha" or "repo:sha", imported at dispatch
	PreDirty           map[string][]string          `json:"pre_dirty,omitempty"`      // bee without a comb: per repo, paths with changes before the cell started
	Note               string                       `json:"note,omitempty"`           // why blocked, or last nudge
	Hold               string                       `json:"hold,omitempty"`           // running cell the keeper leaves open: paused, stopped or stopped_idle
	ReportBefore       time.Time                    `json:"report_before,omitempty"`  // mtime of the report file at dispatch; zero when there was none
	CommitRepo         string                       `json:"commit_repo,omitempty"`    // --commit-repo: a repo outside repos: the cell may commit in
	ReportStamped      bool                         `json:"report_stamped,omitempty"` // ReportBefore is recorded; false on cells sent by an older hive
	Session            time.Time                    `json:"session,omitempty"`        // Bee.Started of the session that got the cell text
	From               string                       `json:"from,omitempty"`           // bee it was moved from after a quota swarm
	Nudges             int                          `json:"nudges,omitempty"`
	SawWorking         bool                         `json:"saw_working,omitempty"`
	Verify             *string                      `json:"verify,omitempty"`
	Allow              []string                     `json:"allow,omitempty"`
	Deny               []string                     `json:"deny,omitempty"`
	VerifyStatus       string                       `json:"verify_status,omitempty"`
	VerifyStarted      time.Time                    `json:"verify_started,omitempty"`
	VerifyResult       string                       `json:"verify_result,omitempty"` // last verify run: "passed (exit 0)", "failed (exit N)" or "timed out after Ns", with its commit
	VerifyOutput       string                       `json:"verify_output,omitempty"` // last 20 lines of the last verify run
	TimeoutWarned      bool                         `json:"timeout_warned,omitempty"`
	LastScreen         string                       `json:"last_screen,omitempty"`
	LastScreenAt       time.Time                    `json:"last_screen_at,omitempty"`
	StallWarned        bool                         `json:"stall_warned,omitempty"`
	StallTold          bool                         `json:"stall_told,omitempty"`      // the queen heard of a stall of this run
	SlowWarned         bool                         `json:"slow_warned,omitempty"`     // the queen heard the cell runs past guards.slow_factor x the bee's median
	BudgetOverride     bool                         `json:"budget_override,omitempty"` // hive cell resume on a cell held by its bee's budget: dispatch it anyway
	BusyWarned         bool                         `json:"busy_warned,omitempty"`
	RemoteRefs         map[string]string            `json:"remote_refs,omitempty"`
	SubRemoteRefs      map[string]map[string]string `json:"sub_remote_refs,omitempty"`
	RemoteRefsCaptured bool                         `json:"remote_refs_captured,omitempty"`
	PushUnclear        []PushNotice                 `json:"push_unclear,omitempty"`      // unclear pushes seen while the cell ran, each (repo, ref, sha) once
	PushUnclearTold    int                          `json:"push_unclear_told,omitempty"` // how many of PushUnclear the queen was told about
	HookWarned         bool                         `json:"hook_warned,omitempty"`
	Created            time.Time                    `json:"created"`
	TimeoutMin         int                          `json:"timeout_min,omitempty"` // hive cell add --timeout; 0 = guards.cell_timeout_min
	Dispatched         time.Time                    `json:"dispatched,omitempty"`
	GraceSince         time.Time                    `json:"grace_since,omitempty"`
	BlockedSince       time.Time                    `json:"blocked_since,omitempty"`
	AskLastTick        time.Time                    `json:"ask_last_tick,omitempty"`
	Finished           time.Time                    `json:"finished,omitempty"` // when the cell became done or cancelled
}

type BeeQuestion struct {
	ID         int       `json:"id"`
	Bee        string    `json:"bee"`
	CellID     int       `json:"cell_id"`
	Asked      time.Time `json:"asked"`
	Question   string    `json:"question,omitempty"`
	Options    []string  `json:"options,omitempty"`
	Screen     string    `json:"screen"`
	Reminded   bool      `json:"reminded,omitempty"`
	Answered   bool      `json:"answered,omitempty"`
	Answer     string    `json:"answer,omitempty"`
	AnsweredBy string    `json:"answered_by,omitempty"`
	AnsweredAt time.Time `json:"answered_at,omitempty"`
}

type Decision struct {
	ID         int       `json:"id"`
	Time       time.Time `json:"time"`
	Question   string    `json:"question"`
	Options    []string  `json:"options"`
	Recommend  string    `json:"recommend"`
	Reason     string    `json:"reason"`
	Undo       string    `json:"undo,omitempty"` // how to reverse it; required when reversible
	Reversible bool      `json:"reversible"`
	HighImpact bool      `json:"high_impact,omitempty"`
	Status     string    `json:"status"` // pending | decided
	Chosen     string    `json:"chosen,omitempty"`
	By         string    `json:"by,omitempty"` // auto | human
	Note       string    `json:"note,omitempty"`
	Decided    time.Time `json:"decided,omitempty"`
}

type State struct {
	Project    string          `json:"project"`
	ConfigPath string          `json:"config_path"`
	Bees       map[string]*Bee `json:"bees"`
	Cells      []*Cell         `json:"cells"`
	NextCellID int             `json:"next_cell_id"`

	Forage               bool            `json:"forage"`
	Decisions            []*Decision     `json:"decisions"`
	NextDecisionID       int             `json:"next_decision_id"`
	Questions            []*BeeQuestion  `json:"questions,omitempty"`
	NextQuestionID       int             `json:"next_question_id,omitempty"`
	HarvestSeen          time.Time       `json:"harvest_seen,omitempty"`
	SharedTreeWarned     string          `json:"shared_tree_warned,omitempty"`
	SharedTreeWarnedBees map[string]bool `json:"shared_tree_warned_bees,omitempty"`
	QueenQueue           []string        `json:"queen_queue,omitempty"`
	// QueenDigest holds keeper notices for the queen's next digest
	// (guards.digest_s); QueenDigestSince is when its oldest line came.
	QueenDigest      []DigestLine `json:"queen_digest,omitempty"`
	QueenDigestSince time.Time    `json:"queen_digest_since,omitempty"`
	// NoticeLive is set while the queen's notice extension reads the queue;
	// NoticeStaleSince is when its heartbeat was first found stale.
	NoticeLive       bool      `json:"notice_live,omitempty"`
	NoticeStaleSince time.Time `json:"notice_stale_since,omitempty"`
	// SignalsPrimed is when the keeper first read .hive/signals; files older
	// than that are never announced. SignalsSeen are the files it has read.
	SignalsPrimed time.Time       `json:"signals_primed,omitempty"`
	SignalsSeen   map[string]bool `json:"signals_seen,omitempty"`
	// Jobs are the scheduled messages and cells of hive every and hive at.
	Jobs      []*Job `json:"jobs,omitempty"`
	NextJobID int    `json:"next_job_id,omitempty"`
	// QueenWatch is the keeper's cursor and streak in the queen's omp
	// transcript (guards.queen_watch).
	QueenWatch *QueenWatch `json:"queen_watch,omitempty"`
	// Renames are the bee renames, oldest first (hive bee rename).
	Renames []BeeRename `json:"renames,omitempty"`
}

func stateRoot() string {
	if d := os.Getenv("HIVE_STATE_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "hive")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "state", "hive")
}

func projectDir(project string) string { return filepath.Join(stateRoot(), project) }
func statePath(project string) string  { return filepath.Join(projectDir(project), "state.json") }

func newState(project string) *State {
	return &State{Project: project, Bees: map[string]*Bee{}, NextCellID: 1, NextDecisionID: 1, NextQuestionID: 1}
}

var errNotUp = errors.New("not up")

func loadState(project string) (*State, error) {
	b, err := os.ReadFile(statePath(project))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotUp
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", statePath(project), err)
	}
	if s.Bees == nil {
		s.Bees = map[string]*Bee{}
	}
	if s.NextCellID == 0 {
		s.NextCellID = 1
	}
	if s.NextDecisionID == 0 {
		s.NextDecisionID = 1
	}
	if s.NextQuestionID == 0 {
		s.NextQuestionID = 1
	}
	return &s, nil
}

func (s *State) questionForBee(bee string) *BeeQuestion {
	for _, q := range s.Questions {
		if q != nil && q.Bee == bee && !q.Answered {
			return q
		}
	}
	return nil
}

// lockProject takes an exclusive advisory lock so the CLI and `hive run`
// never write state at the same time.
func lockProject(project string) (unlock func(), err error) {
	if err := os.MkdirAll(projectDir(project), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(projectDir(project), "state.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	// Closing the descriptor releases the lock even if LOCK_UN fails.
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil
}

// otherHive refuses s to the hive.yaml at path, for repo, when s is the state
// of another hive with the same project name: state is kept by that name
// alone. A copy that names the same repo (a worktree) is the same hive, and so
// is a moved hive.yaml (the recorded one is gone).
func otherHive(s *State, path, repo string) error {
	if s.ConfigPath == "" || samePath(s.ConfigPath, path) {
		return nil
	}
	owner, err := readRawConfig(s.ConfigPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	repo = expandHome(repo)
	if owner.Project != s.Project || samePath(expandHome(owner.Repo), repo) {
		return nil
	}
	return fmt.Errorf("project name %q is taken by the hive of %s, and hive keeps state by project name: give the hive of %s another name (project: in its hive.yaml, or hive adopt --name NAME when it has none); if the other hive is gone, delete its hive.yaml", s.Project, s.ConfigPath, repo)
}

// ownState is otherHive for the hive.yaml file at path.
func ownState(s *State, path string) error {
	if s.ConfigPath == "" || samePath(s.ConfigPath, path) {
		return nil
	}
	c, err := readRawConfig(path)
	if err != nil {
		return err
	}
	return otherHive(s, path, c.Repo)
}

// Mutate loads the state under the lock, runs fn, and saves. A missing state
// is created when create is true. fn's error aborts the save. The configPath
// of another hive with the same project name is refused before fn runs.
func Mutate(project, configPath string, create bool, fn func(*State) error) error {
	unlock, err := lockProject(project)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := loadState(project)
	if errors.Is(err, errNotUp) {
		if !create {
			return notUpError{project}
		}
		s, err = newState(project), nil
	}
	if err != nil {
		return err
	}
	if configPath != "" {
		if err := ownState(s, configPath); err != nil {
			return err
		}
		s.ConfigPath = configPath
	}
	if err := fn(s); err != nil {
		return err
	}
	return s.save()
}

// View loads the state under the lock without saving.
func View(project string) (*State, error) {
	unlock, err := lockProject(project)
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := loadState(project)
	if errors.Is(err, errNotUp) {
		return nil, notUpError{project}
	}
	return s, err
}

// notUpError is the error of a command that needs the state of a project that
// is not up. main turns its hint into `hive adopt` when this pane already runs
// the project's queen agent (notUpHint).
type notUpError struct{ project string }

func (e notUpError) Error() string {
	return fmt.Sprintf("project %q is not up (run: hive up)", e.project)
}

func (e notUpError) Is(target error) bool { return target == errNotUp }

// notUpHint rewrites a not-up error when the pane the command runs in already
// runs the agent <project>-queen: `hive up` would refuse to start a second
// queen there, so the way on is `hive adopt` in this pane.
func notUpHint(h Host, pane string, err error) error {
	var nu notUpError
	if pane == "" || !errors.As(err, &nu) {
		return err
	}
	agent := nu.project + "-queen"
	info, ierr := h.AgentInfo(agent)
	if ierr != nil || info == nil || info.PaneID != pane {
		return err
	}
	hint := fmt.Sprintf("(run: hive adopt; this pane already runs the queen agent %s, so hive up would not start a queen here: hive adopt makes this session the queen without a restart, then hive up starts the bees)", agent)
	return errors.New(strings.Replace(err.Error(), "(run: hive up)", hint, 1))
}

// save writes atomically (temp file + rename).
func (s *State) save() error {
	p := statePath(s.Project)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "state-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), p)
}

func (s *State) cell(id int) *Cell {
	for _, t := range s.Cells {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// addCell gives c the next cell id, makes it todo and appends it.
func (s *State) addCell(c *Cell) error {
	c.ID = s.NextCellID
	if err := c.transition(CellTodo); err != nil {
		return err
	}
	s.NextCellID++
	s.Cells = append(s.Cells, c)
	return nil
}
