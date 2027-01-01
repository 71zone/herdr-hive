package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func readTrusted(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Trusted []string `json:"trustedWorkspaces"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Trusted
}

func agyEnv(t *testing.T, initial string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGY_SETTINGS", p)
	return p
}

func TestAgyTrustAddRemoveKeepsOtherKeys(t *testing.T) {
	sp := agyEnv(t, `{"theme":"dark","trustedWorkspaces":["/keep"]}`)
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := agyTrust(true, link); err != nil {
		t.Fatal(err)
	}
	got := readTrusted(t, sp)
	realResolved, _ := filepath.EvalSymlinks(real)
	for _, want := range []string{"/keep", link, realResolved} {
		if !slices.Contains(got, want) {
			t.Fatalf("trusted %v lacks %s", got, want)
		}
	}
	b, _ := os.ReadFile(sp)
	if !strings.Contains(string(b), `"theme": "dark"`) {
		t.Fatalf("unrelated key lost: %s", b)
	}
	if fi, _ := os.Stat(sp); fi.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode changed to %v", fi.Mode().Perm())
	}
	if err := agyTrust(false, link); err != nil {
		t.Fatal(err)
	}
	if got := readTrusted(t, sp); !slices.Equal(got, []string{"/keep"}) {
		t.Fatalf("after remove: %v", got)
	}
}

// The directory is deleted before untrusting, so only an explicit realpath works.
func TestAgyUntrustDeletedDirNeedsRealpath(t *testing.T) {
	sp := agyEnv(t, `{}`)
	link := filepath.Join(t.TempDir(), "link")
	real := t.TempDir()
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := agyTrust(true, link); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(link)
	os.RemoveAll(real)
	if err := agyTrust(false, link, resolved); err != nil {
		t.Fatal(err)
	}
	if got := readTrusted(t, sp); len(got) != 0 {
		t.Fatalf("left behind: %v", got)
	}
}

func testCfg(t *testing.T) *Config {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	return &Config{
		Version: 1, Project: "p", Repo: filepath.Join(root, "repo"), Workspace: "w1",
		Combs: Combs{Root: filepath.Join(root, "wt"), Base: "HEAD"},
		Queen: BeeSpec{Harness: "omp", Model: "anthropic/m", Permissions: "yolo"},
		Bees: map[string]BeeSpec{
			"dev": {Harness: "agy", Permissions: "yolo", Comb: true},
			"rev": {Harness: "omp", Permissions: "ask"},
		},
	}
}

func TestSpawnBuildsAgentAndGuardsPush(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	agyEnv(t, `{}`)
	f, st := newFake(), newState("p")
	w, started, err := Spawn(f, cfg, st, "queen")
	if err != nil || !started {
		t.Fatalf("spawn: %v started=%v", err, started)
	}
	if want := []string{"omp", "--model", "anthropic/m", "--approval-mode=yolo"}; !slices.Equal(f.startArgs, want) {
		t.Fatalf("agent args %v, want %v", f.startArgs, want)
	}
	st.ConfigPath = "/x/hive.yaml"
	f2 := newFake()
	if _, _, err := Spawn(f2, cfg, &State{Project: "p", ConfigPath: "/x/hive.yaml", Bees: map[string]*Bee{}}, "rev"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f2.tabEnv, "HIVE_CONFIG=/x/hive.yaml") || !slices.Contains(f2.tabEnv, "HIVE_STATE_DIR="+stateRoot()) {
		t.Fatalf("hive env missing: %v", f2.tabEnv)
	}
	pathOK := false
	for _, e := range f2.tabEnv {
		pathOK = pathOK || (strings.HasPrefix(e, "PATH=") && strings.Contains(e, ":"))
	}
	if !pathOK {
		t.Fatalf("PATH missing: %v", f2.tabEnv)
	}
	if !slices.Contains(f.tabEnv, "GIT_CONFIG_KEY_0=core.hooksPath") {
		t.Fatalf("push guard env missing: %v", f.tabEnv)
	}
	hook := filepath.Join(stateRoot(), "hooks", "pre-push")
	if fi, err := os.Stat(hook); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("hook not executable: %v", err)
	}
	if st.Bees["queen"] != w || w.CWD != cfg.Repo {
		t.Fatalf("state: %+v", st.Bees)
	}
}

func TestSpawnIsIdempotentWhileAgentLives(t *testing.T) {
	cfg := testCfg(t)
	f, st := newFake(), newState("p")
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
	_, started, err := Spawn(f, cfg, st, "rev")
	if err != nil || started || f.tabs != 1 {
		t.Fatalf("started=%v tabs=%d err=%v", started, f.tabs, err)
	}
}

func TestSpawnPermissionsAsk(t *testing.T) {
	cfg := testCfg(t)
	f, st := newFake(), newState("p")
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"omp"}; !slices.Equal(f.startArgs, want) {
		t.Fatalf("args %v, want %v", f.startArgs, want)
	}
}

func TestSpawnCombBeeTrustsAgyPath(t *testing.T) {
	cfg := testCfg(t)
	sp := agyEnv(t, `{}`)
	f, st := newFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(w.Comb, cfg.Combs.Root) || !strings.HasPrefix(w.Branch, "hive/dev-") || w.CWD != w.Comb {
		t.Fatalf("bee: %+v", w)
	}
	if !slices.Contains(readTrusted(t, sp), w.Comb) {
		t.Fatalf("comb not trusted: %v", readTrusted(t, sp))
	}
}

func TestSpawnCombNeedsACommit(t *testing.T) {
	cfg := testCfg(t)
	f := newFake()
	f.gitOut["rev-parse --verify HEAD"] = ""
	delete(f.gitOut, "rev-parse --verify HEAD")
	g := &noCommitHost{fakeHost: f}
	_, _, err := Spawn(g, cfg, newState("p"), "dev")
	if err == nil || !strings.Contains(err.Error(), "no commit yet") || f.tabs != 0 {
		t.Fatalf("err=%v tabs=%d", err, f.tabs)
	}
}

type noCommitHost struct{ *fakeHost }

func (n *noCommitHost) Git(dir string, args ...string) (string, error) {
	if strings.Join(args, " ") == "rev-parse --verify HEAD" {
		return "", errBoom
	}
	return n.fakeHost.Git(dir, args...)
}

func TestSpawnFailureRollsBackTabAndComb(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	agyEnv(t, `{}`)
	f, st := newFake(), newState("p")
	f.startFail = 100
	_, _, err := Spawn(f, cfg, st, "dev")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !slices.Equal(f.closed, []string{"t1"}) || !f.called("worktree remove --force") || len(st.Bees) != 0 {
		t.Fatalf("closed=%v git=%v bees=%v", f.closed, f.gitCalls, st.Bees)
	}
}

func TestSpawnRetriesWhileShellBoots(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	f, st := newFake(), newState("p")
	f.startFail = 3
	if _, started, err := Spawn(f, cfg, st, "rev"); err != nil || !started {
		t.Fatalf("started=%v err=%v", started, err)
	}
}

func TestMutateKeepsEveryConcurrentCell(t *testing.T) {
	testCfg(t)
	if err := Mutate("p", "", true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := Mutate("p", "", false, func(s *State) error {
				s.Cells = append(s.Cells, &Cell{ID: s.NextCellID})
				s.NextCellID++
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, tk := range s.Cells {
		seen[tk.ID] = true
	}
	if len(s.Cells) != 20 || len(seen) != 20 {
		t.Fatalf("cells=%d unique=%d, want 20/20", len(s.Cells), len(seen))
	}
}

func TestMutateErrorDoesNotSave(t *testing.T) {
	testCfg(t)
	if err := Mutate("p", "", true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := Mutate("p", "", false, func(s *State) error { s.NextCellID = 99; return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("Mutate err = %v, want errBoom", err)
	}
	s, _ := View("p")
	if s.NextCellID == 99 {
		t.Fatal("state saved despite error")
	}
}

// After a Herdr restart a live bee can be without its agent name. Neither
// up --keeper-only nor spawn may treat it as gone: a second session would work
// in the same comb.
func TestAnUnnamedLiveBeeIsNotStartedAgain(t *testing.T) {
	cfg := testCfg(t)
	startRetryDelay = 0
	prev := keeperStartWait
	t.Cleanup(func() { keeperStartWait = prev })
	keeperStartWait = 0
	for name, up := range map[string]func(*testing.T, *fakeHost) error{
		"up --keeper-only": func(t *testing.T, f *fakeHost) error {
			var out bytes.Buffer
			err := upKeeperOnly(f, cfg, "/x/hive.yaml", "", &out)
			if strings.Contains(out.String(), "hive spawn") {
				t.Errorf("advised a second session: %s", out.String())
			}
			return err
		},
		"spawn": func(t *testing.T, f *fakeHost) error {
			return Mutate("p", "/x/hive.yaml", false, func(st *State) error {
				_, started, err := Spawn(f, cfg, st, "dev")
				if started {
					t.Error("started a second session")
				}
				return err
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.infos = map[string]*agentInfo{"w1:p2": {Agent: "agy", PaneID: "w1:p2", CWD: "/wt/dev"}}
			if err := Mutate("p", "/x/hive.yaml", true, func(st *State) error {
				st.Bees = map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", Harness: "agy", Pane: "w1:p2", CWD: "/wt/dev", Comb: "/wt/dev"}}
				st.Cells = []*Cell{{ID: 1, Bee: "dev", Status: CellRunning}}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := up(t, f); err != nil {
				t.Fatal(err)
			}
			if f.tabs != 0 || strings.Join(f.renames, ",") != "w1:p2=p-dev" {
				t.Fatalf("tabs=%d renames=%v", f.tabs, f.renames)
			}
		})
	}
}

// A bee without a comb works in the repo, like the queen. Its unnamed pane is
// not the queen.
func TestABeePaneIsNeverTakenForTheQueen(t *testing.T) {
	cfg := testCfg(t)
	startRetryDelay = 0
	t.Setenv("HERDR_PANE_ID", "w1:p3")
	f := newFake()
	f.infos = map[string]*agentInfo{"w1:p3": {Agent: "omp", PaneID: "w1:p3", CWD: cfg.Repo}}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Pane: "w1:p1", CWD: cfg.Repo}
	st.Bees["rev"] = &Bee{Bee: "rev", Agent: "p-rev", Harness: "omp", Pane: "w1:p3", CWD: cfg.Repo}
	_, started, err := Spawn(f, cfg, st, "queen")
	if err != nil {
		t.Fatal(err)
	}
	if !started || len(f.renames) != 0 {
		t.Fatalf("took the bee for the queen: started=%v renames=%v", started, f.renames)
	}
}
