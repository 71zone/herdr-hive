package main

import (
	"fmt"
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
	Time   time.Time `json:"time"`
	Type   string    `json:"type"` // dispatched | done | nudged | blocked | swarm
	CellID int       `json:"cell,omitempty"`
	Bee    string    `json:"bee,omitempty"`
	Msg    string    `json:"msg"`
}

func cellPrompt(t *Cell) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[hive cell #%d] %s\n", t.ID, t.Title)
	if t.Spec != "" {
		fmt.Fprintf(&b, "\n%s\n", t.Spec)
	}
	b.WriteString("\nRules: do only this cell. When finished, leave the working tree clean with exactly ONE new git commit (message `<type>: <lowercase imperative>`). Do not push. Then reply `done`.")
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
	h   Host
	cfg *Config
	st  *State
	now time.Time
	evs []Event
}

// Tick advances every cell one step. It mutates st; the caller saves it. The
// queen and the desktop are told (best effort) about done, blocked and
// swarm events.
func Tick(h Host, cfg *Config, st *State, now time.Time) []Event {
	k := &tick{h: h, cfg: cfg, st: st, now: now}
	for _, t := range st.Cells {
		switch t.Status {
		case CellTodo:
			k.dispatch(t)
		case CellRunning:
			k.check(t)
		}
	}
	return k.evs
}

func (k *tick) emit(t *Cell, typ, msg string) {
	e := Event{Time: k.now, Type: typ, Msg: msg}
	label := "[hive] " + typ
	if t != nil {
		e.CellID, e.Bee = t.ID, t.Bee
		label = fmt.Sprintf("[hive] cell #%d %s (%s)", t.ID, typ, t.Bee)
	}
	k.evs = append(k.evs, e)
	if typ == "done" || typ == "blocked" || typ == "swarm" {
		if o, ok := k.st.Bees["queen"]; ok {
			k.h.AgentPrompt(o.Agent, label+": "+msg)
		}
	}
}

func (k *tick) block(t *Cell, why string) {
	t.Status, t.Note = CellBlocked, why
	k.emit(t, "blocked", why)
	k.h.Notify("hive: cell #"+strconv.Itoa(t.ID)+" blocked", why)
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
	status, err := k.h.AgentStatus(w.Agent)
	if err != nil || (status != "idle" && status != "done") {
		return
	}
	base, err := k.h.Git(w.CWD, "rev-parse", "HEAD")
	if err != nil {
		k.block(t, "cannot read HEAD: "+err.Error())
		return
	}
	if err := k.h.AgentPrompt(w.Agent, cellPrompt(t)); err != nil {
		return // retry next tick
	}
	t.Status, t.Base, t.SawWorking, t.Dispatched, t.Note = CellRunning, base, false, k.now, ""
	k.emit(t, "dispatched", "to "+w.Agent)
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
	if status == "working" {
		t.SawWorking = true
		return
	}
	if k.outOfQuota(w) {
		return
	}
	if status != "idle" && status != "done" {
		return // blocked on a prompt, or unknown: leave it, the human sees it in the tab
	}
	if !t.SawWorking && k.now.Sub(t.Dispatched) < startGrace {
		return // the prompt may not have started a turn yet
	}
	commits, sha, dirty, err := verify(k.h, w.CWD, t.Base)
	if err != nil {
		k.block(t, err.Error())
		return
	}
	if commits == 1 && !dirty {
		t.Status, t.Commit, t.Note = CellDone, sha, ""
		k.emit(t, "done", sha+" "+t.Title)
		return
	}
	problem := describe(commits, dirty, t.Base)
	if t.Nudges >= maxNudges {
		k.block(t, fmt.Sprintf("after %d reminders: %s", maxNudges, problem))
		return
	}
	if err := k.h.AgentPrompt(w.Agent, "[hive] "+problem+" Fix that now, then reply `done`."); err != nil {
		return // retry next tick
	}
	t.Nudges++
	t.SawWorking, t.Dispatched, t.Note = false, k.now, problem
	k.emit(t, "nudged", problem)
}

// outOfQuota reads the bee's screen. On a hit it marks the bee exhausted
// and moves its cells to the reserve bee.
func (k *tick) outOfQuota(w *Bee) bool {
	if k.cfg == nil {
		return false
	}
	screen, err := k.h.AgentRead(w.Agent, screenLines)
	if err != nil {
		return false
	}
	hit, resets := k.cfg.QuotaHit(w.Harness, screen)
	if !hit {
		return false
	}
	note := "out of quota"
	if resets != "" {
		note += ", resets in " + resets
	}
	w.Exhausted, w.ExhaustedNote = true, note
	k.swarm(w.Bee, note)
	return true
}

// swarm moves every unfinished cell of bee to its reserve bee, starting
// the reserve on the failed bee's branch when it is not running yet. With
// no usable reserve the cells are blocked.
func (k *tick) swarm(bee, why string) {
	to, err := k.reserveFor(bee)
	for _, t := range k.st.Cells {
		if t.Bee != bee || (t.Status != CellTodo && t.Status != CellRunning) {
			continue
		}
		if err != nil {
			k.block(t, why+"; "+err.Error())
			continue
		}
		t.From, t.Bee, t.Status, t.Nudges, t.SawWorking = bee, to, CellTodo, 0, false
		t.Note = "moved from " + bee + ": " + why
	}
	if err != nil {
		k.h.Notify("hive: "+bee+" is out of quota", err.Error())
		return
	}
	msg := fmt.Sprintf("%s is %s; its cells go to %s", bee, why, to)
	k.emit(nil, "swarm", msg)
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

func describe(commits int, dirty bool, base string) string {
	var p []string
	switch {
	case commits == 0:
		p = append(p, "No commit was made.")
	case commits > 1:
		p = append(p, "There are "+strconv.Itoa(commits)+" commits; the cell needs exactly one. Squash them: `git reset --soft "+base+" && git commit`.")
	}
	if dirty {
		p = append(p, "The working tree has uncommitted changes; commit them (or delete them).")
	}
	return strings.Join(p, " ")
}

// verify counts commits since base and reports a dirty tree.
func verify(h Host, dir, base string) (commits int, head string, dirty bool, err error) {
	n, err := h.Git(dir, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return 0, "", false, err
	}
	if commits, err = strconv.Atoi(n); err != nil {
		return 0, "", false, fmt.Errorf("rev-list count %q: %w", n, err)
	}
	if head, err = h.Git(dir, "rev-parse", "--short", "HEAD"); err != nil {
		return 0, "", false, err
	}
	st, err := h.Git(dir, "status", "--porcelain")
	if err != nil {
		return 0, "", false, err
	}
	return commits, head, st != "", nil
}
