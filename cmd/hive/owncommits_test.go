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

// ownWorld is a bee without a comb, spawned in the checkout the queen works
// in too. The bee's git runs with the environment hive gave its tab, the
// queen's with none of it.
type ownWorld struct {
	t      *testing.T
	f      *fakeHost
	cfg    *Config
	st     *State
	repo   string
	beeEnv []string
	now    time.Time
}

// newOwnWorld starts the bee and dispatches one cell to it; setup runs in the
// repo before the dispatch.
func newOwnWorld(t *testing.T, repo string, setup func()) *ownWorld {
	t.Helper()
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	cfg := &Config{Version: 1, Project: "p", Repo: repo, Workspace: "w1", Bees: map[string]BeeSpec{"dev": {Harness: "omp"}}}
	cfg.applyDefaults()
	w := &ownWorld{t: t, f: realGitFake(), cfg: cfg, st: newState("p"), repo: repo, now: time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)}
	w.st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: repo}
	if _, _, err := Spawn(w.f, cfg, w.st, "dev"); err != nil {
		t.Fatal(err)
	}
	w.beeEnv = w.f.tabEnv
	if setup != nil {
		setup()
	}
	w.f.status["p-queen"], w.f.status["p-dev"] = "idle", "idle"
	w.st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
	w.tick()
	if w.cell().Status != CellRunning {
		t.Fatalf("cell not dispatched: %s %q", w.cell().Status, w.cell().Note)
	}
	return w
}

func (w *ownWorld) cell() *Cell { return w.st.Cells[0] }

func (w *ownWorld) tick() []Event {
	w.now = w.now.Add(time.Minute)
	return Tick(w.f, w.cfg, w.st, w.now)
}

// beeGit runs git as the bee does in its tab.
func (w *ownWorld) beeGit(dir string, args ...string) {
	w.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), w.beeEnv...)
	if out, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("bee git %v: %v: %s", args, err, out)
	}
}

func (w *ownWorld) beeCommit(file string) string {
	w.t.Helper()
	mustWriteFile(w.t, filepath.Join(w.repo, file), []byte(file+"\n"), 0o644)
	w.beeGit(w.repo, "add", file)
	w.beeGit(w.repo, "commit", "-q", "-m", "feat: add "+file)
	return gitOut(w.t, w.repo, "rev-parse", "--short", "HEAD")
}

// finish lets the bee report done and runs one tick.
func (w *ownWorld) finish() []Event {
	w.cell().SawWorking = true
	w.f.status["p-dev"] = "idle"
	return w.tick()
}

func (w *ownWorld) nudge() string {
	w.t.Helper()
	got := w.f.promptsTo("p-dev")
	if w.cell().Status != CellRunning || w.cell().Nudges != 1 || len(got) < 2 {
		w.t.Fatalf("expected one nudge: status=%s nudges=%d note=%q", w.cell().Status, w.cell().Nudges, w.cell().Note)
	}
	return got[len(got)-1]
}

func (w *ownWorld) wantDone(commit string) {
	w.t.Helper()
	if w.cell().Status != CellDone || w.cell().Commit != commit || w.cell().Nudges != 0 {
		w.t.Fatalf("want done with %q, got status=%s commit=%q nudges=%d note=%q", commit, w.cell().Status, w.cell().Commit, w.cell().Nudges, w.cell().Note)
	}
}

func ownRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := filepath.Join(t.TempDir(), "repo")
	initCommitted(t, repo, map[string]string{"README.md": "seed\n", "hive.yaml": "version: 1\n"})
	return repo
}

