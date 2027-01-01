package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// gateLuna is spawnLuna with a pending reset policy after done cell #1 and
// cell #2 queued: what the keeper sees once a cell with --context reset (or
// guards.context_default reset) finishes. prev is the session before /new.
func gateLuna(t *testing.T) (f *fakeHost, cfg *Config, st *State, w *Bee, c2 *Cell, prev string) {
	t.Helper()
	f, cfg, st, w = spawnLuna(t)
	f.status[w.Agent] = "idle"
	prev = writeTranscript(t, tSession, tModelChange(lunaModel), tAssistant("openai-codex", "gpt-6-luna"))
	setSession(f, w, prev)
	c2 = &Cell{ID: 2, Title: "next cell", Bee: "rev", After: []int{1}, Status: CellTodo}
	st.Cells = []*Cell{{ID: 1, Title: "first cell", Bee: "rev", Status: CellDone}, c2}
	w.ContextGate, w.ContextPolicy, w.ContextGateCell = gatePending, "reset", 1
	return f, cfg, st, w, c2, prev
}

func eventMsg(evs []Event, typ string) string {
	for _, e := range evs {
		if e.Type == typ {
			return e.Msg
		}
	}
	return ""
}

// Issues 66 and 77: the old session runs the hive.yaml model, so the reset
// sends /new. omp writes the new session's transcript with its first reply,
// so the next cell goes out and the check stays pending, with nothing to the
// queen. When the transcript then names another model, the keeper restarts
// the pane on the configured one once the bee is idle, before its next cell.
func TestKeeperResetGateAppliesConfiguredModel(t *testing.T) {
	f, cfg, st, w, c2, _ := gateLuna(t)
	oldTab := w.Tab
	f.gitOut["rev-parse HEAD"] = "abc"
	f.startArgs = nil
	next := filepath.Join(t.TempDir(), "next.jsonl") // not written yet
	f.promptFn = func(_, text string) error {
		if text == "/new" {
			setSession(f, w, next)
		}
		return nil
	}
	evs := Tick(f, cfg, st, t0)
	if !slices.Contains(eventTypes(evs), "gate_reset") || w.ResetCheck == nil || c2.Status != CellRunning {
		t.Fatalf("events %v check %+v cell %s %s", eventTypes(evs), w.ResetCheck, c2.Status, c2.Note)
	}
	queenPrompts := len(f.promptsTo("p-queen"))
	f.status[w.Agent] = "working"
	if evs = Tick(f, cfg, st, t0.Add(time.Hour)); eventMsg(evs, "model_check") != "" || w.ResetCheck == nil || len(f.promptsTo("p-queen")) != queenPrompts {
		t.Fatalf("no transcript yet: events %v check %+v queen %v", evs, w.ResetCheck, f.promptsTo("p-queen"))
	}

	mustWriteFile(t, next, []byte(tAssistant("anthropic", "claude-opus-5-5")+"\n"), 0o644)
	evs = Tick(f, cfg, st, t0.Add(time.Hour))
	want := "rev runs anthropic/claude-opus-5-5; hive.yaml: " + lunaModel + "; the keeper restarts it once it is idle"
	if got := eventMsg(evs, "model_check"); got != want || len(f.closed) != 0 {
		t.Fatalf("model_check %q, want %q; closed %v", got, want, f.closed)
	}
	if evs = Tick(f, cfg, st, t0.Add(time.Hour)); eventMsg(evs, "model_check") != "" {
		t.Fatalf("told twice: %v", evs)
	}

	// The cell ends and another one waits: it must not start before the restart.
	c2.Status = CellDone
	c3 := &Cell{ID: 3, Title: "third cell", Bee: "rev", Status: CellTodo}
	st.Cells = append(st.Cells, c3)
	if evs = Tick(f, cfg, st, t0.Add(time.Hour)); c3.Status != CellTodo || len(f.closed) != 0 {
		t.Fatalf("cell dispatched to a working bee on the wrong model: %v %s", evs, c3.Status)
	}
	f.status[w.Agent] = "idle"
	evs = Tick(f, cfg, st, t0.Add(time.Hour))
	want = "restarted rev on model " + lunaModel + " (was anthropic/claude-opus-5-5)"
	if got := eventMsg(evs, "model_check"); got != want {
		t.Fatalf("model_check %q, want %q", got, want)
	}
	if w = st.Bees["rev"]; w.ResetCheck != nil || !slices.Contains(f.closed, oldTab) || w.Launch.Model != lunaModel {
		t.Fatalf("closed %v bee %+v", f.closed, w)
	}
	if i := slices.Index(f.startArgs, "--model"); i < 0 || f.startArgs[i+1] != lunaModel {
		t.Fatalf("restart args %v", f.startArgs)
	}
}

