package main

// hive release: ship bee commits through release-please. Eight steps, each
// printed, stopping at the first failure with the command that resumes it:
// sync main, pick commits, check, push, wait for CI, merge the release PR,
// update hive, close issues. It never force-pushes and never skips hooks.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	defaultReleaseTimeoutMin = 30
	releaseBranch            = "main"
	releaseRemote            = "origin"
	releasePRPrefix          = "release-please--"
)

// ReleaseConfig is the release: section of hive.yaml.
type ReleaseConfig struct {
	// Check is the shell command step 3 runs in the repo; nil runs
	// scripts/check.sh when it exists, "" runs nothing.
	Check *string `yaml:"check,omitempty"`
	// Eval also runs hive eval in step 3.
	Eval bool `yaml:"eval,omitempty"`
	// Auto runs step 4 onward without --yes.
	Auto bool `yaml:"auto,omitempty"`
	// TimeoutMin bounds each wait of steps 5 and 6.
	TimeoutMin *int `yaml:"timeout_min,omitempty"`
}

func (c *Config) ReleaseTimeout() time.Duration {
	m := defaultReleaseTimeoutMin
	if c != nil && c.Release.TimeoutMin != nil {
		m = *c.Release.TimeoutMin
	}
	return time.Duration(m) * time.Minute
}

var releaseSteps = [...]string{"sync main", "pick commits", "check", "push", "wait for CI", "merge release PR", "update hive", "close issues"}

// releaseOps is everything hive release does to the world, so tests can use
// a fake git and gh with no network.
type releaseOps interface {
	Git(dir string, args ...string) (string, error)
	GH(dir string, args ...string) (string, error)
	// Run runs argv in dir with its output streamed to out.
	Run(dir string, out io.Writer, argv ...string) error
	RestartKeeper(out io.Writer) error
	Sleep(d time.Duration)
	Now() time.Time
}

type releaseOpts struct {
	repoFlag string   // --repo as given ("" = the hive repo)
	picks    []string // commits as given, cells already resolved
	subjects []string // --subject values as given: "SHA=TEXT", or "TEXT" for the only pick
	close    []int
	pr       int
	from     int
	yes      bool
	dryRun   bool
	config   string // -c as given (made absolute), repeated in the next command
	project  string // -p as given, repeated in the next command
}

type releaser struct {
	ops    releaseOps
	cfg    *Config
	o      releaseOpts
	dir    string
	exe    string
	skills []skillTarget
	poll   time.Duration
	out    io.Writer

	tag string // the released tag, once step 6 (or a lookup) found it
}

func cmdRelease(args []string) error {
	rest, multi, err := splitMultiFlags(args, "pick", "cell", "close")
	if err != nil {
		return flagError{err}
	}
	c := newCommon("release")
	var o releaseOpts
	c.fs.StringVar(&o.repoFlag, "repo", "", "")
	c.fs.Func("subject", "", func(s string) error { o.subjects = append(o.subjects, s); return nil })
	c.fs.IntVar(&o.pr, "pr", 0, "")
	c.fs.IntVar(&o.from, "from", 1, "")
	c.fs.BoolVar(&o.yes, "yes", false, "")
	c.fs.BoolVar(&o.dryRun, "dry-run", false, "")
	pos, err := c.parse(rest)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return flagError{fmt.Errorf("unexpected argument %q (commits go after --pick)", pos[0])}
	}
	if o.from < 1 || o.from > len(releaseSteps) {
		return flagError{fmt.Errorf("--from must be 1..%d, got %d", len(releaseSteps), o.from)}
	}
	o.config, o.project = c.config, c.project
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if o.config != "" {
		o.config = path
	}
	o.picks = multi["pick"]
	for _, s := range multi["close"] {
		n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
		if err != nil || n <= 0 {
			return flagError{fmt.Errorf("--close: %q is not an issue number", s)}
		}
		o.close = append(o.close, n)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	r := &releaser{
		ops: realReleaseOps{cfg: cfg, configPath: path}, cfg: cfg, o: o, exe: exe,
		poll: 15 * time.Second, out: os.Stdout,
	}
	r.dir = cfg.Repo
	if o.repoFlag != "" {
		r.dir = o.repoFlag
		if !filepath.IsAbs(r.dir) {
			r.dir = filepath.Join(cfg.Repo, r.dir)
		}
	}
	if len(multi["cell"]) > 0 {
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		shas, err := r.cellCommits(st, multi["cell"])
		if err != nil {
			return err
		}
		r.o.picks = append(r.o.picks, shas...)
	}
	for _, to := range []string{"omp", "claude"} {
		r.skills = append(r.skills, skillTarget{To: to, Dir: expandHome(skillDirs[to])})
	}
	return r.run()
}

