package main

import (
	"fmt"
	"path/filepath"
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
func cancelCell(h Host, st *State, id int, note string) (string, error) {
	t := st.cell(id)
	if t == nil {
		return "", fmt.Errorf("cell #%d: not found", id)
	}
	if t.Status == CellDone || t.Status == CellCancelled {
		return "", fmt.Errorf("cell #%d is already %s", id, t.Status)
	}
	wasRunning := t.Status == CellRunning
	t.Status = CellCancelled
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
		}
	}
	return t.Bee, nil
}

// recordBeeIdleHEAD snapshots the bee's HEAD (and child repo HEADs) when it
// has no running cell (after done, cancel, or `hive keep`).
func recordBeeIdleHEAD(h Host, w *Bee) {
	if w == nil || h == nil {
		return
	}
	w.RogueWarned = false
	if head, err := h.Git(w.CWD, "rev-parse", "HEAD"); err == nil && head != "" {
		w.IdleHEAD = head
	}
	if len(w.Subs) == 0 {
		w.IdleSubHEADs = nil
		return
	}
	subs := make(map[string]string, len(w.Subs))
	for _, sub := range w.Subs {
		if sh, err := h.Git(filepath.Join(w.CWD, sub), "rev-parse", "HEAD"); err == nil && sh != "" {
			subs[sub] = sh
		}
	}
	if len(subs) > 0 {
		w.IdleSubHEADs = subs
	}
}

// checkCancelLock verifies that idle comb bees (no running cell) have not
// moved HEAD since their last-done or cancelled commit. Bees without a comb
// share a checkout with the queen/human, so HEAD moves there are skipped.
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
		var moved string
		if w.IdleHEAD != "" {
			if head, err := k.h.Git(w.CWD, "rev-parse", "HEAD"); err == nil && head != "" && head != w.IdleHEAD {
				moved = fmt.Sprintf("HEAD moved from %s to %s while idle", shortSHA(w.IdleHEAD), shortSHA(head))
			}
		}
		if moved == "" && len(w.IdleSubHEADs) > 0 {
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
				if sh, err := k.h.Git(filepath.Join(w.CWD, sub), "rev-parse", "HEAD"); err == nil && sh != "" && sh != exp {
					moved = fmt.Sprintf("HEAD in %s moved from %s to %s while idle", sub, shortSHA(exp), shortSHA(sh))
					break
				}
			}
		}
		if moved == "" {
			continue
		}
		w.RogueWarned = true
		w.ContextGate = "pending"
		w.ContextGateNote = "rogue_commit: " + moved
		k.evs = append(k.evs, Event{
			Time: k.now,
			Type: "rogue_commit",
			Bee:  w.Bee,
			Msg:  moved,
		})
		k.tellQueen(fmt.Sprintf("[hive] rogue_commit (%s): %s. Context gate set to pending; inspect and run `hive keep %s` when ready.", w.Bee, moved, w.Bee))
		k.h.Notify("hive: rogue_commit ("+w.Bee+")", moved)
	}
}

func (k *tick) checkCellTimeout(w *Bee, t *Cell) bool {
	timeout := k.cfg.CellTimeout()
	if timeout <= 0 || t.Dispatched.IsZero() {
		return false
	}
	elapsed := k.now.Sub(t.Dispatched)
	if elapsed >= timeout {
		k.block(t, fmt.Sprintf("cell timed out after %dm", int(timeout.Minutes())))
		return true
	}
	if elapsed*5 >= timeout*4 && !t.TimeoutWarned {
		t.TimeoutWarned = true
		msg := fmt.Sprintf("cell #%d (%s) at 80%% of %dm timeout (%s elapsed)", t.ID, w.Bee, int(timeout.Minutes()), elapsed.Round(time.Second))
		k.emit(t, "timeout_warning", msg)
		k.tellQueen("[hive] " + msg)
	}
	return false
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
		k.tellQueen("[hive] " + msg)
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

func captureCellRemoteRefs(h Host, w *Bee, t *Cell) {
	refs, err := snapshotRemoteRefs(h, w.CWD)
	if err != nil {
		return
	}
	t.RemoteRefs = refs
	t.SubRemoteRefs = nil
	for _, sub := range w.Subs {
		sr, err := snapshotRemoteRefs(h, filepath.Join(w.CWD, sub))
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

func diffRemoteRefs(oldRefs, curRefs map[string]string) string {
	names := make([]string, 0, len(curRefs))
	for r := range curRefs {
		names = append(names, r)
	}
	sort.Strings(names)
	for _, r := range names {
		cur := curRefs[r]
		if cur == "" {
			continue
		}
		old := oldRefs[r]
		if old == "" {
			return fmt.Sprintf("remote ref %s created (%s)", r, shortSHA(cur))
		}
		if cur != old {
			return fmt.Sprintf("remote ref %s moved (%s -> %s)", r, shortSHA(old), shortSHA(cur))
		}
	}
	return ""
}

func (k *tick) checkPushDetected(w *Bee, t *Cell) bool {
	if !t.RemoteRefsCaptured {
		return false
	}
	var detected string
	if cur, err := snapshotRemoteRefs(k.h, w.CWD); err == nil {
		if d := diffRemoteRefs(t.RemoteRefs, cur); d != "" {
			detected = d + " in ."
		}
	}
	if detected == "" {
		for _, sub := range w.Subs {
			if cur, err := snapshotRemoteRefs(k.h, filepath.Join(w.CWD, sub)); err == nil {
				if d := diffRemoteRefs(t.SubRemoteRefs[sub], cur); d != "" {
					detected = d + " in " + sub
					break
				}
			}
		}
	}
	if detected == "" {
		return false
	}
	k.emit(t, "push_detected", detected)
	k.block(t, "push detected: "+detected)
	return true
}

func (k *tick) checkHookIntegrity(w *Bee, t *Cell) {
	if t.HookWarned {
		return
	}
	for _, rel := range append([]string{""}, w.Subs...) {
		label, dir := ".", w.CWD
		if rel != "" {
			label, dir = rel, filepath.Join(w.CWD, rel)
		}
		st := inspectRepoGuard(k.h, label, dir)
		if !st.Installed {
			t.HookWarned = true
			msg := fmt.Sprintf("push guard missing in %s (%s) while bee %s is running cell #%d", st.Label, st.Framework, w.Bee, t.ID)
			k.emit(t, "guard_missing", msg)
			k.tellQueen("[hive] " + msg)
			return
		}
	}
}

func sharedTreeWarningsFromConfig(cfg *Config, activeOnly bool) []string {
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
		if !spec.Comb {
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

func sharedTreeWarningsFromState(st *State) []string {
	_, warns := sharedTreeStateWarns(st, false)
	return warns
}

func sharedTreeStateWarns(st *State, onlyUnwarned bool) (bees []string, warns []string) {
	if st == nil {
		return nil, nil
	}
	names := make([]string, 0, len(st.Bees))
	for n := range st.Bees {
		if n != "queen" {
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

func markSharedTreeWarned(st *State) string {
	bees, warns := sharedTreeStateWarns(st, true)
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
	joined := markSharedTreeWarned(k.st)
	if joined == "" {
		return
	}
	k.emit(nil, "shared_tree", joined)
	k.tellQueen("[hive] shared_tree warning: " + joined)
}
