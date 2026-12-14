package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// contextAuto is the context policy the keeper resolves itself to keep,
// compact or reset from the bee's next queued cell (autoContext).
const contextAuto = "auto"

// autoContext picks the context action after cell doneID of bee, from the
// first queued cell of that bee, by fixed rules in this order:
//
//   - no queued cell: reset
//   - the next cell has --after doneID and doneID itself has --after a cell
//     of the same bee (the bee is mid-chain): keep
//   - the next cell has --after doneID: compact
//   - the next cell shares the spec directory or the title topic (the word
//     before the first ':') of cell doneID: compact
//   - otherwise: reset
//
// reason says which rule applied, for cell show and the gate event.
func autoContext(st *State, bee string, doneID int) (mode, reason string) {
	var next *Cell
	for _, c := range st.Cells {
		if c.Bee == bee && c.Status == CellTodo {
			next = c
			break
		}
	}
	if next == nil {
		return "reset", "no next cell is queued for bee " + bee
	}
	done := st.cell(doneID)
	if done == nil {
		return "reset", fmt.Sprintf("cell #%d is not in the state", doneID)
	}
	if slices.Contains(next.After, done.ID) {
		for _, a := range done.After {
			if p := st.cell(a); p != nil && p.Bee == bee {
				return "keep", fmt.Sprintf("bee %s is mid-chain: cell #%d follows #%d and next cell #%d depends on it", bee, done.ID, p.ID, next.ID)
			}
		}
		return "compact", fmt.Sprintf("next cell #%d depends on it", next.ID)
	}
	if done.SpecDir != "" && done.SpecDir == next.SpecDir {
		return "compact", fmt.Sprintf("next cell #%d shares spec directory %s", next.ID, done.SpecDir)
	}
	if topic := titleTopic(done.Title); topic != "" && topic == titleTopic(next.Title) {
		return "compact", fmt.Sprintf("next cell #%d shares title topic %q", next.ID, topic)
	}
	return "reset", fmt.Sprintf("next cell #%d is unrelated (no --after #%d, no shared title topic or spec directory)", next.ID, done.ID)
}

// titleTopic is the topic of a cell title: the single word before its first
// ':' ("auth: add login" -> "auth"), lower-cased; "" when there is none.
func titleTopic(title string) string {
	head, _, ok := strings.Cut(title, ":")
	head = strings.ToLower(strings.TrimSpace(head))
	if !ok || head == "" || strings.ContainsAny(head, " \t") {
		return ""
	}
	return head
}

// specTopic is the spec directory a cell records for its --spec file p: the
// path below <hiveDir>/specs/ for a spec in a subdirectory there, else the
// absolute directory of p. Specs directly in <hiveDir>/specs/ share no topic,
// so they record "".
func specTopic(p, hiveDir string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(abs)
	if hiveDir == "" {
		return dir
	}
	root := filepath.Join(hiveDir, "specs")
	if dir == root {
		return ""
	}
	if rel, err := filepath.Rel(root, dir); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return dir
}
