package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxNudges   = 2
	startGrace  = 45 * time.Second // idle this long after dispatch without ever working: treat as finished
	screenLines = 15               // quota text is looked for in the last lines of the screen only
)

type Event struct {
	Time      time.Time `json:"time"`
	Type      string    `json:"type"` // dispatched | resent | done | nudged | blocked | swarm | quota_hit | revive | gate_pending | gate_compact | gate_reset | gate_keep | model_check | illegal_transition | child_dropped | signal | slow | budget_notice | budget_held | schedule_sent | schedule_cell | schedule_capped | schedule_missed | schedule_error | queen_watch | bee_renamed | notice_channel | notice_fallback
	CellID    int       `json:"cell,omitempty"`
	Bee       string    `json:"bee,omitempty"`
	From      string    `json:"from,omitempty"`
	To        string    `json:"to,omitempty"`
	DurationS *float64  `json:"duration_s,omitempty"`
	Nudges    *int      `json:"nudges,omitempty"`
	Msg       string    `json:"msg"`
}

// cellPrompt is the text the keeper sends a bee to start cell t. hiveDir is
// the shared .hive directory ("" leaves it out).
// withCommitRepo is w as the checks of cell t see it: the --commit-repo of t
// counts like one more child repo. w itself is not changed.
func withCommitRepo(w *Bee, t *Cell) *Bee {
	if t.CommitRepo == "" {
		return w
	}
	c := *w
	c.Subs = append(slices.Clone(w.Subs), t.CommitRepo)
	c.Ext = map[string]ExtRepo{t.CommitRepo: {Dir: t.CommitRepo}}
	for name, e := range w.Ext {
		c.Ext[name] = e
	}
	return &c
}

