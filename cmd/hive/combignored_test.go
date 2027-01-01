package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ignoreComb is a comb of a workspace with one child repo. Both repos ignore
// .env, cache/, deps/ and node_modules/; main has an .env in each, and
// combs.setup copies it and fills deps/ and node_modules/.
func ignoreComb(t *testing.T) (root, comb, branch string, cfg *Config, subs []string) {
	t.Helper()
	root = ownRepo(t)
	mustWriteFile(t, filepath.Join(root, ".gitignore"), []byte(".env\ncache/\ndeps/\nnode_modules/\n/kid/\n"), 0o644)
	gitIn(t, root, "add", ".gitignore")
	gitIn(t, root, "commit", "-q", "-m", "chore: ignore")
	initCommitted(t, filepath.Join(root, "kid"), map[string]string{".gitignore": ".env\ncache/\ndeps/\nnode_modules/\n"})
	for _, dir := range []string{root, filepath.Join(root, "kid")} {
		mustWriteFile(t, filepath.Join(dir, ".env"), []byte("KEY=1\n"), 0o600)
	}
	cfg = &Config{Repo: root, Repos: []string{"auto"}, Combs: Combs{Root: t.TempDir(), Base: "HEAD", Setup: Commands{
		`cp "$HIVE_MAIN_TREE/.env" .env && mkdir deps node_modules && echo dep > deps/a && echo dep > node_modules/a`,
	}}}
	comb, branch, subs, _, err := createComb(realHost{}, cfg, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	return root, comb, branch, cfg, subs
}

// Issue #86: removing a comb deletes ignored files, so it asks for --force
// when a file is there that exists nowhere else.
func TestRemoveCombKeepsIgnoredFiles(t *testing.T) {
	root, comb, branch, cfg, subs := ignoreComb(t)
	h := realHost{}
	for _, f := range []string{"cache/vectors.bin", "kid/cache/data"} {
		mustMkdirAll(t, filepath.Dir(filepath.Join(comb, f)))
		mustWriteFile(t, filepath.Join(comb, f), []byte("built\n"), 0o644)
	}

	err := removeComb(h, root, comb, subs, nil, false, branch)
	if err == nil {
		t.Fatal("removed a comb with ignored files without --force")
	}
	for _, want := range []string{"  cache/\n", "  kid/cache/\n", "--force"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	// What the comb started with and copies of main's files are not lost.
	for _, not := range []string{".env", "deps", "node_modules"} {
		if strings.Contains(err.Error(), not) {
			t.Errorf("error lists %s: %v", not, err)
		}
	}

	st := newState("p")
	var out strings.Builder
	if err := combGC(h, cfg, st, false, &out); err != nil || !strings.Contains(out.String(), "1 kept") || !strings.Contains(out.String(), "cache/") {
		t.Fatalf("gc: %v\n%s", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(comb, "cache", "vectors.bin")); err != nil {
		t.Fatalf("the cache is gone: %v", err)
	}
	if err := removeComb(h, root, comb, subs, nil, true, branch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(comb); !os.IsNotExist(err) {
		t.Fatalf("--force kept the comb: %v", err)
	}
}

// A comb that holds only what it started with and copies of main's files is
// removed as before.
func TestRemoveCombWithoutOwnIgnoredFiles(t *testing.T) {
	root, comb, branch, _, subs := ignoreComb(t)
	if err := removeComb(realHost{}, root, comb, subs, nil, false, branch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(comb); !os.IsNotExist(err) {
		t.Fatalf("comb still there: %v", err)
	}
}

// A directory the comb started with is the bee's once something in it
// changed, except a dependency directory, which is not looked into.
func TestRemoveCombKeepsNewFilesInStartDir(t *testing.T) {
	root, comb, branch, _, subs := ignoreComb(t)
	for _, f := range []string{"deps/index/vectors.bin", "node_modules/b"} {
		mustMkdirAll(t, filepath.Dir(filepath.Join(comb, f)))
		mustWriteFile(t, filepath.Join(comb, f), []byte("built\n"), 0o644)
	}
	err := removeComb(realHost{}, root, comb, subs, nil, false, branch)
	if err == nil || !strings.Contains(err.Error(), "  deps/\n") || strings.Contains(err.Error(), "node_modules") {
		t.Fatalf("want deps/ listed and not node_modules: %v", err)
	}
}

// A file the comb started with and the bee changed is the bee's.
func TestRemoveCombKeepsChangedStartFile(t *testing.T) {
	root, comb, branch, _, subs := ignoreComb(t)
	mustWriteFile(t, filepath.Join(comb, "kid", ".env"), []byte("KEY=1\nTOKEN=new\n"), 0o600)
	err := removeComb(realHost{}, root, comb, subs, nil, false, branch)
	if err == nil || !strings.Contains(err.Error(), "  kid/.env\n") {
		t.Fatalf("changed .env not listed: %v", err)
	}
}
