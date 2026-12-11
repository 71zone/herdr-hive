package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	fn()
	_ = w.Close()
	b, _ := io.ReadAll(r)
	_ = r.Close()
	return string(b)
}

func eventTypes(evs []Event) []string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Type)
	}
	return out
}

// A context policy (cell --context over bees.<bee>.context) is applied by the
// keeper once the bee is idle: the harness command goes to the bee, the queen
// gets no gate prompt, and the next cell dispatches.
func TestContextPolicyAppliedWithoutPrompt(t *testing.T) {
	cases := []struct {
		name     string
		gate     string // context_gate line
		bee      string // bees.dev.context
		cell     string // --context of cell #1
		wantCmd  string // command sent to the bee; "" = none (keep)
		wantType string
		wantFrom string
	}{
		{name: "bee compact", bee: "compact", wantCmd: "/compact", wantType: "gate_compact", wantFrom: "bees.dev.context"},
		{name: "cell reset overrides bee keep", bee: "keep", cell: "reset", wantCmd: "/new", wantType: "gate_reset", wantFrom: "cell #1"},
		{name: "cell keep", cell: "keep", wantType: "gate_keep", wantFrom: "cell #1"},
		{name: "policy applies with context_gate off", gate: "context_gate: false\n", bee: "compact", wantCmd: "/compact", wantType: "gate_compact", wantFrom: "bees.dev.context"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := "version: 1\nproject: p\nrepo: /r\n" + tc.gate + "queen: {harness: omp}\nbees:\n  dev:\n    harness: omp\n"
			if tc.bee != "" {
				body += "    context: " + tc.bee + "\n"
			}
			cfg, err := load(t, body)
			if err != nil {
				t.Fatal(err)
			}
			f, st, c1 := contextGateFixture(t, "omp")
			c1.Context = tc.cell
			c2 := &Cell{ID: 2, Title: "next cell", Bee: "dev", After: []int{1}, Status: CellTodo}
			st.Cells = append(st.Cells, c2)
			st.Bees["dev"].Branch = "hive/dev-20260101-000000"

			evs := Tick(f, cfg, st, t0.Add(time.Second))
			w := st.Bees["dev"]
			if c1.Status != CellDone || w.ContextGate != gatePending || w.ContextPolicy == "" {
				t.Fatalf("after done: cell=%s gate=%q policy=%q", c1.Status, w.ContextGate, w.ContextPolicy)
			}
			if c1.Branch != "hive/dev-20260101-000000" {
				t.Fatalf("done cell branch=%q", c1.Branch)
			}
			var pending string
			for _, e := range evs {
				if e.Type == "gate_pending" {
					pending = e.Msg
				}
			}
			if !strings.Contains(pending, tc.wantFrom) {
				t.Fatalf("gate_pending msg %q does not name %q", pending, tc.wantFrom)
			}
			f.status["p-dev"] = "working" // still settling after done
			Tick(f, cfg, st, t0.Add(2*time.Second))
			if w.ContextGate != gatePending || c2.Status != CellTodo || len(f.promptsTo("p-dev")) != 0 {
				t.Fatalf("policy ran on a working bee: gate=%q cell2=%s prompts=%v", w.ContextGate, c2.Status, f.promptsTo("p-dev"))
			}

			f.status["p-dev"] = "idle"
			evs = Tick(f, cfg, st, t0.Add(3*time.Second))
			if !slices.Contains(eventTypes(evs), tc.wantType) {
				t.Fatalf("events %v lack %s", eventTypes(evs), tc.wantType)
			}
			if w.ContextGate != "" || w.ContextPolicy != "" {
				t.Fatalf("gate not cleared: gate=%q policy=%q", w.ContextGate, w.ContextPolicy)
			}
			bp := f.promptsTo("p-dev")
			if tc.wantCmd != "" && (len(bp) == 0 || bp[0] != tc.wantCmd) {
				t.Fatalf("bee prompts %v, want %s first", bp, tc.wantCmd)
			}
			if tc.wantCmd == "" && len(bp) > 0 && (bp[0] == "/compact" || bp[0] == "/new") {
				t.Fatalf("keep sent %q", bp[0])
			}
			if c2.Status != CellRunning {
				t.Fatalf("next cell not dispatched after the policy: %s", c2.Status)
			}
			for _, p := range f.promptsTo("p-queen") {
				if strings.Contains(p, "Decide before its next cell") {
					t.Fatalf("queen got a gate prompt: %q", p)
				}
			}
		})
	}
}

// A rogue_commit gate (it has a note) still waits for the queen even when a
// policy is pending.
func TestContextPolicySkipsRogueGate(t *testing.T) {
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev: {harness: omp, context: compact}\n")
	if err != nil {
		t.Fatal(err)
	}
	f, st, c1 := contextGateFixture(t, "omp")
	c1.Status = CellDone
	w := st.Bees["dev"]
	w.ContextGate, w.ContextPolicy, w.ContextGateNote = gatePending, "compact", "rogue_commit: abc"
	Tick(f, cfg, st, t0.Add(time.Second))
	if w.ContextGate != gatePending || len(f.promptsTo("p-dev")) != 0 {
		t.Fatalf("policy cleared a rogue gate: gate=%q prompts=%v", w.ContextGate, f.promptsTo("p-dev"))
	}
}

