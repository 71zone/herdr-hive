package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Budget is bees.<bee>.budget: a daily cap on how many cells the bee starts
// and how many minutes its cells run, per local calendar day. Zero or an
// omitted field sets no limit on that axis. Only the cell start and end
// times hive records count; provider token usage is never read.
type Budget struct {
	CellsPerDay   int `yaml:"cells_per_day,omitempty"`
	MinutesPerDay int `yaml:"minutes_per_day,omitempty"`
}

const (
	slowWindow       = 10         // done cells of the bee the median is taken over
	slowMinSamples   = 5          // fewer done cells than this: no slow notice
	budgetNoticeAt   = 0.8        // share of a budget that tells the queen once
	budgetNotePrefix = "budget: " // note of a todo cell held by its bee's budget
)

// SlowFactor is guards.slow_factor: a running cell past this many times the
// median of its bee's last done cells tells the queen once. Zero is off.
func (c *Config) SlowFactor() float64 {
	if c != nil && c.Guards.SlowFactor != nil {
		return *c.Guards.SlowFactor
	}
	return defaultSlowFactor
}

// beeBudget is the bee's budget when it limits anything, else nil.
func (c *Config) beeBudget(bee string) *Budget {
	if c == nil {
		return nil
	}
	b := c.Bees[bee].Budget
	if b == nil || (b.CellsPerDay <= 0 && b.MinutesPerDay <= 0) {
		return nil
	}
	return b
}

// beeMedian is the median run time (dispatch to finish) of the last
// slowWindow done cells of bee, and how many cells it is taken over.
func beeMedian(st *State, bee string) (time.Duration, int) {
	var done []*Cell
	for _, c := range st.Cells {
		if c.Bee == bee && c.Status == CellDone && !c.Dispatched.IsZero() && c.Finished.After(c.Dispatched) {
			done = append(done, c)
		}
	}
	sort.Slice(done, func(i, j int) bool { return done[i].Finished.After(done[j].Finished) })
	if len(done) > slowWindow {
		done = done[:slowWindow]
	}
	if len(done) == 0 {
		return 0, 0
	}
	ds := make([]float64, len(done))
	for i, c := range done {
		ds[i] = float64(c.Finished.Sub(c.Dispatched))
	}
	sort.Float64s(ds)
	return time.Duration(percentile(ds, 0.5)), len(ds)
}

// checkSlow tells the queen once per cell when a running cell has run
// guards.slow_factor times the median of its bee's last done cells. It never
// blocks; it needs slowMinSamples done cells of the bee.
func (k *tick) checkSlow(t *Cell) {
	f := k.cfg.SlowFactor()
	if t.SlowWarned || f <= 0 || t.Dispatched.IsZero() {
		return
	}
	med, n := beeMedian(k.st, t.Bee)
	if n < slowMinSamples || med <= 0 {
		return
	}
	ran := k.now.Sub(t.Dispatched)
	if float64(ran) < f*float64(med) {
		return
	}
	t.SlowWarned = true
	msg := fmt.Sprintf("cell #%d (%s) has run %s, %.1fx the %s median of the bee's last %d done cells (guards.slow_factor %g); check whether it is stuck",
		t.ID, t.Bee, ran.Round(time.Second), float64(ran)/float64(med), med.Round(time.Second), n, f)
	k.emit(t, "slow", msg)
	k.tellQueen("slow", "[hive] "+msg)
}

// dayStart is local midnight of the day now falls in: budgets roll over
// then.
func dayStart(now time.Time) time.Time {
	l := now.In(time.Local)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.Local)
}

// budgetUse is what a bee used of its budget today.
type budgetUse struct {
	cells   int     // cells dispatched today
	minutes float64 // minutes its cells ran today
}

