package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

func agySettingsPath() string {
	if p := os.Getenv("AGY_SETTINGS"); p != "" {
		return p
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".gemini", "antigravity-cli", "settings.json")
}

// agyTrust adds (add=true) or removes paths from trustedWorkspaces. agy trusts
// exact folders only, so both the path and its realpath are written. When
// removing a directory that is already gone, pass its realpath too (resolve it
// before deleting). Unknown keys are preserved; key order is not.
func agyTrust(add bool, paths ...string) error {
	sp := agySettingsPath()
	b, err := os.ReadFile(sp)
	if err != nil {
		return fmt.Errorf("agy settings: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("agy settings %s: %w", sp, err)
	}
	set := map[string]bool{}
	if cur, ok := m["trustedWorkspaces"].([]any); ok {
		for _, v := range cur {
			if s, ok := v.(string); ok {
				set[s] = true
			}
		}
	}
	for _, p := range paths {
		targets := []string{p}
		if r, err := filepath.EvalSymlinks(p); err == nil && r != p {
			targets = append(targets, r)
		}
		for _, t := range targets {
			if add {
				set[t] = true
			} else {
				delete(set, t)
			}
		}
	}
	list := make([]string, 0, len(set))
	for s := range set {
		list = append(list, s)
	}
	sort.Strings(list)
	m["trustedWorkspaces"] = list
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(sp), "settings-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(out, '\n')); err != nil {
		_ = tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if fi, err := os.Stat(sp); err == nil {
		if err := os.Chmod(tmp.Name(), fi.Mode()); err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
	return os.Rename(tmp.Name(), sp)
}

// createComb makes <root>/<repo>--<bee>-<utc> on branch hive/<bee>-<utc>.
// Prefers `git coworktree add` (APFS clone), falls back to `git worktree add`.
// Every child repo of c.SubRepos() gets a worktree of its own at the same
// relative path inside the comb, on the same branch name, because the parent
// repo cannot hold them (it ignores them). Every external repo of c.ExtRepos()
// gets a worktree next to the comb, at <comb>--<name>, on the same branch
// name. Repos without a commit are skipped. subs lists the child repos, then
// the external repo names; ext maps each external name to its worktree.
func createComb(h Host, c *Config, bee, base string) (path, branch string, subs []string, ext map[string]ExtRepo, err error) {
	if base == "" {
		base = c.Combs.Base
	}
	if _, err := h.Git(c.Repo, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", "", nil, nil, fmt.Errorf("repo %s has no commit yet; combs need one", c.Repo)
	}
	children, err := c.SubRepos()
	if err != nil {
		return "", "", nil, nil, err
	}
	externals, err := c.ExtRepos()
	if err != nil {
		return "", "", nil, nil, err
	}
	stamp := time.Now().UTC().Format(combStamp)
	branch = fmt.Sprintf("hive/%s-%s", bee, stamp)
	path = filepath.Join(c.Combs.Root, fmt.Sprintf("%s--%s-%s", filepath.Base(c.Repo), bee, stamp))
	if err := os.MkdirAll(c.Combs.Root, 0o755); err != nil {
		return "", "", nil, nil, err
	}
	add := func(repo, dir string) error {
		if _, err := h.Git(repo, "coworktree", "add", "-b", branch, dir, base); err != nil {
			_, err2 := h.Git(repo, "worktree", "add", "-b", branch, dir, base)
			return err2
		}
		return nil
	}
	if err := add(c.Repo, path); err != nil {
		return "", "", nil, nil, err
	}
	copyLocalLefthook(c.Repo, path)
	if err := ensureCombLefthookGuard(h, path); err != nil {
		_ = removeComb(h, c.Repo, path, nil, nil, true, branch)
		return "", "", nil, nil, fmt.Errorf("lefthook guard for comb: %w", err)
	}
	type part struct{ name, repo, dir string }
	parts := []part{{"", c.Repo, path}}
	for _, r := range children {
		parts = append(parts, part{r, filepath.Join(c.Repo, r), filepath.Join(path, r)})
	}
	for _, name := range sortedKeys(externals) {
		parts = append(parts, part{name, externals[name].Repo, path + "--" + name})
	}
	for _, p := range parts[1:] {
		if _, err := h.Git(p.repo, "rev-parse", "--verify", "HEAD"); err != nil {
			fmt.Fprintf(os.Stderr, "hive: %s has no commit yet; the comb does not include it\n", p.name)
			continue
		}
		if err := add(p.repo, p.dir); err != nil {
			_ = removeComb(h, c.Repo, path, subs, ext, true, branch) // rollback; the add error wins
			return "", "", nil, nil, fmt.Errorf("comb for %s: %w", p.name, err)
		}
		subs = append(subs, p.name)
		if _, isExt := externals[p.name]; isExt {
			if ext == nil {
				ext = map[string]ExtRepo{}
			}
			ext[p.name] = ExtRepo{Repo: p.repo, Dir: p.dir}
		}
		copyLocalLefthook(p.repo, p.dir)
		if err := ensureCombLefthookGuard(h, p.dir); err != nil {
			_ = removeComb(h, c.Repo, path, subs, ext, true, branch)
			return "", "", nil, nil, fmt.Errorf("lefthook guard for %s: %w", p.name, err)
		}
	}
	for _, p := range parts {
		if p.name != "" && !contains(subs, p.name) {
			continue // no commit yet, so not in the comb
		}
		if err := runCombSetup(c.Combs.Setup, p.repo, path, p.dir); err != nil {
			_ = removeComb(h, c.Repo, path, subs, ext, true, branch)
			return "", "", nil, nil, err
		}
	}
	var made []combDir
	for _, p := range parts {
		if p.name == "" || contains(subs, p.name) {
			made = append(made, combDir{Label: p.name, Dir: p.dir, Main: p.repo})
		}
	}
	rememberIgnored(h, made)
	return path, branch, subs, ext, nil
}

// runCombSetup runs the combs.setup commands in order in dir, one repo dir of
// a new comb, with HIVE_MAIN_TREE set to that repo's main checkout and
// HIVE_COMB to the comb. The first command that fails stops it; the error
// shows the end of its output.
func runCombSetup(cmds Commands, mainTree, comb, dir string) error {
	for _, command := range cmds {
		cmd := exec.Command("sh", "-c", command)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "HIVE_MAIN_TREE="+mainTree, "HIVE_COMB="+comb)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("combs.setup %q failed in %s (%v); the comb was removed. Output:\n%s", command, dir, err, strings.TrimRight(lastLines(string(out), 20), "\n"))
		}
	}
	return nil
}

