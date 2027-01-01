package main

import (
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func req(rev bool) DecideReq {
	r := DecideReq{Question: "Which DB?", Options: []string{"d1", "kv"}, Recommend: "d1", Reason: "relational"}
	if rev {
		r.Reversible, r.Undo = true, "migrate back"
	}
	return r
}

func TestDecideForageMatrix(t *testing.T) {
	cases := []struct {
		name       string
		forage     bool
		reversible bool
		want       string
	}{
		{"off, reversible", false, true, DecisionPending},
		{"off, irreversible", false, false, DecisionPending},
		{"on, reversible", true, true, DecisionDecided},
		{"on, irreversible", true, false, DecisionPending},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newState("p")
			st.Forage = c.forage
			d, err := Decide(st, req(c.reversible), t0)
			if err != nil {
				t.Fatal(err)
			}
			if d.Status != c.want {
				t.Fatalf("status %s, want %s", d.Status, c.want)
			}
			if c.want == DecisionDecided && (d.Chosen != "d1" || d.By != "auto") {
				t.Fatalf("auto decision: %+v", d)
			}
		})
	}
}

func TestDecideRejectsBadInput(t *testing.T) {
	bad := map[string]func(*DecideReq){
		"empty question": func(r *DecideReq) { r.Question = " " },
		"one option":     func(r *DecideReq) { r.Options = []string{"d1"} },
		"duplicates":     func(r *DecideReq) { r.Options = []string{"d1", "d1"} },
		"bad recommend":  func(r *DecideReq) { r.Recommend = "mongo" },
		"no reason":      func(r *DecideReq) { r.Reason = "" },
		"no undo":        func(r *DecideReq) { r.Undo = "" },
	}
	for name, mut := range bad {
		t.Run(name, func(t *testing.T) {
			r := req(true)
			mut(&r)
			st := newState("p")
			if _, err := Decide(st, r, t0); err == nil || len(st.Decisions) != 0 {
				t.Fatalf("accepted: err=%v decisions=%d", err, len(st.Decisions))
			}
		})
	}
}

func TestAnswer(t *testing.T) {
	st := newState("p")
	d, _ := Decide(st, req(false), t0)
	if _, err := Answer(st, 99, "x", "", t0); err == nil {
		t.Fatal("answered a missing decision")
	}
	got, err := Answer(st, d.ID, "postgres", "client already has it", t0)
	if err != nil || got.By != "human" || got.Chosen != "postgres" {
		t.Fatalf("answer: %+v err=%v", got, err)
	}
	if _, err := Answer(st, d.ID, "kv", "", t0); err == nil {
		t.Fatal("answered twice")
	}
}

func TestHarvestGroupsAndWindow(t *testing.T) {
	st := newState("p")
	st.Forage = true
	old := t0.Add(-48 * time.Hour)
	mustDecide(t, st, req(true), old) // auto, before the window
	st.Decisions[0].Decided = old
	hi := req(true)
	hi.Question, hi.HighImpact = "Which CSS?", true
	mustDecide(t, st, hi, t0)
	lo := req(true)
	lo.Question = "Tab or space?"
	mustDecide(t, st, lo, t0)
	irr := req(false)
	irr.Question = "Drop the table?"
	mustDecide(t, st, irr, t0)
	st.Cells = []*Cell{
		{ID: 1, Title: "login", Bee: "dev", Status: CellBlocked, Note: "after 2 reminders"},
		{ID: 2, Title: "later", Bee: "dev", Status: CellTodo},
	}
	evs := []Event{{Time: old, Type: "done", CellID: 7, Bee: "dev", Msg: "ancient"}, {Time: t0, Type: "done", CellID: 3, Bee: "dev", Msg: "abc add x"}}
	out := Harvest(st, evs, t0.Add(-time.Hour))

	order := []string{"NEEDS YOU (1)", "Drop the table?", "HIGH IMPACT", "Which CSS?", "DECIDED BY FORAGE (1)", "Tab or space?", "CELLS DONE (1)", "abc add x", "CELLS BLOCKED (1)", "after 2 reminders", "1 cell(s) still open"}
	pos := 0
	for _, w := range order {
		i := strings.Index(out[pos:], w)
		if i < 0 {
			t.Fatalf("harvest lacks %q in order:\n%s", w, out)
		}
		pos += i
	}
	for _, w := range []string{"Which DB?", "ancient"} {
		if strings.Contains(out, w) {
			t.Fatalf("harvest shows %q from before the window:\n%s", w, out)
		}
	}
	if !strings.Contains(out, "undo: migrate back") {
		t.Fatalf("undo missing:\n%s", out)
	}
}

func TestHarvestEmpty(t *testing.T) {
	if out := Harvest(newState("p"), nil, t0); !strings.Contains(out, "Nothing happened") {
		t.Fatal(out)
	}
}

func TestRenderDecisions(t *testing.T) {
	st := newState("p")
	mustDecide(t, st, req(false), t0)
	if out := RenderDecisions(st); !strings.Contains(out, "PENDING") || !strings.Contains(out, "irreversible") {
		t.Fatal(out)
	}
	if _, err := Answer(st, 1, "kv", "", t0); err != nil {
		t.Fatal(err)
	}
	if out := RenderDecisions(st); strings.Contains(out, "PENDING") || !strings.Contains(out, "Chosen: kv (by human") {
		t.Fatal(out)
	}
}

