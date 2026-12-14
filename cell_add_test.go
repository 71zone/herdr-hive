package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// cellAddFixture is configFixture with a state file and an empty .hive/specs.
func cellAddFixture(t *testing.T) (path, repo string, x cio) {
	t.Helper()
	path, _, x, _, _ = configFixture(t)
	repo = filepath.Dir(path)
	if err := Mutate("p", path, true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	mustMkdirAll(t, filepath.Join(repo, ".hive", "specs"))
	return path, repo, x
}

func addedCell(t *testing.T, id int) *Cell {
	t.Helper()
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	c := st.cell(id)
	if c == nil {
		t.Fatalf("cell #%d not added", id)
	}
	return c
}

// --text is the spec; .hive/specs/_common.md goes before it, and cell show
// and the dispatched prompt carry the final text.
func TestCellAddTextWithCommonPreamble(t *testing.T) {
	path, repo, x := cellAddFixture(t)
	mustWriteFile(t, filepath.Join(repo, ".hive", "specs", commonSpecName), []byte("\nShared rules.\n"), 0o644)
	if err := x.cellAdd([]string{"docs", "--to", "dev", "--text", "  Fix the docs.\n", "-c", path}); err != nil {
		t.Fatal(err)
	}
	c := addedCell(t, 1)
	if want := "Shared rules.\n\nFix the docs."; c.Spec != want {
		t.Fatalf("spec %q, want %q", c.Spec, want)
	}
	if d := cellDetails(c, nil); !strings.Contains(d, "spec:\nShared rules.\n\nFix the docs.\n") {
		t.Fatalf("cell show:\n%s", d)
	}
	if p := cellPrompt(c, nil, filepath.Join(repo, ".hive")); !strings.Contains(p, "Shared rules.\n\nFix the docs.") {
		t.Fatalf("prompt:\n%s", p)
	}
	// A cell with no spec still gets the preamble; --no-preamble leaves it out.
	if err := x.cellAdd([]string{"bare", "--to", "dev", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 2); c.Spec != "Shared rules." {
		t.Fatalf("spec of a cell without spec %q", c.Spec)
	}
	if err := x.cellAdd([]string{"raw", "--to", "dev", "--text", "Only this.", "--no-preamble", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 3); c.Spec != "Only this." {
		t.Fatalf("--no-preamble spec %q", c.Spec)
	}
}

func TestCellAddTextFromStdin(t *testing.T) {
	path, _, x := cellAddFixture(t)
	x.in = strings.NewReader("line one\nline two\n")
	if err := x.cellAdd([]string{"piped", "--to", "dev", "--text", "-", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 1); c.Spec != "line one\nline two" {
		t.Fatalf("spec %q", c.Spec)
	}
	x.in = strings.NewReader(" \n")
	if err := x.cellAdd([]string{"empty", "--to", "dev", "--text", "-", "-c", path}); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty stdin spec: %v", err)
	}
}

// cells.preamble names the preamble file (relative to repo) instead of
// _common.md; a missing file is an error, not a silent empty preamble.
func TestCellAddConfiguredPreamble(t *testing.T) {
	path, repo, x := cellAddFixture(t)
	mustWriteFile(t, filepath.Join(repo, ".hive", "specs", commonSpecName), []byte("common"), 0o644)
	mustWriteFile(t, filepath.Join(repo, "rules.md"), []byte("Team rules."), 0o644)
	if err := x.config([]string{"set", "cells.preamble", "rules.md", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.cellAdd([]string{"one", "--to", "dev", "--text", "Do it.", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 1); c.Spec != "Team rules.\n\nDo it." {
		t.Fatalf("spec %q", c.Spec)
	}
	if err := x.config([]string{"set", "cells.preamble", "missing.md", "-c", path}); err != nil {
		t.Fatal(err)
	}
	err := x.cellAdd([]string{"two", "--to", "dev", "--text", "Do it.", "-c", path})
	if err == nil || !strings.Contains(err.Error(), "cells.preamble") {
		t.Fatalf("missing preamble file: %v", err)
	}
}

func TestCellAddSpecArgErrors(t *testing.T) {
	path, repo, x := cellAddFixture(t)
	mustWriteFile(t, filepath.Join(repo, ".hive", "specs", "s.md"), []byte("spec"), 0o644)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"t", "--to", "dev", "--spec", "s", "--text", "x"}, "--spec and --text"},
		{[]string{"t", "--to", "dev", "--text", " "}, "empty"},
		{[]string{"t"}, "usage: hive cell add TITLE (--to BEE | --kind KIND)"},
		{[]string{"t", "--to", "nobody"}, `--to "nobody": not a bee`},
	} {
		err := x.cellAdd(append(tc.args, "-c", path))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: got %v, want %q", tc.args, err, tc.want)
		}
	}
	if st, _ := View("p"); len(st.Cells) != 0 {
		t.Fatalf("a refused cell add added cells: %v", st.Cells)
	}
}

// --kind picks the bee from routes; --to wins; an unknown kind names the
// known ones.
func TestCellAddKindRoutes(t *testing.T) {
	path, _, x := cellAddFixture(t)
	err := x.cellAdd([]string{"t", "--kind", "research", "-c", path})
	if err == nil || !strings.Contains(err.Error(), "known kinds: none") {
		t.Fatalf("no routes: %v", err)
	}
	for _, kv := range [][2]string{{"routes.research", "spare"}, {"routes.browser", "old"}} {
		if err := x.config([]string{"set", kv[0], kv[1], "-c", path}); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.cellAdd([]string{"r", "--kind", "research", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 1); c.Bee != "spare" {
		t.Fatalf("--kind research went to %q, want spare (a dormant bee)", c.Bee)
	}
	if err := x.cellAdd([]string{"r", "--kind", "research", "--to", "dev", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if c := addedCell(t, 2); c.Bee != "dev" {
		t.Fatalf("--to must win over --kind, got %q", c.Bee)
	}
	err = x.cellAdd([]string{"r", "--kind", "brwoser", "--to", "dev", "-c", path})
	if err == nil || !strings.Contains(err.Error(), `--kind "brwoser"`) || !strings.Contains(err.Error(), "known kinds: browser, research") {
		t.Fatalf("unknown kind: %v", err)
	}
}

// Route targets must be bees; bee rm refuses a routed bee without --force
// and with it drops the route.
func TestRoutesValidationAndBeeRm(t *testing.T) {
	path, _, x := cellAddFixture(t)
	err := x.config([]string{"set", "routes.web", "ghost", "-c", path})
	if err == nil || !strings.Contains(err.Error(), `routes.web: unknown bee "ghost"`) {
		t.Fatalf("route to unknown bee: %v", err)
	}
	if err := x.config([]string{"set", "routes.Web", "dev", "-c", path}); err == nil {
		t.Fatal("a kind that is not a valid name was accepted")
	}
	if err := x.config([]string{"set", "routes.web", "old", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"check", "-c", path}); err != nil {
		t.Fatal(err)
	}
	err = x.bee([]string{"rm", "old", "-c", path})
	if err == nil || !strings.Contains(err.Error(), "route of kind web") {
		t.Fatalf("bee rm of a routed bee: %v", err)
	}
	if err := x.bee([]string{"rm", "old", "--force", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Routes) != 0 || strings.Contains(readFile(t, path), "routes") {
		t.Fatalf("route kept after bee rm --force:\n%s", readFile(t, path))
	}
}
