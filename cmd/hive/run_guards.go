package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func resolvePathKey(p string) string {
	c := filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(c); err == nil {
		return r
	}
	return c
}

// cancelCell marks a todo, running, or blocked cell as cancelled. When a
// running cell is cancelled, the bee's current HEAD (and child repo HEADs)
// is recorded so later ticks can detect rogue commits.
//
// A commit after an interrupt still belongs to cancelled work, not a rogue bee.
func cancelCell(h Host, st *State, id int, note string, stop bool) (bee, warn string, err error) {
	t := st.cell(id)
	if t == nil {
		return "", "", fmt.Errorf("cell #%d: not found", id)
	}
	if t.Status == CellDone || t.Status == CellCancelled {
		return "", "", fmt.Errorf("cell #%d is already %s", id, t.Status)
	}
	wasRunning := t.Status == CellRunning
	if err := t.transition(CellCancelled); err != nil {
		return "", "", err
	}
	t.VerifyStatus = ""
	t.VerifyStarted = time.Time{}
	if note != "" {
		t.Note = note
	} else if t.Note == "" {
		t.Note = "cancelled"
	}
	if wasRunning {
		if w, ok := st.Bees[t.Bee]; ok {
			recordBeeIdleHEAD(h, w)
			if s, err := h.AgentStatus(w.Agent); err != nil {
				warn = fmt.Sprintf("could not check bee %s: %v; check its tab", w.Bee, err)
			} else if s == "working" {
				w.CancelledWorking = id
				warn = cancelWorkingNote(h, w, id, stop)
			}
		}
	}
	return t.Bee, warn, nil
}

func interruptBee(h Host, w *Bee) error {
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return fmt.Errorf("checking bee %s: %w", w.Bee, err)
	}
	if status != "working" {
		return fmt.Errorf("bee %s is %s, not working; no Escape sent", w.Bee, status)
	}
	if err := h.AgentSendKeys(w.Agent, "Escape"); err != nil {
		return fmt.Errorf("sending Escape to bee %s failed: %w", w.Bee, err)
	}
	return nil
}

// The caller holds the project lock through the key send so the keeper cannot
// dispatch another cell between the ownership check and Escape.
func retryInterrupt(h Host, st *State, t *Cell) error {
	w, err := beeOf(st, t.Bee)
	if err != nil {
		return err
	}
	last := w.LastDispatch
	for _, other := range st.Cells {
		if other.Bee != t.Bee || other.ID == t.ID {
			continue
		}
		if other.Status == CellRunning {
			return fmt.Errorf("bee %s runs cell #%d, not #%d; no Escape sent", t.Bee, other.ID, t.ID)
		}
		// Older state has no last_dispatch. Cell IDs do not give dispatch order.
		if last == 0 && !other.Dispatched.IsZero() && !other.Dispatched.Before(t.Dispatched) {
			last = other.ID
		}
	}
	if last != 0 && last != t.ID {
		return fmt.Errorf("bee %s has another dispatch (cell #%d); no Escape sent", t.Bee, last)
	}
	if last == 0 && t.Dispatched.IsZero() && w.CancelledWorking != t.ID {
		return fmt.Errorf("cell #%d has no recorded dispatch to bee %s; no Escape sent", t.ID, t.Bee)
	}
	return interruptBee(h, w)
}

// cancelWorkingNote interrupts a working bee when stop is set and returns the
// line cell cancel prints about it.
func cancelWorkingNote(h Host, w *Bee, id int, stop bool) string {
	after := fmt.Sprintf("a commit it makes for cell #%d is reported as cancelled_commit, not rogue_commit; check the comb before its next cell (`hive reset %s` clears its context)", id, w.Bee)
	if !stop {
		return fmt.Sprintf("warning: bee %s is still working on cell #%d and keeps running; `hive cell cancel %d --stop` (or Escape in its tab) interrupts it; %s", w.Bee, id, id, after)
	}
	if err := h.AgentSendKeys(w.Agent, "Escape"); err != nil {
		return fmt.Sprintf("warning: bee %s is still working on cell #%d; sending Escape failed (%v), so press Escape in its tab; %s", w.Bee, id, err, after)
	}
	return fmt.Sprintf("sent Escape to bee %s to interrupt cell #%d; %s", w.Bee, id, after)
}

// holdText says why running cell t is held open, "" when it is not.
func holdText(t *Cell) string {
	switch {
	case t.Status != CellRunning || t.Hold == "":
		return ""
	case t.Hold == holdPaused:
		return fmt.Sprintf("paused: `hive cell resume %d` releases it", t.ID)
	}
	return "stopped by `hive stop`: held until the bee works again"
}

