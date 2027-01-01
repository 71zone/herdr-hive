package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// hiveDirName is the shared directory at the project root (the workspace
// root of a meta-workspace) where the queen and every bee keep the hive log,
// cell specs, reports, signals and other files. Every comb links to the one
// in the main tree, so all bees read and write the same files.
const hiveDirName = ".hive"

// hiveSubdirs are created by ensureHiveDir. log.md is created by the first
// `hive log add`, so `hive migrate orca` can move an old log into its place.
var hiveSubdirs = []string{"specs", "reports", "signals", "out"}

func hiveDirOf(repo string) string { return filepath.Join(repo, hiveDirName) }

// isDir reports whether p is an existing directory.
func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// ensureHiveDir creates <repo>/.hive and its subdirectories, and adds /.hive
// to the repo's info/exclude, which every worktree (comb) of the repo shares,
// so the comb link never reads as an untracked file. With gitignore it also
// appends `.hive/` to <repo>/.gitignore when no line names it; added reports
// that. A repo directory that does not exist is left alone.
func ensureHiveDir(repo string, gitignore bool) (added bool, err error) {
	if !isDir(repo) {
		return false, nil
	}
	dir := hiveDirOf(repo)
	for _, sub := range hiveSubdirs {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return false, err
		}
	}
	if gd := gitCommonDir(repo); gd != "" {
		if _, err := appendIgnoreLine(filepath.Join(gd, "info", "exclude"), "/"+hiveDirName); err != nil {
			return false, err
		}
	}
	if !gitignore {
		return false, nil
	}
	return appendIgnoreLine(filepath.Join(repo, ".gitignore"), hiveDirName+"/")
}

// gitCommonDir returns the git directory that holds info/exclude for the repo
// at repo: .git itself, or the common dir of a worktree whose .git is a file.
// "" when repo is not a git checkout.
func gitCommonDir(repo string) string {
	dotGit := filepath.Join(repo, ".git")
	fi, err := os.Stat(dotGit)
	if err != nil {
		return ""
	}
	if fi.IsDir() {
		return dotGit
	}
	b, err := os.ReadFile(dotGit)
	if err != nil {
		return ""
	}
	gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	gd = strings.TrimSpace(gd)
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(repo, gd)
	}
	if c, err := os.ReadFile(filepath.Join(gd, "commondir")); err == nil {
		cd := strings.TrimSpace(string(c))
		if !filepath.IsAbs(cd) {
			cd = filepath.Join(gd, cd)
		}
		return filepath.Clean(cd)
	}
	return gd
}

// appendIgnoreLine appends line to the ignore file at path unless a line
// already names the hive dir (.hive, .hive/, /.hive or /.hive/). It creates
// the file and its directory when missing.
func appendIgnoreLine(path, line string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	for _, l := range strings.Split(string(b), "\n") {
		switch strings.TrimSpace(l) {
		case hiveDirName, hiveDirName + "/", "/" + hiveDirName, "/" + hiveDirName + "/":
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return false, err
	}
	text := line + "\n"
	if len(b) > 0 && b[len(b)-1] != '\n' {
		text = "\n" + text
	}
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		return false, err
	}
	return true, f.Close()
}

// treeDirty reports whether `git status --porcelain` output lists a change
// other than the hive dir or its comb link, which a repo that has not
// committed its .gitignore line yet (and has no exclude for it) lists as
// untracked.
func treeDirty(porcelain string) bool {
	return len(dirtyPaths(porcelain)) > 0
}

// dirtyPaths lists the changed paths of `git status --porcelain` output, the
// hive dir left out; a rename counts as its new path.
func dirtyPaths(porcelain string) []string {
	var paths []string
	for _, l := range splitLines(porcelain) {
		// l is trimmed, so the status is its first field, one or two letters.
		_, p, _ := strings.Cut(l, " ")
		if _, to, renamed := strings.Cut(p, " -> "); renamed {
			p = to
		}
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p != hiveDirName && !strings.HasPrefix(p, hiveDirName+"/") {
			paths = append(paths, p)
		}
	}
	return paths
}

// linkHiveDir makes <comb>/.hive a symlink to the hive dir of repo, so a bee
// in its comb reaches the same directory by the relative path .hive too. An
// existing .hive in the comb (a link, or a directory the project tracks) is
// kept.
func linkHiveDir(repo, comb string) error {
	link := filepath.Join(comb, hiveDirName)
	if _, err := os.Lstat(link); err == nil {
		return nil
	}
	return os.Symlink(hiveDirOf(repo), link)
}

// prepareHiveDir is what spawning a bee does to the shared dir: the layout,
// the git exclude, and the comb link. Problems are warnings; a bee still
// starts.
func prepareHiveDir(repo, comb string) {
	if _, err := ensureHiveDir(repo, false); err != nil {
		fmt.Fprintf(os.Stderr, "hive: warning: %s: %v\n", hiveDirOf(repo), err)
		return
	}
	if comb != "" && isDir(comb) && isDir(hiveDirOf(repo)) {
		if err := linkHiveDir(repo, comb); err != nil {
			fmt.Fprintf(os.Stderr, "hive: warning: link %s in comb: %v\n", hiveDirName, err)
		}
	}
}

