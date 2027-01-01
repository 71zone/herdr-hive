package main

import (
	"strings"
	"testing"
)

func TestPartlyFailedUpKeepsTheStartedBees(t *testing.T) {
	retry, wait := startRetryDelay, keeperStartWait
	startRetryDelay, keeperStartWait = 0, 0
	t.Cleanup(func() { startRetryDelay, keeperStartWait = retry, wait })
	cfg := testCfg(t)
	cfg.Bees = map[string]BeeSpec{"rev": {Harness: "omp"}, "zed": {Harness: "omp"}}
	f := newFake()
	f.infos = map[string]*agentInfo{"p-zed": {PaneID: "taken"}} // zed fails to start

	err := upHive(f, cfg, "/x/hive.yaml")
	if err == nil || !strings.HasPrefix(err.Error(), "zed: ") {
		t.Fatalf("err = %v, want zed's start error", err)
	}
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Bees) != 2 || st.Bees["queen"] == nil || st.Bees["rev"] == nil {
		t.Fatalf("recorded bees = %v, want queen and rev", sortedBees(st))
	}
	if len(f.daemons) != 1 {
		t.Fatalf("keeper starts = %v, want 1", f.daemons)
	}

	// With zed fixed, a second up starts only zed.
	delete(f.infos, "p-zed")
	// Herdr knows the started queen by her name.
	f.infos["p-queen"] = &agentInfo{Name: "p-queen", PaneID: st.Bees["queen"].Pane}
	tabs := f.tabs
	if err := upHive(f, cfg, "/x/hive.yaml"); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if f.tabs != tabs+1 {
		t.Fatalf("second up opened %d tabs, want 1", f.tabs-tabs)
	}
}

func TestUpThatStartsNothingLeavesNoState(t *testing.T) {
	cfg := testCfg(t)
	f := newFake()
	f.infos = map[string]*agentInfo{"p-queen": {PaneID: "other"}}

	if err := upHive(f, cfg, "/x/hive.yaml"); err == nil {
		t.Fatal("up passed with the queen name taken")
	}
	if _, err := View("p"); err == nil {
		t.Fatal("state saved for a hive with no bee")
	}
	if len(f.daemons) != 0 {
		t.Fatalf("keeper started: %v", f.daemons)
	}
}
