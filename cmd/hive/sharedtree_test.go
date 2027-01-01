package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pushWorld is a bare origin, the main checkout cloned from it, and a second
// clone ("bot") that stands for anyone else pushing to origin.
type pushWorld struct {
	origin, repo, bot string
}

func newPushWorld(t *testing.T) pushWorld {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	initCommitted(t, seed, map[string]string{"README.md": "seed\n"})
	origin := filepath.Join(base, "origin.git")
	gitIn(t, base, "clone", "-q", "--bare", seed, origin)
	w := pushWorld{origin: origin, repo: filepath.Join(base, "repo"), bot: filepath.Join(base, "bot")}
	gitIn(t, base, "clone", "-q", origin, w.repo)
	gitIn(t, base, "clone", "-q", origin, w.bot)
	return w
}

// botPush makes one commit in the bot clone and pushes it to origin main.
func (w pushWorld) botPush(t *testing.T, file string) {
	t.Helper()
	commitFile(t, w.bot, file, file+"\n")
	gitPush(t, w.bot, "origin", "main")
}

func pushTestState(dev *Bee, queenCWD string) *State {
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: queenCWD}
	st.Bees[dev.Bee] = dev
	return st
}

func pushTestCfg(repo string) *Config {
	cfg := &Config{Version: 1, Project: "p", Repo: repo}
	cfg.applyDefaults()
	return cfg
}

func hasEvent(evs []Event, typ string) bool {
	for _, e := range evs {
		if e.Type == typ {
			return true
		}
	}
	return false
}

// Issue #44: the queen's git fetch or pull in the main checkout moves
// refs/remotes/origin/main. That is never a bee push.
func TestPushDetectionIgnoresQueenFetchAndPull(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	for _, how := range []string{"fetch", "pull"} {
		t.Run("no_comb_bee_"+how, func(t *testing.T) {
			w := newPushWorld(t)
			f := realGitFake()
			f.status["p-queen"] = "idle"
			f.status["p-dev"] = "idle"
			st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: w.repo}, w.repo)
			st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
			cfg := pushTestCfg(w.repo)
			Tick(f, cfg, st, t0)
			if st.Cells[0].Status != CellRunning {
				t.Fatalf("cell not dispatched: %s %q", st.Cells[0].Status, st.Cells[0].Note)
			}
			w.botPush(t, "release.txt")
			if how == "fetch" {
				gitIn(t, w.repo, "fetch", "-q", "origin")
			} else {
				gitIn(t, w.repo, "pull", "-q", "--ff-only")
			}
			f.status["p-dev"] = "working"
			evs := Tick(f, cfg, st, t0.Add(time.Minute))
			if st.Cells[0].Status != CellRunning || hasEvent(evs, "push_detected") || hasEvent(evs, "push_unclear") {
				t.Fatalf("queen %s blocked or warned: status=%s note=%q events=%v", how, st.Cells[0].Status, st.Cells[0].Note, eventTypes(evs))
			}
		})
	}

	t.Run("comb_bee_queen_pull", func(t *testing.T) {
		w := newPushWorld(t)
		comb := filepath.Join(filepath.Dir(w.repo), "comb-dev")
		gitIn(t, w.repo, "worktree", "add", "-q", "-b", "hive/dev", comb)
		f := realGitFake()
		f.status["p-queen"] = "idle"
		f.status["p-dev"] = "idle"
		st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: comb, Comb: comb, Branch: "hive/dev"}, w.repo)
		st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
		cfg := pushTestCfg(w.repo)
		Tick(f, cfg, st, t0)
		commitFile(t, comb, "a.txt", "a\n")
		w.botPush(t, "release.txt")
		gitIn(t, w.repo, "pull", "-q", "--ff-only")
		f.status["p-dev"] = "working"
		evs := Tick(f, cfg, st, t0.Add(time.Minute))
		if st.Cells[0].Status != CellRunning || hasEvent(evs, "push_detected") || hasEvent(evs, "push_unclear") {
			t.Fatalf("queen pull blocked or warned a comb cell: status=%s note=%q events=%v", st.Cells[0].Status, st.Cells[0].Note, eventTypes(evs))
		}
	})
}

