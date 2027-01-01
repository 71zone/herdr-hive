package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ensureHiveDir appends .hive/ to .gitignore once, keeps a missing final
// newline intact, and excludes /.hive in the repo's git dir once.
func TestEnsureHiveDirIsIdempotent(t *testing.T) {
	repo := initTempGitRepo(t)
	mustWriteFile(t, filepath.Join(repo, ".gitignore"), []byte("node_modules"), 0o644)
	runGit(t, repo, "add", ".gitignore")
	runGit(t, repo, "commit", "-m", "ignore")
	for i, want := range []bool{true, false} {
		added, err := ensureHiveDir(repo, true)
		if err != nil || added != want {
			t.Fatalf("run %d: added=%v err=%v, want added=%v", i+1, added, err, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(repo, ".gitignore")); string(b) != "node_modules\n.hive/\n" {
		t.Fatalf(".gitignore = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude")); strings.Count(string(b), "/.hive\n") != 1 {
		t.Fatalf("info/exclude = %q", b)
	}
	for _, sub := range hiveSubdirs {
		if !isDir(filepath.Join(repo, ".hive", sub)) {
			t.Fatalf(".hive/%s missing", sub)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".hive", "log.md")); !os.IsNotExist(err) {
		t.Fatalf("log.md must wait for the first hive log add: %v", err)
	}
	if out := runGit(t, repo, "status", "--porcelain"); out != "M .gitignore" {
		t.Fatalf("status %q: only the .gitignore line may show", out)
	}
	// A line the project already has in another form counts too.
	other := t.TempDir()
	mustWriteFile(t, filepath.Join(other, ".gitignore"), []byte("/.hive\n"), 0o644)
	if added, err := ensureHiveDir(other, true); err != nil || added {
		t.Fatalf("/.hive line not recognised: added=%v err=%v", added, err)
	}
}

func TestHiveLogAndSignalFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.FixedZone("x", 3600))
	line, err := hiveLogAdd(dir, "dev", "found\n  two  bugs", now)
	if err != nil || line != "- 2026-12-05T09:00:00Z dev: found two bugs" {
		t.Fatalf("line %q err %v", line, err)
	}
	if _, err := hiveLogAdd(dir, "queen", "next", now); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "log.md")); string(b) != "- 2026-12-05T09:00:00Z dev: found two bugs\n- 2026-12-05T09:00:00Z queen: next\n" {
		t.Fatalf("log.md = %q", b)
	}
	if _, err := hiveLogAdd(dir, "dev", " \n", now); err == nil {
		t.Fatal("empty log line accepted")
	}
	p1, err := signalSend(dir, "dev", "need a decision", now)
	if err != nil || filepath.Base(p1) != "20261205T090000Z-dev.md" {
		t.Fatalf("signal %q err %v", p1, err)
	}
	p2, err := signalSend(dir, "dev", "second", now)
	if err != nil || filepath.Base(p2) != "20261205T090000Z-dev-2.md" {
		t.Fatalf("second signal in the same second %q err %v", p2, err)
	}
	if b, _ := os.ReadFile(p1); string(b) != "need a decision\n" {
		t.Fatalf("signal content %q", b)
	}
}

func TestResolveSpecBareName(t *testing.T) {
	hd := filepath.Join(t.TempDir(), ".hive")
	mustMkdirAll(t, filepath.Join(hd, "specs"))
	mustWriteFile(t, filepath.Join(hd, "specs", "cache.md"), []byte("spec"), 0o644)
	if p, err := resolveSpec("cache", hd); err != nil || p != filepath.Join(hd, "specs", "cache.md") {
		t.Fatalf("bare name: %q %v", p, err)
	}
	if p, err := resolveSpec("cache.md", hd); err != nil || p != filepath.Join(hd, "specs", "cache.md") {
		t.Fatalf("bare file name: %q %v", p, err)
	}
	_, err := resolveSpec("nope", hd)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(hd, "specs", "nope.md")) {
		t.Fatalf("missing spec error %v", err)
	}
	if p, _ := resolveSpec("./x/y.md", hd); p != "./x/y.md" {
		t.Fatalf("a path stays a path: %q", p)
	}
}