// pauseCell holds a running cell: it stays running, so its bee gets no other
// cell, and the keeper does not finish, nudge or verify it until resumeCell.
func pauseCell(st *State, id int) (bee string, err error) {
	t := st.cell(id)
	if t == nil {
		return "", fmt.Errorf("cell #%d: not found", id)
	}
	if t.Status != CellRunning {
		return "", fmt.Errorf("cell #%d is %s; only a running cell can be paused", id, t.Status)
	}
	t.Hold = holdPaused
	return t.Bee, nil
}

// releaseHold ends a hive stop hold on running cell t. The timeout clock and
// the stall watch start over, so the held time does not count against it.
func (t *Cell) releaseHold(now time.Time) {
	t.Hold, t.Dispatched, t.TimeoutWarned = "", now, false
	t.StallWarned, t.StallTold, t.LastScreen, t.LastScreenAt = false, false, "", time.Time{}
}

// releaseStop ends the hold hive stop put on the bee's cell, as a new prompt
// to the bee starts its work again. A paused cell stays paused.
func releaseStop(st *State, bee string, now time.Time) {
	for _, t := range st.Cells {
		if t.Bee == bee && t.Status == CellRunning && (t.Hold == holdStopped || t.Hold == holdStoppedQuiet) {
			t.releaseHold(now)
			t.SawWorking, t.GraceSince = false, now
		}
	}
}

// resumeCell undoes a block or a hold. A cell blocked after dispatch goes back
// to running on its bee; one blocked before dispatch goes back to todo; a
// paused or stopped cell stays running, as does a running cell whose bee runs
// a new session (the keeper resends its text). It clears the note and the guard
// state that raised a block: the timeout clock restarts, the stall, slow,
// busy, hook and nudge counters reset, and the push snapshot is taken again so
// remote refs that already moved do not block the cell again. A todo cell held
// by its bee's budget stays todo and may start on the next tick anyway
// (BudgetOverride). It returns the bee and what the cell was blocked or held
// for.
func resumeCell(h Host, st *State, id int, now time.Time) (bee, was string, err error) {
	t := st.cell(id)
	if t == nil {
		return "", "", fmt.Errorf("cell #%d: not found", id)
	}
	if t.Status == CellTodo && strings.HasPrefix(t.Note, budgetNotePrefix) {
		was, t.Note, t.BudgetOverride = t.Note, "", true
		return t.Bee, was, nil
	}
	held := holdText(t)
	lost := t.Status == CellRunning && st.Bees[t.Bee] != nil && t.lostSession(st.Bees[t.Bee])
	if t.Status != CellBlocked && held == "" && !lost {
		return "", "", fmt.Errorf("cell #%d is %s, not blocked; only a blocked, paused or stopped cell, a running cell whose bee runs a new session, or a todo cell held by its bee's budget, can resume", id, t.Status)
	}
	w, ok := st.Bees[t.Bee]
	if !ok {
		return "", "", fmt.Errorf("cell #%d: bee %q is not running; start it with `hive spawn %s` or cancel the cell", id, t.Bee, t.Bee)
	}
	if w.Exhausted {
		return "", "", fmt.Errorf("cell #%d: bee %q is exhausted (%s); run `hive revive %s` first or cancel the cell", id, t.Bee, w.ExhaustedNote, t.Bee)
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return "", "", fmt.Errorf("cell #%d: bee %q is dead (agent %s: %v); cancel the cell", id, t.Bee, w.Agent, err)
	}
	for _, c := range st.Cells {
		if c.Bee == t.Bee && c.ID != t.ID && c.Status == CellRunning {
			return "", "", fmt.Errorf("cell #%d: bee %q already runs cell #%d", id, t.Bee, c.ID)
		}
	}
	was = t.Note
	to := CellRunning
	if held != "" {
		was = held
	} else if t.Status == CellBlocked && t.Dispatched.IsZero() {
		to = CellTodo
	}
	if t.Status != to {
		if err := t.transition(to); err != nil {
			return "", "", err
		}
	}
	t.Note, t.Hold = "", ""
	t.Nudges = 0
	// A verify that started before the block or hold says nothing about HEAD now.
	t.VerifyStatus, t.VerifyStarted, t.Commit = "", time.Time{}, ""
	t.TimeoutWarned, t.StallWarned, t.StallTold, t.SlowWarned, t.BusyWarned, t.HookWarned = false, false, false, false, false, false
	t.LastScreen, t.LastScreenAt = "", time.Time{}
	t.BlockedSince, t.AskLastTick = time.Time{}, time.Time{}
	if to == CellTodo {
		return t.Bee, was, nil
	}
	t.Dispatched, t.GraceSince = now, now
	w.LastDispatch, w.CancelledWorking = id, 0
	t.SawWorking = status == "working"
	captureCellRemoteRefs(h, w, t)
	return t.Bee, was, nil
}

// commitRefRe is one commit id of a cell: a short or full sha, optionally
// prefixed by its child or external repo name ("web:abc1234").
var commitRefRe = regexp.MustCompile(`^([A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*:)?[0-9a-fA-F]{4,40}$`)