// A push the bee can cause from its own comb still blocks the cell.
func TestPushDetectionBlocksPushFromComb(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct{ name, refspec string }{
		{"bee_branch", "hive/dev"},
		{"cell_commit_under_other_name", "HEAD:refs/heads/other"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newPushWorld(t)
			comb := filepath.Join(filepath.Dir(w.repo), "comb-dev")
			gitIn(t, w.repo, "worktree", "add", "-q", "-b", "hive/dev", comb)
			f := realGitFake()
			f.status["p-queen"] = "idle"
			f.status["p-dev"] = "idle"
			st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: comb, Comb: comb, Branch: "hive/dev"}, w.repo)
			st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
			cfg := pushTestCfg(w.repo)
			Tick(f, cfg, st, t0)
			commitFile(t, comb, "a.txt", "a\n")
			gitPush(t, comb, "origin", c.refspec)
			f.status["p-dev"] = "working"
			evs := Tick(f, cfg, st, t0.Add(time.Minute))
			if st.Cells[0].Status != CellBlocked || !strings.Contains(st.Cells[0].Note, "push detected") {
				t.Fatalf("expected push_detected block, got status=%s note=%q events=%v", st.Cells[0].Status, st.Cells[0].Note, eventTypes(evs))
			}
		})
	}
}

// A push of the shared branch from a tree the bee shares with the queen
// cannot be told apart from the queen's push: an event once, never a block,
// and the queen hears of it when the cell stops running.
func TestPushDetectionWarnsForSharedBranchPush(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	w := newPushWorld(t)
	f := realGitFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: w.repo}, w.repo)
	st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
	cfg := pushTestCfg(w.repo)
	cfg.Guards.DigestS = new(0) // count queen prompts per notice
	Tick(f, cfg, st, t0)
	commitFile(t, w.repo, "a.txt", "a\n")
	gitPush(t, w.repo, "origin", "main")
	f.status["p-dev"] = "working"
	evs := Tick(f, cfg, st, t0.Add(time.Minute))
	if st.Cells[0].Status != CellRunning || hasEvent(evs, "push_detected") || !hasEvent(evs, "push_unclear") {
		t.Fatalf("expected push_unclear warning, no block: status=%s note=%q events=%v", st.Cells[0].Status, st.Cells[0].Note, eventTypes(evs))
	}
	evs = Tick(f, cfg, st, t0.Add(2*time.Minute))
	if hasEvent(evs, "push_unclear") {
		t.Fatalf("warned twice for one push: %v", eventTypes(evs))
	}
	if q := strings.Join(f.promptsTo("p-queen"), "\n"); strings.Contains(q, "push_unclear") {
		t.Fatalf("queen interrupted while the cell runs: %q", q)
	}
	f.status["p-dev"] = "idle"
	Tick(f, cfg, st, t0.Add(3*time.Minute))
	if st.Cells[0].Status == CellRunning {
		t.Fatalf("cell still running: %q", st.Cells[0].Note)
	}
	if n := strings.Count(strings.Join(f.promptsTo("p-queen"), "\n"), "push_unclear"); n != 1 {
		t.Fatalf("queen told %d times, want once: %v", n, f.promptsTo("p-queen"))
	}
}

// Issue #50: unclear pushes of one cell, in several ticks, reach the queen as
// one message that lists them; a (repo, ref, sha) seen again is not repeated.
func TestPushUnclearMergedPerCell(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	w := newPushWorld(t)
	f := realGitFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: w.repo}, w.repo)
	st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
	cfg := pushTestCfg(w.repo)
	cfg.Guards.DigestS = new(0) // count queen prompts per notice
	Tick(f, cfg, st, t0)
	dispatchRefs := st.Cells[0].RemoteRefs
	commitFile(t, w.repo, "a.txt", "a\n")
	gitPush(t, w.repo, "origin", "main")
	f.status["p-dev"] = "working"
	evs := Tick(f, cfg, st, t0.Add(time.Minute))
	gitPush(t, w.repo, "origin", "HEAD:refs/heads/other")
	st.Cells[0].RemoteRefs = dispatchRefs // the origin/main move shows again
	evs = append(evs, Tick(f, cfg, st, t0.Add(2*time.Minute))...)
	var unclear []string
	for _, e := range evs {
		if e.Type == "push_unclear" {
			unclear = append(unclear, e.Msg)
		}
	}
	if len(unclear) != 2 || strings.Contains(unclear[1], "origin/main") {
		t.Fatalf("push_unclear events %q, want origin/main then origin/other only", unclear)
	}
	f.status["p-dev"] = "idle"
	Tick(f, cfg, st, t0.Add(3*time.Minute))
	var told []string
	for _, p := range f.promptsTo("p-queen") {
		if strings.Contains(p, "push_unclear") {
			told = append(told, p)
		}
	}
	if len(told) != 1 || !strings.Contains(told[0], "refs/remotes/origin/main") || !strings.Contains(told[0], "refs/remotes/origin/other") {
		t.Fatalf("queen told %q, want one message with both pushes", told)
	}
}