// removeComb removes child and external worktrees first, then the main
// worktree and its branch in every repository that owns part of the comb.
// Without force it removes nothing when a worktree has uncommitted changes,
// commits that main lacks, or ignored files that exist nowhere else
// (lostOnRemove).
func removeComb(h Host, repo, path string, subs []string, ext map[string]ExtRepo, force bool, branches ...string) error {
	branch := ""
	if len(branches) > 0 {
		branch = branches[0]
	} else if got, err := h.Git(path, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		branch = got
	}
	owned := func(sub string) (owner, wt string) {
		if e, ok := ext[sub]; ok {
			return e.Repo, e.Dir
		}
		return filepath.Join(repo, sub), filepath.Join(path, sub)
	}
	if !force {
		for _, sub := range subs {
			_, wt := owned(sub)
			if _, err := os.Stat(wt); err == nil {
				status, err := h.Git(wt, "status", "--porcelain")
				if err != nil {
					return err
				}
				if status != "" {
					return fmt.Errorf("worktree %s has uncommitted changes", wt)
				}
			}
		}
		if _, err := os.Stat(path); err == nil {
			status, err := h.Git(path, "status", "--porcelain")
			if err != nil {
				return err
			}
			if status != "" {
				return fmt.Errorf("worktree %s has uncommitted changes", path)
			}
		}
		dirs := []combDir{{Dir: path, Main: repo}}
		for _, sub := range subs {
			owner, wt := owned(sub)
			dirs = append(dirs, combDir{Label: sub, Dir: wt, Main: owner})
		}
		unmerged, err := unmergedOnRemove(h, dirs, branch)
		if err != nil {
			return err
		}
		if len(unmerged) > 0 {
			return fmt.Errorf("comb %s holds commits that main lacks, and removing it deletes their branch:\n%s\nmerge them into main, or pass --force to delete them", path, strings.Join(unmerged, "\n"))
		}
		lost, err := lostOnRemove(h, dirs)
		if err != nil {
			return err
		}
		if len(lost) > 0 {
			return fmt.Errorf("comb %s holds gitignored files that removing it deletes for good:\n%s\ncopy what you need out of it, or pass --force to delete them", path, lostList(lost))
		}
	}
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	for _, sub := range subs {
		owner, wt := owned(sub)
		if _, err := h.Git(owner, append(args, wt)...); err != nil {
			if _, pruneErr := h.Git(owner, "worktree", "prune"); pruneErr != nil {
				return pruneErr
			}
			registered, checkErr := worktreeRegistered(h, owner, wt)
			if checkErr != nil {
				return checkErr
			}
			if registered {
				return err
			}
			if err := os.RemoveAll(wt); err != nil {
				return err
			}
		}
		if err := deleteCombBranch(h, owner, branch); err != nil {
			return err
		}
	}
	if _, err := h.Git(repo, append(args, path)...); err != nil {
		if _, pruneErr := h.Git(repo, "worktree", "prune"); pruneErr != nil {
			return pruneErr
		}
		registered, checkErr := worktreeRegistered(h, repo, path)
		if checkErr != nil {
			return checkErr
		}
		if registered {
			return err
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	if err := deleteCombBranch(h, repo, branch); err != nil {
		return err
	}
	return os.RemoveAll(path)
}

// unmergedOnRemove lists "<repo>: <sha> <subject>" of the commits main lacks
// in the worktrees of dirs and on branch, which removeComb deletes in the
// owner of each.
func unmergedOnRemove(h Host, dirs []combDir, branch string) ([]string, error) {
	var out []string
	for _, d := range dirs {
		lines, err := unmergedCommits(h, d.Main, d.Dir, branch)
		if err != nil {
			return nil, fmt.Errorf("cannot check %s for unmerged commits (--force removes it anyway): %w", d.Dir, err)
		}
		for _, l := range lines {
			out = append(out, fmt.Sprintf("  %s: %s", partLabel(combPart{Name: d.Label}), l))
		}
	}
	return out, nil
}

func deleteCombBranch(h Host, repo, branch string) error {
	if branch == "" {
		return nil
	}
	if _, err := h.Git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
		return nil
	}
	_, err := h.Git(repo, "branch", "-D", branch)
	return err
}

func worktreeRegistered(h Host, repo, path string) (bool, error) {
	out, err := h.Git(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return false, err
	}
	want, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	want = filepath.Clean(want)
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "worktree ") {
			continue
		}
		got, err := filepath.Abs(strings.TrimPrefix(line, "worktree "))
		if err == nil && filepath.Clean(got) == want {
			return true, nil
		}
	}
	return false, nil
}

