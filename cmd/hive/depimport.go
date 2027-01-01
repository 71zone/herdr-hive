package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// cellCommit is one id of Cell.Commit: SHA in the bee's own repo (rel ""),
// or REL:SHA in a child or external repo. Ids of one repo are oldest first.
type cellCommit struct{ Rel, SHA string }

func (c cellCommit) String() string {
	if c.Rel == "" {
		return c.SHA
	}
	return c.Rel + ":" + c.SHA
}

func recordedCommits(commit string) []cellCommit {
	var out []cellCommit
	for _, id := range strings.Fields(commit) {
		rel, sha := splitCommitID(id)
		out = append(out, cellCommit{rel, sha})
	}
	return out
}

// depCommit is one commit of another bee, in one repo: rel "" is the bee's own
// repo, else a child or external repo.
type depCommit struct {
	Dep *Cell // the --after cell that made it; nil for a commit carried by a swarm
	Bee string
	Rel string
	SHA string
}

// splitCommitID splits a commit id, "sha" or "repo:sha".
func splitCommitID(id string) (rel, sha string) {
	if rel, sha, ok := strings.Cut(id, ":"); ok {
		return rel, sha
	}
	return "", id
}

// carriedCommits lists the commits on the comb branch of w that its main
// branch lacks, oldest first per repo, as ids like Cell.Commit. lost says for
// which repos they could not be read.
func (k *tick) carriedCommits(w *Bee) (ids, lost, detached []string) {
	if w == nil || w.Comb == "" {
		return nil, nil, nil
	}
	for _, p := range combParts(k.h, k.cfg, w.Comb, w.Branch) {
		if p.Err != "" && len(p.Unmerged) == 0 {
			lost = append(lost, repoName(p.Name)+": "+p.Err)
			continue
		}
		for _, l := range p.Unmerged { // "<sha> <subject>" (unportedCommits)
			sha, _, _ := strings.Cut(l, " ")
			if w.Branch != "" {
				if _, err := k.h.Git(p.Dir, "merge-base", "--is-ancestor", sha, w.Branch); err != nil {
					detached = append(detached, repoName(p.Name)+": "+l)
				}
			}
			if p.Name != "" {
				sha = p.Name + ":" + sha
			}
			ids = append(ids, sha)
		}
	}
	return ids, lost, detached
}

// incomingCommits lists what dispatch brings into the comb for t: the commits
// a swarm carried over, then those of its --after cells of other bees.
func incomingCommits(st *State, t *Cell) []depCommit {
	var out []depCommit
	for _, id := range t.Carried {
		rel, sha := splitCommitID(id)
		out = append(out, depCommit{Bee: t.From, Rel: rel, SHA: sha})
	}
	return append(out, crossBeeDeps(st, t)...)
}

