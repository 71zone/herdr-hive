package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Subs    []string           `json:"subs,omitempty"` // child repos (relative to CWD) and external repo names the bee also works in
	Ext     map[string]ExtRepo `json:"ext,omitempty"`  // external repos among Subs: owner repo and working dir
	Started time.Time          `json:"started"`
	Adopted bool               `json:"adopted,omitempty"` // an existing session made queen; hive never closes its tab

	Exhausted       bool              `json:"exhausted,omitempty"` // out of quota; cells go to the bee's reserve
	ExhaustedNote   string            `json:"exhausted_note,omitempty"`
	ContextGate     string            `json:"context_gate,omitempty"` // "" or "pending" after a cell finishes
	ContextGateNote string            `json:"context_gate_note,omitempty"`
	IdleHEAD        string            `json:"idle_head,omitempty"`
	IdleSubHEADs    map[string]string `json:"idle_sub_heads,omitempty"`
	RogueWarned     bool              `json:"rogue_warned,omitempty"`
	FinishedAt      time.Time         `json:"finished_at,omitempty"` // when its last cell finished; starts the late_commit window
}

// SubDir is the directory where the bee works on sub: its external repo dir,
// or the child repo under its working directory.
func (w *Bee) SubDir(sub string) string {
	if e, ok := w.Ext[sub]; ok {
		return e.Dir
	}
	return filepath.Join(w.CWD, sub)
}

const (
	CellTodo      = "todo"
	CellRunning   = "running"
	CellDone      = "done"
	CellBlocked   = "blocked"
	CellCancelled = "cancelled"
)

type Cell struct {
	ID                 int                          `json:"id"`
	Title              string                       `json:"title"`
	Spec               string                       `json:"spec,omitempty"`
	Bee                string                       `json:"bee"`
	After              []int                        `json:"after,omitempty"`
	Status             string                       `json:"status"`
	Base               string                       `json:"base,omitempty"`      // HEAD of the bee when the cell was dispatched
	SubBases           map[string]string            `json:"sub_bases,omitempty"` // same for each child repo; "" = no commit yet
	Commit             string                       `json:"commit,omitempty"`    // the one commit the cell produced
	NoCommit           bool                         `json:"no_commit,omitempty"` // hive cell add --no-commit: done when the bee reports done
	Report             string                       `json:"report,omitempty"`    // hive cell add --report: file the bee writes its report to
	Note               string                       `json:"note,omitempty"`      // why blocked, or last nudge
	From               string                       `json:"from,omitempty"`      // bee it was moved from after a quota swarm
	Nudges             int                          `json:"nudges,omitempty"`
	SawWorking         bool                         `json:"saw_working,omitempty"`
	Verify             *string                      `json:"verify,omitempty"`
	Allow              []string                     `json:"allow,omitempty"`
	Deny               []string                     `json:"deny,omitempty"`
	VerifyStatus       string                       `json:"verify_status,omitempty"`
	VerifyStarted      time.Time                    `json:"verify_started,omitempty"`
	TimeoutWarned      bool                         `json:"timeout_warned,omitempty"`
	LastScreen         string                       `json:"last_screen,omitempty"`
	LastScreenAt       time.Time                    `json:"last_screen_at,omitempty"`
	StallWarned        bool                         `json:"stall_warned,omitempty"`
	BusyWarned         bool                         `json:"busy_warned,omitempty"`
	RemoteRefs         map[string]string            `json:"remote_refs,omitempty"`
	SubRemoteRefs      map[string]map[string]string `json:"sub_remote_refs,omitempty"`
	RemoteRefsCaptured bool                         `json:"remote_refs_captured,omitempty"`
	HookWarned         bool                         `json:"hook_warned,omitempty"`
	Created            time.Time                    `json:"created"`
	TimeoutMin         int                          `json:"timeout_min,omitempty"` // hive cell add --timeout; 0 = guards.cell_timeout_min
	Dispatched         time.Time                    `json:"dispatched,omitempty"`
	GraceSince         time.Time                    `json:"grace_since,omitempty"`
	BlockedSince       time.Time                    `json:"blocked_since,omitempty"`
	AskLastTick        time.Time                    `json:"ask_last_tick,omitempty"`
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

// Mutate loads the state under the lock, runs fn, and saves. A missing state
// is created when create is true. fn's error aborts the save.
func Mutate(project, configPath string, create bool, fn func(*State) error) error {
	unlock, err := lockProject(project)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := loadState(project)
	if errors.Is(err, errNotUp) {
		if !create {
			return fmt.Errorf("project %q is not up (run: hive up)", project)
		}
		s, err = newState(project), nil
	}
	if err != nil {
		return err
	}
	if configPath != "" {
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
		return nil, fmt.Errorf("project %q is not up (run: hive up)", project)
	}
	return s, err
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