func agentArgs(r BeeSpec) []string {
	var a []string
	if r.Model != "" {
		a = append(a, "--model", r.Model)
	}
	if r.Permissions == "yolo" {
		switch r.Harness {
		case "omp":
			a = append(a, "--approval-mode=yolo")
		case "agy":
			a = append(a, "--dangerously-skip-permissions")
		}
	}
	return append(a, r.Args...)
}

func workspaceID(c *Config) (string, error) {
	if c.Workspace != "" {
		return c.Workspace, nil
	}
	if w := os.Getenv("HERDR_WORKSPACE_ID"); w != "" {
		return w, nil
	}
	return "", fmt.Errorf("no herdr workspace: set `workspace:` in hive.yaml or run inside a herdr pane")
}

var startRetryDelay = 500 * time.Millisecond

const prePushHook = `#!/bin/sh
if [ "${HIVE_PUSH_GUARD:-}" = "1" ]; then
  echo 'hive: git push is blocked for agents' >&2
  exit 1
fi
unset GIT_CONFIG_COUNT GIT_CONFIG_KEY_0 GIT_CONFIG_VALUE_0
orig_hooks=$(git config --get core.hooksPath 2>/dev/null || true)
if [ -n "$orig_hooks" ]; then
  case "$orig_hooks" in
    /*) ;;
    *)
      top=$(git rev-parse --show-toplevel 2>/dev/null || pwd)
      orig_hooks="$top/$orig_hooks"
      ;;
  esac
  orig="$orig_hooks/pre-push"
else
  common=$(git rev-parse --git-common-dir 2>/dev/null || true)
  if [ -n "$common" ]; then
    orig="$common/hooks/pre-push"
  fi
fi
if [ -n "${orig:-}" ] && [ -x "$orig" ] && [ "$orig" != "$0" ]; then
  exec "$orig" "$@"
fi
exit 0
`