// hive cell add --no-commit records .hive/reports/cell-<id>.md, cell show
// prints it, and --spec takes a bare name from .hive/specs/.
func TestCellAddReportDefaultAndSpecName(t *testing.T) {
	repo := initTempGitRepo(t)
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HIVE_CONFIG", "")
	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	mustWriteFile(t, cfgPath, []byte("version: 1\nproject: hd\nrepo: "+repo+"\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"), 0o644)
	if err := Mutate("hd", cfgPath, true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	mustMkdirAll(t, filepath.Join(repo, ".hive", "specs"))
	mustWriteFile(t, filepath.Join(repo, ".hive", "specs", "audit.md"), []byte("Read every doc.\n"), 0o644)
	out := captureStdout(t, func() {
		if err := cmdCell([]string{"add", "audit", "--to", "dev", "--no-commit", "--spec", "audit", "-c", cfgPath}); err != nil {
			t.Errorf("cell add: %v", err)
		}
	})
	want := filepath.Join(repo, ".hive", "reports", "cell-1.md")
	if !strings.Contains(out, "report: "+want) {
		t.Fatalf("cell add output %q", out)
	}
	st, err := View("hd")
	if err != nil {
		t.Fatal(err)
	}
	c := st.cell(1)
	if c.Report != want || c.Spec != "Read every doc." {
		t.Fatalf("report %q spec %q", c.Report, c.Spec)
	}
	if !isDir(filepath.Dir(want)) {
		t.Fatal("reports dir not created")
	}
	if d := cellDetails(c, nil); !strings.Contains(d, "report:     "+want) {
		t.Fatalf("cell show:\n%s", d)
	}
	if p := cellPrompt(c, nil, filepath.Join(repo, ".hive")); !strings.Contains(p, "Write your report to `"+want+"`") || !strings.Contains(p, "`$HIVE_DIR` ("+filepath.Join(repo, ".hive")+")") {
		t.Fatalf("prompt:\n%s", p)
	}
}

// The first keeper pass only records existing signals; a new one reaches the
// queen once; an old-dated one (moved in by migrate) is recorded silently.
func TestKeeperSignalNotice(t *testing.T) {
	repo := t.TempDir()
	sd := filepath.Join(repo, ".hive", "signals")
	mustMkdirAll(t, sd)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	write := func(name, text string, at time.Time) {
		p := filepath.Join(sd, name)
		mustWriteFile(t, p, []byte(text), 0o644)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("old-dev.md", "before the keeper", now.Add(-time.Hour))
	cfg := &Config{Project: "p", Repo: repo, Guards: Guards{DigestS: new(0)}}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen"}
	f := newFake()
	f.status["p-queen"] = "idle"
	if evs := Tick(f, cfg, st, now); len(evs) != 0 || len(f.prompts) != 0 {
		t.Fatalf("first pass must stay quiet: %v %v", evs, f.prompts)
	}
	write("20261205T100005Z-dev.md", "\nneed a schema decision\nmore", now.Add(5*time.Second))
	write("migrated.md", "from .orca", now.Add(-48*time.Hour))
	evs := Tick(f, cfg, st, now.Add(10*time.Second))
	if !slices.Equal(eventTypes(evs), []string{"signal"}) {
		t.Fatalf("events %v", evs)
	}
	want := "[hive] signal: 20261205T100005Z-dev.md: need a schema decision (" + filepath.Join(sd, "20261205T100005Z-dev.md") + ")"
	if got := f.promptsTo("p-queen"); !slices.Equal(got, []string{want}) {
		t.Fatalf("queen got %q, want %q", got, want)
	}
	if evs := Tick(f, cfg, st, now.Add(20*time.Second)); len(evs) != 0 {
		t.Fatalf("signal announced twice: %v", evs)
	}
	if err := os.Remove(filepath.Join(sd, "old-dev.md")); err != nil {
		t.Fatal(err)
	}
	Tick(f, cfg, st, now.Add(30*time.Second))
	if st.SignalsSeen["old-dev.md"] {
		t.Fatal("a removed signal stays in the seen set")
	}
}

func TestLegacyDirGuardDefaultsAndMessage(t *testing.T) {
	repo := t.TempDir()
	cfg := &Config{Repo: repo}
	if cfg.LegacyDirGuard() {
		t.Fatal("legacy_dir must be off before migrate")
	}
	mustMkdirAll(t, filepath.Join(repo, ".orca", "specs"))
	mustWriteFile(t, filepath.Join(repo, ".orca", "MOVED.md"), []byte("moved"), 0o644)
	if !cfg.LegacyDirGuard() {
		t.Fatal("legacy_dir must be on after migrate")
	}
	off := false
	if (&Config{Repo: repo, Guards: Guards{LegacyDir: &off}}).LegacyDirGuard() {
		t.Fatal("guards.legacy_dir: false must turn it off")
	}
	dispatched := time.Now().Add(-time.Minute)
	mustWriteFile(t, filepath.Join(repo, ".orca", "specs", "old.md"), []byte("x"), 0o644)
	if err := os.Chtimes(filepath.Join(repo, ".orca", "specs", "old.md"), dispatched.Add(-time.Hour), dispatched.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	comb := t.TempDir()
	k := &tick{cfg: cfg}
	w := &Bee{Bee: "dev", CWD: comb}
	c := &Cell{ID: 1, Dispatched: dispatched}
	if p := k.legacyDirProblem(w, c); p != "" {
		t.Fatalf("files from before the cell are not the bee's: %q", p)
	}
	mustMkdirAll(t, filepath.Join(comb, ".orca"))
	mustWriteFile(t, filepath.Join(comb, ".orca", "log.md"), []byte("x"), 0o644)
	p := k.legacyDirProblem(w, c)
	if !strings.Contains(p, "`.orca/log.md`") || !strings.Contains(p, filepath.Join(repo, ".hive")) {
		t.Fatalf("message %q", p)
	}
}

func TestMigrateOrca(t *testing.T) {
	root := t.TempDir()
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	files := map[string]string{
		".orca/log.md":                       "- old entry\n",
		".orca/specs/a.md":                   "orca spec",
		".orca/specs/b.md":                   "b",
		".orca/research/r.md":                "research",
		".orca/archive/2025/x.md":            "archived",
		".orca/signals/s.md":                 "signal",
		".orca/out/o.txt":                    "out",
		".orca/out/research/r.md":            "clash with research/r.md",
		".orca/logs/run.log":                 "log",
		".orca/state.json":                   "{}",
		".orca/notes.txt":                    "unknown",
		".hive/specs/a.md":                   "hive spec",
		"AGENTS.md":                          "Write to .orca/log.md",
		"README.md":                          "the .orca dir",
		"skills/tool/SKILL.md":               "see .orca/specs",
		"api/CLAUDE.md":                      "read .orca/research",
		"api/docs/guide.md":                  "no mention",
		"node_modules/pkg/skills/x/SKILL.md": ".orca",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		mustMkdirAll(t, filepath.Dir(p))
		mustWriteFile(t, p, []byte(body), 0o644)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	if _, err := migrateOrca(root, true, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".orca", "specs", "b.md")); err != nil {
		t.Fatalf("dry run moved a file: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".orca", "MOVED.md")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote MOVED.md")
	}
	if !strings.Contains(out.String(), "would rename .orca/specs/a.md -> .hive/specs/a.orca.md") {
		t.Fatalf("dry run output:\n%s", out.String())
	}

	out.Reset()
	plan, err := migrateOrca(root, false, &out)
	if err != nil {
		t.Fatal(err)
	}
	moved := map[string]string{
		".hive/log.md":                 "- old entry\n",
		".hive/specs/a.md":             "hive spec",
		".hive/specs/a.orca.md":        "orca spec",
		".hive/specs/b.md":             "b",
		".hive/out/research/r.md":      "research",
		".hive/out/research/r.orca.md": "clash with research/r.md",
		".hive/out/archive/2025/x.md":  "archived",
		".hive/signals/s.md":           "signal",
		".hive/out/o.txt":              "out",
		".hive/logs/run.log":           "log",
		".orca/state.json":             "{}",
		".orca/notes.txt":              "unknown",
	}
	for rel, body := range moved {
		p := filepath.Join(root, filepath.FromSlash(rel))
		b, err := os.ReadFile(p)
		if err != nil || string(b) != body {
			t.Fatalf("%s = %q, %v\n%s", rel, b, err, out.String())
		}
		if fi, _ := os.Stat(p); !fi.ModTime().Equal(old) {
			t.Fatalf("%s lost its mtime: %v", rel, fi.ModTime())
		}
	}
	for _, gone := range []string{".orca/specs", ".orca/research", ".orca/archive", ".orca/out", ".orca/logs", ".orca/signals", ".orca/log.md"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s still there: %v", gone, err)
		}
	}
	wantRefs := []string{"AGENTS.md", "api/CLAUDE.md", "skills/tool/SKILL.md"}
	if !slices.Equal(plan.Refs, wantRefs) {
		t.Fatalf("refs %v, want %v", plan.Refs, wantRefs)
	}
	refs, _ := os.ReadFile(filepath.Join(root, ".hive", "out", "orca-references.md"))
	for _, r := range wantRefs {
		if !strings.Contains(string(refs), "- "+r+"\n") {
			t.Fatalf("references file misses %s:\n%s", r, refs)
		}
	}
	for _, s := range []string{"not migrated: .orca/state.json", "left in place: .orca/notes.txt", "renamed .orca/specs/a.md -> .hive/specs/a.orca.md"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("output misses %q:\n%s", s, out.String())
		}
	}
	note, err := os.ReadFile(filepath.Join(root, ".orca", "MOVED.md"))
	if err != nil || !strings.Contains(string(note), "| `.orca/research/` | `.hive/out/research/` |") {
		t.Fatalf("MOVED.md %q %v", note, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".gitignore")); string(b) != ".hive/\n" {
		t.Fatalf(".gitignore %q", b)
	}
	if !(&Config{Repo: root}).LegacyDirGuard() {
		t.Fatal("legacy_dir guard is not on after migrate")
	}

	out.Reset()
	again, err := migrateOrca(root, false, &out)
	if err != nil || len(again.Moves) != 0 || !strings.Contains(out.String(), "nothing left to move") {
		t.Fatalf("second run: %+v %v\n%s", again, err, out.String())
	}
	note2, _ := os.ReadFile(filepath.Join(root, ".orca", "MOVED.md"))
	if !bytes.Equal(note, note2) {
		t.Fatal("MOVED.md changed on the second run")
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".gitignore")); string(b) != ".hive/\n" {
		t.Fatalf(".gitignore after second run %q", b)
	}
}