// splitMultiFlags takes "--NAME v1 v2 ..." (values until the next flag, also
// comma-separated or --NAME=v1,v2) out of args for each multi-value name.
func splitMultiFlags(args []string, names ...string) ([]string, map[string][]string, error) {
	vals := map[string][]string{}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		name, inline, hasInline := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || !contains(names, name) {
			rest = append(rest, a)
			continue
		}
		var raw []string
		if hasInline {
			raw = append(raw, inline)
		}
		for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			raw = append(raw, args[i])
		}
		n := 0
		for _, r := range raw {
			for _, v := range strings.Split(r, ",") {
				if v = strings.TrimSpace(v); v != "" {
					vals[name] = append(vals[name], v)
					n++
				}
			}
		}
		if n == 0 {
			return nil, nil, fmt.Errorf("--%s needs at least one value", name)
		}
	}
	return rest, vals, nil
}

// cellCommits resolves cell IDs to the commits each produced in the released
// repo. A cell of a meta-workspace also records commits of other repos
// (REPO:SHA); those the released repo does not have are left out, and said.
func (r *releaser) cellCommits(st *State, ids []string) ([]string, error) {
	var out []string
	for _, s := range ids {
		id, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
		if err != nil {
			return nil, flagError{fmt.Errorf("--cell: %q is not a cell id", s)}
		}
		var cell *Cell
		for _, c := range st.Cells {
			if c.ID == id {
				cell = c
			}
		}
		switch {
		case cell == nil:
			return nil, fmt.Errorf("cell %d not found", id)
		case cell.Status != CellDone:
			return nil, fmt.Errorf("cell %d is %s, not done; to ship a commit of it anyway, use --pick SHA", id, cell.Status)
		case cell.Commit == "":
			return nil, fmt.Errorf("cell %d has no commit; pick its commit with --pick SHA", id)
		}
		var here, elsewhere []string
		for _, c := range recordedCommits(cell.Commit) {
			if full, err := r.ops.Git(r.dir, "rev-parse", "--verify", "--quiet", c.SHA+"^{commit}"); err == nil && full != "" {
				here = append(here, c.SHA)
			} else {
				elsewhere = append(elsewhere, c.String())
			}
		}
		if len(here) == 0 {
			return nil, fmt.Errorf("cell %d has no commit in %s (its commits: %s); release a child repo's commit with --repo REPO", id, r.dir, strings.Join(elsewhere, ", "))
		}
		if len(elsewhere) > 0 {
			fmt.Fprintf(r.out, "cell %d: left out %s, not in %s\n", id, strings.Join(elsewhere, ", "), r.dir)
		}
		out = append(out, here...)
	}
	return out, nil
}

func (r *releaser) run() error {
	if r.o.dryRun {
		return r.plan()
	}
	for i := r.o.from; i <= len(releaseSteps); i++ {
		name := releaseSteps[i-1]
		if i >= 4 && !r.o.yes && !r.cfg.Release.Auto {
			fmt.Fprintf(r.out, "stopped before step %d (%s): it changes the remote; pass --yes or set release.auto: true\n", i, name)
			fmt.Fprintf(r.out, "next: %s\n", r.command(i, true))
			return errors.New("release stopped before push: --yes is required")
		}
		fmt.Fprintf(r.out, "[%d/%d] %s\n", i, len(releaseSteps), name)
		if err := r.step(i); err != nil {
			fmt.Fprintf(r.out, "next: %s\n", r.command(i, r.o.yes))
			return fmt.Errorf("release step %d (%s): %w", i, name, err)
		}
	}
	fmt.Fprintf(r.out, "released %s\n", r.tag)
	return nil
}