// doneCell closes a running or blocked cell as done by hand (hive cell done),
// recording commit ("" for none: space-separated sha or repo:sha ids). Cells
// that wait on it with --after are dispatched on the next tick, as after a
// normal finish. The bee's HEADs are recorded so later commits count as
// rogue. It returns the done event.
func doneCell(h Host, st *State, id int, commit string, now time.Time) (Event, error) {
	t := st.cell(id)
	if t == nil {
		return Event{}, fmt.Errorf("cell #%d: not found", id)
	}
	if t.Status != CellRunning && t.Status != CellBlocked {
		return Event{}, fmt.Errorf("cell #%d is %s; only a running or blocked cell can be marked done", id, t.Status)
	}
	ids := strings.Fields(commit)
	for _, c := range ids {
		if !commitRefRe.MatchString(c) {
			return Event{}, fmt.Errorf("--commit %q: want SHA or REPO:SHA (hex, 4 to 40 digits)", c)
		}
	}
	was := t.Status
	if err := t.transition(CellDone); err != nil {
		return Event{}, err
	}
	t.Commit, t.Note = strings.Join(ids, " "), "done by hand (was "+was+")"
	t.VerifyStatus, t.VerifyStarted = "", time.Time{}
	clearAskState(st, t.Bee, t, now)
	if w, ok := st.Bees[t.Bee]; ok {
		recordBeeIdleHEAD(h, w)
		w.FinishedAt = now
		t.Branch = w.Branch
	}
	return Event{Time: now, Type: "done", CellID: t.ID, Bee: t.Bee, Msg: doneMsg(t, t.Commit) + " (by hand)"}, nil
}

// recordBeeIdleHEAD snapshots the bee's HEAD (and child repo HEADs) when it
// has no running cell (after done, cancel, or `hive keep`).
func recordBeeIdleHEAD(h Host, w *Bee) {
	if w == nil || h == nil {
		return
	}
	w.RogueWarned = false
	w.FinishedAt = time.Time{}
	if head, err := h.Git(w.CWD, "rev-parse", "HEAD"); err == nil && head != "" {
		w.IdleHEAD = head
	}
	if len(w.Subs) == 0 {
		w.IdleSubHEADs = nil
		return
	}
	subs := make(map[string]string, len(w.Subs))
	for _, sub := range w.Subs {
		if sh, err := h.Git(w.SubDir(sub), "rev-parse", "HEAD"); err == nil && sh != "" {
			subs[sub] = sh
		}
	}
	if len(subs) > 0 {
		w.IdleSubHEADs = subs
	}
}

// lateCommitGrace is how long after a cell finishes a HEAD move still
// counts as the bee wrapping up that cell (late_commit) instead of a rogue
// commit.
const lateCommitGrace = 2 * time.Minute

// headMove is one HEAD change seen in an idle bee's comb or child repo.
type headMove struct {
	where, dir, from, to string
}

func (m headMove) String() string {
	if m.where == "" {
		return fmt.Sprintf("HEAD moved from %s to %s while idle", shortSHA(m.from), shortSHA(m.to))
	}
	return fmt.Sprintf("HEAD in %s moved from %s to %s while idle", m.where, shortSHA(m.from), shortSHA(m.to))
}

// integrationReflog lists the reflog subject prefixes of branch updates
// that integrate other work (rebase, fast-forward, merge, pull, reset,
// branch -f) rather than create new commits.
var integrationReflog = []string{"rebase", "merge", "pull", "reset", "branch", "fetch"}

// movedByIntegration reports whether every update of the checked-out ref in
// dir since from is an integration (rebase, fast-forward, merge, reset,
// branch -f), so no new commit was made there. It reads the local reflog only
// and answers false when the reflog does not reach from.
func movedByIntegration(h Host, dir, from string) bool {
	ref := "HEAD"
	if sym, err := h.Git(dir, "symbolic-ref", "-q", "HEAD"); err == nil && sym != "" {
		ref = sym
	}
	out, err := h.Git(dir, "reflog", "show", "-n", "100", "--format=%H %gs", ref, "--")
	if err != nil {
		return false
	}
	seen := false
	for _, line := range strings.Split(out, "\n") {
		sha, subject, _ := strings.Cut(strings.TrimSpace(line), " ")
		if sha == "" {
			continue
		}
		if sha == from {
			return seen
		}
		integration := false
		for _, p := range integrationReflog {
			if strings.HasPrefix(subject, p) {
				integration = true
				break
			}
		}
		if !integration {
			return false
		}
		seen = true
	}
	return false
}

func beeHasBlockedCell(st *State, bee string) bool {
	for _, t := range st.Cells {
		if t.Bee == bee && t.Status == CellBlocked {
			return true
		}
	}
	return false
}

