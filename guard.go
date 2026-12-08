package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"gopkg.in/yaml.v3"
)

type hookFramework string

const (
	hookLefthook hookFramework = "lefthook"
	hookHusky    hookFramework = "husky"
	hookPlain    hookFramework = "plain"
	hookNone     hookFramework = "none"
)

const (
	lefthookLocalFile = "lefthook-local.yml"
	lefthookGuardKey  = "hive-push-guard"
	lefthookGuardCmd  = `if [ "${HIVE_PUSH_GUARD:-}" = "1" ]; then echo 'hive: git push is blocked for agents' >&2; exit 1; fi`

	huskyGuardStart = "# hive-push-guard:start"
	huskyGuardEnd   = "# hive-push-guard:end"
	huskyGuardBlock = huskyGuardStart + "\n" +
		`if [ "${HIVE_PUSH_GUARD:-}" = "1" ]; then` + "\n" +
		`  echo 'hive: git push is blocked for agents' >&2` + "\n" +
		`  exit 1` + "\n" +
		`fi` + "\n" +
		huskyGuardEnd
)

type repoGuardStatus struct {
	Label     string
	Repo      string
	Framework hookFramework
	Installed bool
	File      string
}

func isHuskyPath(p string) bool {
	clean := filepath.ToSlash(filepath.Clean(p))
	return clean == ".husky" || strings.HasSuffix(clean, "/.husky") || strings.Contains(clean, "/.husky/") || strings.HasPrefix(clean, ".husky/")
}

// detectHookFramework inspects repo (via files and git config) and reports
// which hook framework is active: lefthook, husky, plain, or none.
func detectHookFramework(h Host, repo string) hookFramework {
	if ents, err := os.ReadDir(repo); err == nil {
		for _, e := range ents {
			name := e.Name()
			switch {
			case name == "lefthook.yml" || name == "lefthook.yaml" || name == "lefthook.json" || name == "lefthook.toml":
				return hookLefthook
			case strings.HasPrefix(name, ".lefthook.") || strings.HasPrefix(name, "lefthook-local.") || strings.HasPrefix(name, ".lefthook-local."):
				return hookLefthook
			}
		}
	}

	hooksPath := repoCoreHooksPath(h, repo)
	if hooksPath != "" && isHuskyPath(hooksPath) {
		return hookHusky
	}
	if fi, err := os.Stat(filepath.Join(repo, ".husky")); err == nil && fi.IsDir() {
		return hookHusky
	}

	if hooksPath != "" {
		hiveHooks := filepath.Join(stateRoot(), "hooks")
		if filepath.Clean(hooksPath) != filepath.Clean(hiveHooks) {
			return hookPlain
		}
	}

	prePush := filepath.Join(repoGitCommonDir(h, repo), "hooks", "pre-push")
	if fi, err := os.Stat(prePush); err == nil && !fi.IsDir() {
		return hookPlain
	}
	return hookNone
}

func repoCoreHooksPath(h Host, repo string) string {
	// If running on realHost, clear GIT_CONFIG_* so hive's own injected
	// core.hooksPath env does not mask the repository's configured hooksPath.
	if _, ok := h.(realHost); ok {
		cmd := exec.Command("git", "-C", repo, "config", "--get", "core.hooksPath")
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "GIT_CONFIG_") {
				cmd.Env = append(cmd.Env, e)
			}
		}
		if out, err := cmd.Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
		return ""
	}
	if out, err := h.Git(repo, "config", "--get", "core.hooksPath"); err == nil {
		return strings.TrimSpace(out)
	}
	return ""
}

func repoGitCommonDir(h Host, repo string) string {
	if d, err := h.Git(repo, "rev-parse", "--git-common-dir"); err == nil && d != "" {
		if !filepath.IsAbs(d) {
			d = filepath.Join(repo, d)
		}
		return filepath.Clean(d)
	}
	return filepath.Join(repo, ".git")
}

