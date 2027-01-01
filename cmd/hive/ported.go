package main

import (
	"slices"
	"strings"
)

// A cell's commit reaches main in more ways than a merge: the queen
// fast-forwards main to it, cherry-picks or squashes it under another id.

// unportedCommits lists "<sha> <subject>", oldest first, of the commits of rev
// that main lacks. A commit is on main when main reaches it, has one with the
// same patch id or one that says it was cherry-picked from it (-x), or when
// merging rev into main would change nothing (a squash, or a port whose
// context or resolved conflicts changed the patch).
func unportedCommits(h Host, dir, main, rev string) ([]string, error) {
	out, err := h.Git(dir, "log", "--reverse", "--format=%H %h %s", rev, "--not", main)
	if err != nil {
		return nil, err
	}
	lines := nonEmptyLines(out)
	if len(lines) == 0 || mergeAddsNothing(h, dir, main, rev) {
		return nil, nil
	}
	cherry, err := h.Git(dir, "cherry", main, rev)
	if err != nil {
		return nil, err
	}
	samePatch := nonEmptyLines(cherry)
	var unported []string
	for _, l := range lines {
		full, rest, _ := strings.Cut(l, " ")
		if slices.Contains(samePatch, "- "+full) {
			continue
		}
		picked, err := h.Git(dir, "log", "-1", "--format=%h", "--fixed-strings", "--grep=cherry picked from commit "+full, main)
		if err != nil {
			return nil, err
		}
		if picked == "" {
			unported = append(unported, rest)
		}
	}
	return unported, nil
}

// mergeAddsNothing reports whether main already holds everything rev changes.
// false when git cannot tell (a conflict, or git older than 2.38).
func mergeAddsNothing(h Host, dir, main, rev string) bool {
	merged, err := h.Git(dir, "merge-tree", "--write-tree", main, rev)
	if err != nil {
		return false
	}
	if tree, err := h.Git(dir, "rev-parse", main+"^{tree}"); err != nil || merged != tree {
		return false
	}
	// Changes that cancel out merge to nothing too, though main never had them.
	fork, err := h.Git(dir, "merge-base", main, rev)
	if err != nil {
		return false
	}
	_, err = h.Git(dir, "diff", "--quiet", fork, rev)
	return err != nil
}

// madeHere returns the commits made in the worktree at dir, by the reflog of
// its HEAD: a fast-forward, checkout or reset onto a commit does not make it.
// Without a reflog it is empty.
func madeHere(h Host, dir string) map[string]bool {
	out, err := h.Git(dir, "log", "-g", "--format=%H %gs", "HEAD", "--")
	if err != nil {
		return nil
	}
	made := map[string]bool{}
	for _, l := range nonEmptyLines(out) {
		sha, subject, _ := strings.Cut(l, " ")
		if makesCommit(subject) {
			made[sha] = true
		}
	}
	return made
}

// makesCommit reports whether a HEAD reflog subject is one git writes for a
// new commit.
func makesCommit(subject string) bool {
	action, result, _ := strings.Cut(subject, ": ")
	switch {
	case strings.EqualFold(result, "fast-forward"):
		return false
	case strings.HasPrefix(action, "commit"), action == "am", action == "cherry-pick", action == "revert":
		return true
	case strings.HasPrefix(action, "merge "), strings.HasPrefix(action, "pull"):
		return strings.HasPrefix(result, "Merge made by")
	}
	step, ok := strings.CutPrefix(action, "rebase (")
	return ok && step != "start)" && step != "finish)"
}

// countLanded adds back the commits of the cell that main reaches by now: the
// queen fast-forwarded main to them before the keeper looked. A commit made
// in this worktree is the cell's wherever main is.
func (rc *repoCount) countLanded(h Host, dir, rng, main string) error {
	made := madeHere(h, dir)
	if len(made) == 0 {
		return nil
	}
	all, err := h.Git(dir, "rev-list", "--topo-order", rng)
	if err != nil {
		return err
	}
	ahead, err := h.Git(dir, "rev-list", rng, "^"+main)
	if err != nil {
		return err
	}
	notMain := nonEmptyLines(ahead)
	commits := nonEmptyLines(all)
	var mine []string
	landed, onTop := false, false
	for i, sha := range commits {
		onMain := !slices.Contains(notMain, sha)
		if onMain && !made[sha] {
			continue
		}
		if len(mine) == 0 {
			onTop = i == 0
		}
		landed = landed || onMain
		mine = append(mine, sha)
	}
	if landed {
		rc.mine, rc.onTop, rc.landed = mine, onTop, true
		rc.commits, rc.fromMain = len(mine), len(commits)-len(mine)
	}
	return nil
}
