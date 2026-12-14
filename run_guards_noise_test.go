package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hiveWithComb builds a repo with a bare origin (origin/HEAD set) and a comb
// worktree on branch hive/dev, all offline.
func hiveWithComb(t *testing.T) (repo, comb string) {
	t.Helper()
	repo = initTempGitRepo(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, repo, "init", "--bare", origin)
	runGit(t, repo, "remote", "add", "origin", origin)
	runGit(t, repo, "push", "-q", "origin", "main")
	runGit(t, repo, "remote", "set-head", "origin", "main")
	comb = filepath.Join(t.TempDir(), "comb-dev")
	runGit(t, repo, "worktree", "add", "-q", "-b", "hive/dev", comb, "main")
	return repo, comb
}

func commitIn(t *testing.T, dir, name, msg string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(msg+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", name)
	runGit(t, dir, "commit", "-q", "-m", msg)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func noiseState(comb string, cells ...*Cell) *State {
	return &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/queen"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: comb, Comb: comb},
		},
		Cells: cells,
	}
}

func evTypes(evs []Event) []string {
	out := make([]string, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Type)
	}
	return out
}

func TestPushDetectionIgnoresQueenRemoteMoves(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	start := func(t *testing.T) (repo, comb string, f *fakeHost, h *hybridHost, cfg *Config, st *State) {
		repo, comb = hiveWithComb(t)
		f = newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "idle"
		h = &hybridHost{fakeHost: f}
		cfg = &Config{Version: 1, Project: "p", Repo: repo}
		cfg.applyDefaults()
		st = noiseState(comb, &Cell{ID: 1, Title: "work", Bee: "dev", Status: CellTodo})
		Tick(h, cfg, st, t0)
		if st.Cells[0].Status != CellRunning || !st.Cells[0].RemoteRefsCaptured {
			t.Fatalf("cell not dispatched: %+v", st.Cells[0])
		}
		f.status["p-dev"] = "working"
		return
	}

	t.Run("queen_push_and_pull_do_not_block", func(t *testing.T) {
		repo, comb, _, h, cfg, st := start(t)
		// The queen pushes other work to origin/main; origin/HEAD follows.
		commitIn(t, repo, "other.txt", "feat: other bee work")
		runGit(t, repo, "push", "-q", "origin", "main")
		// The bee works on its cell meanwhile.
		commitIn(t, comb, "cell.txt", "feat: cell work")
		evs := Tick(h, cfg, st, t0.Add(time.Minute))
		if st.Cells[0].Status != CellRunning {
			t.Fatalf("queen push blocked the cell: note=%q evs=%v", st.Cells[0].Note, evTypes(evs))
		}
	})

	t.Run("bee_push_of_own_branch_blocks", func(t *testing.T) {
		_, comb, _, h, cfg, st := start(t)
		commitIn(t, comb, "cell.txt", "feat: cell work")
		runGit(t, comb, "push", "-q", "origin", "hive/dev")
		Tick(h, cfg, st, t0.Add(time.Minute))
		if st.Cells[0].Status != CellBlocked || !strings.Contains(st.Cells[0].Note, "refs/remotes/origin/hive/dev") {
			t.Fatalf("expected push block on bee branch, got status=%s note=%q", st.Cells[0].Status, st.Cells[0].Note)
		}
	})

	t.Run("bee_push_of_cell_work_to_main_blocks", func(t *testing.T) {
		_, comb, _, h, cfg, st := start(t)
		commitIn(t, comb, "cell.txt", "feat: cell work")
		runGit(t, comb, "push", "-q", "origin", "HEAD:main")
		Tick(h, cfg, st, t0.Add(time.Minute))
		if st.Cells[0].Status != CellBlocked || !strings.Contains(st.Cells[0].Note, "refs/remotes/origin/main") {
			t.Fatalf("expected push block on origin/main, got status=%s note=%q", st.Cells[0].Status, st.Cells[0].Note)
		}
	})
}

