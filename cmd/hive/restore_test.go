package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// restoredBee spawns bee w1 of harness on a model and then replaces its
// process the way herdr restores it after its server restarts.
func restoredBee(t *testing.T, harness string, resumed ...string) (*fakeHost, *Config, *State, *Bee) {
	t.Helper()
	cfg := testCfg(t)
	cfg.Bees = map[string]BeeSpec{"w1": {Harness: harness, Model: "model-a", Permissions: "yolo"}}
	agyEnv(t, `{}`)
	f, st := newFake(), newState("p")
	f.dirOut[cfg.Repo+"|rev-parse HEAD"] = "base"
	w, _, err := Spawn(f, cfg, st, "w1")
	if err != nil {
		t.Fatal(err)
	}
	f.infos = map[string]*agentInfo{w.Agent: {Agent: harness, PaneID: w.Pane, TabID: w.Tab}}
	f.paneArgv = map[string][]string{w.Pane: append([]string{harness}, w.Launch.Args...)}
	if line, err := syncLine(f, cfg, st, w); err != nil || strings.HasPrefix(line, "restarted ") {
		t.Fatalf("the process hive started: %q %v", line, err)
	}
	f.paneArgv[w.Pane] = resumed
	return f, cfg, st, w
}

const restoredRestart = "restarted w1: it ran a resumed session without hive's launch flags and guards"

// Issues 91 and 95: herdr resumes a pane with none of its launch flags, in a
// shell without the tab's variables; hive bee sync restarts the bee with both.
func TestBeeSyncRestartsRestoredBee(t *testing.T) {
	for harness, resumed := range map[string][]string{
		"agy": {"/usr/local/bin/agy", "--conversation", "c-1"},
		"omp": {"/usr/local/bin/omp", "--resume=/sessions/s.jsonl"},
	} {
		t.Run(harness, func(t *testing.T) {
			f, cfg, st, w := restoredBee(t, harness, resumed...)
			want := f.startArgs
			f.startArgs, f.tabEnv = nil, nil
			line, err := syncLine(f, cfg, st, w)
			if err != nil || line != restoredRestart {
				t.Fatalf("%q %v", line, err)
			}
			if !slices.Equal(f.startArgs, want) || !slices.Contains(f.tabEnv, "HIVE_ROLE=bee") || !slices.Contains(f.tabEnv, "HIVE_PUSH_GUARD=1") {
				t.Fatalf("start args %v env %v", f.startArgs, f.tabEnv)
			}
		})
	}
}

// The keeper restarts an idle restored bee at once. A running cell stays and
// goes to the new session, a blocked one stays blocked, and a todo cell waits
// for the new pane.
func TestKeeperRestartsRestoredBeeAndKeepsItsCells(t *testing.T) {
	for _, status := range []string{CellTodo, CellRunning, CellBlocked} {
		t.Run(status, func(t *testing.T) {
			f, cfg, st, w := restoredBee(t, "omp", "omp", "--resume=/sessions/s.jsonl")
			c := &Cell{ID: 1, Title: "work", Bee: "w1", Status: status}
			if status != CellTodo {
				c.Session, c.Dispatched, c.Base = w.Started, time.Now(), "base"
			}
			st.Cells = []*Cell{c}
			tabs := f.tabs
			evs := Tick(f, cfg, st, time.Now())
			if f.tabs != tabs+1 || len(f.prompts) != 0 || c.Status != status || !strings.HasPrefix(eventMsg(evs, "restored"), restoredRestart) {
				t.Fatalf("tabs %d prompts %v status %s restored %q", f.tabs, f.prompts, c.Status, eventMsg(evs, "restored"))
			}
			f.paneArgv = map[string][]string{w.Pane: append([]string{"omp"}, w.Launch.Args...)}
			f.infos = map[string]*agentInfo{w.Agent: {Agent: "omp", PaneID: w.Pane, TabID: w.Tab}}
			Tick(f, cfg, st, time.Now())
			sent := len(f.prompts) == 1 && strings.Contains(f.prompts[0].text, "work")
			if f.tabs != tabs+1 || (status == CellBlocked) == sent || (status == CellBlocked) != (c.Status == CellBlocked) {
				t.Fatalf("after restart: tabs %d prompts %v status %s", f.tabs, f.prompts, c.Status)
			}
		})
	}
}

// A cell sent by a released hive has no Cell.Session. The restart of its
// restored bee still ends the session that got it: a running one is resent.
func TestRestoreResendsCellsDispatchedBeforeUpgrade(t *testing.T) {
	f, cfg, st, w := restoredBee(t, "omp", "omp", "--resume=/sessions/s.jsonl")
	old := w.Started
	running := &Cell{ID: 1, Title: "work", Bee: "w1", Status: CellRunning, Dispatched: time.Now(), Base: "base"}
	blocked := &Cell{ID: 2, Title: "stuck", Bee: "w1", Status: CellBlocked, Dispatched: time.Now(), Base: "base"}
	st.Cells = []*Cell{running, blocked}
	Tick(f, cfg, st, time.Now())
	if !blocked.Session.Equal(old) {
		t.Fatalf("blocked cell session %v, want the ended one %v", blocked.Session, old)
	}
	f.paneArgv = map[string][]string{w.Pane: append([]string{"omp"}, w.Launch.Args...)}
	f.infos = map[string]*agentInfo{w.Agent: {Agent: "omp", PaneID: w.Pane, TabID: w.Tab}}
	Tick(f, cfg, st, time.Now())
	if len(f.prompts) != 1 || !strings.Contains(f.prompts[0].text, "work") || !running.Session.Equal(w.Started) {
		t.Fatalf("prompts %v session %v, want cell #1 sent to the new session", f.prompts, running.Session)
	}
}

// A working restored bee is reported and left; so is the queen's pane.
func TestWorkingRestoredBeeIsNotRestarted(t *testing.T) {
	f, cfg, st, w := restoredBee(t, "omp", "omp", "--restore", "/sessions/s.jsonl")
	f.status[w.Agent] = "working"
	tabs := f.tabs
	if evs := Tick(f, cfg, st, time.Now()); f.tabs != tabs || eventMsg(evs, "restored") != "" {
		t.Fatalf("keeper: tabs %d events %v", f.tabs, evs)
	}
	if line, err := syncLine(f, cfg, st, w); err != nil || f.tabs != tabs || !strings.Contains(line, "not restarted: it is working") {
		t.Fatalf("bee sync: %q %v", line, err)
	}
}
