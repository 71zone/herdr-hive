package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStatsSyntheticEventsMedianP90AndOldLines(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")

	// Mix of old-format lines (missing duration_s and nudges) and new telemetry lines.
	// Cycle minutes for new dev done events: 1, 2, 3, 4, 10 -> median=3.0, p90=7.6.
	// Cycle minutes for new doc done events: 2, 6 -> median=4.0, p90=5.6.
	// Overall cycle minutes (7 samples): 1, 2, 2, 3, 4, 6, 10 -> median=3.0, p90=7.6.
	lines := []string{
		// Old format lines (no duration_s, no nudges, no from/to) - must still count done/blocked
		// and be excluded from cycle_samples and nudge_samples (not treated as 0).
		`{"time":"2026-12-08T10:00:00Z","type":"dispatched","cell":1,"bee":"dev","msg":"to p-dev"}`,
		`{"time":"2026-12-08T10:05:00Z","type":"done","cell":1,"bee":"dev","msg":"aaa1111 old cell"}`,
		`{"time":"2026-12-08T10:06:00Z","type":"swarm","msg":"dev is out of quota; its cells go to bk"}`,
		// New format lines for dev:
		`{"time":"2026-12-08T10:10:00Z","type":"done","cell":2,"bee":"dev","duration_s":60,"nudges":0,"msg":"bbb1111 c2"}`,
		`{"time":"2026-12-08T10:20:00Z","type":"done","cell":3,"bee":"dev","duration_s":120,"nudges":1,"msg":"bbb2222 c3"}`,
		`{"time":"2026-12-08T10:30:00Z","type":"done","cell":4,"bee":"dev","duration_s":180,"nudges":0,"msg":"bbb3333 c4"}`,
		`{"time":"2026-12-08T10:40:00Z","type":"done","cell":5,"bee":"dev","duration_s":240,"nudges":2,"msg":"bbb4444 c5"}`,
		`{"time":"2026-12-08T10:50:00Z","type":"done","cell":6,"bee":"dev","duration_s":600,"nudges":0,"msg":"bbb5555 c6"}`,
		`{"time":"2026-12-08T10:51:00Z","type":"gate_pending","cell":6,"bee":"dev","msg":"context gate pending after cell #6"}`,
		`{"time":"2026-12-08T10:52:00Z","type":"gate_compact","bee":"dev","msg":"compact dev"}`,
		`{"time":"2026-12-08T10:53:00Z","type":"gate_reset","bee":"dev","msg":"reset dev"}`,
		`{"time":"2026-12-08T10:54:00Z","type":"quota_hit","bee":"dev","msg":"out of quota"}`,
		`{"time":"2026-12-08T10:55:00Z","type":"revive","bee":"dev","msg":"cleared exhausted flag"}`,
		`{"time":"2026-12-08T10:56:00Z","type":"blocked","cell":7,"bee":"dev","msg":"after 2 reminders"}`,
		// New format lines for doc:
		`{"time":"2026-12-08T11:30:00Z","type":"done","cell":8,"bee":"doc","duration_s":120,"nudges":1,"msg":"ccc1111 c8"}`,
		`{"time":"2026-12-08T11:40:00Z","type":"done","cell":9,"bee":"doc","duration_s":360,"nudges":0,"msg":"ccc2222 c9"}`,
		`{"time":"2026-12-08T11:41:00Z","type":"gate_keep","bee":"doc","msg":"keep doc"}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	evs := readEvents(path)
	if len(evs) != len(lines) {
		t.Fatalf("readEvents got %d, want %d", len(evs), len(lines))
	}

	rep := computeStats(evs, 0, "", now)
	if rep.Overall.CellsDone != 8 {
		t.Fatalf("overall cells_done = %d, want 8", rep.Overall.CellsDone)
	}
	if rep.Overall.CycleSamples != 7 {
		t.Fatalf("overall cycle_samples = %d, want 7 (old line excluded)", rep.Overall.CycleSamples)
	}
	if rep.Overall.NudgeSamples != 7 {
		t.Fatalf("overall nudge_samples = %d, want 7 (old line excluded)", rep.Overall.NudgeSamples)
	}
	assertApprox(t, "overall median", rep.Overall.MedianMin, 3.0)
	assertApprox(t, "overall p90", rep.Overall.P90Min, 7.6)
	// Nudges sum = 0+1+0+2+0+1+0 = 4 across 7 samples = 4/7 = 0.571
	assertApprox(t, "overall nudges_per_cell", rep.Overall.NudgesPerCell, 4.0/7.0)
	if rep.Overall.Blocked != 1 || rep.Overall.QuotaHits != 1 {
		t.Fatalf("overall blocked=%d quota=%d", rep.Overall.Blocked, rep.Overall.QuotaHits)
	}
	if rep.Overall.Gate != (GateStats{Compact: 1, Reset: 1, Keep: 1}) {
		t.Fatalf("overall gate=%+v", rep.Overall.Gate)
	}

	if len(rep.Bees) != 2 || rep.Bees[0].Bee != "dev" || rep.Bees[1].Bee != "doc" {
		t.Fatalf("bees: %+v", rep.Bees)
	}
	dev := rep.Bees[0]
	if dev.CellsDone != 6 || dev.CycleSamples != 5 || dev.NudgeSamples != 5 {
		t.Fatalf("dev counts: %+v", dev)
	}
	assertApprox(t, "dev median", dev.MedianMin, 3.0)
	assertApprox(t, "dev p90", dev.P90Min, 7.6)
	assertApprox(t, "dev nudges_per_cell", dev.NudgesPerCell, 0.6)

	doc := rep.Bees[1]
	if doc.CellsDone != 2 || doc.CycleSamples != 2 {
		t.Fatalf("doc counts: %+v", doc)
	}
	assertApprox(t, "doc median", doc.MedianMin, 4.0)
	assertApprox(t, "doc p90", doc.P90Min, 5.6)

	// --since 45m (cutoff 11:15) should include only the doc events.
	sinceRep := computeStats(evs, 45*time.Minute, "", now)
	if sinceRep.Overall.CellsDone != 2 || sinceRep.Overall.Blocked != 0 || sinceRep.Overall.QuotaHits != 0 {
		t.Fatalf("since 45m overall: %+v", sinceRep.Overall)
	}
	if len(sinceRep.Bees) != 1 || sinceRep.Bees[0].Bee != "doc" {
		t.Fatalf("since 45m bees: %+v", sinceRep.Bees)
	}

	// --bee dev should exclude doc events.
	beeRep := computeStats(evs, 0, "dev", now)
	if beeRep.Overall.CellsDone != 6 || len(beeRep.Bees) != 1 || beeRep.Bees[0].Bee != "dev" {
		t.Fatalf("bee filter dev: %+v", beeRep)
	}
	if beeRep.Overall.Gate != (GateStats{Compact: 1, Reset: 1, Keep: 0}) {
		t.Fatalf("bee filter dev gate: %+v", beeRep.Overall.Gate)
	}
}

func TestStatsOldOnlyExcludesMissingFields(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	evs := []Event{
		{Time: now.Add(-10 * time.Minute), Type: "done", CellID: 1, Bee: "dev", Msg: "old 1"},
		{Time: now.Add(-5 * time.Minute), Type: "done", CellID: 2, Bee: "dev", Msg: "old 2"},
	}
	rep := computeStats(evs, 0, "", now)
	if rep.Overall.CellsDone != 2 {
		t.Fatalf("cells_done = %d, want 2", rep.Overall.CellsDone)
	}
	if rep.Overall.MedianMin != nil || rep.Overall.P90Min != nil || rep.Overall.NudgesPerCell != nil {
		t.Fatalf("expected nil metrics for old-only lines, got %+v", rep.Overall)
	}
	var buf bytes.Buffer
	formatStats(&buf, rep)
	out := buf.String()
	if !strings.Contains(out, "-") {
		t.Fatalf("expected '-' placeholder in human output, got:\n%s", out)
	}
}

func TestDoneTelemetryPreservesDispatchTimeAcrossNudges(t *testing.T) {
	f := newFake()
	t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	cfg := &Config{
		Version: 1,
		Project: "p",
		Bees:    map[string]BeeSpec{"dev": {Harness: "omp"}},
	}
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"dev": {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/repo"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "work", Bee: "dev", Status: CellTodo},
		},
	}
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base0"

	// Tick 1: dispatch at t0.
	evs := Tick(f, cfg, st, t0)
	if len(evs) != 1 || evs[0].Type != "dispatched" {
		t.Fatalf("tick 1 events: %+v", evs)
	}

	// Tick 2 at t0+60s: bee finishes without commit -> nudged (t.Dispatched must remain t0!).
	f.gitOut["rev-list --count base0..HEAD"] = "0"
	f.gitOut["rev-parse --short HEAD"] = "base0"
	f.gitOut["status --porcelain"] = ""
	evs = Tick(f, cfg, st, t0.Add(60*time.Second))
	if len(evs) != 1 || evs[0].Type != "nudged" {
		t.Fatalf("tick 2 events: %+v", evs)
	}
	if !st.Cells[0].Dispatched.Equal(t0) {
		t.Fatalf("Dispatched overwritten on nudge: got %v, want %v", st.Cells[0].Dispatched, t0)
	}

	// Tick 3 at t0+70s (inside 45s grace after nudge): idle without SawWorking -> no nudge yet.
	evs = Tick(f, cfg, st, t0.Add(70*time.Second))
	if len(evs) != 0 {
		t.Fatalf("tick 3 expected grace hold, got %+v", evs)
	}

	// Tick 4 at t0+150s: bee worked and committed -> done! Duration must be 150s from t0, nudges=1.
	f.status["p-dev"] = "working"
	Tick(f, cfg, st, t0.Add(120*time.Second))
	f.status["p-dev"] = "idle"
	f.gitOut["rev-list --count base0..HEAD"] = "1"
	f.gitOut["rev-parse --short HEAD"] = "abc1234"
	evs = Tick(f, cfg, st, t0.Add(150*time.Second))
	if len(evs) != 2 || evs[0].Type != "done" || evs[1].Type != "gate_pending" {
		t.Fatalf("tick 4 events: %+v", evs)
	}
	doneEv := evs[0]
	if doneEv.DurationS == nil || *doneEv.DurationS != 150 {
		t.Fatalf("done duration_s = %v, want 150", doneEv.DurationS)
	}
	if doneEv.Nudges == nil || *doneEv.Nudges != 1 {
		t.Fatalf("done nudges = %v, want 1", doneEv.Nudges)
	}
}

func TestCmdStatsJSON(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	t.Setenv("HIVE_STATE_DIR", stateDir)
	cfgPath := filepath.Join(dir, "hive.yaml")
	cfgYAML := "version: 1\nproject: statstest\nrepo: " + dir + "\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"
	if err := os.WriteFile(cfgPath, []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIVE_CONFIG", cfgPath)

	evDir := filepath.Join(stateDir, "statstest")
	if err := os.MkdirAll(evDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	ev := Event{Time: now.Add(-5 * time.Minute), Type: "done", CellID: 1, Bee: "dev", Msg: "abc1234 ok"}
	d := 120.0
	n := 1
	ev.DurationS = &d
	ev.Nudges = &n
	if err := appendEvents(filepath.Join(evDir, "events.jsonl"), []Event{ev}); err != nil {
		t.Fatal(err)
	}

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := cmdStats([]string{"--json", "--since", "1h", "--bee", "dev"})
	_ = w.Close()
	os.Stdout = origStdout
	if runErr != nil {
		t.Fatalf("cmdStats: %v", runErr)
	}
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)

	var rep StatsReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("json unmarshal: %v\n%s", err, out.String())
	}
	if rep.Overall.CellsDone != 1 || rep.Bee != "dev" || rep.Since != "1h0m0s" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	assertApprox(t, "json median", rep.Overall.MedianMin, 2.0)
}

func assertApprox(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, want %v", name, want)
	}
	if math.Abs(*got-want) > 0.01 {
		t.Fatalf("%s = %v, want %v", name, *got, want)
	}
}