// checkCancelLock verifies that idle comb bees (no running cell) have not
// moved HEAD since their last-done or cancelled commit. Bees without a comb
// share a checkout with the queen/human, so HEAD moves there are skipped.
//
// Not every move is a rogue commit:
//   - a bee with a blocked cell is still inside that cell, so its commits
//     only refresh the recorded HEAD;
//   - a move within lateCommitGrace after a cell finished is the bee wrapping
//     up that cell: late_commit, no context gate;
//   - a move whose reflog holds only rebase/fast-forward/merge/reset/branch
//     updates (the queen integrating the bee branch) is branch_moved, no
//     context gate.
func (k *tick) checkCancelLock() {
	names := make([]string, 0, len(k.st.Bees))
	for n := range k.st.Bees {
		if n != "queen" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		w := k.st.Bees[name]
		if w == nil || w.Comb == "" || beeBusy(k.st, name) || w.RogueWarned {
			continue
		}
		if w.IdleHEAD == "" && len(w.IdleSubHEADs) == 0 {
			continue
		}
		if beeHasBlockedCell(k.st, name) {
			finished := w.FinishedAt
			recordBeeIdleHEAD(k.h, w)
			w.FinishedAt = finished
			continue
		}
		var moves []headMove
		if w.IdleHEAD != "" {
			if head, err := k.h.Git(w.CWD, "rev-parse", "HEAD"); err == nil && head != "" && head != w.IdleHEAD {
				moves = append(moves, headMove{dir: w.CWD, from: w.IdleHEAD, to: head})
			}
		}
		subs := make([]string, 0, len(w.IdleSubHEADs))
		for sub := range w.IdleSubHEADs {
			subs = append(subs, sub)
		}
		sort.Strings(subs)
		for _, sub := range subs {
			exp := w.IdleSubHEADs[sub]
			if exp == "" {
				continue
			}
			dir := w.SubDir(sub)
			if sh, err := k.h.Git(dir, "rev-parse", "HEAD"); err == nil && sh != "" && sh != exp {
				moves = append(moves, headMove{where: sub, dir: dir, from: exp, to: sh})
			}
		}
		if len(moves) == 0 {
			continue
		}
		if !w.FinishedAt.IsZero() && k.now.Sub(w.FinishedAt) < lateCommitGrace {
			msg := moves[0].String() + fmt.Sprintf(" within %dm after its cell finished", int(lateCommitGrace.Minutes()))
			finished := w.FinishedAt
			recordBeeIdleHEAD(k.h, w)
			w.FinishedAt = finished
			k.evs = append(k.evs, Event{Time: k.now, Type: "late_commit", Bee: w.Bee, Msg: msg})
			k.tellQueen("late_commit", fmt.Sprintf("[hive] late_commit (%s): %s. No context gate; check the cell commit before you merge it.", w.Bee, msg))
			continue
		}
		var rogue *headMove
		for i := range moves {
			if !movedByIntegration(k.h, moves[i].dir, moves[i].from) {
				rogue = &moves[i]
				break
			}
		}
		if rogue == nil {
			msg := moves[0].String() + " by rebase/fast-forward/reset (no new commit in the comb)"
			recordBeeIdleHEAD(k.h, w)
			k.evs = append(k.evs, Event{Time: k.now, Type: "branch_moved", Bee: w.Bee, Msg: msg})
			continue
		}
		moved := rogue.String()
		if w.CancelledWorking != 0 {
			msg := fmt.Sprintf("%s after cell #%d was cancelled while the bee was working", moved, w.CancelledWorking)
			recordBeeIdleHEAD(k.h, w)
			k.evs = append(k.evs, Event{Time: k.now, Type: "cancelled_commit", CellID: w.CancelledWorking, Bee: w.Bee, Msg: msg})
			k.tellQueen("cancelled_commit", fmt.Sprintf("[hive] cancelled_commit (%s): %s. No context gate; the commit belongs to no cell: keep it or drop it from the comb before the next cell.", w.Bee, msg))
			continue
		}
		if err := w.gateTransition(gatePending); err != nil {
			k.evs = append(k.evs, Event{Time: k.now, Type: "illegal_transition", Bee: w.Bee, Msg: err.Error()})
			continue
		}
		w.RogueWarned = true
		w.ContextGateNote = "rogue_commit: " + moved
		k.evs = append(k.evs, Event{
			Time: k.now,
			Type: "rogue_commit",
			Bee:  w.Bee,
			Msg:  moved,
		})
		k.tellQueen("rogue_commit", fmt.Sprintf("[hive] rogue_commit (%s): %s. Context gate set to pending; inspect and run `hive keep %s` when ready.", w.Bee, moved, w.Bee))
		k.h.Notify("hive: rogue_commit ("+w.Bee+")", moved)
	}
}

