package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// eventBeeRenamed is the event of `hive bee rename`: From is the old name, To
// the new one. readEvents gives the older events of that bee its new name.
const eventBeeRenamed = "bee_renamed"

// BeeRename is one `hive bee rename`. Combs keep the old name in their
// directory and branch, so hive needs it to tell whose comb it is.
type BeeRename struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"at"`
}

// currentName is what the bee called name at time at is called after
// renames (oldest first). A bee added later under a freed name is another one.
func currentName(renames []BeeRename, name string, at time.Time) string {
	for _, r := range renames {
		if r.From == name && at.Before(r.At) {
			name = r.To
		}
	}
	return name
}

// renameInEvents gives every event of a renamed bee the bee's current name,
// so stats and reports count its cells before and after the rename as one bee.
func renameInEvents(evs []Event) {
	var renames []BeeRename
	for _, e := range evs {
		if e.Type == eventBeeRenamed {
			renames = append(renames, BeeRename{From: e.From, To: e.To, At: e.Time})
		}
	}
	if len(renames) == 0 {
		return
	}
	for i := range evs {
		e := &evs[i]
		if e.Type == eventBeeRenamed {
			continue
		}
		e.Bee = currentName(renames, e.Bee, e.Time)
		e.From = currentName(renames, e.From, e.Time)
		e.To = currentName(renames, e.To, e.Time)
	}
}

// renameBee replaces the bee name old everywhere the state holds it and
// returns how many cells and scheduled jobs it moved.
func (s *State) renameBee(old, name, agent string, now time.Time) (cells, jobs int) {
	if w := s.Bees[old]; w != nil {
		w.Bee, w.Agent = name, agent
		s.Bees[name] = w
		delete(s.Bees, old)
	}
	for _, c := range s.Cells {
		if c.Bee == old {
			c.Bee = name
			cells++
		}
		if c.From == old {
			c.From = name
		}
	}
	for _, q := range s.Questions {
		if q != nil && q.Bee == old {
			q.Bee = name
		}
	}
	for _, j := range s.Jobs {
		if j.target() != old {
			continue
		}
		jobs++
		if j.Cell != nil {
			j.Cell.To = name
		} else {
			j.Tell = name
		}
	}
	if s.SharedTreeWarnedBees[old] {
		s.SharedTreeWarnedBees[name] = true
	}
	delete(s.SharedTreeWarnedBees, old)
	s.Renames = append(s.Renames, BeeRename{From: old, To: name, At: now})
	return cells, jobs
}

// renameBeeNodes renames bees.<old> in the hive.yaml tree, in place, and
// every reserve and route that names it.
func renameBeeNodes(root *yaml.Node, old, name string) error {
	bees := nodeAt(root, []string{"bees"})
	i := mapIndex(bees, old)
	if i < 0 || mapIndex(bees, name) >= 0 {
		return fmt.Errorf("bees: changed while hive renamed %s; run the command again", old)
	}
	rename := func(n *yaml.Node) {
		if n != nil && n.Kind == yaml.ScalarNode && n.Value == old {
			n.Value, n.Tag = name, "!!str"
		}
	}
	rename(bees.Content[i])
	for j := 1; j < len(bees.Content); j += 2 {
		rename(nodeAt(bees.Content[j], []string{"reserve"}))
	}
	if routes := nodeAt(root, []string{"routes"}); routes != nil && routes.Kind == yaml.MappingNode {
		for j := 1; j < len(routes.Content); j += 2 {
			rename(routes.Content[j])
		}
	}
	return nil
}

// beeRename handles `hive bee rename OLD NEW [--dry-run]`. It holds the
// project lock from the first check to the last write, so the keeper sees
// either the old name everywhere or the new one. The order is: herdr agent,
// hive.yaml, state; a failure undoes the steps before it. The tab label and
// the event come last and only warn.
func (x cio) beeRename(args []string) error {
	c := newCommon("bee rename")
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return errors.New("usage: hive bee rename OLD NEW [--dry-run]")
	}
	old, name := pos[0], pos[1]
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if old == "queen" {
		return errors.New("the queen is not in bees: and cannot be renamed")
	}
	spec, ok := cfg.Bees[old]
	if !ok {
		return fmt.Errorf("no bee %q in %s (bees: %s)", old, path, strings.Join(sortedKeys(cfg.Bees), ", "))
	}
	if !nameRe.MatchString(name) {
		return fmt.Errorf("%q is not a valid bee name: %s", name, nameRule)
	}
	if name == "queen" {
		return errors.New(`"queen" is a reserved name; give the bee another one`)
	}
	if _, ok := cfg.Bees[name]; ok {
		return fmt.Errorf("bee %q already exists in %s; give another name", name, path)
	}

	unlock, err := lockProject(cfg.Project)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := loadState(cfg.Project)
	if err != nil && !errors.Is(err, errNotUp) {
		return err
	}
	agent := cfg.Project + "-" + name
	var w *Bee
	alive := false
	if st != nil {
		if err := ownState(st, path); err != nil {
			return err
		}
		if st.Bees[name] != nil {
			return fmt.Errorf("a bee %q is still in the state although hive.yaml does not list it; close it first (hive rm %s) or give another name", name, name)
		}
		w = st.Bees[old]
		if alive, err = renamable(x.h, st, old, w); err != nil {
			return err
		}
	}
	if info, err := x.h.AgentInfo(agent); err == nil {
		return fmt.Errorf("herdr already has an agent %s (pane %s); close it or give another name", agent, info.PaneID)
	}
	ch, err := prepareConfigEdit(path, func(root *yaml.Node) error { return renameBeeNodes(root, old, name) })
	if err != nil {
		return err
	}
	defer ch.discard()

	now := time.Now().UTC()
	oldAgent, cells, jobs := "", 0, 0
	if w != nil {
		oldAgent = w.Agent
	}
	if st != nil {
		cells, jobs = st.renameBee(old, name, agent, now)
	}
	summary := func() {
		if cells+jobs > 0 {
			fmt.Fprintf(x.out, "moved to %s: %d %s, %d scheduled %s\n", name, cells, plural(cells, "cell", "cells"), jobs, plural(jobs, "job", "jobs"))
		}
		switch {
		case w != nil && w.Comb != "":
			fmt.Fprintf(x.out, "comb stays as it is, with its old name: %s (branch %s)\n", w.Comb, w.Branch)
		case st == nil && spec.Comb:
			fmt.Fprintf(x.out, "the project has no state, so a comb kept from an earlier run of %s is not linked to %s (hive comb list)\n", old, name)
		}
		if alive {
			fmt.Fprintf(x.out, "herdr agent %s is now %s, tab %s/%s; the session keeps running\n", oldAgent, agent, cfg.Project, name)
			fmt.Fprintf(x.out, "not restarted: this tab still has HIVE_BEE=%s, so signals and log lines from it carry the old name; to change that, commit what is in its comb, then run `hive rm %s` and `hive spawn %s` (this ends the session)\n", old, name, name)
		}
	}
	printChange(x.out, ch, *dry)
	if *dry {
		fmt.Fprintln(x.out, "dry run: nothing was renamed; the command would do this:")
		summary()
		return nil
	}

	// undoAgent gives the agent its old name back and says how that went.
	undoAgent := func() string {
		if !alive {
			return ""
		}
		if err := x.h.AgentRename(agent, oldAgent); err != nil {
			return fmt.Sprintf("; the herdr agent is now %s and could not be renamed back (%v): run `herdr agent rename %s %s`", agent, err, agent, oldAgent)
		}
		return "; the herdr agent has its old name again"
	}
	if alive {
		if err := x.h.AgentRename(oldAgent, agent); err != nil {
			return fmt.Errorf("%w; nothing was renamed", err)
		}
	}
	if err := ch.commit(); err != nil {
		return fmt.Errorf("%w; %s and the state still say %s%s", err, path, old, undoAgent())
	}
	if st != nil {
		if err := st.save(); err != nil {
			back, berr := stageConfig(path, ch.new, ch.old, "not restored")
			if berr == nil {
				berr = back.commit()
			}
			if berr != nil {
				return fmt.Errorf("state not saved: %w; the state still says %s, but %s says %s and could not be restored (%v): rename the bee back in that file%s", err, old, path, name, berr, undoAgent())
			}
			return fmt.Errorf("state not saved: %w; %s was restored and still says %s%s", err, path, old, undoAgent())
		}
	}

	fmt.Fprintf(x.out, "bee %s renamed to %s in %s\n", old, name, path)
	if alive {
		if err := x.h.TabRename(w.Tab, cfg.Project+"/"+name); err != nil {
			fmt.Fprintf(x.err, "hive: warning: the bee is renamed, but its tab keeps the old label: %v\n", err)
		}
	}
	if st != nil {
		ev := Event{Time: now, Type: eventBeeRenamed, Bee: name, From: old, To: name, Msg: old + " is now " + name}
		if err := appendEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"), []Event{ev}); err != nil {
			fmt.Fprintf(x.err, "hive: warning: the bee is renamed, but hive stats and hive report keep its earlier cells under %s: %v\n", old, err)
		}
	}
	summary()
	return nil
}

// renamable refuses the rename of bee old while a cell runs or its agent is
// not idle. alive is false when the bee has no agent in herdr.
func renamable(h Host, st *State, old string, w *Bee) (alive bool, err error) {
	for _, c := range st.Cells {
		if c.Bee == old && c.Status == CellRunning {
			return false, fmt.Errorf("bee %s has running cell #%d; wait for it, or close it first (hive cell done %d, or hive cell cancel %d)", old, c.ID, c.ID, c.ID)
		}
	}
	if w == nil {
		return false, nil
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		// No such agent, unless herdr itself does not answer: then the bee may
		// be alive, and a rename would lose it.
		if _, lerr := h.AgentList(); lerr != nil {
			return false, fmt.Errorf("cannot tell whether bee %s is idle: %w", old, lerr)
		}
		return false, nil
	}
	if status != "idle" && status != "done" {
		return false, fmt.Errorf("bee %s is %s; wait until it is idle (hive status) or interrupt it (hive stop %s)", old, status, old)
	}
	return true, nil
}
