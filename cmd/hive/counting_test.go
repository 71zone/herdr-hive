package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// countWorkspace is a project repo on main with one comb bee "dev", spawned
// with real git. children lists child repos of repos: (made as clones).
func countWorkspace(t *testing.T, children ...string) (root string, cfg *Config, f *fakeHost, st *State, w *Bee) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	base := t.TempDir()
	root = filepath.Join(base, "meta")
	ignore := ""
	for _, c := range children {
		ignore += "/" + c + "/\n"
	}
	initCommitted(t, root, map[string]string{".gitignore": ignore, "README.md": "meta"})
	for _, c := range children {
		up := filepath.Join(base, c+"-upstream")
		initCommitted(t, up, map[string]string{"app.txt": c})
		gitIn(t, base, "clone", "-q", up, filepath.Join(root, c))
	}
	cfg = childCfg(t, root)
	cfg.Repos = children
	f = realGitFake()
	f.status["p-queen"] = "idle"
	st = newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: root}
	w, _, err := Spawn(f, cfg, st, "dev")
	if err != nil {
		t.Fatal(err)
	}
	return root, cfg, f, st, w
}

// runCell queues cell id for dev, dispatches it, runs work in the comb, and
// lets the bee come back idle.
func runCell(t *testing.T, f *fakeHost, cfg *Config, st *State, id int, at time.Time, allow []string, work func()) *Cell {
	t.Helper()
	st.Bees["dev"].ContextGate = "" // the queen kept the bee after the last cell
	cell := &Cell{ID: id, Title: "cell", Bee: "dev", Status: CellTodo, Allow: allow}
	st.Cells = append(st.Cells, cell)
	Tick(f, cfg, st, at)
	if cell.Status != CellRunning {
		t.Fatalf("cell #%d not dispatched: %+v", id, cell)
	}
	work()
	finish(f, cfg, st, at.Add(time.Minute))
	return cell
}

// #27: the queen merges the comb branch into main (a merge commit), then
// queues the next cell; the bee makes one commit.
func TestCountAfterQueenMergesCombBranch(t *testing.T) {
	root, cfg, f, st, w := countWorkspace(t)
	a := runCell(t, f, cfg, st, 1, t0, nil, func() { commitFile(t, w.CWD, "a.txt", "a\n") })
	if a.Status != CellDone {
		t.Fatalf("cell A %s: %s", a.Status, a.Note)
	}
	gitIn(t, root, "merge", "-q", "--no-ff", "-m", "merge cell A", w.Branch)
	commitFile(t, root, "other.txt", "other\n")
	var sha string
	b := runCell(t, f, cfg, st, 2, t0.Add(time.Hour), nil, func() { sha = commitFile(t, w.CWD, "b.txt", "b\n") })
	if b.Status != CellDone || b.Commit != sha {
		t.Fatalf("cell B %s commit %q note %q, want done %s", b.Status, b.Commit, b.Note, sha)
	}
}

// #27 with the bee bringing the queen's merge into its comb branch before its
// one commit: the previous cell's commit and the merge come from main.
func TestCountAfterQueenMergeAndBeeSync(t *testing.T) {
	root, cfg, f, st, w := countWorkspace(t)
	runCell(t, f, cfg, st, 1, t0, nil, func() { commitFile(t, w.CWD, "a.txt", "a\n") })
	gitIn(t, root, "merge", "-q", "--no-ff", "-m", "merge cell A", w.Branch)
	commitFile(t, root, "other.txt", "other\n")
	var sha string
	b := runCell(t, f, cfg, st, 2, t0.Add(time.Hour), []string{"b.txt"}, func() {
		gitIn(t, w.CWD, "merge", "-q", "--ff-only", "main")
		sha = commitFile(t, w.CWD, "b.txt", "b\n")
	})
	if b.Status != CellDone || b.Commit != sha {
		t.Fatalf("cell B %s commit %q note %q, want done %s", b.Status, b.Commit, b.Note, sha)
	}
}