func (r *releaser) step(i int) error {
	switch i {
	case 1:
		return r.syncMain()
	case 2:
		return r.pickCommits()
	case 3:
		return r.check()
	case 4:
		return r.push()
	case 5:
		head, err := r.ops.Git(r.dir, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		return r.waitRuns(head)
	case 6:
		return r.mergeReleasePR()
	case 7:
		return r.updateHive()
	case 8:
		return r.closeIssues()
	}
	return fmt.Errorf("no step %d", i)
}

// say prints command output indented under its step.
func (r *releaser) say(s string) {
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if strings.TrimSpace(l) != "" {
			fmt.Fprintf(r.out, "      %s\n", l)
		}
	}
}

// command is the hive release command that resumes at step from.
func (r *releaser) command(from int, yes bool) string {
	parts := []string{"hive", "release"}
	if r.o.config != "" {
		parts = append(parts, "-c", shellQuote(r.o.config))
	}
	if r.o.project != "" {
		parts = append(parts, "-p", shellQuote(r.o.project))
	}
	if r.o.repoFlag != "" {
		parts = append(parts, "--repo", shellQuote(r.o.repoFlag))
	}
	if len(r.o.picks) > 0 && from <= 2 {
		parts = append(parts, "--pick")
		for _, p := range r.o.picks {
			parts = append(parts, shellQuote(p))
		}
	}
	if from <= 2 {
		for _, s := range r.o.subjects {
			parts = append(parts, "--subject", shellQuote(s))
		}
	}
	if len(r.o.close) > 0 {
		parts = append(parts, "--close")
		for _, n := range r.o.close {
			parts = append(parts, strconv.Itoa(n))
		}
	}
	if r.o.pr > 0 {
		parts = append(parts, "--pr", strconv.Itoa(r.o.pr))
	}
	if yes {
		parts = append(parts, "--yes")
	}
	if from > 1 {
		parts = append(parts, "--from", strconv.Itoa(from))
	}
	return strings.Join(parts, " ")
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./=:@%+-]+$`)

func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// --- step 1 ---

// onCleanMain refuses unless the checkout is on main with no change to a
// tracked file: only then is what a step checks what step 4 pushes.
func (r *releaser) onCleanMain() error {
	branch, err := r.ops.Git(r.dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch != releaseBranch {
		return fmt.Errorf("%s is on branch %q; check out %s there first", r.dir, branch, releaseBranch)
	}
	dirty, err := r.ops.Git(r.dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if dirty != "" {
		return fmt.Errorf("%s has uncommitted changes; commit or stash them first:\n%s", r.dir, dirty)
	}
	return nil
}

func (r *releaser) syncMain() error {
	if err := r.onCleanMain(); err != nil {
		return err
	}
	if _, err := r.ops.Git(r.dir, "fetch", releaseRemote, releaseBranch); err != nil {
		return err
	}
	if _, err := r.ops.Git(r.dir, "merge", "--ff-only", releaseRemote+"/"+releaseBranch); err != nil {
		return fmt.Errorf("local %s does not fast-forward to %s/%s: %w", releaseBranch, releaseRemote, releaseBranch, err)
	}
	head, err := r.ops.Git(r.dir, "log", "-1", "--format=%h %s")
	if err != nil {
		return err
	}
	fmt.Fprintf(r.out, "      %s at %s\n", releaseBranch, head)
	return nil
}

// --- step 2 ---

type releasePick struct {
	given, full, short, subject, rewrite string
}

// resolvePicks reads each pick's subject and checks that the subject it will
// have is a conventional commit, before anything is picked.
func (r *releaser) resolvePicks() ([]releasePick, error) {
	var picks []releasePick
	for _, p := range r.o.picks {
		full, err := r.ops.Git(r.dir, "rev-parse", "--verify", "--quiet", p+"^{commit}")
		if err != nil || full == "" {
			return nil, fmt.Errorf("unknown commit %q in %s", p, r.dir)
		}
		subj, err := r.ops.Git(r.dir, "log", "-1", "--format=%s", full)
		if err != nil {
			return nil, err
		}
		picks = append(picks, releasePick{given: p, full: full, short: shortSHA(full), subject: subj})
	}
	for _, s := range r.o.subjects {
		key, text, keyed := strings.Cut(s, "=")
		if !keyed || !regexp.MustCompile(`^[0-9a-fA-F]{4,40}$`).MatchString(key) {
			if len(picks) != 1 {
				return nil, fmt.Errorf(`--subject %q: with %d picks write --subject SHA="type: text"`, s, len(picks))
			}
			picks[0].rewrite = s
			continue
		}
		n := 0
		for i := range picks {
			if strings.HasPrefix(picks[i].full, strings.ToLower(key)) {
				picks[i].rewrite = text
				n++
			}
		}
		if n != 1 {
			return nil, fmt.Errorf("--subject %s=...: %s matches %d picked commits, want 1", key, key, n)
		}
	}
	pattern := r.cfg.CommitFormatPattern()
	if pattern == "" {
		pattern = defaultCommitFormat
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	for _, p := range picks {
		if subj := p.final(); !re.MatchString(subj) {
			return nil, fmt.Errorf(`commit %s subject %q is not a conventional commit (%s); add --subject %s="type: text"`, p.short, subj, pattern, p.short)
		}
	}
	return picks, nil
}

func (p releasePick) final() string {
	if p.rewrite != "" {
		return p.rewrite
	}
	return p.subject
}

func (r *releaser) pickCommits() error {
	picks, err := r.resolvePicks()
	if err != nil {
		return err
	}
	if len(picks) == 0 {
		fmt.Fprintln(r.out, "      no commits to pick")
	}
	for _, p := range picks {
		// git cherry marks a commit whose patch is already on HEAD with "-"
		// and prints nothing for one HEAD contains, so a resumed run skips it.
		if c, err := r.ops.Git(r.dir, "cherry", "HEAD", p.full, p.full+"~1"); err == nil && (c == "" || strings.HasPrefix(c, "-")) {
			if p.rewrite != "" {
				// A run stopped between the pick and its rewrite leaves the old subject.
				subjects, err := r.ops.Git(r.dir, "log", "--format=%s", "HEAD", "--not", p.full+"~1")
				if err != nil {
					return err
				}
				if !slices.Contains(strings.Split(subjects, "\n"), firstLine(p.rewrite)) {
					return fmt.Errorf("%s is already on %s, but no commit there has the subject %q; reword it there (git commit --amend while it is HEAD) and resume, or drop it from --pick", p.short, releaseBranch, firstLine(p.rewrite))
				}
			}
			fmt.Fprintf(r.out, "      already on %s: %s %s\n", releaseBranch, p.short, p.final())
			continue
		}
		if out, err := r.ops.Git(r.dir, "cherry-pick", p.full); err != nil {
			if _, aerr := r.ops.Git(r.dir, "cherry-pick", "--abort"); aerr != nil {
				return fmt.Errorf("cherry-pick %s failed and --abort failed too (%v): %w", p.short, aerr, err)
			}
			return fmt.Errorf("cherry-pick %s failed (aborted; earlier picks stay): %s", p.short, firstLine(out))
		}
		if p.rewrite != "" {
			if _, err := r.ops.Git(r.dir, "commit", "--amend", "-m", p.rewrite); err != nil {
				// Undo the pick, so that a resume picks and rewrites it again.
				if _, rerr := r.ops.Git(r.dir, "reset", "--keep", "HEAD~1"); rerr != nil {
					return fmt.Errorf("rewrite subject of %s failed and undoing the pick failed too (%v): %w", p.short, rerr, err)
				}
				return fmt.Errorf("rewrite subject of %s (pick undone): %w", p.short, err)
			}
			fmt.Fprintf(r.out, "      picked %s %s (was %q)\n", p.short, p.rewrite, p.subject)
			continue
		}
		fmt.Fprintf(r.out, "      picked %s %s\n", p.short, p.subject)
	}
	ahead, err := r.ops.Git(r.dir, "log", "--format=%h %s", releaseRemote+"/"+releaseBranch+"..HEAD")
	if err != nil {
		return err
	}
	n := 0
	if ahead != "" {
		n = len(strings.Split(ahead, "\n"))
	}
	fmt.Fprintf(r.out, "      %d %s to push\n", n, plural(n, "commit", "commits"))
	r.say(ahead)
	return nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// --- step 3 ---

// checkArgv is the check command of step 3, or nil with the reason it is skipped.
func (r *releaser) checkArgv() ([]string, string) {
	if c := r.cfg.Release.Check; c != nil {
		if strings.TrimSpace(*c) == "" {
			return nil, "release.check is empty"
		}
		return []string{"/bin/sh", "-c", *c}, ""
	}
	if _, err := os.Stat(filepath.Join(r.dir, "scripts", "check.sh")); err == nil {
		return []string{"/bin/sh", "scripts/check.sh"}, ""
	}
	return nil, "no release.check and no scripts/check.sh"
}

// checkedRef records, in the released repo, the HEAD step 3 last passed.
const checkedRef = "refs/hive/release-checked"

func (r *releaser) check() error {
	if err := r.onCleanMain(); err != nil {
		return err
	}
	head, err := r.ops.Git(r.dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	argv, why := r.checkArgv()
	if argv == nil {
		fmt.Fprintf(r.out, "      skip check: %s\n", why)
	} else {
		fmt.Fprintf(r.out, "      $ %s\n", strings.Join(argv[1:], " "))
		if err := r.ops.Run(r.dir, r.out, argv...); err != nil {
			return fmt.Errorf("check failed: %w", err)
		}
	}
	if r.cfg.Release.Eval {
		fmt.Fprintln(r.out, "      $ hive eval")
		if err := r.ops.Run(r.dir, r.out, r.exe, "eval"); err != nil {
			return fmt.Errorf("hive eval failed: %w", err)
		}
	}
	// A check that rewrites tracked files passed on a tree HEAD does not hold.
	if err := r.onCleanMain(); err != nil {
		return fmt.Errorf("after the check: %w", err)
	}
	_, err = r.ops.Git(r.dir, "update-ref", checkedRef, head)
	return err
}

// --- step 4 ---

// push pushes main. A HEAD step 3 did not pass (a resume with --from 4, or
// commits made since) is checked first.
func (r *releaser) push() error {
	head, err := r.ops.Git(r.dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	// A missing ref reads as "", which matches no HEAD.
	if checked, _ := r.ops.Git(r.dir, "rev-parse", "--verify", "--quiet", checkedRef); checked != head {
		fmt.Fprintf(r.out, "      HEAD %s was not checked by step 3; checking it\n", shortSHA(head))
		if err := r.check(); err != nil {
			return err
		}
	}
	if err := r.onCleanMain(); err != nil {
		return err
	}
	out, err := r.ops.Git(r.dir, "push", releaseRemote, releaseBranch)
	r.say(out)
	return err
}

// --- steps 5 and 6: waits ---

type ghRun struct {
	ID         int64  `json:"databaseId"`
	Workflow   string `json:"workflowName"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url"`
}