func cellPrompt(t *Cell, w *Bee, hiveDir string) (prompt string) {
	if t.CommitRepo != "" {
		defer func() {
			prompt += "\n\nThis cell may also commit in the git repo at " + t.CommitRepo + ", outside the project: the same commit rules apply there."
		}()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[hive cell #%d] %s\n", t.ID, t.Title)
	if t.Spec != "" {
		fmt.Fprintf(&b, "\n%s\n", t.Spec)
	}
	if w != nil && len(w.Ext) > 0 {
		b.WriteString("\nExternal repos: work on them here, not in their own checkouts:")
		for _, name := range sortedKeys(w.Ext) {
			fmt.Fprintf(&b, "\n- `%s`: %s", name, w.Ext[name].Dir)
		}
		b.WriteString("\n")
	}
	if hiveDir != "" {
		fmt.Fprintf(&b, "\nShared hive dir: `$HIVE_DIR` (%s), the same for the queen and every bee: specs in specs/, reports in reports/, other files in out/. Append to the log with `hive log add \"text\"`; send the queen a note with `hive signal send \"text\"`.\n", hiveDir)
	}
	switch {
	case t.NoCommit && t.Report != "":
		fmt.Fprintf(&b, "\nRules: do only this cell. This cell makes NO commit: do not commit and do not push. Write your report to `%s` (a relative path is relative to your working directory). Then reply `done`.", t.Report)
	case t.NoCommit:
		b.WriteString("\nRules: do only this cell. This cell makes NO commit: do not commit and do not push. Then reply `done`.")
	default:
		b.WriteString("\nRules: do only this cell. When finished, leave the working tree clean with exactly ONE new git commit (message `<type>: <lowercase imperative>`). Do not push. Then reply `done`.")
	}
	return b.String()
}

func depsDone(st *State, t *Cell) bool {
	for _, d := range t.After {
		if dep := st.cell(d); dep == nil || dep.Status != CellDone {
			return false
		}
	}
	return true
}

func beeBusy(st *State, bee string) bool {
	for _, t := range st.Cells {
		if t.Bee == bee && t.Status == CellRunning {
			return true
		}
	}
	return false
}

// tick carries what one pass over the cells needs.
type tick struct {
	h          Host
	cfg        *Config
	st         *State
	now        time.Time
	evs        []Event
	queenIssue string
	channel    bool              // the queen's notice extension reads: queue, do not type
	toldQueen  bool              // the queen got a prompt in this pass; scheduled messages wait for the next
	trees      map[string]string // bee -> its working tree (treeOf), read once per tick
	restarted  map[string]bool   // bees restartRestored acted on in this pass
}

// Tick advances every cell one step. It mutates st; the caller saves it. The
// queen and the desktop are told (best effort) about done, blocked and
// swarm events.
func Tick(h Host, cfg *Config, st *State, now time.Time) []Event {
	evs, _ := tickPass(h, cfg, st, now)
	return evs
}

func tickPass(h Host, cfg *Config, st *State, now time.Time) ([]Event, string) {
	k := &tick{h: h, cfg: cfg, st: st, now: now, restarted: map[string]bool{}}
	k.checkNotices()
	k.checkQueen()
	k.checkSharedTree()
	k.checkSignals()
	k.checkSchedules()
	k.checkCancelLock()
	k.checkBudgets()
	for _, name := range sortedBees(st) {
		k.dropGoneChildren(st.Bees[name])
		k.restartRestored(st.Bees[name])
		k.applyContextPolicy(st.Bees[name])
		k.checkResetModel(st.Bees[name])
	}
	k.markSharedTrees()
	for _, t := range st.Cells {
		switch {
		case k.restarted[t.Bee]: // its new pane gets the cell on a later pass
		case t.Status == CellTodo:
			k.dispatch(t)
		case t.Status == CellRunning:
			k.check(t)
		}
		k.flushPushUnclear(t) // after the cell's own done or blocked notice
	}
	k.flushDigest()
	k.checkQueenWatch()
	k.deliverSchedules()
	return k.evs, k.queenIssue
}

func (k *tick) checkQueen() {
	q, ok := k.st.Bees["queen"]
	if !ok || q == nil {
		k.queenIssue = "no queen bee in state; queen notices queued (run `hive adopt` or `hive up`)"
		return
	}
	if _, err := k.h.AgentStatus(q.Agent); err != nil {
		k.queenIssue = fmt.Sprintf("queen %s is gone (%v); keeper staying alive and queuing notices", q.Agent, err)
		return
	}
	if len(k.st.QueenQueue) > 0 {
		var remaining []string
		for i, msg := range k.st.QueenQueue {
			if err := k.h.AgentPrompt(q.Agent, msg); err != nil {
				remaining = append(remaining, k.st.QueenQueue[i:]...)
				k.queenIssue = fmt.Sprintf("queen %s unreachable (%v); notices queued", q.Agent, err)
				break
			}
			k.toldQueen = true
		}
		k.st.QueenQueue = remaining
	}
}

// sendQueen prompts the queen now, or queues msg when she is missing,
// unreachable or has older notices waiting.
func (k *tick) sendQueen(msg string) {
	q, ok := k.st.Bees["queen"]
	if !ok || q == nil {
		k.st.QueenQueue = append(k.st.QueenQueue, msg)
		k.queenIssue = "no queen bee in state; queen notices queued (run `hive adopt` or `hive up`)"
		return
	}
	if len(k.st.QueenQueue) > 0 {
		k.st.QueenQueue = append(k.st.QueenQueue, msg)
		return
	}
	if err := k.h.AgentPrompt(q.Agent, msg); err != nil {
		k.st.QueenQueue = append(k.st.QueenQueue, msg)
		k.queenIssue = fmt.Sprintf("queen %s unreachable (%v); notices queued", q.Agent, err)
		return
	}
	k.toldQueen = true
}

func (k *tick) emit(t *Cell, typ, msg string) {
	e := Event{Time: k.now, Type: typ, Msg: msg}
	label := "[hive] " + typ
	if t != nil {
		e.CellID, e.Bee = t.ID, t.Bee
		label = fmt.Sprintf("[hive] cell #%d %s (%s)", t.ID, typ, t.Bee)
	}
	k.evs = append(k.evs, e)
	if typ == "done" || typ == "blocked" || typ == "swarm" || typ == "comb_behind" || typ == "signal" {
		k.tellQueen(typ, label+": "+msg)
	}
}

func (k *tick) emitDone(t *Cell, sha string) {
	nudges := t.Nudges
	e := Event{
		Time:   k.now,
		Type:   "done",
		CellID: t.ID,
		Bee:    t.Bee,
		Nudges: &nudges,
		Msg:    doneMsg(t, sha),
	}
	if !t.Dispatched.IsZero() {
		d := math.Round(k.now.Sub(t.Dispatched).Seconds()*1000) / 1000
		if d < 0 {
			d = 0
		}
		e.DurationS = &d
	}
	k.evs = append(k.evs, e)
	label := fmt.Sprintf("[hive] cell #%d done (%s)", t.ID, t.Bee)
	// Queued, a done cell that nothing waits for is the queen's to review.
	kind := "done"
	if k.channel && !slices.ContainsFunc(k.st.Cells, func(c *Cell) bool { return c.Status == CellTodo && slices.Contains(c.After, t.ID) }) {
		kind = "review"
	}
	k.tellQueen(kind, label+": "+e.Msg)
}

// doneMsg is the text of a done event: the commit ids, then the title.
func doneMsg(t *Cell, sha string) string {
	if sha == "" {
		return t.Title + " (no commit)"
	}
	return sha + " " + t.Title
}

func (k *tick) block(t *Cell, why string) {
	if err := t.transition(CellBlocked); err != nil {
		k.illegal(t, err)
		return
	}
	t.Note = why
	k.emit(t, "blocked", why)
	k.h.Notify("hive: cell #"+strconv.Itoa(t.ID)+" blocked", why)
}

// illegal records a refused status change; the cell or bee keeps its old
// status. Nothing in the keeper should cause one.
func (k *tick) illegal(t *Cell, err error) {
	k.emit(t, "illegal_transition", err.Error())
}

func (k *tick) dispatch(t *Cell) {
	if !depsDone(k.st, t) || beeBusy(k.st, t.Bee) {
		return
	}
	w, ok := k.st.Bees[t.Bee]
	if !ok {
		return // bee not running; wait for hive spawn
	}
	if w.Exhausted {
		k.swarm(t.Bee, w.ExhaustedNote)
		return // cells of this bee were moved or blocked; the next tick dispatches them
	}
	if k.budgetHold(w, t) {
		return // the bee used its daily budget
	}
	if w.gated(k.cfg) {
		return // wait for hive compact|reset|keep, or the keeper's context policy
	}
	if w.ResetCheck != nil && w.ResetCheck.Drift {
		return // checkResetModel restarts the pane on the hive.yaml model first
	}
	if k.holdForTree(w, t) {
		return // another cell runs in this bee's tree
	}
	status, err := k.h.AgentStatus(w.Agent)
	if err != nil || (status != "idle" && status != "done") {
		return
	}
	if k.cfg != nil && w.Comb == "" {
		if subs, ext, err := k.cfg.WorkRepos(); err == nil {
			w.Subs, w.Ext = subs, ext
		}
	} else {
		addCombChildren(k.cfg, w)
	}
	if !k.freshenComb(w, t) {
		return
	}
	if note := k.importDeps(w, t); note != "" {
		k.block(t, note)
		return
	}
	base, err := k.h.Git(w.CWD, "rev-parse", "HEAD")
	if err != nil {
		k.block(t, "cannot read HEAD: "+err.Error())
		return
	}
	before := time.Time{}
	if t.NoCommit {
		before = reportStamp(reportPath(w, t))
	}
	preDirty := dirtSnapshot(k.h, w) // before the bee can change anything
	if err := k.h.AgentPrompt(w.Agent, k.cellText(t, w)); err != nil {
		return // retry next tick
	}
	if err := t.transition(CellRunning); err != nil {
		k.illegal(t, err)
		return
	}
	t.SubBases = nil
	for _, r := range withCommitRepo(w, t).Subs {
		sb, _ := k.h.Git(withCommitRepo(w, t).SubDir(r), "rev-parse", "HEAD") // no commit yet: ""
		if t.SubBases == nil {
			t.SubBases = map[string]string{}
		}
		t.SubBases[r] = sb
	}
	t.Base, t.SawWorking, t.Dispatched, t.GraceSince, t.Note = base, false, k.now, k.now, ""
	t.Hold, t.ReportBefore, t.PreDirty, t.Session = "", before, preDirty, w.Started
	t.ReportStamped = true
	t.TimeoutWarned, t.StallWarned, t.StallTold, t.SlowWarned, t.LastScreen, t.LastScreenAt, t.HookWarned = false, false, false, false, "", time.Time{}, false
	captureCellRemoteRefs(k.h, w, t)
	w.RogueWarned, w.CancelledWorking = false, 0
	w.LastDispatch = t.ID
	k.emit(t, "dispatched", "to "+w.Agent)
	k.markShared(t)
}

// cellText is the prompt of cell t for bee w, with the hive dir of k's config.
func (k *tick) cellText(t *Cell, w *Bee) string {
	hiveDir := ""
	if k.cfg != nil && k.cfg.Repo != "" {
		hiveDir = hiveDirOf(k.cfg.Repo)
	}
	return cellPrompt(t, w, hiveDir)
}

// lostSession reports whether w's harness session is not the one that got
// the text of cell t: hive spawned, restarted or reset the bee since.
func (t *Cell) lostSession(w *Bee) bool {
	return !t.Session.IsZero() && !t.Session.Equal(w.Started)
}

// resend sends running cell t to the new session of its bee. base and the
// report stamp stay, so what an earlier session did still counts; the timeout
// clock, the stall watch and the reminders start over.
func (k *tick) resend(w *Bee, t *Cell) {
	text := k.cellText(t, w) + "\n\nAn earlier session of this bee got this cell and may have done part or all of it: check `git status`, `git log` and any report file before you start."
	if err := k.h.AgentPrompt(w.Agent, text); err != nil {
		return // retry next tick
	}
	t.Session, t.SawWorking, t.Dispatched, t.GraceSince, t.Note, t.Nudges = w.Started, false, k.now, k.now, "", 0
	t.TimeoutWarned, t.StallWarned, t.StallTold, t.SlowWarned, t.LastScreen, t.LastScreenAt = false, false, false, false, "", time.Time{}
	w.LastDispatch, w.CancelledWorking = t.ID, 0
	k.emit(t, "resent", "to the new session of "+w.Agent)
}

func (k *tick) check(t *Cell) {
	w, ok := k.st.Bees[t.Bee]
	if !ok {
		k.block(t, "bee "+t.Bee+" is gone")
		return
	}
	status, err := k.h.AgentStatus(w.Agent)
	if err != nil {
		k.block(t, "agent "+w.Agent+" is gone")
		return
	}
	// A cell sent by an older hive has no report stamp: a report from before
	// its dispatch is not its work. Read Dispatched before a hold moves it.
	if t.NoCommit && !t.ReportStamped {
		if p := reportPath(w, t); p != "" {
			if m := reportStamp(p); m.Before(t.Dispatched) {
				t.ReportBefore = m
			}
		}
		t.ReportStamped = true
	}
	// Before the clock checks: new work after a stop ends the hold.
	if status == "working" && t.Hold == holdStoppedQuiet {
		t.releaseHold(k.now)
	}
	k.checkSlow(t)
	if status == "blocked" {
		k.checkAskProxy(w, t)
		return
	}
	clearAskState(k.st, w.Bee, t, k.now)
	if k.checkCellTimeout(w, t, status) {
		return
	}
	k.checkHookIntegrity(w, t)
	if k.checkPushDetected(w, t) {
		return
	}
	if status == "working" {
		t.SawWorking = true
		k.checkStall(w, t)
		return
	}
	if t.Hold != "" {
		if t.Hold == holdStopped && (status == "idle" || status == "done") {
			t.Hold = holdStoppedQuiet
		}
		return // paused or stopped: an idle bee is no finished cell
	}
	if t.VerifyStatus == "running" {
		k.checkVerify(w, t)
		return
	}
	graceFrom := t.GraceSince
	if graceFrom.IsZero() {
		graceFrom = t.Dispatched
	}
	// Just after a prompt the turn may not have started: the bee still reads
	// idle, and its screen still holds the previous answer.
	starting := !t.SawWorking && k.now.Sub(graceFrom) < startGrace
	if !starting && k.outOfQuota(w, t) {
		return
	}
	if status != "idle" && status != "done" {
		return // blocked on a prompt, or unknown: leave it, the human sees it in the tab
	}
	if t.lostSession(w) {
		k.resend(w, t)
		return
	}
	if screen := k.sampleScreen(w, t); screen != "" && k.cfg.ScreenBusy(w.Harness, screen) {
		if !t.BusyWarned {
			t.BusyWarned = true
			k.emit(t, "busy", fmt.Sprintf("bee %s has a background task running", w.Bee))
		}
		if k.blockIfTimedOut(t, fmt.Sprintf("bee %s still has a background task running", w.Bee)) {
			return
		}
		t.GraceSince = k.now
		return
	}
	if starting {
		return
	}
	if problem := k.legacyDirProblem(w, t); problem != "" {
		k.nudgeOrBlock(w, t, problem)
		return
	}
	if t.NoCommit {
		if p := reportPath(w, t); p != "" {
			if m := reportStamp(p); m.IsZero() || m.Equal(t.ReportBefore) {
				k.nudgeOrBlock(w, t, fmt.Sprintf("No report at `%s` (missing, empty or unchanged since the cell started). Write your report there.", p))
				return
			}
		}
		k.finishCell(w, t, "") // idle after its turn, report written; nothing to count
		return
	}
	problem, sha, touched, warning, err := k.verifyCell(w, t)
	if err != nil {
		k.block(t, err.Error())
		return
	}
	if problem != "" {
		k.nudgeOrBlock(w, t, problem+fixCaveat(w, t))
		return
	}
	guardProblem, forQueen, err := checkContractGuards(k.h, k.cfg, withCommitRepo(w, t), t, touched, t.checksOff())
	if err != nil {
		k.block(t, err.Error())
		return
	}
	if guardProblem != "" {
		k.nudgeOrBlock(w, t, guardProblem+fixCaveat(w, t))
		return
	}
	if warning = strings.TrimSpace(warning + " " + forQueen); warning != "" {
		k.guardWarning(t, warning)
	}
	if cmd := resolveVerifyCmd(k.cfg, w.Bee, t); cmd != "" {
		t.Commit = sha
		t.VerifyStatus = "running"
		t.VerifyStarted = k.now
		if err := k.h.VerifyStart(verifyJobKey(t), w.CWD, cmd, k.cfg.VerifyTimeout()); err != nil {
			t.VerifyStatus = ""
			t.VerifyStarted = time.Time{}
			t.Commit = ""
			k.block(t, "verify start: "+err.Error())
		}
		return
	}
	k.finishCell(w, t, sha)
}

// reportPath is the report file of a --no-commit cell on bee w, a relative
// --report resolved against the bee's working directory; "" when the cell
// names none.
func reportPath(w *Bee, t *Cell) string {
	if t.Report == "" || filepath.IsAbs(t.Report) {
		return t.Report
	}
	return filepath.Join(w.CWD, t.Report)
}

// reportStamp is the modification time of the report at path; zero when there
// is no file with content there.
func reportStamp(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return time.Time{}
	}
	return fi.ModTime().UTC()
}

// fixCaveat ends a fix asked of a bee that shares its checkout; a cell whose
// checks are off already gets no fix that rewrites history.
func fixCaveat(w *Bee, t *Cell) string {
	if w.Comb != "" || t.checksOff() {
		return ""
	}
	return sharedCheckoutCaveat
}

func verifyJobKey(t *Cell) string {
	return fmt.Sprintf("cell-%d-%s-%d", t.ID, t.Commit, t.Nudges)
}

func (k *tick) checkVerify(w *Bee, t *Cell) {
	cmd := resolveVerifyCmd(k.cfg, w.Bee, t)
	if cmd == "" {
		t.VerifyStatus = ""
		t.VerifyStarted = time.Time{}
		k.finishVerified(w, t)
		return
	}
	key := verifyJobKey(t)
	done, exitCode, output, err := k.h.VerifyCheck(key)
	if errors.Is(err, errVerifyMissing) {
		if err := k.h.VerifyStart(key, w.CWD, cmd, k.cfg.VerifyTimeout()); err != nil {
			t.VerifyStatus = ""
			t.VerifyStarted = time.Time{}
			t.Commit = ""
			k.block(t, "verify start: "+err.Error())
			return
		}
		t.VerifyStarted = k.now
		return
	}
	if !done {
		return
	}
	t.VerifyStatus = ""
	t.VerifyStarted = time.Time{}
	t.VerifyOutput = output
	at := " at " + shortSHA(t.Commit)
	if exitCode == 0 && err == nil {
		t.VerifyResult = "passed (exit 0)" + at
		k.finishVerified(w, t)
		return
	}
	var problem string
	if errors.Is(err, context.DeadlineExceeded) {
		t.VerifyResult = fmt.Sprintf("timed out after %ds", int(k.cfg.VerifyTimeout().Seconds())) + at
		problem = fmt.Sprintf("Verify command %q timed out after %ds.", cmd, int(k.cfg.VerifyTimeout().Seconds()))
	} else {
		t.VerifyResult = fmt.Sprintf("failed (exit %d)", exitCode) + at
		problem = fmt.Sprintf("Verify command %q failed (exit %d).", cmd, exitCode)
	}
	if output != "" {
		problem += "\n" + output
	}
	if t.checksOff() {
		problem += "\nFix that in a new commit. Do not amend, squash or revert: another cell may work in this tree at the same time, and its commits may be mixed with yours."
	} else {
		problem += "\nFix that and amend your commit (`git commit --amend`) so the cell still ends as one commit." + fixCaveat(w, t)
	}
	t.Commit = ""
	if t.Nudges >= maxNudges { // this failure blocks the cell: tell the queen the way out
		problem += fmt.Sprintf("\nIf the failure is not this cell's (e.g. tests from an earlier cell), close it by hand: `hive cell done %d --commit SHA`; `hive cell show %d` shows the verify output.", t.ID, t.ID)
	}
	k.nudgeOrBlock(w, t, problem)
}

// finishVerified closes cell t on the commits verify ran on. The bee may have
// committed or amended while verify ran: nothing has checked those commits,
// so the cell stays running and the next tick checks it from the start.
func (k *tick) finishVerified(w *Bee, t *Cell) {
	moved, err := k.headMoved(w, t)
	switch {
	case err != nil:
		k.block(t, err.Error())
	case moved:
		t.Commit = ""
	default:
		k.finishCell(w, t, t.Commit)
	}
}

// headMoved reports whether a repo of the bee no longer holds what t.Commit
// records: a recorded repo has another HEAD, or another repo got a commit.
// In a shared checkout only the bee's own commits count, as in verifyCell.
// A dirty tree does not count, as the verify command may write files.
func (k *tick) headMoved(w *Bee, t *Cell) (bool, error) {
	checked := map[string]string{} // repo ("" = main) -> short HEAD
	for _, id := range strings.Fields(t.Commit) {
		rel, sha := splitCommitID(id)
		checked[rel] = sha
	}
	addCombChildren(k.cfg, w)
	mine, clean := beeCommits(w), func(string) bool { return false }
	for _, rel := range append([]string{""}, w.Subs...) {
		dir, base := w.CWD, t.Base
		if rel != "" {
			dir, base = w.SubDir(rel), t.SubBases[rel]
		}
		rc, err := verify(k.h, dir, base, mine, clean)
		if err != nil {
			return false, err
		}
		if sha, ok := checked[rel]; ok && rc.head != sha || !ok && rc.commits > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (k *tick) finishCell(w *Bee, t *Cell, sha string) {
	if err := t.transition(CellDone); err != nil {
		k.illegal(t, err)
		return
	}
	t.Commit, t.Note, t.Branch = sha, "", w.Branch
	recordBeeIdleHEAD(k.h, w)
	w.FinishedAt = k.now
	k.emitDone(t, sha)
	policy, from := k.contextPolicy(w, t)
	if (k.cfg.ContextGateEnabled() || policy != "") && w.ContextGate != gatePending {
		if err := w.gateTransition(gatePending); err != nil {
			k.illegal(t, err)
			return
		}
		if policy != "" {
			w.ContextPolicy, w.ContextGateCell = policy, t.ID
			k.emit(&Cell{ID: t.ID, Bee: w.Bee}, "gate_pending", fmt.Sprintf("context gate pending after cell #%d; the keeper runs %s (context policy of %s) when the bee is idle", t.ID, policy, from))
			return
		}
		k.emit(&Cell{ID: t.ID, Bee: w.Bee}, "gate_pending", "context gate pending after cell #"+strconv.Itoa(t.ID))
		k.promptQueenContextGate(w, t)
	}
}

// contextPolicy is the context action the keeper applies itself after cell
// t: the cell's --context, else bees.<bee>.context, else
// guards.context_default. "" leaves the decision to the queen. from names
// where the policy comes from.
func (k *tick) contextPolicy(w *Bee, t *Cell) (policy, from string) {
	if t.Context != "" {
		return t.Context, "cell #" + strconv.Itoa(t.ID)
	}
	if k.cfg != nil {
		if spec, ok := k.cfg.Bees[w.Bee]; ok && spec.Context != "" {
			return spec.Context, "bees." + w.Bee + ".context"
		}
		if k.cfg.Guards.ContextDefault != "" {
			return k.cfg.Guards.ContextDefault, "guards.context_default"
		}
	}
	return "", ""
}

// applyContextPolicy runs the bee's pending context policy once the bee is
// idle: the same compact, reset or keep as the queen's command, with no
// prompt to the queen. auto picks one of them now, from the bee's queue
// (autoContext), and records why on the finished cell. A gate a rogue_commit
// set (it has a note) still waits for the queen. When the action fails the
// queen gets the usual prompt.
func (k *tick) applyContextPolicy(w *Bee) {
	if w.ContextGate != gatePending || w.ContextPolicy == "" || w.ContextGateNote != "" || beeBusy(k.st, w.Bee) {
		return
	}
	if status, err := k.h.AgentStatus(w.Agent); err != nil || (status != "idle" && status != "done") {
		return
	}
	mode, why := w.ContextPolicy, "context policy"
	if mode == contextAuto {
		var reason string
		mode, reason = autoContext(k.st, w.Bee, w.ContextGateCell)
		if done := k.st.cell(w.ContextGateCell); done != nil {
			done.Gate = "auto -> " + mode + " because " + reason
		}
		why = "context policy auto: " + reason
	}
	note, err := contextGateAct(k.h, k.cfg, k.st, w.Bee, mode)
	if err != nil {
		w.ContextPolicy, w.ContextGateNote = "", fmt.Sprintf("context policy %s failed: %v", mode, err)
		k.emit(&Cell{Bee: w.Bee}, "gate_pending", fmt.Sprintf("context policy %s failed for bee %s: %v; the queen decides", mode, w.Bee, err))
		k.tellQueen("gate", fmt.Sprintf("[hive] context policy %s failed for bee %s (%v). Decide before its next cell: hive compact %s, hive reset %s, or hive keep %s", mode, w.Bee, err, w.Bee, w.Bee, w.Bee))
		return
	}
	msg := mode + " " + w.Bee + " (" + why + ")"
	if note != "" {
		msg += ": " + note
	}
	k.emit(&Cell{Bee: w.Bee}, "gate_"+mode, msg)
}

// restartRestored restarts an idle bee whose session was resumed without
// hive's flags and guards (restored, issue 95). In the same pass the new pane
// gets no cell text.
func (k *tick) restartRestored(w *Bee) {
	if k.cfg == nil || w.Bee == "queen" || verifying(k.st, w.Bee) {
		return
	}
	if _, ok := k.cfg.BeeByName(w.Bee); !ok {
		return
	}
	if status, err := k.h.AgentStatus(w.Agent); err != nil || (status != "idle" && status != "done") {
		return
	}
	if !restored(k.h, w) {
		return
	}
	k.restarted[w.Bee] = true // on a failed restart too: no cell for an unguarded bee
	line, err := syncRestored(k.h, k.cfg, k.st, w)
	if err != nil {
		line = fmt.Sprintf("bee %s: %v; run `hive bee sync %s` while it is idle", w.Bee, err, w.Bee)
	}
	k.emit(&Cell{Bee: w.Bee}, "restored", line)
	k.tellQueen("restored", "[hive] "+line)
}

// checkResetModel finishes a reset of an omp bee with a model in hive.yaml:
// --model applies to the first session of an omp process only, so the
// session /new started may run omp's default model (issues 64, 66). omp
// writes that session's transcript with its first reply, so until then the
// model is unknown and the check stays pending while cells go out (issue 77).
// A model other than hive.yaml's restarts the pane on it (syncBee, as `hive
// bee sync`) once the bee is idle and has no blocked cell, before its next
// cell: a restart loses the session, and a resumed cell needs it.
func (k *tick) checkResetModel(w *Bee) {
	rc := w.ResetCheck
	if rc == nil {
		return
	}
	p := transcriptPath(k.h, w.Agent)
	if p == "" || p == rc.Prev {
		return
	}
	model := transcriptModel(p)
	if model == "" {
		return
	}
	r, ok := k.cfg.BeeByName(w.Bee)
	if !ok || r.Model == "" {
		w.ResetCheck = nil
		return
	}
	if modelMatches(model, r.Model) {
		w.ResetCheck = nil
		k.emit(&Cell{Bee: w.Bee}, "model_check", fmt.Sprintf("the new session of %s runs %s, as hive.yaml sets", w.Bee, model))
		return
	}
	blocked := beeHasBlockedCell(k.st, w.Bee)
	if status, err := k.h.AgentStatus(w.Agent); err == nil && (blocked || beeBusy(k.st, w.Bee) || (status != "idle" && status != "done")) {
		if !rc.Drift {
			rc.Drift = true
			k.emit(&Cell{Bee: w.Bee}, "model_check", fmt.Sprintf("%s runs %s; hive.yaml: %s; the keeper restarts it once it is idle", w.Bee, modelName(model), modelName(r.Model)))
		}
		if blocked && !rc.BlockedTold { // its other cells wait as long as the block lasts
			rc.BlockedTold = true
			k.tellQueen("model", fmt.Sprintf("[hive] bee %s runs %s; hive.yaml: %s. It has a blocked cell, so the keeper does not restart it and its next cells wait: resume, finish or cancel that cell", w.Bee, modelName(model), modelName(r.Model)))
		}
		return
	}
	w.ResetCheck = nil
	line, err := syncBee(k.h, k.cfg, k.st, w, model, r.Model)
	if err != nil {
		k.emit(&Cell{Bee: w.Bee}, "model_check", err.Error())
		k.tellQueen("model", fmt.Sprintf("[hive] bee %s: %v; run `hive bee sync %s` while it is idle", w.Bee, err, w.Bee))
		return
	}
	k.emit(&Cell{Bee: w.Bee}, "model_check", line)
}

// gated reports whether the keeper holds the bee's next cell for its
// context gate: hive compact|reset|keep or a context policy clears it.
func (w *Bee) gated(cfg *Config) bool {
	return w.ContextGate == gatePending && (cfg.ContextGateEnabled() || w.ContextGateNote != "" || w.ContextPolicy != "")
}

func (k *tick) nudgeOrBlock(w *Bee, t *Cell, problem string) {
	if !k.screenQuiet(t) {
		return
	}
	if k.outOfQuota(w, nil) {
		return
	}
	if k.blockIfTimedOut(t, problem) {
		return
	}
	if t.Nudges >= maxNudges {
		k.block(t, fmt.Sprintf("after %d reminders: %s", maxNudges, problem))
		return
	}
	if err := k.h.AgentPrompt(w.Agent, "[hive] "+problem+" Fix that now, then reply `done`."); err != nil {
		return // retry next tick
	}
	t.Nudges++
	t.SawWorking, t.GraceSince, t.Note = false, k.now, problem
	k.emit(t, "nudged", problem)
}

func (k *tick) promptQueenContextGate(w *Bee, done *Cell) {
	var next *Cell
	for _, c := range k.st.Cells {
		if c.Bee == w.Bee && c.Status == CellTodo {
			next = c
			break
		}
	}
	var msg string
	switch {
	case next == nil:
		msg = fmt.Sprintf(
			"[hive] bee %s finished cell #%d. Decide before its next cell: hive compact %s (related next cell), hive reset %s (new topic), or hive keep %s (leave context)",
			w.Bee, done.ID, w.Bee, w.Bee, w.Bee,
		)
	case len(next.After) > 0:
		msg = fmt.Sprintf(
			"[hive] bee %s finished cell #%d. Next cell #%d is a related chain (suggest: hive compact %s). Decide before its next cell: hive compact %s, hive reset %s, or hive keep %s",
			w.Bee, done.ID, next.ID, w.Bee, w.Bee, w.Bee, w.Bee,
		)
	default:
		msg = fmt.Sprintf(
			"[hive] bee %s finished cell #%d. Next cell #%d is a new topic (suggest: hive reset %s). Decide before its next cell: hive compact %s, hive reset %s, or hive keep %s",
			w.Bee, done.ID, next.ID, w.Bee, w.Bee, w.Bee, w.Bee,
		)
	}
	k.tellQueen("gate", msg)
}

// outOfQuota reads the bee's screen. On a hit it marks the bee exhausted
// and moves its cells to the reserve bee. A finished answer may hold the same
// words as a quota screen, so a hit is ignored when the work of t is already
// there. A nil t means the work has a problem.
func (k *tick) outOfQuota(w *Bee, t *Cell) bool {
	if k.cfg == nil {
		return false
	}
	screen, err := k.h.AgentRead(w.Agent, screenLines)
	if err != nil {
		return false
	}
	hit, resets := k.cfg.QuotaHit(w.Harness, screen)
	if !hit || (t != nil && k.delivered(w, t)) {
		return false
	}
	note := "out of quota"
	if resets != "" {
		note += ", resets in " + resets
	}
	w.Exhausted, w.ExhaustedNote = true, note
	k.emit(&Cell{Bee: w.Bee}, "quota_hit", note)
	k.swarm(w.Bee, note)
	return true
}

// delivered reports whether the work of running cell t is already there: its
// commit with a clean tree or, for a --no-commit cell, a report written since
// dispatch. In a shared tree a commit may be another cell's, so it never counts.
func (k *tick) delivered(w *Bee, t *Cell) bool {
	if t.NoCommit {
		p := reportPath(w, t)
		if p == "" {
			return false
		}
		m := reportStamp(p)
		return !m.IsZero() && !m.Equal(t.ReportBefore)
	}
	if t.checksOff() {
		return false
	}
	problem, _, _, _, err := k.verifyCell(w, t)
	return err == nil && problem == ""
}

// swarm moves every unfinished cell of bee to its reserve bee, starting
// the reserve on the failed bee's branch when it is not running yet. With
// no usable reserve the cells are blocked.
func (k *tick) swarm(bee, why string) {
	to, err := k.reserveFor(bee)
	from := k.st.Bees[bee]
	var carry, lost, detached []string
	var held []string
	if err == nil {
		carry, lost, detached = k.carriedCommits(from)
	}
	for _, t := range k.st.Cells {
		if t.Bee != bee || (t.Status != CellTodo && t.Status != CellRunning) {
			continue
		}
		// A paused or stopped cell keeps its bee and its hold.
		if t.Status == CellRunning && t.Hold != "" {
			held = append(held, "#"+strconv.Itoa(t.ID))
			continue
		}
		if err != nil {
			k.block(t, why+"; "+err.Error())
			continue
		}
		if err := t.transition(CellTodo); err != nil {
			k.illegal(t, err)
			continue
		}
		t.From, t.Bee, t.Nudges, t.SawWorking = bee, to, 0, false
		t.VerifyStatus, t.VerifyStarted, t.Commit = "", time.Time{}, ""
		t.TimeoutWarned, t.StallWarned, t.StallTold, t.BusyWarned, t.LastScreen, t.LastScreenAt, t.HookWarned = false, false, false, false, "", time.Time{}, false
		t.BlockedSince, t.AskLastTick = time.Time{}, time.Time{}
		clearAskState(k.st, bee, t, k.now)
		t.RemoteRefs, t.SubRemoteRefs, t.RemoteRefsCaptured = nil, nil, false
		// The branch of a comb bee the cell ran on holds what it carried before.
		if !t.Dispatched.IsZero() && from != nil && from.Comb != "" && len(lost) == 0 {
			t.Carried = nil
		}
		for _, id := range carry {
			if !slices.Contains(t.Carried, id) {
				t.Carried = append(t.Carried, id)
			}
		}
		// The reserve has not run it: nothing of the old dispatch holds there.
		t.Dispatched, t.GraceSince, t.Base, t.SubBases, t.SharedWith = time.Time{}, time.Time{}, "", nil, nil
		t.Note = "moved from " + bee + ": " + why
	}
	if err != nil {
		k.h.Notify("hive: "+bee+" is out of quota", err.Error())
		return
	}
	msg := fmt.Sprintf("%s is %s; its cells go to %s", bee, why, to)
	if len(carry) > 0 && k.st.Bees[to].Comb == "" {
		msg += fmt.Sprintf("; %s has no comb and does not get %s of branch %s", to, nCommits(len(carry)), from.Branch)
	}
	if len(lost) > 0 {
		msg += "; cannot read the commits of branch " + from.Branch + " (" + strings.Join(lost, "; ") + ")"
	}
	if len(detached) > 0 {
		msg += "; carried commits that are only on a detached HEAD, not on branch " + from.Branch + " (" + strings.Join(detached, "; ") + ")"
	}
	if len(held) > 0 {
		msg += fmt.Sprintf("; held cell %s stays on %s: run `hive revive %s` then `hive cell resume`, or cancel it", strings.Join(held, ", "), bee, bee)
	}
	e := Event{Time: k.now, Type: "swarm", From: bee, To: to, Msg: msg}
	k.evs = append(k.evs, e)
	k.tellQueen("exhausted", "[hive] swarm: "+msg)
	k.h.Notify("hive: swarm to "+to, msg)
}

func (k *tick) reserveFor(bee string) (string, error) {
	if k.cfg == nil {
		return "", fmt.Errorf("no config")
	}
	to := k.cfg.Bees[bee].Reserve
	if to == "" {
		return "", fmt.Errorf("no reserve configured for %s", bee)
	}
	if cur, ok := k.st.Bees[to]; ok && cur.Exhausted {
		return "", fmt.Errorf("reserve %s is out of quota too", to)
	}
	base := ""
	if from, ok := k.st.Bees[bee]; ok {
		base = from.Branch
	}
	if _, _, err := SpawnFrom(k.h, k.cfg, k.st, to, base); err != nil {
		return "", fmt.Errorf("cannot start reserve %s: %v", to, err)
	}
	return to, nil
}

// touchedRepo is a repo the cell touched: the cell's commit (Head) and the
// base it is diffed against for the contract guards. Buried marks a commit
// that cannot be amended without rewriting commits of others.
type touchedRepo struct {
	Rel, Base, Head string
	Buried          bool
}

// verifyCell checks the bee's repo and every child repo it works in. A repo
// the cell touched (a commit or uncommitted changes) must hold exactly one
// commit and a clean tree; at least one repo must be touched. For a bee
// without a comb only its own commits and changes count (owncommits.go). It
// returns the problem text ("" when fine), the commit ids, and a warning for
// the queen.
func (k *tick) verifyCell(w *Bee, t *Cell) (problem, shas string, touched []touchedRepo, warning string, err error) {
	addCombChildren(k.cfg, w)
	w = withCommitRepo(w, t)
	subs := append([]string(nil), w.Subs...)
	if k.cfg != nil && w.Comb == "" {
		if cfgSubs, ext, err := k.cfg.WorkRepos(); err == nil {
			for _, cs := range cfgSubs {
				if !contains(subs, cs) {
					subs = append(subs, cs)
				}
			}
			w.Subs = subs
			for name, e := range ext {
				if w.Ext == nil {
					w.Ext = map[string]ExtRepo{}
				}
				w.Ext[name] = e
			}
		}
	}
	var problems, ids []string
	var root repoCount
	shared, mine := t.checksOff(), beeCommits(w)
	for _, rel := range append([]string{""}, subs...) {
		dir, base := w.CWD, t.Base
		if rel != "" {
			base = t.SubBases[rel] // "" if child repo was added/created after dispatch
			dir = w.SubDir(rel)
		}
		rc, err := verify(k.h, dir, base, mine, k.dirtCheck(w, t, rel))
		if err != nil {
			return "", "", nil, "", err
		}
		if rel == "" {
			root = rc
		}
		switch {
		case shared && rc.commits > 0:
			// Another cell ran in this tree: its commits and files are mixed
			// with this cell's, so neither the count nor a dirty tree says
			// anything about this cell. HEAD stands for its work.
			head := rc.head
			if rel != "" {
				head = rel + ":" + head
			}
			ids = append(ids, head)
			touched = append(touched, touchedRepo{Rel: rel, Base: base, Head: "HEAD"})
		case shared:
		case rc.commits == 0 && !rc.dirty:
		case rc.commits == 1 && !rc.dirty:
			tr := touchedRepo{Rel: rel, Base: base, Head: "HEAD"}
			if rc.fromMain > 0 { // the cell's commit, on top of the commits from main
				tr.Base = rc.head + "^"
			}
			if rc.landed { // main has it: an amend would rewrite main's history
				tr.Buried = true
				if !rc.onTop {
					tr.Head = rc.mine[0]
				}
			}
			if rc.others > 0 {
				if base != "" {
					tr.Base = rc.mine[0] + "^"
				}
				if !rc.onTop {
					tr.Head, tr.Buried = rc.mine[0], true
				}
			}
			head := rc.head
			if rel != "" {
				head = rel + ":" + head
			}
			ids = append(ids, head)
			touched = append(touched, tr)
		case rc.commits > 1 && (rc.landed || rc.others > 0 && rc.reset == "") && !rc.dirty:
			// No squash is safe here: each commit is checked and kept.
			var own []string
			for _, sha := range rc.mine {
				short, err := k.h.Git(dir, "rev-parse", "--short", sha)
				if err != nil {
					return "", "", nil, "", err
				}
				own = append(own, short)
				tr := touchedRepo{Rel: rel, Head: sha, Buried: true}
				if base != "" {
					tr.Base = sha + "^"
				}
				touched = append(touched, tr)
			}
			why := "with commits of others between or after them; squashing them would rewrite those"
			if rc.landed {
				why = "and " + rc.main + " already has some of them; squashing would rewrite its history"
			}
			slices.Reverse(own) // recorded oldest first, the order to pick them in
			warning = strings.TrimSpace(warning + " " + unsquashedWarning(rel, w.Bee, own, why))
			if rel != "" {
				for i := range own {
					own[i] = rel + ":" + own[i]
				}
			}
			ids = append(ids, own...)
		default:
			problems = append(problems, describe(rel, rc, base, w.Comb == ""))
		}
	}
	if shared && len(ids) == 0 {
		problems = append(problems, "No commit was made since the cell started. Commit only your own files: another cell may work in this tree at the same time.")
	}
	if len(problems) == 0 && len(ids) == 0 {
		problems = append(problems, describe("", root, t.Base, w.Comb == ""))
	}
	return strings.Join(problems, " "), strings.Join(ids, " "), touched, warning, nil
}

// addCombChildren adds to w.Subs every child repo of repos: that is now a
// git repo inside the bee's comb but is not in w.Subs yet: one the comb was
// made without (added to repos: later, or a repo without a commit then), or
// one put there by hand (a clone or a worktree). Its commits then count
// like those of any other child repo.
func addCombChildren(cfg *Config, w *Bee) {
	if cfg == nil || w.Comb == "" {
		return
	}
	children, err := cfg.SubRepos()
	if err != nil {
		return
	}
	for _, c := range children {
		if !contains(w.Subs, c) && hasGit(filepath.Join(w.CWD, c)) {
			w.Subs = append(w.Subs, c)
		}
	}
}

// dropGoneChildren removes from w every child or external repo the keeper
// can no longer check: one whose worktree is gone from where the bee works
// (its parent directory is there, the repo is not), or, when hive.yaml can
// be read, one no longer listed in repos:. The repo leaves w.Subs, w.Ext,
// w.IdleSubHEADs and the bases of the bee's cells, so a cell does not block
// on it and the drop is reported once. addCombChildren adds a child back
// when it returns to repos: and the comb.
func (k *tick) dropGoneChildren(w *Bee) {
	if w == nil || len(w.Subs) == 0 {
		return
	}
	var listed []string
	known := false
	if k.cfg != nil {
		if subs, _, err := k.cfg.WorkRepos(); err == nil {
			listed, known = subs, true
		}
	}
	var keep []string
	for _, sub := range w.Subs {
		dir := w.SubDir(sub)
		why := ""
		if known && !contains(listed, sub) {
			why = "is no longer in repos:"
		} else if _, err := os.Stat(filepath.Dir(dir)); err == nil && !hasGit(dir) {
			why = "worktree " + dir + " is gone"
		}
		if why == "" {
			keep = append(keep, sub)
			continue
		}
		delete(w.Ext, sub)
		delete(w.IdleSubHEADs, sub)
		for _, t := range k.st.Cells {
			if t.Bee == w.Bee && t.Status == CellRunning {
				delete(t.SubBases, sub)
				delete(t.SubRemoteRefs, sub)
			}
		}
		k.emit(&Cell{Bee: w.Bee}, "child_dropped", fmt.Sprintf("repo %s %s; the keeper no longer checks it for bee %s", sub, why, w.Bee))
	}
	w.Subs = keep
	if len(w.Ext) == 0 {
		w.Ext = nil
	}
}

// describe tells the bee what is wrong in one repo (rel "" is the main one).
// Commits that came from the main branch, or that someone else made in a
// checkout the bee shares (shared), are never part of a squash hint: `git
// reset --soft` would fold them into the cell's commit.
func describe(rel string, rc repoCount, base string, shared bool) string {
	where := ""
	if rel != "" {
		where = "In `" + rel + "`: "
	}
	fromMain := ""
	switch {
	case rc.fromMain == 1:
		fromMain = "1 commit from " + rc.main + " is not counted"
	case rc.fromMain > 1:
		fromMain = strconv.Itoa(rc.fromMain) + " commits from " + rc.main + " are not counted"
	}
	var p []string
	switch {
	case rc.commits == 0 && rc.others > 0:
		p = append(p, "No commit of yours was found; the "+strconv.Itoa(rc.others)+" commit(s) made in this checkout since the cell started are not yours, so leave them as they are.")
	case rc.commits == 0 && fromMain != "":
		p = append(p, "No commit was made; "+fromMain+".")
	case rc.commits == 0:
		p = append(p, "No commit was made.")
	case rc.commits > 1 && fromMain != "":
		p = append(p, "There are "+strconv.Itoa(rc.commits)+" commits; the cell needs exactly one ("+fromMain+"). Squash only your own commits into one and keep the commits from "+rc.main+" as they are.")
	case rc.commits > 1 && rc.attributed && rc.reset != "":
		p = append(p, "There are "+strconv.Itoa(rc.commits)+" commits of yours; the cell needs exactly one. Squash them: `git reset --soft "+rc.reset+" && git commit`.")
	case rc.commits > 1 && shared && !rc.attributed:
		p = append(p, "There are "+strconv.Itoa(rc.commits)+" commits; the cell needs exactly one. Squash only your own commits into one.")
	case rc.commits > 1 && base == "":
		p = append(p, "There are "+strconv.Itoa(rc.commits)+" commits; the cell needs exactly one. Squash them into one.")
	case rc.commits > 1:
		p = append(p, "There are "+strconv.Itoa(rc.commits)+" commits; the cell needs exactly one. Squash them: `git reset --soft "+base+" && git commit`.")
	}
	switch {
	case rc.dirty && shared:
		p = append(p, "The working tree has uncommitted changes; commit the ones you made.")
	case rc.dirty:
		p = append(p, "The working tree has uncommitted changes; commit them (or delete them).")
	}
	return where + strings.Join(p, " ")
}

// repoCount is what verify finds in one repo.
type repoCount struct {
	commits  int    // the cell's commits: since base, not brought in from main
	fromMain int    // commits since base that main reaches: the bee brought main in
	main     string // the main branch, short name, when the repo is not on it
	head     string // short id of the cell's newest commit, else of HEAD
	dirty    bool

	// Set when the bee's commits are recorded (countOwn).
	attributed bool
	others     int    // commits since base that someone else made
	reset      string // `git reset --soft` target that squashes only mine

	// Set by countOwn and countLanded.
	mine   []string // full ids of the cell's commits, newest first
	onTop  bool     // HEAD is the cell's newest commit
	landed bool     // main reaches some of the cell's commits
}

// verify counts the commits since base and reports a dirty tree. When the
// repo is not on its main branch, commits the main branch reaches at check
// time do not count, unless they were made in this worktree (countLanded): a
// bee that fast-forwarded or merged main into its branch did not make them. With mine (beeCommits), only commits in it count.
func verify(h Host, dir, base string, mine map[string]bool, isDirty func(string) bool) (rc repoCount, err error) {
	rng := base + "..HEAD"
	if base == "" { // the repo had no commit when the cell started
		rng = "HEAD"
		if _, err := h.Git(dir, "rev-parse", "--verify", "HEAD"); err != nil {
			out, err := h.Git(dir, "status", "--porcelain")
			return repoCount{dirty: isDirty(out)}, err
		}
	}
	at := "HEAD"
	if mine != nil {
		if err := rc.countOwn(h, dir, base, rng, mine); err != nil {
			return repoCount{}, err
		}
		if rc.commits > 0 {
			at = rc.mine[0]
		}
	} else if rc.commits, err = revCount(h, dir, "rev-list", "--count", rng); err != nil {
		return repoCount{}, err
	} else if rc.commits > 0 {
		if main := otherMainBranch(h, dir); main != "" {
			args := []string{"rev-list", "--count", "HEAD", "^" + main}
			if base != "" {
				args = append(args, "^"+base)
			}
			own, err := revCount(h, dir, args...)
			if err != nil {
				return repoCount{}, err
			}
			rc.fromMain, rc.commits, rc.main = rc.commits-own, own, shortRef(main)
			if rc.fromMain > 0 {
				if err := rc.countLanded(h, dir, rng, main); err != nil {
					return repoCount{}, err
				}
				if rc.landed {
					at = rc.mine[0]
				}
			}
		}
	}
	if rc.head, err = h.Git(dir, "rev-parse", "--short", at); err != nil {
		return repoCount{}, err
	}
	st, err := h.Git(dir, "status", "--porcelain")
	if err != nil {
		return repoCount{}, err
	}
	rc.dirty = isDirty(st)
	return rc, nil
}

func revCount(h Host, dir string, args ...string) (int, error) {
	n, err := h.Git(dir, args...)
	if err != nil {
		return 0, err
	}
	c, err := strconv.Atoi(n)
	if err != nil {
		return 0, fmt.Errorf("rev-list count %q: %w", n, err)
	}
	return c, nil
}

// otherMainBranch is the main branch of the repo at dir (see mainBranch)
// when dir is not checked out on it, else "".
func otherMainBranch(h Host, dir string) string {
	main, err := mainBranch(h, dir)
	if err != nil {
		return ""
	}
	if cur, err := h.Git(dir, "symbolic-ref", "-q", "HEAD"); err == nil && cur == main {
		return ""
	}
	return main
}

// shortRef drops refs/heads/ or refs/remotes/ from ref.
func shortRef(ref string) string {
	if s, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		return s
	}
	return strings.TrimPrefix(ref, "refs/remotes/")
}
