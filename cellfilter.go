package main

import (
	"flag"
	"fmt"
	"strings"
	"time"
)

// defaultCellSince is how long hive status and hive cell list keep showing a
// done or cancelled cell.
const defaultCellSince = 24 * time.Hour

var cellStatuses = []string{CellTodo, CellRunning, CellBlocked, CellDone, CellCancelled}

// cellFilter is the cell selection of hive status and hive cell list. With no
// flags it shows every todo, running and blocked cell and the cells that
// became done or cancelled in the last 24h.
type cellFilter struct {
	all      bool
	statuses []string
	since    time.Duration
	sinceSet bool
	last     int
}

func addCellFilterFlags(fs *flag.FlagSet) *cellFilter {
	f := &cellFilter{since: defaultCellSince}
	fs.BoolVar(&f.all, "all", false, "")
	fs.Func("status", "", func(v string) error {
		for _, s := range strings.Split(v, ",") {
			s = strings.TrimSpace(s)
			if !contains(cellStatuses, s) {
				return fmt.Errorf("must be a comma-separated list of %s, got %q", strings.Join(cellStatuses, ", "), s)
			}
			f.statuses = append(f.statuses, s)
		}
		return nil
	})
	fs.Func("since", "", func(v string) error {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return fmt.Errorf("must be a positive duration such as 24h or 90m, got %q", v)
		}
		f.since, f.sinceSet = d, true
		return nil
	})
	fs.IntVar(&f.last, "n", 0, "")
	return f
}

// check rejects flag combinations that parse but make no sense.
func (f *cellFilter) check() error {
	if f.all && f.sinceSet {
		return flagError{fmt.Errorf("--all shows cells of any age; use --all or --since, not both")}
	}
	if f.last < 0 {
		return flagError{fmt.Errorf("-n must be 0 (no limit) or more, got %d", f.last)}
	}
	return nil
}

// pick returns the cells to show, in state order, and how many it hid.
func (f *cellFilter) pick(cells []*Cell, now time.Time) ([]*Cell, int) {
	var shown []*Cell
	for _, c := range cells {
		if len(f.statuses) > 0 && !contains(f.statuses, c.Status) {
			continue
		}
		if !f.all && (c.Status == CellDone || c.Status == CellCancelled) && now.Sub(cellFinishedAt(c)) > f.since {
			continue
		}
		shown = append(shown, c)
	}
	if f.last > 0 && len(shown) > f.last {
		shown = shown[len(shown)-f.last:]
	}
	return shown, len(cells) - len(shown)
}

// hiddenNote is the summary line under the cell table; "" when nothing is
// hidden.
func (f *cellFilter) hiddenNote(hidden int) string {
	if hidden == 0 {
		return ""
	}
	noun := "cells"
	if hidden == 1 {
		noun = "cell"
	}
	if !f.all && len(f.statuses) == 0 && f.last == 0 {
		return fmt.Sprintf("%d older %s hidden, --all to show", hidden, noun)
	}
	return fmt.Sprintf("%d %s hidden by --status/--since/-n", hidden, noun)
}

// cellFinishedAt is when a done or cancelled cell finished. A cell that
// finished before hive recorded Finished uses its newest known time.
func cellFinishedAt(c *Cell) time.Time {
	if !c.Finished.IsZero() {
		return c.Finished
	}
	t := c.Created
	for _, o := range []time.Time{c.Dispatched, c.LastScreenAt, c.BlockedSince} {
		if o.After(t) {
			t = o
		}
	}
	return t
}

// printFilteredCells prints the cells f picks and the hidden-cells note.
// lead prints a blank line before any output.
func printFilteredCells(st *State, live map[string]beeLive, f *cellFilter, now time.Time, lead bool) {
	shown, hidden := f.pick(st.Cells, now)
	note := f.hiddenNote(hidden)
	if lead && (len(shown) > 0 || note != "") {
		fmt.Println()
	}
	if len(shown) > 0 {
		printCells(st, shown, live)
	}
	if note != "" {
		fmt.Println(note)
	}
}
