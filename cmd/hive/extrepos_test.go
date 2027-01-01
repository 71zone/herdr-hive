package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realRepo makes a git repo with one commit at a fixed committer date.
func realRepo(t *testing.T, dir, date string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte(filepath.Base(dir)), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", ".")
	commitAt(t, dir, date, "chore: init")
}

func commitAt(t *testing.T, dir, date, msg string) {
	t.Helper()
	cmd := exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", msg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE="+date)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v: %s", err, out)
	}
}

func TestReposValidateExternalPaths(t *testing.T) {
	cfg := func(r string) *Config {
		return &Config{Version: 1, Project: "p", Repo: "/r", Repos: []string{r}, Queen: BeeSpec{Harness: "omp", Permissions: "yolo"}, Combs: Combs{Root: "/c"}}
	}
	for _, good := range []string{"auto", "web", "/elsewhere/lib", "/rr"} {
		if err := cfg(good).Validate(); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range []string{"../up", "", "/r/web", "/r"} {
		if err := cfg(bad).Validate(); err == nil || !strings.Contains(err.Error(), "repos") {
			t.Errorf("%q: err %v", bad, err)
		}
	}
}

func TestExtReposNeedGitAndUniqueNames(t *testing.T) {
	root := metaRepo(t, "lib")
	other := t.TempDir()
	lib := filepath.Join(other, "lib")
	plain := filepath.Join(other, "plain")
	for _, d := range []string{filepath.Join(lib, ".git"), plain} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c := &Config{Repo: root, Repos: []string{plain}}
	if _, err := c.ExtRepos(); err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("plain dir: %v", err)
	}
	c.Repos = []string{"auto", lib}
	if _, err := c.ExtRepos(); err == nil || !strings.Contains(err.Error(), "same name as child repo") {
		t.Fatalf("name clash: %v", err)
	}
	c.Repos = []string{lib}
	subs, ext, err := c.WorkRepos()
	if err != nil || strings.Join(subs, ",") != "lib" || ext["lib"].Repo != lib || ext["lib"].Dir != lib {
		t.Fatalf("subs %v ext %v err %v", subs, ext, err)
	}
	if got, _ := c.SubRepos(); len(got) != 0 {
		t.Fatalf("external repo listed as child: %v", got)
	}
}

// With real git: an external repo gets a worktree next to the comb on the comb
// branch; its commit counts for the cell, status shows it by name, and
// removing the comb removes the worktree and the branch in the external repo.
func TestRealCombWithExternalRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := filepath.Join(t.TempDir(), "ws")
	extRepo := filepath.Join(t.TempDir(), "shared")
	realRepo(t, root, "2026-01-01T00:00:00Z")
	realRepo(t, extRepo, "2026-01-01T00:00:00Z")
	cfg := &Config{Repo: root, Repos: []string{extRepo}, Combs: Combs{Root: t.TempDir(), Base: "HEAD"}}
	h := realHost{}
	path, branch, subs, ext, err := createComb(h, cfg, "dev", "")
	if err != nil || strings.Join(subs, ",") != "shared" {
		t.Fatalf("subs %v err %v", subs, err)
	}
	extWT := ext["shared"].Dir
	if extWT != path+"--shared" || ext["shared"].Repo != extRepo {
		t.Fatalf("ext %+v, comb %s", ext, path)
	}
	if got, _ := h.Git(extWT, "rev-parse", "--abbrev-ref", "HEAD"); got != branch {
		t.Fatalf("external branch %q, want %q", got, branch)
	}
	if st, _ := h.Git(path, "status", "--porcelain"); st != "" {
		t.Fatalf("main comb must stay clean, got %q", st)
	}

	w := &Bee{Bee: "dev", Agent: "p-dev", CWD: path, Comb: path, Branch: branch, Subs: subs, Ext: ext}
	if p := cellPrompt(&Cell{ID: 1, Title: "x"}, w, ""); !strings.Contains(p, "`shared`: "+extWT) {
		t.Fatalf("prompt does not name the external worktree:\n%s", p)
	}
	mainBase, _ := h.Git(path, "rev-parse", "HEAD")
	extBase, _ := h.Git(extWT, "rev-parse", "HEAD")
	mustWriteFile(t, filepath.Join(extWT, "lib.go"), []byte("package lib\n"), 0o644)
	gitIn(t, extWT, "add", ".")
	commitAt(t, extWT, "2026-01-02T00:00:00Z", "feat: add lib")
	cell := &Cell{ID: 1, Bee: "dev", Status: CellRunning, Base: mainBase, SubBases: map[string]string{"shared": extBase}}
	k := &tick{h: h, cfg: cfg, st: newState("p"), now: time.Now()}
	problem, shas, touched, _, err := k.verifyCell(w, cell)
	if err != nil || problem != "" || !strings.HasPrefix(shas, "shared:") || len(touched) != 1 || touched[0].Rel != "shared" || touched[0].Base != extBase {
		t.Fatalf("problem %q shas %q touched %v err %v", problem, shas, touched, err)
	}
	b, dirty, last := statusRepos(h, cfg, w)
	if b != branch || dirty != "0" || !strings.HasPrefix(last, "shared: ") || !strings.HasSuffix(last, " feat: add lib") {
		t.Fatalf("status branch %q dirty %q last %q", b, dirty, last)
	}

	gitIn(t, extRepo, "merge", "-q", "--ff-only", branch) // an unmerged commit keeps the comb
	if err := removeComb(h, root, path, subs, ext, false, branch); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{path, extWT} {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Errorf("%s still exists: %v", d, err)
		}
	}
	if _, err := h.Git(extRepo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		t.Errorf("branch %s remains in the external repo", branch)
	}
}

