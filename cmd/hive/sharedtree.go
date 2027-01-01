package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// treeWaitPrefix starts the note of a todo cell the keeper holds because a
// cell of another bee runs in the same working tree.
const treeWaitPrefix = "waiting: tree shared with #"

// checksOff reports whether the commit-count and scope checks are off for
// the cell: it runs with --parallel, or another cell ran in its tree at the
// same time. Its commits and files are then mixed with the other cell's, so
// no count or scope result belongs to it alone.
func (c *Cell) checksOff() bool {
	return c.Parallel || len(c.SharedWith) > 0
}

// treeOf is the working tree bee w works in: the top level of the git
// worktree at its cwd, symlinks resolved. Two bees with the same tree share
// one index and one HEAD, whatever their names.
func (k *tick) treeOf(w *Bee) string {
	if key, ok := k.trees[w.Bee]; ok {
		return key
	}
	dir := w.CWD
	if top, err := k.h.Git(w.CWD, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		dir = top
	}
	key := resolvePathKey(dir)
	if k.trees == nil {
		k.trees = map[string]string{}
	}
	k.trees[w.Bee] = key
	return key
}

// treeMates lists the running cells of other bees in w's tree, in cell order.
func (k *tick) treeMates(w *Bee) []*Cell {
	var mates []*Cell
	for _, c := range k.st.Cells {
		if c.Status != CellRunning || c.Bee == w.Bee {
			continue
		}
		if o := k.st.Bees[c.Bee]; o != nil && k.treeOf(o) == k.treeOf(w) {
			mates = append(mates, c)
		}
	}
	return mates
}

// holdForTree keeps todo cell t from starting while a cell of another bee
// runs in the same tree, unless t runs with --parallel. The held cell's note
// says which cell it waits for; the note goes when the tree is free.
func (k *tick) holdForTree(w *Bee, t *Cell) bool {
	if !t.Parallel {
		if mates := k.treeMates(w); len(mates) > 0 {
			m := mates[0]
			note := treeWaitPrefix + strconv.Itoa(m.ID)
			if t.Note != note {
				t.Note = note
				k.emit(t, "tree_wait", fmt.Sprintf("%s: bee %s works in the same tree as bee %s, so the cell starts when #%d finishes (hive cell add --parallel runs a cell at the same time)", note, w.Bee, m.Bee, m.ID))
			}
			return true
		}
	}
	if strings.HasPrefix(t.Note, treeWaitPrefix) {
		t.Note = ""
	}
	return false
}

// markShared records that running cell t and every other running cell in
// its tree ran at the same time: each gets the other's id in SharedWith,
// which turns its commit-count and scope checks off for the rest of the
// cell. Each new pair is reported once, to the queen too unless one of the
// two was added with --parallel: she asked for that.
func (k *tick) markShared(t *Cell) {
	w := k.st.Bees[t.Bee]
	if w == nil {
		return
	}
	for _, c := range k.treeMates(w) {
		if !slices.Contains(c.SharedWith, t.ID) {
			c.SharedWith = append(c.SharedWith, t.ID)
		}
		if slices.Contains(t.SharedWith, c.ID) {
			continue
		}
		t.SharedWith = append(t.SharedWith, c.ID)
		msg := fmt.Sprintf("cells #%d (%s) and #%d (%s) run in the same tree %s at the same time: their commit-count and scope checks are off, and no bee is told to squash, amend or revert", c.ID, c.Bee, t.ID, t.Bee, k.treeOf(w))
		k.emit(t, "tree_shared", msg)
		if !t.Parallel && !c.Parallel {
			k.tellQueen("tree_shared", fmt.Sprintf("[hive] cell #%d tree_shared (%s): %s", t.ID, t.Bee, msg))
		}
	}
}

// markSharedTrees marks every pair of running cells that share a tree. A
// dispatch marks its own pair; this catches a blocked cell resumed while
// another cell runs in its tree.
func (k *tick) markSharedTrees() {
	running := 0
	for _, c := range k.st.Cells {
		if c.Status == CellRunning {
			running++
		}
	}
	if running < 2 {
		return
	}
	for _, c := range k.st.Cells {
		if c.Status == CellRunning {
			k.markShared(c)
		}
	}
}

// guardWarning reports contract guard findings the bee is not asked to fix.
// They go to the queen: in a tree another cell shared they may be that
// cell's, and in a checkout others commit in, an amend could rewrite theirs.
func (k *tick) guardWarning(t *Cell, findings string) {
	why := "others committed after or between the bee's commits, or main already has them, so a fix could rewrite history that is not the bee's alone"
	if t.checksOff() {
		why = "another cell ran in this tree, so the finding may be its, and an amend could rewrite its commit"
	}
	msg := findings + " (not sent to the bee: " + why + ")"
	k.emit(t, "guard_warning", msg)
	k.tellQueen("guard_warning", fmt.Sprintf("[hive] cell #%d guard_warning (%s): %s", t.ID, t.Bee, msg))
}