// `hive reset` leaves the same check to the keeper: a new session on the
// configured model ends it and keeps the pane.
func TestResetModelCheckConfiguredModel(t *testing.T) {
	f, cfg, st, w, _, _ := gateLuna(t)
	if _, err := contextGateAct(f, cfg, st, "rev", "reset"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.promptsTo(w.Agent), []string{"/new"}) {
		t.Fatalf("prompts %v", f.promptsTo(w.Agent))
	}
	st.Cells = nil
	if evs := Tick(f, cfg, st, t0); eventMsg(evs, "model_check") != "" || w.ResetCheck == nil {
		t.Fatalf("checked the old session: %v %+v", evs, w.ResetCheck)
	}
	setSession(f, w, writeTranscript(t, tSession, tModelChange(lunaModel)))
	evs := Tick(f, cfg, st, t0)
	if got := eventMsg(evs, "model_check"); got != "the new session of rev runs "+lunaModel+", as hive.yaml sets" || len(f.closed) != 0 || w.ResetCheck != nil {
		t.Fatalf("model_check %q closed %v check %+v", got, f.closed, w.ResetCheck)
	}
}

// A working bee whose session runs another model is reported by doctor,
// read-only: no safe fix, and the line says the model applies when idle.
func TestDoctorReportsWorkingBeeModel(t *testing.T) {
	f, cfg, st, w := spawnLuna(t)
	setSession(f, w, writeTranscript(t, tSession, tAssistant("anthropic", "claude-opus-5-5")))
	var got []*finding
	add := func(sev, check, msg, fix string) *finding {
		x := &finding{Severity: sev, Check: check, Message: msg, Fix: fix}
		got = append(got, x)
		return x
	}
	model := func() *finding {
		got = nil
		doctorBees(f, cfg, st, add)
		for _, x := range got {
			if x.Check == "model" {
				return x
			}
		}
		t.Fatalf("no model finding in %+v", got)
		return nil
	}
	f.status[w.Agent] = "working"
	x := model()
	if !strings.HasPrefix(x.Message, "rev runs anthropic/claude-opus-5-5; hive.yaml: "+lunaModel+"; it is working") || !strings.Contains(x.Message, "applies when it is idle") || x.Safe || x.Fix != "hive bee sync rev" {
		t.Fatalf("working: %+v", x)
	}
	f.status[w.Agent] = "idle"
	if x := model(); !x.Safe || strings.Contains(x.Message, "working") {
		t.Fatalf("idle: %+v", x)
	}
}

// A restart loses the session a blocked cell needs for its resume, so a
// drifted bee with one is left running: the check stays pending, its next cell
// waits, and the queen hears why once.
func TestModelCheckSparesBlockedCell(t *testing.T) {
	f, cfg, st, w, c2, _ := gateLuna(t)
	f.gitOut["rev-parse HEAD"] = "abc"
	if _, err := contextGateAct(f, cfg, st, "rev", "reset"); err != nil {
		t.Fatal(err)
	}
	c2.Status = CellBlocked
	c3 := &Cell{ID: 3, Title: "third cell", Bee: "rev", Status: CellTodo}
	st.Cells = append(st.Cells, c3)
	setSession(f, w, writeTranscript(t, tSession, tAssistant("anthropic", "claude-opus-5-5")))

	for i := range 2 {
		Tick(f, cfg, st, t0.Add(time.Duration(i)*time.Minute))
	}
	if len(f.closed) != 0 || w.ResetCheck == nil || c3.Status != CellTodo {
		t.Fatalf("closed %v check %+v next cell %s", f.closed, w.ResetCheck, c3.Status)
	}
	told := 0
	for _, d := range st.QueenDigest {
		told += strings.Count(d.Text, "has a blocked cell")
	}
	for _, m := range append(f.promptsTo("p-queen"), st.QueenQueue...) {
		told += strings.Count(m, "has a blocked cell")
	}
	if told != 1 {
		t.Fatalf("queen told %d times: digest %+v queue %v", told, st.QueenDigest, st.QueenQueue)
	}

	c2.Status = CellDone
	evs := Tick(f, cfg, st, t0.Add(time.Hour))
	if got := eventMsg(evs, "model_check"); got != "restarted rev on model "+lunaModel+" (was anthropic/claude-opus-5-5)" || w.ResetCheck != nil {
		t.Fatalf("model_check %q check %+v", got, w.ResetCheck)
	}
}