func TestStatusQueenRowReadsMainRepo(t *testing.T) {
	root := metaRepo(t, "api")
	cfg := &Config{Repo: root, Repos: []string{"auto"}}
	api := filepath.Join(root, "api")
	f := newFake()
	f.dirOut[root+"|rev-parse --abbrev-ref HEAD"] = "main"
	f.dirOut[root+"|log -1 --format=%ct %h %s"] = "200 aaa1111 docs: wrapper"
	f.dirOut[root+"|status --porcelain"] = ""
	f.dirOut[api+"|rev-parse --abbrev-ref HEAD"] = "feature-x"
	f.dirOut[api+"|log -1 --format=%ct %h %s"] = "100 bbb2222 feat: api"
	f.dirOut[api+"|status --porcelain"] = " M a.go"
	queen := &Bee{Bee: "queen", CWD: api} // the queen sits inside a child repo
	b, dirty, last := statusRepos(f, cfg, queen)
	if b != "main" || dirty != "1" || last != "aaa1111 docs: wrapper" {
		t.Fatalf("queen row: branch %q dirty %q last %q", b, dirty, last)
	}
	f.dirOut[api+"|log -1 --format=%ct %h %s"] = "300 bbb2222 feat: api"
	if _, _, last := statusRepos(f, cfg, queen); last != "api: bbb2222 feat: api" {
		t.Fatalf("newer child commit must be labelled, got %q", last)
	}

	comb := "/combs/ws--dev-1"
	f.dirOut[comb+"|rev-parse --abbrev-ref HEAD"] = "hive/dev-1"
	f.dirOut[comb+"|log -1 --format=%ct %h %s"] = "400 ccc3333 chore: wrapper"
	f.dirOut[comb+"|status --porcelain"] = ""
	f.dirOut[comb+"/api|log -1 --format=%ct %h %s"] = "500 ddd4444 feat: in comb"
	f.dirOut[comb+"/api|status --porcelain"] = ""
	bee := &Bee{Bee: "dev", CWD: comb, Comb: comb, Subs: []string{"api"}}
	if b, _, last := statusRepos(f, cfg, bee); b != "hive/dev-1" || last != "api: ddd4444 feat: in comb" {
		t.Fatalf("bee row: branch %q last %q", b, last)
	}
}

func TestDecideReportsEveryProblemAtOnce(t *testing.T) {
	p := decideProblems(DecideReq{Question: "Q", Options: []string{"a"}, Recommend: "b", Reversible: true})
	want := []string{"at least two --options", `--recommend "b" is not one of`, "--reason is required", "--undo is required"}
	if len(p) != len(want) {
		t.Fatalf("problems %q", p)
	}
	for i, w := range want {
		if !strings.Contains(p[i], w) {
			t.Errorf("problem %d = %q, want %q", i, p[i], w)
		}
	}
	err := decideError(p).Error()
	if !strings.Contains(err, "4 problem(s)") || !strings.Contains(err, decideUsage) {
		t.Fatalf("error %q", err)
	}
	if _, err := Decide(newState("p"), DecideReq{Question: "Q", Options: []string{"a"}}, t0); err == nil || !strings.Contains(err.Error(), "--reason") {
		t.Fatalf("Decide must report every problem, got %v", err)
	}
}

func TestHelpFlagIsNotAnError(t *testing.T) {
	c := newCommon("decide")
	c.fs.String("options", "", "")
	if _, err := c.parse([]string{"Q", "--help"}); err == nil || err.Error() != "flag: help requested" {
		t.Fatalf("--help: %v", err)
	}
	_, err := c.parse([]string{"--bogus"})
	if _, ok := err.(flagError); !ok {
		t.Fatalf("unknown flag must be a flagError, got %T %v", err, err)
	}
	h := commandHelp("decide")
	if !strings.Contains(h, "--recommend a --reason WHY") || !strings.Contains(h, "--config FILE") || strings.Contains(h, "cell add") {
		t.Fatalf("decide help:\n%s", h)
	}
	if !strings.Contains(commandHelp("answer"), "answer ID CHOICE") || !strings.Contains(commandHelp("answer"), "--decision ID") {
		t.Fatalf("answer help must list both forms:\n%s", commandHelp("answer"))
	}
	if commandHelp("nope") != usage {
		t.Fatal("unknown command must print the full usage")
	}
}
