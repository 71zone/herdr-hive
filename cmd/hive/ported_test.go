package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// portedComb is a repo with one comb bee whose comb branch holds one commit
// that changes the last line of app.txt.
func portedComb(t *testing.T) (repo, comb string, f *fakeHost, cfg *Config, st *State) {
	t.Helper()
	repo = ownRepo(t)
	commitFile(t, repo, "app.txt", "one\ntwo\nthree\nfour\nfive\n")
	cfg = &Config{Version: 1, Project: "p", Repo: repo, Workspace: "w1", Bees: map[string]BeeSpec{"dev": {Harness: "omp", Comb: true}}}
	cfg.Combs.Root = filepath.Join(t.TempDir(), "combs")
	cfg.applyDefaults()
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	f, st = realGitFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "dev")
	if err != nil {
		t.Fatal(err)
	}
	comb = w.CWD
	commitFile(t, comb, "app.txt", "one\ntwo\nthree\nfour\nFIVE\n")
	return repo, comb, f, cfg, st
}

// Issue #82: however the queen ported the commit to main, the comb holds
// nothing main lacks: sync moves it and gc removes it.
func TestPortedCommitsCountAsMerged(t *testing.T) {
	ports := map[string]func(t *testing.T, repo, comb, branch string){
		// A neighbouring line changed on main first: the patch id differs.
		"cherry_pick_other_context": func(t *testing.T, repo, comb, branch string) {
			commitFile(t, repo, "app.txt", "one\ntwo\nTHREE\nfour\nfive\n")
			gitIn(t, repo, "cherry-pick", branch)
		},
		"squash_of_two": func(t *testing.T, repo, comb, branch string) {
			commitFile(t, comb, "more.txt", "more\n")
			gitIn(t, repo, "merge", "-q", "--squash", branch)
			gitIn(t, repo, "commit", "-q", "-m", "feat: squashed")
		},
		// The queen resolved a conflict: only the -x line names the commit.
		"cherry_pick_x_resolved": func(t *testing.T, repo, comb, branch string) {
			commitFile(t, repo, "app.txt", "one\ntwo\nthree\nfour\ncinq\n")
			sha := gitOut(t, comb, "rev-parse", "HEAD")
			commitFile(t, repo, "app.txt", "one\ntwo\nthree\nfour\nCINQ\n")
			gitIn(t, repo, "commit", "-q", "--amend", "-m", "feat: port\n\n(cherry picked from commit "+sha+")")
		},
	}
	for name, port := range ports {
		t.Run(name, func(t *testing.T) {
			repo, comb, f, cfg, st := portedComb(t)
			port(t, repo, comb, st.Bees["dev"].Branch)
			var out strings.Builder
			if err := combSync(f, st, "dev", &out); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			if got, want := gitOut(t, comb, "rev-parse", "HEAD"), gitOut(t, repo, "rev-parse", "main"); got != want {
				t.Fatalf("comb not on main:\n%s", out.String())
			}
			delete(st.Bees, "dev")
			out.Reset()
			if err := combGC(f, cfg, st, false, &out); err != nil || !strings.Contains(out.String(), "1 comb(s) removed") {
				t.Fatalf("%v\n%s", err, out.String())
			}
		})
	}

	// gc alone, on a comb still at the commit that was ported.
	t.Run("gc_without_sync", func(t *testing.T) {
		repo, _, f, cfg, st := portedComb(t)
		commitFile(t, repo, "other.txt", "o\n")
		gitIn(t, repo, "cherry-pick", st.Bees["dev"].Branch)
		delete(st.Bees, "dev")
		var out strings.Builder
		if err := combGC(f, cfg, st, false, &out); err != nil || !strings.Contains(out.String(), "1 comb(s) removed") {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})
}

// Work main does not hold still blocks the sync and keeps the comb.
func TestUnportedCommitsStayUnmerged(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, repo, comb, branch string){
		"not_ported": func(t *testing.T, repo, comb, branch string) {
			commitFile(t, repo, "other.txt", "o\n")
		},
		"one_of_two_ported": func(t *testing.T, repo, comb, branch string) {
			gitIn(t, repo, "cherry-pick", branch)
			commitFile(t, comb, "more.txt", "more\n")
		},
		// The changes cancel out, so a merge into main adds nothing.
		"reverted_on_the_branch": func(t *testing.T, repo, comb, branch string) {
			gitIn(t, comb, "revert", "--no-edit", "HEAD")
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo, comb, f, cfg, st := portedComb(t)
			setup(t, repo, comb, st.Bees["dev"].Branch)
			head := gitOut(t, comb, "rev-parse", "HEAD")
			if err := combSync(f, st, "dev", io.Discard); err == nil || gitOut(t, comb, "rev-parse", "HEAD") != head {
				t.Fatalf("sync of unmerged work: %v", err)
			}
			delete(st.Bees, "dev")
			var out strings.Builder
			if err := combGC(f, cfg, st, true, &out); err != nil || !strings.Contains(out.String(), "1 kept") {
				t.Fatalf("%v\n%s", err, out.String())
			}
			if _, err := os.Stat(comb); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Issue #82: the queen fast-forwards main to the bee's commit before the
// keeper looks. The commit is still the cell's.
func TestCellDoneWhenMainAlreadyHasTheCommit(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name  string
		bee   int    // commits the bee makes
		after string // what happens to main and the comb after the fast-forward
	}{
		{"one commit", 1, ""},
		{"main moves on", 1, "queen_commit"},
		{"bee brings that main in", 1, "bee_ff"},
		{"two commits", 2, ""},
		{"made by git am", 1, "am"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo, comb, f, cfg, st := portedComb(t)
			gitIn(t, comb, "reset", "-q", "--hard", "main")
			st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellTodo}}
			f.status["p-dev"] = "idle"
			Tick(f, cfg, st, now)
			cell := st.Cells[0]
			if cell.Status != CellRunning {
				t.Fatalf("not dispatched: %s %q", cell.Status, cell.Note)
			}
			var own []string
			for _, file := range []string{"a.txt", "b.txt"}[:c.bee] {
				if c.after != "am" {
					own = append([]string{commitFile(t, comb, file, file)}, own...)
					continue
				}
				gitIn(t, repo, "checkout", "-q", "-b", "patch")
				commitFile(t, repo, file, file)
				patch := gitOut(t, repo, "format-patch", "-1", "-o", t.TempDir())
				gitIn(t, repo, "checkout", "-q", "main")
				gitIn(t, comb, "am", "-q", patch)
				own = append([]string{gitOut(t, comb, "rev-parse", "--short", "HEAD")}, own...)
			}
			gitIn(t, repo, "merge", "-q", "--ff-only", st.Bees["dev"].Branch)
			if c.after == "queen_commit" || c.after == "bee_ff" {
				commitFile(t, repo, "queen.txt", "q\n")
			}
			if c.after == "bee_ff" {
				gitIn(t, comb, "merge", "-q", "--ff-only", "main")
			}
			cell.SawWorking = true
			Tick(f, cfg, st, now.Add(time.Minute))
			if want := strings.Join(own, " "); cell.Status != CellDone || cell.Commit != want || cell.Nudges != 0 {
				t.Fatalf("status=%s commit=%q want %q nudges=%d note=%q", cell.Status, cell.Commit, want, cell.Nudges, cell.Note)
			}
		})
	}
}