func copyLocalLefthook(srcRepo, dstDir string) {
	b, err := os.ReadFile(filepath.Join(srcRepo, lefthookLocalFile))
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dstDir, lefthookLocalFile), b, 0o644)
}

func ensureCombLefthookGuard(h Host, combDir string) error {
	if detectHookFramework(h, combDir) != hookLefthook {
		return nil
	}
	if inspectRepoGuard(h, "", combDir).Installed {
		return nil
	}
	_, _, err := installRepoGuard(h, combDir)
	return err
}

const chainHookScript = `#!/bin/sh
hook=$(basename "$0")
made=
case "$hook" in
post-commit | post-applypatch) made=1 ;;
post-merge)
  # Only a merge commit made now: not a fast-forward, which may land on the
  # queen's merge commit, and not a squash, which leaves HEAD where it was.
  if [ "$1" = 0 ]; then
    case $(git log -g -1 --format=%gs HEAD 2>/dev/null) in
    *": Merge made by "*) made=1 ;;
    esac
  fi
  ;;
esac
if [ -n "$made" ] && [ -n "${HIVE_COMMIT_LOG:-}" ]; then
  git rev-parse HEAD >>"$HIVE_COMMIT_LOG" 2>/dev/null || true
fi
unset GIT_CONFIG_COUNT GIT_CONFIG_KEY_0 GIT_CONFIG_VALUE_0
orig_hooks=$(git config --get core.hooksPath 2>/dev/null || true)
if [ -n "$orig_hooks" ]; then
  case "$orig_hooks" in
    /*) ;;
    *)
      top=$(git rev-parse --show-toplevel 2>/dev/null || pwd)
      orig_hooks="$top/$orig_hooks"
      ;;
  esac
  orig="$orig_hooks/$hook"
else
  common=$(git rev-parse --git-common-dir 2>/dev/null || true)
  if [ -n "$common" ]; then
    orig="$common/hooks/$hook"
  fi
fi
if [ -n "${orig:-}" ] && [ -x "$orig" ] && [ "$orig" != "$0" ]; then
  exec "$orig" "$@"
fi
exit 0
`