func TestContextPolicyConfigValidation(t *testing.T) {
	for _, body := range []string{
		"version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev: {harness: omp, context: wipe}\n",
		"version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp, context: keep}\n",
	} {
		if _, err := load(t, body); err == nil || !strings.Contains(err.Error(), "context") {
			t.Fatalf("want a context error for %q, got %v", body, err)
		}
	}
}

func TestCellListNotesAndBranchColumn(t *testing.T) {
	st := newState("p")
	st.Cells = []*Cell{
		{ID: 1, Title: "gone", Bee: "dev", Status: CellCancelled},
		{ID: 2, Title: "after gone", Bee: "dev", Status: CellTodo, After: []int{1}},
	}
	out := captureStdout(t, func() { printCells(st, st.Cells, nil) })
	if !strings.Contains(out, "[waiting on cancelled #1]") {
		t.Fatalf("list lacks the waiting note:\n%s", out)
	}
	if strings.Contains(out, "BRANCH") {
		t.Fatalf("BRANCH column with no branch:\n%s", out)
	}
	st.Cells = append(st.Cells, &Cell{ID: 3, Title: "merged", Bee: "dev", Status: CellDone, Commit: "abc1234", Branch: "hive/dev-20260101-000000"})
	out = captureStdout(t, func() { printCells(st, st.Cells, nil) })
	if !strings.Contains(out, "BRANCH") || !strings.Contains(out, "abc1234  hive/dev-20260101-000000") {
		t.Fatalf("list lacks the branch next to the sha:\n%s", out)
	}
}

func TestCellAddJSONAndCancelledAfterWarning(t *testing.T) {
	repo := initTempGitRepo(t)
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HIVE_CONFIG", "")
	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	if err := os.WriteFile(cfgPath, []byte(fmt.Sprintf("version: 1\nproject: cellux\nrepo: %s\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n", repo)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Mutate("cellux", cfgPath, true, func(st *State) error {
		st.Cells = []*Cell{{ID: 1, Title: "gone", Bee: "dev", Status: CellCancelled, Created: time.Now().UTC()}}
		st.NextCellID = 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var stdout string
	stderr := captureStderr(t, func() {
		stdout = captureStdout(t, func() {
			if err := cmdCell([]string{"add", "next", "--to", "dev", "--after", "1", "--context", "compact", "--json", "-c", cfgPath}); err != nil {
				t.Errorf("cell add: %v", err)
			}
		})
	})
	var got struct {
		ID  int    `json:"id"`
		Bee string `json:"bee"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &got); err != nil || got.ID != 2 || got.Bee != "dev" {
		t.Fatalf("--json output %q: %+v, %v", stdout, got, err)
	}
	if !strings.Contains(stderr, "cell #2 is waiting on cancelled #1") {
		t.Fatalf("no warning for a cancelled --after target: %q", stderr)
	}
	st, err := View("cellux")
	if err != nil {
		t.Fatal(err)
	}
	if st.cell(2).Context != "compact" {
		t.Fatalf("cell context=%q", st.cell(2).Context)
	}
	if err := cmdCell([]string{"add", "bad", "--to", "dev", "--context", "wipe", "-c", cfgPath}); err == nil {
		t.Fatal("--context wipe accepted")
	}
}

func TestCellListHidesNudgeNoteWhileBeeWorks(t *testing.T) {
	st := newState("p")
	note := "No commit was made. The working tree has uncommitted changes; commit them (or delete them)."
	st.Cells = []*Cell{{ID: 1, Title: "edit", Bee: "dev", Status: CellRunning, Note: note}}
	for _, c := range []struct {
		live      beeLive
		want, not string
	}{
		{beeLive{"working", "3"}, "[uncommitted: 3 files]", "No commit was made"},
		{beeLive{"working", "0"}, "edit", "["},
		{beeLive{"idle", "3"}, "No commit was made", "uncommitted:"},
	} {
		out := captureStdout(t, func() { printCells(st, st.Cells, map[string]beeLive{"dev": c.live}) })
		if !strings.Contains(out, c.want) || strings.Contains(out, c.not) {
			t.Fatalf("%+v: want %q, not %q:\n%s", c.live, c.want, c.not, out)
		}
	}
	// A blocked cell keeps its note even while its bee works on.
	st.Cells[0].Status = CellBlocked
	if out := captureStdout(t, func() { printCells(st, st.Cells, map[string]beeLive{"dev": {"working", "3"}}) }); !strings.Contains(out, "No commit was made") {
		t.Fatalf("blocked note hidden:\n%s", out)
	}
}
