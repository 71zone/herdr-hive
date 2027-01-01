package main

import (
	"strings"
	"testing"
	"time"
)

func contextGateFixture(t *testing.T, harness string) (*fakeHost, *State, *Cell) {
	t.Helper()
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base111"
	f.gitOut["rev-list --count base111..HEAD"] = "1"
	f.gitOut["status --porcelain"] = ""
	f.gitOut["rev-parse --short HEAD"] = "abc1234"

	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp"}
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: harness, CWD: "/wt/dev"}
	c1 := &Cell{ID: 1, Title: "first cell", Bee: "dev", Status: CellRunning, Base: "base111", SawWorking: true, Dispatched: t0}
	st.Cells = []*Cell{c1}
	return f, st, c1
}

func TestContextGateMessageHintsAndOnceOnly(t *testing.T) {
	cases := []struct {
		name     string
		next     *Cell
		wantSub  string
		wantLack string
	}{
		{
			name:    "chain with after suggests compact",
			next:    &Cell{ID: 2, Title: "follow up", Bee: "dev", After: []int{1}, Status: CellTodo},
			wantSub: "suggest: hive compact dev",
		},
		{
			name:    "unrelated without after suggests reset",
			next:    &Cell{ID: 2, Title: "new work", Bee: "dev", Status: CellTodo},
			wantSub: "suggest: hive reset dev",
		},
		{
			name:     "no pending cell uses generic prompt",
			next:     nil,
			wantSub:  "Decide before its next cell: hive compact dev (related next cell), hive reset dev (new topic), or hive keep dev (leave context)",
			wantLack: "suggest:",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, st, c1 := contextGateFixture(t, "omp")
			if tc.next != nil {
				st.Cells = append(st.Cells, tc.next)
			}

			Tick(f, nil, st, t0.Add(time.Second))

			if c1.Status != CellDone {
				t.Fatalf("cell #1 status=%s, want done", c1.Status)
			}
			if st.Bees["dev"].ContextGate != "pending" {
				t.Fatalf("context_gate=%q, want pending", st.Bees["dev"].ContextGate)
			}
			if qp := f.promptsTo("p-queen"); len(qp) != 0 {
				t.Fatalf("queen woken inside the digest window: %v", qp)
			}
			// Past guards.digest_s the done and gate notices go as one digest.
			Tick(f, nil, st, t0.Add(21*time.Second))
			qp := f.promptsTo("p-queen")
			if len(qp) != 1 || !strings.Contains(qp[0], "cell #1 done") {
				t.Fatalf("expected one digest with done + gate to queen, got %d: %v", len(qp), qp)
			}
			if !strings.Contains(qp[0], tc.wantSub) {
				t.Fatalf("digest %q missing %q", qp[0], tc.wantSub)
			}
			if tc.wantLack != "" && strings.Contains(qp[0], tc.wantLack) {
				t.Fatalf("digest %q unexpectedly contained %q", qp[0], tc.wantLack)
			}

			// Later ticks must neither dispatch cell #2 nor repeat the gate message.
			Tick(f, nil, st, t0.Add(42*time.Second))
			Tick(f, nil, st, t0.Add(63*time.Second))
			if tc.next != nil && tc.next.Status != CellTodo {
				t.Fatalf("gated bee dispatched cell #2: %+v", tc.next)
			}
			if got := len(f.promptsTo("p-queen")); got != 1 {
				t.Fatalf("gate prompt repeated on later ticks: %d prompts", got)
			}
		})
	}
}