// In a meta-workspace two comb bees share the one .hive at the workspace
// root: both tabs get $HIVE_DIR, each comb links to it, a write from one comb
// is read in the other, and no comb, child repo or commit count sees it.
func TestMetaWorkspaceCombsShareHiveDir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	startRetryDelay = 0
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	mustWriteFile(t, filepath.Join(root, ".gitignore"), []byte("/api/\n"), 0o644)
	mustWriteFile(t, filepath.Join(root, "README.md"), []byte("ws"), 0o644)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "init")
	api := filepath.Join(root, "api")
	mustMkdirAll(t, api)
	gitIn(t, api, "init", "-q", "-b", "main")
	mustWriteFile(t, filepath.Join(api, "main.go"), []byte("package main\n"), 0o644)
	gitIn(t, api, "add", ".")
	gitIn(t, api, "commit", "-q", "-m", "init")
	if _, err := ensureHiveDir(root, true); err != nil { // hive adopt / hive up
		t.Fatal(err)
	}

	cfg := &Config{
		Version: 1, Project: "p-meta-hive", Repo: root, Workspace: "w1", Repos: []string{"auto"},
		Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
		Queen: BeeSpec{Harness: "omp"},
		Bees:  map[string]BeeSpec{"a": {Harness: "omp", Comb: true}, "b": {Harness: "omp", Comb: true}},
	}
	cfg.applyDefaults()
	st := newState(cfg.Project)
	bees := map[string]*Bee{}
	for _, name := range []string{"a", "b"} {
		fh := newFakeHerdrRealGit()
		w, started, err := Spawn(fh, cfg, st, name)
		if err != nil || !started {
			t.Fatalf("spawn %s: %v", name, err)
		}
		bees[name] = w
		if !slices.Contains(fh.tabEnv, "HIVE_DIR="+filepath.Join(root, ".hive")) {
			t.Fatalf("%s: no HIVE_DIR in %v", name, fh.tabEnv)
		}
		if !slices.Contains(w.Subs, "api") {
			t.Fatalf("%s: comb without the child repo: %v", name, w.Subs)
		}
	}
	shared, _ := filepath.EvalSymlinks(filepath.Join(root, ".hive"))
	for name, w := range bees {
		if got, err := filepath.EvalSymlinks(filepath.Join(w.Comb, ".hive")); err != nil || got != shared {
			t.Fatalf("%s: comb .hive -> %q (%v), want %q", name, got, err, shared)
		}
	}

	a, b := bees["a"], bees["b"]
	if _, err := hiveLogAdd(filepath.Join(a.Comb, ".hive"), "a", "found it", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := signalSend(filepath.Join(a.Comb, ".hive"), "a", "look", time.Now()); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(a.Comb, ".hive", "specs", "next.md"), []byte("spec from a"), 0o644)
	if log, _ := os.ReadFile(filepath.Join(b.Comb, ".hive", "log.md")); !strings.Contains(string(log), " a: found it") {
		t.Fatalf("b does not see a's log line: %q", log)
	}
	if p, err := resolveSpec("next", filepath.Join(b.Comb, ".hive")); err != nil {
		t.Fatalf("b cannot read a's spec: %v", err)
	} else if s, _ := os.ReadFile(p); string(s) != "spec from a" {
		t.Fatalf("spec %q", s)
	}
	for _, dir := range []string{a.Comb, b.Comb, filepath.Join(a.Comb, "api"), filepath.Join(b.Comb, "api")} {
		if out := runGit(t, dir, "status", "--porcelain"); out != "" {
			t.Fatalf("%s is not clean: %q", dir, out)
		}
	}

	// A bee that stages everything commits only its own file.
	base := runGit(t, a.Comb, "rev-parse", "HEAD")
	mustWriteFile(t, filepath.Join(a.Comb, "notes.md"), []byte("n"), 0o644)
	gitIn(t, a.Comb, "add", "-A")
	gitIn(t, a.Comb, "commit", "-q", "-m", "docs: add notes")
	h := realHost{}
	rc, err := verify(h, a.Comb, base, nil, treeDirty)
	if err != nil || rc.commits != 1 || rc.dirty {
		t.Fatalf("verify: %+v %v", rc, err)
	}
	if files, err := changedFiles(h, a.Comb, base, "HEAD"); err != nil || !slices.Equal(files, []string{"notes.md"}) {
		t.Fatalf("changed files %v %v", files, err)
	}

	// Removing a comb removes its link, not the shared dir.
	if err := removeComb(h, root, b.Comb, b.Subs, nil, false, b.Branch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".hive", "specs", "next.md")); err != nil {
		t.Fatalf("shared dir damaged by comb removal: %v", err)
	}
	_ = removeComb(h, root, a.Comb, a.Subs, nil, true, a.Branch)
}

