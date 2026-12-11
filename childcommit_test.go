package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realGitFake is a fake herdr host whose git calls run real git.
func realGitFake() *fakeHost {
	f := newFake()
	f.gitFn = realHost{}.Git
	return f
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := realHost{}.Git(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func initCommitted(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-q", "-m", "chore: initial")
}

// childWorkspace builds a meta repo that ignores three child repos, each made
// another way: "alpha" is a clone, "beta" is a worktree of a repo elsewhere
// (with a stale, prunable worktree of an old comb), "gamma" is a plain repo on
// another branch name. It returns the meta root.
func childWorkspace(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	base := t.TempDir()
	root := filepath.Join(base, "meta")
	initCommitted(t, root, map[string]string{".gitignore": "/alpha/\n/beta/\n/gamma/\n", "README.md": "meta"})

	upstream := filepath.Join(base, "alpha-upstream")
	initCommitted(t, upstream, map[string]string{"app.txt": "alpha"})
	gitIn(t, base, "clone", "-q", upstream, filepath.Join(root, "alpha"))

	betaMain := filepath.Join(base, "beta-main")
	initCommitted(t, betaMain, map[string]string{"scripts/x.mjs": "export {}\n"})
	gitIn(t, betaMain, "worktree", "add", "-q", "-b", "work", filepath.Join(root, "beta"))
	stale := filepath.Join(base, "old-comb", "beta")
	gitIn(t, betaMain, "worktree", "add", "-q", "-b", "hive/old-20200101-000000", stale)
	if err := os.RemoveAll(filepath.Join(base, "old-comb")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gitOut(t, betaMain, "worktree", "list", "--porcelain"), "prunable") {
		t.Fatal("setup: expected a prunable worktree")
	}

	initCommitted(t, filepath.Join(root, "gamma"), map[string]string{"lib.txt": "gamma"})
	gitIn(t, filepath.Join(root, "gamma"), "branch", "-q", "-m", "trunk")
	return root
}

func childCfg(t *testing.T, root string) *Config {
	t.Helper()
	cfg := &Config{
		Version: 1, Project: "p", Repo: root, Workspace: "w1",
		Repos: []string{"alpha", "beta", "gamma"},
		Combs: Combs{Root: filepath.Join(filepath.Dir(root), "combs"), Base: "HEAD"},
		Queen: BeeSpec{Harness: "omp"},
		Bees:  map[string]BeeSpec{"dev": {Harness: "omp", Comb: true}},
	}
	cfg.applyDefaults()
	return cfg
}

// commitIn writes file and makes one commit in dir.
func commitFile(t *testing.T, dir, file, body string) string {
	t.Helper()
	p := filepath.Join(dir, file)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", file)
	gitIn(t, dir, "commit", "-q", "-m", "feat: change "+file)
	return gitOut(t, dir, "rev-parse", "--short", "HEAD")
}

// finish lets a dispatched cell run and come back idle.
func finish(f *fakeHost, cfg *Config, st *State, at time.Time) {
	f.status["p-dev"] = "working"
	Tick(f, cfg, st, at)
	f.status["p-dev"] = "idle"
	Tick(f, cfg, st, at.Add(time.Second))
}

func TestChildRepoCommitIsSeenHoweverTheChildWasMade(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	cases := []struct {
		repo, file string
		allow      []string
	}{
		{"alpha", "app.txt", nil},
		{"beta", "scripts/x.mjs", []string{"beta/scripts/x.mjs"}},
		{"beta", "scripts/y.mjs", []string{"beta/scripts/**"}},
		{"gamma", "lib.txt", nil},
	}
	for _, c := range cases {
		t.Run(c.repo+"/"+c.file, func(t *testing.T) {
			root := childWorkspace(t)
			cfg := childCfg(t, root)
			f := realGitFake()
			f.status["p-queen"] = "idle"
			st := newState("p")
			st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: root}
			w, _, err := Spawn(f, cfg, st, "dev")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(w.Subs, ",") != "alpha,beta,gamma" {
				t.Fatalf("subs %v", w.Subs)
			}
			cell := &Cell{ID: 1, Title: "edit", Bee: "dev", Status: CellTodo, Allow: c.allow}
			st.Cells = []*Cell{cell}
			Tick(f, cfg, st, t0)
			if cell.Status != CellRunning {
				t.Fatalf("not dispatched: %+v", cell)
			}
			sha := commitFile(t, w.SubDir(c.repo), c.file, "changed\n")
			finish(f, cfg, st, t0.Add(time.Minute))
			if cell.Status != CellDone || cell.Commit != c.repo+":"+sha {
				t.Fatalf("cell %s commit %q note %q, want done %s:%s", cell.Status, cell.Commit, cell.Note, c.repo, sha)
			}
		})
	}
}

// A child repo the comb was made without (repos: grew after spawn, or the
// child was put in the comb by hand as a clone or a worktree) still counts:
// before, the keeper only checked the children recorded at spawn and said
// "No commit was made." for a real commit in such a child.
func TestChildRepoAddedToCombLaterIsChecked(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	for _, how := range []string{"clone", "worktree"} {
		t.Run(how, func(t *testing.T) {
			root := childWorkspace(t)
			cfg := childCfg(t, root)
			cfg.Repos = []string{"alpha"}
			f := realGitFake()
			f.status["p-queen"] = "idle"
			st := newState("p")
			st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: root}
			w, _, err := Spawn(f, cfg, st, "dev")
			if err != nil {
				t.Fatal(err)
			}
			cfg.Repos = []string{"alpha", "beta"}
			dst := filepath.Join(w.CWD, "beta")
			if how == "clone" {
				gitIn(t, w.CWD, "clone", "-q", filepath.Join(root, "beta"), dst)
			} else {
				gitIn(t, filepath.Join(root, "beta"), "worktree", "add", "-q", "-b", "by-hand", dst)
			}
			cell := &Cell{ID: 1, Title: "edit", Bee: "dev", Status: CellTodo, Allow: []string{"beta/scripts/x.mjs"}}
			st.Cells = []*Cell{cell}
			Tick(f, cfg, st, t0)
			if cell.SubBases["beta"] == "" {
				t.Fatalf("no HEAD recorded at dispatch for beta: %v", cell.SubBases)
			}
			sha := commitFile(t, dst, "scripts/x.mjs", "changed\n")
			finish(f, cfg, st, t0.Add(time.Minute))
			if cell.Status != CellDone || cell.Commit != "beta:"+sha {
				t.Fatalf("cell %s commit %q note %q, want done beta:%s", cell.Status, cell.Commit, cell.Note, sha)
			}
		})
	}
}

func TestCellDoneByHandChecksStatusAndCommit(t *testing.T) {
	f, st, cell := fixture()
	if _, err := doneCell(f, st, 1, "", t0); err == nil {
		t.Fatal("a todo cell must not be marked done by hand")
	}
	cell.Status = CellBlocked
	for _, bad := range []string{"xyz", "web:", "abc", "a b:c0ffee1"} {
		if _, err := doneCell(f, st, 1, bad, t0); err == nil || cell.Status != CellBlocked {
			t.Fatalf("--commit %q accepted (status %s)", bad, cell.Status)
		}
	}
	ev, err := doneCell(f, st, 1, "c0ffee1 web:abc1234", t0)
	if err != nil || cell.Status != CellDone || cell.Commit != "c0ffee1 web:abc1234" || ev.Type != "done" {
		t.Fatalf("err %v cell %+v ev %+v", err, cell, ev)
	}
	if _, err := doneCell(f, st, 1, "", t0); err == nil {
		t.Fatal("a done cell must not be marked done again")
	}
}