// Issue #81: the queen commits a file the bee may not, before and after the
// bee's own commit, and leaves hive.yaml changed. None of it is the bee's.
func TestSharedCheckoutQueenCommitsAndFilesAreNotTheBees(t *testing.T) {
	for _, order := range []string{"queen_first", "queen_on_top"} {
		t.Run(order, func(t *testing.T) {
			w := newOwnWorld(t, ownRepo(t), nil)
			queen := func() {
				commitFile(t, w.repo, ".husky/pre-commit", "true\n")
				commitFile(t, w.repo, "notes.txt", "queen\n")
			}
			var own string
			if order == "queen_first" {
				queen()
				own = w.beeCommit("a.txt")
			} else {
				own = w.beeCommit("a.txt")
				queen()
			}
			mustWriteFile(t, filepath.Join(w.repo, "hive.yaml"), []byte("version: 1\nbees: {}\n"), 0o644)
			evs := w.finish()
			w.wantDone(own)
			if hasEvent(evs, "guard_warning") {
				t.Fatalf("the queen's files were charged to the cell: %v", evs)
			}
		})
	}
}

// Changes that were in the checkout before the cell started are not its.
func TestSharedCheckoutEarlierChangesAreNotTheBees(t *testing.T) {
	repo := ownRepo(t)
	w := newOwnWorld(t, repo, func() {
		mustWriteFile(t, filepath.Join(repo, "README.md"), []byte("queen draft\n"), 0o644)
		mustWriteFile(t, filepath.Join(repo, "draft.md"), []byte("queen draft\n"), 0o644)
	})
	own := w.beeCommit("a.txt")
	w.finish()
	w.wantDone(own)
}

func TestSharedCheckoutNudges(t *testing.T) {
	t.Run("no own commit", func(t *testing.T) {
		w := newOwnWorld(t, ownRepo(t), nil)
		commitFile(t, w.repo, "notes.txt", "queen\n")
		w.finish()
		if n := w.nudge(); !strings.Contains(n, "No commit of yours") || strings.Contains(n, "reset --soft") {
			t.Fatalf("nudge %q", n)
		}
	})
	t.Run("two own commits on the queen's", func(t *testing.T) {
		w := newOwnWorld(t, ownRepo(t), nil)
		queen := commitFile(t, w.repo, "notes.txt", "queen\n")
		w.beeCommit("a.txt")
		w.beeCommit("b.txt")
		w.finish()
		if n := w.nudge(); !strings.Contains(n, "git reset --soft "+queen+" ") {
			t.Fatalf("the squash must stop at the queen's commit %s: %q", queen, n)
		}
		w.beeGit(w.repo, "reset", "-q", "--soft", queen)
		w.beeGit(w.repo, "commit", "-q", "-m", "feat: add a and b")
		own := gitOut(t, w.repo, "rev-parse", "--short", "HEAD")
		w.f.status["p-dev"] = "idle"
		w.cell().SawWorking = true
		w.tick()
		if w.cell().Status != CellDone || w.cell().Commit != own {
			t.Fatalf("after the squash: status=%s commit=%q note=%q", w.cell().Status, w.cell().Commit, w.cell().Note)
		}
	})
	t.Run("queen commit between own commits", func(t *testing.T) {
		w := newOwnWorld(t, ownRepo(t), nil)
		a := w.beeCommit("a.txt")
		commitFile(t, w.repo, "notes.txt", "queen\n")
		b := w.beeCommit("b.txt")
		evs := w.finish()
		w.wantDone(a + " " + b)
		if !hasEvent(evs, "guard_warning") {
			t.Fatalf("the queen must hear of the unsquashed commits: %v", eventTypes(evs))
		}
	})
	t.Run("own denied file", func(t *testing.T) {
		w := newOwnWorld(t, ownRepo(t), nil)
		mustWriteFile(t, filepath.Join(w.repo, "hive.yaml"), []byte("version: 1\nbees: {}\n"), 0o644)
		w.beeGit(w.repo, "commit", "-q", "-m", "feat: config", "hive.yaml")
		w.finish()
		n := w.nudge()
		if !strings.Contains(n, `"hive.yaml" matches deny pattern`) || !strings.Contains(n, "leave their content in the working tree") || strings.Contains(n, "Revert or remove") {
			t.Fatalf("nudge %q", n)
		}
	})
	t.Run("own denied file under a queen commit", func(t *testing.T) {
		w := newOwnWorld(t, ownRepo(t), nil)
		mustWriteFile(t, filepath.Join(w.repo, "hive.yaml"), []byte("version: 1\nbees: {}\n"), 0o644)
		w.beeGit(w.repo, "commit", "-q", "-m", "feat: config", "hive.yaml")
		own := gitOut(t, w.repo, "rev-parse", "--short", "HEAD")
		commitFile(t, w.repo, "notes.txt", "queen\n")
		evs := w.finish()
		w.wantDone(own)
		if !hasEvent(evs, "guard_warning") {
			t.Fatalf("the queen must hear of the denied file: %v", eventTypes(evs))
		}
	})
}