// Issue #50: a --no-commit cell gets no push detection, and the queen pushing
// commits made before the cell started is not taken for the bee's push.
func TestPushUnclearQuietForQueenPushes(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name     string
		noCommit bool
	}{{"no_commit_cell", true}, {"queen_pushes_earlier_commit", false}} {
		t.Run(c.name, func(t *testing.T) {
			w := newPushWorld(t)
			f := realGitFake()
			f.status["p-queen"] = "idle"
			f.status["p-dev"] = "idle"
			st := pushTestState(&Bee{Bee: "dev", Agent: "p-dev", CWD: w.repo}, w.repo)
			st.Cells = []*Cell{{ID: 1, Title: "audit", Bee: "dev", Status: CellTodo, NoCommit: c.noCommit}}
			cfg := pushTestCfg(w.repo)
			commitFile(t, w.repo, "queen.txt", "q\n") // the queen's commit, not pushed yet
			Tick(f, cfg, st, t0)
			if st.Cells[0].Status != CellRunning {
				t.Fatalf("cell not dispatched: %s %q", st.Cells[0].Status, st.Cells[0].Note)
			}
			if c.noCommit {
				commitFile(t, w.repo, "queen2.txt", "q\n") // made during the cell
			}
			gitPush(t, w.repo, "origin", "main")
			f.status["p-dev"] = "working"
			evs := Tick(f, cfg, st, t0.Add(time.Minute))
			if hasEvent(evs, "push_unclear") || hasEvent(evs, "push_detected") || st.Cells[0].Status != CellRunning {
				t.Fatalf("queen push reported: status=%s events=%v", st.Cells[0].Status, eventTypes(evs))
			}
		})
	}
}

// sharedTreeWorld is one repo two bees without a comb work in.
func sharedTreeWorld(t *testing.T) (repo string, f *fakeHost, st *State, cfg *Config) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo = filepath.Join(t.TempDir(), "repo")
	initCommitted(t, repo, map[string]string{"README.md": "r\n"})
	f = realGitFake()
	f.status["p-queen"] = "idle"
	f.status["p-a"] = "idle"
	f.status["p-b"] = "idle"
	st = newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: repo}
	st.Bees["a"] = &Bee{Bee: "a", Agent: "p-a", CWD: repo}
	st.Bees["b"] = &Bee{Bee: "b", Agent: "p-b", CWD: repo}
	cfg = &Config{Version: 1, Project: "p", Repo: repo, Bees: map[string]BeeSpec{"a": {Harness: "omp"}, "b": {Harness: "omp"}}}
	cfg.applyDefaults()
	return repo, f, st, cfg
}