func ensurePlainPrePushHook() (string, error) {
	dir := filepath.Join(stateRoot(), "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "pre-push"), []byte(prePushHook), 0o755); err != nil {
		return "", err
	}
	for _, hook := range []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "post-applypatch", "post-merge"} {
		if err := os.WriteFile(filepath.Join(dir, hook), []byte(chainHookScript), 0o755); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// pushGuardEnv builds the push guard environment for a tab. Worker bees get
// HIVE_PUSH_GUARD=1 (the queen and humans never do). Unless a repo in the
// workspace uses lefthook, it also injects core.hooksPath pointing to hive's
// hooks directory, which blocks pre-push when HIVE_PUSH_GUARD=1 and chains to
// any existing project hooks.
func pushGuardEnv(h Host, c *Config, bee string, subs []string, ext map[string]ExtRepo) ([]string, error) {
	var env []string
	if bee != "queen" {
		env = append(env, "HIVE_PUSH_GUARD=1")
	}
	if workspaceHasLefthook(h, c, subs, ext) {
		return env, nil
	}
	dir, err := ensurePlainPrePushHook()
	if err != nil {
		return nil, err
	}
	return append(env,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.hooksPath",
		"GIT_CONFIG_VALUE_0="+dir,
	), nil
}

// hiveEnv lets an agent run `hive` from its tab: the binary on PATH, the
// config and state locations that this process uses, and the shared hive dir.
// A bee, never the queen, also gets the role and the hive.yaml that the bee
// command guard reads (beeguard.go).
func hiveEnv(configPath, hiveDir, bee string) []string {
	env := []string{"HIVE_STATE_DIR=" + stateRoot(), "HIVE_BEE=" + bee, "HIVE_DIR=" + hiveDir}
	if bee != "queen" {
		env = append(env, envRole+"="+roleBee, envBeeConfig+"="+configPath)
	}
	if configPath != "" {
		env = append(env, "HIVE_CONFIG="+configPath)
	}
	if exe, err := os.Executable(); err == nil {
		env = append(env, "PATH="+filepath.Dir(exe)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

// Spawn starts bee in its own tab. It is idempotent: a bee whose agent is
// still alive is left alone (started=false).
func Spawn(h Host, c *Config, s *State, bee string) (*Bee, bool, error) {
	return SpawnFrom(h, c, s, bee, "")
}

// SpawnFrom is Spawn with a git ref for a new comb to start from (default:
// combs.base). A reserve bee uses the failed bee's branch here, so
// it continues from that bee's commits.
func SpawnFrom(h Host, c *Config, s *State, bee, base string) (w *Bee, started bool, err error) {
	r, ok := c.BeeByName(bee)
	if !ok {
		return nil, false, fmt.Errorf("unknown bee %q", bee)
	}
	if bee == "queen" {
		// One queen per hive: her pane can be renamed, moved or gone, so look
		// for her before starting a tab.
		if cur, err := runningQueen(h, c, s, r, os.Getenv("HERDR_PANE_ID")); cur != nil || err != nil {
			return cur, false, err
		}
	} else if cur, ok := s.Bees[bee]; ok {
		switch alive, err := runningBee(h, cur); {
		case err != nil:
			return nil, false, err
		case alive:
			return cur, false, nil
		}
		// Agent is gone; respawn, reusing its comb if it still exists.
	}
	return startBee(h, c, s, r, bee, base)
}

// runningBee reports whether the recorded session of a bee is alive. Herdr can
// drop names over a restart: an unnamed session of the bee's harness in its
// recorded pane and directory is that bee, and gets the name back.
func runningBee(h Host, w *Bee) (bool, error) {
	if _, err := h.AgentStatus(w.Agent); err == nil {
		return true, nil
	}
	info := unnamedSession(h, w.Pane, w.Harness, w.CWD)
	if info == nil {
		return false, nil
	}
	if err := restoreName(h, info, w.Agent); err != nil {
		return false, err
	}
	if info.TabID != "" {
		w.Tab = info.TabID
	}
	return true, nil
}

// unnamedSession is the agent in pane when it has no name, runs harness and
// sits in one of dirs, else nil.
func unnamedSession(h Host, pane, harness string, dirs ...string) *agentInfo {
	if pane == "" {
		return nil
	}
	info, err := h.AgentInfo(pane)
	if err != nil || info.Name != "" || info.Kind() != harness ||
		!slices.ContainsFunc(dirs, func(dir string) bool { return samePath(info.CWD, dir) }) {
		return nil
	}
	return info
}

func restoreName(h Host, info *agentInfo, name string) error {
	if err := h.AgentRename(info.PaneID, name); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "hive: pane %s had lost the agent name %s; restored it\n", info.PaneID, name)
	return nil
}

// runningQueen returns the queen that already runs, with her record brought up
// to date, or nil when hive has to start one. The agent name finds her in any
// pane. Herdr can drop names over a restart, so a recorded queen is also an
// unnamed session of the queen harness, in the queen's directory, in her
// recorded pane or else in selfPane (the pane this command runs in): it gets
// the name back. A pane a bee records is never hers: a bee without a comb
// works in her directory.
func runningQueen(h Host, c *Config, s *State, r BeeSpec, selfPane string) (*Bee, error) {
	name := c.Project + queenSuffix
	cur := s.Bees["queen"]
	if info, err := h.AgentInfo(name); err == nil {
		if cur == nil {
			return nil, fmt.Errorf("agent %s is already running in pane %s; run `hive adopt` in that pane", name, info.PaneID)
		}
		followQueen(cur, name, info)
		return cur, nil
	}
	if cur == nil {
		return nil, nil
	}
	beePanes := map[string]bool{}
	for bee, w := range s.Bees {
		if bee != "queen" {
			beePanes[w.Pane] = true
		}
	}
	for _, pane := range []string{cur.Pane, selfPane} {
		if beePanes[pane] {
			continue
		}
		info := unnamedSession(h, pane, r.Harness, cur.CWD, c.Repo)
		if info == nil {
			continue
		}
		if err := restoreName(h, info, name); err != nil {
			return nil, err
		}
		followQueen(cur, name, info)
		return cur, nil
	}
	return nil, nil
}

// followQueen records where the queen runs now. In a pane other than the
// recorded one hive did not start her, so it never closes that tab and does
// not know how the harness was launched.
func followQueen(q *Bee, name string, info *agentInfo) {
	q.Agent = name
	if info.PaneID != q.Pane {
		q.Pane, q.Adopted, q.Launch = info.PaneID, true, nil
	}
	if info.TabID != "" {
		q.Tab = info.TabID
	}
	if info.CWD != "" {
		q.CWD = info.CWD
	}
}

// startBee opens a new tab for bee and starts its harness with the args
// hive.yaml configures now. It reuses the bee's comb when one is recorded and
// still on disk, else (with no base) the newest kept comb of that bee that
// no bee records, is clean and has every worktree (hive rm keeps the comb).
// It does not look at a running agent; callers do.
func startBee(h Host, c *Config, s *State, r BeeSpec, bee, base string) (w *Bee, started bool, err error) {
	ws, err := workspaceID(c)
	if err != nil {
		return nil, false, err
	}
	cwd := c.Repo
	var wtPath, branch string
	var subs []string
	var ext map[string]ExtRepo
	reuse := false
	if prev, ok := s.Bees[bee]; ok && prev.Comb != "" {
		if _, err := os.Stat(prev.Comb); err == nil {
			wtPath, branch, cwd, subs, ext, reuse = prev.Comb, prev.Branch, prev.Comb, prev.Subs, prev.Ext, true
		}
	}
	if !reuse && r.Comb && base == "" {
		if p, b, sb, ex, ok := reusableComb(h, c, s, bee, os.Stderr); ok {
			wtPath, branch, cwd, subs, ext, reuse = p, b, p, sb, ex, true
			fmt.Fprintf(os.Stderr, "hive: reusing comb %s (branch %s)\n", p, b)
		}
	}
	createdWT := false
	if r.Comb && !reuse {
		if wtPath, branch, subs, ext, err = createComb(h, c, bee, base); err != nil {
			return nil, false, err
		}
		cwd, createdWT = wtPath, true
	} else if !reuse {
		// no comb: the bee works in the repo itself, child and external repos included
		if subs, ext, err = c.WorkRepos(); err != nil {
			return nil, false, err
		}
	} else if r.Comb && reuse {
		if err := ensureCombLefthookGuard(h, wtPath); err != nil {
			return nil, false, fmt.Errorf("lefthook guard for reused comb: %w", err)
		}
		reused := &Bee{CWD: wtPath, Ext: ext}
		for _, sub := range subs {
			if err := ensureCombLefthookGuard(h, reused.SubDir(sub)); err != nil {
				return nil, false, fmt.Errorf("lefthook guard for reused comb %s: %w", sub, err)
			}
		}
	}
	undoWT := func() {
		if createdWT {
			_ = removeComb(h, c.Repo, wtPath, subs, ext, true, branch) // rollback
		}
	}
	prepareHiveDir(c.Repo, wtPath)
	if r.Harness == "agy" {
		if err := agyTrust(true, cwd); err != nil {
			undoWT()
			return nil, false, err
		}
	}
	env, err := pushGuardEnv(h, c, bee, subs, ext)
	if err != nil {
		undoWT()
		return nil, false, err
	}
	// A bee without a comb shares the checkout: the git hooks of its tab (set up
	// by the GIT_CONFIG_* env) records which commits are its own.
	commitLog := ""
	if wtPath == "" && bee != "queen" && slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, "GIT_CONFIG_COUNT=") }) {
		commitLog = commitLogPath(c.Repo, bee)
		if err := os.MkdirAll(filepath.Dir(commitLog), 0o755); err != nil {
			undoWT()
			return nil, false, err
		}
		env = append(env, commitLogEnv+"="+commitLog)
	}
	tab, pane, err := h.TabCreate(ws, cwd, c.Project+"/"+bee, append(env, hiveEnv(s.ConfigPath, hiveDirOf(c.Repo), bee)...))
	if err != nil {
		undoWT()
		return nil, false, err
	}
	name := c.Project + "-" + bee
	args := agentArgs(r)
	var startErr error
	for range 8 { // the new pane's shell may not be at a prompt yet
		if startErr = h.AgentStart(name, r.Harness, pane, args); startErr == nil {
			break
		}
		time.Sleep(startRetryDelay)
	}
	if startErr != nil {
		_ = h.TabClose(tab) // rollback; the start error wins
		undoWT()
		return nil, false, startErr
	}
	w = &Bee{
		Bee: bee, Agent: name, Harness: r.Harness,
		Pane: pane, Tab: tab, CWD: cwd,
		Comb: wtPath, Branch: branch, Subs: subs, Ext: ext, Started: time.Now().UTC(),
		Launch: &BeeLaunch{Model: r.Model, Args: args}, CommitLog: commitLog,
	}
	s.Bees[bee] = w
	return w, true, nil
}