// cellTimeout is the cell's own limit (`hive cell add --timeout`) or
// guards.cell_timeout_min. Zero or less disables the timeout.
func (k *tick) cellTimeout(t *Cell) time.Duration {
	if t.TimeoutMin > 0 {
		return time.Duration(t.TimeoutMin) * time.Minute
	}
	return k.cfg.CellTimeout()
}

// timedOut returns the block note when the cell ran past its limit.
func (k *tick) timedOut(t *Cell) (string, bool) {
	timeout := k.cellTimeout(t)
	if timeout <= 0 || t.Dispatched.IsZero() || k.now.Sub(t.Dispatched) < timeout {
		return "", false
	}
	return fmt.Sprintf("cell timed out after %dm", int(timeout.Minutes())), true
}

// checkCellTimeout tells the queen once at 80% of the limit. Past the limit
// it blocks the cell only when the bee is not making progress: a bee that
// reads `working` keeps its cell until the stall guard flags it. Idle bees
// past the limit are blocked where the keeper would otherwise wait or nudge
// (see blockIfTimedOut), so a finished cell still gets verified.
func (k *tick) checkCellTimeout(w *Bee, t *Cell, status string) bool {
	timeout := k.cellTimeout(t)
	if timeout <= 0 || t.Dispatched.IsZero() {
		return false
	}
	if note, over := k.timedOut(t); over && status == "working" && t.StallWarned {
		k.block(t, note+" (bee stalled)")
		return true
	}
	elapsed := k.now.Sub(t.Dispatched)
	if elapsed*5 >= timeout*4 && !t.TimeoutWarned {
		t.TimeoutWarned = true
		msg := fmt.Sprintf("cell #%d (%s) at 80%% of %dm timeout (%s elapsed); no block while the bee is working", t.ID, w.Bee, int(timeout.Minutes()), elapsed.Round(time.Second))
		k.emit(t, "timeout_warning", msg)
		k.tellQueen("timeout_warning", "[hive] "+msg)
	}
	return false
}

// blockIfTimedOut blocks an idle cell that ran past its limit.
func (k *tick) blockIfTimedOut(t *Cell, problem string) bool {
	note, over := k.timedOut(t)
	if !over {
		return false
	}
	if problem != "" {
		note += ": " + problem
	}
	k.block(t, note)
	return true
}

// sampleScreen reads the tail of the bee's screen, updates LastScreen /
// LastScreenAt, and triggers the stall notice when unchanged >= stall_min.
func (k *tick) sampleScreen(w *Bee, t *Cell) string {
	screen, err := k.h.AgentRead(w.Agent, screenLines)
	if err != nil || strings.TrimSpace(screen) == "" {
		return ""
	}
	if t.LastScreen == "" || screen != t.LastScreen {
		t.LastScreen = screen
		t.LastScreenAt = k.now
		t.StallWarned = false
		return screen
	}
	if stall := k.cfg.StallTimeout(); stall > 0 && !t.LastScreenAt.IsZero() && k.now.Sub(t.LastScreenAt) >= stall && !t.StallWarned {
		t.StallWarned = true
		msg := fmt.Sprintf("bee %s stalled on cell #%d (screen unchanged for %dm)", w.Bee, t.ID, int(stall.Minutes()))
		k.emit(t, "stall", msg)
		if !t.StallTold { // a screen that moves now and then stalls again
			t.StallTold = true
			k.tellQueen("stall", "[hive] "+msg)
		}
	}
	return screen
}

func (k *tick) checkStall(w *Bee, t *Cell) {
	k.sampleScreen(w, t)
}

func (k *tick) screenQuiet(t *Cell) bool {
	quiet := k.cfg.QuietTimeout()
	if quiet <= 0 || t.LastScreenAt.IsZero() {
		return true
	}
	return k.now.Sub(t.LastScreenAt) >= quiet
}

func snapshotRemoteRefs(h Host, dir string) (map[string]string, error) {
	out, err := h.Git(dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			refs[fields[0]] = fields[1]
		}
	}
	return refs, nil
}

// captureCellRemoteRefs snapshots the remote-tracking refs at dispatch. A
// --no-commit cell makes no commit to push, so it gets no push detection.
func captureCellRemoteRefs(h Host, w *Bee, t *Cell) {
	if t.NoCommit {
		return
	}
	refs, err := snapshotRemoteRefs(h, w.CWD)
	if err != nil {
		return
	}
	t.RemoteRefs = refs
	t.SubRemoteRefs = nil
	for _, sub := range w.Subs {
		sr, err := snapshotRemoteRefs(h, w.SubDir(sub))
		if err != nil {
			continue
		}
		if t.SubRemoteRefs == nil {
			t.SubRemoteRefs = map[string]map[string]string{}
		}
		t.SubRemoteRefs[sub] = sr
	}
	t.RemoteRefsCaptured = true
}

type remoteRefMove struct {
	ref, from, to string
}

