package main

import (
	"strings"
	"testing"
	"time"
)

// A running or blocked cell reaches the new session of a bee that was removed
// and spawned again, or reset: the keeper sends its text once (issue 85).
func TestNewSessionGetsTheCellAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		// lose gives the bee of cell #1 a new session.
		lose func(t *testing.T, f *fakeHost, cfg *Config, st *State, tick func())
	}{
		{"rm and spawn before a keeper pass", func(t *testing.T, f *fakeHost, cfg *Config, st *State, _ func()) {
			respawn(t, f, cfg, st, func() {})
		}},
		{"resume before the keeper pass", func(t *testing.T, f *fakeHost, cfg *Config, st *State, _ func()) {
			respawn(t, f, cfg, st, func() {})
			if _, _, err := resumeCell(f, st, 1, time.Now()); err != nil {
				t.Fatal(err)
			}
		}},
		{"blocked as gone, then spawn and resume", func(t *testing.T, f *fakeHost, cfg *Config, st *State, tick func()) {
			respawn(t, f, cfg, st, tick)
			if st.cell(1).Status != CellBlocked {
				t.Fatalf("status %s", st.cell(1).Status)
			}
			if _, _, err := resumeCell(f, st, 1, time.Now()); err != nil {
				t.Fatal(err)
			}
		}},
		{"blocked, then reset and resume", func(t *testing.T, f *fakeHost, cfg *Config, st *State, _ func()) {
			if err := st.cell(1).transition(CellBlocked); err != nil {
				t.Fatal(err)
			}
			if _, err := contextGateAct(f, cfg, st, "rev", "reset"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := resumeCell(f, st, 1, time.Now()); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cfg, st, tick := sessionCell(t)
			tc.lose(t, f, cfg, st, tick)
			f.prompts = nil
			tick()
			tick()
			var got []string
			for _, p := range f.prompts {
				if p.agent == "p-rev" {
					got = append(got, p.text)
				}
			}
			if len(got) != 1 || !strings.Contains(got[0], "[hive cell #1] audit") || !strings.Contains(got[0], "read every doc") {
				t.Fatalf("prompts to the new session: %q", got)
			}
			if c := st.cell(1); c.Status != CellRunning || c.Nudges != 0 {
				t.Fatalf("status %s nudges %d", c.Status, c.Nudges)
			}
		})
	}
}

// Resume of a cell whose bee kept its session sends nothing: the bee has the
// text, and the keeper only watches it again.
func TestResumeSameSessionSendsNoCellText(t *testing.T) {
	f, _, st, tick := sessionCell(t)
	if err := st.cell(1).transition(CellBlocked); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resumeCell(f, st, 1, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resumeCell(f, st, 1, time.Now()); err == nil {
		t.Fatal("resume of a running cell on the same session must fail")
	}
	f.prompts = nil
	f.status["p-rev"] = "working"
	tick()
	f.status["p-rev"] = "idle"
	tick()
	for _, p := range f.prompts {
		if strings.Contains(p.text, "[hive cell #1]") {
			t.Fatalf("resent: %q", p.text)
		}
	}
}

// sessionCell spawns bee rev and dispatches cell #1 to it. tick runs one
// keeper pass, ten seconds after the one before it.
func sessionCell(t *testing.T) (*fakeHost, *Config, *State, func()) {
	t.Helper()
	cfg := testCfg(t)
	f, st := newFake(), newState("p")
	f.dirOut[cfg.Repo+"|rev-parse HEAD"] = "base"
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
	st.Cells = []*Cell{{ID: 1, Title: "audit", Spec: "read every doc", Bee: "rev", Status: CellTodo, NoCommit: true}}
	now := time.Now()
	tick := func() {
		now = now.Add(10 * time.Second)
		Tick(f, cfg, st, now)
	}
	tick()
	if st.cell(1).Status != CellRunning {
		t.Fatalf("not dispatched: %+v", st.cell(1))
	}
	f.status["p-rev"] = "working"
	tick()
	f.status["p-rev"] = "idle"
	return f, cfg, st, tick
}

// respawn is hive rm rev, whileGone, hive spawn rev.
func respawn(t *testing.T, f *fakeHost, cfg *Config, st *State, whileGone func()) {
	t.Helper()
	if err := removeBee(f, cfg, st, st.Bees["rev"], false, false); err != nil {
		t.Fatal(err)
	}
	delete(f.status, "p-rev")
	whileGone()
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
}
