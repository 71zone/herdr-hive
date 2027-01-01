package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func keeperFixture(t *testing.T, yamlText string) (*fakeHost, *keeper, string, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	// The keeper runs inside the queen's herdr pane, which sets the workspace.
	t.Setenv("HERDR_WORKSPACE_ID", "w1")
	startRetryDelay = 0
	agyEnv(t, `{}`)

	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(repo, "hive.yaml")
	if err := os.WriteFile(cfgPath, []byte(strings.ReplaceAll(yamlText, "REPO", repo)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Mutate(cfg.Project, cfgPath, true, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: cfg.Repo}
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "agy", CWD: "/wt/dev", Comb: "/wt/dev", Branch: "hive/dev-1"}
		st.Cells = []*Cell{{ID: 1, Title: "add login", Bee: "dev", Status: CellTodo}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	f := newFake()
	f.gitOut["rev-parse HEAD"] = "base111"
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.screens = map[string]string{}

	var logBuf, outBuf bytes.Buffer
	k := &keeper{
		h:      f,
		path:   cfgPath,
		cfg:    cfg,
		events: filepath.Join(projectDir(cfg.Project), "events.jsonl"),
		log:    &logBuf,
		out:    &outBuf,
	}
	return f, k, cfgPath, &logBuf
}

// cellNotes lists every cell with its bee, status and note, so a failure
// on a blocked or unmoved cell says why.
func cellNotes(st *State) string {
	var b strings.Builder
	for _, c := range st.Cells {
		fmt.Fprintf(&b, "\n  #%d bee=%s from=%s status=%s note=%q", c.ID, c.Bee, c.From, c.Status, c.Note)
	}
	return b.String()
}

func TestKeeperReloadsReserveAfterFirstPass(t *testing.T) {
	const initialYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  dev: {harness: agy, permissions: yolo, comb: true}
`
	const updatedYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  dev: {harness: agy, permissions: yolo, comb: true, reserve: bk}
  bk:  {harness: omp, permissions: yolo, comb: true, dormant: true}
`
	f, k, cfgPath, logBuf := keeperFixture(t, initialYAML)

	if err := k.pass(t0); err != nil {
		t.Fatal(err)
	}
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	if st.Cells[0].Status != CellRunning {
		t.Fatalf("cell not dispatched on first pass; cells:%s", cellNotes(st))
	}

	// Simulate adding a reserve bee while the keeper is already running.
	repo := filepath.Dir(cfgPath)
	if err := os.WriteFile(cfgPath, []byte(strings.ReplaceAll(updatedYAML, "REPO", repo)), 0o644); err != nil {
		t.Fatal(err)
	}
	f.screens["p-dev"] = agyQuotaScreen
	f.status["p-dev"] = "idle"

	if err := k.pass(t0.Add(startGrace + time.Second)); err != nil {
		t.Fatal(err)
	}
	if logBuf.Len() != 0 {
		t.Fatalf("unexpected keeper log: %s", logBuf.String())
	}

	st, err = View("p")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Bees["dev"].Exhausted {
		t.Fatalf("dev not marked exhausted: %+v; cells:%s", st.Bees["dev"], cellNotes(st))
	}
	if _, ok := st.Bees["bk"]; !ok {
		t.Fatalf("reserve bk was not started after config reload; cells:%s", cellNotes(st))
	}
	if got := st.Cells[0]; got.Bee != "bk" || got.From != "dev" || got.Status != CellTodo {
		t.Fatalf("cell not swarmed to newly added reserve; cells:%s", cellNotes(st))
	}
}

func TestKeeperKeepsLastGoodConfigAndLogsOncePerError(t *testing.T) {
	const validYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  dev: {harness: agy, permissions: yolo, comb: true}
`
	_, k, cfgPath, logBuf := keeperFixture(t, validYAML)
	repo := filepath.Dir(cfgPath)

	if err := k.pass(t0); err != nil {
		t.Fatal(err)
	}

	// First invalid config: logged once across multiple passes.
	if err := os.WriteFile(cfgPath, []byte("version: 99\nproject: p\nrepo: "+repo+"\nqueen: {harness: omp}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "config reload failed") {
		t.Fatalf("expected 1 log line for repeated error, got %d: %q", len(lines), logBuf.String())
	}
	if k.cfg.Project != "p" || len(k.cfg.Bees) != 1 {
		t.Fatalf("lost last good config: %+v", k.cfg)
	}

	// Different error: logged once more.
	if err := os.WriteFile(cfgPath, []byte(":::bad yaml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	lines = strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log lines after error changed, got %d: %q", len(lines), logBuf.String())
	}

	// Valid config again resets lastErr, so a subsequent failure logs again.
	if err := os.WriteFile(cfgPath, []byte(strings.ReplaceAll(validYAML, "REPO", repo)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("version: 99\nproject: p\nrepo: "+repo+"\nqueen: {harness: omp}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	lines = strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 log lines after recovery and new error, got %d: %q", len(lines), logBuf.String())
	}
}

func TestKeeperMissingQueenLogsOnceSurvivesAndFlushesQueue(t *testing.T) {
	const validYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
guards: {digest_s: 0}
bees:
  dev: {harness: agy, permissions: yolo, comb: true}
`
	f, k, _, logBuf := keeperFixture(t, validYAML)
	if err := Mutate("p", "", false, func(st *State) error {
		delete(st.Bees, "queen")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	delete(f.status, "p-queen")

	if err := k.pass(t0); err != nil {
		t.Fatal(err)
	}
	f.status["p-dev"] = "working"
	if err := k.pass(t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	f.status["p-dev"] = "idle"
	f.gitOut["rev-list --count base111..HEAD"] = "1"
	f.gitOut["rev-parse --short HEAD"] = "abc1234"
	f.gitOut["status --porcelain"] = ""
	if err := k.pass(t0.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "no queen bee in state") {
		t.Fatalf("expected 1 log line for missing queen, got %d: %q", len(lines), logBuf.String())
	}
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.QueenQueue) < 2 {
		t.Fatalf("expected queued queen notices, got %v", st.QueenQueue)
	}

	// Queen returns: queued notices are flushed on the next pass.
	if err := Mutate("p", "", false, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-queen"] = "idle"
	if err := k.pass(t0.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	st, _ = View("p")
	if len(st.QueenQueue) != 0 {
		t.Fatalf("expected flushed queue, got %v", st.QueenQueue)
	}
	got := strings.Join(f.promptsTo("p-queen"), "\n")
	if !strings.Contains(got, "cell #1 done") || !strings.Contains(got, "hive compact dev") {
		t.Fatalf("queen did not receive queued notices: %q", got)
	}
}

func TestKeeperGoneQueenPaneLogsOnceAndSurvives(t *testing.T) {
	const validYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  dev: {harness: agy, permissions: yolo, comb: true}
`
	f, k, _, logBuf := keeperFixture(t, validYAML)
	delete(f.status, "p-queen")
	if err := k.pass(t0); err != nil {
		t.Fatal(err)
	}
	if err := k.pass(t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "queen p-queen is gone") {
		t.Fatalf("expected 1 log line for gone queen, got %d: %q", len(lines), logBuf.String())
	}
}

func TestLogKeeperLineWritesToLogFile(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "keeper.log")
	logKeeperLine(logPath, `hive keeper: exiting: project "p" is not up (run: hive up)`)
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `project "p" is not up`) {
		t.Fatalf("unexpected log contents: %q", string(b))
	}
}

func TestContextGateErrorWhenBeeHasRunningCell(t *testing.T) {
	f := newFake()
	f.status["p-dev"] = "idle"
	st := newState("p")
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp"}
	st.Cells = []*Cell{{ID: 1, Title: "running", Bee: "dev", Status: CellRunning}}
	_, err := contextGateAct(f, nil, st, "dev", "compact")
	if err == nil || !strings.Contains(err.Error(), "already has a running cell") || !strings.Contains(err.Error(), "wait for the cell to finish") {
		t.Fatalf("expected clear gate error, got %v", err)
	}
}

// liveKeeper makes the test process the project's running keeper.
func liveKeeper(t *testing.T, project string) {
	t.Helper()
	release, err := claimKeeper(project, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
}

// After a reboot or a kill the pid file stays, and its pid can belong to any
// process: only a keeper that holds the lock is alive.
func TestKeeperIsAliveOnlyWhileItHoldsItsLock(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	pid := []byte(itoa(os.Getpid())) // a live process that is not a keeper
	if err := os.MkdirAll(projectDir("p"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, pidPath("p"), pid, 0o644)
	if got := keeperPID("p"); got != 0 {
		t.Fatalf("pid reused without a lock file: keeperPID=%d", got)
	}
	release, err := claimKeeper("p", os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if got := keeperPID("p"); got != os.Getpid() {
		t.Fatalf("running keeper: keeperPID=%d", got)
	}
	release()
	mustWriteFile(t, pidPath("p"), pid, 0o644) // as a killed keeper leaves it
	if got := keeperPID("p"); got != 0 {
		t.Fatalf("pid reused after the keeper died: keeperPID=%d", got)
	}
}

// A keeper of an older hive holds no lock; it must still count, or the next
// hive up starts a second one.
func TestKeeperOfAnOlderHiveCountsAsAlive(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	if err := os.MkdirAll(projectDir("p"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := exec.Command("/bin/sh", "-c", "read line", "keeper")
	stdin, err := old.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = old.Wait()
	})
	mustWriteFile(t, pidPath("p"), []byte(itoa(old.Process.Pid)), 0o644)
	if got := keeperPID("p"); got != old.Process.Pid {
		t.Fatalf("keeperPID=%d, want %d", got, old.Process.Pid)
	}
}

// A real keeper process stops by signal, as on a shutdown: status and cell add
// say so, the queen has a notice waiting, and the next keeper removes it.
func TestAStoppedKeeperIsReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte("version: 1\nproject: p\nrepo: "+dir+"\nqueen: {harness: omp}\nbees:\n  dev: {harness: omp}\n"), 0o644)
	state := filepath.Join(dir, "state")
	t.Setenv("HIVE_STATE_DIR", state)
	if err := Mutate("p", path, true, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Pane: "w1:p1"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	heartbeat(t, "p", "w1:p1", time.Now())
	env := []string{"HIVE_STATE_DIR=" + state}
	stopNotices := func() (texts []string) {
		for _, n := range pendingNotices("p") {
			if n.Kind == keeperStoppedKind {
				texts = append(texts, n.Text)
			}
		}
		return texts
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	status := func() string {
		t.Helper()
		_, stderr, code := runHive(t, dir, env, "status", "-c", path)
		if code != 0 {
			t.Fatalf("status: %d %s", code, stderr)
		}
		return stderr
	}
	start := func() *exec.Cmd {
		t.Helper()
		cmd := exec.Command(os.Args[0], "keeper", "-c", path, "--every", "50ms")
		cmd.Dir = dir
		cmd.Env = append(env, "HIVE_TEST_RUN_MAIN=1", "PATH=/usr/bin:/bin", "HOME="+dir,
			"HERDR_BIN_PATH="+filepath.Join(dir, "no-herdr"))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		waitFor("the keeper", func() bool { return keeperPID("p") == cmd.Process.Pid })
		return cmd
	}
	stop := func(cmd *exec.Cmd) {
		t.Helper()
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}

	first := start()
	if got := status(); strings.Contains(got, "keeper is not running") {
		t.Fatalf("status with a running keeper: %q", got)
	}
	stop(first)
	if got := stopNotices(); len(got) != 1 || !strings.Contains(got[0], "the keeper stopped (signal)") {
		t.Fatalf("queen notices after the stop: %q", got)
	}
	if got := status(); !strings.Contains(got, "keeper is not running") || !strings.Contains(got, "hive up --keeper-only") {
		t.Fatalf("status without a keeper: %q", got)
	}
	_, stderr, code := runHive(t, dir, env, "cell", "add", "later", "--to", "dev", "--text", "x", "-c", path)
	if code != 0 || !strings.Contains(stderr, "cell #1 stays todo") {
		t.Fatalf("cell add without a keeper: %d %q", code, stderr)
	}
	if err := Mutate("p", path, false, func(st *State) error { st.Cells = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	second := start()
	waitFor("the old notice to go", func() bool { return len(stopNotices()) == 0 })
	stop(second)
}

func TestKeeperStopReportReachesTheQueen(t *testing.T) {
	for _, tc := range []struct {
		name          string
		heartbeat     bool
		down          bool
		cause         error
		queued, typed bool
	}{
		{name: "error, extension reading", heartbeat: true, cause: errors.New("disk full"), queued: true},
		{name: "error, no extension", cause: errors.New("disk full"), typed: true},
		{name: "signal, no extension: nothing typed at a shutdown"},
		{name: "signal after hive down", heartbeat: true, down: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cfg, st := noticeFixture(t)
			if tc.down {
				delete(st.Bees, "queen")
			}
			if err := st.save(); err != nil {
				t.Fatal(err)
			}
			if tc.heartbeat {
				heartbeat(t, "p", "w1:p1", time.Now())
			}
			reportKeeperStop(f, cfg, tc.cause)
			if got := len(pendingNotices("p")) == 1; got != tc.queued {
				t.Fatalf("queued %v", pendingNotices("p"))
			}
			if got := len(f.promptsTo("p-queen")) == 1; got != tc.typed {
				t.Fatalf("typed %v", f.prompts)
			}
		})
	}
	t.Run("unreadable state", func(t *testing.T) {
		f, cfg, _ := noticeFixture(t)
		mustWriteFile(t, statePath("p"), []byte("{"), 0o644)
		reportKeeperStop(f, cfg, errors.New("bad state"))
		if got := f.promptsTo("p-queen"); len(got) != 1 || !strings.Contains(got[0], "bad state") {
			t.Fatalf("typed %v", f.prompts)
		}
	})
}

// Restarting a dead keeper must not open a tab for every bee in hive.yaml.
func TestUpKeeperOnlyStartsNoBee(t *testing.T) {
	cfg := testCfg(t) // bees dev and rev, neither running
	prev := keeperStartWait
	t.Cleanup(func() { keeperStartWait = prev })
	keeperStartWait = 0
	f := newFake()
	f.infos = map[string]*agentInfo{"w1:p1": {Agent: "omp", PaneID: "w1:p1", CWD: cfg.Repo}} // the queen lost her name
	if err := Mutate("p", "/x/hive.yaml", true, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Pane: "w1:p1", CWD: cfg.Repo}
		st.Cells = []*Cell{{ID: 1, Bee: "dev", Status: CellTodo}, {ID: 2, Bee: "dev", Status: CellTodo}, {ID: 3, Bee: "rev", Status: CellDone}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := upKeeperOnly(f, cfg, "/x/hive.yaml", "", &out); err != nil {
		t.Fatal(err)
	}
	if f.tabs != 0 || len(f.daemons) != 1 {
		t.Fatalf("tabs=%d daemons=%v", f.tabs, f.daemons)
	}
	if strings.Join(f.renames, ",") != "w1:p1=p-queen" {
		t.Fatalf("renames %v", f.renames)
	}
	if got := out.String(); strings.Count(got, "hive spawn dev") != 1 || strings.Contains(got, "rev") {
		t.Fatalf("output %q", got)
	}
}

// The flag is wired: with no Herdr at all, up --keeper-only still succeeds.
func TestUpKeeperOnlyCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte("version: 1\nproject: p\nrepo: "+dir+"\nqueen: {harness: omp}\nbees:\n  dev: {harness: omp}\n"), 0o644)
	state := filepath.Join(dir, "state")
	t.Setenv("HIVE_STATE_DIR", state)
	if err := Mutate("p", path, true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	liveKeeper(t, "p")
	stdout, stderr, code := runHive(t, dir, []string{"HIVE_STATE_DIR=" + state}, "up", "--keeper-only", "-c", path)
	if code != 0 || !strings.Contains(stdout, "already running") || strings.Contains(stdout, "dev") {
		t.Fatalf("code %d\n%s%s", code, stdout, stderr)
	}
}

const lockYAML = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  dev: {harness: agy, permissions: yolo, comb: true}
`

// A pass that waits for the lock dates its events after it got it, so after the
// mark of a hive harvest that held the lock.
func TestKeeperPassDatesEventsAfterTheLock(t *testing.T) {
	_, k, _, _ := keeperFixture(t, lockYAML)
	unlock, err := lockProject("p")
	if err != nil {
		t.Fatal(err)
	}
	passed := make(chan error, 1)
	go func() { passed <- k.pass(time.Time{}) }()
	time.Sleep(100 * time.Millisecond)
	mark := time.Now().UTC()
	unlock()
	if err := <-passed; err != nil {
		t.Fatal(err)
	}
	evs := readEvents(k.events)
	if len(evs) == 0 || !evs[0].Time.After(mark) {
		t.Fatalf("events dated before the mark %s: %+v", mark, evs)
	}
}

// hive harvest marks what it has seen with the time, so one that waits for the
// lock must read the events appended meanwhile.
func TestHarvestReadsEventsUnderTheLock(t *testing.T) {
	_, k, cfgPath, _ := keeperFixture(t, lockYAML)
	unlock, err := lockProject("p")
	if err != nil {
		t.Fatal(err)
	}
	appended := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		appended <- appendEvents(filepath.Join(projectDir("p"), "events.jsonl"), []Event{{Time: time.Now().UTC(), Type: "done", CellID: 7, Bee: "dev", Msg: "late commit"}})
		unlock()
	}()
	var herr error
	out := captureStdout(t, func() { herr = harvest(k.cfg, cfgPath, "last", false) })
	if err := errors.Join(herr, <-appended); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "#7 dev: late commit") {
		t.Fatalf("harvest lost the cell:\n%s", out)
	}
}

// Closing the pane of a foreground keeper hangs it up: it must end the running
// checks, whose process groups get no signal of their own. A keeper started
// with the hangup ignored (nohup) stays.
func TestKeeperHangupEndsChecks(t *testing.T) {
	// A caught signal, unlike an ignored one, is default again in a child.
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)

	for name, nohup := range map[string]bool{"hangup": false, "nohup": true} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
			cfgPath := filepath.Join(root, "hive.yaml")
			mustWriteFile(t, cfgPath, []byte("version: 1\nproject: p\nrepo: "+root+"\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"), 0o644)
			pidFile := filepath.Join(root, "check.pid")
			if err := Mutate("p", cfgPath, true, func(st *State) error {
				st.Jobs = []*Job{{ID: 1, Kind: jobAt, When: "echo $$ > " + pidFile + "; sleep 20; true", Dir: root, Tell: "queen", Text: "x", Next: time.Now()}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			argv := []string{os.Args[0], "keeper", "-c", cfgPath}
			if nohup {
				argv = append([]string{"/bin/sh", "-c", `trap "" HUP; exec "$0" "$@"`}, argv...)
			}
			cmd := exec.Command(argv[0], argv[1:]...)
			cmd.Env = []string{
				"HIVE_TEST_RUN_MAIN=1", "HIVE_NO_UPDATE_CHECK=1", "PATH=/usr/bin:/bin", "HOME=" + root,
				"HIVE_STATE_DIR=" + os.Getenv("HIVE_STATE_DIR"), "HERDR_BIN_PATH=" + filepath.Join(root, "no-herdr"),
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			defer func() { _ = cmd.Process.Kill() }()

			var group int
			for end := time.Now().Add(10 * time.Second); group == 0; time.Sleep(20 * time.Millisecond) {
				b, _ := os.ReadFile(pidFile)
				if s := string(b); strings.HasSuffix(s, "\n") {
					group, _ = strconv.Atoi(strings.TrimSpace(s))
				} else if time.Now().After(end) {
					t.Fatal("the check did not start")
				}
			}
			defer func() { _ = syscall.Kill(-group, syscall.SIGKILL) }()

			if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
				t.Fatal(err)
			}
			if nohup {
				select {
				case err := <-exited:
					t.Fatalf("the keeper left on an ignored hangup: %v", err)
				case <-time.After(500 * time.Millisecond):
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case err := <-exited:
				if err != nil {
					t.Fatalf("keeper: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the keeper did not stop")
			}
			for end := time.Now().Add(2 * time.Second); syscall.Kill(-group, 0) == nil; time.Sleep(20 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("the check outlived the keeper")
				}
			}
		})
	}
}