func isExcludedInGitInfo(h Host, repo, entry string) bool {
	excl := filepath.Join(repoGitCommonDir(h, repo), "info", "exclude")
	b, err := os.ReadFile(excl)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if t == entry || t == "/"+entry {
			return true
		}
	}
	return false
}

func ensureGitInfoExclude(h Host, repo, entry string) error {
	if isExcludedInGitInfo(h, repo, entry) {
		return nil
	}
	excl := filepath.Join(repoGitCommonDir(h, repo), "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(excl), 0o755); err != nil {
		return err
	}
	var cur []byte
	if b, err := os.ReadFile(excl); err == nil {
		cur = b
	}
	var buf strings.Builder
	buf.Write(cur)
	if len(cur) > 0 && cur[len(cur)-1] != '\n' {
		buf.WriteByte('\n')
	}
	buf.WriteString(entry)
	buf.WriteByte('\n')
	return os.WriteFile(excl, []byte(buf.String()), 0o644)
}

func removeGitInfoExclude(h Host, repo, entry string) error {
	excl := filepath.Join(repoGitCommonDir(h, repo), "info", "exclude")
	b, err := os.ReadFile(excl)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	lines := strings.Split(string(b), "\n")
	var kept []string
	changed := false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == entry || t == "/"+entry {
			changed = true
			continue
		}
		kept = append(kept, line)
	}
	if !changed {
		return nil
	}
	out := strings.Join(kept, "\n")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return os.WriteFile(excl, []byte(out), 0o644)
}

func hasLefthookGuard(repo string) bool {
	b, err := os.ReadFile(filepath.Join(repo, lefthookLocalFile))
	if err != nil {
		return false
	}
	var root map[string]any
	if err := yaml.Unmarshal(b, &root); err != nil {
		return false
	}
	pp, ok := root["pre-push"].(map[string]any)
	if !ok {
		return false
	}
	cmds, ok := pp["commands"].(map[string]any)
	if !ok {
		return false
	}
	_, ok = cmds[lefthookGuardKey]
	return ok
}

func hasHuskyGuard(repo string) bool {
	b, err := os.ReadFile(filepath.Join(repo, ".husky", "pre-push"))
	if err != nil {
		return false
	}
	return strings.Contains(string(b), huskyGuardStart)
}

func inspectRepoGuard(h Host, label, repo string) repoGuardStatus {
	fw := detectHookFramework(h, repo)
	st := repoGuardStatus{Label: label, Repo: repo, Framework: fw, File: "-"}
	switch fw {
	case hookLefthook:
		if hasLefthookGuard(repo) && isExcludedInGitInfo(h, repo, lefthookLocalFile) {
			st.Installed = true
			st.File = lefthookLocalFile
		} else if hasLefthookGuard(repo) {
			st.File = lefthookLocalFile
		}
	case hookHusky:
		if hasHuskyGuard(repo) {
			st.Installed = true
			st.File = ".husky/pre-push"
		}
	case hookPlain, hookNone:
		st.Installed = true
		st.File = "core.hooksPath (env)"
	}
	return st
}

func workspaceRepos(c *Config) ([]struct{ label, path string }, error) {
	subs, err := c.SubRepos()
	if err != nil {
		return nil, err
	}
	out := []struct{ label, path string }{{label: ".", path: c.Repo}}
	for _, s := range subs {
		out = append(out, struct{ label, path string }{label: s, path: filepath.Join(c.Repo, s)})
	}
	return out, nil
}

// workspaceHasFramework reports whether the main repo or any child repo uses
// lefthook or husky.
func workspaceHasFramework(h Host, c *Config, subs []string) bool {
	for _, r := range append([]string{c.Repo}, joinSubs(c.Repo, subs)...) {
		fw := detectHookFramework(h, r)
		if fw == hookLefthook || fw == hookHusky {
			return true
		}
	}
	return false
}

