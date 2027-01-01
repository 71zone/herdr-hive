package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// `git worktree remove` deletes gitignored files without a word, so hive
// looks for the ones that exist nowhere else before it removes a comb.

// combStartFile holds, in the git dir of a comb worktree, the ignored paths
// the worktree had when hive made it (combs.setup included).
const combStartFile = "hive-start-ignored"

// combDir is one worktree of a comb: how paths in it are named ("" for the
// comb root) and the main checkout it came from.
type combDir struct{ Label, Dir, Main string }

// dependencyDirs are ignored directories a package manager or interpreter
// fills: what is in them can be made again, and can be large.
var dependencyDirs = []string{"node_modules", "bower_components", ".pnpm-store", ".venv", "venv", "vendor", "Pods", "__pycache__", ".tox"}

// ignoredEntry is an ignored file, or an ignored directory as a whole.
type ignoredEntry struct {
	rel, path string
	info      fs.FileInfo
}

// stamp tells whether the entry changed since the comb was made: size and
// time of a file; of a directory, how many files it holds, their size and the
// newest time in it. Dependency directories are not looked into. "" when a
// directory cannot be read, which matches no record.
func (e ignoredEntry) stamp() string {
	if !e.info.IsDir() {
		return strconv.FormatInt(e.info.Size(), 10) + " " + strconv.FormatInt(e.info.ModTime().UnixNano(), 10)
	}
	if slices.Contains(dependencyDirs, e.info.Name()) {
		return "dependencies"
	}
	var files, size, newest int64
	err := filepath.WalkDir(e.path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != e.path && slices.Contains(dependencyDirs, d.Name()) {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		newest = max(newest, info.ModTime().UnixNano())
		if !d.IsDir() {
			files, size = files+1, size+info.Size()
		}
		return nil
	})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d %d %d", files, size, newest)
}

// ignoredIn lists the ignored files and directories of the worktree at dir.
// Symlinks are left out (removing one deletes nothing), and so are the other
// worktrees of the comb (others), which are looked at on their own.
func ignoredIn(h Host, dir string, others []combDir) ([]ignoredEntry, error) {
	out, err := h.Git(dir, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if err != nil {
		return nil, err
	}
	var entries []ignoredEntry
	var add func(rel string)
	add = func(rel string) {
		abs := filepath.Join(dir, rel)
		info, err := os.Lstat(abs)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			return
		}
		holdsWorktree := false
		for _, o := range others {
			if samePath(o.Dir, abs) {
				return
			}
			holdsWorktree = holdsWorktree || pathInside(abs, o.Dir)
		}
		if holdsWorktree { // look past the worktree for files next to it
			children, err := os.ReadDir(abs)
			if err == nil {
				for _, c := range children {
					add(filepath.Join(rel, c.Name()))
				}
				return
			}
		}
		entries = append(entries, ignoredEntry{filepath.ToSlash(rel), abs, info})
	}
	for _, rel := range strings.Split(out, "\x00") {
		if rel != "" {
			add(filepath.FromSlash(strings.TrimSuffix(rel, "/")))
		}
	}
	return entries, nil
}

// rememberIgnored records what a new comb starts with. Without the record
// every ignored file counts as the bee's, so a failure here is safe.
func rememberIgnored(h Host, dirs []combDir) {
	for _, d := range dirs {
		entries, err := ignoredIn(h, d.Dir, dirs)
		if err != nil || len(entries) == 0 {
			continue
		}
		gitDir, err := h.Git(d.Dir, "rev-parse", "--absolute-git-dir")
		if err != nil {
			continue
		}
		start := map[string]string{}
		for _, e := range entries {
			start[e.rel] = e.stamp()
		}
		if b, err := json.Marshal(start); err == nil {
			_ = os.WriteFile(filepath.Join(gitDir, combStartFile), b, 0o644)
		}
	}
}

func startIgnored(h Host, dir string) map[string]string {
	gitDir, err := h.Git(dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(gitDir, combStartFile))
	if err != nil {
		return nil
	}
	var start map[string]string
	_ = json.Unmarshal(b, &start)
	return start
}

// lostOnRemove lists the ignored files that removing the comb would delete
// for good: not what the comb started with, and not a copy of a file of the
// main checkout.
func lostOnRemove(h Host, dirs []combDir) ([]string, error) {
	var lost []string
	for _, d := range dirs {
		if !isDir(d.Dir) {
			continue
		}
		entries, err := ignoredIn(h, d.Dir, dirs)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			continue
		}
		start := startIgnored(h, d.Dir)
		for _, e := range entries {
			if stamp, ok := start[e.rel]; ok && stamp != "" && stamp == e.stamp() {
				continue
			}
			if e.info.Mode().IsRegular() && sameContent(filepath.Join(d.Dir, e.rel), filepath.Join(d.Main, e.rel), e.info.Size()) {
				continue
			}
			name := e.rel
			if e.info.IsDir() {
				name += "/"
			}
			if d.Label != "" {
				name = d.Label + "/" + name
			}
			lost = append(lost, name)
		}
	}
	return lost, nil
}

// sameContent reports whether the file at other holds the same size bytes as
// the one at path.
func sameContent(path, other string, size int64) bool {
	if info, err := os.Stat(other); err != nil || info.Size() != size {
		return false
	}
	a, errA := os.ReadFile(path)
	b, errB := os.ReadFile(other)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// lostList is the indented list of lost files in a message, long ones cut.
func lostList(lost []string) string {
	const shown = 20
	if len(lost) > shown {
		lost = append(lost[:shown:shown], "and "+strconv.Itoa(len(lost)-shown)+" more")
	}
	return "  " + strings.Join(lost, "\n  ")
}
