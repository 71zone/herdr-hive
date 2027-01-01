package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// startVerify runs one tick on a cell with one commit, so its verify starts.
func startVerify(t *testing.T, cmd string) (string, *hybridHost, *Config, *State) {
	t.Helper()
	dir := initTempRepo(t)
	base := gitBase(t, dir)
	gitCommitFile(t, dir, "a.txt", []byte("a\n"), "feat: a")
	fh := newFake()
	fh.status["testproj-dev"] = "idle"
	h := &hybridHost{fakeHost: fh}
	cfg := defaultTestConfig(dir)
	cfg.Guards.Verify = cmd
	st := &State{
		Project: "testproj",
		Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
		Cells:   []*Cell{{ID: 1, Title: "a", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true, Deny: []string{"secret.txt"}}},
	}
	Tick(h, cfg, st, time.Now())
	if st.Cells[0].VerifyStatus != "running" {
		t.Fatalf("verify did not start: %+v", st.Cells[0])
	}
	return dir, h, cfg, st
}

func TestVerifyDoesNotPassAHeadItNeverSaw(t *testing.T) {
	// A second commit during verify breaks the guards and the one-commit rule.
	t.Run("second_commit", func(t *testing.T) {
		dir, h, cfg, st := startVerify(t, "true")
		gitCommitFile(t, dir, "secret.txt", []byte("x\n"), "feat: b")
		waitVerifyTick(t, h, cfg, st, time.Now())
		c := st.Cells[0]
		if c.Status != CellRunning || c.Commit != "" {
			t.Fatalf("cell passed on the old HEAD: status=%s commit=%q", c.Status, c.Commit)
		}
		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" || !strings.Contains(c.Note, "2 commits") {
			t.Fatalf("the new HEAD was not checked: %+v note=%q", evs, c.Note)
		}
	})

	// An amended commit is guarded and verified again.
	for name, file := range map[string]string{"amend_denied": "secret.txt", "amend_ok": "b.txt"} {
		t.Run(name, func(t *testing.T) {
			dir, h, cfg, st := startVerify(t, "true")
			gitCommitFile(t, dir, file, []byte("x\n"), "feat: b")
			for _, args := range [][]string{{"reset", "--soft", "HEAD~2"}, {"commit", "-m", "feat: ab"}} {
				if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			head, err := h.Git(dir, "rev-parse", "--short", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			waitVerifyTick(t, h, cfg, st, time.Now())
			c := st.Cells[0]
			if c.Status != CellRunning {
				t.Fatalf("cell passed on the old HEAD: status=%s commit=%q", c.Status, c.Commit)
			}
			Tick(h, cfg, st, time.Now())
			if file == "secret.txt" {
				if c.Nudges != 1 || !strings.Contains(c.Note, "secret.txt") {
					t.Fatalf("the new HEAD was not guarded: %+v", c)
				}
				return
			}
			waitVerifyTick(t, h, cfg, st, time.Now())
			if c.Status != CellDone || c.Commit != head {
				t.Fatalf("status=%s commit=%q, want done at %s", c.Status, c.Commit, head)
			}
		})
	}

	// verify: removed from hive.yaml while it ran.
	t.Run("verify_removed", func(t *testing.T) {
		dir, h, cfg, st := startVerify(t, "true")
		gitCommitFile(t, dir, "secret.txt", []byte("x\n"), "feat: b")
		cfg.Guards.Verify = ""
		Tick(h, cfg, st, time.Now())
		if c := st.Cells[0]; c.Status != CellRunning {
			t.Fatalf("cell passed on the old HEAD: status=%s commit=%q", c.Status, c.Commit)
		}
	})

	// Files the verify command writes are not a move of HEAD.
	t.Run("verify_writes_files", func(t *testing.T) {
		_, h, cfg, st := startVerify(t, "echo x > coverage.out")
		waitVerifyTick(t, h, cfg, st, time.Now())
		if c := st.Cells[0]; c.Status != CellDone {
			t.Fatalf("status=%s note=%q, want done", c.Status, c.Note)
		}
	})
}

func TestResumeDropsTheOldVerify(t *testing.T) {
	_, h, _, st := startVerify(t, "true")
	c := st.Cells[0]
	if err := c.transition(CellBlocked); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resumeCell(h, st, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c.VerifyStatus != "" || !c.VerifyStarted.IsZero() || c.Commit != "" {
		t.Fatalf("old verify survived resume: status=%q commit=%q", c.VerifyStatus, c.Commit)
	}
}
