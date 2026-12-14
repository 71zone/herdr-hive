package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const editFixture = `# yaml-language-server: $schema=https://example.invalid/hive.schema.json
version: 1
project: p
repo: REPO
# repos: [auto]   # a meta-workspace

queen:
  harness: omp

bees:
  dev:
    harness: omp   # the main bee
    comb: true
    reserve: spare
  spare:
    harness: omp
    dormant: true
  old:
    harness: agy

guards:
  # minutes
  stall_min: 5
  deny: [hive.yaml]
`

// configFixture writes editFixture to a temp hive.yaml with its own state dir
// and returns the path and a cio on a fake host that records output.
func configFixture(t *testing.T) (string, *fakeHost, cio, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("HIVE_CONFIG", "")
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte(strings.ReplaceAll(editFixture, "REPO", dir)), 0o644)
	f := newFake()
	var out, errOut bytes.Buffer
	return path, f, cio{h: f, out: &out, err: &errOut}, &out, &errOut
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noTempFiles fails when a staged temp file is left next to hive.yaml.
func noTempFiles(t *testing.T, path string) {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestConfigSetKeepsCommentsAndBlankLinesAndPrintsDiff(t *testing.T) {
	path, _, x, out, _ := configFixture(t)
	before := readFile(t, path)
	if err := x.config([]string{"set", "guards.stall_min", "7", "-c", path}); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, path)
	want := strings.Replace(before, "stall_min: 5", "stall_min: 7", 1)
	if got != want {
		t.Fatalf("hive.yaml changed more than the key:\n%s", got)
	}
	if !strings.Contains(out.String(), "-  stall_min: 5\n+  stall_min: 7\n") || !strings.Contains(out.String(), "updated "+path) {
		t.Fatalf("diff not printed:\n%s", out)
	}
	// A new key goes to the end of its section; comments and blank lines stay.
	if err := x.bee([]string{"set", "spare", "model=m1", "-c", path}); err != nil {
		t.Fatal(err)
	}
	got = readFile(t, path)
	for _, keep := range []string{"# repos: [auto]   # a meta-workspace\n\nqueen:", "harness: omp   # the main bee", "    dormant: true\n    model: m1\n  old:", "\n\nguards:\n  # minutes\n"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("lost %q:\n%s", keep, got)
		}
	}
	noTempFiles(t, path)
}

// hive adopt writes hive.yaml with yaml.v3's 4-space indent; an edit keeps it.
func TestConfigEditKeepsFourSpaceIndent(t *testing.T) {
	f, _, o := adoptFixture(t)
	path, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	x := cio{h: f, out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	if err := x.bee([]string{"add", "dev", "--harness", "omp", "--arg", "--x", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !strings.Contains(got, "bees:\n    dev:\n        harness: omp\n        args:\n            - --x\n") || !strings.Contains(got, "queen:\n    harness: omp\n") {
		t.Fatalf("indent changed:\n%s", got)
	}
}

func TestConfigRejectedEditLeavesFileByteIdentical(t *testing.T) {
	path, _, x, _, _ := configFixture(t)
	before := readFile(t, path)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "stal_min", "3"}, `did you mean "guards.stall_min"`},
		{[]string{"set", "guards.quiet", "3"}, `did you mean "guards.quiet_s"`},
		{[]string{"set", "bees.dev.modle", "m"}, `did you mean "bees.dev.model"`},
		{[]string{"set", "guards.stall_min", "soon"}, "whole number"},
		{[]string{"set", "version", "2"}, "must be 1"},
		{[]string{"set", "bees.dev.reserve", "ghost"}, `unknown bee "ghost"`},
		{[]string{"set", "guards.commit_format", "("}, "bad regex"},
		{[]string{"set", "guards", "x"}, "is a section"},
		{[]string{"add", "guards.deny", "hive.yaml"}, "already in guards.deny"},
		{[]string{"remove", "repos", "auto"}, `"auto" is not in repos`},
		{[]string{"add", "guards.stall_min", "1"}, "not a list"},
		{[]string{"set", "guards.auto_answers", "x"}, "hive config answer"},
	} {
		err := x.config(append(tc.args, "-c", path))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "dev", "modle=m"}, `did you mean "model"`},
		{[]string{"set", "old", "thinking=high"}, "agy has no --thinking flag"},
		{[]string{"set", "dev", "context=sometimes"}, "must be one of keep, compact, reset"},
		{[]string{"set", "ghost", "model=m"}, `no bee "ghost"`},
		{[]string{"set", "dev", "model"}, "not KEY=VALUE"},
		{[]string{"set", "dev", "model", "m2"}, "write it as model=m2"},
		{[]string{"set", "dev", "model"}, "write it as model=VALUE"},
		{[]string{"rm", "queen"}, "cannot be removed"},
	} {
		err := x.bee(append(tc.args, "-c", path))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("bee %v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	if got := readFile(t, path); got != before {
		t.Fatalf("a rejected edit changed hive.yaml:\n%s", got)
	}
	noTempFiles(t, path)
}

