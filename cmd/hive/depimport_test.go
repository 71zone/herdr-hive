package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// importHost runs real git; every bee is idle and prompts are recorded.
type importHost struct {
	realHost
	prompts []string
}

func (h *importHost) AgentStatus(string) (string, error) { return "idle", nil }
func (h *importHost) AgentPrompt(_, text string) error {
	h.prompts = append(h.prompts, text)
	return nil
}
func (h *importHost) Notify(string, string) {}

func commitAs(t *testing.T, dir, name, body, msg string) string {
	t.Helper()
	mustWriteFile(t, filepath.Join(dir, name), []byte(body), 0o644)
	runGit(t, dir, "add", name)
	runGit(t, dir, "commit", "-q", "-m", msg)
	return runGit(t, dir, "rev-parse", "--short", "HEAD")
}

// importSetup is a project repo with combs for bees a and b (worktrees on
// their own branches) and a done cell #1 of a with its commit; cell #2 of b
// waits on it with --after.
func importSetup(t *testing.T) (repo string, st *State, a, b *Bee) {
	t.Helper()
	repo = initTempGitRepo(t)
	combs := t.TempDir()
	a = &Bee{Bee: "a", Agent: "a-agent", CWD: filepath.Join(combs, "a"), Branch: "hive/a"}
	b = &Bee{Bee: "b", Agent: "b-agent", CWD: filepath.Join(combs, "b"), Branch: "hive/b"}
	for _, w := range []*Bee{a, b} {
		w.Comb = w.CWD
		runGit(t, repo, "worktree", "add", "-q", "-b", w.Branch, w.CWD)
	}
	sha := commitAs(t, a.CWD, "a.txt", "from a\n", "feat: add a")
	st = newState("p")
	st.Bees = map[string]*Bee{"a": a, "b": b}
	st.Cells = []*Cell{
		{ID: 1, Title: "one", Bee: "a", Status: CellDone, Commit: sha, Finished: time.Now()},
		{ID: 2, Title: "two", Bee: "b", After: []int{1}, Status: CellTodo},
	}
	return repo, st, a, b
}

func TestDispatchImportsCrossBeeAfterCommits(t *testing.T) {
	_, st, _, b := importSetup(t)
	h := &importHost{}
	k := &tick{h: h, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)

	if two.Status != CellRunning {
		t.Fatalf("status = %s (note %q), want running", two.Status, two.Note)
	}
	if got, err := os.ReadFile(filepath.Join(b.CWD, "a.txt")); err != nil || string(got) != "from a\n" {
		t.Fatalf("a.txt in b's comb = %q, %v; want a's file", got, err)
	}
	if n := runGit(t, b.CWD, "rev-list", "--count", "main..HEAD"); n != "1" {
		t.Fatalf("b's branch holds %s commits past main, want 1 (the import)", n)
	}
	if head := runGit(t, b.CWD, "rev-parse", "HEAD"); two.Base != head {
		t.Fatalf("base = %s, want the HEAD after the import %s: the import is not the cell's commit", two.Base, head)
	}
	if len(two.Imported) != 1 || !strings.HasPrefix(two.Imported[0], "#1 .:"+st.cell(1).Commit+" as ") {
		t.Fatalf("imported = %q", two.Imported)
	}
	if len(h.prompts) != 1 {
		t.Fatalf("prompts = %d, want 1", len(h.prompts))
	}
	if show := cellDetails(two, b); !strings.Contains(show, "imported:   1 from --after cells of other bees: #1 .:") {
		t.Fatalf("cell show lacks the imported line:\n%s", show)
	}

	// A second dispatch (prompt failed, resume) picks nothing again.
	two.Status = CellTodo
	k.dispatch(two)
	if len(two.Imported) != 1 || runGit(t, b.CWD, "rev-list", "--count", "main..HEAD") != "1" {
		t.Fatalf("second dispatch imported again: %q", two.Imported)
	}
}

