package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// metaRepo makes a workspace dir with child repos (each has a .git) and a plain dir.
func metaRepo(t *testing.T, kids ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, k := range kids {
		if err := os.MkdirAll(filepath.Join(root, k, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.MkdirAll(filepath.Join(root, ".hidden", ".git"), 0o755)
	return root
}

func TestSubReposAutoFindsChildGitReposOnly(t *testing.T) {
	root := metaRepo(t, "web", "api")
	c := &Config{Repo: root, Repos: []string{"auto"}}
	got, err := c.SubRepos()
	if err != nil || strings.Join(got, ",") != "api,web" {
		t.Fatalf("got %v err %v", got, err)
	}
	c.Repos = []string{"docs"}
	if _, err := c.SubRepos(); err == nil {
		t.Fatal("a directory without .git must be rejected")
	}
}

func TestReposRejectsPathsOutsideRepo(t *testing.T) {
	for _, bad := range []string{"/abs", "../up", ""} {
		c := &Config{Version: 1, Project: "p", Repo: "/r", Repos: []string{bad}, Queen: BeeSpec{Harness: "omp", Permissions: "yolo"}, Combs: Combs{Root: "/c"}}
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "repos") {
			t.Fatalf("%q: err %v", bad, err)
		}
	}
}

func TestCombGetsAWorktreePerChildRepoAndRemovesThemFirst(t *testing.T) {
	root := metaRepo(t, "web", "api")
	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD"}}
	f := newFake()
	f.dirOut[filepath.Join(root, "api")+"|rev-parse --verify HEAD"] = "x"
	f.gitOut["rev-parse --verify HEAD"] = "x"
	path, branch, subs, err := createComb(f, cfg, "dev", "")
	if err != nil || strings.Join(subs, ",") != "api,web" {
		t.Fatalf("subs %v err %v", subs, err)
	}
	for _, r := range subs {
		want := filepath.Join(root, r) + ": coworktree add -b " + branch + " " + filepath.Join(path, r) + " HEAD"
		if !contains(f.dirCalls, want) {
			t.Fatalf("missing %q in %q", want, f.dirCalls)
		}
	}
	f.dirCalls = nil
	if err := removeComb(f, root, path, subs, true, branch); err != nil {
		t.Fatal(err)
	}
	lastRemove := ""
	removes := 0
	for _, call := range f.dirCalls {
		if strings.Contains(call, ": worktree remove") {
			removes++
			lastRemove = call
		}
	}
	if removes != 3 || !strings.HasPrefix(lastRemove, root+": worktree remove") {
		t.Fatalf("remove order: %q", f.dirCalls)
	}
}

func TestChildWithoutCommitIsLeftOutOfTheComb(t *testing.T) {
	root := metaRepo(t, "new")
	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD"}}
	f := newFake()
	f.gitOut["rev-parse --verify HEAD"] = "x"
	f2 := &failHeadFake{fakeHost: f, dir: filepath.Join(root, "new")}
	_, _, subs, err := createComb(f2, cfg, "dev", "")
	if err != nil || len(subs) != 0 {
		t.Fatalf("subs %v err %v", subs, err)
	}
}

type failHeadFake struct {
	*fakeHost
	dir string
}

func (f *failHeadFake) Git(dir string, args ...string) (string, error) {
	if dir == f.dir && strings.Join(args, " ") == "rev-parse --verify HEAD" {
		return "", os.ErrNotExist
	}
	return f.fakeHost.Git(dir, args...)
}

// subFixture: implementer works in /wt and also in the child repo /wt/cms.
func subFixture() (*fakeHost, *State, *Cell) {
	f, st, cell := fixture()
	f.dirOut = map[string]string{"/wt/cms|rev-parse HEAD": "cmsbase"}
	st.Bees["implementer"].Subs = []string{"cms"}
	return f, st, cell
}

func TestCellDoneWhenOnlyAChildRepoHasTheCommit(t *testing.T) {
	f, st, cell := subFixture()
	running(t, f, st, cell)
	if cell.SubBases["cms"] != "cmsbase" {
		t.Fatalf("sub bases %v", cell.SubBases)
	}
	f.status["p-implementer"] = "working"
	Tick(f, nil, st, t0.Add(time.Second))
	f.status["p-implementer"] = "idle"
	gitState(f, "0", "main000", "")
	f.dirOut["/wt/cms|rev-list --count cmsbase..HEAD"] = "1"
	f.dirOut["/wt/cms|rev-parse --short HEAD"] = "c0ffee1"
	f.dirOut["/wt/cms|status --porcelain"] = ""
	Tick(f, nil, st, t0.Add(2*time.Second))
	if cell.Status != CellDone || cell.Commit != "cms:c0ffee1" {
		t.Fatalf("cell %+v", cell)
	}
}

func TestChildRepoWithTwoCommitsIsNudgedByName(t *testing.T) {
	f, st, cell := subFixture()
	running(t, f, st, cell)
	f.status["p-implementer"] = "working"
	Tick(f, nil, st, t0.Add(time.Second))
	f.status["p-implementer"] = "idle"
	gitState(f, "1", "main111", "")
	f.dirOut["/wt/cms|rev-list --count cmsbase..HEAD"] = "2"
	f.dirOut["/wt/cms|rev-parse --short HEAD"] = "c0ffee1"
	f.dirOut["/wt/cms|status --porcelain"] = ""
	Tick(f, nil, st, t0.Add(2*time.Second))
	got := f.promptsTo("p-implementer")
	last := got[len(got)-1]
	if cell.Status != CellRunning || !strings.Contains(last, "In `cms`: There are 2 commits") || strings.Contains(last, "In ``") {
		t.Fatalf("status %s prompt %q", cell.Status, last)
	}
}

func TestNothingTouchedAnywhereIsNoCommit(t *testing.T) {
	f, st, cell := subFixture()
	running(t, f, st, cell)
	f.status["p-implementer"] = "working"
	Tick(f, nil, st, t0.Add(time.Second))
	f.status["p-implementer"] = "idle"
	gitState(f, "0", "main111", "")
	f.dirOut["/wt/cms|rev-list --count cmsbase..HEAD"] = "0"
	f.dirOut["/wt/cms|rev-parse --short HEAD"] = "cmsbase"
	f.dirOut["/wt/cms|status --porcelain"] = ""
	Tick(f, nil, st, t0.Add(2*time.Second))
	got := f.promptsTo("p-implementer")
	if cell.Status != CellRunning || !strings.Contains(got[len(got)-1], "No commit was made.") {
		t.Fatalf("status %s prompts %q", cell.Status, got)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// With real git: the parent ignores the child, yet the comb contains it.
func TestRealCombIncludesGitignoredChildRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/cms/\n"), 0o644)
	os.WriteFile(filepath.Join(root, "README.md"), []byte("ws"), 0o644)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "init")
	child := filepath.Join(root, "cms")
	os.MkdirAll(child, 0o755)
	gitIn(t, child, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(child, "app.txt"), []byte("child"), 0o644)
	gitIn(t, child, "add", ".")
	gitIn(t, child, "commit", "-q", "-m", "init")

	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD"}}
	h := realHost{}
	path, branch, subs, err := createComb(h, cfg, "dev", "")
	if err != nil || len(subs) != 1 || subs[0] != "cms" {
		t.Fatalf("subs %v err %v", subs, err)
	}
	if b, err := os.ReadFile(filepath.Join(path, "cms", "app.txt")); err != nil || string(b) != "child" {
		t.Fatalf("child file missing in comb: %v", err)
	}
	if got, _ := h.Git(filepath.Join(path, "cms"), "rev-parse", "--abbrev-ref", "HEAD"); got != branch {
		t.Fatalf("child branch %q, want %q", got, branch)
	}
	if st, _ := h.Git(path, "status", "--porcelain"); st != "" {
		t.Fatalf("comb should look clean to the parent repo, got %q", st)
	}
	if err := removeComb(h, root, path, subs, false, branch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("comb still there: %v", err)
	}
}

type recordingGitHost struct {
	Host
	calls []string
}

func (h *recordingGitHost) Git(dir string, args ...string) (string, error) {
	h.calls = append(h.calls, dir+": "+strings.Join(args, " "))
	return h.Host.Git(dir, args...)
}

func TestRealCombRemovalRemovesEveryOwnedWorktreeAndBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	initRepo := func(dir, name string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "init", "-q", "-b", "main")
		if dir == root {
			if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("/api/\n/web/\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "README"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", ".")
		gitIn(t, dir, "commit", "-q", "-m", "initial")
	}
	initRepo(root, "wrapper")
	for _, name := range []string{"api", "web"} {
		initRepo(filepath.Join(root, name), name)
	}
	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD"}}
	path, branch, subs, err := createComb(realHost{}, cfg, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("createComb worktrees: wrapper=%s children=%v", path, subs)
	for _, repo := range append([]string{root}, childPaths(root, subs)...) {
		out, err := (realHost{}).Git(repo, "worktree", "list", "--porcelain")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("worktrees owned by %s: %s", repo, out)
	}
	h := &recordingGitHost{Host: realHost{}}
	dirty := filepath.Join(path, "uncommitted")
	if err := os.WriteFile(dirty, []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := removeComb(h, root, path, subs, false, branch); err == nil {
		t.Fatal("removal accepted uncommitted changes without --force")
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(path, subs[0])); err != nil {
		t.Fatal(err)
	}
	if err := removeComb(h, root, path, subs, false, branch); err != nil {
		t.Fatal(err)
	}
	t.Logf("removeComb git calls: %v", h.calls)
	for _, repo := range append([]string{root}, childPaths(root, subs)...) {
		if _, err := (realHost{}).Git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
			t.Errorf("branch %s remains in %s", branch, repo)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("comb still exists after removal: %v", err)
	}
}

func childPaths(root string, subs []string) []string {
	paths := make([]string, len(subs))
	for i, sub := range subs {
		paths[i] = filepath.Join(root, sub)
	}
	return paths
}

func TestChildRepoAddedAfterDispatchCountsAsCommit(t *testing.T) {
	root := t.TempDir()
	cfg := &Config{Version: 1, Project: "p", Repo: root, Repos: []string{"auto"}}
	cfg.applyDefaults()
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "main000"
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: root},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: root}, // comb-less, Subs empty at spawn
		},
		Cells: []*Cell{{ID: 1, Title: "ui change", Bee: "dev", Status: CellTodo}},
	}
	Tick(f, cfg, st, t0)
	if st.Cells[0].Status != CellRunning {
		t.Fatalf("expected running, got %+v", st.Cells[0])
	}
	// Child repo appears after dispatch.
	uiDir := filepath.Join(root, "ui-engine")
	if err := os.MkdirAll(filepath.Join(uiDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.status["p-dev"] = "working"
	Tick(f, cfg, st, t0.Add(time.Second))
	f.status["p-dev"] = "idle"
	f.dirOut[root+"|rev-list --count main000..HEAD"] = "0"
	f.dirOut[root+"|rev-parse --short HEAD"] = "main000"
	f.dirOut[root+"|status --porcelain"] = ""
	f.dirOut[uiDir+"|rev-list --count HEAD"] = "1"
	f.dirOut[uiDir+"|rev-parse --short HEAD"] = "86993e6"
	f.dirOut[uiDir+"|status --porcelain"] = ""
	Tick(f, cfg, st, t0.Add(2*time.Second))
	if st.Cells[0].Status != CellDone || st.Cells[0].Commit != "ui-engine:86993e6" {
		t.Fatalf("expected done with ui-engine:86993e6, got %+v", st.Cells[0])
	}
}
