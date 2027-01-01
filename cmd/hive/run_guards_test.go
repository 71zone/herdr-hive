package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCancelLockRealCancelPath(t *testing.T) {
	repo := initTempGitRepo(t)
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HIVE_CONFIG", "")

	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	cfgYAML := fmt.Sprintf("version: 1\nproject: cancellock\nrepo: %s\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n    comb: true\n", repo)
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := Mutate(cfg.Project, cfgPath, true, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/queen"}
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: repo, Comb: repo}
		st.Cells = []*Cell{
			{ID: 1, Title: "running cell", Bee: "dev", Status: CellRunning, Created: time.Now().UTC()},
			{ID: 2, Title: "queued cell", Bee: "dev", Status: CellTodo, Created: time.Now().UTC()},
		}
		st.NextCellID = 3
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Exercise the real `hive cell cancel` CLI path.
	if err := cmdCell([]string{"cancel", "1", "--note", "stop now", "-c", cfgPath}); err != nil {
		t.Fatalf("cmdCell cancel: %v", err)
	}

	st, err := View(cfg.Project)
	if err != nil {
		t.Fatal(err)
	}
	if st.Cells[0].Status != CellCancelled || st.Cells[0].Note != "stop now" {
		t.Fatalf("cell 1 after cancel: %+v", st.Cells[0])
	}
	if st.Bees["dev"].IdleHEAD == "" {
		t.Fatalf("expected IdleHEAD to be recorded on cancel")
	}

	// Simulate the bee committing anyway while idle.
	newSHA := gitCommitFile(t, repo, "rogue.txt", []byte("oops\n"), "feat: rogue commit")

	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = newSHA
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	evs := Tick(f, cfg, st, now)
	if len(evs) != 1 || evs[0].Type != "rogue_commit" {
		t.Fatalf("expected rogue_commit event, got %+v", evs)
	}
	if st.Bees["dev"].ContextGate != "pending" || !strings.Contains(st.Bees["dev"].ContextGateNote, "rogue_commit") {
		t.Fatalf("expected pending context gate with note, got gate=%q note=%q", st.Bees["dev"].ContextGate, st.Bees["dev"].ContextGateNote)
	}
	if st.Cells[1].Status != CellTodo {
		t.Fatalf("cell #2 must not dispatch while locked, got %s", st.Cells[1].Status)
	}
	if len(f.promptsTo("p-queen")) != 1 {
		t.Fatalf("expected 1 queen prompt, got %v", f.promptsTo("p-queen"))
	}

	// Second tick: queen is not notified again, cell #2 still blocked by gate.
	evs2 := Tick(f, cfg, st, now.Add(5*time.Second))
	if len(evs2) != 0 || len(f.promptsTo("p-queen")) != 1 {
		t.Fatalf("expected no repeat alert on tick 2, got evs=%+v prompts=%v", evs2, f.promptsTo("p-queen"))
	}

	// `hive keep dev` clears gate and refreshes IdleHEAD so cell #2 dispatches cleanly.
	if _, err := contextGateAct(f, nil, st, "dev", "keep"); err != nil {
		t.Fatalf("contextGateAct keep: %v", err)
	}
	evs3 := Tick(f, cfg, st, now.Add(10*time.Second))
	if st.Cells[1].Status != CellRunning {
		t.Fatalf("expected cell #2 running after keep, got %s (evs=%+v)", st.Cells[1].Status, evs3)
	}
	for _, e := range evs3 {
		if e.Type == "rogue_commit" {
			t.Fatalf("unexpected rogue_commit after keep: %+v", evs3)
		}
	}
}

func TestCancelLockDoesNotTriggerWithoutMove(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base111"

	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "running", Bee: "dev", Status: CellRunning},
		},
	}
	if _, _, err := cancelCell(f, st, 1, "", false); err != nil {
		t.Fatal(err)
	}
	evs := Tick(f, cfg, st, time.Now().UTC())
	if len(evs) != 0 || st.Bees["dev"].ContextGate != "" {
		t.Fatalf("expected no rogue_commit when HEAD unchanged, got evs=%+v gate=%q", evs, st.Bees["dev"].ContextGate)
	}
}