// PushNotice is one unclear push seen while a cell ran: a remote-tracking ref
// of Repo ("." or a child repo) moved from From to To.
type PushNotice struct {
	Repo string `json:"repo"`
	Ref  string `json:"ref"`
	From string `json:"from,omitempty"`
	To   string `json:"to"`
}

func (n PushNotice) String() string {
	return remoteRefMove{ref: n.Ref, from: n.From, to: n.To}.String() + " in " + n.Repo
}

func (m remoteRefMove) String() string {
	if m.from == "" {
		return fmt.Sprintf("remote ref %s created (%s)", m.ref, shortSHA(m.to))
	}
	return fmt.Sprintf("remote ref %s moved (%s -> %s)", m.ref, shortSHA(m.from), shortSHA(m.to))
}

// changedRemoteRefs lists created or moved refs in name order.
func changedRemoteRefs(oldRefs, curRefs map[string]string) []remoteRefMove {
	names := make([]string, 0, len(curRefs))
	for r := range curRefs {
		names = append(names, r)
	}
	sort.Strings(names)
	var moves []remoteRefMove
	for _, r := range names {
		cur := curRefs[r]
		if cur == "" || cur == oldRefs[r] {
			continue
		}
		moves = append(moves, remoteRefMove{ref: r, from: oldRefs[r], to: cur})
	}
	return moves
}

func diffRemoteRefs(oldRefs, curRefs map[string]string) string {
	if moves := changedRemoteRefs(oldRefs, curRefs); len(moves) > 0 {
		return moves[0].String()
	}
	return ""
}

// pushVerdict is what one moved remote-tracking ref says about the bee.
type pushVerdict int

const (
	pushNone    pushVerdict = iota // a fetch or pull, or a ref the bee's work is not in
	pushUnclear                    // a push the bee or the queen may have made: warn
	pushByBee                      // a push from the bee's own comb: block
)

// remoteRefUpdates returns the reflog subjects of ref written since it
// pointed at from, newest first. When no entry sets ref to from (from was set
// by a clone, which writes none, or the ref is new) every entry is newer.
// known is false when the reflog has no entry (reflogs off or unreadable).
func remoteRefUpdates(h Host, dir, ref, from string) (subjects []string, known bool) {
	out, err := h.Git(dir, "reflog", "show", "--format=%H %gs", ref, "--")
	if err != nil {
		return nil, false
	}
	for _, line := range splitLines(out) {
		sha, subject, _ := strings.Cut(line, " ")
		if from != "" && sha == from {
			break
		}
		subjects = append(subjects, subject)
	}
	return subjects, len(subjects) > 0
}

// classifyRemoteMove decides whether a moved remote-tracking ref in dir is a
// bee push. Remote-tracking refs are shared by every worktree of a repo, so
// the queen's fetch, pull or push in the main tree moves them too. Only what
// the bee can cause counts:
//   - the reflog of the ref shows only fetch or pull updates: never a push;
//   - refs/remotes/<remote>/HEAD never counts;
//   - the ref must track the branch checked out in dir (the bee branch), or
//     its new commit must carry commits made since the cell's base (the bee
//     pushed its cell work under another name);
//   - with its own comb (ownTree) that is the bee's push; in a tree the bee
//     shares with the queen or another bee, the keeper cannot tell who
//     pushed, so it is unclear, unless the cell's base already reaches the
//     pushed commit: then the push holds nothing made during the cell, like
//     the queen pushing her earlier commits from the same checkout. It is
//     nothing either when hive records the bee's commits (mine, beeCommits)
//     and the pushed commit holds none made during the cell.
func classifyRemoteMove(h Host, dir, base string, ownTree bool, mine map[string]bool, m remoteRefMove) pushVerdict {
	rest, ok := strings.CutPrefix(m.ref, "refs/remotes/")
	if !ok {
		return pushNone
	}
	_, branch, ok := strings.Cut(rest, "/")
	if !ok || branch == "HEAD" {
		return pushNone
	}
	if subjects, known := remoteRefUpdates(h, dir, m.ref, m.from); known && !slices.ContainsFunc(subjects, isPushReflog) {
		return pushNone
	}
	if !tracksCheckedOut(h, dir, branch) && !carriesCellCommits(h, dir, base, m.to) {
		return pushNone
	}
	if ownTree {
		return pushByBee
	}
	if base != "" {
		if _, err := h.Git(dir, "merge-base", "--is-ancestor", m.to, base); err == nil {
			return pushNone
		}
	}
	if mine != nil && !reachesBeeCommit(h, dir, base, m.to, mine) {
		return pushNone
	}
	return pushUnclear
}

// isPushReflog reports whether a remote-tracking ref reflog subject is the
// one git push writes.
func isPushReflog(subject string) bool {
	return strings.HasPrefix(subject, "update by push")
}

