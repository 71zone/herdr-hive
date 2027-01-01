package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const aliasFixture = `version: 1
project: p
repo: REPO
queen: {harness: omp}
bees:
  a: &d
    harness: omp
    model: m1
    budget: &bud {cells_per_day: 2, minutes_per_day: 60}
  b: *d
  c:
    harness: omp
    budget: *bud
  m:
    <<: *d
guards:
  allow: &globs [a.go]
  secret_allow: *globs
`

func writeAliasFixture(t *testing.T) (string, cio, *strings.Builder) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("HIVE_CONFIG", "")
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte(strings.ReplaceAll(aliasFixture, "REPO", dir)), 0o644)
	var out strings.Builder
	return path, cio{h: newFake(), out: &out, err: &out}, &out
}

func loadCfg(t *testing.T, path string) *Config {
	t.Helper()
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestConfigSetWholeSectionKeepsListsAndRefusesNull(t *testing.T) {
	path, x, _ := writeAliasFixture(t)
	for _, args := range [][]string{
		{"set", "guards", `{deny: [hive.yaml, ".husky/**"], allow: [a.go, b.go], queen_watch: {automation_prefixes: ["[ci, x]"]}, secrets: True}`},
		{"set", "combs", `{setup: [make a, make b]}`},
		{"set", "quota", `{omp: [one, two]}`},
	} {
		if err := x.config(append(args, "-c", path)); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
	}
	cfg := loadCfg(t, path)
	for name, got := range map[string][2][]string{
		"deny":     {cfg.Guards.Deny, {"hive.yaml", ".husky/**"}},
		"allow":    {cfg.Guards.Allow, {"a.go", "b.go"}},
		"prefixes": {cfg.Guards.QueenWatch.AutomationPrefixes, {"[ci, x]"}},
		"setup":    {cfg.Combs.Setup, {"make a", "make b"}},
		"quota":    {cfg.Quota["omp"], {"one", "two"}},
	} {
		if !reflect.DeepEqual(got[0], got[1]) {
			t.Errorf("%s = %q, want %q", name, got[0], got[1])
		}
	}
	before := readFile(t, path)
	for _, args := range [][]string{
		{"set", "guards", `{verify: null}`},
		{"set", "guards", `{deny: [hive.yaml, ~]}`},
		{"set", "guards.deny", `[hive.yaml, ~]`},
		{"set", "guards.deny", `[hive.yaml, [nested]]`},
		{"set", "guards", `{verify: [a, b]}`},
		{"set", "guards", `{stall_min: 1, stall_min: 2}`},
		{"set", "combs", `{setup: {a: b}}`},
	} {
		if err := x.config(append(args, "-c", path)); err == nil {
			t.Errorf("%q: accepted:\n%s", args, readFile(t, path))
		}
	}
	if after := readFile(t, path); after != before {
		t.Fatalf("a refused set changed hive.yaml:\n%s", after)
	}
}

func TestConfigEditKeepsSymlinkedHiveYAML(t *testing.T) {
	path, x, _ := writeAliasFixture(t)
	link := filepath.Join(t.TempDir(), "hive.yaml")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"set", "guards.stall_min", "7", "-c", link}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("hive.yaml is no longer a symlink: %v %v", fi, err)
	}
	if n := loadCfg(t, path).Guards.StallMin; n == nil || *n != 7 {
		t.Fatalf("the link target was not edited:\n%s", readFile(t, path))
	}
	noTempFiles(t, path)
	noTempFiles(t, link)
}

func TestConfigReadsFollowAliasesAndMergeKeys(t *testing.T) {
	path, x, out := writeAliasFixture(t)
	for key, want := range map[string]string{
		"bees.b.model":                  "m1",
		"bees.c.budget.minutes_per_day": "60",
		"bees.m.model":                  "m1",
		"guards.secret_allow.0":         "a.go",
	} {
		out.Reset()
		if err := x.config([]string{"get", key, "-c", path}); err != nil || out.String() != want+"\n" {
			t.Errorf("get %s = %q, %v; want %s", key, out.String(), err, want)
		}
	}
	out.Reset()
	if err := x.config([]string{"list", "-c", path}); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"bees.b.model = m1\n", "bees.c.budget.cells_per_day = 2\n", "bees.m.budget.minutes_per_day = 60\n", "guards.secret_allow = [a.go]\n"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("list lacks %q:\n%s", line, out.String())
		}
	}
}

func TestEditingThroughAnAliasChangesOnlyThatPlaceAndKeepsItsKeys(t *testing.T) {
	path, x, _ := writeAliasFixture(t)
	bee := func(args ...string) {
		t.Helper()
		if err := x.bee(append(args, "-c", path)); err != nil {
			t.Fatalf("%q: %v\n%s", args, err, readFile(t, path))
		}
	}
	config := func(args ...string) {
		t.Helper()
		if err := x.config(append(args, "-c", path)); err != nil {
			t.Fatalf("%q: %v\n%s", args, err, readFile(t, path))
		}
	}
	bee("set", "c", "budget.cells_per_day=5")    // an aliased section
	bee("set", "m", "budget.cells_per_day=7")    // a section from a merge key
	config("unset", "bees.b.model")              // a key of an aliased bee
	config("add", "guards.secret_allow", "b.go") // an aliased list

	cfg := loadCfg(t, path)
	budget := func(name string) [2]int {
		b := cfg.Bees[name].Budget
		return [2]int{b.CellsPerDay, b.MinutesPerDay}
	}
	for name, want := range map[string][2]int{"a": {2, 60}, "b": {2, 60}, "c": {5, 60}, "m": {7, 60}} {
		if got := budget(name); got != want {
			t.Errorf("%s budget = %v, want %v", name, got, want)
		}
	}
	if cfg.Bees["a"].Model != "m1" || cfg.Bees["b"].Model != "" || cfg.Bees["m"].Model != "m1" {
		t.Errorf("models a=%q b=%q m=%q", cfg.Bees["a"].Model, cfg.Bees["b"].Model, cfg.Bees["m"].Model)
	}
	if !reflect.DeepEqual(cfg.Guards.Allow, []string{"a.go"}) || !reflect.DeepEqual(cfg.Guards.SecretAllow, []string{"a.go", "b.go"}) {
		t.Errorf("allow=%q secret_allow=%q", cfg.Guards.Allow, cfg.Guards.SecretAllow)
	}

	// A merged key is gone after unset, and the others stay.
	config("unset", "bees.m.model")
	if m := loadCfg(t, path).Bees["m"]; m.Model != "" || m.Harness != "omp" {
		t.Errorf("m after unset: model %q harness %q\n%s", m.Model, m.Harness, readFile(t, path))
	}
}

func TestConfigRefusesAnAnchorThatHoldsItself(t *testing.T) {
	path, x, _ := writeAliasFixture(t)
	mustWriteFile(t, path, []byte("version: 1\nbees: &x\n  a: *x\n"), 0o644)
	for _, args := range [][]string{{"get", "bees.a.model"}, {"set", "bees.a.model", "m"}} {
		if err := x.config(append(args, "-c", path)); err == nil || !strings.Contains(err.Error(), "contains itself") {
			t.Errorf("%q: %v", args, err)
		}
	}
}
