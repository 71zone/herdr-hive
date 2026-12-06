package main

import (
	"bytes"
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
		t.Fatalf("cell not dispatched on first pass: %+v", st.Cells[0])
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
		t.Fatalf("dev not marked exhausted: %+v", st.Bees["dev"])
	}
	if _, ok := st.Bees["bk"]; !ok {
		t.Fatal("reserve bk was not started after config reload")
	}
	if got := st.Cells[0]; got.Bee != "bk" || got.From != "dev" || got.Status != CellTodo {
		t.Fatalf("cell not swarmed to newly added reserve: %+v", got)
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
