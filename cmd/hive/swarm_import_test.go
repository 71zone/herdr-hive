package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// swarmSetup is importSetup's project with bee a reserved by b, b reserved by
// c, every reserve already running in its own comb, and cell #1 running on a
// with a commit of a on its branch.
func swarmSetup(t *testing.T) (*tick, *importHost, map[string]*Bee) {
	t.Helper()
	repo, st, a, b := importSetup(t)
	c := &Bee{Bee: "c", Agent: "c-agent", CWD: filepath.Join(t.TempDir(), "c"), Branch: "hive/c"}
	c.Comb = c.CWD
	runGit(t, repo, "worktree", "add", "-q", "-b", c.Branch, c.CWD, "main")
	bees := map[string]*Bee{"a": a, "b": b, "c": c}
	st.Bees = bees
	st.Cells = []*Cell{{
		ID: 1, Title: "one", Bee: "a", Status: CellRunning,
		Dispatched: time.Now(), GraceSince: time.Now(), Base: "old",
		SubBases: map[string]string{"lib": "old"}, SharedWith: []int{9},
	}}
	cfg := defaultTestConfig(repo)
	cfg.Bees = map[string]BeeSpec{
		"a": {Harness: "omp", Comb: true, Reserve: "b"},
		"b": {Harness: "omp", Comb: true, Reserve: "c"},
		"c": {Harness: "omp", Comb: true},
	}
	h := &importHost{}
	return &tick{h: h, cfg: cfg, st: st, now: time.Now()}, h, bees
}

func TestSwarmToALiveReserve(t *testing.T) {
	k, h, bees := swarmSetup(t)
	b, one := bees["b"], k.st.cell(1)
	clean := runGit(t, b.CWD, "rev-parse", "HEAD")
	commitAs(t, b.CWD, "a.txt", "from b\n", "feat: b's own a")

	k.swarm("a", "out of quota")
	if !one.Dispatched.IsZero() || !one.GraceSince.IsZero() || one.Base != "" || one.SubBases != nil || one.SharedWith != nil {
		t.Fatalf("the old dispatch survived the swarm: %+v", one)
	}

	// The reserve cannot take a's commit: the cell blocks, and resume sends
	// it back to be dispatched, not to running with no bee having its text.
	k.dispatch(one)
	if one.Status != CellBlocked || !strings.Contains(one.Note, "of bee a into the comb of b: cherry-pick conflicts in a.txt") {
		t.Fatalf("status=%s note=%q, want a blocked import", one.Status, one.Note)
	}
	if _, _, err := resumeCell(h, k.st, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if one.Status != CellTodo {
		t.Fatalf("resumed to %s, want todo", one.Status)
	}

	runGit(t, b.CWD, "reset", "-q", "--hard", clean)
	k.dispatch(one)
	if one.Status != CellRunning || len(h.prompts) != 1 {
		t.Fatalf("status=%s note=%q prompts=%d, want the cell sent", one.Status, one.Note, len(h.prompts))
	}
	if got, err := os.ReadFile(filepath.Join(b.CWD, "a.txt")); err != nil || string(got) != "from a\n" {
		t.Fatalf("a.txt in b's comb = %q, %v; want a's commit", got, err)
	}
	if head := runGit(t, b.CWD, "rev-parse", "HEAD"); one.Base != head || one.checksOff() {
		t.Fatalf("base=%s head=%s checksOff=%v", one.Base, head, one.checksOff())
	}
	if len(one.Imported) != 1 || !strings.HasPrefix(one.Imported[0], "a .:") {
		t.Fatalf("imported = %q", one.Imported)
	}
}

// A reserve that runs out before it got the cell passes on what it carried,
// and what main holds by then is not carried.
func TestSwarmTwiceCarriesTheCommitsOn(t *testing.T) {
	k, _, bees := swarmSetup(t)
	a, b, c, one := bees["a"], bees["b"], bees["c"], k.st.cell(1)
	commitAs(t, b.CWD, "b.txt", "from b\n", "feat: add b")
	onMain := commitAs(t, a.CWD, "m.txt", "m\n", "feat: add m")
	runGit(t, k.cfg.Repo, "cherry-pick", onMain)

	k.swarm("a", "out of quota")
	if len(one.Carried) != 1 {
		t.Fatalf("carried = %q, want only the commit main lacks", one.Carried)
	}
	k.swarm("b", "out of quota")
	k.dispatch(one)
	if one.Status != CellRunning {
		t.Fatalf("status=%s note=%q", one.Status, one.Note)
	}
	for _, f := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(c.CWD, f)); err != nil {
			t.Fatalf("c lacks %s: %v", f, err)
		}
	}
}

func TestSwarmCarriesChildRepoCommits(t *testing.T) {
	k, _, bees := swarmSetup(t)
	lib := initTempGitRepo(t)
	// A meta workspace's parent repo ignores its child repos.
	mustWriteFile(t, filepath.Join(k.cfg.Repo, ".git", "info", "exclude"), []byte("/lib\n"), 0o644)
	for _, name := range []string{"a", "b"} {
		w := bees[name]
		runGit(t, lib, "worktree", "add", "-q", "-b", w.Branch, filepath.Join(w.CWD, "lib"), "main")
		w.Subs = []string{"lib"}
	}
	sha := commitAs(t, filepath.Join(bees["a"].CWD, "lib"), "x.txt", "x\n", "feat: add x")

	k.swarm("a", "out of quota")
	one := k.st.cell(1)
	if !slices.ContainsFunc(one.Carried, func(id string) bool { return strings.HasPrefix(id, "lib:"+sha) }) {
		t.Fatalf("carried = %q, want lib:%s", one.Carried, sha)
	}
	k.dispatch(one)
	if _, err := os.Stat(filepath.Join(bees["b"].CWD, "lib", "x.txt")); err != nil {
		t.Fatalf("b lacks lib/x.txt: %v (status=%s note=%q)", err, one.Status, one.Note)
	}
}

// A reserve without a comb works in the project repo, where nothing is picked:
// the queen hears that the commits stay on the branch.
func TestSwarmToAReserveWithoutACombSaysWhatStays(t *testing.T) {
	k, _, bees := swarmSetup(t)
	bees["b"].Comb, bees["b"].CWD = "", k.cfg.Repo

	k.swarm("a", "out of quota")
	last := k.evs[len(k.evs)-1]
	if last.Type != "swarm" || !strings.Contains(last.Msg, "b has no comb and does not get 1 commit of branch hive/a") {
		t.Fatalf("swarm message = %+v", last)
	}
}
