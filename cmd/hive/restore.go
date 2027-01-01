package main

// After its server restarts (a machine reset) herdr resumes a pane's session
// with a bare `omp --resume=PATH` or `agy --conversation ID` in a new shell.
// That drops every launch flag (issue 91) and every variable hive set on the
// tab: the bee command guard, the push guard and hive on PATH (issue 95). A
// running process cannot get them back, so hive tells such a process by its
// resume flag and starts the bee again in a new tab.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
)

// resumeFlags make omp or agy go on with an earlier session; hive passes none.
var resumeFlags = []string{"resume", "restore", "session", "conversation", "continue"}

// restored reports whether the harness in w's pane is not the process hive
// started but one that resumed a session there. A bee without a launch record
// (an adopted session) never counts.
func restored(h Host, w *Bee) bool {
	if h == nil || w.Launch == nil {
		return false
	}
	info, err := h.AgentInfo(w.Agent)
	if err != nil || info == nil {
		return false
	}
	argv, err := h.PaneArgv(info.PaneID)
	if err != nil || len(argv) == 0 || filepath.Base(argv[0]) != w.Harness {
		return false
	}
	return slices.ContainsFunc(resumeFlags, func(f string) bool {
		return mentionsFlag(argv[1:], f) && !mentionsFlag(w.Launch.Args, f)
	})
}

// restoredWhat says what is wrong with a restored bee.
const restoredWhat = "runs a resumed session without hive's launch flags and guards"

// verifying reports whether the verify command of a cell of bee runs now.
func verifying(st *State, bee string) bool {
	return st != nil && slices.ContainsFunc(st.Cells, func(t *Cell) bool {
		return t.Bee == bee && t.Status == CellRunning && t.VerifyStatus == "running"
	})
}

// syncRestored restarts restored bee w while its pane is idle. A cell it runs
// or is blocked on stays as it is; the keeper sends a running one to the new
// session. A working bee and the queen are left as they are.
func syncRestored(h Host, c *Config, st *State, w *Bee) (string, error) {
	if w.Bee == "queen" {
		return "the queen " + restoredWhat + "; restart her pane yourself (hive does not restart the queen)", nil
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return fmt.Sprintf("%s is gone; `hive spawn %s` starts it", w.Bee, w.Bee), nil
	}
	if (status != "idle" && status != "done") || verifying(st, w.Bee) {
		return fmt.Sprintf("%s %s; not restarted: it is working (run `hive bee sync %s` once it is idle)", w.Bee, restoredWhat, w.Bee), nil
	}
	old := w.Started
	if err := restartBee(h, c, st, w); err != nil {
		return "", fmt.Errorf("restart resumed %s: %w", w.Bee, err)
	}
	line := fmt.Sprintf("restarted %s: it ran a resumed session without hive's launch flags and guards", w.Bee)
	for _, t := range st.Cells {
		if t.Bee != w.Bee || (t.Status != CellRunning && t.Status != CellBlocked) {
			continue
		}
		// A cell sent by a hive from before Cell.Session has none: it was sent
		// to the session that just ended.
		if t.Session.IsZero() {
			t.Session = old
		}
		if t.Status == CellRunning {
			line += fmt.Sprintf("; the keeper sends cell #%d to the new session", t.ID)
			if t.Hold != "" {
				line += " after `hive cell resume " + strconv.Itoa(t.ID) + "`"
			}
		}
	}
	return line, nil
}

// restoredNote is the line hive status and bee list print for a restored bee.
func restoredNote(bee string) string {
	line := "* " + bee + " " + restoredWhat
	if bee == "queen" {
		return line + "; restart her pane yourself"
	}
	return line + fmt.Sprintf(" (`hive bee sync %s` restarts it while it is idle)", bee)
}
