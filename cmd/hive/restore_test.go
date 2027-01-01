package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// restoredAgy spawns agy bee ag on a model and then replaces its process the
// way herdr restores it after a machine reset.
func restoredAgy(t *testing.T) (*fakeHost, *Config, *State, *Bee) {
	t.Helper()
	cfg := testCfg(t)
	cfg.Bees = map[string]BeeSpec{"ag": {Harness: "agy", Model: "model-a", Permissions: "yolo"}}
	agyEnv(t, `{}`)
	f, st := newFake(), newState("p")
	f.dirOut[cfg.Repo+"|rev-parse HEAD"] = "base"
	w, _, err := Spawn(f, cfg, st, "ag")
	if err != nil {
		t.Fatal(err)
	}
	f.infos = map[string]*agentInfo{w.Agent: {Agent: "agy", PaneID: w.Pane, TabID: w.Tab}}
	f.paneArgv = map[string][]string{w.Pane: append([]string{"agy"}, w.Launch.Args...)}
	if line, err := syncLine(f, cfg, st, w); err != nil || strings.HasPrefix(line, "restarted ") {
		t.Fatalf("the process hive started: %q %v", line, err)
	}
	f.paneArgv[w.Pane] = []string{"/usr/local/bin/agy", "--conversation", "c-1"}
	return f, cfg, st, w
}

// Issue 91: herdr resumes an agy pane without --model; hive bee sync sees it
// and restarts the bee on the hive.yaml model.
func TestBeeSyncRestartsRestoredAgy(t *testing.T) {
	f, cfg, st, w := restoredAgy(t)
	f.startArgs = nil
	line, err := syncLine(f, cfg, st, w)
	if err != nil || line != "restarted ag on model model-a (was the harness default)" {
		t.Fatalf("%q %v", line, err)
	}
	if want := []string{"agy", "--model", "model-a", "--dangerously-skip-permissions"}; !slices.Equal(f.startArgs, want) {
		t.Fatalf("start args %v", f.startArgs)
	}
}

// A cell does not go to a restored bee on another model: the keeper restarts
// it first. A resumed process that does run the model is left alone.
func TestKeeperRestartsRestoredAgyBeforeCell(t *testing.T) {
	f, cfg, st, _ := restoredAgy(t)
	st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "ag", Status: CellTodo}}
	tabs := f.tabs
	Tick(f, cfg, st, time.Now())
	if f.tabs != tabs+1 || len(f.prompts) != 0 || st.cell(1).Status != CellTodo {
		t.Fatalf("tabs %d prompts %v status %s", f.tabs, f.prompts, st.cell(1).Status)
	}
	Tick(f, cfg, st, time.Now())
	if f.tabs != tabs+1 || len(f.prompts) != 1 || st.cell(1).Status != CellRunning {
		t.Fatalf("after restart: tabs %d prompts %v status %s", f.tabs, f.prompts, st.cell(1).Status)
	}

	f, cfg, st, w := restoredAgy(t)
	f.paneArgv[w.Pane] = []string{"agy", "--conversation", "c-1", "--model=model-a"}
	st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "ag", Status: CellTodo}}
	tabs = f.tabs
	Tick(f, cfg, st, time.Now())
	if f.tabs != tabs || st.cell(1).Status != CellRunning {
		t.Fatalf("right model: tabs %d status %s", f.tabs, st.cell(1).Status)
	}
}
