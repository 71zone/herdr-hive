package main

import (
	"strings"
	"testing"
	"time"
)

// doneCells returns n done cells of bee, each run for d, finished one after
// another before end.
func doneCells(bee string, firstID, n int, d time.Duration, end time.Time) []*Cell {
	var cs []*Cell
	for i := range n {
		fin := end.Add(-time.Duration(n-i) * time.Hour)
		cs = append(cs, &Cell{ID: firstID + i, Title: "old", Bee: bee, Status: CellDone, Dispatched: fin.Add(-d), Finished: fin})
	}
	return cs
}

func slowFixture(samples int, factor *float64) (*fakeHost, *Config, *State, *Cell) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "working"
	zero := 0
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{CellTimeoutMin: &zero, StallMin: &zero, DigestS: &zero, SlowFactor: factor}}
	cfg.applyDefaults()
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
	}
	st.Cells = doneCells("dev", 1, samples, 10*time.Minute, t0)
	// A slow cell of another bee must not move dev's median.
	st.Cells = append(st.Cells, doneCells("other", 50, 5, 5*time.Hour, t0)...)
	run := &Cell{ID: 100, Title: "work", Bee: "dev", Status: CellRunning, Dispatched: t0}
	st.Cells = append(st.Cells, run)
	return f, cfg, st, run
}