// waitRuns waits until every push workflow run of sha has finished green. A
// run that ends red fails at once; success needs the same finished set on two
// polls in a row, so a workflow that starts late is not missed.
func (r *releaser) waitRuns(sha string) error {
	timeout := r.cfg.ReleaseTimeout()
	deadline := r.ops.Now().Add(timeout)
	fmt.Fprintf(r.out, "      waiting for the push runs of %s (timeout %s)\n", shortSHA(sha), timeout)
	prev := ""
	for {
		out, err := r.ops.GH(r.dir, "run", "list", "--commit", sha, "--event", "push", "--json", "databaseId,workflowName,status,conclusion,url")
		if err != nil {
			return err
		}
		var runs []ghRun
		if err := json.Unmarshal([]byte(out), &runs); err != nil {
			return fmt.Errorf("gh run list: bad json: %w", err)
		}
		done, key := len(runs) > 0, ""
		for _, run := range runs {
			key += fmt.Sprintf("%d,", run.ID)
			if run.Status != "completed" {
				done = false
				continue
			}
			switch run.Conclusion {
			case "success", "skipped", "neutral":
			default:
				return fmt.Errorf("workflow %s ended %s: %s", run.Workflow, run.Conclusion, run.URL)
			}
		}
		if done && key == prev {
			for _, run := range runs {
				fmt.Fprintf(r.out, "      %s: %s\n", run.Workflow, run.Conclusion)
			}
			return nil
		}
		if done {
			prev = key
		} else {
			prev = ""
		}
		if !r.ops.Now().Before(deadline) {
			if len(runs) == 0 {
				return fmt.Errorf("no push workflow run for %s after %s", shortSHA(sha), timeout)
			}
			return fmt.Errorf("push runs of %s not finished after %s (release.timeout_min)", shortSHA(sha), timeout)
		}
		r.ops.Sleep(r.poll)
	}
}