func TestCancelLockSkipsNonCombBee(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base111"

	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/repo", Comb: "", IdleHEAD: "base111"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "running", Bee: "dev", Status: CellRunning},
		},
	}
	if _, _, err := cancelCell(f, st, 1, "", false); err != nil {
		t.Fatal(err)
	}
	f.gitOut["rev-parse HEAD"] = "queen222"
	evs := Tick(f, cfg, st, time.Now().UTC())
	for _, ev := range evs {
		if ev.Type == "rogue_commit" {
			t.Fatalf("unexpected rogue_commit for non-comb bee: %+v", evs)
		}
	}
	if st.Bees["dev"].ContextGate != "" {
		t.Fatalf("expected empty context gate for non-comb bee, got %q", st.Bees["dev"].ContextGate)
	}
}

func TestCellTimeoutAndOff(t *testing.T) {
	t.Run("warns_at_80_blocks_only_when_stalled", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		f.screens = map[string]string{"p-dev": "thinking..."}
		ten := 10
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{CellTimeoutMin: &ten}}
		cfg.applyDefaults()

		t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}

		evs := Tick(f, cfg, st, t0.Add(8*time.Minute))
		if len(evs) != 1 || evs[0].Type != "timeout_warning" {
			t.Fatalf("expected timeout_warning at 80%%, got %+v", evs)
		}
		evs = Tick(f, cfg, st, t0.Add(9*time.Minute))
		if len(evs) != 0 {
			t.Fatalf("expected no duplicate timeout_warning at 90%%, got %+v", evs)
		}
		evs = Tick(f, cfg, st, t0.Add(10*time.Minute))
		if st.Cells[0].Status != CellRunning || len(evs) != 0 {
			t.Fatalf("working bee must keep its cell at 100%%, got status=%s note=%q evs=%+v", st.Cells[0].Status, st.Cells[0].Note, evs)
		}
		// The screen has not changed since the 8m sample: the stall guard
		// fires at 18m, and only then does the timeout block the cell.
		evs = Tick(f, cfg, st, t0.Add(18*time.Minute))
		if st.Cells[0].Status != CellRunning || len(evs) != 1 || evs[0].Type != "stall" {
			t.Fatalf("expected only a stall notice, got status=%s evs=%+v", st.Cells[0].Status, evs)
		}
		evs = Tick(f, cfg, st, t0.Add(18*time.Minute+3*time.Second))
		if st.Cells[0].Status != CellBlocked || !strings.Contains(st.Cells[0].Note, "timed out") || !strings.Contains(st.Cells[0].Note, "stalled") {
			t.Fatalf("expected blocked stalled cell, got status=%s note=%q", st.Cells[0].Status, st.Cells[0].Note)
		}
		if len(evs) != 1 || evs[0].Type != "blocked" {
			t.Fatalf("expected blocked event, got %+v", evs)
		}
	})

	t.Run("disabled_when_zero", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		zero := 0
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{CellTimeoutMin: &zero}}
		cfg.applyDefaults()

		t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}
		evs := Tick(f, cfg, st, t0.Add(2*time.Hour))
		if len(evs) != 0 || st.Cells[0].Status != CellRunning {
			t.Fatalf("timeout=0 should be off, got evs=%+v status=%s", evs, st.Cells[0].Status)
		}
	})
}

