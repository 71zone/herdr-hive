package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// orcaMapping is where `hive migrate orca` moves each entry of .orca/, as
// paths relative to .orca/ and .hive/. docs/tech/concepts/hive-dir.md has the same
// table.
var orcaMapping = []struct{ From, To string }{
	{"log.md", "log.md"},
	{"specs", "specs"},
	{"signals", "signals"},
	{"research", "out/research"},
	{"archive", "out/archive"},
	{"out", "out"},
	{"logs", "logs"},
}

// orcaMovedNote is the file migrate leaves in .orca/; its presence turns the
// legacy_dir guard on.
const orcaMovedNote = "MOVED.md"

// orcaRefsFile is where migrate writes the files that still mention .orca,
// relative to .hive/.
const orcaRefsFile = "out/orca-references.md"

// orcaMove is one file migrate moves; Taken is set when To is a new name
// because the matching name in .hive/ was taken.
type orcaMove struct {
	From, To string // relative to the project root
	Taken    bool
}

// orcaPlan is what `hive migrate orca` does or did in one project.
type orcaPlan struct {
	Moves []orcaMove
	Kept  []string // entries of .orca/ that stay, relative to the root
	Refs  []string // files that still mention .orca, relative to the root
}

func cmdMigrate(args []string) error {
	if len(args) == 0 || args[0] != "orca" {
		return fmt.Errorf("usage: hive migrate orca [--dry-run]")
	}
	c := newCommon("migrate orca")
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return fmt.Errorf("usage: hive migrate orca [--dry-run]")
	}
	root, err := c.projectRoot()
	if err != nil {
		return err
	}
	_, err = migrateOrca(root, *dry, os.Stdout)
	return err
}

// projectRoot is repo: of hive.yaml, else the git root of the current
// directory, else the current directory.
func (c *common) projectRoot() (string, error) {
	if cfg, _, err := c.load(); err == nil {
		return cfg.Repo, nil
	} else if c.config != "" || c.project != "" {
		return "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if top, err := (realHost{}).Git(cwd, "rev-parse", "--show-toplevel"); err == nil && top != "" {
		return top, nil
	}
	return cwd, nil
}

// migrateOrca moves <root>/.orca into <root>/.hive by orcaMapping, file by
// file: a rename keeps each file's mtime, and a file whose name is taken in
// .hive/ gets a .orca suffix instead of replacing it. It then writes
// .orca/MOVED.md, adds .hive/ to .gitignore and lists the files under root
// that still mention .orca. Running it again moves nothing new. dryRun
// prints the same plan and changes nothing.
func migrateOrca(root string, dryRun bool, out io.Writer) (*orcaPlan, error) {
	od := filepath.Join(root, legacyDirName)
	if !isDir(od) {
		fmt.Fprintf(out, "no %s/ in %s: nothing to migrate\n", legacyDirName, root)
		return &orcaPlan{}, nil
	}
	plan, err := planOrca(root)
	if err != nil {
		return nil, err
	}
	verb := func(real, dry string) string {
		if dryRun {
			return dry
		}
		return real
	}
	if !dryRun {
		if _, err := ensureHiveDir(root, true); err != nil {
			return nil, err
		}
		for _, m := range plan.Moves {
			if err := moveKeepTime(filepath.Join(root, m.From), filepath.Join(root, m.To)); err != nil {
				return nil, fmt.Errorf("move %s: %w", m.From, err)
			}
		}
		for _, e := range orcaMapping {
			removeEmptyDirs(filepath.Join(od, e.From))
		}
		if err := os.WriteFile(filepath.Join(od, orcaMovedNote), []byte(orcaMovedText()), 0o644); err != nil {
			return nil, err
		}
	}
	for _, m := range plan.Moves {
		if m.Taken {
			fmt.Fprintf(out, "%s %s -> %s (the name was taken)\n", verb("renamed", "would rename"), m.From, m.To)
		} else {
			fmt.Fprintf(out, "%s %s -> %s\n", verb("moved", "would move"), m.From, m.To)
		}
	}
	if len(plan.Moves) == 0 {
		fmt.Fprintf(out, "nothing left to move in %s/\n", legacyDirName)
	}
	for _, k := range plan.Kept {
		if filepath.Base(k) == "state.json" {
			fmt.Fprintf(out, "not migrated: %s (state of the old tool; hive keeps its own state)\n", k)
		} else {
			fmt.Fprintf(out, "left in place: %s (no %s/ place for it)\n", k, hiveDirName)
		}
	}
	if dryRun {
		fmt.Fprintf(out, "would write %s/%s\n", legacyDirName, orcaMovedNote)
	} else {
		fmt.Fprintf(out, "wrote %s/%s\n", legacyDirName, orcaMovedNote)
	}
	if len(plan.Refs) == 0 {
		fmt.Fprintf(out, "no AGENTS.md, CLAUDE.md or skill file mentions %s\n", legacyDirName)
		return plan, nil
	}
	fmt.Fprintf(out, "these files still mention %s; the queen should point them to %s/:\n", legacyDirName, hiveDirName)
	for _, r := range plan.Refs {
		fmt.Fprintf(out, "  %s\n", r)
	}
	if !dryRun {
		var b strings.Builder
		fmt.Fprintf(&b, "# Files that mention %s\n\nWritten by `hive migrate orca`. Point each one to `%s/`.\n\n", legacyDirName, hiveDirName)
		for _, r := range plan.Refs {
			fmt.Fprintf(&b, "- %s\n", r)
		}
		p := filepath.Join(hiveDirOf(root), orcaRefsFile)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
			return nil, err
		}
		fmt.Fprintf(out, "(list written to %s)\n", filepath.Join(hiveDirName, orcaRefsFile))
	}
	return plan, nil
}