func joinSubs(root string, subs []string) []string {
	out := make([]string, len(subs))
	for i, s := range subs {
		out[i] = filepath.Join(root, s)
	}
	return out
}

// guardWarnings returns warning messages for any framework repo missing a guard.
func guardWarnings(h Host, c *Config) ([]string, error) {
	repos, err := workspaceRepos(c)
	if err != nil {
		return nil, err
	}
	var warns []string
	for _, r := range repos {
		st := inspectRepoGuard(h, r.label, r.path)
		if (st.Framework == hookLefthook || st.Framework == hookHusky) && !st.Installed {
			warns = append(warns, fmt.Sprintf("hive: warning: %s uses %s but push guard is not installed; run `hive guard install`", st.Label, st.Framework))
		}
	}
	return warns, nil
}

func installRepoGuard(h Host, repo string, tracked bool) (file, msg string, err error) {
	fw := detectHookFramework(h, repo)
	switch fw {
	case hookLefthook:
		p := filepath.Join(repo, lefthookLocalFile)
		root := map[string]any{}
		if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			if err := yaml.Unmarshal(b, &root); err != nil {
				return "", "", fmt.Errorf("parse %s: %w", p, err)
			}
			if root == nil {
				root = map[string]any{}
			}
		}
		pp, _ := root["pre-push"].(map[string]any)
		if pp == nil {
			pp = map[string]any{}
		}
		cmds, _ := pp["commands"].(map[string]any)
		if cmds == nil {
			cmds = map[string]any{}
		}
		cmds[lefthookGuardKey] = map[string]any{
			"priority": 1,
			"run":      lefthookGuardCmd,
		}
		pp["commands"] = cmds
		root["pre-push"] = pp
		out, err := yaml.Marshal(root)
		if err != nil {
			return "", "", err
		}
		if err := os.WriteFile(p, out, 0o644); err != nil {
			return "", "", err
		}
		if err := ensureGitInfoExclude(h, repo, lefthookLocalFile); err != nil {
			return "", "", err
		}
		return lefthookLocalFile, "installed lefthook-local.yml (excluded via .git/info/exclude)", nil

	case hookHusky:
		if !tracked {
			return "", "", fmt.Errorf("husky has no per-repo untracked hook mechanism; re-run with `hive guard install --tracked` to write .husky/pre-push (left uncommitted)")
		}
		dir := filepath.Join(repo, ".husky")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", "", err
		}
		p := filepath.Join(dir, "pre-push")
		var cur string
		if b, err := os.ReadFile(p); err == nil {
			cur = string(b)
		}
		if strings.Contains(cur, huskyGuardStart) {
			if err := os.Chmod(p, 0o755); err != nil {
				return "", "", err
			}
			return ".husky/pre-push", ".husky/pre-push already has hive guard", nil
		}
		var next string
		if strings.TrimSpace(cur) == "" {
			next = "#!/bin/sh\n" + huskyGuardBlock + "\n"
		} else if strings.HasPrefix(cur, "#!") {
			if idx := strings.IndexByte(cur, '\n'); idx >= 0 {
				next = cur[:idx+1] + huskyGuardBlock + "\n" + cur[idx+1:]
			} else {
				next = cur + "\n" + huskyGuardBlock + "\n"
			}
		} else {
			next = huskyGuardBlock + "\n" + cur
		}
		if err := os.WriteFile(p, []byte(next), 0o755); err != nil {
			return "", "", err
		}
		return ".husky/pre-push", "updated .husky/pre-push (left uncommitted)", nil

	default:
		if _, err := ensurePlainPrePushHook(); err != nil {
			return "", "", err
		}
		return "", "uses core.hooksPath env in bee tabs", nil
	}
}