func TestStallGuardAndMustNotTrigger(t *testing.T) {
	five := 5
	zero := 0
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	t.Run("triggers_once_and_never_blocks", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		f.screens = map[string]string{"p-dev": "compiling..."}
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{StallMin: &five, CellTimeoutMin: &zero}}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}

		Tick(f, cfg, st, t0)
		evs := Tick(f, cfg, st, t0.Add(5*time.Minute))
		if len(evs) != 1 || evs[0].Type != "stall" {
			t.Fatalf("expected stall event, got %+v", evs)
		}
		evs2 := Tick(f, cfg, st, t0.Add(15*time.Minute))
		if len(evs2) != 0 || st.Cells[0].Status != CellRunning {
			t.Fatalf("stall must notify once and never block, got evs=%+v status=%s", evs2, st.Cells[0].Status)
		}
	})

	t.Run("screen_change_resets_timer", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		f.screens = map[string]string{"p-dev": "step 1"}
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{StallMin: &five, CellTimeoutMin: &zero}}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}

		Tick(f, cfg, st, t0)
		f.screens["p-dev"] = "step 2"
		evs := Tick(f, cfg, st, t0.Add(4*time.Minute))
		evs = append(evs, Tick(f, cfg, st, t0.Add(8*time.Minute))...)
		if len(evs) != 0 {
			t.Fatalf("expected no stall when screen changed, got %+v", evs)
		}
	})
}

func TestPushDetectionAndNoNetwork(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	t.Run("detects_remote_ref_move_offline", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "idle"
		f.gitOut["rev-parse HEAD"] = "base111"
		f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = "refs/remotes/origin/hive/dev base111"
		f.gitOut["symbolic-ref --short -q HEAD"] = "hive/dev"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}},
		}
		Tick(f, cfg, st, t0)

		f.status["p-dev"] = "working"
		f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = "refs/remotes/origin/hive/dev pushed999"
		evs := Tick(f, cfg, st, t0.Add(time.Minute))
		if st.Cells[0].Status != CellBlocked || !strings.Contains(st.Cells[0].Note, "push detected") {
			t.Fatalf("expected push_detected block, got status=%s note=%q", st.Cells[0].Status, st.Cells[0].Note)
		}
		if len(evs) != 2 || evs[0].Type != "push_detected" || evs[1].Type != "blocked" {
			t.Fatalf("expected [push_detected blocked], got %+v", evs)
		}
		for _, c := range f.gitCalls {
			if strings.Contains(c, "ls-remote") {
				t.Fatalf("network git call forbidden: %q", c)
			}
		}
	})

	t.Run("unchanged_remote_refs_pass", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "idle"
		f.gitOut["rev-parse HEAD"] = "base111"
		f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = "refs/remotes/origin/main base111"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}},
		}
		Tick(f, cfg, st, t0)
		f.status["p-dev"] = "working"
		Tick(f, cfg, st, t0.Add(time.Minute))
		f.status["p-dev"] = "idle"
		f.gitOut["rev-list --count base111..HEAD"] = "1"
		f.gitOut["rev-parse --short HEAD"] = "abc1234"
		f.gitOut["status --porcelain"] = ""
		evs := Tick(f, cfg, st, t0.Add(2*time.Minute))
		if st.Cells[0].Status != CellDone {
			t.Fatalf("expected done, got %s (evs=%+v)", st.Cells[0].Status, evs)
		}
	})
}

func TestHookIntegrityGuard(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	t.Run("missing_guard_tells_queen_once", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "lefthook.yml"), []byte("pre-push:\n  commands:\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: dir, Comb: dir},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}
		evs := Tick(f, cfg, st, t0.Add(time.Minute))
		if len(evs) != 1 || evs[0].Type != "guard_missing" || st.Cells[0].Status != CellRunning {
			t.Fatalf("expected guard_missing without blocking, got evs=%+v status=%s", evs, st.Cells[0].Status)
		}
		evs2 := Tick(f, cfg, st, t0.Add(2*time.Minute))
		if len(evs2) != 0 || len(f.promptsTo("p-queen")) != 1 {
			t.Fatalf("expected single alert, got evs=%+v prompts=%v", evs2, f.promptsTo("p-queen"))
		}
	})

	t.Run("installed_guard_passes", func(t *testing.T) {
		dir := initTempGitRepo(t)
		if err := os.WriteFile(filepath.Join(dir, "lefthook.yml"), []byte("pre-push:\n  commands:\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := installRepoGuard(realHost{}, dir); err != nil {
			t.Fatal(err)
		}
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", CWD: dir, Comb: dir},
			},
			Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}},
		}
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		evs := (&tick{h: realHost{}, cfg: cfg, st: st, now: t0}).evs
		k := &tick{h: realHost{}, cfg: cfg, st: st, now: t0}
		k.checkHookIntegrity(st.Bees["dev"], st.Cells[0])
		if len(k.evs) != 0 || len(evs) != 0 {
			t.Fatalf("expected no guard_missing when installed, got %+v", k.evs)
		}
	})
}