// destructive is a fix instruction that rewrites or reverts commits.
func destructive(s string) bool {
	for _, p := range []string{"reset --soft", "Squash them", "git commit --amend", "Revert or remove", "git revert", "delete them"} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// Issues #42 and #43: two cells in one tree at the same time. The keeper now
// holds the second cell until the first is done.
func TestSharedTreeCellsRunOneAtATime(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	repo, f, st, cfg := sharedTreeWorld(t)
	st.Cells = []*Cell{
		{ID: 1, Title: "a docs", Bee: "a", Status: CellTodo, Allow: []string{"docs/a/**"}},
		{ID: 2, Title: "b docs", Bee: "b", Status: CellTodo, Allow: []string{"docs/b/**"}},
	}
	Tick(f, cfg, st, t0)
	if st.Cells[0].Status != CellRunning {
		t.Fatalf("cell 1 not dispatched: %s", st.Cells[0].Status)
	}
	if st.Cells[1].Status != CellTodo || st.Cells[1].Note != "waiting: tree shared with #1" {
		t.Fatalf("cell 2 should wait: status=%s note=%q", st.Cells[1].Status, st.Cells[1].Note)
	}
	f.status["p-a"] = "working"
	Tick(f, cfg, st, t0.Add(time.Minute))
	sha := commitFile(t, repo, "docs/a/x.md", "x\n")
	f.status["p-a"] = "idle"
	Tick(f, cfg, st, t0.Add(2*time.Minute))
	if st.Cells[0].Status != CellDone || st.Cells[0].Commit != sha {
		t.Fatalf("cell 1: status=%s commit=%q note=%q", st.Cells[0].Status, st.Cells[0].Commit, st.Cells[0].Note)
	}
	if st.Cells[1].Status != CellRunning || st.Cells[1].Note != "" {
		t.Fatalf("cell 2 not dispatched after #1: status=%s note=%q", st.Cells[1].Status, st.Cells[1].Note)
	}
	f.status["p-b"] = "working"
	Tick(f, cfg, st, t0.Add(4*time.Minute))
	sha2 := commitFile(t, repo, "docs/b/y.md", "y\n")
	f.status["p-b"] = "idle"
	Tick(f, cfg, st, t0.Add(5*time.Minute))
	if st.Cells[1].Status != CellDone || st.Cells[1].Commit != sha2 {
		t.Fatalf("cell 2: status=%s commit=%q note=%q", st.Cells[1].Status, st.Cells[1].Commit, st.Cells[1].Note)
	}
}

// --parallel: both cells run at once, the count and scope checks are off for
// both, and no bee is told to rewrite or revert commits.
func TestSharedTreeParallelCellsSkipCountAndScope(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	repo, f, st, cfg := sharedTreeWorld(t)
	st.Cells = []*Cell{
		{ID: 1, Title: "a docs", Bee: "a", Status: CellTodo, Allow: []string{"docs/a/**"}},
		{ID: 2, Title: "b docs", Bee: "b", Status: CellTodo, Allow: []string{"docs/b/**"}, Parallel: true},
	}
	evs := Tick(f, cfg, st, t0)
	if st.Cells[0].Status != CellRunning || st.Cells[1].Status != CellRunning {
		t.Fatalf("both cells should run: %s %s", st.Cells[0].Status, st.Cells[1].Status)
	}
	if !hasEvent(evs, "tree_shared") {
		t.Fatalf("no tree_shared event: %v", eventTypes(evs))
	}
	// Issue 88: the queen asked for it with --parallel, so it is only logged.
	if slices.ContainsFunc(st.QueenDigest, func(d DigestLine) bool { return d.Kind == "tree_shared" }) ||
		slices.ContainsFunc(f.promptsTo("p-queen"), func(m string) bool { return strings.Contains(m, "tree_shared") }) {
		t.Fatalf("queen told about her own --parallel: %+v %v", st.QueenDigest, f.promptsTo("p-queen"))
	}
	if len(st.Cells[0].SharedWith) != 1 || st.Cells[0].SharedWith[0] != 2 || len(st.Cells[1].SharedWith) != 1 || st.Cells[1].SharedWith[0] != 1 {
		t.Fatalf("shared_with not recorded: %v %v", st.Cells[0].SharedWith, st.Cells[1].SharedWith)
	}
	f.status["p-a"] = "working"
	f.status["p-b"] = "working"
	Tick(f, cfg, st, t0.Add(time.Minute))
	// b commits first; a's commit then also carries b's uncommitted file.
	commitFile(t, repo, "docs/b/y.md", "y\n")
	writeTestFile(t, filepath.Join(repo, "docs/b/z.md"), "z\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "feat: a docs")
	writeTestFile(t, filepath.Join(repo, "docs/b/dirty.md"), "d\n")
	f.status["p-a"] = "idle"
	f.status["p-b"] = "idle"
	Tick(f, cfg, st, t0.Add(2*time.Minute))
	for _, c := range st.Cells {
		if c.Status != CellDone {
			t.Fatalf("cell %d: status=%s note=%q", c.ID, c.Status, c.Note)
		}
	}
	for _, agent := range []string{"p-a", "p-b"} {
		for _, p := range f.promptsTo(agent) {
			if destructive(p) {
				t.Fatalf("%s got a destructive fix instruction: %q", agent, p)
			}
		}
	}
}

// A non-parallel cell waits for a running --parallel cell in its tree.
func TestSharedTreeWaitsForParallelCell(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	_, f, st, cfg := sharedTreeWorld(t)
	st.Cells = []*Cell{
		{ID: 1, Title: "a", Bee: "a", Status: CellTodo, Parallel: true},
		{ID: 2, Title: "b", Bee: "b", Status: CellTodo},
	}
	Tick(f, cfg, st, t0)
	if st.Cells[0].Status != CellRunning || st.Cells[1].Status != CellTodo || st.Cells[1].Note != "waiting: tree shared with #1" {
		t.Fatalf("got %s / %s %q", st.Cells[0].Status, st.Cells[1].Status, st.Cells[1].Note)
	}
}

// A shared cell whose verify command fails is told to fix in a new commit,
// never to amend.
func TestSharedTreeVerifyFailureNoAmend(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	repo, f, st, cfg := sharedTreeWorld(t)
	fail := "false"
	st.Cells = []*Cell{{ID: 1, Title: "a", Bee: "a", Status: CellTodo, Parallel: true, Verify: &fail}}
	Tick(f, cfg, st, t0)
	f.status["p-a"] = "working"
	Tick(f, cfg, st, t0.Add(time.Minute))
	commitFile(t, repo, "a.txt", "a\n")
	f.status["p-a"] = "idle"
	f.verifyRes = map[string]fakeVerifyResult{"false": {exitCode: 1, output: "FAIL"}}
	for i := 2; i < 6 && st.Cells[0].Nudges == 0; i++ {
		Tick(f, cfg, st, t0.Add(time.Duration(i)*time.Minute))
	}
	ps := strings.Join(f.promptsTo("p-a"), "\n")
	if !strings.Contains(ps, "new commit") || destructive(ps) {
		t.Fatalf("verify nudge: %q", ps[strings.LastIndex(ps, "[hive]"):])
	}
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	mustMkdirAll(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gitPush runs git push without the agent push guard of the environment the
// tests may run in: these pushes go to a temp bare repo.
func gitPush(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "push", "-q"}, args...)...)
	cmd.Env = cleanGitEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git push %v: %v: %s", args, err, out)
	}
}

