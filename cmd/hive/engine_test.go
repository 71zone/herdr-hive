package main

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// fixture: queen + implementer, one cell for implementer.
func fixture() (*fakeHost, *State, *Cell) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-implementer"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base111"
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
	st.Bees["implementer"] = &Bee{Bee: "implementer", Agent: "p-implementer", CWD: "/wt"}
	t := &Cell{ID: 1, Title: "add login", Bee: "implementer", Status: CellTodo}
	st.Cells = []*Cell{t}
	st.NextCellID = 2
	return f, st, t
}

func gitState(f *fakeHost, commits, head, porcelain string) {
	f.gitOut["rev-list --count base111..HEAD"] = commits
	f.gitOut["rev-parse --short HEAD"] = head
	f.gitOut["status --porcelain"] = porcelain
}

// run dispatches the cell and moves the clock past the "agent started" grace.
func running(t *testing.T, f *fakeHost, st *State, cell *Cell) {
	t.Helper()
	Tick(f, nil, st, t0)
	if cell.Status != CellRunning || cell.Base != "base111" {
		t.Fatalf("not dispatched: %+v", cell)
	}
}

func TestDispatchWaitsForDependencies(t *testing.T) {
	f, st, t1 := fixture()
	t2 := &Cell{ID: 2, Title: "style it", Bee: "implementer", After: []int{1}, Status: CellTodo}
	st.Cells = append(st.Cells, t2)
	Tick(f, nil, st, t0)
	if t1.Status != CellRunning || t2.Status != CellTodo {
		t.Fatalf("t1=%s t2=%s, want running/todo", t1.Status, t2.Status)
	}
	if got := f.promptsTo("p-implementer"); len(got) != 1 || !strings.Contains(got[0], "[hive cell #1] add login") {
		t.Fatalf("prompts: %q", got)
	}
}

func TestOneCellPerBeeAtATime(t *testing.T) {
	f, st, t1 := fixture()
	t2 := &Cell{ID: 2, Title: "other", Bee: "implementer", Status: CellTodo}
	st.Cells = append(st.Cells, t2)
	running(t, f, st, t1)
	f.status["p-implementer"] = "idle" // even if the agent looks idle
	Tick(f, nil, st, t0.Add(time.Second))
	if t2.Status != CellTodo {
		t.Fatalf("second cell dispatched while first runs: %s", t2.Status)
	}
}

func TestNoDispatchToBusyAgent(t *testing.T) {
	f, st, cell := fixture()
	f.status["p-implementer"] = "working"
	Tick(f, nil, st, t0)
	if cell.Status != CellTodo || len(f.prompts) != 0 {
		t.Fatalf("dispatched to a working agent: %+v", cell)
	}
}

func TestDoneNotifiesQueen(t *testing.T) {
	f, st, cell := fixture()
	running(t, f, st, cell)
	f.status["p-implementer"] = "working"
	Tick(f, nil, st, t0.Add(time.Second))
	f.status["p-implementer"] = "idle"
	gitState(f, "1", "abc1234", "")
	evs := Tick(f, nil, st, t0.Add(2*time.Second))
	if cell.Status != CellDone || cell.Commit != "abc1234" {
		t.Fatalf("cell: %+v", cell)
	}
	if len(evs) != 2 || evs[0].Type != "done" || evs[1].Type != "gate_pending" {
		t.Fatalf("events: %+v", evs)
	}
	Tick(f, nil, st, t0.Add(22*time.Second)) // guards.digest_s (20) after the done
	got := f.promptsTo("p-queen")
	if len(got) != 1 || !strings.Contains(got[0], "[hive] digest: 2 notices (1 done, 1 gate)") || !strings.Contains(got[0], "cell #1 done") || !strings.Contains(got[0], "abc1234") || !strings.Contains(got[0], "hive compact implementer") {
		t.Fatalf("queen prompts: %q", got)
	}
}

func TestIdleBeforeWorkingIsNotFinished(t *testing.T) {
	f, st, cell := fixture()
	running(t, f, st, cell)
	gitState(f, "0", "base111", "")
	Tick(f, nil, st, t0.Add(5*time.Second)) // still idle: turn has not started
	if cell.Status != CellRunning || cell.Nudges != 0 {
		t.Fatalf("judged too early: %+v", cell)
	}
	Tick(f, nil, st, t0.Add(startGrace+time.Second)) // never started: now it counts
	if cell.Nudges != 1 {
		t.Fatalf("expected a nudge after the grace period: %+v", cell)
	}
}

func TestNudgeCases(t *testing.T) {
	cases := []struct {
		name, commits, porcelain, want string
	}{
		{"no commit", "0", "", "No commit was made"},
		{"two commits", "2", "", "Squash only your own commits into one"},
		{"dirty tree", "1", " M a.go", "uncommitted changes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, st, cell := fixture()
			running(t, f, st, cell)
			f.status["p-implementer"] = "working"
			Tick(f, nil, st, t0.Add(time.Second))
			f.status["p-implementer"] = "idle"
			gitState(f, c.commits, "abc1234", c.porcelain)
			Tick(f, nil, st, t0.Add(2*time.Second))
			if cell.Status != CellRunning || cell.Nudges != 1 || cell.SawWorking {
				t.Fatalf("cell after nudge: %+v", cell)
			}
			got := f.promptsTo("p-implementer")
			if last := got[len(got)-1]; !strings.Contains(last, c.want) {
				t.Fatalf("nudge %q lacks %q", last, c.want)
			}
		})
	}
}

func TestBlockedAfterTwoReminders(t *testing.T) {
	f, st, cell := fixture()
	gitState(f, "0", "base111", "")
	running(t, f, st, cell)
	now := t0
	for round := 0; round < maxNudges+1; round++ {
		f.status["p-implementer"] = "working"
		now = now.Add(time.Second)
		Tick(f, nil, st, now)
		f.status["p-implementer"] = "idle"
		now = now.Add(time.Second)
		Tick(f, nil, st, now)
	}
	if cell.Status != CellBlocked || !strings.Contains(cell.Note, "after 2 reminders") {
		t.Fatalf("cell: %+v", cell)
	}
	got := f.promptsTo("p-queen")
	if len(got) != 1 || !strings.Contains(got[0], "blocked") {
		t.Fatalf("queen prompts: %q", got)
	}
}

func TestAgentGoneBlocksCell(t *testing.T) {
	f, st, cell := fixture()
	running(t, f, st, cell)
	delete(f.status, "p-implementer")
	Tick(f, nil, st, t0.Add(time.Second))
	if cell.Status != CellBlocked || !strings.Contains(cell.Note, "gone") {
		t.Fatalf("cell: %+v", cell)
	}
}

func TestAgentWaitingOnApprovalStaysRunning(t *testing.T) {
	f, st, cell := fixture()
	running(t, f, st, cell)
	f.status["p-implementer"] = "blocked"
	Tick(f, nil, st, t0.Add(time.Minute))
	if cell.Status != CellRunning {
		t.Fatalf("cell: %+v", cell)
	}
}

func TestPromptFailureRetriesNextTick(t *testing.T) {
	f, st, cell := fixture()
	f.promptErr = errBoom
	Tick(f, nil, st, t0)
	if cell.Status != CellTodo {
		t.Fatalf("cell moved despite failed prompt: %+v", cell)
	}
	f.promptErr = nil
	Tick(f, nil, st, t0.Add(time.Second))
	if cell.Status != CellRunning {
		t.Fatalf("cell not dispatched on retry: %+v", cell)
	}
}
