package main

import (
	"slices"
	"strings"
	"testing"
)

// Issue 15: a bee started on model A, hive.yaml changed to model B, then
// `hive reset` must restart the harness on B in a new tab, keeping the comb,
// branch and cells, and send no /new to the old session.
func TestResetRestartsHarnessOnChangedModel(t *testing.T) {
	startRetryDelay = 0
	for _, harness := range []string{"omp", "agy"} {
		t.Run(harness, func(t *testing.T) {
			cfg := testCfg(t)
			agyEnv(t, `{}`)
			cfg.Bees["rev"] = BeeSpec{Harness: harness, Model: "model-a", Permissions: "yolo"}
			f, st := newFake(), newState("p")
			w, _, err := Spawn(f, cfg, st, "rev")
			if err != nil {
				t.Fatal(err)
			}
			if w.Launch == nil || w.Launch.Model != "model-a" {
				t.Fatalf("launch not recorded: %+v", w.Launch)
			}
			comb := t.TempDir()
			w.Comb, w.Branch, w.CWD = comb, "hive/rev", comb
			oldTab := w.Tab
			st.Cells = []*Cell{{ID: 1, Title: "kept", Bee: "rev", Status: CellDone}}
			if err := w.gateTransition(gatePending); err != nil {
				t.Fatal(err)
			}

			cfg.Bees["rev"] = BeeSpec{Harness: harness, Model: "model-b", Permissions: "yolo"}
			note, err := contextGateAct(f, cfg, st, "rev", "reset")
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(f.closed, oldTab) {
				t.Fatalf("old tab %s not closed: %v", oldTab, f.closed)
			}
			if i := slices.Index(f.startArgs, "--model"); i < 0 || f.startArgs[i+1] != "model-b" || f.startArgs[0] != harness {
				t.Fatalf("restart args %v, want %s --model model-b", f.startArgs, harness)
			}
			if p := f.promptsTo("p-rev"); len(p) != 0 {
				t.Fatalf("restart also prompted the session: %v", p)
			}
			got := st.Bees["rev"]
			if got != w || got.Comb != comb || got.Branch != "hive/rev" || got.Tab == oldTab || got.Launch.Model != "model-b" || got.ContextGate != "" {
				t.Fatalf("bee after restart: %+v", got)
			}
			if len(st.Cells) != 1 {
				t.Fatalf("cells lost: %v", st.Cells)
			}
			if !strings.Contains(note, "restarted rev on model model-b (was model-a)") {
				t.Fatalf("note %q", note)
			}
			for _, call := range f.gitCalls {
				if strings.HasPrefix(call, "coworktree add") {
					t.Fatalf("restart created a new comb: %v", f.gitCalls)
				}
			}
		})
	}
}

func TestCompactAndKeepWarnOnChangedModel(t *testing.T) {
	cfg := testCfg(t)
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "model-b"}
	for _, mode := range []string{"compact", "keep"} {
		f, st := newFake(), newState("p")
		f.status["p-rev"] = "idle"
		st.Bees["rev"] = &Bee{Bee: "rev", Agent: "p-rev", Harness: "omp", Tab: "t1", Launch: &BeeLaunch{}}
		note, err := contextGateAct(f, cfg, st, "rev", mode)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"model-b", "the harness default", "`hive reset rev`"} {
			if !strings.Contains(note, want) {
				t.Fatalf("%s note %q lacks %q", mode, note, want)
			}
		}
		if len(f.closed) != 0 || f.tabs != 0 {
			t.Fatalf("%s restarted the bee", mode)
		}
		if mode == "compact" && !slices.Equal(f.promptsTo("p-rev"), []string{"/compact"}) {
			t.Fatalf("compact prompts %v", f.promptsTo("p-rev"))
		}
	}
}

// State from an older hive has no launch record: the model is unknown, so
// reset does not restart and does not warn, but says the pane was not
// restarted and why (issue #54).
func TestResetWithoutLaunchRecordDoesNotWarn(t *testing.T) {
	cfg := testCfg(t)
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "model-b"}
	f, st := newFake(), newState("p")
	f.status["p-rev"] = "idle"
	st.Bees["rev"] = &Bee{Bee: "rev", Agent: "p-rev", Harness: "omp", Tab: "t1"}
	note, err := contextGateAct(f, cfg, st, "rev", "reset")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{paneKeptPrefix, "no launch record", "model-b", "hive rm rev", "hive spawn rev"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note %q lacks %q", note, want)
		}
	}
	if !slices.Equal(f.promptsTo("p-rev"), []string{"/new"}) || len(f.closed) != 0 {
		t.Fatalf("prompts %v closed %v", f.promptsTo("p-rev"), f.closed)
	}
}

// Issue #54: a bee without a comb (it shares the project tree) restarts on
// a changed model like a comb bee, and a reset with the model unchanged says
// the pane runs it already.
func TestResetRestartLineForBeeWithoutComb(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	cfg.Bees["dev"] = BeeSpec{Harness: "omp", Model: "model-a"}
	f, st := newFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if w.Comb != "" {
		t.Fatalf("bee has a comb: %q", w.Comb)
	}
	f.status["p-dev"] = "idle"
	note, err := contextGateAct(f, cfg, st, "dev", "reset")
	if err != nil || note != paneKeptPrefix+"dev already runs model-a, the model hive.yaml sets" {
		t.Fatalf("unchanged model: note %q err %v", note, err)
	}
	cfg.Bees["dev"] = BeeSpec{Harness: "omp", Model: "model-b"}
	note, err = contextGateAct(f, cfg, st, "dev", "reset")
	if err != nil || note != "restarted dev on model model-b (was model-a)" {
		t.Fatalf("changed model: note %q err %v", note, err)
	}
	if st.Bees["dev"].Comb != "" || st.Bees["dev"].Launch.Model != "model-b" {
		t.Fatalf("bee after restart: %+v", st.Bees["dev"])
	}
}

func TestResetNeverRestartsWorkingBee(t *testing.T) {
	cfg := testCfg(t)
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "model-b"}
	f, st := newFake(), newState("p")
	f.status["p-rev"] = "working"
	st.Bees["rev"] = &Bee{Bee: "rev", Agent: "p-rev", Harness: "omp", Tab: "t1", Launch: &BeeLaunch{Model: "model-a"}}
	if _, err := contextGateAct(f, cfg, st, "rev", "reset"); err == nil || !strings.Contains(err.Error(), "must be idle or done") {
		t.Fatalf("err %v", err)
	}
	if len(f.closed) != 0 || f.tabs != 0 {
		t.Fatal("working bee touched")
	}
}