// git writes the bee's commits through other commands than commit too.
func TestSharedCheckoutRecordsRewrittenBeeCommits(t *testing.T) {
	w := newOwnWorld(t, ownRepo(t), nil)
	gitIn(t, w.repo, "checkout", "-q", "-b", "side")
	side := commitFile(t, w.repo, "side.txt", "side\n")
	gitIn(t, w.repo, "checkout", "-q", "main")
	w.beeCommit("a.txt")
	w.beeGit(w.repo, "commit", "-q", "--amend", "-m", "feat: amended")
	w.beeGit(w.repo, "cherry-pick", side)
	w.beeGit(w.repo, "rebase", "-q", "--force-rebase", "HEAD~2")
	mine := beeCommits(w.st.Bees["dev"])
	for _, ref := range []string{"HEAD", "HEAD~1"} {
		if sha := gitOut(t, w.repo, "rev-parse", ref); !mine[sha] {
			t.Errorf("%s (%s) is not recorded as the bee's", ref, sha)
		}
	}
}

// git am and a merge run no post-commit hook; a fast-forward or a squash
// merge makes no commit, even onto a merge commit of the queen.
func TestSharedCheckoutRecordsAmAndMergeCommits(t *testing.T) {
	w := newOwnWorld(t, ownRepo(t), nil)
	// branch makes a commit on a new branch off HEAD and goes back.
	branch := func(name string) {
		gitIn(t, w.repo, "checkout", "-q", "-b", name)
		commitFile(t, w.repo, name+".txt", name+"\n")
		gitIn(t, w.repo, "checkout", "-q", "main")
	}
	head := func() string { return gitOut(t, w.repo, "rev-parse", "HEAD") }
	recorded := func() bool { return beeCommits(w.st.Bees["dev"])[head()] }

	branch("patched")
	patch := gitOut(t, w.repo, "format-patch", "-1", "-o", t.TempDir(), "patched")
	w.beeGit(w.repo, "am", "-q", patch)
	if !recorded() {
		t.Error("git am commit not recorded")
	}
	branch("merged")
	w.beeGit(w.repo, "merge", "-q", "--no-ff", "merged")
	if !recorded() {
		t.Error("merge commit not recorded")
	}

	branch("feature")
	gitIn(t, w.repo, "checkout", "-q", "-b", "queenmerge")
	gitIn(t, w.repo, "merge", "-q", "--no-ff", "feature")
	gitIn(t, w.repo, "checkout", "-q", "main")
	w.beeGit(w.repo, "merge", "-q", "--ff-only", "queenmerge")
	if recorded() {
		t.Error("a fast-forward onto the queen's merge commit was recorded")
	}
	branch("squashed")
	gitIn(t, w.repo, "checkout", "-q", "--detach")
	gitIn(t, w.repo, "checkout", "-q", "main")
	w.beeGit(w.repo, "merge", "-q", "--squash", "squashed")
	if recorded() {
		t.Error("a squash merge recorded the HEAD it started on")
	}
}