func TestSharedTreeWarning(t *testing.T) {
	t.Run("warns_once_and_never_blocks", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-b1"] = "working"
		f.status["p-b2"] = "idle"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"b1":    {Bee: "b1", Agent: "p-b1", CWD: "/repo"},
				"b2":    {Bee: "b2", Agent: "p-b2", CWD: "/repo"},
			},
			Cells: []*Cell{{ID: 1, Title: "w", Bee: "b1", Status: CellRunning, Dispatched: t0}},
		}
		evs := Tick(f, cfg, st, t0.Add(time.Minute))
		if len(evs) != 1 || evs[0].Type != "shared_tree" || st.Cells[0].Status != CellRunning {
			t.Fatalf("expected shared_tree warning only, got evs=%+v status=%s", evs, st.Cells[0].Status)
		}
		evs2 := Tick(f, cfg, st, t0.Add(2*time.Minute))
		if len(evs2) != 0 {
			t.Fatalf("expected no duplicate shared_tree, got %+v", evs2)
		}
	})

	t.Run("combs_do_not_trigger", func(t *testing.T) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-b1"] = "working"
		f.status["p-b2"] = "idle"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
		cfg.applyDefaults()
		t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"b1":    {Bee: "b1", Agent: "p-b1", CWD: "/wt/b1", Comb: "/wt/b1"},
				"b2":    {Bee: "b2", Agent: "p-b2", CWD: "/wt/b2", Comb: "/wt/b2"},
			},
			Cells: []*Cell{{ID: 1, Title: "w", Bee: "b1", Status: CellRunning, Dispatched: t0}},
		}
		evs := Tick(f, cfg, st, t0.Add(time.Minute))
		if len(evs) != 0 {
			t.Fatalf("expected no shared_tree with combs, got %+v", evs)
		}
	})

	t.Run("bee_add_prints_warning_to_stderr", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
		if err := os.WriteFile(cfgPath, []byte("version: 1\nproject: p\nrepo: /repo\nqueen:\n  harness: omp\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		oldStderr := os.Stderr
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stderr = w
		addErr := cmdBee([]string{"add", "dev", "--harness", "omp", "-c", cfgPath})
		_ = w.Close()
		os.Stderr = oldStderr
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		if addErr != nil {
			t.Fatal(addErr)
		}
		if !strings.Contains(buf.String(), "shared_tree") {
			t.Fatalf("expected shared_tree warning on stderr, got %q", buf.String())
		}
	})
}

func TestRunGuardsConfigValidation(t *testing.T) {
	neg := -1
	cfg := &Config{
		Version: 1, Project: "p", Repo: "/repo",
		Queen: BeeSpec{Harness: "omp"},
		Guards: Guards{
			CellTimeoutMin: &neg,
			StallMin:       &neg,
			QuietS:         &neg,
			Busy:           map[string][]string{"omp": {"[bad"}},
		},
	}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "cell_timeout_min") || !strings.Contains(err.Error(), "stall_min") || !strings.Contains(err.Error(), "quiet_s") || !strings.Contains(err.Error(), "guards.busy.omp") {
		t.Fatalf("expected timeout, stall, quiet_s, and busy validation errors, got %v", err)
	}
	_ = slices.Contains([]string{}, "")
}

