package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Issue #106: a quota stop leaves a held cell on its bee with its hold.
func TestSwarmKeepsHeldCell(t *testing.T) {
	for _, hold := range []string{holdPaused, holdStopped, holdStoppedQuiet} {
		k, _, _ := swarmSetup(t)
		one := k.st.cell(1)
		one.Hold = hold
		k.swarm("a", "out of quota")
		if one.Bee != "a" || one.Status != CellRunning || one.Hold != hold {
			t.Fatalf("held cell moved: %+v", one)
		}
	}
}

// Issue #106: commits carried from a detached HEAD are named.
func TestSwarmNamesDetachedCommits(t *testing.T) {
	k, _, bees := swarmSetup(t)
	runGit(t, bees["a"].CWD, "checkout", "-q", "--detach")
	commitAs(t, bees["a"].CWD, "d.txt", "d\n", "feat: detached work")
	k.swarm("a", "out of quota")
	msg := eventMsg(k.evs, "swarm")
	if !strings.Contains(msg, "only on a detached HEAD") || !strings.Contains(msg, "feat: detached work") {
		t.Fatalf("swarm message = %q", msg)
	}
}

// Issue #106: the notice for a held cell says it is sent after resume.
func TestRestoreNoticeForHeldCell(t *testing.T) {
	f, cfg, st, w := restoredBee(t, "omp", "omp", "--resume=/sessions/s.jsonl")
	st.Cells = []*Cell{{ID: 1, Title: "work", Bee: "w1", Status: CellRunning, Hold: holdPaused, Dispatched: time.Now()}}
	line, err := syncLine(f, cfg, st, w)
	if err != nil || !strings.Contains(line, "after `hive cell resume 1`") {
		t.Fatalf("line = %q, %v", line, err)
	}
}

// Issue #106: a report older than the dispatch of a cell without a recorded
// stamp is not that cell's work.
func TestOldReportOfUnstampedCellDoesNotCount(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	report := filepath.Join(t.TempDir(), "report.md")
	mustWriteFile(t, report, []byte("old"), 0o644)
	old := t0.Add(-time.Hour)
	if err := os.Chtimes(report, old, old); err != nil {
		t.Fatal(err)
	}
	cell.NoCommit, cell.Report, cell.SawWorking, cell.Dispatched = true, report, true, t0
	cell.ReportStamped = false // sent by an older hive
	for i := 1; i <= 3; i++ {
		Tick(f, cfg, st, t0.Add(time.Duration(i)*time.Minute))
	}
	if cell.Status == CellDone {
		t.Fatalf("old report closed the cell: %+v", cell)
	}
}
