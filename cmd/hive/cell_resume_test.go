package main

import (
	"strings"
	"testing"
	"time"
)

func resumeFixture() (*fakeHost, *Config, *State, time.Time) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "working"
	ten := 10
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{CellTimeoutMin: &ten}}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev", Branch: "hive/dev"},
		},
		Cells: []*Cell{{ID: 1, Title: "work", Bee: "dev", Status: CellRunning, Base: "base111", Dispatched: t0}},
	}
	return f, cfg, st, t0
}

func TestCellResume(t *testing.T) {
	t.Run("timed_out_cell_runs_again_with_a_fresh_clock", func(t *testing.T) {
		f, cfg, st, t0 := resumeFixture()
		c := st.Cells[0]
		c.Status, c.Note, c.TimeoutWarned, c.Nudges = CellBlocked, "cell timed out after 10m (bee stalled)", true, 2
		c.StallWarned, c.LastScreen, c.LastScreenAt = true, "same", t0

		now := t0.Add(40 * time.Minute)
		bee, was, err := resumeCell(f, st, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		if bee != "dev" || !strings.Contains(was, "timed out") {
			t.Fatalf("got bee=%q was=%q", bee, was)
		}
		if c.Status != CellRunning || c.Note != "" || c.Nudges != 0 || c.StallWarned || c.TimeoutWarned || !c.Dispatched.Equal(now) || !c.SawWorking {
			t.Fatalf("resume did not reset the cell: %+v", c)
		}
		if evs := Tick(f, cfg, st, now.Add(3*time.Second)); len(evs) != 0 || c.Status != CellRunning {
			t.Fatalf("timeout re-fired right after resume: status=%s evs=%+v", c.Status, evs)
		}
	})

	t.Run("push_detected_does_not_refire_for_the_same_move", func(t *testing.T) {
		f, cfg, st, t0 := resumeFixture()
		c := st.Cells[0]
		c.RemoteRefs = map[string]string{"refs/remotes/origin/hive/dev": "aaa111"}
		c.RemoteRefsCaptured = true
		f.gitOut["symbolic-ref --short -q HEAD"] = "hive/dev"
		f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = "refs/remotes/origin/hive/dev bbb222"

		Tick(f, cfg, st, t0.Add(time.Minute))
		if c.Status != CellBlocked || !strings.Contains(c.Note, "push detected") {
			t.Fatalf("setup: expected push block, got status=%s note=%q", c.Status, c.Note)
		}
		if _, _, err := resumeCell(f, st, 1, t0.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if c.RemoteRefs["refs/remotes/origin/hive/dev"] != "bbb222" {
			t.Fatalf("resume must take a new push snapshot, got %v", c.RemoteRefs)
		}
		if evs := Tick(f, cfg, st, t0.Add(2*time.Minute+3*time.Second)); len(evs) != 0 || c.Status != CellRunning {
			t.Fatalf("push guard re-fired: status=%s evs=%+v", c.Status, evs)
		}
		// A new push by the bee still blocks.
		f.gitOut["for-each-ref --format=%(refname) %(objectname) refs/remotes"] = "refs/remotes/origin/hive/dev ccc333"
		Tick(f, cfg, st, t0.Add(3*time.Minute))
		if c.Status != CellBlocked {
			t.Fatalf("a new push after resume must block again, got %s", c.Status)
		}
	})

	t.Run("never_dispatched_goes_back_to_todo", func(t *testing.T) {
		f, _, st, _ := resumeFixture()
		c := st.Cells[0]
		c.Status, c.Note, c.Dispatched = CellBlocked, "cannot read HEAD: boom", time.Time{}
		if _, _, err := resumeCell(f, st, 1, time.Now()); err != nil {
			t.Fatal(err)
		}
		if c.Status != CellTodo || c.Note != "" {
			t.Fatalf("got status=%s note=%q", c.Status, c.Note)
		}
	})

	refusals := []struct {
		name  string
		setup func(f *fakeHost, st *State)
		want  string
	}{
		{"not_blocked", func(f *fakeHost, st *State) { st.Cells[0].Status = CellRunning }, "is running, not blocked"},
		{"done", func(f *fakeHost, st *State) { st.Cells[0].Status = CellDone }, "is done, not blocked"},
		{"bee_dead", func(f *fakeHost, st *State) { delete(f.status, "p-dev") }, "is dead"},
		{"bee_gone", func(f *fakeHost, st *State) { delete(st.Bees, "dev") }, "is not running"},
		{"bee_exhausted", func(f *fakeHost, st *State) {
			st.Bees["dev"].Exhausted, st.Bees["dev"].ExhaustedNote = true, "out of quota"
		}, "hive revive dev"},
		{"bee_busy", func(f *fakeHost, st *State) {
			st.Cells = append(st.Cells, &Cell{ID: 2, Bee: "dev", Status: CellRunning})
		}, "already runs cell #2"},
		{"missing", func(f *fakeHost, st *State) { st.Cells = nil }, "not found"},
	}
	for _, r := range refusals {
		t.Run("refuses_"+r.name, func(t *testing.T) {
			f, _, st, _ := resumeFixture()
			st.Cells[0].Status, st.Cells[0].Note = CellBlocked, "why"
			r.setup(f, st)
			_, _, err := resumeCell(f, st, 1, time.Now())
			if err == nil || !strings.Contains(err.Error(), r.want) {
				t.Fatalf("want error containing %q, got %v", r.want, err)
			}
			if c := st.cell(1); c != nil && c.Status == CellBlocked && c.Note != "why" {
				t.Fatalf("refused resume changed the cell: %+v", c)
			}
		})
	}
}

func TestPerCellTimeout(t *testing.T) {
	f, cfg, st, t0 := resumeFixture()
	c := st.Cells[0]
	c.TimeoutMin = 2 // overrides guards.cell_timeout_min (10)

	evs := Tick(f, cfg, st, t0.Add(100*time.Second))
	if len(evs) != 1 || evs[0].Type != "timeout_warning" || !strings.Contains(evs[0].Msg, "of 2m timeout") {
		t.Fatalf("expected 80%% notice of the 2m cell limit, got %+v", evs)
	}
	if Tick(f, cfg, st, t0.Add(5*time.Minute)); c.Status != CellRunning {
		t.Fatalf("working bee past the cell limit must keep running, got %s (%s)", c.Status, c.Note)
	}
	// The bee goes idle past the limit without a commit: blocked, no nudge.
	f.status["p-dev"] = "idle"
	f.gitOut["rev-list --count base111..HEAD"] = "0"
	f.gitOut["status --porcelain"] = ""
	f.gitOut["rev-parse --short HEAD"] = "base111"
	Tick(f, cfg, st, t0.Add(6*time.Minute))
	if c.Status != CellBlocked || !strings.Contains(c.Note, "cell timed out after 2m") || c.Nudges != 0 {
		t.Fatalf("expected timeout block without nudge, got status=%s note=%q nudges=%d", c.Status, c.Note, c.Nudges)
	}
}