func TestConfigDryRunWritesNothing(t *testing.T) {
	path, _, x, out, _ := configFixture(t)
	before := readFile(t, path)
	if err := x.config([]string{"set", "guards.verify", "go test ./...", "--dry-run", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.bee([]string{"rm", "old", "--dry-run", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != before {
		t.Fatalf("dry run changed hive.yaml:\n%s", got)
	}
	if !strings.Contains(out.String(), "+  verify: go test ./...") || !strings.Contains(out.String(), "-  old:") || strings.Count(out.String(), "dry run: ") != 2 {
		t.Fatalf("dry run output:\n%s", out)
	}
	noTempFiles(t, path)
}

func TestConfigListKeysAndDefaults(t *testing.T) {
	path, _, x, out, errOut := configFixture(t)
	// guards.deny starts from its default list when it is not set.
	if err := x.config([]string{"unset", "guards.deny", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"add", "guards.deny", "*.env", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := append(append([]string{}, defaultGuardDeny...), "*.env"); !slices.Equal(cfg.Guards.Deny, want) {
		t.Fatalf("deny = %v, want %v", cfg.Guards.Deny, want)
	}
	// "--" lets a value start with "-".
	if err := x.config([]string{"set", "-c", path, "bees.dev.args", "--", "--tools,read"}); err != nil {
		t.Fatal(err)
	}
	// Removing the last deny entry keeps deny: [] (deny off), not the default.
	for _, d := range append(append([]string{}, defaultGuardDeny...), "*.env") {
		if err := x.config([]string{"remove", "guards.deny", d, "-c", path}); err != nil {
			t.Fatal(err)
		}
	}
	if cfg, err := LoadConfig(path); err != nil || len(cfg.Guards.Deny) != 0 || cfg.Guards.Deny == nil || strings.Join(cfg.Bees["dev"].Args, " ") != "--tools read" {
		t.Fatalf("deny %#v args %v err %v", cfg.Guards.Deny, cfg.Bees["dev"].Args, err)
	}
	// Removing every entry of a list without a default removes the key.
	if err := x.config([]string{"add", "repos", "auto", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"remove", "repos", "auto", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, path), "\nrepos:") {
		t.Fatalf("empty repos left:\n%s", readFile(t, path))
	}
	out.Reset()
	if err := x.config([]string{"get", "guards.cell_timeout_min", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if out.String() != "30\n" || !strings.Contains(errOut.String(), "default") {
		t.Fatalf("get default: %q / %q", out, errOut)
	}
	out.Reset()
	if err := x.config([]string{"get", "bees.dev.reserve", "--json", "-c", path}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got["value"] != "spare" || got["default"] != false {
		t.Fatalf("get --json: %s (%v)", out, err)
	}
	if err := x.config([]string{"get", "workspace", "-c", path}); err == nil || !strings.Contains(err.Error(), "no default") {
		t.Fatalf("get unset key: %v", err)
	}
	out.Reset()
	if err := x.config([]string{"list", "-c", path}); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"bees.dev.reserve = spare\n", "guards.stall_min = 5\n", "queen.harness = omp\n"} {
		if !strings.Contains(out.String(), line) {
			t.Fatalf("list lacks %q:\n%s", line, out)
		}
	}
}

func TestConfigAnswerAddListRm(t *testing.T) {
	path, _, x, out, _ := configFixture(t)
	if err := x.config([]string{"answer", "add", "--match", `(?i)continue\?`, "--keys", "Down,Enter", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"answer", "add", "--match", "(?i)which", "--text", "After", "--harness", "omp", "--max-per-cell", "1", "--name", "pick", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.config([]string{"answer", "add", "--match", "(", "--text", "x", "-c", path}); err == nil || !strings.Contains(err.Error(), "bad regex") {
		t.Fatalf("bad regex accepted: %v", err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg.Guards.AutoAnswers
	if len(rules) != 2 || rules[0].Name != "answer-1" || !slices.Equal(rules[0].Keys, []string{"Down", "Enter"}) || rules[1].Name != "pick" || rules[1].MaxPerCellOrDefault() != 1 {
		t.Fatalf("rules %+v", rules)
	}
	out.Reset()
	if err := x.config([]string{"answer", "list", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keys: Down,Enter") || !strings.Contains(out.String(), "text: After") {
		t.Fatalf("list:\n%s", out)
	}
	if err := x.config([]string{"answer", "rm", "pik", "-c", path}); err == nil || !strings.Contains(err.Error(), `did you mean "pick"`) {
		t.Fatalf("rm typo: %v", err)
	}
	for _, id := range []string{"pick", "answer-1"} {
		if err := x.config([]string{"answer", "rm", id, "-c", path}); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(readFile(t, path), "auto_answers") {
		t.Fatalf("auto_answers left:\n%s", readFile(t, path))
	}
}

func TestBeeSetThinkingArgsAndDriftNote(t *testing.T) {
	path, f, x, _, errOut := configFixture(t)
	if err := x.bee([]string{"set", "dev", "args=[--tools, read]", "thinking=high", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if err := x.bee([]string{"set", "dev", "thinking=low", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cfg.Bees["dev"].Args, " "); got != "--tools read --thinking low" {
		t.Fatalf("args %q", got)
	}
	if err := x.bee([]string{"set", "dev", "reserve=", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := LoadConfig(path); cfg.Bees["dev"].Reserve != "" {
		t.Fatal("reserve= did not remove the key")
	}
	// A live bee started on another model gets the drift note of bee add.
	if err := Mutate("p", path, true, func(st *State) error {
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Tab: "w1:t3", Launch: &BeeLaunch{Model: "old-model"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-dev"] = "idle"
	if err := x.bee([]string{"set", "dev", "model=new-model", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errOut.String(), "hive reset dev") || !strings.Contains(errOut.String(), "new-model") {
		t.Fatalf("no drift note: %q", errOut)
	}
}

func TestBeeSetBudget(t *testing.T) {
	path, _, x, _, _ := configFixture(t)
	if err := x.bee([]string{"set", "dev", "budget={cells_per_day: 5, minutes_per_day: 120}", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadConfig(path); err != nil || *cfg.Bees["dev"].Budget != (Budget{CellsPerDay: 5, MinutesPerDay: 120}) {
		t.Fatalf("budget %+v err=%v", cfg.Bees["dev"].Budget, err)
	}
	if err := x.bee([]string{"set", "dev", "budget.cells_per_day=8", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := LoadConfig(path); *cfg.Bees["dev"].Budget != (Budget{CellsPerDay: 8, MinutesPerDay: 120}) {
		t.Fatalf("one key: %+v", cfg.Bees["dev"].Budget)
	}
	before := readFile(t, path)
	for args, want := range map[string]string{
		"budget={cells_per_week: 1}": `unknown key "cells_per_week"`,
		"budget.cells_per_day=-2":    "must be >= 0",
		"budget={cells_per_day: x}":  "must be a whole number",
	} {
		if err := x.bee([]string{"set", "dev", args, "-c", path}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", args, want, err)
		}
	}
	if readFile(t, path) != before {
		t.Fatal("a refused budget changed hive.yaml")
	}
	if err := x.bee([]string{"set", "dev", "budget=", "-c", path}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := LoadConfig(path); cfg.Bees["dev"].Budget != nil {
		t.Fatal("budget= did not remove the budget")
	}
}

func TestBeeRmRefusesThenRemovesAndClosesPane(t *testing.T) {
	path, f, x, out, errOut := configFixture(t)
	before := readFile(t, path)
	err := x.bee([]string{"rm", "spare", "-c", path})
	if err == nil || !strings.Contains(err.Error(), "reserve of dev") || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("reserve not refused: %v", err)
	}
	if err := Mutate("p", path, true, func(st *State) error {
		st.Bees["old"] = &Bee{Bee: "old", Agent: "p-old", Tab: "w1:t7"}
		st.Cells = []*Cell{{ID: 1, Title: "run", Bee: "old", Status: CellRunning}, {ID: 2, Title: "next", Bee: "old", Status: CellTodo}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-old"] = "working"
	if err := x.bee([]string{"rm", "old", "-c", path}); err == nil || !strings.Contains(err.Error(), "is working") {
		t.Fatalf("working bee not refused: %v", err)
	}
	f.status["p-old"] = "idle"
	if err := x.bee([]string{"rm", "old", "-c", path}); err == nil || !strings.Contains(err.Error(), "running cell #1") {
		t.Fatalf("running cell not refused: %v", err)
	}
	if got := readFile(t, path); got != before || len(f.closed) != 0 {
		t.Fatalf("a refused rm changed something: closed %v\n%s", f.closed, got)
	}
	if err := Mutate("p", path, false, func(st *State) error { st.Cells[0].Status = CellDone; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := x.bee([]string{"rm", "old", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Bees["old"]; ok || st.Bees["old"] != nil || !slices.Equal(f.closed, []string{"w1:t7"}) {
		t.Fatalf("old not removed: bees %v state %v closed %v", cfg.Bees, st.Bees, f.closed)
	}
	if !strings.Contains(errOut.String(), "#2 (todo)") {
		t.Fatalf("no warning about the open cell: %q", errOut)
	}
	out.Reset()
	if err := x.bee([]string{"rm", "spare", "--force", "-c", path}); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Bees["spare"]; ok || cfg.Bees["dev"].Reserve != "" || !strings.Contains(out.String(), "cleared reserve of dev") {
		t.Fatalf("--force: bees %+v\n%s", cfg.Bees, out)
	}
}

func TestBeeListShowsSpecAndState(t *testing.T) {
	path, f, x, out, _ := configFixture(t)
	if err := Mutate("p", path, true, func(st *State) error {
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-dev"] = "working"
	if err := x.bee([]string{"list", "--json", "-c", path}); err != nil {
		t.Fatal(err)
	}
	var rows []beeRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || rows[0].Name != "queen" || rows[1].Name != "dev" || rows[1].State != "working" || !rows[1].Comb || rows[1].Reserve != "spare" || rows[3].Name != "spare" || !rows[3].Dormant || rows[3].State != "down" {
		t.Fatalf("rows %+v", rows)
	}
}