// A tree whose only change is the hive dir (its comb link) is clean.
func TestTreeDirtyIgnoresHiveDir(t *testing.T) {
	for in, want := range map[string]bool{
		"":                      false,
		"?? .hive":              false,
		"?? .hive/\n":           false,
		"?? .hive/log.md\n M a": true,
		" M README.md":          true,
		"?? .hive-notes.md":     true,
		"?? \".hive/a b.md\"":   false,
	} {
		if got := treeDirty(in); got != want {
			t.Errorf("treeDirty(%q) = %v, want %v", in, got, want)
		}
	}
}

// A directory is not a spec: neither one in the working directory nor a topic
// directory in .hive/specs may shadow the spec file of the same name.
func TestResolveSpecSkipsDirectories(t *testing.T) {
	root := t.TempDir()
	hd := filepath.Join(root, ".hive")
	spec := filepath.Join(hd, "specs", "docs.md")
	mustMkdirAll(t, filepath.Join(root, "docs"))
	mustMkdirAll(t, filepath.Join(hd, "specs", "docs"))
	mustWriteFile(t, spec, []byte("write the docs"), 0o644)
	t.Chdir(root)
	if p, err := resolveSpec("docs", hd); err != nil || p != spec {
		t.Fatalf("resolveSpec: %q, %v; want %s", p, err, spec)
	}
}