// #27/#34: the bee brings main into its comb branch during the cell (a
// fast-forward, or a merge after the queen merged the previous cell). Only
// commits not reachable from main count, and the contract guards look at the
// cell's own commit, not at main's.
func TestCountIgnoresCommitsFromMain(t *testing.T) {
	cases := []struct {
		name    string
		own     int
		bring   []string // how the bee brings main in
		done    bool
		noteHas string
	}{
		{"ff then one commit", 1, []string{"merge", "-q", "--ff-only", "main"}, true, ""},
		{"ff then no commit", 0, []string{"merge", "-q", "--ff-only", "main"}, false, "No commit was made;"},
		{"ff then two commits", 2, []string{"merge", "-q", "--ff-only", "main"}, false, "There are 2 commits"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, cfg, f, st, w := countWorkspace(t)
			var sha string
			cell := runCell(t, f, cfg, st, 1, t0, []string{"cell*.txt"}, func() {
				// main moves on while the cell runs (the keeper syncs a
				// clean comb at dispatch), then the bee brings it in
				for i := range 3 {
					commitFile(t, root, "main"+string(rune('a'+i))+".txt", "m\n")
				}
				gitIn(t, w.CWD, c.bring...)
				for i := range c.own {
					sha = commitFile(t, w.CWD, "cell"+string(rune('a'+i))+".txt", "c\n")
				}
			})
			if c.done {
				if cell.Status != CellDone || cell.Commit != sha {
					t.Fatalf("cell %s commit %q note %q, want done %s", cell.Status, cell.Commit, cell.Note, sha)
				}
				return
			}
			if cell.Status == CellDone || !strings.Contains(cell.Note, c.noteHas) {
				t.Fatalf("cell %s note %q, want %q", cell.Status, cell.Note, c.noteHas)
			}
			if strings.Contains(cell.Note, "reset --soft") {
				t.Fatalf("note suggests a reset over main's commits: %q", cell.Note)
			}
			if !strings.Contains(cell.Note, "3 commits from main are not counted") {
				t.Fatalf("note does not say main's commits do not count: %q", cell.Note)
			}
		})
	}
}

// Without commits from main the squash hint keeps the dispatch HEAD.
func TestCountTwoOwnCommitsKeepsResetHint(t *testing.T) {
	_, cfg, f, st, w := countWorkspace(t)
	cell := runCell(t, f, cfg, st, 1, t0, nil, func() {
		commitFile(t, w.CWD, "a.txt", "a\n")
		commitFile(t, w.CWD, "b.txt", "b\n")
	})
	if cell.Status == CellDone || !strings.Contains(cell.Note, "There are 2 commits") || !strings.Contains(cell.Note, "git reset --soft "+cell.Base) {
		t.Fatalf("cell %s note %q", cell.Status, cell.Note)
	}
}

// A bee that works on main itself (no comb) still has its commit counted.
func TestCountBeeOnMainBranch(t *testing.T) {
	root, cfg, f, st, _ := countWorkspace(t)
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: root}
	var sha string
	cell := runCell(t, f, cfg, st, 1, t0, nil, func() { sha = commitFile(t, root, "a.txt", "a\n") })
	if cell.Status != CellDone || cell.Commit != sha {
		t.Fatalf("cell %s commit %q note %q, want done %s", cell.Status, cell.Commit, cell.Note, sha)
	}
}

// #21: main moves on and the queen cherry-picks the child repo commit of
// cell A onto it. When cell B starts, the comb's child repo is still on A's
// own commit, behind main.
func cherryPickedWorkspace(t *testing.T) (root string, cfg *Config, f *fakeHost, st *State, w *Bee) {
	t.Helper()
	root, cfg, f, st, w = countWorkspace(t, "alpha")
	runCell(t, f, cfg, st, 1, t0, nil, func() { commitFile(t, w.SubDir("alpha"), "a.txt", "a\n") })
	if st.Cells[0].Status != CellDone {
		t.Fatalf("cell A %s: %s", st.Cells[0].Status, st.Cells[0].Note)
	}
	alpha := filepath.Join(root, "alpha")
	commitFile(t, alpha, "other.txt", "other\n")
	gitIn(t, alpha, "cherry-pick", st.Cells[0].Commit[len("alpha:"):])
	return root, cfg, f, st, w
}