// waitUntil calls ok until it reports true, an error, or the timeout.
func (r *releaser) waitUntil(what string, ok func() (bool, error)) error {
	timeout := r.cfg.ReleaseTimeout()
	deadline := r.ops.Now().Add(timeout)
	for {
		done, err := ok()
		if err != nil || done {
			return err
		}
		if !r.ops.Now().Before(deadline) {
			return fmt.Errorf("%s: not after %s (release.timeout_min)", what, timeout)
		}
		r.ops.Sleep(r.poll)
	}
}

type ghPR struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	State       string `json:"state"`
	HeadRefName string `json:"headRefName"`
	URL         string `json:"url"`
	MergeCommit *struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
}

var releaseVersionRe = regexp.MustCompile(`\bv?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)\b`)

// tagFromTitle reads the tag from a release-please PR title such as
// "chore(main): release 0.13.0".
func tagFromTitle(title string) string {
	m := releaseVersionRe.FindAllStringSubmatch(title, -1)
	if len(m) == 0 {
		return ""
	}
	return "v" + m[len(m)-1][1]
}

func (r *releaser) viewPR(n int) (*ghPR, error) {
	out, err := r.ops.GH(r.dir, "pr", "view", strconv.Itoa(n), "--json", "number,title,state,headRefName,url,mergeCommit")
	if err != nil {
		return nil, err
	}
	var pr ghPR
	if err := json.Unmarshal([]byte(out), &pr); err != nil {
		return nil, fmt.Errorf("gh pr view: bad json: %w", err)
	}
	return &pr, nil
}