func TestDispatchImportSkipsCommitWithSamePatch(t *testing.T) {
	_, st, a, b := importSetup(t)
	runGit(t, b.CWD, "cherry-pick", runGit(t, a.CWD, "rev-parse", "HEAD"))
	before := runGit(t, b.CWD, "rev-parse", "HEAD")
	k := &tick{h: &importHost{}, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)
	if two.Status != CellRunning || len(two.Imported) != 0 {
		t.Fatalf("status %s, imported %q; want running with nothing imported", two.Status, two.Imported)
	}
	if after := runGit(t, b.CWD, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD moved %s -> %s", before, after)
	}
}

func TestDispatchImportSkipsCommitPickedByHandWithX(t *testing.T) {
	_, st, a, b := importSetup(t)
	full := runGit(t, a.CWD, "rev-parse", "HEAD")
	// The queen resolved a conflict by hand: a different patch, marked -x.
	commitAs(t, b.CWD, "a.txt", "from a, merged by hand\n", "feat: add a\n\n(cherry picked from commit "+full+")")
	k := &tick{h: &importHost{}, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)
	if two.Status != CellRunning || len(two.Imported) != 0 {
		t.Fatalf("status %s (note %q), imported %q; want running with nothing imported", two.Status, two.Note, two.Imported)
	}
}

// The queen squashed two dependency cells onto main, the second of which
// changed the line the first added: neither is picked again.
func TestDispatchImportSkipsSquashedCommits(t *testing.T) {
	repo, st, a, b := importSetup(t)
	second := commitAs(t, a.CWD, "a.txt", "from a, improved\n", "feat: improve a")
	st.Cells = append(st.Cells, &Cell{ID: 3, Title: "three", Bee: "a", Status: CellDone, Commit: second, After: []int{1}, Finished: time.Now()})
	st.cell(2).After = []int{3}
	runGit(t, repo, "merge", "-q", "--squash", a.Branch)
	commitAs(t, repo, "queen.txt", "q\n", "feat: add a, squashed")
	runGit(t, b.CWD, "reset", "-q", "--hard", runGit(t, repo, "rev-parse", "HEAD"))
	before := runGit(t, b.CWD, "rev-parse", "HEAD")
	k := &tick{h: &importHost{}, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)
	if two.Status != CellRunning || len(two.Imported) != 0 || runGit(t, b.CWD, "rev-parse", "HEAD") != before {
		t.Fatalf("status %s (note %q), imported %q; want running with nothing imported", two.Status, two.Note, two.Imported)
	}
}

func TestDispatchImportConflictBlocks(t *testing.T) {
	_, st, _, b := importSetup(t)
	commitAs(t, b.CWD, "a.txt", "from b\n", "feat: b's own a")
	before := runGit(t, b.CWD, "rev-parse", "HEAD")
	h := &importHost{}
	k := &tick{h: h, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)

	if two.Status != CellBlocked {
		t.Fatalf("status = %s, want blocked", two.Status)
	}
	for _, want := range []string{"#1", ".:" + st.cell(1).Commit, "conflicts in a.txt", "hive cell resume 2"} {
		if !strings.Contains(two.Note, want) {
			t.Fatalf("note %q lacks %q", two.Note, want)
		}
	}
	if len(h.prompts) != 0 {
		t.Fatalf("the cell was sent: %q", h.prompts)
	}
	if after := runGit(t, b.CWD, "rev-parse", "HEAD"); after != before {
		t.Fatalf("HEAD moved %s -> %s", before, after)
	}
	if st := runGit(t, b.CWD, "status", "--porcelain"); st != "" {
		t.Fatalf("pick not aborted, tree: %q", st)
	}
}

func TestDispatchImportDirtyCombBlocks(t *testing.T) {
	_, st, _, b := importSetup(t)
	mustWriteFile(t, filepath.Join(b.CWD, "wip.txt"), []byte("wip\n"), 0o644)
	k := &tick{h: &importHost{}, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)
	if two.Status != CellBlocked || !strings.Contains(two.Note, "uncommitted changes (wip.txt)") || !strings.Contains(two.Note, "#1") {
		t.Fatalf("status %s, note %q; want blocked naming #1 and wip.txt", two.Status, two.Note)
	}
	if _, err := os.Stat(filepath.Join(b.CWD, "a.txt")); err == nil {
		t.Fatal("a.txt was imported into a dirty comb")
	}
}

