package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const renameYAML = `version: 1
project: p
repo: REPO

queen: {harness: omp}

bees:
  # writes the code
  dev:
    harness: omp   # the main bee
    model: opus
  helper:
    harness: omp
    reserve: dev # takes over
  zed: {harness: omp, dormant: true, reserve: dev}

routes:
  code: dev # all code cells
  docs: helper
`

// renameFixture is a running hive with the idle bee dev and a cio whose
// output it returns.
func renameFixture(t *testing.T) (*fakeHost, *keeper, string, cio, *strings.Builder) {
	t.Helper()
	f, k, path, _ := keeperFixture(t, renameYAML)
	var out strings.Builder
	if err := Mutate("p", "", false, func(st *State) error {
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp", Pane: "w1:p2", Tab: "w1:t2", CWD: k.cfg.Repo}
		st.Cells = []*Cell{
			{ID: 1, Title: "first", Bee: "dev", Status: CellDone, Commit: "abc"},
			{ID: 2, Title: "second", Bee: "dev", Status: CellTodo, After: []int{1}},
			{ID: 3, Title: "moved", Bee: "helper", From: "dev", Status: CellDone},
		}
		st.NextCellID = 4
		st.Questions = []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1, Answered: true}}
		st.Jobs = []*Job{
			{ID: 1, Kind: jobEvery, EveryS: 3600, Next: t0.Add(24 * time.Hour), Tell: "dev", Text: "hi"},
			{ID: 2, Kind: jobEvery, EveryS: 3600, Next: t0.Add(24 * time.Hour), Cell: &JobCell{Title: "nightly", To: "dev"}},
			{ID: 3, Kind: jobEvery, EveryS: 3600, Next: t0.Add(24 * time.Hour), Tell: "queen", Text: "hi"},
		}
		st.SharedTreeWarnedBees = map[string]bool{"dev": true}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f, k, path, cio{h: f, out: &out, err: &out}, &out
}