func eventsOf(evs []Event, typ string) []Event {
	var out []Event
	for _, e := range evs {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func TestSlowCellSignal(t *testing.T) {
	t.Run("once_past_three_times_the_median", func(t *testing.T) {
		f, cfg, st, run := slowFixture(5, nil)
		if evs := Tick(f, cfg, st, t0.Add(29*time.Minute)); len(eventsOf(evs, "slow")) != 0 {
			t.Fatalf("slow before 3x the 10m median: %+v", evs)
		}
		evs := eventsOf(Tick(f, cfg, st, t0.Add(30*time.Minute)), "slow")
		if len(evs) != 1 || !strings.Contains(evs[0].Msg, "3.0x the 10m0s median") || !strings.Contains(evs[0].Msg, "last 5 done cells") {
			t.Fatalf("want one slow event at 3x, got %+v", evs)
		}
		if got := f.promptsTo("p-queen"); len(got) != 1 || !strings.Contains(got[0], "cell #100 (dev) has run 30m0s") {
			t.Fatalf("queen prompts: %q", got)
		}
		if evs := Tick(f, cfg, st, t0.Add(2*time.Hour)); len(eventsOf(evs, "slow")) != 0 || run.Status != CellRunning {
			t.Fatalf("slow must fire once and never block: status=%s evs=%+v", run.Status, evs)
		}
	})

	t.Run("median_of_last_ten", func(t *testing.T) {
		f, cfg, st, _ := slowFixture(0, nil)
		// 5 old 1h cells, then 10 newer 10m cells: only the newer count.
		st.Cells = append(doneCells("dev", 200, 5, time.Hour, t0.Add(-24*time.Hour)), st.Cells...)
		st.Cells = append(st.Cells, doneCells("dev", 300, 10, 10*time.Minute, t0)...)
		if evs := eventsOf(Tick(f, cfg, st, t0.Add(31*time.Minute)), "slow"); len(evs) != 1 || !strings.Contains(evs[0].Msg, "last 10 done cells") {
			t.Fatalf("want slow over the last 10 cells, got %+v", evs)
		}
	})

	t.Run("needs_five_samples", func(t *testing.T) {
		f, cfg, st, _ := slowFixture(4, nil)
		if evs := Tick(f, cfg, st, t0.Add(5*time.Hour)); len(eventsOf(evs, "slow")) != 0 {
			t.Fatalf("slow with 4 samples: %+v", evs)
		}
	})

	t.Run("factor_setting_and_off", func(t *testing.T) {
		two := 2.0
		f, cfg, st, _ := slowFixture(5, &two)
		if evs := eventsOf(Tick(f, cfg, st, t0.Add(20*time.Minute)), "slow"); len(evs) != 1 {
			t.Fatalf("slow_factor 2 should fire at 20m, got %+v", evs)
		}
		off := 0.0
		f, cfg, st, _ = slowFixture(5, &off)
		if evs := Tick(f, cfg, st, t0.Add(5*time.Hour)); len(eventsOf(evs, "slow")) != 0 {
			t.Fatalf("slow_factor 0 must be off: %+v", evs)
		}
	})
}

// budgetFixture: bee implementer with budget b, a todo cell #1, and the clock
// at noon local time.
func budgetFixture(b *Budget) (*fakeHost, *Config, *State, *Cell, time.Time) {
	f, st, cell := fixture()
	zero := 0
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo",
		Bees:   map[string]BeeSpec{"implementer": {Harness: "omp", Budget: b}},
		Guards: Guards{DigestS: &zero}}
	cfg.applyDefaults()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	return f, cfg, st, cell, now
}

func TestBudgetCellsPerDay(t *testing.T) {
	f, cfg, st, cell, now := budgetFixture(&Budget{CellsPerDay: 5})
	// 4 cells done this morning, 1 yesterday evening (does not count).
	st.Cells = append(st.Cells, doneCells("implementer", 10, 4, 5*time.Minute, now)...)
	st.Cells = append(st.Cells, doneCells("implementer", 20, 1, 5*time.Minute, dayStart(now))...)

	evs := Tick(f, cfg, st, now)
	if n := eventsOf(evs, "budget_notice"); len(n) != 1 || !strings.Contains(n[0].Msg, "cells 4/5") {
		t.Fatalf("want one 80%% notice, got %+v", evs)
	}
	if cell.Status != CellRunning {
		t.Fatalf("cell 5 of 5 must still dispatch, got %s (%s)", cell.Status, cell.Note)
	}
	// The cell finishes; the next one is held at 5/5.
	cell.Status, cell.Finished = CellDone, now.Add(time.Minute)
	next := &Cell{ID: 2, Title: "more", Bee: "implementer", Status: CellTodo}
	st.Cells = append(st.Cells, next)
	f.prompts = nil
	evs = Tick(f, cfg, st, now.Add(2*time.Minute))
	if next.Status != CellTodo || !strings.HasPrefix(next.Note, budgetNotePrefix) || !strings.Contains(next.Note, "cells 5/5") || !strings.Contains(next.Note, "hive cell resume 2") {
		t.Fatalf("want held todo cell with a note, got %s %q", next.Status, next.Note)
	}
	if len(eventsOf(evs, "budget_held")) != 1 || len(eventsOf(evs, "budget_notice")) != 0 {
		t.Fatalf("want one budget_held and no second notice, got %+v", evs)
	}
	if got := f.promptsTo("p-queen"); len(got) != 1 || !strings.Contains(got[0], "cell #2 (implementer) held") {
		t.Fatalf("queen prompts: %q", got)
	}
	f.prompts = nil
	if evs := Tick(f, cfg, st, now.Add(3*time.Minute)); len(evs) != 0 || len(f.prompts) != 0 || next.Status != CellTodo {
		t.Fatalf("held cell must stay quiet: evs=%+v prompts=%v status=%s", evs, f.prompts, next.Status)
	}

	t.Run("resume_overrides", func(t *testing.T) {
		if _, was, err := resumeCell(f, st, 2, now); err != nil || !strings.HasPrefix(was, budgetNotePrefix) {
			t.Fatalf("resume: was=%q err=%v", was, err)
		}
		if next.Status != CellTodo || next.Note != "" || !next.BudgetOverride {
			t.Fatalf("resume must leave a todo override: %+v", next)
		}
		Tick(f, cfg, st, now.Add(4*time.Minute))
		if next.Status != CellRunning {
			t.Fatalf("overridden cell must dispatch, got %s %q", next.Status, next.Note)
		}
	})
}

func TestBudgetRollsOverAndRaise(t *testing.T) {
	setup := func() (*fakeHost, *Config, *State, *Cell, time.Time) {
		f, cfg, st, cell, now := budgetFixture(&Budget{CellsPerDay: 1})
		st.Cells = append(st.Cells, doneCells("implementer", 10, 1, 5*time.Minute, now)...)
		Tick(f, cfg, st, now)
		if cell.Status != CellTodo || !strings.HasPrefix(cell.Note, budgetNotePrefix) {
			t.Fatalf("setup: want held cell, got %s %q", cell.Status, cell.Note)
		}
		return f, cfg, st, cell, now
	}

	t.Run("next_day", func(t *testing.T) {
		f, cfg, st, cell, now := setup()
		Tick(f, cfg, st, dayStart(now).Add(24*time.Hour+time.Minute))
		if cell.Status != CellRunning || cell.Note != "" {
			t.Fatalf("held cell must start the next day, got %s %q", cell.Status, cell.Note)
		}
		if st.Bees["implementer"].BudgetHeld {
			t.Fatal("hold mark must clear on rollover")
		}
	})

	t.Run("raised_budget", func(t *testing.T) {
		f, cfg, st, cell, now := setup()
		cfg.Bees["implementer"] = BeeSpec{Harness: "omp", Permissions: "yolo", Budget: &Budget{CellsPerDay: 3}}
		Tick(f, cfg, st, now.Add(time.Minute))
		if cell.Status != CellRunning {
			t.Fatalf("raised budget must release the cell, got %s %q", cell.Status, cell.Note)
		}
	})
}

func TestBudgetMinutesPerDay(t *testing.T) {
	f, cfg, st, cell, now := budgetFixture(&Budget{MinutesPerDay: 60})
	// 40m done today, 30m of a cell that started yesterday 23:40 and
	// finished at 00:10 (only 10m count): 50m of 60m.
	st.Cells = append(st.Cells, doneCells("implementer", 10, 1, 40*time.Minute, now)...)
	mid := dayStart(now)
	st.Cells = append(st.Cells, &Cell{ID: 20, Bee: "implementer", Status: CellDone, Dispatched: mid.Add(-20 * time.Minute), Finished: mid.Add(10 * time.Minute)})
	// A blocked cell has no end time: it does not count.
	st.Cells = append(st.Cells, &Cell{ID: 21, Bee: "implementer", Status: CellBlocked, Dispatched: now.Add(-3 * time.Hour)})
	if u := beeBudgetUse(st, "implementer", now); int(u.minutes) != 50 || u.cells != 2 {
		t.Fatalf("usage: %+v, want 50 minutes and 2 cells", u)
	}
	evs := Tick(f, cfg, st, now)
	if n := eventsOf(evs, "budget_notice"); len(n) != 1 || !strings.Contains(n[0].Msg, "minutes 50/60") {
		t.Fatalf("want 80%% minutes notice, got %+v", evs)
	}
	if cell.Status != CellRunning {
		t.Fatalf("under 100%% the cell dispatches, got %s", cell.Status)
	}
	// The running cell counts up to now: 10 more minutes reaches 100%.
	next := &Cell{ID: 2, Title: "more", Bee: "implementer", Status: CellTodo}
	st.Cells = append(st.Cells, next)
	cell.Status, cell.Finished = CellDone, now.Add(10*time.Minute)
	Tick(f, cfg, st, now.Add(10*time.Minute))
	if next.Status != CellTodo || !strings.Contains(next.Note, "minutes 60/60") {
		t.Fatalf("want held at 60/60 minutes, got %s %q", next.Status, next.Note)
	}
}

func TestBudgetConfig(t *testing.T) {
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo",
		Queen: BeeSpec{Harness: "omp", Budget: &Budget{CellsPerDay: 1}},
		Bees:  map[string]BeeSpec{"dev": {Harness: "omp", Budget: &Budget{CellsPerDay: -1}}}}
	neg := -1.0
	cfg.Guards.SlowFactor = &neg
	cfg.applyDefaults()
	err := cfg.Validate()
	for _, want := range []string{"bees.dev.budget.cells_per_day: must be >= 0", "queen: comb, dormant, reserve, context and budget are not allowed", "guards.slow_factor: must be >= 0"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q in %v", want, err)
		}
	}
}