func TestBlockedCellNotifiesDesktop(t *testing.T) {
	f, st, cell := fixture()
	running(t, f, st, cell)
	delete(f.status, "p-implementer")
	Tick(f, nil, st, t0.Add(time.Second))
	if len(f.notes) != 1 || !strings.Contains(f.notes[0], "cell #1 blocked") {
		t.Fatalf("notes: %v", f.notes)
	}
}

func TestEnsureKeeperStartsOnceInBackground(t *testing.T) {
	prev := keeperStartWait
	t.Cleanup(func() { keeperStartWait = prev })
	keeperStartWait = 0
	cfg := testCfg(t)
	f := newFake()
	if err := ensureKeeper(f, cfg, "/x/hive.yaml", io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.tabs != 0 || len(f.daemons) != 1 || !strings.HasSuffix(f.daemons[0], "keeper -c /x/hive.yaml") {
		t.Fatalf("tabs=%d daemons=%v", f.tabs, f.daemons)
	}
	liveKeeper(t, "p")
	if err := ensureKeeper(f, cfg, "/x/hive.yaml", io.Discard); err != nil || len(f.daemons) != 1 {
		t.Fatalf("started a second keeper: daemons=%v err=%v", f.daemons, err)
	}
}

type delayedDaemonHost struct {
	*fakeHost
	delay   time.Duration
	release chan func()
	project string
}

func (d *delayedDaemonHost) Daemon(argv, env []string, logPath string) error {
	if err := d.fakeHost.Daemon(argv, env, logPath); err != nil {
		return err
	}
	go func() {
		time.Sleep(d.delay)
		release, err := claimKeeper(d.project, os.Getpid())
		if err != nil {
			release = func() {}
		}
		d.release <- release
	}()
	return nil
}

func TestEnsureKeeperWaitsForDelayedPID(t *testing.T) {
	prev := keeperStartWait
	defer func() { keeperStartWait = prev }()
	keeperStartWait = 500 * time.Millisecond

	cfg := testCfg(t)
	h := &delayedDaemonHost{
		fakeHost: newFake(),
		delay:    80 * time.Millisecond,
		release:  make(chan func(), 1),
		project:  cfg.Project,
	}
	defer func() { (<-h.release)() }()
	if err := ensureKeeper(h, cfg, "/x/hive.yaml", io.Discard); err != nil {
		t.Fatalf("ensureKeeper failed on delayed pid: %v", err)
	}
	if len(h.daemons) != 1 {
		t.Fatalf("daemons=%v, want 1", h.daemons)
	}
}

func TestEnsureKeeperFailsWhenKeeperNeverStarts(t *testing.T) {
	prev := keeperStartWait
	defer func() { keeperStartWait = prev }()
	keeperStartWait = 120 * time.Millisecond

	cfg := testCfg(t)
	f := newFake()
	err := ensureKeeper(f, cfg, "/x/hive.yaml", io.Discard)
	if err == nil {
		t.Fatal("expected error when keeper never writes pid")
	}
	wantLog := keeperLogPath(cfg.Project)
	if !strings.Contains(err.Error(), "keeper did not start") || !strings.Contains(err.Error(), wantLog) {
		t.Fatalf("unexpected error: %v (want 'keeper did not start' and %q)", err, wantLog)
	}
}

func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.list=^$")
	if err := cmd.Run(); err != nil {
		t.Fatalf("spawn exited helper: %v", err)
	}
	return cmd.Process.Pid
}

func TestEnsureKeeperIgnoresStalePID(t *testing.T) {
	prev := keeperStartWait
	defer func() { keeperStartWait = prev }()
	keeperStartWait = 120 * time.Millisecond

	cfg := testCfg(t)
	stale := deadPID(t)
	if err := os.MkdirAll(projectDir(cfg.Project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pidPath(cfg.Project), []byte(itoa(stale)), 0o644); err != nil {
		t.Fatal(err)
	}

	f := newFake()
	err := ensureKeeper(f, cfg, "/x/hive.yaml", io.Discard)
	if err == nil {
		t.Fatal("expected error when only a stale pid file exists and daemon never writes a live pid")
	}
	if len(f.daemons) != 1 {
		t.Fatalf("expected Daemon to be started despite stale pid file, got %d", len(f.daemons))
	}
}

func TestClaimKeeper(t *testing.T) {
	cfg := testCfg(t)
	stale := deadPID(t)
	if err := os.MkdirAll(projectDir(cfg.Project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pidPath(cfg.Project), []byte(itoa(stale)), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := claimKeeper(cfg.Project, os.Getpid())
	if err != nil {
		t.Fatalf("claimKeeper should overwrite stale pid: %v", err)
	}
	if got := keeperPID(cfg.Project); got != os.Getpid() {
		t.Fatalf("keeperPID=%d, want %d", got, os.Getpid())
	}
	if _, err := claimKeeper(cfg.Project, os.Getpid()+1); err == nil {
		t.Fatal("expected error when a keeper is already running")
	}
	release()
	if got := keeperPID(cfg.Project); got != 0 {
		t.Fatalf("keeperPID=%d after release", got)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func mustDecide(t *testing.T, st *State, r DecideReq, now time.Time) {
	t.Helper()
	if _, err := Decide(st, r, now); err != nil {
		t.Fatal(err)
	}
}