func (r *releaser) mergeReleasePR() error {
	if r.o.pr == 0 {
		err := r.waitUntil("release PR from release-please (only docs, test, build, ci and chore commits open none)", func() (bool, error) {
			out, err := r.ops.GH(r.dir, "pr", "list", "--state", "open", "--json", "number,title,headRefName,url", "--limit", "100")
			if err != nil {
				return false, err
			}
			var prs []ghPR
			if err := json.Unmarshal([]byte(out), &prs); err != nil {
				return false, fmt.Errorf("gh pr list: bad json: %w", err)
			}
			for _, pr := range prs {
				if strings.HasPrefix(pr.HeadRefName, releasePRPrefix) {
					r.o.pr = pr.Number
					return true, nil
				}
			}
			return false, nil
		})
		if err != nil {
			return err
		}
	}
	pr, err := r.viewPR(r.o.pr)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(pr.HeadRefName, releasePRPrefix) {
		return fmt.Errorf("PR #%d (%s) is not a release-please PR (branch %s)", pr.Number, pr.Title, pr.HeadRefName)
	}
	if r.tag = tagFromTitle(pr.Title); r.tag == "" {
		return fmt.Errorf("PR #%d title %q names no version", pr.Number, pr.Title)
	}
	fmt.Fprintf(r.out, "      release PR #%d: %s (%s)\n", pr.Number, pr.Title, pr.URL)
	switch pr.State {
	case "CLOSED":
		return fmt.Errorf("PR #%d is closed without a merge", pr.Number)
	case "OPEN":
		out, err := r.ops.GH(r.dir, "pr", "merge", strconv.Itoa(pr.Number), "--squash")
		r.say(out)
		if err != nil {
			return err
		}
		err = r.waitUntil(fmt.Sprintf("PR #%d merged", pr.Number), func() (bool, error) {
			p, err := r.viewPR(pr.Number)
			if err == nil {
				pr = p
			}
			return err == nil && pr.State == "MERGED", err
		})
		if err != nil {
			return err
		}
	}
	if pr.MergeCommit == nil || pr.MergeCommit.OID == "" {
		return fmt.Errorf("PR #%d has no merge commit", pr.Number)
	}
	fmt.Fprintf(r.out, "      merged as %s\n", shortSHA(pr.MergeCommit.OID))
	if err := r.waitRuns(pr.MergeCommit.OID); err != nil {
		return err
	}
	var rel struct {
		Assets []struct{} `json:"assets"`
		URL    string     `json:"url"`
	}
	err = r.waitUntil("release "+r.tag+" with assets", func() (bool, error) {
		out, err := r.ops.GH(r.dir, "release", "view", r.tag, "--json", "assets,url")
		if err != nil {
			return false, nil // the tag may not exist yet
		}
		if err := json.Unmarshal([]byte(out), &rel); err != nil {
			return false, fmt.Errorf("gh release view: bad json: %w", err)
		}
		return len(rel.Assets) > 0, nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(r.out, "      %s has %d %s (%s)\n", r.tag, len(rel.Assets), plural(len(rel.Assets), "asset", "assets"), rel.URL)
	return nil
}

// --- step 7 ---

// releaseName is the name of the released repo from its origin URL, and
// whether it is hive itself.
func (r *releaser) releaseName() (string, bool) {
	u, err := r.ops.Git(r.dir, "remote", "get-url", releaseRemote)
	if err != nil {
		return filepath.Base(r.dir), false
	}
	u = strings.TrimSuffix(strings.TrimSpace(u), ".git")
	if strings.HasSuffix(u, "/"+releaseRepo) || strings.HasSuffix(u, ":"+releaseRepo) {
		return "hive", true
	}
	return path.Base(strings.ReplaceAll(u, ":", "/")), false
}

func (r *releaser) updateHive() error {
	if name, self := r.releaseName(); !self {
		fmt.Fprintf(r.out, "      skip: %s is not %s\n", name, releaseRepo)
		return nil
	}
	fmt.Fprintln(r.out, "      $ hive update")
	if err := r.ops.Run(r.dir, r.out, r.exe, "update"); err != nil {
		return fmt.Errorf("hive update: %w", err)
	}
	if err := r.ops.RestartKeeper(r.out); err != nil {
		return fmt.Errorf("restart keeper: %w", err)
	}
	// The new binary installs its own skill, where one is installed (omp by default).
	var targets []string
	for _, s := range r.skills {
		if _, err := os.Stat(filepath.Join(s.Dir, "herdr-hive", "SKILL.md")); err == nil {
			targets = append(targets, s.To)
		}
	}
	if len(targets) == 0 {
		targets = []string{"omp"}
	}
	for _, to := range targets {
		fmt.Fprintf(r.out, "      $ hive skill install --to %s\n", to)
		if err := r.ops.Run(r.dir, r.out, r.exe, "skill", "install", "--to", to); err != nil {
			return fmt.Errorf("skill install --to %s: %w", to, err)
		}
	}
	return nil
}

// --- step 8 ---

// releasedTag is the tag of step 6, else the one of --pr, else the latest release.
func (r *releaser) releasedTag() (string, error) {
	if r.tag != "" {
		return r.tag, nil
	}
	if r.o.pr > 0 {
		pr, err := r.viewPR(r.o.pr)
		if err != nil {
			return "", err
		}
		r.tag = tagFromTitle(pr.Title)
	} else {
		out, err := r.ops.GH(r.dir, "release", "view", "--json", "tagName")
		if err != nil {
			return "", err
		}
		var rel struct {
			Tag string `json:"tagName"`
		}
		if err := json.Unmarshal([]byte(out), &rel); err != nil {
			return "", fmt.Errorf("gh release view: bad json: %w", err)
		}
		r.tag = rel.Tag
	}
	if r.tag == "" {
		return "", errors.New("cannot tell the released tag; pass --pr N")
	}
	return r.tag, nil
}

func (r *releaser) closeIssues() error {
	if len(r.o.close) == 0 {
		fmt.Fprintln(r.out, "      no issues to close")
		return nil
	}
	tag, err := r.releasedTag()
	if err != nil {
		return err
	}
	name, _ := r.releaseName()
	body := fmt.Sprintf("Released in %s %s", name, tag)
	for _, n := range r.o.close {
		num := strconv.Itoa(n)
		out, err := r.ops.GH(r.dir, "issue", "view", num, "--json", "state")
		if err != nil {
			return err
		}
		var is struct {
			State string `json:"state"`
		}
		if err := json.Unmarshal([]byte(out), &is); err != nil {
			return fmt.Errorf("gh issue view: bad json: %w", err)
		}
		if is.State == "CLOSED" {
			fmt.Fprintf(r.out, "      #%d already closed\n", n)
			continue
		}
		if _, err := r.ops.GH(r.dir, "issue", "comment", num, "--body", body); err != nil {
			return err
		}
		if _, err := r.ops.GH(r.dir, "issue", "close", num); err != nil {
			return err
		}
		fmt.Fprintf(r.out, "      closed #%d: %s\n", n, body)
	}
	return nil
}

// --- dry run ---

func (r *releaser) plan() error {
	picks, err := r.resolvePicks()
	if err != nil {
		return err
	}
	fmt.Fprintf(r.out, "hive release plan for %s (dry run: nothing changes)\n", r.dir)
	timeout := r.cfg.ReleaseTimeout()
	for i, name := range releaseSteps {
		n := i + 1
		head := fmt.Sprintf("[%d/%d] %s", n, len(releaseSteps), name)
		if n < r.o.from {
			fmt.Fprintf(r.out, "%s: skipped (--from %d)\n", head, r.o.from)
			continue
		}
		var lines []string
		switch n {
		case 1:
			lines = []string{fmt.Sprintf("git fetch %s %s; git merge --ff-only %s/%s", releaseRemote, releaseBranch, releaseRemote, releaseBranch)}
		case 2:
			if len(picks) == 0 {
				lines = []string{"no commits to pick"}
			}
			for _, p := range picks {
				l := "git cherry-pick " + p.short + "  " + p.subject
				if p.rewrite != "" {
					l += fmt.Sprintf("  -> %s", p.rewrite)
				}
				lines = append(lines, l)
			}
		case 3:
			if argv, why := r.checkArgv(); argv == nil {
				lines = []string{"skip check: " + why}
			} else {
				lines = []string{strings.Join(argv[1:], " ")}
			}
			if r.cfg.Release.Eval {
				lines = append(lines, "hive eval")
			}
		case 4:
			lines = []string{fmt.Sprintf("git push %s %s", releaseRemote, releaseBranch)}
			if !r.o.yes && !r.cfg.Release.Auto {
				lines = append(lines, "stops here without --yes (or release.auto: true)")
			}
		case 5:
			lines = []string{fmt.Sprintf("wait for every push workflow run of the pushed HEAD to end green (timeout %s)", timeout)}
		case 6:
			pr := "wait for the release-please PR"
			if r.o.pr > 0 {
				pr = fmt.Sprintf("PR #%d", r.o.pr)
			}
			lines = []string{pr + ", gh pr merge --squash, wait for its runs and the release assets"}
		case 7:
			if name, self := r.releaseName(); self {
				lines = []string{"hive update; restart the keeper; hive skill install"}
			} else {
				lines = []string{fmt.Sprintf("skip: %s is not %s", name, releaseRepo)}
			}
		case 8:
			if len(r.o.close) == 0 {
				lines = []string{"no issues to close"}
			} else {
				name, _ := r.releaseName()
				var ns []string
				for _, c := range r.o.close {
					ns = append(ns, "#"+strconv.Itoa(c))
				}
				lines = []string{fmt.Sprintf("comment \"Released in %s <tag>\" and close %s", name, strings.Join(ns, " "))}
			}
		}
		fmt.Fprintln(r.out, head)
		for _, l := range lines {
			fmt.Fprintf(r.out, "      %s\n", l)
		}
	}
	return nil
}

// --- real ops ---

type realReleaseOps struct {
	cfg        *Config
	configPath string
}

func (realReleaseOps) Git(dir string, args ...string) (string, error) {
	return realHost{}.Git(dir, args...)
}

func (realReleaseOps) GH(dir string, args ...string) (string, error) {
	cmd := exec.Command("gh", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	s := strings.TrimSpace(string(out))
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = s
		}
		return s, fmt.Errorf("gh %s: %v: %s", strings.Join(args, " "), err, msg)
	}
	return s, nil
}

func (realReleaseOps) Run(dir string, out io.Writer, argv ...string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	return cmd.Run()
}

// RestartKeeper stops a running keeper and starts the (updated) binary's.
func (o realReleaseOps) RestartKeeper(out io.Writer) error {
	if pid := keeperPID(o.cfg.Project); pid != 0 {
		if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
			return err
		}
		deadline := time.Now().Add(10 * time.Second)
		for keeperPID(o.cfg.Project) != 0 {
			if time.Now().After(deadline) {
				return fmt.Errorf("keeper (pid %d) did not stop", pid)
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprintf(out, "%-16s stopped (pid %d)\n", "keeper", pid)
	}
	return ensureKeeper(realHost{}, o.cfg, o.configPath, out)
}

func (realReleaseOps) Sleep(d time.Duration) { time.Sleep(d) }
func (realReleaseOps) Now() time.Time        { return time.Now() }
