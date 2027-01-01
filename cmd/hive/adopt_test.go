package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func adoptFixture(t *testing.T) (*fakeHost, string, adoptOpts) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	prevRetry, prevWait := startRetryDelay, keeperStartWait
	t.Cleanup(func() {
		startRetryDelay = prevRetry
		keeperStartWait = prevWait
	})
	startRetryDelay = 0
	keeperStartWait = 0
	repo := filepath.Join(root, "My Repo")
	mustMkdirAll(t, repo)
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
	mustWriteFile(t, cfgPath, []byte("version: 1\nproject: tn\nrepo: "+repo+"\nqueen: {harness: agy}\n"), 0o644)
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
	other := *f.infos["w9:p2"]
	other.PaneID, other.Name = "w9:p7", ""
	f.infos["w9:p7"] = &other
	o.Pane = "w9:p7"
	if _, err := adopt(f, o); err == nil || !strings.Contains(err.Error(), "already running in pane w9:p2") {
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

func TestBeeAddArgsAndThinking(t *testing.T) {
	f, _, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmdBee([]string{"add", "dev", "--harness", "omp", "--arg", "--tools", "--arg", "read,bash", "--thinking", "high", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := cmdBee([]string{"add", "ag", "--harness", "agy", "--arg", "--effort=high", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(cfg.Bees["dev"].Args, " "), "--tools read,bash --thinking high"; got != want {
		t.Fatalf("dev args = %q, want %q", got, want)
	}
	if got := agentArgs(cfg.Bees["ag"]); got[len(got)-1] != "--effort=high" {
		t.Fatalf("ag launch args = %v", got)
	}
	before, _ := os.ReadFile(path)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"add", "x", "--harness", "agy", "--thinking", "high"}, "agy has no --thinking flag"},
		{[]string{"add", "x", "--harness", "omp", "--thinking", "huge"}, `got "huge"`},
		{[]string{"add", "x", "--harness", "omp", "--thinking", "low", "--arg", "--thinking=high"}, "set twice"},
		{[]string{"add", "x", "--harness", "omp", "--arg", "--thinking", "--arg", "huge"}, `got "huge"`},
		{[]string{"add", "x", "--harness", "agy", "--arg", "--thinking=high"}, "agy has no --thinking flag"},
	} {
		err := cmdBee(append(tc.args, "-c", path))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("a rejected bee changed hive.yaml")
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

func TestAdoptMetaWorkspaceAlreadyNamedQueenThenUpAndKeeperNotifies(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	prevRetry, prevWait := startRetryDelay, keeperStartWait
	t.Cleanup(func() {
		startRetryDelay = prevRetry
		keeperStartWait = prevWait
	})
	startRetryDelay = 0
	keeperStartWait = 0
	repo := filepath.Join(root, "zone71")
	mustMkdirAll(t, filepath.Join(repo, "ui-engine", ".git"))
	f := newFake()
	f.gitOut["rev-parse --show-toplevel"] = repo
	info := &agentInfo{Agent: "omp", Name: "zone71-queen", Status: "idle", PaneID: "w2Z:p1", TabID: "w2Z:t1", CWD: repo, WorkspaceID: "w2Z"}
	info.AgentSession.Agent = "omp"
	f.infos = map[string]*agentInfo{"w2Z:p1": info, "zone71-queen": info}
	f.status["zone71-queen"] = "idle"

	path, err := adopt(f, adoptOpts{Pane: "w2Z:p1", Name: "zone71"})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.renames) != 0 {
		t.Fatalf("already-named queen should not be renamed: %v", f.renames)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Repos) != 1 || cfg.Repos[0] != "auto" {
		t.Fatalf("expected repos: [auto], got %v", cfg.Repos)
	}
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		w, started, err := Spawn(f, cfg, st, "queen")
		if err != nil {
			return err
		}
		if started || w == nil || !w.Adopted || f.tabs != 0 {
			t.Fatalf("expected adopted queen reuse without new tab, got started=%v tabs=%d w=%+v", started, f.tabs, w)
		}
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "zone71-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev", Branch: "hive/dev-1"}
		st.Cells = []*Cell{{ID: 1, Title: "fix bug", Bee: "dev", Status: CellTodo}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	f.status["zone71-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base111"
	var logBuf, outBuf bytes.Buffer
	k := &keeper{
		h:      f,
		path:   path,
		cfg:    cfg,
		events: filepath.Join(projectDir(cfg.Project), "events.jsonl"),
		log:    &logBuf,
		out:    &outBuf,
	}
	if err := k.pass(t0); err != nil {
		t.Fatal(err)
	}
	f.status["zone71-dev"] = "working"
	if err := k.pass(t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	f.status["zone71-dev"] = "idle"
	f.gitOut["rev-list --count base111..HEAD"] = "1"
	f.gitOut["rev-parse --short HEAD"] = "abc1234"
	f.gitOut["status --porcelain"] = ""
	if err := k.pass(t0.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// The done and gate notices reach the queen as one digest after guards.digest_s.
	if err := k.pass(t0.Add(30 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(f.promptsTo("zone71-queen"), "\n")
	if !strings.Contains(got, "cell #1 done") || !strings.Contains(got, "hive compact dev") {
		t.Fatalf("queen was not notified: %q", got)
	}
}

func TestUpWithTakenQueenNameAndNoStateQueenOffersAdoptHint(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	startRetryDelay = 0
	repo := filepath.Join(root, "zone71")
	mustMkdirAll(t, repo)
	cfg := &Config{Version: 1, Project: "zone71", Repo: repo, Workspace: "w2Z", Queen: BeeSpec{Harness: "omp", Permissions: "yolo"}, Combs: Combs{Root: filepath.Join(root, "combs"), Base: "HEAD"}}
	cfg.applyDefaults()
	f := newFake()
	info := &agentInfo{Agent: "omp", Name: "zone71-queen", Status: "idle", PaneID: "w2Z:p1", TabID: "w2Z:t1", CWD: repo, WorkspaceID: "w2Z"}
	f.infos = map[string]*agentInfo{"zone71-queen": info}

	st := newState("zone71")
	_, _, err := Spawn(f, cfg, st, "queen")
	if err == nil || !strings.Contains(err.Error(), "w2Z:p1") || !strings.Contains(err.Error(), "run `hive adopt` in that pane") {
		t.Fatalf("expected clear adopt error, got %v", err)
	}
	if f.tabs != 0 {
		t.Fatalf("must not create a second queen tab, created %d", f.tabs)
	}
}

func TestAdoptDerivesValidDefaultProjectName(t *testing.T) {
	for dir, want := range map[string]string{
		"2fa-workspace":         "p-2fa-workspace",
		"71 Demo!":              "p-71-demo",
		"My Repo":               "my-repo",
		"___":                   "hive",
		strings.Repeat("9", 40): "p-" + strings.Repeat("9", 30),
	} {
		if got := defaultProjectName(filepath.Join("/x", dir)); got != want || !nameRe.MatchString(got) {
			t.Errorf("defaultProjectName(%q) = %q, want %q", dir, got, want)
		}
	}

	f, repo, o := adoptFixture(t)
	digits := filepath.Join(filepath.Dir(repo), "2fa-workspace")
	mustMkdirAll(t, digits)
	f.gitOut["rev-parse --show-toplevel"] = digits
	f.infos["w9:p2"].CWD = digits
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadConfig(path); err != nil || cfg.Project != "p-2fa-workspace" {
		t.Fatalf("cfg %+v err %v", cfg, err)
	}
}

func TestAdoptRejectsInvalidNameWithRuleNotTempFile(t *testing.T) {
	f, _, o := adoptFixture(t)
	o.Name = "71-crm"
	_, err := adopt(f, o)
	if err == nil {
		t.Fatal("want an error for --name 71-crm")
	}
	msg := err.Error()
	for _, want := range []string{`--name "71-crm"`, "must start with a lowercase letter", "--name p-71-crm"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("error %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, ".tmp") {
		t.Fatalf("error names the temp file: %q", msg)
	}
	// writeConfig itself does not name its temp file either.
	p := filepath.Join(t.TempDir(), "hive.yaml")
	err = writeConfig(p, &Config{Version: 1, Project: "1x", Repo: "/r", Queen: BeeSpec{Harness: "omp"}})
	if err == nil || strings.Contains(err.Error(), ".tmp") || !strings.Contains(err.Error(), "must start with a lowercase letter") {
		t.Fatalf("writeConfig error %v", err)
	}
}

func TestNotUpHintSaysAdoptWhenThisPaneRunsTheQueenAgent(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	_, err := View("zone71")
	if err == nil || !errors.Is(err, errNotUp) || !strings.Contains(err.Error(), "(run: hive up)") {
		t.Fatalf("View error %v", err)
	}
	f := newFake()
	f.infos = map[string]*agentInfo{"zone71-queen": {Agent: "omp", Name: "zone71-queen", PaneID: "w2Z:p1"}}
	wrapped := fmt.Errorf("status: %w", err)

	got := notUpHint(f, "w2Z:p1", wrapped).Error()
	if !strings.Contains(got, "run: hive adopt") || strings.Contains(got, "run: hive up)") || !strings.HasPrefix(got, "status: ") {
		t.Fatalf("in the queen pane: %q", got)
	}
	for _, pane := range []string{"", "w2Z:p9"} {
		if got := notUpHint(f, pane, wrapped).Error(); got != wrapped.Error() {
			t.Fatalf("pane %q: hint changed to %q", pane, got)
		}
	}
	if got := notUpHint(newFake(), "w2Z:p1", wrapped); got != wrapped {
		t.Fatalf("no queen agent: %v", got)
	}
}

// After a Herdr or machine restart the queen can have no agent name, and her
// recorded pane or tab can be gone. hive up must find her and start no second
// queen.
func TestUpFindsTheQueenInsteadOfStartingASecondOne(t *testing.T) {
	cfg := testCfg(t)
	startRetryDelay = 0
	session := func(pane, tab, name, cwd string) *agentInfo {
		return &agentInfo{Agent: "omp", Name: name, PaneID: pane, TabID: tab, CWD: cwd}
	}
	for _, tc := range []struct {
		name     string
		agents   []*agentInfo
		selfPane string
		pane     string // the queen's pane afterwards; "" = a new queen starts
		tab      string
		renamed  string
		adopted  bool
	}{
		{
			name:     "lost name in the recorded pane",
			agents:   []*agentInfo{session("w1:p1", "w1:t1", "", cfg.Repo)},
			selfPane: "w1:p1",
			pane:     "w1:p1", tab: "w1:t1", renamed: "w1:p1=p-queen",
		},
		{
			name:     "recorded pane is dead, up runs in the queen session",
			agents:   []*agentInfo{session("w1:p4", "w1:t4", "", cfg.Repo)},
			selfPane: "w1:p4",
			pane:     "w1:p4", tab: "w1:t4", renamed: "w1:p4=p-queen", adopted: true,
		},
		{
			name:   "recorded tab is closed, the name is on another pane",
			agents: []*agentInfo{session("w1:p7", "w1:t7", "p-queen", cfg.Repo)},
			pane:   "w1:p7", tab: "w1:t7", adopted: true,
		},
		{
			name: "sessions that are not the queen keep their names",
			agents: []*agentInfo{
				session("w1:p1", "w1:t1", "", "/elsewhere"),
				session("w1:p5", "w1:t5", "other-queen", cfg.Repo),
			},
			selfPane: "w1:p5",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HERDR_PANE_ID", tc.selfPane)
			f := newFake()
			f.infos = map[string]*agentInfo{}
			for _, a := range tc.agents {
				f.infos[a.PaneID] = a
				if a.Name != "" {
					f.infos[a.Name] = a
				}
			}
			st := newState("p")
			st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Pane: "w1:p1", Tab: "w1:t1", CWD: cfg.Repo}
			q, started, err := Spawn(f, cfg, st, "queen")
			if err != nil {
				t.Fatal(err)
			}
			if tc.pane == "" {
				if !started || f.tabs != 1 || len(f.renames) != 0 {
					t.Fatalf("want a new queen: started=%v tabs=%d renames=%v", started, f.tabs, f.renames)
				}
				return
			}
			if started || f.tabs != 0 {
				t.Fatalf("second queen: started=%v tabs=%d", started, f.tabs)
			}
			if q.Pane != tc.pane || q.Tab != tc.tab || q.Adopted != tc.adopted || st.Bees["queen"] != q {
				t.Fatalf("record %+v", q)
			}
			if got := strings.Join(f.renames, ","); got != tc.renamed {
				t.Fatalf("renames %q, want %q", got, tc.renamed)
			}
		})
	}
}

// A harness restart can leave the recorded queen pane dead while the new
// session already carries the queen name: adopt must take it without hive down.
func TestAdoptReplacesADeadQueenPane(t *testing.T) {
	f, _, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	next := *f.infos["w9:p2"]
	next.PaneID, next.TabID = "w9:p7", "w9:t7"
	f.infos = map[string]*agentInfo{"w9:p7": &next, "my-repo-queen": &next}
	o.Pane = "w9:p7"
	if _, err := adopt(f, o); err != nil {
		t.Fatal(err)
	}
	cfg, _ := LoadConfig(path)
	st, _ := View(cfg.Project)
	if q := st.Bees["queen"]; q.Pane != "w9:p7" || q.Tab != "w9:t7" {
		t.Fatalf("queen record %+v", q)
	}
}

// A child repo of a meta-workspace has a parent hive.yaml above it. --name or
// --repo for the child must make the child its own hive, not fall through to
// the parent's.
func TestAdoptInAChildRepoOfAnotherHive(t *testing.T) {
	for _, tc := range []struct {
		name, flagName string
		flagRepo       bool
		project        string // the adopted hive
	}{
		{name: "--name of its own", flagName: "kid", project: "kid"},
		{name: "--repo", flagRepo: true, project: "my-repo"},
		{name: "--name of the parent", flagName: "meta", project: "meta"},
		{name: "no flag", project: "meta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, child, o := adoptFixture(t)
			parent := filepath.Dir(child)
			parentYAML := []byte("version: 1\nproject: meta\nrepo: " + parent + "\nqueen: {harness: omp}\n")
			mustWriteFile(t, filepath.Join(parent, "hive.yaml"), parentYAML, 0o644)
			o.Name = tc.flagName
			if tc.flagRepo {
				o.Repo = child
			}
			path, err := adopt(f, o)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			dir := child
			if tc.project == "meta" {
				dir = parent
			}
			if cfg.Project != tc.project || cfg.Repo != dir || path != filepath.Join(dir, "hive.yaml") {
				t.Fatalf("project %s, repo %s, path %s", cfg.Project, cfg.Repo, path)
			}
			if got := strings.Join(f.renames, ","); got != "w9:p2="+tc.project+"-queen" {
				t.Fatalf("renames %q", got)
			}
			if b, _ := os.ReadFile(filepath.Join(parent, "hive.yaml")); !bytes.Equal(b, parentYAML) {
				t.Fatalf("parent hive.yaml changed: %s", b)
			}
		})
	}
}
