package main

import (
	"flag"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func parseCellFilter(t *testing.T, args ...string) (*cellFilter, error) {
	t.Helper()
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	f := addCellFilterFlags(fs)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return f, f.check()
}

func cellIDs(cells []*Cell) []int {
	ids := make([]int, len(cells))
	for i, c := range cells {
		ids[i] = c.ID
	}
	return ids
}

func TestCellFilter(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	cells := []*Cell{
		{ID: 1, Status: CellDone, Created: ago(72 * time.Hour), Finished: ago(70 * time.Hour)},
		{ID: 2, Status: CellCancelled, Created: ago(50 * time.Hour)}, // finished before Finished existed
		{ID: 3, Status: CellBlocked, Created: ago(90 * time.Hour)},
		{ID: 4, Status: CellDone, Created: ago(30 * time.Hour), Finished: ago(2 * time.Hour)},
		{ID: 5, Status: CellRunning, Created: ago(time.Hour)},
		{ID: 6, Status: CellTodo, Created: ago(time.Minute)},
		{ID: 7, Status: CellDone, Created: ago(40 * time.Hour), Dispatched: ago(20 * time.Hour)},
	}
	cases := []struct {
		args   []string
		want   []int
		hidden string
	}{
		{nil, []int{3, 4, 5, 6, 7}, "2 older cells hidden, --all to show"},
		{[]string{"--all"}, []int{1, 2, 3, 4, 5, 6, 7}, ""},
		{[]string{"--since", "3h"}, []int{3, 4, 5, 6}, "3 older cells hidden, --all to show"},
		{[]string{"--status", "running,todo"}, []int{5, 6}, "5 cells hidden by --status/--since/-n"},
		{[]string{"--all", "--status", "done"}, []int{1, 4, 7}, "4 cells hidden by --status/--since/-n"},
		{[]string{"--all", "-n", "2"}, []int{6, 7}, "5 cells hidden by --status/--since/-n"},
		{[]string{"-n", "1"}, []int{7}, "6 cells hidden by --status/--since/-n"},
	}
	for _, tc := range cases {
		f, err := parseCellFilter(t, tc.args...)
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		shown, hidden := f.pick(cells, now)
		if got := cellIDs(shown); !slices.Equal(got, tc.want) {
			t.Errorf("%v: shown %v, want %v", tc.args, got, tc.want)
		}
		if note := f.hiddenNote(hidden); note != tc.hidden {
			t.Errorf("%v: note %q, want %q", tc.args, note, tc.hidden)
		}
	}
	for _, bad := range [][]string{
		{"--status", "running,finished"},
		{"--since", "yesterday"},
		{"--since", "-1h"},
		{"--all", "--since", "2h"},
		{"-n", "-1"},
	} {
		if _, err := parseCellFilter(t, bad...); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestPrintFilteredCellsPrintsOnlyTheNoteWhenEveryCellIsHidden(t *testing.T) {
	now := time.Now()
	st := &State{Cells: []*Cell{{ID: 1, Bee: "dev", Title: "old", Status: CellDone, Finished: now.Add(-48 * time.Hour)}}}
	f, _ := parseCellFilter(t)
	out := captureStdout(t, func() { printFilteredCells(st, nil, f, now, true) })
	if out != "\n1 older cell hidden, --all to show\n" {
		t.Fatalf("out = %q", out)
	}
	f, _ = parseCellFilter(t, "--all")
	if out := captureStdout(t, func() { printFilteredCells(st, nil, f, now, false) }); !strings.Contains(out, "#1") || strings.Contains(out, "hidden") {
		t.Fatalf("--all out = %q", out)
	}
}

func TestTransitionRecordsFinished(t *testing.T) {
	c := &Cell{ID: 1, Status: CellRunning}
	if err := c.transition(CellBlocked); err != nil || !c.Finished.IsZero() {
		t.Fatalf("blocked: err %v finished %v", err, c.Finished)
	}
	if err := c.transition(CellDone); err != nil || c.Finished.IsZero() {
		t.Fatalf("done: err %v finished %v", err, c.Finished)
	}
}
