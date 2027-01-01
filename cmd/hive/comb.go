package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// combStamp is the UTC time in a comb's directory and branch name.
const combStamp = "20060102-150405"

// combBranchRe matches the branch createComb gives a comb: hive/<bee>-<utc>.
var combBranchRe = regexp.MustCompile(`^hive/(.+)-(\d{8}-\d{6})$`)

// combRef is one comb found on disk: its main worktree in the project repo.
type combRef struct {
	Dir, Bee, Branch, Stamp string // Bee is the bee's name now, also when the comb was made before a rename
}

// worktreeEntry is one record of `git worktree list --porcelain`.
type worktreeEntry struct {
	Path, Branch string // Branch without refs/heads/; "" when detached
	Prunable     bool
}

func listWorktrees(h Host, repo string) ([]worktreeEntry, error) {
	out, err := h.Git(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var all []worktreeEntry
	var cur *worktreeEntry
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			all = append(all, worktreeEntry{Path: strings.TrimPrefix(line, "worktree ")})
			cur = &all[len(all)-1]
		case cur == nil:
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			cur.Prunable = true
		}
	}
	return all, nil
}

// findCombs lists the combs of the project repo that are still on disk,
// newest first: worktrees of c.Repo named <repo>--<bee>-<utc> on branch
// hive/<bee>-<utc>, as createComb makes them. st (nil for none) knows the
// bees renamed since.
func findCombs(h Host, c *Config, st *State) ([]combRef, error) {
	wts, err := listWorktrees(h, c.Repo)
	if err != nil {
		return nil, err
	}
	var out []combRef
	for _, wt := range wts {
		m := combBranchRe.FindStringSubmatch(wt.Branch)
		if m == nil || wt.Prunable {
			continue
		}
		if filepath.Base(wt.Path) != fmt.Sprintf("%s--%s-%s", filepath.Base(c.Repo), m[1], m[2]) {
			continue
		}
		if _, err := os.Stat(wt.Path); err != nil {
			continue
		}
		dir := wt.Path // git reports the real path; keep the one createComb used
		if p := filepath.Join(c.Combs.Root, filepath.Base(wt.Path)); samePath(p, wt.Path) {
			dir = p
		}
		bee := m[1]
		if made, err := time.Parse(combStamp, m[2]); err == nil && st != nil {
			bee = currentName(st.Renames, bee, made)
		}
		out = append(out, combRef{Dir: dir, Bee: bee, Branch: wt.Branch, Stamp: m[2]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Stamp > out[j].Stamp })
	return out, nil
}

// samePath compares two paths, also after resolving symlinks.
func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// combOwner returns the bee in st whose recorded comb is dir ("" for none).
func combOwner(st *State, dir string) string {
	if st == nil {
		return ""
	}
	for _, name := range sortedBees(st) {
		if w := st.Bees[name]; w != nil && w.Comb != "" && samePath(w.Comb, dir) {
			return name
		}
	}
	return ""
}

// reusableComb finds the newest comb of bee that no bee in st records, is
// clean, and holds a worktree on the comb branch for every child and
// external repo with a commit. It reports each comb it passes over on log.
func reusableComb(h Host, c *Config, st *State, bee string, log io.Writer) (path, branch string, subs []string, ext map[string]ExtRepo, ok bool) {
	combs, err := findCombs(h, c, st)
	if err != nil {
		return "", "", nil, nil, false
	}
	for _, cb := range combs {
		if cb.Bee != bee || combOwner(st, cb.Dir) != "" {
			continue
		}
		subs, ext, why := checkReusable(h, c, cb)
		if why != "" {
			fmt.Fprintf(log, "hive: not reusing comb %s: %s\n", cb.Dir, why)
			continue
		}
		return cb.Dir, cb.Branch, subs, ext, true
	}
	return "", "", nil, nil, false
}

func checkReusable(h Host, c *Config, cb combRef) (subs []string, ext map[string]ExtRepo, why string) {
	children, err := c.SubRepos()
	if err != nil {
		return nil, nil, err.Error()
	}
	externals, err := c.ExtRepos()
	if err != nil {
		return nil, nil, err.Error()
	}
	type part struct{ name, repo, dir string }
	parts := []part{{"", c.Repo, cb.Dir}}
	for _, r := range children {
		parts = append(parts, part{r, filepath.Join(c.Repo, r), filepath.Join(cb.Dir, r)})
	}
	for _, name := range sortedKeys(externals) {
		parts = append(parts, part{name, externals[name].Repo, cb.Dir + "--" + name})
	}
	for _, p := range parts {
		label := p.name
		if label == "" {
			label = "the comb root"
		}
		if p.name != "" {
			if _, err := h.Git(p.repo, "rev-parse", "--verify", "HEAD"); err != nil {
				continue // createComb leaves such a repo out too
			}
			if !hasGit(p.dir) {
				return nil, nil, "no worktree of " + p.name
			}
		}
		if got, err := h.Git(p.dir, "rev-parse", "--abbrev-ref", "HEAD"); err != nil || got != cb.Branch {
			return nil, nil, fmt.Sprintf("%s is not on branch %s", label, cb.Branch)
		}
		if out, err := h.Git(p.dir, "status", "--porcelain"); err != nil || out != "" {
			return nil, nil, "uncommitted changes in " + label
		}
		if p.name == "" {
			continue
		}
		subs = append(subs, p.name)
		if _, isExt := externals[p.name]; isExt {
			if ext == nil {
				ext = map[string]ExtRepo{}
			}
			ext[p.name] = ExtRepo{Repo: p.repo, Dir: p.dir}
		}
	}
	return subs, ext, ""
}

// combPart is one git worktree of a comb: the comb root (Name ""), a child
// repo inside it, or a repo next to it at <comb>--<name>.
type combPart struct {
	Name, Owner, Dir string
	Unmerged         []string // "<sha> <subject>" the owner's main branch lacks (unportedCommits)
	Dirty            bool
	Err              string
}

// combParts finds every git worktree a comb has on disk, whatever repos:
// says now, and inspects each one against the main branch of its owner:
// both its HEAD and the comb branch of the owner, which removeComb deletes.
func combParts(h Host, c *Config, dir, branch string) []combPart {
	parts := []combPart{{Owner: c.Repo, Dir: dir}}
	seen := map[string]bool{}
	children, _ := c.SubRepos()
	if ents, err := os.ReadDir(dir); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				children = append(children, e.Name())
			}
		}
	}
	for _, r := range children {
		if p := filepath.Join(dir, r); !seen[r] && hasGit(p) {
			seen[r] = true
			parts = append(parts, combPart{Name: r, Dir: p})
		}
	}
	nexts, _ := filepath.Glob(dir + "--*")
	for _, p := range nexts {
		if hasGit(p) {
			parts = append(parts, combPart{Name: strings.TrimPrefix(p, dir+"--"), Dir: p})
		}
	}
	sort.SliceStable(parts[1:], func(i, j int) bool { return parts[1+i].Name < parts[1+j].Name })
	for i := range parts {
		p := &parts[i]
		if p.Owner == "" {
			common, err := h.Git(p.Dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
			if err != nil {
				p.Err = err.Error()
				continue
			}
			p.Owner = common
			if filepath.Base(common) == ".git" {
				p.Owner = filepath.Dir(common)
			}
			if samePath(p.Owner, p.Dir) {
				p.Err = "a repository of its own, not a worktree; move or remove it by hand"
				continue
			}
		}
		unmerged, err := unmergedCommits(h, p.Owner, p.Dir, branch)
		if err != nil {
			p.Err = err.Error()
			continue
		}
		p.Unmerged = unmerged
		status, err := h.Git(p.Dir, "status", "--porcelain")
		if err != nil {
			p.Err = err.Error()
			continue
		}
		p.Dirty = status != ""
	}
	return parts
}