// Issue #43: one commit of bee a also holds bee b's file (one shared index).
// The scope check then names b's file and tells a to revert it.
func TestSharedTreeParallelScopeNotChecked(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	repo, f, st, cfg := sharedTreeWorld(t)
	st.Cells = []*Cell{
		{ID: 1, Title: "a docs", Bee: "a", Status: CellTodo, Allow: []string{"docs/a/**"}, Parallel: true},
		{ID: 2, Title: "b docs", Bee: "b", Status: CellTodo, Allow: []string{"docs/b/**"}},
	}
	Tick(f, cfg, st, t0)
	f.status["p-a"] = "working"
	f.status["p-b"] = "working"
	Tick(f, cfg, st, t0.Add(time.Minute))
	writeTestFile(t, filepath.Join(repo, "docs/b/y.md"), "y\n")
	writeTestFile(t, filepath.Join(repo, "docs/a/x.md"), "x\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "feat: a docs")
	f.status["p-a"] = "idle"
	Tick(f, cfg, st, t0.Add(2*time.Minute))
	if st.Cells[0].Status != CellDone {
		t.Fatalf("cell 1: status=%s note=%q", st.Cells[0].Status, st.Cells[0].Note)
	}
	for _, p := range f.promptsTo("p-a") {
		if destructive(p) {
			t.Fatalf("a got a destructive fix instruction: %q", p)
		}
	}
}

// hive cell show says when the commit-count and scope checks are off.
func TestCellDetailsShowsSharedTree(t *testing.T) {
	out := cellDetails(&Cell{ID: 3, Title: "x", Bee: "b", Status: CellDone, Parallel: true, SharedWith: []int{1, 2}}, nil)
	for _, want := range []string{"parallel:   yes", "shared:     ran in the same tree as #1 #2", "checks off"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cell show lacks %q:\n%s", want, out)
		}
	}
	if out := cellDetails(&Cell{ID: 4, Title: "y", Bee: "b", Status: CellDone}, nil); strings.Contains(out, "parallel:") || strings.Contains(out, "shared:") {
		t.Fatalf("plain cell shows shared-tree lines:\n%s", out)
	}
}