func TestContextGateLateCellStillWaitsAndCommandsClear(t *testing.T) {
	modes := []struct {
		mode    string
		harness string
		wantCmd string
	}{
		{"compact", "omp", "/compact"},
		{"compact", "agy", "/compact"},
		{"reset", "omp", "/new"},
		{"reset", "agy", "/clear"},
		{"keep", "omp", ""},
	}
	for _, m := range modes {
		t.Run(m.mode+"_"+m.harness, func(t *testing.T) {
			f, st, _ := contextGateFixture(t, m.harness)
			Tick(f, nil, st, t0.Add(time.Second))

			if got := beeState(f, nil, st, st.Bees["dev"]); got != "gated" {
				t.Fatalf("beeState=%q, want gated", got)
			}

			// A cell added after completion still waits for the gate decision.
			c2 := &Cell{ID: 2, Title: "later cell", Bee: "dev", Status: CellTodo}
			st.Cells = append(st.Cells, c2)
			Tick(f, nil, st, t0.Add(2*time.Second))
			if c2.Status != CellTodo {
				t.Fatalf("late cell dispatched while gated: %+v", c2)
			}

			if _, err := contextGateAct(f, nil, st, "dev", m.mode); err != nil {
				t.Fatalf("contextGateAct(%s): %v", m.mode, err)
			}
			if st.Bees["dev"].ContextGate != "" {
				t.Fatalf("context_gate not cleared: %q", st.Bees["dev"].ContextGate)
			}
			dp := f.promptsTo("p-dev")
			if m.wantCmd == "" {
				if len(dp) != 0 {
					t.Fatalf("keep should not prompt bee, got %v", dp)
				}
			} else if len(dp) != 1 || dp[0] != m.wantCmd {
				t.Fatalf("prompts to dev=%v, want [%q]", dp, m.wantCmd)
			}

			// Next tick dispatches cell #2.
			Tick(f, nil, st, t0.Add(3*time.Second))
			if c2.Status != CellRunning {
				t.Fatalf("cell #2 not dispatched after clearing gate: %+v", c2)
			}
		})
	}
}

func TestContextGateCommandsRefuseBusyOrWorkingBee(t *testing.T) {
	f, st, c1 := contextGateFixture(t, "omp")
	// Running cell refuses.
	for _, mode := range []string{"compact", "reset", "keep"} {
		if _, err := contextGateAct(f, nil, st, "dev", mode); err == nil {
			t.Fatalf("%s should fail while a cell is running", mode)
		}
	}
	// Working agent status refuses.
	c1.Status = CellDone
	f.status["p-dev"] = "working"
	for _, mode := range []string{"compact", "reset", "keep"} {
		if _, err := contextGateAct(f, nil, st, "dev", mode); err == nil {
			t.Fatalf("%s should fail while bee is working", mode)
		}
	}
}

// Issue #52: hive keep on a gated bee that still reads working (as right
// after its cell) neither waits nor fails: the keeper clears the gate at the
// bee's first idle tick, and only then the next cell starts. compact and
// reset still need the pane idle.
func TestKeepWhileWorkingIsQueuedForIdle(t *testing.T) {
	f, st, _ := contextGateFixture(t, "omp")
	Tick(f, nil, st, t0.Add(time.Second))
	c2 := &Cell{ID: 2, Title: "next", Bee: "dev", Status: CellTodo}
	st.Cells = append(st.Cells, c2)
	f.status["p-dev"] = "working"
	for _, mode := range []string{"compact", "reset"} {
		if _, queued, err := gateCommand(f, nil, st, "dev", mode); err == nil || queued || !strings.Contains(err.Error(), "run `hive "+mode+" dev` again once it is idle") {
			t.Fatalf("%s on a working bee: queued %v err %v", mode, queued, err)
		}
	}
	note, queued, err := gateCommand(f, nil, st, "dev", "keep")
	if err != nil || !queued || !strings.Contains(note, "bee reads working") {
		t.Fatalf("keep: note %q queued %v err %v", note, queued, err)
	}
	if w := st.Bees["dev"]; w.ContextGate != gatePending || w.ContextPolicy != "keep" {
		t.Fatalf("gate %q policy %q", w.ContextGate, w.ContextPolicy)
	}
	Tick(f, nil, st, t0.Add(2*time.Second))
	if c2.Status != CellTodo || st.Bees["dev"].ContextGate != gatePending {
		t.Fatalf("cell started while the bee works: %s gate %q", c2.Status, st.Bees["dev"].ContextGate)
	}
	f.status["p-dev"] = "idle"
	evs := Tick(f, nil, st, t0.Add(3*time.Second))
	if st.Bees["dev"].ContextGate != "" || c2.Status != CellRunning {
		t.Fatalf("gate %q cell %s events %v", st.Bees["dev"].ContextGate, c2.Status, evTypes(evs))
	}
	if len(f.promptsTo("p-dev")) != 1 { // the cell prompt only: keep sends nothing
		t.Fatalf("prompts to dev %v", f.promptsTo("p-dev"))
	}

	// With the bee idle, keep clears the gate at once.
	f2, st2, _ := contextGateFixture(t, "omp")
	Tick(f2, nil, st2, t0.Add(time.Second))
	if _, queued, err := gateCommand(f2, nil, st2, "dev", "keep"); err != nil || queued || st2.Bees["dev"].ContextGate != "" {
		t.Fatalf("idle keep: queued %v err %v gate %q", queued, err, st2.Bees["dev"].ContextGate)
	}
}