func TestScreenBusyAndStallInterplay(t *testing.T) {
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()

	if !cfg.ScreenBusy("agy", "auto · Gemini 4 · 1 task(s) · /tasks") {
		t.Fatal("expected agy footer with 1 task(s) to match busy")
	}
	if cfg.ScreenBusy("agy", "```\n1 task(s)\n```") {
		t.Fatal("code-fenced 1 task(s) must not match busy")
	}
	if cfg.ScreenBusy("omp", "1 task(s)") {
		t.Fatal("omp has no default busy pattern")
	}

	// Busy forever still triggers stall notice after stall_min.
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.screens = map[string]string{"p-dev": "? for shortcuts  1 task(s) · /tasks"}
	f.gitOut["rev-list --count base..HEAD"] = "0"
	f.gitOut["status --porcelain"] = ""

	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "agy", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "slow", Bee: "dev", Status: CellRunning, Base: "base", Dispatched: t0, GraceSince: t0},
		},
	}

	evs1 := Tick(f, cfg, st, t0.Add(time.Minute))
	if len(evs1) != 1 || evs1[0].Type != "busy" {
		t.Fatalf("expected 1 busy event, got %+v", evs1)
	}
	evs2 := Tick(f, cfg, st, t0.Add(11*time.Minute))
	if len(evs2) != 1 || evs2[0].Type != "stall" {
		t.Fatalf("expected 1 stall event while busy, got %+v", evs2)
	}
	if st.Cells[0].Nudges != 0 {
		t.Fatalf("expected 0 nudges while busy, got %d", st.Cells[0].Nudges)
	}
}

func TestSharedTreeWarnsOncePerBeeAndCanBeDisabled(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-b1"] = "working"
	f.status["p-b2"] = "idle"
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"b1":    {Bee: "b1", Agent: "p-b1", CWD: "/repo"},
		},
		Cells: []*Cell{{ID: 1, Title: "w", Bee: "b1", Status: CellRunning, Dispatched: t0}},
	}
	evs1 := Tick(f, cfg, st, t0.Add(time.Minute))
	if len(evs1) != 1 || evs1[0].Type != "shared_tree" || !st.SharedTreeWarnedBees["b1"] {
		t.Fatalf("expected shared_tree for b1, got evs=%+v warned=%v", evs1, st.SharedTreeWarnedBees)
	}
	// Adding b2 warns only for b2, and removing queen then re-adding does NOT re-warn b1 or b2.
	st.Bees["b2"] = &Bee{Bee: "b2", Agent: "p-b2", CWD: "/repo"}
	evs2 := Tick(f, cfg, st, t0.Add(2*time.Minute))
	if len(evs2) != 1 || evs2[0].Type != "shared_tree" || strings.Contains(evs2[0].Msg, "b1") || !strings.Contains(evs2[0].Msg, "b2") {
		t.Fatalf("expected shared_tree for b2 only, got %+v", evs2)
	}
	delete(st.Bees, "queen")
	Tick(f, cfg, st, t0.Add(3*time.Minute))
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
	evs3 := Tick(f, cfg, st, t0.Add(4*time.Minute))
	if len(evs3) != 0 {
		t.Fatalf("expected no repeat shared_tree after queen return, got %+v", evs3)
	}

	// guards.shared_tree: false disables all shared_tree warnings.
	off := false
	cfg.Guards.SharedTree = &off
	st2 := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"b1":    {Bee: "b1", Agent: "p-b1", CWD: "/repo"},
			"b2":    {Bee: "b2", Agent: "p-b2", CWD: "/repo"},
		},
	}
	if warns := sharedTreeWarningsFromConfig(cfg, true, nil); len(warns) != 0 {
		t.Fatalf("expected no config warnings when disabled, got %v", warns)
	}
	if evs := Tick(f, cfg, st2, t0); len(evs) != 0 {
		t.Fatalf("expected no shared_tree event when disabled, got %+v", evs)
	}
}