func TestRogueCommitNoise(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	setup := func(t *testing.T, cells ...*Cell) (repo, comb string, f *fakeHost, h *hybridHost, cfg *Config, st *State) {
		repo, comb = hiveWithComb(t)
		f = newFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "idle"
		h = &hybridHost{fakeHost: f}
		cfg = &Config{Version: 1, Project: "p", Repo: repo}
		cfg.applyDefaults()
		st = noiseState(comb, cells...)
		recordBeeIdleHEAD(h, st.Bees["dev"])
		return
	}
	noGate := func(t *testing.T, st *State, evs []Event) {
		t.Helper()
		for _, e := range evs {
			if e.Type == "rogue_commit" {
				t.Fatalf("unexpected rogue_commit: %+v", e)
			}
		}
		if st.Bees["dev"].ContextGate != "" {
			t.Fatalf("context gate set: %q (%s)", st.Bees["dev"].ContextGate, st.Bees["dev"].ContextGateNote)
		}
	}

	t.Run("commit_in_blocked_cell", func(t *testing.T) {
		_, comb, _, h, cfg, st := setup(t,
			&Cell{ID: 1, Title: "a", Bee: "dev", Status: CellDone},
			&Cell{ID: 2, Title: "b", Bee: "dev", Status: CellBlocked, Note: "push detected"})
		head := commitIn(t, comb, "late.txt", "feat: still on cell 2")
		noGate(t, st, Tick(h, cfg, st, t0))
		if st.Bees["dev"].IdleHEAD != head {
			t.Fatalf("IdleHEAD not refreshed for blocked cell: %s", st.Bees["dev"].IdleHEAD)
		}
		// Cancelling the blocked cell leaves no stale HEAD behind.
		if _, _, err := cancelCell(h, st, 2, "", false); err != nil {
			t.Fatal(err)
		}
		noGate(t, st, Tick(h, cfg, st, t0.Add(time.Minute)))
	})

	t.Run("commit_just_after_finish_is_late_commit", func(t *testing.T) {
		_, comb, f, h, cfg, st := setup(t, &Cell{ID: 1, Title: "a", Bee: "dev", Status: CellDone})
		cfg.Guards.DigestS = new(0)
		st.Bees["dev"].FinishedAt = t0
		commitIn(t, comb, "late.txt", "fix: wrap up")
		evs := Tick(h, cfg, st, t0.Add(30*time.Second))
		noGate(t, st, evs)
		if got := evTypes(evs); len(got) != 1 || got[0] != "late_commit" {
			t.Fatalf("expected [late_commit], got %v", got)
		}
		if len(f.promptsTo("p-queen")) != 1 {
			t.Fatalf("expected one queen notice, got %v", f.promptsTo("p-queen"))
		}
	})

	t.Run("queen_fast_forward_and_rebase_are_branch_moved", func(t *testing.T) {
		repo, comb, f, h, cfg, st := setup(t, &Cell{ID: 1, Title: "a", Bee: "dev", Status: CellDone})
		commitIn(t, repo, "q1.txt", "feat: queen merged other bee")
		runGit(t, comb, "merge", "-q", "--ff-only", "main")
		evs := Tick(h, cfg, st, t0)
		noGate(t, st, evs)
		if got := evTypes(evs); len(got) != 1 || got[0] != "branch_moved" {
			t.Fatalf("expected [branch_moved] after fast-forward, got %v", got)
		}

		// The bee's own finished commit, then the queen rebases the branch.
		commitIn(t, comb, "cell.txt", "feat: cell work")
		recordBeeIdleHEAD(h, st.Bees["dev"])
		commitIn(t, repo, "q2.txt", "feat: more main work")
		runGit(t, comb, "rebase", "-q", "main")
		evs = Tick(h, cfg, st, t0.Add(time.Minute))
		noGate(t, st, evs)
		if got := evTypes(evs); len(got) != 1 || got[0] != "branch_moved" {
			t.Fatalf("expected [branch_moved] after rebase, got %v", got)
		}
		if len(f.promptsTo("p-queen")) != 0 {
			t.Fatalf("branch_moved must not prompt the queen, got %v", f.promptsTo("p-queen"))
		}

		// A real commit while idle still raises rogue_commit.
		commitIn(t, comb, "rogue.txt", "feat: rogue")
		evs = Tick(h, cfg, st, t0.Add(2*time.Minute))
		if got := evTypes(evs); len(got) != 1 || got[0] != "rogue_commit" || st.Bees["dev"].ContextGate != "pending" {
			t.Fatalf("expected rogue_commit with pending gate, got %v gate=%q", got, st.Bees["dev"].ContextGate)
		}
	})
}

func TestWaitBeeSettled(t *testing.T) {
	f := newFake()
	calls := 0
	f.statusFn = func(string) (string, error) {
		calls++
		if calls < 4 {
			return "working", nil
		}
		return "idle", nil
	}
	if got := waitBeeSettled(f, "p-dev", time.Second, time.Millisecond); got != "idle" || calls != 4 {
		t.Fatalf("expected idle after 4 polls, got %q after %d", got, calls)
	}

	f.statusFn = func(string) (string, error) { return "working", nil }
	if got := waitBeeSettled(f, "p-dev", 20*time.Millisecond, time.Millisecond); got != "working" {
		t.Fatalf("expected working after timeout, got %q", got)
	}
	st := noiseState("/wt/dev")
	if _, err := contextGateAct(f, nil, st, "dev", "keep"); err == nil || !strings.Contains(err.Error(), "must be idle or done") {
		t.Fatalf("expected idle error after timeout, got %v", err)
	}
}
