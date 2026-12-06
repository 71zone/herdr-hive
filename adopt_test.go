package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func adoptFixture(t *testing.T) (*fakeHost, string, adoptOpts) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	startRetryDelay = 0
	keeperStartWait = 0
	repo := filepath.Join(root, "My Repo")
	os.MkdirAll(repo, 0o755)
	f := newFake()
	f.gitOut["rev-parse --show-toplevel"] = repo
	info := &agentInfo{Agent: "omp", PaneID: "w9:p2", TabID: "w9:t2", CWD: repo, WorkspaceID: "w9"}
	info.AgentSession.Agent = "omp"
	f.infos = map[string]*agentInfo{"w9:p2": info}
	return f, repo, adoptOpts{Pane: "w9:p2"}
}

func TestAdoptMakesThisSessionTheQueen(t *testing.T) {
	f, repo, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(repo, "hive.yaml") {
		t.Fatalf("path %s", path)
	}
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Project != "my-repo" || cfg.Queen.Harness != "omp" || cfg.Workspace != "w9" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
	if len(f.renames) != 1 || f.renames[0] != "w9:p2=my-repo-queen" {
		t.Fatalf("renames %v", f.renames)
	}
	if f.tabs != 0 || len(f.daemons) != 1 || !strings.Contains(f.daemons[0], "keeper") {
		t.Fatalf("keeper not started: tabs=%d daemons=%v", f.tabs, f.daemons)
	}
	st, _ := View("my-repo")
	q := st.Bees["queen"]
	if q == nil || q.Agent != "my-repo-queen" || q.Pane != "w9:p2" || q.Harness != "omp" {
		t.Fatalf("queen %+v", q)
	}
	// The session itself was not restarted: no new agent, no briefing prompt.
	if f.startArgs != nil || len(f.prompts) != 0 {
		t.Fatalf("adopt must not start or prompt agents: %v %v", f.startArgs, f.prompts)
	}
}

func TestAdoptKeepsExistingConfigAndRejectsOtherHarness(t *testing.T) {
	f, repo, o := adoptFixture(t)
	cfgPath := filepath.Join(repo, "hive.yaml")
	os.WriteFile(cfgPath, []byte("version: 1\nproject: tn\nrepo: "+repo+"\nqueen: {harness: agy}\n"), 0o644)
	if _, err := adopt(f, o); err == nil || !strings.Contains(err.Error(), "queen runs agy") {
		t.Fatalf("err %v", err)
	}
	b, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(b), "project: tn") {
		t.Fatal("existing hive.yaml was overwritten")
	}
}

func TestAdoptRefusesWhenAnotherQueenIsAlive(t *testing.T) {
	f, _, o := adoptFixture(t)
	if _, err := adopt(f, o); err != nil {
		t.Fatal(err)
	}
	f.infos["w9:p7"] = f.infos["w9:p2"]
	other := *f.infos["w9:p2"]
	other.PaneID = "w9:p7"
	f.infos["w9:p7"] = &other
	f.status["my-repo-queen"] = "idle"
	o.Pane = "w9:p7"
	if _, err := adopt(f, o); err == nil || !strings.Contains(err.Error(), "already runs") {
		t.Fatalf("err %v", err)
	}
}

func TestAdoptRejectsUnknownHarnessAndNoPane(t *testing.T) {
	f, _, o := adoptFixture(t)
	f.infos["w9:p2"].AgentSession.Agent = "vim"
	if _, err := adopt(f, o); err == nil || !strings.Contains(err.Error(), `"vim"`) {
		t.Fatalf("err %v", err)
	}
	if _, err := adopt(f, adoptOpts{}); err == nil {
		t.Fatal("empty pane accepted")
	}
}

func TestBeeAddKeepsFileMinimalAndValidates(t *testing.T) {
	f, repo, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdBee([]string{"add", "backup", "--harness", "omp", "--dormant", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := cmdBee([]string{"add", "dev", "--harness", "agy", "--comb", "--reserve", "backup", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil || !cfg.Bees["dev"].Comb || cfg.Bees["dev"].Reserve != "backup" || !cfg.Bees["backup"].Dormant {
		t.Fatalf("cfg %+v err %v", cfg.Bees, err)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "permissions") || strings.Contains(string(b), "combs") || !strings.Contains(string(b), repo) {
		t.Fatalf("defaults leaked into hive.yaml:\n%s", b)
	}
	before := string(b)
	for _, bad := range [][]string{
		{"add", "x", "--harness", "agy", "--reserve", "ghost", "-c", path},
		{"add", "Bad Name", "--harness", "agy", "-c", path},
		{"add", "x", "--harness", "vim", "-c", path},
	} {
		if err := cmdBee(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	after, _ := os.ReadFile(path)
	if string(after) != before {
		t.Fatal("a rejected bee changed hive.yaml")
	}
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Fatal("temp file left behind")
	}
}

func TestSkillInstallWritesSkillWithValidFrontmatter(t *testing.T) {
	p, err := installSkill(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.HasPrefix(s, "---\nname: herdr-hive\ndescription: ") {
		t.Fatalf("frontmatter: %q", s[:60])
	}
	// Every hive command the skill tells the agent to run must exist in the CLI.
	for _, cmd := range []string{"hive adopt", "hive config schema", "hive bee add", "hive config check", "hive up", "hive status", "hive forage on", "hive brief"} {
		if !strings.Contains(s, cmd) || !strings.Contains(usage+" hive config check hive config schema hive up hive status hive forage on hive brief", strings.TrimPrefix(cmd, "hive ")) {
			t.Errorf("skill/usage mismatch for %q", cmd)
		}
	}
}

func TestDownReleasesAdoptedQueenWithoutClosingItsTab(t *testing.T) {
	f, _, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := LoadConfig(path)
	st, _ := View(cfg.Project)
	if err := removeBee(f, cfg, st, st.Bees["queen"], false, false); err != nil {
		t.Fatal(err)
	}
	if len(f.closed) != 0 {
		t.Fatalf("closed the user's own tab: %v", f.closed)
	}
	if _, ok := st.Bees["queen"]; ok {
		t.Fatal("queen not forgotten")
	}
}