func tracksCheckedOut(h Host, dir, branch string) bool {
	cur, err := h.Git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	return err == nil && cur != "" && cur == branch
}

// carriesCellCommits reports whether to reaches commits made in dir since
// base.
func carriesCellCommits(h Host, dir, base, to string) bool {
	if base == "" {
		return false
	}
	mb, err := h.Git(dir, "merge-base", to, "HEAD")
	if err != nil || mb == "" || mb == base {
		return false
	}
	_, err = h.Git(dir, "merge-base", "--is-ancestor", mb, base)
	return err != nil
}

// checkPushDetected compares the remote-tracking refs with the cell's
// snapshot. A bee push blocks the cell; an unclear push is written to the
// event log once per (repo, ref, sha) and the cell runs on. The queen hears
// of the unclear pushes of a cell in one message when it stops running
// (flushPushUnclear). Moves that do not block are taken into the snapshot,
// so each is judged once.
func (k *tick) checkPushDetected(w *Bee, t *Cell) bool {
	if !t.RemoteRefsCaptured || t.NoCommit {
		return false
	}
	ownTree, mine := w.Comb != "", beeCommits(w)
	var detected string
	var unclear []PushNotice
	scan := func(label, dir, base string, old map[string]string) map[string]string {
		cur, err := snapshotRemoteRefs(k.h, dir)
		if err != nil {
			return nil
		}
		for _, m := range changedRemoteRefs(old, cur) {
			switch classifyRemoteMove(k.h, dir, base, ownTree, mine, m) {
			case pushByBee:
				detected = m.String() + " in " + label
				return nil
			case pushUnclear:
				n := PushNotice{Repo: label, Ref: m.ref, From: m.from, To: m.to}
				if !slices.ContainsFunc(t.PushUnclear, func(o PushNotice) bool { return o.Repo == n.Repo && o.Ref == n.Ref && o.To == n.To }) {
					unclear = append(unclear, n)
				}
			}
		}
		return cur
	}
	root := scan(".", w.CWD, t.Base, t.RemoteRefs)
	subs := map[string]map[string]string{}
	for _, sub := range w.Subs {
		if detected != "" {
			break
		}
		if cur := scan(sub, w.SubDir(sub), t.SubBases[sub], t.SubRemoteRefs[sub]); cur != nil {
			subs[sub] = cur
		}
	}
	if detected != "" {
		k.emit(t, "push_detected", detected)
		k.block(t, "push detected: "+detected)
		return true
	}
	if root != nil {
		t.RemoteRefs = root
	}
	for sub, cur := range subs {
		if t.SubRemoteRefs == nil {
			t.SubRemoteRefs = map[string]map[string]string{}
		}
		t.SubRemoteRefs[sub] = cur
	}
	if len(unclear) > 0 {
		t.PushUnclear = append(t.PushUnclear, unclear...)
		k.emit(t, "push_unclear", pushUnclearText(w.Bee, unclear))
	}
	return false
}

// pushUnclearText reads the unclear pushes of one bee: the repos, then
// each move.
func pushUnclearText(bee string, ns []PushNotice) string {
	var repos, moves []string
	for _, n := range ns {
		if !slices.Contains(repos, n.Repo) {
			repos = append(repos, n.Repo)
		}
		moves = append(moves, n.String())
	}
	return fmt.Sprintf("push to a branch bee %s shares (it has no comb) in %s: %s; the keeper cannot tell whether the bee or the queen pushed (a push from the queen pane in the same checkout looks the same), so the cell is not blocked", bee, strings.Join(repos, ", "), strings.Join(moves, "; "))
}

// flushPushUnclear tells the queen, in one message, about the unclear pushes
// of a cell that stopped running and she has not heard of yet.
func (k *tick) flushPushUnclear(t *Cell) {
	if t.Status == CellRunning || t.PushUnclearTold >= len(t.PushUnclear) {
		return
	}
	ns := t.PushUnclear[t.PushUnclearTold:]
	t.PushUnclearTold = len(t.PushUnclear)
	k.tellQueen("push_unclear", fmt.Sprintf("[hive] cell #%d push_unclear (%s): %s", t.ID, t.Bee, pushUnclearText(t.Bee, ns)))
}

func (k *tick) checkHookIntegrity(w *Bee, t *Cell) {
	if t.HookWarned {
		return
	}
	for _, rel := range append([]string{""}, w.Subs...) {
		label, dir := ".", w.CWD
		if rel != "" {
			label, dir = rel, w.SubDir(rel)
		}
		st := inspectRepoGuard(k.h, label, dir)
		if !st.Installed {
			t.HookWarned = true
			msg := fmt.Sprintf("push guard missing in %s (%s) while bee %s is running cell #%d", st.Label, st.Framework, w.Bee, t.ID)
			k.emit(t, "guard_missing", msg)
			k.tellQueen("guard_missing", "[hive] "+msg)
			return
		}
	}
}