// BeeLaunch is how hive started a bee's harness process.
type BeeLaunch struct {
	Model string   `json:"model,omitempty"` // "" = the harness default
	Args  []string `json:"args,omitempty"`  // harness args after the kind
}

func modelName(m string) string {
	if m == "" {
		return "the harness default"
	}
	return m
}

// beeWorking reports whether w runs a cell or its pane reads anything but
// idle or done: syncBee does not restart it then.
func beeWorking(h Host, st *State, w *Bee) bool {
	if st != nil && beeBusy(st, w.Bee) {
		return true
	}
	s, err := h.AgentStatus(w.Agent)
	return err == nil && s != "idle" && s != "done"
}

// workingDrift ends the model drift line of a working bee (hive status, bee
// list, doctor): hive reads the model of its session but leaves the bee as
// it is, and the configured model applies once it is idle.
func workingDrift(name string) string {
	return fmt.Sprintf("it is working, so hive only reports this; the hive.yaml model applies when it is idle (`hive bee sync %s`)", name)
}

// modelDrift returns the model w's pane runs and the model hive.yaml
// configures now, with ok true only when both are known and differ. The
// running model is the one the omp transcript shows (runningModel), else
// the one hive started the pane with. A transcript model is compared
// tolerantly (modelMatches); with no model in hive.yaml it is not compared.
// A bee without a launch record or transcript model (state from an older
// hive, an adopted session) or no longer in hive.yaml never drifts.
func modelDrift(h Host, c *Config, w *Bee) (running, configured string, ok bool) {
	if c == nil {
		return "", "", false
	}
	r, found := c.BeeByName(w.Bee)
	if !found {
		return "", "", false
	}
	if r.Model != "" {
		if seen := runningModel(h, w); seen != "" {
			if modelMatches(seen, r.Model) {
				return "", "", false
			}
			return seen, r.Model, true
		}
	}
	if w.Launch == nil {
		return "", "", false
	}
	if r.Model == w.Launch.Model {
		return "", "", false
	}
	return w.Launch.Model, r.Model, true
}

