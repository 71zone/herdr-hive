package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A bee without a comb works in a checkout the queen and the human use too,
// so a commit or a change found there is not the bee's by itself. The
// git hooks of the bee's tab record every commit the bee makes, and
// the keeper checks only those.

// commitLogEnv names the file that hook appends to.
const commitLogEnv = "HIVE_COMMIT_LOG"

// sharedCheckoutCaveat ends every fix the keeper asks of a bee without a comb.
const sharedCheckoutCaveat = " The queen and the human work in this checkout too: amend, reset, revert or delete only what you made yourself, and do not amend unless `git log -1` shows your own commit."

// commitLogPath is in the shared dir, which a sandboxed bee can write to.
func commitLogPath(repo, bee string) string {
	return filepath.Join(hiveDirOf(repo), "commits", bee)
}

// beeCommits returns the commits bee w made, by full id. nil means hive does
// not record them: w has a comb of its own, its workspace uses lefthook, or
// its tab is older than the record.
func beeCommits(w *Bee) map[string]bool {
	if w.Comb != "" || w.CommitLog == "" {
		return nil
	}
	b, err := os.ReadFile(w.CommitLog)
	if err != nil && !os.IsNotExist(err) {
		return nil
	}
	mine := map[string]bool{}
	for _, sha := range splitLines(string(b)) {
		mine[sha] = true
	}
	return mine
}

// countOwn counts the commits of rng that are in mine as the cell's, and the
// rest as others'.
func (rc *repoCount) countOwn(h Host, dir, base, rng string, mine map[string]bool) error {
	out, err := h.Git(dir, "rev-list", "--topo-order", rng)
	if err != nil {
		return err
	}
	all := splitLines(out)
	for i, sha := range all {
		if !mine[sha] {
			continue
		}
		if len(rc.mine) == 0 {
			rc.onTop = i == 0
		}
		rc.mine = append(rc.mine, sha)
	}
	rc.attributed, rc.commits, rc.others = true, len(rc.mine), len(all)-len(rc.mine)
	switch {
	case rc.commits < 2:
	case rc.others == 0:
		rc.reset = base
	case rc.onTop:
		// `git reset --soft` is safe only when it drops no commit of others.
		oldest := rc.mine[len(rc.mine)-1] + "^"
		if n, err := revCount(h, dir, "rev-list", "--count", "HEAD", "^"+oldest); err == nil && n == rc.commits {
			rc.reset, err = h.Git(dir, "rev-parse", "--short", oldest)
			return err
		}
	}
	return nil
}

// reachesBeeCommit reports whether to holds a commit in mine made since base.
func reachesBeeCommit(h Host, dir, base, to string, mine map[string]bool) bool {
	args := []string{"rev-list", to}
	if base != "" {
		args = append(args, "^"+base)
	}
	out, err := h.Git(dir, args...)
	return err == nil && slices.ContainsFunc(splitLines(out), func(sha string) bool { return mine[sha] })
}

// dirtSnapshot lists, per repo of a bee without a comb, the paths that
// already had changes before its cell started.
func dirtSnapshot(h Host, w *Bee) map[string][]string {
	if w.Comb != "" {
		return nil
	}
	var snap map[string][]string
	for _, rel := range append([]string{""}, w.Subs...) {
		dir := w.CWD
		if rel != "" {
			dir = w.SubDir(rel)
		}
		out, err := h.Git(dir, "status", "--porcelain")
		if paths := dirtyPaths(out); err == nil && len(paths) > 0 {
			if snap == nil {
				snap = map[string][]string{}
			}
			snap[rel] = paths
		}
	}
	return snap
}

// dirtCheck tells whether `git status --porcelain` output of repo rel holds a
// change the bee must commit. In a checkout the bee shares, a change made
// before the cell started, or to a file no bee may commit (hive.yaml, which
// `hive config set` writes), is someone else's.
func (k *tick) dirtCheck(w *Bee, t *Cell, rel string) func(string) bool {
	if w.Comb != "" {
		return treeDirty
	}
	before, deny := t.PreDirty[rel], denyGlobs(k.cfg, t)
	return func(porcelain string) bool {
		return slices.ContainsFunc(dirtyPaths(porcelain), func(p string) bool {
			_, denied := matchAnyGlob(deny, rel, p)
			return !denied && !slices.Contains(before, p)
		})
	}
}

// unsquashedWarning tells the queen about a cell that keeps more than one
// commit of its bee because others committed between them.
func unsquashedWarning(rel string, bee string, ids []string) string {
	where := ""
	if rel != "" {
		where = "In `" + rel + "`: "
	}
	return fmt.Sprintf("%sbee %s made %d commits (%s) with commits of others between or after them; squashing them would rewrite those, so the cell keeps them all.", where, bee, len(ids), strings.Join(ids, ", "))
}
