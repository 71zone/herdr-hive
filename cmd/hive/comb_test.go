package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// combHive spawns bee "dev" with a comb in a workspace with child repos
// alpha, beta and gamma (see childWorkspace).
func combHive(t *testing.T) (*fakeHost, *Config, *State, *Bee) {
	t.Helper()
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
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
	return f, cfg, st, w
}

func countEvents(evs []Event, typ string) int {
	n := 0
	for _, e := range evs {
		if e.Type == typ {
			n++
		}
	}
	return n
}

// Issue 20: a child repo removed from the comb blocked the running cell with
// "cannot change to <comb>/<child>". It is now skipped once with an event.
func TestKeeperSkipsChildWhoseWorktreeIsGone(t *testing.T) {
	f, cfg, st, w := combHive(t)
	cell := &Cell{ID: 1, Title: "edit", Bee: "dev", Status: CellTodo}
	st.Cells = []*Cell{cell}
	Tick(f, cfg, st, t0)
	if cell.Status != CellRunning {
		t.Fatalf("not dispatched: %+v", cell)
	}
	gitIn(t, filepath.Join(cfg.Repo, "gamma"), "worktree", "remove", "--force", w.SubDir("gamma"))
	sha := commitFile(t, w.SubDir("alpha"), "app.txt", "changed\n")
	f.status["p-dev"] = "working"
	evs := Tick(f, cfg, st, t0.Add(time.Minute))
	f.status["p-dev"] = "idle"
	evs = append(evs, Tick(f, cfg, st, t0.Add(time.Minute+time.Second))...)
	if cell.Status != CellDone || cell.Commit != "alpha:"+sha {
		t.Fatalf("cell %s commit %q note %q", cell.Status, cell.Commit, cell.Note)
	}
	if contains(w.Subs, "gamma") || cell.SubBases["gamma"] != "" {
		t.Fatalf("gamma still recorded: subs %v sub bases %v", w.Subs, cell.SubBases)
	}
	if n := countEvents(evs, "child_dropped"); n != 1 {
		t.Fatalf("child_dropped events %d in %+v", n, evs)
	}
}

// Issue 20: a child repo no longer listed in repos: is dropped from the bee
// on the next keeper pass, even while its worktree is still in the comb.
func TestKeeperDropsChildNoLongerInRepos(t *testing.T) {
	f, cfg, st, w := combHive(t)
	cell := &Cell{ID: 1, Title: "edit", Bee: "dev", Status: CellTodo}
	st.Cells = []*Cell{cell}
	Tick(f, cfg, st, t0)
	cfg.Repos = []string{"alpha", "beta"}
	evs := Tick(f, cfg, st, t0.Add(time.Second))
	if strings.Join(w.Subs, ",") != "alpha,beta" || cell.SubBases["gamma"] != "" {
		t.Fatalf("subs %v sub bases %v", w.Subs, cell.SubBases)
	}
	if n := countEvents(evs, "child_dropped"); n != 1 {
		t.Fatalf("child_dropped events %d in %+v", n, evs)
	}
	if evs := Tick(f, cfg, st, t0.Add(2*time.Second)); countEvents(evs, "child_dropped") != 0 {
		t.Fatalf("dropped twice: %+v", evs)
	}
}

// Issue 18: hive rm BEE keeps the comb, and the next spawn of that bee must
// use it instead of making a new one.
func TestSpawnAfterRmReusesComb(t *testing.T) {
	f, cfg, st, w := combHive(t)
	commitFile(t, w.SubDir("beta"), "scripts/x.mjs", "work in progress\n")
	if err := removeBee(f, cfg, st, w, false, false); err != nil {
		t.Fatal(err)
	}
	delete(f.status, "p-dev")
	again, started, err := Spawn(f, cfg, st, "dev")
	if err != nil || !started {
		t.Fatalf("started %v err %v", started, err)
	}
	if again.Comb != w.Comb || again.Branch != w.Branch || again.CWD != w.Comb || strings.Join(again.Subs, ",") != "alpha,beta,gamma" {
		t.Fatalf("got comb %s branch %s subs %v, want comb %s branch %s", again.Comb, again.Branch, again.Subs, w.Comb, w.Branch)
	}
	if got := combsOf(t, cfg); len(got) != 1 {
		t.Fatalf("combs on disk %v", got)
	}
}

// A kept comb that is dirty or misses a child worktree is not reused: the
// bee gets a new comb and the old one stays for hive comb list/gc.
func TestSpawnAfterRmSkipsUnusableComb(t *testing.T) {
	for _, how := range []string{"dirty", "child gone"} {
		t.Run(how, func(t *testing.T) {
			f, cfg, st, w := combHive(t)
			if how == "dirty" {
				mustWriteFile(t, filepath.Join(w.SubDir("alpha"), "app.txt"), []byte("unsaved\n"), 0o644)
			} else {
				gitIn(t, filepath.Join(cfg.Repo, "gamma"), "worktree", "remove", "--force", w.SubDir("gamma"))
			}
			if err := removeBee(f, cfg, st, w, false, false); err != nil {
				t.Fatal(err)
			}
			delete(f.status, "p-dev")
			time.Sleep(1100 * time.Millisecond) // comb names carry a second stamp
			again, _, err := Spawn(f, cfg, st, "dev")
			if err != nil {
				t.Fatal(err)
			}
			if again.Comb == w.Comb {
				t.Fatalf("reused unusable comb %s", w.Comb)
			}
		})
	}
}