func TestSharedTreePerBeeOptOutAndWarnedBeesStayQuiet(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-reader"] = "idle"
	f.status["p-b1"] = "idle"
	off := false
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Queen: BeeSpec{Harness: "omp"}, Bees: map[string]BeeSpec{
		"reader": {Harness: "omp", SharedTree: &off},
		"b1":     {Harness: "omp"},
	}}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	// The config warning names b1 only, and nobody once b1 was warned for.
	if warns := sharedTreeWarningsFromConfig(cfg, true, nil); len(warns) != 1 || strings.Contains(warns[0], "reader") || !strings.Contains(warns[0], "b1") {
		t.Fatalf("config warnings %v", warns)
	}
	if warns := sharedTreeWarningsFromConfig(cfg, true, map[string]bool{"b1": true}); len(warns) != 0 {
		t.Fatalf("warned bee repeated: %v", warns)
	}

	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{Project: "p", Bees: map[string]*Bee{
		"queen":  {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
		"reader": {Bee: "reader", Agent: "p-reader", CWD: "/repo"},
	}}
	if evs := Tick(f, cfg, st, t0); len(evs) != 0 || st.SharedTreeWarnedBees["reader"] {
		t.Fatalf("opted-out bee warned: %+v", evs)
	}
	st.Bees["b1"] = &Bee{Bee: "b1", Agent: "p-b1", CWD: "/repo"}
	if evs := Tick(f, cfg, st, t0.Add(time.Minute)); len(evs) != 1 || strings.Contains(evs[0].Msg, "reader") {
		t.Fatalf("want one shared_tree for b1, got %+v", evs)
	}
	if evs := Tick(f, cfg, st, t0.Add(2*time.Minute)); len(evs) != 0 {
		t.Fatalf("repeated: %+v", evs)
	}
	// Issue 88: b1 leaves the state (hive rm) and comes back: no new warning.
	delete(st.Bees, "b1")
	Tick(f, cfg, st, t0.Add(3*time.Minute))
	st.Bees["b1"] = &Bee{Bee: "b1", Agent: "p-b1", CWD: "/repo"}
	if evs := Tick(f, cfg, st, t0.Add(4*time.Minute)); len(evs) != 0 {
		t.Fatalf("repeated after hive rm and spawn: %+v", evs)
	}
	// With a comb the mark goes, so losing the comb later warns again.
	st.Bees["b1"].Comb = "/wt/b1"
	Tick(f, cfg, st, t0.Add(5*time.Minute))
	st.Bees["b1"].Comb = ""
	if evs := Tick(f, cfg, st, t0.Add(6*time.Minute)); len(evs) != 1 || evs[0].Type != "shared_tree" {
		t.Fatalf("want a new warning once the comb is gone, got %+v", evs)
	}
}

