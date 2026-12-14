package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

	if err := k.pass(t0.Add(time.Second)); err != nil {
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