func uninstallRepoGuard(h Host, repo string) (string, error) {
	fw := detectHookFramework(h, repo)
	switch fw {
	case hookLefthook:
		p := filepath.Join(repo, lefthookLocalFile)
		if b, err := os.ReadFile(p); err == nil {
			var root map[string]any
			if err := yaml.Unmarshal(b, &root); err != nil {
				return "", fmt.Errorf("parse %s: %w", p, err)
			}
			if pp, ok := root["pre-push"].(map[string]any); ok {
				if cmds, ok := pp["commands"].(map[string]any); ok {
					delete(cmds, lefthookGuardKey)
					if len(cmds) == 0 {
						delete(pp, "commands")
					}
				}
				if len(pp) == 0 {
					delete(root, "pre-push")
				}
			}
			if len(root) == 0 {
				if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
					return "", err
				}
			} else {
				out, err := yaml.Marshal(root)
				if err != nil {
					return "", err
				}
				if err := os.WriteFile(p, out, 0o644); err != nil {
					return "", err
				}
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if err := removeGitInfoExclude(h, repo, lefthookLocalFile); err != nil {
			return "", err
		}
		return "removed hive-push-guard from lefthook-local.yml", nil

	case hookHusky:
		p := filepath.Join(repo, ".husky", "pre-push")
		b, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				return "no .husky/pre-push to clean", nil
			}
			return "", err
		}
		lines := strings.Split(string(b), "\n")
		var kept []string
		inBlock := false
		for _, line := range lines {
			t := strings.TrimSpace(line)
			if t == huskyGuardStart {
				inBlock = true
				continue
			}
			if inBlock {
				if t == huskyGuardEnd {
					inBlock = false
				}
				continue
			}
			kept = append(kept, line)
		}
		// Check whether any non-shebang, non-empty content remains.
		hasContent := false
		for _, line := range kept {
			t := strings.TrimSpace(line)
			if t != "" && !strings.HasPrefix(t, "#!") {
				hasContent = true
				break
			}
		}
		if !hasContent {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return "", err
			}
			return "removed .husky/pre-push", nil
		}
		out := strings.Join(kept, "\n")
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if err := os.WriteFile(p, []byte(out), 0o755); err != nil {
			return "", err
		}
		return "removed hive block from .husky/pre-push", nil

	default:
		return "uses core.hooksPath env (nothing in repo)", nil
	}
}

func cmdGuard(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hive guard <status|install|uninstall> [--tracked]")
	}
	sub, rest := args[0], args[1:]
	c := newCommon("guard " + sub)
	var tracked bool
	if sub == "install" {
		c.fs.BoolVar(&tracked, "tracked", false, "")
	}
	if _, err := c.parse(rest); err != nil {
		return err
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	repos, err := workspaceRepos(cfg)
	if err != nil {
		return err
	}
	h := realHost{}
	switch sub {
	case "status":
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "REPO\tFRAMEWORK\tINSTALLED\tFILE")
		for _, r := range repos {
			st := inspectRepoGuard(h, r.label, r.path)
			inst := "no"
			if st.Framework == hookPlain || st.Framework == hookNone {
				inst = "env"
			} else if st.Installed {
				inst = "yes"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", st.Label, st.Framework, inst, st.File)
		}
		return tw.Flush()
	case "install":
		var errs []string
		for _, r := range repos {
			_, msg, err := installRepoGuard(h, r.path, tracked)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", r.label, err))
				continue
			}
			fmt.Printf("%s: %s\n", r.label, msg)
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s", strings.Join(errs, "; "))
		}
		return nil
	case "uninstall":
		for _, r := range repos {
			msg, err := uninstallRepoGuard(h, r.path)
			if err != nil {
				return fmt.Errorf("%s: %w", r.label, err)
			}
			fmt.Printf("%s: %s\n", r.label, msg)
		}
		return nil
	default:
		if !slices.Contains([]string{"status", "install", "uninstall"}, sub) {
			return fmt.Errorf("usage: hive guard <status|install|uninstall> [--tracked]")
		}
		return nil
	}
}