// hiveWho is the name a log line or signal carries: $HIVE_BEE, which hive
// sets in every tab it starts, else queen (an adopted queen has no HIVE_BEE).
func hiveWho() string {
	if b := os.Getenv("HIVE_BEE"); b != "" {
		return nonName.ReplaceAllString(b, "-")
	}
	return "queen"
}

// oneLine joins the lines of text with spaces.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// hiveLogAdd appends `- <UTC RFC3339> <who>: <text>` to <dir>/log.md.
func hiveLogAdd(dir, who, text string, now time.Time) (string, error) {
	text = oneLine(text)
	if text == "" {
		return "", fmt.Errorf("log text is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	line := fmt.Sprintf("- %s %s: %s\n", now.UTC().Format(time.RFC3339), who, text)
	path := filepath.Join(dir, "log.md")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(line); err != nil {
		_ = f.Close()
		return "", err
	}
	return strings.TrimSuffix(line, "\n"), f.Close()
}

// signalStamp is the UTC time in a signal file name; names sort by time.
const signalStamp = "20060102T150405Z"

// signalSend writes text to <dir>/signals/<UTC stamp>-<who>.md (a -2, -3 ...
// suffix when that name is taken) and returns the path.
func signalSend(dir, who, text string, now time.Time) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("signal text is empty")
	}
	sd := filepath.Join(dir, "signals")
	if err := os.MkdirAll(sd, 0o755); err != nil {
		return "", err
	}
	base := now.UTC().Format(signalStamp) + "-" + who
	for i := 1; i <= 100; i++ {
		name := base + ".md"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.md", base, i)
		}
		p := filepath.Join(sd, name)
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if _, err := f.WriteString(strings.TrimRight(text, "\n") + "\n"); err != nil {
			_ = f.Close()
			return "", err
		}
		return p, f.Close()
	}
	return "", fmt.Errorf("%s: too many signals named %s", sd, base)
}

// isFile reports whether path exists and is not a directory.
func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// resolveSpec finds the file of `hive cell add --spec ARG`: ARG itself when
// it is a file, else for a bare name (no path separator) <hiveDir>/specs/ARG or
// ARG.md. A directory is never the spec.
func resolveSpec(arg, hiveDir string) (string, error) {
	if isFile(arg) || strings.ContainsRune(arg, filepath.Separator) || hiveDir == "" {
		return arg, nil
	}
	tried := []string{arg}
	for _, name := range []string{arg, arg + ".md"} {
		p := filepath.Join(hiveDir, "specs", name)
		if isFile(p) {
			return p, nil
		}
		tried = append(tried, p)
	}
	return "", fmt.Errorf("--spec %q: no such file (tried %s)", arg, strings.Join(tried, ", "))
}

// commonSpecName is the shared spec hive cell add puts before every cell's
// spec when hive.yaml sets no cells.preamble.
const commonSpecName = "_common.md"