// planOrca lists every move, what stays in .orca/, and the files that
// mention .orca.
func planOrca(root string) (*orcaPlan, error) {
	od := filepath.Join(root, legacyDirName)
	hd := hiveDirOf(root)
	plan := &orcaPlan{}
	taken := map[string]bool{}
	known := map[string]bool{orcaMovedNote: true}
	for _, e := range orcaMapping {
		known[e.From] = true
		src := filepath.Join(od, e.From)
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			to := filepath.Join(hd, e.To)
			if rel != "." {
				to = filepath.Join(to, rel)
			}
			dst, renamed := freeName(to, taken)
			taken[dst] = true
			fr, _ := filepath.Rel(root, p)
			tr, _ := filepath.Rel(root, dst)
			plan.Moves = append(plan.Moves, orcaMove{From: filepath.ToSlash(fr), To: filepath.ToSlash(tr), Taken: renamed})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(od)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !known[e.Name()] {
			plan.Kept = append(plan.Kept, legacyDirName+"/"+e.Name())
		}
	}
	plan.Refs = orcaReferences(root)
	return plan, nil
}

// freeName returns p when nothing is there or planned there, else the first
// free <stem>.orca<ext>, <stem>.orca-2<ext>, ...
func freeName(p string, taken map[string]bool) (string, bool) {
	free := func(q string) bool {
		if taken[q] {
			return false
		}
		_, err := os.Lstat(q)
		return errors.Is(err, fs.ErrNotExist)
	}
	if free(p) {
		return p, false
	}
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 1; ; i++ {
		q := stem + ".orca" + ext
		if i > 1 {
			q = fmt.Sprintf("%s.orca-%d%s", stem, i, ext)
		}
		if free(q) {
			return q, true
		}
	}
}

// moveKeepTime renames src to dst (which must not exist), creating dst's
// directory. Across file systems it copies the file and its mtime, then
// removes src.
func moveKeepTime(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s exists", dst)
	}
	err := os.Rename(src, dst)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	o, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(o, in); err != nil {
		_ = o.Close()
		return err
	}
	if err := o.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(dst, fi.ModTime(), fi.ModTime()); err != nil {
		return err
	}
	return os.Remove(src)
}

// removeEmptyDirs removes dir and its subdirectories that hold no file.
func removeEmptyDirs(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i]) // fails, and keeps it, when not empty
	}
}

func orcaMovedText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Moved to %s/\n\nThis project keeps its shared hive files in `%s/` at the project root (`$HIVE_DIR` in bee tabs). `hive migrate orca` moved them there:\n\n| Was | Now |\n|---|---|\n", hiveDirName, hiveDirName)
	for _, e := range orcaMapping {
		from, to := legacyDirName+"/"+e.From, hiveDirName+"/"+e.To
		if e.From != "log.md" {
			from, to = from+"/", to+"/"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` |\n", from, to)
	}
	fmt.Fprintf(&b, "\n`%s/state.json` is not migrated. Write nothing new here: the keeper rejects bee writes into `%s/` (guard `legacy_dir`).\n", legacyDirName, legacyDirName)
	return b.String()
}

// orcaSkipDirs are directories orcaReferences does not look into.
var orcaSkipDirs = map[string]bool{".git": true, hiveDirName: true, legacyDirName: true, "node_modules": true, "vendor": true}

// maxRefFileBytes is the largest file orcaReferences reads.
const maxRefFileBytes = 1 << 20

// orcaReferences lists, relative to root, every AGENTS.md, CLAUDE.md and
// skill file (a .md file below a directory named skills) that mentions .orca,
// child repos of a meta-workspace included.
func orcaReferences(root string) []string {
	var refs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && orcaSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		inSkills := strings.HasPrefix(rel, "skills/") || strings.Contains(rel, "/skills/")
		agentFile := d.Name() == "AGENTS.md" || d.Name() == "CLAUDE.md"
		if !agentFile && (!inSkills || !strings.HasSuffix(d.Name(), ".md")) {
			return nil
		}
		if fi, err := d.Info(); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxRefFileBytes {
			return nil
		}
		if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), legacyDirName) {
			refs = append(refs, rel)
		}
		return nil
	})
	sort.Strings(refs)
	return refs
}