func TestCancelAndStopCommands(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nproject: p\nrepo: "+dir+"\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	f.status["p-dev"] = "working"
	var out bytes.Buffer
	x := cio{h: f, out: &out}
	cancel := func(flags ...string) error {
		out.Reset()
		f.sentKeys = nil
		return x.cellCancel(append([]string{"1", "-c", path}, flags...))
	}
	for _, tc := range []struct {
		status string
		flag   string
		send   bool
	}{
		{CellRunning, "", true},
		{CellRunning, "--stop", true},
		{CellTodo, "", false},
		{CellBlocked, "", false},
		{CellRunning, "--keep-running", false},
	} {
		if err := Mutate("p", path, true, func(st *State) error {
			st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", CWD: dir}
			st.Cells = []*Cell{{ID: 1, Bee: "dev", Status: tc.status}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		var flags []string
		if tc.flag != "" {
			flags = append(flags, tc.flag)
		}
		if err := cancel(flags...); err != nil {
			t.Fatal(err)
		}
		st, err := View("p")
		if err != nil || st.Cells[0].Status != CellCancelled {
			t.Fatalf("%+v: state %v error %v", tc, st, err)
		}
		if (tc.send && !slices.Equal(f.sentKeys, []string{"p-dev:Escape"})) || (!tc.send && len(f.sentKeys) != 0) ||
			strings.Contains(out.String(), "keeps running") != (tc.flag == "--keep-running") {
			t.Fatalf("%+v: %s keys %v", tc, out.String(), f.sentKeys)
		}
	}
	events := filepath.Join(projectDir("p"), "events.jsonl")
	before, err := os.ReadFile(events)
	if err != nil {
		t.Fatal(err)
	}
	if err := cancel("--stop"); err != nil || !slices.Equal(f.sentKeys, []string{"p-dev:Escape"}) {
		t.Fatalf("retry: %v keys %v", err, f.sentKeys)
	}
	if after, err := os.ReadFile(events); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("retry changed cancellation events: %v", err)
	}
	f.status["p-dev"] = "idle"
	if err := cancel("--stop"); err == nil || !strings.Contains(err.Error(), "idle") || len(f.sentKeys) != 0 {
		t.Fatalf("idle retry: %v keys %v", err, f.sentKeys)
	}
	for _, name := range []string{"dev", "missing"} {
		if err := x.stop([]string{name, "-c", path}); err == nil || !strings.Contains(err.Error(), name) || len(f.sentKeys) != 0 {
			t.Fatalf("stop %s: %v keys %v", name, err, f.sentKeys)
		}
	}
	f.status["p-dev"] = "working"
	if err := x.stop([]string{"dev", "-c", path}); err != nil || !slices.Equal(f.sentKeys, []string{"p-dev:Escape"}) || !strings.Contains(out.String(), "sent Escape") {
		t.Fatalf("stop: %v keys %v output %s", err, f.sentKeys, out.String())
	}
}

func TestRetryInterruptOwnership(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		last   int
		status string
		when   time.Time
		send   bool
	}{
		{0, CellRunning, time.Time{}, false},
		{0, CellDone, now.Add(time.Second), false},
		{0, CellDone, now.Add(-time.Second), true},
		{1, CellTodo, time.Time{}, false},
		{2, CellTodo, time.Time{}, true},
	} {
		f := newFake()
		f.status["p-dev"] = "working"
		target := &Cell{ID: 2, Bee: "dev", Status: CellCancelled, Dispatched: now}
		st := &State{
			Bees:  map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", LastDispatch: tc.last}},
			Cells: []*Cell{target, {ID: 1, Bee: "dev", Status: tc.status, Dispatched: tc.when}},
		}
		err := retryInterrupt(f, st, target)
		if tc.send {
			if err != nil || !slices.Equal(f.sentKeys, []string{"p-dev:Escape"}) {
				t.Fatalf("%+v: %v keys %v", tc, err, f.sentKeys)
			}
		} else if err == nil || !strings.Contains(err.Error(), "#1") || len(f.sentKeys) != 0 {
			t.Fatalf("%+v: %v keys %v", tc, err, f.sentKeys)
		}
	}
}

func TestCancelWhileWorkingWarnsStopsAndCommitIsNotRogue(t *testing.T) {
	setup := func() (*fakeHost, *Config, *State) {
		f := newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "working"
		f.gitOut["rev-parse HEAD"] = "base111"
		cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{DigestS: new(0)}}
		cfg.applyDefaults()
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
				"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev"},
			},
			Cells: []*Cell{{ID: 1, Title: "long", Bee: "dev", Status: CellRunning}},
		}
		return f, cfg, st
	}

	f, cfg, st := setup()
	_, warn, err := cancelCell(f, st, 1, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warn, "keeps running") || !strings.Contains(warn, "--stop") || len(f.sentKeys) != 0 {
		t.Fatalf("warn %q keys %v", warn, f.sentKeys)
	}
	if st.Bees["dev"].CancelledWorking != 1 {
		t.Fatalf("cancel while working not recorded: %+v", st.Bees["dev"])
	}
	// The bee finishes its cancelled work and commits.
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "late222"
	evs := Tick(f, cfg, st, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	if len(evs) != 1 || evs[0].Type != "cancelled_commit" || evs[0].CellID != 1 || st.Bees["dev"].ContextGate != "" {
		t.Fatalf("want cancelled_commit without a gate, got %+v gate=%q", evs, st.Bees["dev"].ContextGate)
	}
	if q := f.promptsTo("p-queen"); len(q) != 1 || !strings.Contains(q[0], "cancelled_commit") {
		t.Fatalf("queen prompts %v", q)
	}

	// --stop sends Escape; an idle bee gets no warning and no key.
	f, _, st = setup()
	if _, warn, _ := cancelCell(f, st, 1, "", true); !strings.Contains(warn, "sent Escape") || len(f.sentKeys) != 1 || f.sentKeys[0] != "p-dev:Escape" {
		t.Fatalf("--stop: warn %q keys %v", warn, f.sentKeys)
	}
	f, _, st = setup()
	f.status["p-dev"] = "idle"
	if _, warn, _ := cancelCell(f, st, 1, "", true); warn != "" || len(f.sentKeys) != 0 || st.Bees["dev"].CancelledWorking != 0 {
		t.Fatalf("idle bee: warn %q keys %v", warn, f.sentKeys)
	}
}