func TestContextGateDisabledSkipsGate(t *testing.T) {
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\ncontext_gate: false\nqueen: {harness: omp}\nguards: {digest_s: 0}\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ContextGateEnabled() {
		t.Fatal("expected ContextGateEnabled() == false")
	}
	f, st, c1 := contextGateFixture(t, "omp")
	c2 := &Cell{ID: 2, Title: "next cell", Bee: "dev", Status: CellTodo}
	st.Cells = append(st.Cells, c2)

	Tick(f, cfg, st, t0.Add(time.Second))
	if c1.Status != CellDone || st.Bees["dev"].ContextGate != "" {
		t.Fatalf("gate should not be set when context_gate: false (cell=%+v gate=%q)", c1, st.Bees["dev"].ContextGate)
	}
	if got := len(f.promptsTo("p-queen")); got != 1 {
		t.Fatalf("expected only done prompt to queen, got %d", got)
	}
	Tick(f, cfg, st, t0.Add(2*time.Second))
	if c2.Status != CellRunning {
		t.Fatalf("cell #2 should dispatch immediately when gate is off: %+v", c2)
	}
}

// Issue 83: a todo cell held by the context gate says so in the cell list,
// and hive rm drops the undecided gate with the bee: a respawned bee takes
// its next cell.
func TestContextGateShownAndDroppedByRm(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	f, st := newFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "rev")
	if err != nil {
		t.Fatal(err)
	}
	f.gitOut["rev-parse HEAD"] = "abc"
	if err := w.gateTransition(gatePending); err != nil {
		t.Fatal(err)
	}
	c := &Cell{ID: 1, Title: "next", Bee: "rev", Status: CellTodo}
	st.Cells = []*Cell{c}
	Tick(f, cfg, st, t0)
	list := func() string {
		return captureStdout(t, func() { printCells(st, st.Cells, liveCellBees(f, cfg, st)) })
	}
	if out := list(); c.Status != CellTodo || !strings.Contains(out, "[waiting: context gate, run hive compact|reset|keep rev]") {
		t.Fatalf("cell %s:\n%s", c.Status, out)
	}
	w.ContextPolicy = "reset"
	if out := list(); !strings.Contains(out, "[waiting: context gate, the keeper runs reset once rev is idle]") {
		t.Fatalf("policy:\n%s", out)
	}
	// With a gate note (rogue_commit) the keeper does not run the policy.
	w.ContextGateNote = "rogue_commit: abc"
	if out := list(); !strings.Contains(out, "[waiting: context gate, run hive compact|reset|keep rev]") {
		t.Fatalf("policy with a gate note:\n%s", out)
	}
	w.ContextGateNote = ""

	if err := removeBee(f, cfg, st, w, false, false); err != nil {
		t.Fatal(err)
	}
	if out := list(); strings.Contains(out, "context gate") {
		t.Fatalf("gate outlived hive rm:\n%s", out)
	}
	delete(f.status, w.Agent) // the closed tab took the agent with it
	if _, started, err := Spawn(f, cfg, st, "rev"); err != nil || !started {
		t.Fatalf("respawn: %v started=%v", err, started)
	}
	Tick(f, cfg, st, t0.Add(time.Second))
	if c.Status != CellRunning {
		t.Fatalf("cell not dispatched after rm and spawn: %s %s", c.Status, c.Note)
	}
}