// crossBeeDeps lists the commits of every cell t waits on with --after,
// directly or through other cells, that another bee made: oldest finished
// first. Cells of t's own bee are walked through but bring nothing: their
// commits are on the bee's branch already.
func crossBeeDeps(st *State, t *Cell) []depCommit {
	seen := map[int]bool{}
	var cells []*Cell
	var walk func(ids []int)
	walk = func(ids []int) {
		for _, id := range ids {
			d := st.cell(id)
			if d == nil || seen[id] {
				continue
			}
			seen[id] = true
			walk(d.After)
			if d.Bee != t.Bee && d.Status == CellDone && d.Commit != "" {
				cells = append(cells, d)
			}
		}
	}
	walk(t.After)
	slices.SortStableFunc(cells, func(a, b *Cell) int {
		if c := a.Finished.Compare(b.Finished); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	var out []depCommit
	for _, d := range cells {
		for _, c := range recordedCommits(d.Commit) {
			out = append(out, depCommit{Dep: d, Bee: d.Bee, Rel: c.Rel, SHA: c.SHA})
		}
	}
	return out
}

// repoName is how notes name a repo of a comb: "." for the bee's own repo.
func repoName(rel string) string {
	if rel == "" {
		return "."
	}
	return rel
}

// importDeps brings into w's comb every incoming commit of t (see
// incomingCommits) that the comb branch does not hold yet (by ancestry, patch
// id, a `cherry picked from commit` line, or content), oldest first, with git
// cherry-pick. A commit the comb lacks is fetched from the comb of the bee
// that made it, else from the project repo. A bee without a comb works in
// the project repo itself and gets nothing. On a dirty repo, a conflict or a
// git error it aborts the pick and returns the note to block t with; the
// commits picked before stay. Each picked commit is recorded in t.Imported.
func (k *tick) importDeps(w *Bee, t *Cell) (note string) {
	if w.Comb == "" {
		return ""
	}
	deps := incomingCommits(k.st, t)
	if len(deps) == 0 {
		return ""
	}
	picked := false
	defer func() {
		if picked {
			recordBeeIdleHEAD(k.h, w) // the picks are not a rogue commit
		}
	}()
	clean := map[string]bool{}
	for i, d := range deps {
		if d.Rel != "" && !slices.Contains(w.Subs, d.Rel) {
			continue // the bee does not work in this repo
		}
		dir := w.CWD
		if d.Rel != "" {
			dir = w.SubDir(d.Rel)
		}
		// ref names the source: the --after cell, else the bee it was swarmed from.
		ref, sha := d.Bee, d.SHA
		what := ""
		if d.Dep != nil {
			ref = "#" + strconv.Itoa(d.Dep.ID)
			what = fmt.Sprintf("%s (%s:%s, bee %s)", ref, repoName(d.Rel), sha, d.Bee)
		} else {
			sha = shortSHA(sha)
			what = fmt.Sprintf("%s:%s of bee %s", repoName(d.Rel), sha, d.Bee)
		}
		fail := func(why string) string {
			return fmt.Sprintf("cannot import %s into the comb of %s: %s; then `hive cell resume %d`", what, w.Bee, why, t.ID)
		}
		full, err := k.depObject(dir, d)
		if err != nil {
			return fail(err.Error())
		}
		have, err := k.h.Git(dir, "cherry", "HEAD", full, full+"^")
		if err != nil {
			return fail(err.Error())
		}
		if !strings.HasPrefix(have, "+") {
			continue // HEAD reaches it, or holds the same patch
		}
		if marked, err := k.h.Git(dir, "log", "-1", "--format=%h", "--fixed-strings", "--grep=cherry picked from commit "+full, "HEAD"); err == nil && marked != "" {
			continue // picked by hand with -x
		}
		if k.depContained(dir, full, d.Rel, deps[i+1:]) {
			continue // squashed, or ported with another patch
		}
		if !clean[dir] {
			status, err := k.h.Git(dir, "status", "--porcelain")
			if err != nil {
				return fail(err.Error())
			}
			if files := porcelainPaths(status); len(files) > 0 {
				return fail("the working tree has uncommitted changes (" + strings.Join(files, ", ") + "); commit or stash them in " + dir)
			}
			clean[dir] = true
		}
		if _, err := k.h.Git(dir, "cherry-pick", full); err != nil {
			conflicts, _ := k.h.Git(dir, "diff", "--name-only", "--diff-filter=U")
			_, _ = k.h.Git(dir, "cherry-pick", "--abort")
			why := "cherry-pick failed: " + err.Error()
			if files := nonEmptyLines(conflicts); len(files) > 0 {
				why = "cherry-pick conflicts in " + strings.Join(files, ", ")
			}
			return fail(why + "; fix it in " + dir + " (`git cherry-pick -x " + sha + "`, resolve, commit, or rebase the comb onto " + d.Bee + "'s branch)")
		}
		picked = true
		to, _ := k.h.Git(dir, "rev-parse", "--short", "HEAD")
		entry := fmt.Sprintf("%s %s:%s as %s", ref, repoName(d.Rel), sha, to)
		t.Imported = append(t.Imported, entry)
		k.emit(t, "imported", entry+" into the comb of "+w.Bee)
	}
	return ""
}

// depContained reports whether the comb at dir already holds the content of
// full (mergeAddsNothing), or of a later dependency of the same repo built on
// it: a squash of both, where the later one changed lines of the earlier.
func (k *tick) depContained(dir, full, rel string, later []depCommit) bool {
	if mergeAddsNothing(k.h, dir, "HEAD", full) {
		return true
	}
	for _, d := range later {
		if d.Rel != rel {
			continue
		}
		tip, err := k.depObject(dir, d)
		if err != nil {
			continue // its own turn reports it
		}
		if _, err := k.h.Git(dir, "merge-base", "--is-ancestor", full, tip); err == nil && mergeAddsNothing(k.h, dir, "HEAD", tip) {
			return true
		}
	}
	return false
}

// depObject returns the full id of d's commit in dir, fetching it first
// from where it was made (the comb of its bee, else the project repo) when
// dir does not have it.
func (k *tick) depObject(dir string, d depCommit) (string, error) {
	if full, err := k.h.Git(dir, "rev-parse", "--verify", "--quiet", d.SHA+"^{commit}"); err == nil && full != "" {
		return full, nil
	}
	var srcs []string
	if src := k.st.Bees[d.Bee]; src != nil {
		if d.Rel == "" {
			srcs = append(srcs, src.CWD)
		} else {
			srcs = append(srcs, src.SubDir(d.Rel))
		}
	}
	if k.cfg != nil && k.cfg.Repo != "" {
		srcs = append(srcs, filepath.Join(k.cfg.Repo, d.Rel))
	}
	for _, src := range srcs {
		full, err := k.h.Git(src, "rev-parse", "--verify", "--quiet", d.SHA+"^{commit}")
		if err != nil || full == "" {
			continue
		}
		if _, err := k.h.Git(dir, "fetch", "--no-tags", "--quiet", src, full); err == nil {
			return full, nil
		}
	}
	return "", fmt.Errorf("commit %s is not in the comb and could not be fetched from %s", d.SHA, strings.Join(srcs, " or "))
}

// porcelainPaths lists the paths of `git status --porcelain` output. The
// host trims the output, so the first line may have lost its leading space.
func porcelainPaths(status string) []string {
	var out []string
	for _, l := range nonEmptyLines(status) {
		l = strings.TrimSpace(l)
		if i := strings.IndexByte(l, ' '); i >= 0 {
			l = strings.TrimSpace(l[i+1:])
		}
		out = append(out, l)
	}
	return out
}

// importedText is the imported line of hive cell show.
func importedText(t *Cell) string {
	if len(t.Imported) == 0 {
		return ""
	}
	return nCommits(len(t.Imported)) + " of other bees: " + strings.Join(t.Imported, ", ")
}