func viewP(t *testing.T) *State {
	t.Helper()
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBeeRenameMovesConfigStateAndPane(t *testing.T) {
	f, k, path, x, out := renameFixture(t)
	if err := appendEvents(k.events, []Event{{Time: t0, Type: "done", CellID: 1, Bee: "dev"}, {Time: t0, Type: "swarm", CellID: 3, Bee: "helper", From: "dev", To: "helper"}}); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, path)
	if err := x.bee([]string{"rename", "dev", "coder", "-c", path}); err != nil {
		t.Fatal(err)
	}
	// Only the name changes: comments, order and layout stay.
	want := strings.NewReplacer("  dev:\n", "  coder:\n", "reserve: dev", "reserve: coder", "code: dev", "code: coder").Replace(before)
	if got := readFile(t, path); got != want {
		t.Fatalf("hive.yaml:\n%s\nwant:\n%s", got, want)
	}
	st := viewP(t)
	w := st.Bees["coder"]
	if w == nil || st.Bees["dev"] != nil || w.Bee != "coder" || w.Agent != "p-coder" || w.Pane != "w1:p2" {
		t.Fatalf("bees %+v", st.Bees)
	}
	if c := st.Cells; c[0].Bee != "coder" || c[1].Bee != "coder" || c[2].Bee != "helper" || c[2].From != "coder" {
		t.Fatalf("cells:%s", cellNotes(st))
	}
	if st.Questions[0].Bee != "coder" || st.Jobs[0].Tell != "coder" || st.Jobs[1].Cell.To != "coder" || st.Jobs[2].Tell != "queen" || !st.SharedTreeWarnedBees["coder"] || st.SharedTreeWarnedBees["dev"] {
		t.Fatalf("question %+v jobs %+v %+v warned %v", st.Questions[0], st.Jobs[0], st.Jobs[1].Cell, st.SharedTreeWarnedBees)
	}
	if !slices.Equal(f.renames, []string{"p-dev=p-coder"}) || f.tabLabels["w1:t2"] != "p/coder" || len(f.closed) != 0 || f.tabs != 0 {
		t.Fatalf("renames %v labels %v closed %v opened %d", f.renames, f.tabLabels, f.closed, f.tabs)
	}
	if !strings.Contains(out.String(), "HIVE_BEE=dev") {
		t.Fatalf("no note about HIVE_BEE:\n%s", out)
	}
	// The history counts as the new name's.
	rep := computeStats(readEvents(k.events), 0, "", time.Now())
	if i := slices.IndexFunc(rep.Bees, func(b BeeStats) bool { return b.Bee == "coder" }); i < 0 || rep.Bees[i].CellsDone != 1 {
		t.Fatalf("stats %+v", rep.Bees)
	}
	if slices.ContainsFunc(rep.Bees, func(b BeeStats) bool { return b.Bee == "dev" }) {
		t.Fatalf("stats still list dev: %+v", rep.Bees)
	}
	// The queued cell goes to the renamed bee, and nothing brings dev back.
	if err := k.pass(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	st = viewP(t)
	if st.Cells[1].Status != CellRunning || st.Bees["dev"] != nil || len(f.promptsTo("p-coder")) != 1 {
		t.Fatalf("queued cell not dispatched to coder: bees %v%s", sortedBees(st), cellNotes(st))
	}
}

// A keeper pass that waits for the lock while the bee is renamed must use the
// new hive.yaml: with the old one the reserve of helper is still dev, and the
// pass would start dev again and give it helper's cells.
func TestKeeperPassWaitingForRenameUsesNewNames(t *testing.T) {
	f, k, path, x, _ := renameFixture(t)
	if err := Mutate("p", "", false, func(st *State) error {
		st.Bees["helper"] = &Bee{Bee: "helper", Agent: "p-helper", CWD: "/wt/helper", Comb: "/wt/helper", Exhausted: true}
		st.Cells = append(st.Cells, &Cell{ID: 4, Title: "swarm me", Bee: "helper", Status: CellTodo})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-helper"] = "idle"
	inRename, release := make(chan struct{}), make(chan struct{})
	f.renameFn = func(string, string) error { // the rename holds the lock here
		close(inRename)
		<-release
		return nil
	}
	renamed, passed := make(chan error, 1), make(chan error, 1)
	go func() { renamed <- x.bee([]string{"rename", "dev", "coder", "-c", path}) }()
	<-inRename
	go func() { passed <- k.pass(time.Now().UTC()) }()
	select {
	case err := <-passed:
		t.Fatalf("the pass did not wait for the lock: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := errors.Join(<-renamed, <-passed); err != nil {
		t.Fatal(err)
	}
	st := viewP(t)
	if c := st.cell(4); c.Bee != "coder" || st.Bees["dev"] != nil {
		t.Fatalf("the old name came back: bees %v%s", sortedBees(st), cellNotes(st))
	}
}

func TestBeeRenameRefusalsChangeNothing(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, want string
		setup                func(f *fakeHost, st *State)
	}{
		{"unknown bee", "nobody", "coder", `no bee "nobody"`, nil},
		{"name taken", "dev", "helper", `bee "helper" already exists`, nil},
		{"same name", "dev", "dev", `bee "dev" already exists`, nil},
		{"invalid name", "dev", "Big-Bee", "not a valid bee name", nil},
		{"dotted name", "dev", "a.b", "not a valid bee name", nil},
		{"reserved name", "dev", "queen", "reserved name", nil},
		{"the queen", "queen", "boss", "queen is not in bees:", nil},
		{"running cell", "dev", "coder", "running cell #2", func(_ *fakeHost, st *State) { st.Cells[1].Status = CellRunning }},
		{"working", "dev", "coder", "bee dev is working", func(f *fakeHost, _ *State) { f.status["p-dev"] = "working" }},
		{"asking", "dev", "coder", "bee dev is blocked", func(f *fakeHost, _ *State) { f.status["p-dev"] = "blocked" }},
		{"new name left in the state", "dev", "coder", "still in the state", func(_ *fakeHost, st *State) { st.Bees["coder"] = &Bee{Bee: "coder", Agent: "p-coder"} }},
		{"agent name taken", "dev", "coder", "already has an agent p-coder", func(f *fakeHost, _ *State) {
			f.infos = map[string]*agentInfo{"p-coder": {Name: "p-coder", PaneID: "w9:p1"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _, path, x, _ := renameFixture(t)
			if tc.setup != nil {
				if err := Mutate("p", "", false, func(st *State) error { tc.setup(f, st); return nil }); err != nil {
					t.Fatal(err)
				}
			}
			yaml, state := readFile(t, path), readFile(t, statePath("p"))
			err := x.bee([]string{"rename", tc.from, tc.to, "-c", path})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if readFile(t, path) != yaml || readFile(t, statePath("p")) != state || len(f.renames) != 0 || len(f.tabLabels) != 0 {
				t.Fatalf("a refused rename changed something: renames %v labels %v", f.renames, f.tabLabels)
			}
			noTempFiles(t, path)
		})
	}
}

func TestBeeRenameDryRunChangesNothing(t *testing.T) {
	f, k, path, x, out := renameFixture(t)
	yaml, state := readFile(t, path), readFile(t, statePath("p"))
	if err := x.bee([]string{"rename", "dev", "coder", "--dry-run", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != yaml || readFile(t, statePath("p")) != state || len(f.renames) != 0 || len(readEvents(k.events)) != 0 {
		t.Fatal("--dry-run changed something")
	}
	for _, want := range []string{"+  coder:", "dry run", "2 cells, 2 scheduled jobs"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// A dormant bee that never ran has no record in the state, only hive.yaml
// entries and maybe queued cells.
func TestBeeRenameDormantBee(t *testing.T) {
	f, _, path, x, _ := renameFixture(t)
	if err := Mutate("p", "", false, func(st *State) error {
		st.Cells = append(st.Cells, &Cell{ID: 4, Title: "later", Bee: "zed", Status: CellTodo})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := x.bee([]string{"rename", "zed", "spare", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	st := viewP(t)
	if !cfg.Bees["spare"].Dormant || cfg.Bees["spare"].Reserve != "dev" || st.cell(4).Bee != "spare" || st.Bees["spare"] != nil || len(f.renames) != 0 {
		t.Fatalf("bees %+v renames %v%s", cfg.Bees, f.renames, cellNotes(st))
	}
	if w, started, err := Spawn(f, cfg, st, "spare"); err != nil || !started || w.Agent != "p-spare" {
		t.Fatalf("spawn: %+v started %v err %v", w, started, err)
	}
}

// Before the first hive up there is no state; the rename only edits hive.yaml.
func TestBeeRenameWithoutState(t *testing.T) {
	path, _, x, _, _ := configFixture(t)
	if err := x.bee([]string{"rename", "spare", "backup", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadConfig(path); err != nil || cfg.Bees["dev"].Reserve != "backup" {
		t.Fatalf("%+v %v", cfg, err)
	}
	if _, err := View("p"); !errors.Is(err, errNotUp) {
		t.Fatalf("the rename made a state: %v", err)
	}
}

// A comb with uncommitted changes and unmerged commits stays where it is and
// stays the bee's, also after hive rm forgets the bee.
func TestBeeRenameKeepsDirtyComb(t *testing.T) {
	f, cfg, st, w := combHive(t)
	path := filepath.Join(t.TempDir(), "hive.yaml")
	if err := writeConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	comb, branch := w.Comb, w.Branch
	commitFile(t, w.SubDir("alpha"), "app.txt", "unmerged\n")
	dirty := filepath.Join(comb, "notes.txt")
	mustWriteFile(t, dirty, []byte("unsaved\n"), 0o644)
	mustMkdirAll(t, projectDir("p"))
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	x := cio{h: f, out: &out, err: &out}
	if err := x.bee([]string{"rename", "dev", "coder", "-c", path}); err != nil {
		t.Fatal(err)
	}
	st = viewP(t)
	w = st.Bees["coder"]
	if w.Comb != comb || w.Branch != branch || w.CWD != comb || readFile(t, dirty) != "unsaved\n" || readFile(t, filepath.Join(w.SubDir("alpha"), "app.txt")) != "unmerged\n" {
		t.Fatalf("comb changed: %+v", w)
	}
	var list strings.Builder
	if err := combList(f, cfg, st, &list); err != nil || !strings.Contains(list.String(), "live (coder)") {
		t.Fatalf("comb list: %v\n%s", err, list.String())
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dirty); err != nil {
		t.Fatal(err)
	}
	if err := removeBee(f, cfg, st, w, false, false); err != nil {
		t.Fatal(err)
	}
	delete(f.status, "p-coder")
	again, _, err := Spawn(f, cfg, st, "coder")
	if err != nil || again.Comb != comb || again.Branch != branch {
		t.Fatalf("kept comb not reused: %+v err %v", again, err)
	}
}

// A bee whose tab is gone is renamed in the records; herdr has nothing to rename.
func TestBeeRenameGonePane(t *testing.T) {
	f, _, path, x, out := renameFixture(t)
	delete(f.status, "p-dev")
	if err := x.bee([]string{"rename", "dev", "coder", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if w := viewP(t).Bees["coder"]; w == nil || w.Agent != "p-coder" || len(f.renames) != 0 || strings.Contains(out.String(), "HIVE_BEE") {
		t.Fatalf("bee %+v renames %v\n%s", w, f.renames, out)
	}
}

// A step that fails midway leaves hive.yaml, state and agent on the old name.
func TestBeeRenameFailureRollsBack(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		setup      func(t *testing.T, f *fakeHost, path string)
	}{
		{"herdr", "nothing was renamed", func(t *testing.T, f *fakeHost, path string) {
			f.renameFn = func(string, string) error { return errors.New("herdr says no") }
		}},
		{"hive.yaml edited meanwhile", "changed on disk", func(t *testing.T, f *fakeHost, path string) {
			first := true
			f.renameFn = func(string, string) error {
				if first {
					first = false
					mustWriteFile(t, path, []byte(readFile(t, path)+"# edited\n"), 0o644)
				}
				return nil
			}
		}},
		{"state", "state not saved", func(t *testing.T, f *fakeHost, path string) {
			if os.Geteuid() == 0 {
				t.Skip("root writes anywhere")
			}
			dir := projectDir("p")
			f.renameFn = func(string, string) error { return os.Chmod(dir, 0o555) }
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, _, path, x, _ := renameFixture(t)
			state := readFile(t, statePath("p"))
			tc.setup(t, f, path)
			err := x.bee([]string{"rename", "dev", "coder", "-c", path})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			cfg, cerr := LoadConfig(path)
			if cerr != nil {
				t.Fatal(cerr)
			}
			if _, ok := cfg.Bees["dev"]; !ok || cfg.Routes["code"] != "dev" || readFile(t, statePath("p")) != state {
				t.Fatalf("not rolled back: bees %v", sortedKeys(cfg.Bees))
			}
			if _, ok := f.status["p-dev"]; !ok {
				t.Fatalf("agent not renamed back: %v", f.renames)
			}
		})
	}
}

// The tab label is cosmetic: when herdr refuses it the rename stands.
func TestBeeRenameTabLabelFailureWarns(t *testing.T) {
	f, _, path, x, out := renameFixture(t)
	f.tabErr = errors.New("no such tab")
	if err := x.bee([]string{"rename", "dev", "coder", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if viewP(t).Bees["coder"] == nil || !strings.Contains(out.String(), "keeps the old label") {
		t.Fatalf("output:\n%s", out)
	}
}

// Names are resolved at the time they were used: a bee added later under a
// freed name keeps its own events and combs.
func TestCurrentNameFollowsRenamesInTime(t *testing.T) {
	at := func(h int) time.Time { return t0.Add(time.Duration(h) * time.Hour) }
	renames := []BeeRename{{"a", "b", at(1)}, {"b", "c", at(3)}, {"a", "b", at(5)}}
	for _, tc := range []struct {
		name string
		hour int
		want string
	}{{"a", 0, "c"}, {"b", 2, "c"}, {"a", 2, "b"}, {"b", 4, "b"}, {"a", 6, "a"}, {"x", 0, "x"}} {
		if got := currentName(renames, tc.name, at(tc.hour)); got != tc.want {
			t.Errorf("%s at %dh: %s, want %s", tc.name, tc.hour, got, tc.want)
		}
	}
}