// Issue #53: a clean comb with nothing unmerged is moved onto main before
// the cell starts, so the cell's base is main and no comb_behind is sent.
func TestDispatchSyncsCleanCombFirst(t *testing.T) {
	for _, detached := range []bool{false, true} {
		t.Run(map[bool]string{false: "branch", true: "detached"}[detached], func(t *testing.T) {
			root, cfg, f, st, w := cherryPickedWorkspace(t)
			alpha := w.SubDir("alpha")
			if detached {
				gitIn(t, alpha, "checkout", "-q", "--detach")
			}
			cell := queueNext(st, 2, false)
			evs := Tick(f, cfg, st, t0.Add(time.Hour))
			if cell.Status != CellRunning {
				t.Fatalf("cell %s: %s", cell.Status, cell.Note)
			}
			main := gitOut(t, filepath.Join(root, "alpha"), "rev-parse", "main")
			if cell.SubBases["alpha"] != main {
				t.Fatalf("cell base %q, want main %q", cell.SubBases["alpha"], main)
			}
			types := evTypes(evs)
			if !slices.Contains(types, "comb_synced") || slices.Contains(types, "comb_behind") {
				t.Fatalf("events %v", types)
			}
			if slices.Index(types, "comb_synced") > slices.Index(types, "dispatched") {
				t.Fatalf("synced after dispatch: %v", types)
			}
			if q := strings.Join(f.promptsTo("p-queen"), "\n"); strings.Contains(q, "comb_behind") {
				t.Fatalf("queen told comb_behind: %q", q)
			}
			if w.IdleSubHEADs["alpha"] != main {
				t.Fatalf("idle HEAD not refreshed: %v", w.IdleSubHEADs)
			}
		})
	}
}

// queueNext clears dev's gate and queues cell id for it.
func queueNext(st *State, id int, requireFresh bool) *Cell {
	st.Bees["dev"].ContextGate = ""
	c := &Cell{ID: id, Title: "next", Bee: "dev", Status: CellTodo, RequireFresh: requireFresh}
	st.Cells = append(st.Cells, c)
	return c
}

// Issue #52/#53: a comb that cannot sync gets one comb_behind notice that
// says why, before the cell starts; the same state is not told again, a
// new blocker is.
func TestDispatchCombBehindBlockedToldOncePerState(t *testing.T) {
	_, cfg, f, st, w := cherryPickedWorkspace(t)
	cfg.Guards.DigestS = new(0) // one prompt per notice, counted as it comes
	alpha := w.SubDir("alpha")
	commitFile(t, alpha, "extra.txt", "x\n")
	recordBeeIdleHEAD(f, w) // an earlier cell's commit, not a rogue one
	before := gitOut(t, alpha, "rev-parse", "HEAD")
	behindNotices := func() int {
		return strings.Count(strings.Join(f.promptsTo("p-queen"), "\n"), "comb_behind")
	}

	cell := queueNext(st, 2, false)
	evs := Tick(f, cfg, st, t0.Add(time.Hour))
	types := evTypes(evs)
	if cell.Status != CellRunning || slices.Index(types, "comb_behind") < 0 || slices.Index(types, "comb_behind") > slices.Index(types, "dispatched") {
		t.Fatalf("cell %s events %v", cell.Status, types)
	}
	var msg string
	for _, e := range evs {
		if e.Type == "comb_behind" {
			msg = e.Msg
		}
	}
	for _, want := range []string{"alpha: comb 2 commits behind main", "sync blocked", "1 commit not on main", "--require-fresh"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("comb_behind %q lacks %q", msg, want)
		}
	}
	if gitOut(t, alpha, "rev-parse", "HEAD") != before || behindNotices() != 1 {
		t.Fatalf("moved a blocked repo, or notices=%d", behindNotices())
	}

	// The cell ends with no change to the comb; the next cell sees the same state.
	cell.Status = CellDone
	queueNext(st, 3, false)
	if evs := Tick(f, cfg, st, t0.Add(3*time.Hour)); slices.Contains(evTypes(evs), "comb_behind") || behindNotices() != 1 {
		t.Fatalf("same state told again: %v, notices=%d", evTypes(evs), behindNotices())
	}

	// A new blocker is a new state.
	st.Cells[len(st.Cells)-1].Status = CellDone
	mustWriteFile(t, filepath.Join(alpha, "app.txt"), []byte("dirty\n"), 0o644)
	queueNext(st, 4, false)
	if Tick(f, cfg, st, t0.Add(4*time.Hour)); behindNotices() != 2 {
		t.Fatalf("new state not told, notices=%d", behindNotices())
	}
}