// combPending reports whether hive.yaml gives w a comb it does not have: its
// pane works in the shared tree until a restart moves it (issue 87).
func combPending(c *Config, w *Bee) bool {
	if c == nil || w.Comb != "" {
		return false
	}
	r, ok := c.BeeByName(w.Bee)
	return ok && r.Comb
}

// combNote says that a comb-pending bee works in the shared tree and what
// moves it; "" when no comb is pending.
func combNote(c *Config, st *State, w *Bee) string {
	if !combPending(c, w) {
		return ""
	}
	if st != nil && beeHasBlockedCell(st, w.Bee) {
		return fmt.Sprintf("%s stays in the shared tree while it has a blocked cell; once that cell is done or cancelled, `hive reset %s` moves it into its comb", w.Bee, w.Bee)
	}
	return fmt.Sprintf("hive.yaml gives %s a comb, but its pane works in the shared tree; run `hive reset %s` while it is idle to move it", w.Bee, w.Bee)
}

// restartNote restarts w (restartBee) and returns what changed in one line
// that starts with "restarted ": the model, when running and configured
// differ, and the comb it moved into.
func restartNote(h Host, c *Config, s *State, w *Bee, running, configured string) (string, error) {
	hadComb := w.Comb != ""
	if err := restartBee(h, c, s, w); err != nil {
		return "", fmt.Errorf("restart %s: %w", w.Bee, err)
	}
	note := "restarted " + w.Bee
	if running != configured {
		note += fmt.Sprintf(" on model %s (was %s)", modelName(configured), modelName(running))
	}
	if !hadComb && w.Comb != "" {
		note += " in comb " + w.Comb
	}
	return note, nil
}