func TestDispatchSameBeeAfterImportsNothing(t *testing.T) {
	_, st, _, _ := importSetup(t)
	st.cell(2).Bee = "a"
	k := &tick{h: &importHost{}, st: st, now: time.Now()}
	two := st.cell(2)
	k.dispatch(two)
	if two.Status != CellRunning || len(two.Imported) != 0 {
		t.Fatalf("status %s, imported %q", two.Status, two.Imported)
	}
}

// A comb that is a separate clone (meta workspace child repo) lacks the
// commit: it is fetched from the source bee's repo, then picked, oldest
// first, through a cell of the target's own bee.
func TestDispatchImportFetchesChildRepoCommits(t *testing.T) {
	lib := initTempGitRepo(t)
	combs := t.TempDir()
	a := &Bee{Bee: "a", Agent: "a-agent", CWD: filepath.Join(combs, "a"), Subs: []string{"lib"}}
	b := &Bee{Bee: "b", Agent: "b-agent", CWD: filepath.Join(combs, "b"), Subs: []string{"lib"}}
	for _, w := range []*Bee{a, b} {
		w.Comb = w.CWD
		mustMkdirAll(t, w.CWD)
		runGit(t, w.CWD, "init", "-q", "-b", "main")
		runGit(t, w.CWD, "config", "user.email", "test@example.com")
		runGit(t, w.CWD, "config", "user.name", "Test")
		runGit(t, w.CWD, "commit", "-q", "--allow-empty", "-m", "init")
		runGit(t, lib, "clone", "-q", lib, filepath.Join(w.CWD, "lib"))
		runGit(t, filepath.Join(w.CWD, "lib"), "config", "user.email", "test@example.com")
		runGit(t, filepath.Join(w.CWD, "lib"), "config", "user.name", "Test")
	}
	aLib := filepath.Join(a.CWD, "lib")
	first := commitAs(t, aLib, "x.txt", "1\n", "feat: x")
	second := commitAs(t, aLib, "x.txt", "1\n2\n", "feat: x two")
	now := time.Now()
	st := newState("p")
	st.Bees = map[string]*Bee{"a": a, "b": b}
	st.Cells = []*Cell{
		{ID: 1, Title: "one", Bee: "a", Status: CellDone, Commit: "lib:" + first, Finished: now.Add(-2 * time.Minute)},
		{ID: 2, Title: "two", Bee: "a", After: []int{1}, Status: CellDone, Commit: "lib:" + second, Finished: now.Add(-time.Minute)},
		{ID: 3, Title: "mine", Bee: "b", After: []int{2}, Status: CellDone, Finished: now},
		{ID: 4, Title: "four", Bee: "b", After: []int{3}, Status: CellTodo},
	}
	k := &tick{h: &importHost{}, st: st, now: now}
	four := st.cell(4)
	k.dispatch(four)
	if four.Status != CellRunning {
		t.Fatalf("status = %s (note %q), want running", four.Status, four.Note)
	}
	if got, _ := os.ReadFile(filepath.Join(b.CWD, "lib", "x.txt")); string(got) != "1\n2\n" {
		t.Fatalf("lib/x.txt in b = %q", got)
	}
	if len(four.Imported) != 2 || !strings.HasPrefix(four.Imported[0], "#1 lib:") || !strings.HasPrefix(four.Imported[1], "#2 lib:") {
		t.Fatalf("imported = %q, want #1 then #2", four.Imported)
	}
	if head := runGit(t, filepath.Join(b.CWD, "lib"), "rev-parse", "HEAD"); four.SubBases["lib"] != head {
		t.Fatalf("lib base = %s, want %s", four.SubBases["lib"], head)
	}
}
