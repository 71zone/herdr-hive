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
			qp := f.promptsTo("p-queen")
			if len(qp) != 2 {
				t.Fatalf("expected done + gate prompts to queen, got %d: %v", len(qp), qp)
			}
			if !strings.Contains(qp[1], tc.wantSub) {
				t.Fatalf("gate prompt %q missing %q", qp[1], tc.wantSub)
			}
			if tc.wantLack != "" && strings.Contains(qp[1], tc.wantLack) {
				t.Fatalf("gate prompt %q unexpectedly contained %q", qp[1], tc.wantLack)
			}

			// Later ticks must neither dispatch cell #2 nor repeat the gate message.
			Tick(f, nil, st, t0.Add(2*time.Second))
			Tick(f, nil, st, t0.Add(3*time.Second))
			if tc.next != nil && tc.next.Status != CellTodo {
				t.Fatalf("gated bee dispatched cell #2: %+v", tc.next)
			}
			if got := len(f.promptsTo("p-queen")); got != 2 {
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

func TestContextGateDisabledSkipsGate(t *testing.T) {
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\ncontext_gate: false\nqueen: {harness: omp}\n")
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