func combsOf(t *testing.T, cfg *Config) []string {
	t.Helper()
	ents, err := os.ReadDir(cfg.Combs.Root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// Issue 18: hive comb list shows live and orphan combs with the commits not
// on main; hive comb gc removes only orphans whose commits are all on main,
// in every owning repo, and prunes stale worktrees and comb branches.
func TestCombListAndGC(t *testing.T) {
	f, cfg, st, live := combHive(t)
	for _, b := range []string{"merged", "wip", "scratch"} {
		cfg.Bees[b] = BeeSpec{Harness: "omp", Comb: true}
	}
	orphan := map[string]*Bee{}
	for _, b := range []string{"merged", "wip", "scratch"} {
		w, _, err := Spawn(f, cfg, st, b)
		if err != nil {
			t.Fatal(err)
		}
		orphan[b] = w
	}
	commitFile(t, orphan["wip"].SubDir("beta"), "scripts/x.mjs", "unmerged\n")
	mustWriteFile(t, filepath.Join(orphan["scratch"].SubDir("alpha"), "notes.txt"), []byte("draft\n"), 0o644)
	for _, b := range []string{"merged", "wip", "scratch"} {
		if err := removeBee(f, cfg, st, orphan[b], false, false); err != nil {
			t.Fatal(err)
		}
	}

	var list strings.Builder
	if err := combList(f, cfg, st, &list); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{live.Comb, "live (dev)", orphan["wip"].Branch, "beta:1", "orphan"} {
		if !strings.Contains(list.String(), want) {
			t.Fatalf("comb list misses %q:\n%s", want, list.String())
		}
	}

	var out strings.Builder
	if err := combGC(f, cfg, st, false, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	if exists(orphan["merged"].Comb) || !exists(orphan["wip"].Comb) || !exists(orphan["scratch"].Comb) || !exists(live.Comb) {
		t.Fatalf("after gc: merged %v wip %v scratch %v live %v\n%s", exists(orphan["merged"].Comb), exists(orphan["wip"].Comb), exists(orphan["scratch"].Comb), exists(live.Comb), out.String())
	}
	if !strings.Contains(out.String(), "beta: ") || !strings.Contains(out.String(), "feat: change scripts/x.mjs") || !strings.Contains(out.String(), "--force") {
		t.Fatalf("gc output does not name the commits at risk or the dirty comb:\n%s", out.String())
	}
	betaMain := filepath.Join(filepath.Dir(cfg.Repo), "beta-main")
	for _, repo := range []string{cfg.Repo, filepath.Join(cfg.Repo, "alpha"), betaMain, filepath.Join(cfg.Repo, "gamma")} {
		if got := gitOut(t, repo, "branch", "--list", orphan["merged"].Branch); got != "" {
			t.Fatalf("branch %s left in %s", orphan["merged"].Branch, repo)
		}
		if got := gitOut(t, repo, "branch", "--list", live.Branch); got == "" {
			t.Fatalf("live branch %s removed from %s", live.Branch, repo)
		}
	}
	wts := gitOut(t, betaMain, "worktree", "list", "--porcelain")
	if strings.Contains(wts, "prunable") || gitOut(t, betaMain, "branch", "--list", "hive/old-20200101-000000") != "" {
		t.Fatalf("stale worktree or its branch left in beta-main:\n%s\n%s", wts, out.String())
	}

	out.Reset()
	if err := combGC(f, cfg, st, true, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if exists(orphan["scratch"].Comb) || !exists(orphan["wip"].Comb) {
		t.Fatalf("gc --force: scratch %v wip %v\n%s", exists(orphan["scratch"].Comb), exists(orphan["wip"].Comb), out.String())
	}
}

// Issue #102: without --force, removing a comb must not delete commits that
// main lacks, in the comb root or in a child repo.
func TestRemoveBeeKeepsUnmergedCommits(t *testing.T) {
	for _, sub := range []string{"", "alpha"} {
		t.Run("repo "+sub, func(t *testing.T) {
			f, cfg, st, w := combHive(t)
			sha := commitFile(t, w.SubDir(sub), "work.txt", "bee work\n")
			err := removeBee(f, cfg, st, w, true, false)
			if err == nil || !strings.Contains(err.Error(), sha) || !strings.Contains(err.Error(), "--force") {
				t.Fatalf("err = %v", err)
			}
			if _, serr := os.Stat(w.Comb); serr != nil || st.Bees["dev"] == nil {
				t.Fatalf("removed despite the refusal: %v", serr)
			}
			for _, dir := range []string{cfg.Repo, filepath.Join(cfg.Repo, "alpha")} {
				gitIn(t, dir, "rev-parse", "--verify", "refs/heads/"+w.Branch)
			}
			// Merged into main, the comb goes without --force.
			gitIn(t, filepath.Join(cfg.Repo, sub), "merge", "-q", "--ff-only", w.Branch)
			if err := removeBee(f, cfg, st, w, true, false); err != nil {
				t.Fatal(err)
			}
		})
	}
}