// sharedTreeWarningsFromConfig lists the shared_tree warnings hive.yaml
// implies. Bees with `shared_tree: false` and bees in warned (already warned
// for in the state) are left out, so a warning shows once per bee.
func sharedTreeWarningsFromConfig(cfg *Config, activeOnly bool, warned map[string]bool) []string {
	if cfg == nil || !cfg.SharedTreeEnabled() {
		return nil
	}
	var noComb []string
	names := make([]string, 0, len(cfg.Bees))
	for n := range cfg.Bees {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		spec := cfg.Bees[n]
		if activeOnly && spec.Dormant {
			continue
		}
		if !spec.Comb && cfg.beeSharedTree(n) && !warned[n] {
			noComb = append(noComb, n)
		}
	}
	if len(noComb) == 0 {
		return nil
	}
	var warns []string
	if len(noComb) >= 2 {
		warns = append(warns, fmt.Sprintf("bees %s have no comb and share repo %s", strings.Join(noComb, ", "), cfg.Repo))
	}
	warns = append(warns, fmt.Sprintf("bee(s) %s without a comb share checkout %s with queen", strings.Join(noComb, ", "), cfg.Repo))
	return warns
}

// sharedTreeStateWarns lists the live bees without a comb that share a
// checkout with another bee or the queen. Bees with `shared_tree: false` in
// cfg are left out; onlyUnwarned also leaves out bees already warned for.
func sharedTreeStateWarns(st *State, cfg *Config, onlyUnwarned bool) (bees []string, warns []string) {
	if st == nil {
		return nil, nil
	}
	names := make([]string, 0, len(st.Bees))
	for n := range st.Bees {
		if n != "queen" && cfg.beeSharedTree(n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)

	byRepo := map[string][]string{}
	for _, n := range names {
		w := st.Bees[n]
		if w == nil || w.Comb != "" {
			continue
		}
		if onlyUnwarned && st.SharedTreeWarnedBees[n] {
			continue
		}
		key := resolvePathKey(w.CWD)
		byRepo[key] = append(byRepo[key], n)
	}
	seenBee := map[string]bool{}
	repoKeys := make([]string, 0, len(byRepo))
	for k := range byRepo {
		repoKeys = append(repoKeys, k)
	}
	sort.Strings(repoKeys)
	for _, rk := range repoKeys {
		if len(byRepo[rk]) >= 2 {
			warns = append(warns, fmt.Sprintf("bees %s have no comb and share repo %s", strings.Join(byRepo[rk], ", "), st.Bees[byRepo[rk][0]].CWD))
			for _, b := range byRepo[rk] {
				if !seenBee[b] {
					seenBee[b] = true
					bees = append(bees, b)
				}
			}
		}
	}
	if q, ok := st.Bees["queen"]; ok && q != nil {
		qKey := resolvePathKey(q.CWD)
		var withQueen []string
		for _, n := range names {
			w := st.Bees[n]
			if w == nil || w.Comb != "" {
				continue
			}
			if onlyUnwarned && st.SharedTreeWarnedBees[n] {
				continue
			}
			if resolvePathKey(w.CWD) == qKey {
				withQueen = append(withQueen, n)
			}
		}
		if len(withQueen) > 0 {
			warns = append(warns, fmt.Sprintf("bee(s) %s without a comb share checkout %s with queen", strings.Join(withQueen, ", "), q.CWD))
			for _, b := range withQueen {
				if !seenBee[b] {
					seenBee[b] = true
					bees = append(bees, b)
				}
			}
		}
	}
	return bees, warns
}

// markSharedTreeWarned returns the warnings for bees not yet warned for and
// marks those bees. A mark stays when its bee leaves the state (hive rm, then
// spawn, says nothing new) and is dropped when the bee gets a comb.
func markSharedTreeWarned(st *State, cfg *Config) string {
	for b := range st.SharedTreeWarnedBees {
		if w := st.Bees[b]; w != nil && w.Comb != "" {
			delete(st.SharedTreeWarnedBees, b)
		}
	}
	bees, warns := sharedTreeStateWarns(st, cfg, true)
	if len(warns) == 0 {
		return ""
	}
	if st.SharedTreeWarnedBees == nil {
		st.SharedTreeWarnedBees = map[string]bool{}
	}
	for _, b := range bees {
		st.SharedTreeWarnedBees[b] = true
	}
	joined := strings.Join(warns, "; ")
	st.SharedTreeWarned = joined
	return joined
}

func (k *tick) checkSharedTree() {
	if k.cfg != nil && !k.cfg.SharedTreeEnabled() {
		return
	}
	joined := markSharedTreeWarned(k.st, k.cfg)
	if joined == "" {
		return
	}
	k.emit(nil, "shared_tree", joined)
	k.tellQueen("shared_tree", "[hive] shared_tree warning: "+joined)
}