// unmergedCommits lists the commits the main branch of owner lacks in the HEAD
// of the worktree at dir, when there is one, and on the comb branch of owner,
// which removing the comb deletes.
func unmergedCommits(h Host, owner, dir, branch string) ([]string, error) {
	main, err := mainBranch(h, owner)
	if err != nil {
		return nil, err
	}
	var revs []string
	if _, err := os.Stat(dir); err == nil {
		revs = append(revs, "HEAD")
	} else {
		dir = owner
	}
	if _, err := h.Git(owner, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		revs = append(revs, "refs/heads/"+branch)
	}
	var out []string
	for _, rev := range revs {
		lines, err := unportedCommits(h, dir, main, rev)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			if !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out, nil
}

// mainBranch is the ref a comb's commits must be reachable from: the local
// main or master branch, else origin/HEAD, else the branch checked out in
// the owning repo.
func mainBranch(h Host, repo string) (string, error) {
	for _, ref := range []string{"refs/heads/main", "refs/heads/master", "refs/remotes/origin/HEAD"} {
		if _, err := h.Git(repo, "rev-parse", "--verify", "--quiet", ref); err == nil {
			return ref, nil
		}
	}
	if b, err := h.Git(repo, "symbolic-ref", "-q", "HEAD"); err == nil && b != "" {
		return b, nil
	}
	return "", fmt.Errorf("%s has no main branch", repo)
}

// dirSize sums the sizes of the regular files below dir.
func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func partLabel(p combPart) string {
	if p.Name == "" {
		return "."
	}
	return p.Name
}

// combDirs is the worktrees of parts, as lostOnRemove reads them.
func combDirs(parts []combPart) []combDir {
	dirs := make([]combDir, len(parts))
	for i, p := range parts {
		dirs[i] = combDir{Label: p.Name, Dir: p.Dir, Main: p.Owner}
	}
	return dirs
}

// combList prints every comb of the project: where, whose, its branch, its
// size on disk, the commits not reachable from the main branch of each repo,
// and whether a bee in st records it (live) or not (orphan).
func combList(h Host, c *Config, st *State, out io.Writer) error {
	combs, err := findCombs(h, c, st)
	if err != nil {
		return err
	}
	if len(combs) == 0 {
		fmt.Fprintln(out, "no combs")
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "COMB\tBEE\tBRANCH\tSIZE\tUNMERGED\tSTATE")
	for _, cb := range combs {
		parts := combParts(h, c, cb.Dir, cb.Branch)
		size := int64(0)
		var unmerged []string
		for _, p := range parts {
			if p.Name == "" || !pathInside(cb.Dir, p.Dir) {
				size += dirSize(p.Dir)
			}
			switch {
			case p.Err != "":
				unmerged = append(unmerged, partLabel(p)+":?")
			case len(p.Unmerged) > 0:
				unmerged = append(unmerged, fmt.Sprintf("%s:%d", partLabel(p), len(p.Unmerged)))
			}
		}
		if len(unmerged) == 0 {
			unmerged = []string{"0"}
		}
		state := "orphan"
		if owner := combOwner(st, cb.Dir); owner != "" {
			state = "live (" + owner + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", cb.Dir, cb.Bee, cb.Branch, humanSize(size), strings.Join(unmerged, " "), state)
	}
	return tw.Flush()
}

// combGC removes every orphan comb (no bee in st records it) whose commits
// are all reachable from the main branch of their repo, in every repo that
// owns part of it. A comb with commits at risk is kept and they are printed;
// a comb with uncommitted changes, or with ignored files that exist nowhere
// else, is kept unless force. Then, in every
// owning repo, it prunes stale worktree records and deletes comb branches
// (hive/<bee>-<utc>) that no worktree has checked out, no bee records, and
// whose commits are all reachable from main.
func combGC(h Host, c *Config, st *State, force bool, out io.Writer) error {
	combs, err := findCombs(h, c, st)
	if err != nil {
		return err
	}
	var owners []string
	addOwner := func(o string) {
		if o == "" || !hasGit(o) {
			return
		}
		for _, have := range owners {
			if samePath(have, o) {
				return
			}
		}
		owners = append(owners, o)
	}
	addOwner(c.Repo)
	if subs, ext, err := c.WorkRepos(); err == nil {
		for _, s := range subs {
			if e, ok := ext[s]; ok {
				addOwner(e.Repo)
			} else {
				addOwner(filepath.Join(c.Repo, s))
			}
		}
	}
	removed, kept := 0, 0
	var errs []error
	for _, cb := range combs {
		if owner := combOwner(st, cb.Dir); owner != "" {
			continue
		}
		parts := combParts(h, c, cb.Dir, cb.Branch)
		var risk, dirty, broken []string
		for _, p := range parts {
			addOwner(p.Owner)
			switch {
			case p.Err != "":
				broken = append(broken, fmt.Sprintf("  %s: %s", partLabel(p), p.Err))
			case len(p.Unmerged) > 0:
				for _, l := range p.Unmerged {
					risk = append(risk, fmt.Sprintf("  %s: %s", partLabel(p), l))
				}
			}
			if p.Dirty {
				dirty = append(dirty, partLabel(p))
			}
		}
		var lost []string
		if !force && len(broken)+len(risk)+len(dirty) == 0 {
			if lost, err = lostOnRemove(h, combDirs(parts)); err != nil {
				broken = append(broken, "  "+err.Error())
			}
		}
		switch {
		case len(broken) > 0:
			kept++
			fmt.Fprintf(out, "kept comb %s: cannot check it\n%s\n", cb.Dir, strings.Join(broken, "\n"))
			continue
		case len(risk) > 0:
			kept++
			fmt.Fprintf(out, "kept comb %s: commits not reachable from main\n%s\n", cb.Dir, strings.Join(risk, "\n"))
			continue
		case len(dirty) > 0 && !force:
			kept++
			fmt.Fprintf(out, "kept comb %s: uncommitted changes in %s (--force removes them)\n", cb.Dir, strings.Join(dirty, ", "))
			continue
		case len(lost) > 0:
			kept++
			fmt.Fprintf(out, "kept comb %s: removing it deletes these gitignored files (--force removes them):\n%s\n", cb.Dir, lostList(lost))
			continue
		}
		var subs []string
		ext := map[string]ExtRepo{}
		for _, p := range parts[1:] {
			subs = append(subs, p.Name)
			ext[p.Name] = ExtRepo{Repo: p.Owner, Dir: p.Dir} // the owner git reports, whatever repos: says now
		}
		if err := removeComb(h, c.Repo, cb.Dir, subs, ext, true, cb.Branch); err != nil {
			errs = append(errs, fmt.Errorf("comb %s: %w", cb.Dir, err))
			continue
		}
		removed++
		fmt.Fprintf(out, "removed comb %s (bee %s, branch %s)\n", cb.Dir, cb.Bee, cb.Branch)
	}
	branches := 0
	for _, o := range owners {
		if _, err := h.Git(o, "worktree", "prune"); err != nil {
			errs = append(errs, fmt.Errorf("worktree prune in %s: %w", o, err))
			continue
		}
		n, err := gcCombBranches(h, st, o, out)
		if err != nil {
			errs = append(errs, err)
		}
		branches += n
	}
	fmt.Fprintf(out, "%d comb(s) removed, %d kept, %d leftover branch(es) deleted; pruned worktrees in %d repo(s)\n", removed, kept, branches, len(owners))
	return errors.Join(errs...)
}

// gcCombBranches deletes the comb branches of repo that no worktree has
// checked out and no bee in st records, when main reaches all their commits.
func gcCombBranches(h Host, st *State, repo string, out io.Writer) (int, error) {
	refs, err := h.Git(repo, "for-each-ref", "--format=%(refname:short)", "refs/heads/hive/")
	if err != nil {
		return 0, fmt.Errorf("branches of %s: %w", repo, err)
	}
	wts, err := listWorktrees(h, repo)
	if err != nil {
		return 0, err
	}
	used := map[string]bool{}
	for _, wt := range wts {
		used[wt.Branch] = true
	}
	if st != nil {
		for _, w := range st.Bees {
			if w != nil && w.Branch != "" {
				used[w.Branch] = true
			}
		}
	}
	n := 0
	for _, b := range nonEmptyLines(refs) {
		if used[b] || !combBranchRe.MatchString(b) {
			continue
		}
		main, err := mainBranch(h, repo)
		if err != nil {
			return n, err
		}
		lines, err := unportedCommits(h, repo, main, "refs/heads/"+b)
		if err != nil {
			return n, err
		}
		if len(lines) > 0 {
			fmt.Fprintf(out, "kept branch %s in %s: commits not reachable from main\n  %s\n", b, repo, strings.Join(lines, "\n  "))
			continue
		}
		if _, err := h.Git(repo, "branch", "-D", b); err != nil {
			return n, err
		}
		n++
		fmt.Fprintf(out, "deleted branch %s in %s\n", b, repo)
	}
	return n, nil
}

// behindRepo is one repo of a comb whose main branch has commits that the
// comb's HEAD lacks: work merged by other bees or the queen since.
type behindRepo struct {
	Name   string // "." for the comb root, else the child or external repo
	Main   string // short name of the main branch
	Behind int
}

// combBehind lists every repo of w's comb that is behind its main branch.
// A repo checked out on its main branch, or one that cannot be read, is
// left out.
func combBehind(h Host, w *Bee) []behindRepo {
	if w == nil || w.Comb == "" {
		return nil
	}
	var out []behindRepo
	for _, rel := range append([]string{""}, w.Subs...) {
		dir, name := w.CWD, "."
		if rel != "" {
			dir, name = w.SubDir(rel), rel
		}
		main := otherMainBranch(h, dir)
		if main == "" {
			continue
		}
		if n, err := revCount(h, dir, "rev-list", "--count", "HEAD.."+main); err == nil && n > 0 {
			out = append(out, behindRepo{Name: name, Main: shortRef(main), Behind: n})
		}
	}
	return out
}

// behindText reads "<repo>: comb N commits behind <main>" for each repo.
func behindText(bs []behindRepo) string {
	parts := make([]string, len(bs))
	for i, b := range bs {
		parts[i] = fmt.Sprintf("%s: comb %s behind %s", b.Name, nCommits(b.Behind), b.Main)
	}
	return strings.Join(parts, "; ")
}

// freshenComb runs before a cell of w is dispatched, while the bee is idle:
// each repo of its comb that is behind its main branch moves onto main, the
// same move as `hive comb sync` (a detached HEAD included), and a
// comb_synced event names it. A repo that cannot move (uncommitted changes,
// commits main lacks) keeps its base: then a --require-fresh cell is
// blocked, and any other cell starts after one comb_behind notice that says
// why sync is blocked. The queen hears that notice once per state of the
// comb, not at every cell. It returns false when the cell must not start.
func (k *tick) freshenComb(w *Bee, t *Cell) bool {
	if w.Comb == "" || len(k.treeMates(w)) > 0 {
		return true // no comb of its own, or a cell runs in this tree
	}
	bs := combBehind(k.h, w)
	var stale []behindRepo
	var why []string
	moved := false
	for _, b := range bs {
		dir := w.CWD
		if b.Name != "." {
			dir = w.SubDir(b.Name)
		}
		line, err := syncRepo(k.h, w.Bee, dir, b.Name)
		if err != nil {
			stale = append(stale, b)
			why = append(why, b.Name+": "+err.Error())
			continue
		}
		if line != "" {
			moved = true
			k.emit(t, "comb_synced", line)
		}
	}
	if moved {
		recordBeeIdleHEAD(k.h, w) // the move is not a rogue commit
	}
	if len(stale) == 0 {
		w.BehindNoted = ""
		return true
	}
	state := behindText(stale) + "; sync blocked: " + strings.Join(why, "; ")
	if t.RequireFresh {
		k.block(t, fmt.Sprintf("--require-fresh: %s. Commit, merge or drop that work, run `hive comb sync %s`, then `hive cell resume %d`", state, w.Bee, t.ID))
		return false
	}
	if state != w.BehindNoted {
		w.BehindNoted = state
		k.emit(t, "comb_behind", state+"; the cell starts on this older base (hive cell add --require-fresh blocks it instead)")
	}
	return true
}

func nCommits(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return fmt.Sprintf("%d commits", n)
}

// combSync moves every repo of bee's comb onto that repo's main branch, each
// repo on its own. A repo on the comb branch moves when its tree is clean and
// it holds no commit main lacks (unportedCommits: a commit the queen
// cherry-picked or squashed to main counts as merged). A repo on a detached HEAD under the same conditions is checked out
// detached at main's tip; no branch is made. No cell of the bee may be
// running. It prints one line per repo that moved or is blocked (with why,
// and for unmerged detached commits the command that keeps or drops them),
// and returns an error when any repo is blocked.
func combSync(h Host, st *State, bee string, out io.Writer) error {
	w, ok := st.Bees[bee]
	if !ok {
		return fmt.Errorf("no bee %q", bee)
	}
	if w.Comb == "" {
		return fmt.Errorf("bee %s has no comb; it works in the project repo", bee)
	}
	for _, t := range st.Cells {
		if t.Bee == bee && t.Status == CellRunning {
			return fmt.Errorf("cell #%d of bee %s is running; sync the comb when the bee is idle", t.ID, bee)
		}
	}
	moved, blocked := 0, 0
	for _, rel := range append([]string{""}, w.Subs...) {
		dir, name := w.CWD, "."
		if rel != "" {
			dir, name = w.SubDir(rel), rel
		}
		line, err := syncRepo(h, bee, dir, name)
		switch {
		case err != nil:
			blocked++
			fmt.Fprintf(out, "blocked %s: %v\n", name, err)
		case line != "":
			moved++
			fmt.Fprintln(out, line)
		}
	}
	if moved > 0 {
		recordBeeIdleHEAD(h, w) // the keeper must not take the move for a rogue commit
	}
	switch {
	case blocked > 0 && moved > 0:
		return fmt.Errorf("the comb of %s was synced in part: %s moved, %s blocked", bee, nRepos(moved), nRepos(blocked))
	case blocked > 0:
		return fmt.Errorf("the comb of %s was not synced; %s blocked, nothing was moved", bee, nRepos(blocked))
	case moved == 0:
		fmt.Fprintf(out, "the comb of %s is on main in every repo\n", bee)
	}
	return nil
}

func nRepos(n int) string {
	if n == 1 {
		return "1 repo"
	}
	return fmt.Sprintf("%d repos", n)
}

// syncRepo moves one repo of bee's comb onto its main branch and returns the
// line that says so, or "" when it is there already. An error says why the
// repo does not move; nothing in it changed then.
func syncRepo(h Host, bee, dir, name string) (string, error) {
	main, err := mainBranch(h, dir)
	if err != nil {
		return "", err
	}
	cur, err := h.Git(dir, "symbolic-ref", "-q", "HEAD")
	detached := err != nil || cur == ""
	if cur == main {
		return "", nil // the repo works on its main branch itself
	}
	if status, err := h.Git(dir, "status", "--porcelain"); err != nil {
		return "", err
	} else if status != "" {
		return "", errors.New("the working tree has uncommitted changes")
	}
	unmerged, err := unportedCommits(h, dir, main, "HEAD")
	if err != nil {
		return "", err
	}
	mainName := shortRef(main)
	if len(unmerged) > 0 && detached {
		head, _ := h.Git(dir, "rev-parse", "--short", "HEAD")
		return "", fmt.Errorf("detached HEAD %s has %s not on %s, at risk: %s; to keep them run `git -C %q switch -c hive/%s-keep` and merge that branch to %s; to drop them run `git -C %q checkout --detach %s`; then run `hive comb sync %s` again",
			head, nCommits(len(unmerged)), mainName, strings.Join(unmerged, ", "), dir, bee, mainName, dir, mainName, bee)
	}
	if len(unmerged) > 0 {
		return "", fmt.Errorf("%s not on %s: %s", nCommits(len(unmerged)), mainName, strings.Join(unmerged, ", "))
	}
	behind, err := revCount(h, dir, "rev-list", "--count", "HEAD.."+main)
	if err != nil {
		return "", err
	}
	ahead, err := revCount(h, dir, "rev-list", "--count", main+"..HEAD")
	if err != nil {
		return "", err
	}
	if behind == 0 && ahead == 0 {
		return "", nil
	}
	from, err := h.Git(dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	// Every commit of HEAD is on main: a fast-forward when the
	// branch has no commit of its own, else drop the copies. A detached HEAD
	// stays detached, at main's tip.
	args, what := []string{"merge", "--ff-only", "-q", main}, shortRef(cur)
	switch {
	case detached:
		args, what = []string{"checkout", "-q", "--detach", main}, "detached HEAD"
	case ahead > 0:
		args = []string{"reset", "--keep", main}
	}
	if _, err := h.Git(dir, args...); err != nil {
		return "", err
	}
	to, _ := h.Git(dir, "rev-parse", "--short", "HEAD")
	return fmt.Sprintf("%s: %s moved from %s to %s (%s)", name, what, from, to, mainName), nil
}

const combUsage = "usage: hive comb list | hive comb gc [--force] | hive comb sync BEE"

func cmdComb(args []string) error {
	if len(args) == 0 || (args[0] != "list" && args[0] != "gc" && args[0] != "sync") {
		return errors.New(combUsage)
	}
	c := newCommon("comb " + args[0])
	force := false
	if args[0] == "gc" {
		c.fs.BoolVar(&force, "force", false, "")
	}
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	if (args[0] == "sync") != (len(pos) == 1) || len(pos) > 1 {
		return errors.New(combUsage)
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	// Hold the state lock so no spawn or rm changes which combs are live meanwhile.
	unlock, err := lockProject(cfg.Project)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := loadState(cfg.Project)
	if errors.Is(err, errNotUp) {
		switch args[0] {
		case "gc":
			// Without a state no comb can be told live; gc would take every comb for an orphan.
			return fmt.Errorf("project %q has no state in %s, so live combs cannot be told from orphans; run hive comb gc where the project's state is (HIVE_STATE_DIR)", cfg.Project, projectDir(cfg.Project))
		case "sync":
			return fmt.Errorf("project %q has no state in %s, so it has no bee %q", cfg.Project, projectDir(cfg.Project), pos[0])
		}
		st, err = newState(cfg.Project), nil
	}
	if err != nil {
		return err
	}
	if err := ownState(st, path); err != nil {
		return err
	}
	switch args[0] {
	case "list":
		return combList(realHost{}, cfg, st, os.Stdout)
	case "sync":
		err := combSync(realHost{}, st, pos[0], os.Stdout)
		if serr := st.save(); serr != nil && err == nil {
			err = serr
		}
		return err
	}
	return combGC(realHost{}, cfg, st, force, os.Stdout)
}
