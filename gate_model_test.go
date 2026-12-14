package main

import (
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

// Issue 66: the old session runs the hive.yaml model, so the keeper's reset
// sends /new; omp starts the new session on its default model. The keeper
// holds the next cell, reads the new session's model and restarts the pane
// on the configured one, as `hive reset` and `hive bee sync` do.
func TestKeeperResetGateAppliesConfiguredModel(t *testing.T) {
	f, cfg, st, w, c2, _ := gateLuna(t)
	oldTab := w.Tab
	f.startArgs = nil
	evs := Tick(f, cfg, st, t0)
	if !slices.Contains(eventTypes(evs), "gate_reset") || w.ContextGate != "" {
		t.Fatalf("gate not applied: events %v gate %q", eventTypes(evs), w.ContextGate)
	}
	if !slices.Equal(f.promptsTo(w.Agent), []string{"/new"}) || w.ResetCheck == nil {
		t.Fatalf("prompts %v check %+v", f.promptsTo(w.Agent), w.ResetCheck)
	}
	if c2.Status != CellTodo {
		t.Fatalf("next cell dispatched before the new session's model was read: %s", c2.Status)
	}

	setSession(f, w, writeTranscript(t, tSession, tModelChange("anthropic/claude-opus-5-5")))
	evs = Tick(f, cfg, st, t0.Add(time.Second))
	want := "restarted rev on model " + lunaModel + " (was anthropic/claude-opus-5-5)"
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

// A new session on the configured model is left as it is; a new session
// hive cannot read ends the check after resetModelWait and tells the queen.
func TestKeeperResetGateModelCheckEnds(t *testing.T) {
	t.Run("configured model", func(t *testing.T) {
		f, cfg, st, w, _, _ := gateLuna(t)
		Tick(f, cfg, st, t0)
		setSession(f, w, writeTranscript(t, tSession, tModelChange(lunaModel)))
		evs := Tick(f, cfg, st, t0.Add(time.Second))
		if got := eventMsg(evs, "model_check"); got != "the new session of rev runs "+lunaModel+", as hive.yaml sets" || len(f.closed) != 0 || w.ResetCheck != nil {
			t.Fatalf("model_check %q closed %v check %+v", got, f.closed, w.ResetCheck)
		}
	})
	t.Run("unknown model", func(t *testing.T) {
		f, cfg, st, w, c2, _ := gateLuna(t)
		Tick(f, cfg, st, t0)
		if evs := Tick(f, cfg, st, t0.Add(resetModelWait/2)); eventMsg(evs, "model_check") != "" || w.ResetCheck == nil || c2.Status != CellTodo {
			t.Fatalf("check ended early: %+v cell %s", w.ResetCheck, c2.Status)
		}
		evs := Tick(f, cfg, st, t0.Add(resetModelWait))
		got := eventMsg(evs, "model_check")
		if !strings.HasPrefix(got, "hive could not read the model of the new session of rev") || w.ResetCheck != nil || len(f.closed) != 0 {
			t.Fatalf("model_check %q check %+v closed %v", got, w.ResetCheck, f.closed)
		}
		if !slices.ContainsFunc(st.QueenQueue, func(m string) bool { return strings.Contains(m, got) }) &&
			!slices.ContainsFunc(st.QueenDigest, func(d DigestLine) bool { return strings.Contains(d.Text, got) }) &&
			!slices.ContainsFunc(f.promptsTo("p-queen"), func(m string) bool { return strings.Contains(m, got) }) {
			t.Fatalf("the queen was not told %q", got)
		}
	})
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