// Issue 88: a screen that moves now and then stalls again; the queen is told
// once per run of the cell.
func TestStallToldOncePerCell(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "working"
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{DigestS: new(0)}}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "agy", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
		Cells: []*Cell{{ID: 1, Title: "long", Bee: "dev", Status: CellRunning, Dispatched: t0}},
	}
	var stalls int
	for i, screen := range []string{"one", "one", "two", "two"} {
		f.screens = map[string]string{"p-dev": screen}
		for _, e := range Tick(f, cfg, st, t0.Add(time.Duration(i)*11*time.Minute)) {
			if e.Type == "stall" {
				stalls++
			}
		}
	}
	var told int
	for _, m := range f.promptsTo("p-queen") {
		if strings.Contains(m, "stalled on cell #1") {
			told++
		}
	}
	if stalls != 2 || told != 1 {
		t.Fatalf("stalls %d, queen told %d times: %v", stalls, told, f.promptsTo("p-queen"))
	}
}

// Releasing a hive stop hold restarts the timeout clock, on both release
// paths: however long the hold was, the next turn without its report gets a
// reminder, not a timeout block.
func TestReleasedStopHoldRestartsTimeout(t *testing.T) {
	for name, tell := range map[string]bool{"hive tell": true, "the bee works again": false} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			now := time.Now()
			st := &State{
				Bees:  map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", CWD: t.TempDir()}},
				Cells: []*Cell{{ID: 1, Title: "audit", Bee: "dev", Status: CellRunning, NoCommit: true, Report: "audit.md", SawWorking: true, Dispatched: now, TimeoutMin: 30, TimeoutWarned: true, Hold: holdStopped}},
			}
			tick := func(status string, after time.Duration) {
				f.status["p-dev"] = status
				Tick(f, &Config{}, st, now.Add(after))
			}
			tick("idle", time.Minute)
			if tell {
				releaseStop(st, "dev", now.Add(2*time.Hour))
			}
			tick("working", 2*time.Hour+time.Second)
			tick("idle", 2*time.Hour+time.Minute)
			if c := st.Cells[0]; c.Status != CellRunning || c.Nudges != 1 || c.TimeoutWarned {
				t.Fatalf("status %s nudges %d warned %v note %q", c.Status, c.Nudges, c.TimeoutWarned, c.Note)
			}
		})
	}
}