// beeBudgetUse counts the cells of bee dispatched since local midnight and
// the minutes its cells ran since then: a running cell up to now, a done or
// cancelled cell up to when it finished. A blocked cell has no recorded end
// and counts once it is done or cancelled.
func beeBudgetUse(st *State, bee string, now time.Time) budgetUse {
	day := dayStart(now)
	var u budgetUse
	for _, c := range st.Cells {
		if c.Bee != bee || c.Dispatched.IsZero() {
			continue
		}
		if !c.Dispatched.Before(day) {
			u.cells++
		}
		var end time.Time
		switch c.Status {
		case CellRunning:
			end = now
		case CellDone, CellCancelled:
			end = c.Finished
		default:
			continue
		}
		start := c.Dispatched
		if start.Before(day) {
			start = day
		}
		if end.After(start) {
			u.minutes += end.Sub(start).Minutes()
		}
	}
	return u
}

// ratio is the largest share of a limit u uses.
func (b *Budget) ratio(u budgetUse) float64 {
	r := 0.0
	if b.CellsPerDay > 0 {
		r = max(r, float64(u.cells)/float64(b.CellsPerDay))
	}
	if b.MinutesPerDay > 0 {
		r = max(r, u.minutes/float64(b.MinutesPerDay))
	}
	return r
}

// describe reads u against each limit b sets: "cells 4/5 minutes 96/120".
func (b *Budget) describe(u budgetUse) string {
	var parts []string
	if b.CellsPerDay > 0 {
		parts = append(parts, fmt.Sprintf("cells %d/%d", u.cells, b.CellsPerDay))
	}
	if b.MinutesPerDay > 0 {
		parts = append(parts, fmt.Sprintf("minutes %d/%d", int(u.minutes), b.MinutesPerDay))
	}
	return strings.Join(parts, " ")
}

// checkBudgets tells the queen once when a bee reaches 80% of its budget.
// The marks clear when usage drops below 80% or 100% again (a new day, or a
// raised budget), so the next crossing is told again.
func (k *tick) checkBudgets() {
	for _, name := range sortedBees(k.st) {
		w := k.st.Bees[name]
		b := k.cfg.beeBudget(name)
		if b == nil {
			w.BudgetNoticed, w.BudgetHeld = false, false
			continue
		}
		u := beeBudgetUse(k.st, name, k.now)
		r := b.ratio(u)
		if r < budgetNoticeAt {
			w.BudgetNoticed = false
		}
		if r < 1 {
			w.BudgetHeld = false
		}
		if r < budgetNoticeAt || w.BudgetNoticed {
			continue
		}
		w.BudgetNoticed = true
		if r >= 1 {
			continue // the hold notice tells the queen when a cell waits
		}
		msg := fmt.Sprintf("bee %s used 80%% of its daily budget (%s); at 100%% its new cells stay todo until the day rolls over", name, b.describe(u))
		k.evs = append(k.evs, Event{Time: k.now, Type: "budget_notice", Bee: name, Msg: msg})
		k.tellQueen("budget", "[hive] "+msg)
	}
}

// budgetHold keeps todo cell t from dispatch while its bee is at or past
// 100% of its budget, with a note that says why and how to go on. The queen
// hears it once per bee until usage drops below 100%. hive cell resume on
// the cell (BudgetOverride) lets it start anyway.
func (k *tick) budgetHold(w *Bee, t *Cell) bool {
	b := k.cfg.beeBudget(t.Bee)
	held := strings.HasPrefix(t.Note, budgetNotePrefix)
	if b == nil || t.BudgetOverride {
		if held {
			t.Note = ""
		}
		return false
	}
	u := beeBudgetUse(k.st, t.Bee, k.now)
	if b.ratio(u) < 1 {
		if held {
			t.Note = ""
		}
		return false
	}
	note := fmt.Sprintf("%sbee %s used its daily budget (%s); the cell stays todo until the day rolls over (local midnight), `hive bee set %s budget.cells_per_day=N` or `budget.minutes_per_day=N` raises it, `hive cell resume %d` starts it anyway",
		budgetNotePrefix, t.Bee, b.describe(u), t.Bee, t.ID)
	if !held {
		k.emit(t, "budget_held", note)
	}
	t.Note = note
	if !w.BudgetHeld {
		w.BudgetHeld = true
		k.tellQueen("budget", fmt.Sprintf("[hive] cell #%d (%s) held: %s", t.ID, t.Bee, strings.TrimPrefix(note, budgetNotePrefix)))
	}
	return true
}
