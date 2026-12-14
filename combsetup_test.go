package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCombSetupConfig(t *testing.T) {
	const base = "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\n"
	cases := []struct {
		name, body string
		want       Commands
		err        string
	}{
		{"absent", base, nil, ""},
		{"string", base + "combs: {setup: 'ln -s \"$HIVE_MAIN_TREE/node_modules\" .'}\n", Commands{`ln -s "$HIVE_MAIN_TREE/node_modules" .`}, ""},
		{"list", base + "combs:\n  setup:\n    - echo a\n    - echo b\n", Commands{"echo a", "echo b"}, ""},
		{"map", base + "combs: {setup: {a: b}}\n", nil, "combs.setup"},
		{"empty item", base + "combs: {setup: ['echo a', '']}\n", nil, "combs.setup: a command must not be empty"},
	}
	for _, c := range cases {
		cfg, err := load(t, c.body)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error %v, want containing %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !slices.Equal(cfg.Combs.Setup, c.want) {
			t.Errorf("%s: setup %q, want %q", c.name, cfg.Combs.Setup, c.want)
		}
	}
}

// setupRepo makes a workspace repo with a committed child repo cms that the
// workspace ignores, and an ignored node_modules in the workspace.
func setupRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	mustWriteFile(t, filepath.Join(root, ".gitignore"), []byte("/cms/\nnode_modules\nsetup.log\n"), 0o644)
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "init")
	mustMkdirAll(t, filepath.Join(root, "node_modules", "dep"))
	child := filepath.Join(root, "cms")
	mustMkdirAll(t, child)
	gitIn(t, child, "init", "-q", "-b", "main")
	mustWriteFile(t, filepath.Join(child, ".gitignore"), []byte("setup.log\n"), 0o644)
	gitIn(t, child, "add", ".")
	gitIn(t, child, "commit", "-q", "-m", "init")
	return root
}

// combs.setup runs once in each repo dir of a new comb, in order, with
// HIVE_MAIN_TREE and HIVE_COMB, so a symlink to the main checkout's
// dependencies works and leaves the comb clean.
func TestCombSetupRunsInEachRepoOfNewComb(t *testing.T) {
	root := setupRepo(t)
	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD", Setup: Commands{
		`echo "$HIVE_MAIN_TREE|$HIVE_COMB" >> setup.log`,
		`[ ! -d "$HIVE_MAIN_TREE/node_modules" ] || ln -s "$HIVE_MAIN_TREE/node_modules" node_modules`, // the Node example in docs/tech/concepts/comb.md
	}}}
	h := realHost{}
	path, branch, subs, _, err := createComb(h, cfg, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	for dir, main := range map[string]string{path: root, filepath.Join(path, "cms"): filepath.Join(root, "cms")} {
		b, err := os.ReadFile(filepath.Join(dir, "setup.log"))
		if want := main + "|" + path + "\n"; err != nil || string(b) != want {
			t.Errorf("%s: setup.log %q (%v), want %q once", dir, b, err, want)
		}
		if st, _ := h.Git(dir, "status", "--porcelain"); st != "" {
			t.Errorf("%s: comb not clean after setup: %q", dir, st)
		}
	}
	if fi, err := os.Stat(filepath.Join(path, "node_modules", "dep")); err != nil || !fi.IsDir() {
		t.Errorf("node_modules link missing in the comb: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(path, "cms", "node_modules")); !os.IsNotExist(err) {
		t.Errorf("cms has no node_modules in main, so setup must not link one: %v", err)
	}
	if err := removeComb(h, root, path, subs, nil, true, branch); err != nil {
		t.Fatal(err)
	}
}

// A failing setup command fails comb creation, shows its output, and removes
// the half-made comb and its branch.
func TestCombSetupFailureRemovesComb(t *testing.T) {
	root := setupRepo(t)
	combs := t.TempDir()
	cfg := &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: combs, Base: "HEAD", Setup: Commands{"echo ok", "echo no deps here >&2; exit 3"}}}
	h := realHost{}
	path, _, _, _, err := createComb(h, cfg, "dev", "")
	if err == nil || path != "" {
		t.Fatalf("createComb = %q, %v; want an error", path, err)
	}
	for _, want := range []string{`combs.setup "echo no deps here >&2; exit 3" failed`, "exit status 3", "the comb was removed", "no deps here"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if left, _ := os.ReadDir(combs); len(left) != 0 {
		t.Errorf("comb left behind: %v", left)
	}
	for _, repo := range []string{root, filepath.Join(root, "cms")} {
		if out, _ := h.Git(repo, "branch", "--list", "hive/*"); out != "" {
			t.Errorf("%s: comb branch left: %q", repo, out)
		}
	}
}

// hive config set writes combs.setup as one command string.
func TestConfigSetCombSetup(t *testing.T) {
	path, _, x, _, _ := configFixture(t)
	cmd := `[ ! -d "$HIVE_MAIN_TREE/node_modules" ] || ln -s "$HIVE_MAIN_TREE/node_modules" node_modules`
	if err := x.config([]string{"set", "combs.setup", cmd, "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.Combs.Setup, Commands{cmd}) {
		t.Fatalf("combs.setup %q, want %q", cfg.Combs.Setup, cmd)
	}
}