// Issue #53: --require-fresh blocks a cell whose comb cannot sync, and
// says why and how to go on.
func TestRequireFreshBlocksStaleComb(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"unmerged", "1 commit not on main"},
		{"dirty", "uncommitted changes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, cfg, f, st, w := cherryPickedWorkspace(t)
			alpha := w.SubDir("alpha")
			if c.name == "unmerged" {
				commitFile(t, alpha, "extra.txt", "x\n")
				recordBeeIdleHEAD(f, w)
			} else {
				mustWriteFile(t, filepath.Join(alpha, "a.txt"), []byte("dirty\n"), 0o644)
			}
			cell := queueNext(st, 2, true)
			Tick(f, cfg, st, t0.Add(time.Hour))
			if cell.Status != CellBlocked {
				t.Fatalf("cell %s, want blocked", cell.Status)
			}
			for _, want := range []string{"--require-fresh", "alpha: comb 2 commits behind main", c.want, "hive comb sync dev", "hive cell resume 2"} {
				if !strings.Contains(cell.Note, want) {
					t.Fatalf("note %q lacks %q", cell.Note, want)
				}
			}
			if p := f.promptsTo("p-dev"); len(p) > 0 && strings.Contains(p[len(p)-1], "next") {
				t.Fatalf("bee got the blocked cell: %v", p)
			}
		})
	}
}

// --require-fresh on a comb that can sync starts the cell on main.
func TestRequireFreshSyncsAndStarts(t *testing.T) {
	root, cfg, f, st, _ := cherryPickedWorkspace(t)
	cell := queueNext(st, 2, true)
	Tick(f, cfg, st, t0.Add(time.Hour))
	if cell.Status != CellRunning || cell.SubBases["alpha"] != gitOut(t, filepath.Join(root, "alpha"), "rev-parse", "main") {
		t.Fatalf("cell %s base %v note %q", cell.Status, cell.SubBases, cell.Note)
	}
}