// restartBee closes w's tab and starts its harness again in a new tab with
// the args hive.yaml configures now. The branch, gate and cell state stay,
// and so does the comb; a bee that hive.yaml gives a comb it does not have
// moves into one, unless it has a blocked cell in the shared tree.
func restartBee(h Host, c *Config, s *State, w *Bee) error {
	r, ok := c.BeeByName(w.Bee)
	if !ok {
		return fmt.Errorf("unknown bee %q", w.Bee)
	}
	if err := h.TabClose(w.Tab); err != nil {
		return err
	}
	moves := combPending(c, w) && !beeHasBlockedCell(s, w.Bee)
	r.Comb = r.Comb && (w.Comb != "" || moves) // a resumed cell needs the tree it ran in
	nw, _, err := startBee(h, c, s, r, w.Bee, "")
	s.Bees[w.Bee] = w // startBee replaced it; keep the bee's own state
	if err != nil {
		return fmt.Errorf("%w (its tab is closed; run `hive up` to start %s again)", err, w.Bee)
	}
	w.Agent, w.Harness, w.Pane, w.Tab, w.CWD = nw.Agent, nw.Harness, nw.Pane, nw.Tab, nw.CWD
	w.Comb, w.Branch, w.Subs, w.Ext = nw.Comb, nw.Branch, nw.Subs, nw.Ext
	w.Started, w.Launch, w.CommitLog = nw.Started, nw.Launch, nw.CommitLog
	w.ResetCheck = nil // a new process runs the configured model
	if moves && (w.IdleHEAD != "" || len(w.IdleSubHEADs) > 0) {
		recordBeeIdleHEAD(h, w) // the shared tree's HEAD is not this comb's
	}
	return nil
}