// cellPreamble returns the text hive cell add puts before a cell's spec:
// the file cells.preamble names (relative to the repo), else
// .hive/specs/_common.md when it exists, else "".
func cellPreamble(cfg *Config) (string, error) {
	p := cfg.Cells.Preamble
	if p == "" {
		b, err := os.ReadFile(filepath.Join(hiveDirOf(cfg.Repo), "specs", commonSpecName))
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return strings.TrimSpace(string(b)), err
	}
	p = expandHome(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(cfg.Repo, p)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("cells.preamble: %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

// withPreamble puts preamble before spec, a blank line between them.
func withPreamble(preamble, spec string) string {
	switch {
	case preamble == "":
		return spec
	case spec == "":
		return preamble
	}
	return preamble + "\n\n" + spec
}

// defaultReportPath is where the bee of a --no-commit cell without --report
// writes its report.
func defaultReportPath(hiveDir string, id int) string {
	return filepath.Join(hiveDir, "reports", fmt.Sprintf("cell-%d.md", id))
}

// cmdLog handles `hive log add TEXT...`.
func cmdLog(args []string) error {
	if len(args) == 0 || args[0] != "add" {
		return fmt.Errorf("usage: hive log add TEXT")
	}
	c := newCommon("log add")
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("usage: hive log add TEXT")
	}
	dir, err := c.hiveDir()
	if err != nil {
		return err
	}
	line, err := hiveLogAdd(dir, hiveWho(), strings.Join(pos, " "), time.Now())
	if err != nil {
		return err
	}
	fmt.Println(line)
	return nil
}

// cmdSignal handles `hive signal send TEXT...`.
func cmdSignal(args []string) error {
	if len(args) == 0 || args[0] != "send" {
		return fmt.Errorf("usage: hive signal send TEXT")
	}
	c := newCommon("signal send")
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("usage: hive signal send TEXT")
	}
	dir, err := c.hiveDir()
	if err != nil {
		return err
	}
	p, err := signalSend(dir, hiveWho(), strings.Join(pos, " "), time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("wrote %s (the keeper tells the queen)\n", p)
	return nil
}

// hiveDir is the shared dir of the project: <repo>/.hive from hive.yaml, else
// $HIVE_DIR.
func (c *common) hiveDir() (string, error) {
	cfg, _, err := c.load()
	if err == nil {
		return hiveDirOf(cfg.Repo), nil
	}
	if d := os.Getenv("HIVE_DIR"); d != "" {
		return d, nil
	}
	return "", err
}

// maxSignalLine is how much of a signal's first line the queen's notice
// carries.
const maxSignalLine = 160

// checkSignals tells the queen, in one line each, about every file that
// appeared in .hive/signals since the last pass. The first pass of a project
// only records what is there; a file whose time is older than that pass (a
// migrated signal) is recorded without a notice.
func (k *tick) checkSignals() {
	if k.cfg == nil || !isDir(k.cfg.Repo) {
		return
	}
	dir := filepath.Join(hiveDirOf(k.cfg.Repo), "signals")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return
	}
	if k.st.SignalsPrimed.IsZero() {
		k.st.SignalsPrimed = k.now
		k.st.SignalsSeen = nil
		for _, e := range entries {
			if signalFile(e) {
				k.markSignal(e.Name())
			}
		}
		return
	}
	present := map[string]bool{}
	var fresh []string
	for _, e := range entries {
		if !signalFile(e) {
			continue
		}
		present[e.Name()] = true
		if k.st.SignalsSeen[e.Name()] {
			continue
		}
		k.markSignal(e.Name())
		if fi, err := e.Info(); err == nil && fi.ModTime().After(k.st.SignalsPrimed) {
			fresh = append(fresh, e.Name())
		}
	}
	for name := range k.st.SignalsSeen {
		if !present[name] {
			delete(k.st.SignalsSeen, name)
		}
	}
	sort.Strings(fresh)
	for _, name := range fresh {
		p := filepath.Join(dir, name)
		k.emit(nil, "signal", fmt.Sprintf("%s: %s (%s)", name, signalFirstLine(p), p))
	}
}

// signalFirstLine is the first non-blank line of the signal file at p, cut
// to maxSignalLine runes; "" when the file cannot be read.
func signalFirstLine(p string) string {
	first := ""
	if b, err := os.ReadFile(p); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				first = l
				break
			}
		}
	}
	if r := []rune(first); len(r) > maxSignalLine {
		first = string(r[:maxSignalLine]) + "…"
	}
	return first
}

func signalFile(e fs.DirEntry) bool {
	return e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".")
}

func (k *tick) markSignal(name string) {
	if k.st.SignalsSeen == nil {
		k.st.SignalsSeen = map[string]bool{}
	}
	k.st.SignalsSeen[name] = true
}

// legacyDirName is the directory of an older orchestrator convention that
// `hive migrate orca` moves into .hive.
const legacyDirName = ".orca"

// maxLegacyFiles is how many written files a legacy_dir reminder names.
const maxLegacyFiles = 5

// legacyDirProblem returns the reminder for a bee that wrote into .orca/
// (at the project root or in its own working directory) since its cell was
// dispatched, when the legacy_dir guard is on; "" otherwise. .orca/MOVED.md
// itself does not count.
func (k *tick) legacyDirProblem(w *Bee, t *Cell) string {
	if !k.cfg.LegacyDirGuard() {
		return ""
	}
	roots := []string{k.cfg.Repo}
	if w.CWD != "" && w.CWD != k.cfg.Repo {
		roots = append(roots, w.CWD)
	}
	var written []string
	for _, root := range roots {
		ld := filepath.Join(root, legacyDirName)
		_ = filepath.WalkDir(ld, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || p == filepath.Join(ld, "MOVED.md") {
				return nil
			}
			fi, err := d.Info()
			if err != nil || !fi.ModTime().After(t.Dispatched) {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			written = append(written, filepath.ToSlash(rel))
			return nil
		})
	}
	if len(written) == 0 {
		return ""
	}
	sort.Strings(written)
	more := ""
	if len(written) > maxLegacyFiles {
		more = fmt.Sprintf(" and %d more", len(written)-maxLegacyFiles)
		written = written[:maxLegacyFiles]
	}
	return fmt.Sprintf("legacy_dir: you wrote to %s/ (`%s`%s), but this project moved %s/ to %s/. Move those files into `$HIVE_DIR` (%s): specs to specs/, reports to reports/, other files to out/; append to the log with `hive log add \"text\"` and send the queen a note with `hive signal send \"text\"`. Leave %s/ as it is.",
		legacyDirName, strings.Join(written, "`, `"), more, legacyDirName, hiveDirName, hiveDirOf(k.cfg.Repo), legacyDirName)
}
