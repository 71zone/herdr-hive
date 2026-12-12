package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maxCommitSubjectChars = 72

type secretRule struct {
	name string
	re   *regexp.Regexp
}

var secretRules = []secretRule{
	{name: "private-key", re: regexp.MustCompile(`-----BEGIN [^-]*PRIVATE KEY-----`)},
	{name: "aws-key-id", re: regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{name: "github-token", re: regexp.MustCompile(`(?:ghp|github_pat)_[A-Za-z0-9_]+`)},
	{name: "slack-token", re: regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]+`)},
}

func validateGlob(pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("empty glob")
	}
	for _, seg := range strings.Split(filepath.ToSlash(pattern), "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return err
		}
	}
	return nil
}

func matchGlob(pattern, name string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if pattern == "" || name == "" {
		return false
	}
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		if matchSegments(pat[1:], name) {
			return true
		}
		return len(name) > 0 && matchSegments(pat, name[1:])
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], name[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], name[1:])
}

func matchAnyGlob(patterns []string, rel, file string) (string, bool) {
	for _, p := range patterns {
		if matchGlob(p, file) || (rel != "" && matchGlob(p, rel+"/"+file)) {
			return p, true
		}
	}
	return "", false
}

func displayPath(rel, file string) string {
	if rel == "" {
		return file
	}
	return rel + "/" + file
}

func splitLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func changedFiles(h Host, dir, base string) ([]string, error) {
	var out string
	var err error
	if base == "" {
		out, err = h.Git(dir, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD")
	} else {
		out, err = h.Git(dir, "diff", "--name-only", base+"..HEAD")
	}
	if err != nil {
		return nil, err
	}
	return splitLines(out), nil
}

func addedFiles(h Host, dir, base string) ([]string, error) {
	var out string
	var err error
	if base == "" {
		out, err = h.Git(dir, "diff-tree", "--no-commit-id", "--name-only", "--diff-filter=A", "-r", "HEAD")
	} else {
		out, err = h.Git(dir, "diff", "--name-only", "--diff-filter=A", base+"..HEAD")
	}
	if err != nil {
		return nil, err
	}
	return splitLines(out), nil
}

func nonDeletedFiles(h Host, dir, base string) ([]string, error) {
	var out string
	var err error
	if base == "" {
		out, err = h.Git(dir, "diff-tree", "--no-commit-id", "--name-only", "--diff-filter=d", "-r", "HEAD")
	} else {
		out, err = h.Git(dir, "diff", "--name-only", "--diff-filter=d", base+"..HEAD")
	}
	if err != nil {
		return nil, err
	}
	return splitLines(out), nil
}

// checkContractGuards runs the contract guards on every repo the cell touched.
// For a cell whose tree another cell shared (shared), the scope guard is off
// and the findings carry no fix: an amend could rewrite the other cell's
// commit, so they go to the queen instead of the bee.
func checkContractGuards(h Host, cfg *Config, w *Bee, t *Cell, touched []touchedRepo, shared bool) (string, error) {
	var problems []string
	for _, tr := range touched {
		rel, dir, base := tr.Rel, w.CWD, tr.Base
		if rel != "" {
			dir = w.SubDir(rel)
		}
		if !shared {
			if p, err := checkScope(h, cfg, t, rel, dir, base); err != nil {
				return "", err
			} else if p != "" {
				problems = append(problems, p)
			}
		}
		if p, err := checkCommitFormat(h, cfg, rel, dir, !shared); err != nil {
			return "", err
		} else if p != "" {
			problems = append(problems, p)
		}
		if p, err := checkDiffSize(h, cfg, rel, dir, base, !shared); err != nil {
			return "", err
		} else if p != "" {
			problems = append(problems, p)
		}
		if p, err := checkDiffSecrets(h, cfg, rel, dir, base, !shared); err != nil {
			return "", err
		} else if p != "" {
			problems = append(problems, p)
		}
	}
	return strings.Join(problems, " "), nil
}

func checkScope(h Host, cfg *Config, t *Cell, rel, dir, base string) (string, error) {
	var allow []string
	if len(t.Allow) > 0 {
		allow = t.Allow
	} else if cfg != nil {
		allow = cfg.Guards.Allow
	}
	var deny []string
	if cfg != nil {
		deny = append(deny, cfg.GuardDeny()...)
	} else {
		deny = append(deny, defaultGuardDeny...)
	}
	deny = append(deny, t.Deny...)

	if len(allow) == 0 && len(deny) == 0 {
		return "", nil
	}
	files, err := changedFiles(h, dir, base)
	if err != nil {
		return "", err
	}
	var msgs []string
	for _, f := range files {
		dp := displayPath(rel, f)
		if len(allow) > 0 {
			if _, ok := matchAnyGlob(allow, rel, f); !ok {
				msgs = append(msgs, fmt.Sprintf("scope: file %q is outside allow globs (%s).", dp, strings.Join(allow, ", ")))
			}
		}
		if pat, ok := matchAnyGlob(deny, rel, f); ok {
			msgs = append(msgs, fmt.Sprintf("scope: file %q matches deny pattern %q.", dp, pat))
		}
	}
	if len(msgs) == 0 {
		return "", nil
	}
	if rel != "" {
		msgs = append(msgs, fmt.Sprintf("File paths and globs are relative to the workspace root, so a file of child repo %s starts with %s/.", rel, rel))
	}
	msgs = append(msgs, "Revert or remove those changes and amend your commit (`git commit --amend`) so the cell still ends as one commit.")
	return strings.Join(msgs, " "), nil
}

// checkCommitFormat checks the subject of HEAD; fix adds how to amend it.
func checkCommitFormat(h Host, cfg *Config, rel, dir string, fix bool) (string, error) {
	pat := cfg.CommitFormatPattern()
	if pat == "" {
		return "", nil
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return "", fmt.Errorf("commit_format: %w", err)
	}
	subject, err := h.Git(dir, "log", "-1", "--format=%s", "HEAD")
	if err != nil {
		return "", err
	}
	prefix := ""
	if rel != "" {
		prefix = "In `" + rel + "`: "
	}
	amend := ""
	if fix {
		amend = " Amend it (`git commit --amend -m \"...\"`) so the cell still ends as one commit."
	}
	n := len([]rune(subject))
	if n > maxCommitSubjectChars {
		return fmt.Sprintf("%scommit subject %q is %d chars (max %d).", prefix, subject, n, maxCommitSubjectChars) + amend, nil
	}
	if !re.MatchString(subject) {
		return fmt.Sprintf("%scommit subject %q does not match format %q.", prefix, subject, pat) + amend, nil
	}
	return "", nil
}