func TestCombSyncMovesCherryPickedCombOntoMain(t *testing.T) {
	root, _, f, st, w := cherryPickedWorkspace(t)
	alpha := w.SubDir("alpha")
	var out strings.Builder
	if err := combSync(f, st, "dev", &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if gitOut(t, alpha, "rev-parse", "HEAD") != gitOut(t, filepath.Join(root, "alpha"), "rev-parse", "main") {
		t.Fatalf("alpha not on main:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "alpha: hive/dev-") || !strings.Contains(out.String(), "(main)") {
		t.Fatalf("output %q", out.String())
	}
	if w.IdleSubHEADs["alpha"] != gitOut(t, alpha, "rev-parse", "HEAD") {
		t.Fatalf("idle HEAD not refreshed: %v", w.IdleSubHEADs)
	}
	if bs := combBehind(f, w); len(bs) != 0 {
		t.Fatalf("still behind: %v", bs)
	}
}

func TestCombSyncBlocksAndMovesNothing(t *testing.T) {
	cases := []struct {
		name, want string
		setup      func(t *testing.T, root string, st *State, w *Bee)
	}{
		{"unmerged commit", "1 commit not on main", func(t *testing.T, root string, st *State, w *Bee) {
			commitFile(t, w.SubDir("alpha"), "new.txt", "n\n")
		}},
		{"dirty tree", "uncommitted changes", func(t *testing.T, root string, st *State, w *Bee) {
			mustWriteFile(t, filepath.Join(w.SubDir("alpha"), "a.txt"), []byte("dirty\n"), 0o644)
		}},
		{"running cell", "cell #2 of bee dev is running", func(t *testing.T, root string, st *State, w *Bee) {
			st.Cells = append(st.Cells, &Cell{ID: 2, Bee: "dev", Status: CellRunning})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, _, f, st, w := cherryPickedWorkspace(t)
			c.setup(t, root, st, w)
			alpha := w.SubDir("alpha")
			before := gitOut(t, alpha, "rev-parse", "HEAD")
			var out strings.Builder
			err := combSync(f, st, "dev", &out)
			if err == nil || !strings.Contains(err.Error()+out.String(), c.want) {
				t.Fatalf("err %v output %q, want %q", err, out.String(), c.want)
			}
			if gitOut(t, alpha, "rev-parse", "HEAD") != before {
				t.Fatal("sync moved a blocked comb")
			}
		})
	}
}

// Issue #49: a comb repo on a detached HEAD whose commits are all on main
// (an older main commit, or a commit cherry-picked to main) is moved to
// main's tip and stays detached; no branch is made.
func TestCombSyncMovesDetachedHEAD(t *testing.T) {
	for _, c := range []struct{ name, at string }{
		{"ancestor of main", "HEAD~1"},
		{"cherry-picked commit", "HEAD"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _, f, st, w := cherryPickedWorkspace(t)
			alpha := w.SubDir("alpha")
			gitIn(t, alpha, "checkout", "-q", "--detach", c.at)
			branches := gitOut(t, alpha, "branch", "--list")
			var out strings.Builder
			if err := combSync(f, st, "dev", &out); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			if gitOut(t, alpha, "rev-parse", "HEAD") != gitOut(t, filepath.Join(root, "alpha"), "rev-parse", "main") {
				t.Fatalf("alpha not on main:\n%s", out.String())
			}
			if _, err := (realHost{}).Git(alpha, "symbolic-ref", "-q", "HEAD"); err == nil {
				t.Fatal("HEAD is on a branch, want detached")
			}
			if got := gitOut(t, alpha, "branch", "--list"); strings.Count(got, "\n") != strings.Count(branches, "\n") {
				t.Fatalf("branches changed:\n%s\nwas:\n%s", got, branches)
			}
			if !strings.Contains(out.String(), "alpha: detached HEAD moved from") {
				t.Fatalf("output %q", out.String())
			}
		})
	}
}

// Issue #49: a detached HEAD with a commit main lacks blocks and names the
// commit at risk and the commands that keep or drop it.
func TestCombSyncDetachedHEADWithUnmergedCommit(t *testing.T) {
	_, _, f, st, w := cherryPickedWorkspace(t)
	alpha := w.SubDir("alpha")
	gitIn(t, alpha, "checkout", "-q", "--detach")
	commitFile(t, alpha, "audit.txt", "a\n")
	before := gitOut(t, alpha, "rev-parse", "HEAD")
	var out strings.Builder
	err := combSync(f, st, "dev", &out)
	if err == nil || !strings.Contains(err.Error(), "nothing was moved") {
		t.Fatalf("err %v", err)
	}
	for _, want := range []string{"blocked alpha: detached HEAD", "1 commit not on main", "feat: change audit.txt", "switch -c hive/dev-keep", "checkout --detach main", "hive comb sync dev"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output %q lacks %q", out.String(), want)
		}
	}
	if gitOut(t, alpha, "rev-parse", "HEAD") != before {
		t.Fatal("sync moved a blocked repo")
	}
}

// Issue #49: a blocked repo does not stop the other repos of the comb; the
// output names each and the error says the sync was partial.
func TestCombSyncReportsPerRepo(t *testing.T) {
	root, _, f, st, w := cherryPickedWorkspace(t)
	mustWriteFile(t, filepath.Join(w.CWD, "scratch.txt"), []byte("x\n"), 0o644)
	var out strings.Builder
	err := combSync(f, st, "dev", &out)
	if err == nil || !strings.Contains(err.Error(), "synced in part: 1 repo moved, 1 repo blocked") {
		t.Fatalf("err %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "blocked .: the working tree has uncommitted changes") || !strings.Contains(out.String(), "alpha: hive/dev-") {
		t.Fatalf("output %q", out.String())
	}
	if gitOut(t, w.SubDir("alpha"), "rev-parse", "HEAD") != gitOut(t, filepath.Join(root, "alpha"), "rev-parse", "main") {
		t.Fatal("alpha not moved")
	}
}
