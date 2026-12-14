package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"text/tabwriter"
	"time"
)

type GateStats struct {
	Compact int `json:"compact"`
	Reset   int `json:"reset"`
	Keep    int `json:"keep"`
}

type StatsSummary struct {
	CellsDone     int       `json:"cells_done"`
	CycleSamples  int       `json:"cycle_samples"`
	MedianMin     *float64  `json:"median_min"`
	P90Min        *float64  `json:"p90_min"`
	NudgeSamples  int       `json:"nudge_samples"`
	NudgesPerCell *float64  `json:"nudges_per_cell"`
	Blocked       int       `json:"blocked"`
	Cancelled     int       `json:"cancelled"`
	QuotaHits     int       `json:"quota_hits"`
	Gate          GateStats `json:"gate"`
}

type BeeStats struct {
	Bee string `json:"bee"`
	StatsSummary
}

type StatsReport struct {
	Since   string       `json:"since,omitempty"`
	Bee     string       `json:"bee,omitempty"`
	Overall StatsSummary `json:"overall"`
	Bees    []BeeStats   `json:"bees"`
}

type statsAccum struct {
	cellsDone    int
	cyclesMin    []float64
	nudgeSum     int
	nudgeSamples int
	blocked      int
	cancelled    int
	quotaHits    int
	gate         GateStats
}

func (a *statsAccum) add(e Event) {
	switch e.Type {
	case "done":
		a.cellsDone++
		if e.DurationS != nil {
			a.cyclesMin = append(a.cyclesMin, *e.DurationS/60.0)
		}
		if e.Nudges != nil {
			a.nudgeSum += *e.Nudges
			a.nudgeSamples++
		}
	case "blocked":
		a.blocked++
	case "cancelled":
		a.cancelled++
	case "quota_hit":
		a.quotaHits++
	case "gate_compact":
		a.gate.Compact++
	case "gate_reset":
		a.gate.Reset++
	case "gate_keep":
		a.gate.Keep++
	}
}

func (a *statsAccum) summarize() StatsSummary {
	s := StatsSummary{
		CellsDone:    a.cellsDone,
		CycleSamples: len(a.cyclesMin),
		NudgeSamples: a.nudgeSamples,
		Blocked:      a.blocked,
		QuotaHits:    a.quotaHits,
		Cancelled:    a.cancelled,
		Gate:         a.gate,
	}
	if len(a.cyclesMin) > 0 {
		sorted := append([]float64(nil), a.cyclesMin...)
		sort.Float64s(sorted)
		med := round3(percentile(sorted, 0.5))
		p90 := round3(percentile(sorted, 0.9))
		s.MedianMin = &med
		s.P90Min = &p90
	}
	if a.nudgeSamples > 0 {
		avg := round3(float64(a.nudgeSum) / float64(a.nudgeSamples))
		s.NudgesPerCell = &avg
	}
	return s
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// percentile computes the p-th quantile (0 <= p <= 1) of a non-empty ascending
// slice using linear interpolation.
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo] + frac*(sorted[hi]-sorted[lo])
}

func computeStats(evs []Event, since time.Duration, beeFilter string, now time.Time) StatsReport {
	var cutoff time.Time
	if since > 0 {
		cutoff = now.Add(-since)
	}
	var overall statsAccum
	byBee := map[string]*statsAccum{}

	for _, e := range evs {
		if !cutoff.IsZero() && e.Time.Before(cutoff) {
			continue
		}
		if beeFilter != "" && e.Bee != beeFilter {
			continue
		}
		overall.add(e)
		if e.Bee != "" {
			b, ok := byBee[e.Bee]
			if !ok {
				b = &statsAccum{}
				byBee[e.Bee] = b
			}
			b.add(e)
		}
	}

	names := make([]string, 0, len(byBee))
	for name := range byBee {
		names = append(names, name)
	}
	sort.Strings(names)

	bees := make([]BeeStats, 0, len(names))
	for _, name := range names {
		bees = append(bees, BeeStats{
			Bee:          name,
			StatsSummary: byBee[name].summarize(),
		})
	}

	rep := StatsReport{
		Bee:     beeFilter,
		Overall: overall.summarize(),
		Bees:    bees,
	}
	if since > 0 {
		rep.Since = since.String()
	}
	return rep
}

func formatStats(w io.Writer, rep StatsReport) {
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "BEE\tDONE\tMED(m)\tP90(m)\tNUDGES/CELL\tBLOCKED\tCANCELLED\tQUOTA\tGATE(C/R/K)")
	row := func(name string, s StatsSummary) {
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d/%d/%d\n",
			name,
			s.CellsDone,
			fmtOptFloat(s.MedianMin),
			fmtOptFloat(s.P90Min),
			fmtOptFloat(s.NudgesPerCell),
			s.Blocked,
			s.Cancelled,
			s.QuotaHits,
			s.Gate.Compact, s.Gate.Reset, s.Gate.Keep,
		)
	}
	for _, b := range rep.Bees {
		row(b.Bee, b.StatsSummary)
	}
	row("overall", rep.Overall)
	_ = tw.Flush()
}

func fmtOptFloat(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f", *v)
}

func cmdStats(args []string) error {
	c := newCommon("stats")
	jsonOut := c.fs.Bool("json", false, "")
	sinceFlag := c.fs.String("since", "", "")
	beeFlag := c.fs.String("bee", "", "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	var since time.Duration
	if *sinceFlag != "" && *sinceFlag != "all" {
		d, err := time.ParseDuration(*sinceFlag)
		if err != nil {
			return fmt.Errorf("--since: want a duration like 8h or all")
		}
		if d < 0 {
			return fmt.Errorf("--since: duration must be non-negative")
		}
		since = d
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	evs := readEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"))
	rep := computeStats(evs, since, *beeFlag, time.Now().UTC())
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	formatStats(os.Stdout, rep)
	return nil
}