// A restarted bee gets a new tab, which records into the log hive reads.
func TestRestartedBeeKeepsRecordingCommits(t *testing.T) {
	w := newOwnWorld(t, ownRepo(t), nil)
	bee := w.st.Bees["dev"]
	bee.CommitLog = filepath.Join(w.repo, "gone")
	w.f.tabEnv = nil
	if err := restartBee(w.f, w.cfg, w.st, bee); err != nil {
		t.Fatal(err)
	}
	if want := commitLogPath(w.repo, "dev"); bee.CommitLog != want || !slices.Contains(w.f.tabEnv, commitLogEnv+"="+want) {
		t.Fatalf("log %q, tab env %v; want %q", bee.CommitLog, w.f.tabEnv, want)
	}
}

// Only a bee in the shared checkout records its commits.
func TestCommitLogOnlyWithoutComb(t *testing.T) {
	repo := ownRepo(t)
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	cfg := &Config{Version: 1, Project: "p", Repo: repo, Workspace: "w1", Bees: map[string]BeeSpec{"dev": {Harness: "omp", Comb: true}}}
	cfg.Combs.Root = filepath.Join(t.TempDir(), "combs")
	cfg.applyDefaults()
	f, st := realGitFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if w.CommitLog != "" || slices.ContainsFunc(f.tabEnv, func(e string) bool { return strings.HasPrefix(e, commitLogEnv+"=") }) {
		t.Fatalf("comb bee records commits: %q %v", w.CommitLog, f.tabEnv)
	}
}

// The queen's push of commits the bee did not make, here of a child repo, is
// not a warning; a push that holds a bee commit is.
func TestSharedCheckoutPushWithoutBeeCommitsIsQuiet(t *testing.T) {
	pw := newPushWorld(t)
	kid := filepath.Join(pw.repo, "kid")
	gitIn(t, pw.repo, "clone", "-q", pw.origin, "kid")
	mustWriteFile(t, filepath.Join(pw.repo, ".git", "info", "exclude"), []byte("kid/\n.hive/\n"), 0o644)
	w := newOwnWorld(t, pw.repo, nil)
	w.cfg.Repos = []string{"kid"}
	w.st.Bees["dev"].Subs = []string{"kid"}
	w.cell().SubBases = map[string]string{"kid": gitOut(t, kid, "rev-parse", "HEAD")}
	refs, err := snapshotRemoteRefs(w.f, kid)
	if err != nil {
		t.Fatal(err)
	}
	w.cell().SubRemoteRefs = map[string]map[string]string{"kid": refs}
	w.f.status["p-dev"] = "working"

	commitFile(t, kid, "queen.txt", "queen\n")
	gitPush(t, kid, "origin", "main")
	if evs := w.tick(); hasEvent(evs, "push_unclear") || hasEvent(evs, "push_detected") {
		t.Fatalf("the queen's push warned: %v", eventTypes(evs))
	}

	w.beeCommit("a.txt")
	gitIn(t, w.repo, "pull", "-q", "--rebase=false", "--ff", "origin", "main")
	gitPush(t, w.repo, "origin", "main")
	if evs := w.tick(); !hasEvent(evs, "push_unclear") {
		t.Fatalf("a push of a bee commit must warn: %v", eventTypes(evs))
	}
}

// A commit of the queen while verify runs does not move the bee's work.
func TestSharedCheckoutQueenCommitDuringVerify(t *testing.T) {
	w := newOwnWorld(t, ownRepo(t), nil)
	w.cfg.Guards.Verify = "check"
	w.f.verifyRes = map[string]fakeVerifyResult{"check": {}}
	own := w.beeCommit("a.txt")
	w.finish()
	if w.cell().VerifyStatus != "running" {
		t.Fatalf("verify did not start: %+v", w.cell())
	}
	commitFile(t, w.repo, "notes.txt", "queen\n")
	for range 2 {
		if w.cell().Status == CellRunning {
			w.tick()
		}
	}
	w.wantDone(own)
}