func checkDiffSize(h Host, cfg *Config, rel, dir, base string, fix bool) (string, error) {
	maxBytes := cfg.MaxFileBytes()
	if maxBytes <= 0 {
		return "", nil
	}
	added, err := addedFiles(h, dir, base)
	if err != nil {
		return "", err
	}
	if len(added) == 0 {
		return "", nil
	}
	treeOut, err := h.Git(dir, "ls-tree", "-r", "-l", "HEAD")
	if err != nil {
		return "", err
	}
	sizes := parseTreeSizes(treeOut)
	var msgs []string
	for _, f := range added {
		sz, ok := sizes[filepath.ToSlash(f)]
		if !ok {
			continue
		}
		if sz > maxBytes {
			mb := float64(sz) / (1024 * 1024)
			limitMB := float64(maxBytes) / (1024 * 1024)
			msgs = append(msgs, fmt.Sprintf("size guard: added file %q is %.2f MB (max %.2f MB).", displayPath(rel, f), mb, limitMB))
		}
	}
	if len(msgs) == 0 {
		return "", nil
	}
	if fix {
		msgs = append(msgs, "Remove the oversized file(s) and amend your commit (`git commit --amend`) so the cell still ends as one commit.")
	}
	return strings.Join(msgs, " "), nil
}

func parseTreeSizes(out string) map[string]int64 {
	sizes := map[string]int64{}
	for _, line := range strings.Split(out, "\n") {
		tab := strings.IndexByte(line, '\t')
		if tab <= 0 {
			continue
		}
		meta := strings.Fields(line[:tab])
		if len(meta) < 4 {
			continue
		}
		sz, err := strconv.ParseInt(meta[3], 10, 64)
		if err != nil {
			continue
		}
		path := filepath.ToSlash(strings.TrimSpace(line[tab+1:]))
		sizes[path] = sz
	}
	return sizes
}

func checkDiffSecrets(h Host, cfg *Config, rel, dir, base string, fix bool) (string, error) {
	if !cfg.SecretsEnabled() {
		return "", nil
	}
	var allow []string
	if cfg != nil {
		allow = cfg.Guards.SecretAllow
	}
	seen := map[string]bool{}
	var findings []string
	record := func(file, rule string) {
		key := file + "|" + rule
		if seen[key] {
			return
		}
		seen[key] = true
		findings = append(findings, fmt.Sprintf("secret guard: file %q matched rule %q.", displayPath(rel, file), rule))
	}

	files, err := nonDeletedFiles(h, dir, base)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		if _, skip := matchAnyGlob(allow, rel, f); skip {
			continue
		}
		b := path.Base(filepath.ToSlash(f))
		if b == ".env" || strings.HasPrefix(b, ".env.") {
			record(f, "env-file")
		}
	}

	var diffOut string
	if base == "" {
		diffOut, err = h.Git(dir, "show", "--format=", "-U0", "--no-color", "HEAD")
	} else {
		diffOut, err = h.Git(dir, "diff", "-U0", "--no-color", base+"..HEAD")
	}
	if err != nil {
		return "", err
	}

	curFile := ""
	skipFile := false
	for _, line := range strings.Split(diffOut, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			p := strings.TrimPrefix(line, "+++ ")
			if p == "/dev/null" {
				curFile = ""
				skipFile = true
				continue
			}
			curFile = strings.TrimPrefix(p, "b/")
			_, skipFile = matchAnyGlob(allow, rel, curFile)
			continue
		}
		if skipFile || curFile == "" || !strings.HasPrefix(line, "+") {
			continue
		}
		added := line[1:]
		for _, r := range secretRules {
			if r.re.MatchString(added) {
				record(curFile, r.name)
			}
		}
	}

	if len(findings) == 0 {
		return "", nil
	}
	if fix {
		findings = append(findings, "Remove the secret(s) and amend your commit (`git commit --amend`) so the cell still ends as one commit.")
	}
	return strings.Join(findings, " "), nil
}

func resolveVerifyCmd(cfg *Config, bee string, t *Cell) string {
	if t.Verify != nil {
		return *t.Verify
	}
	if cfg != nil {
		if b, ok := cfg.Bees[bee]; ok && b.Verify != nil {
			return *b.Verify
		}
		return cfg.Guards.Verify
	}
	return ""
}
