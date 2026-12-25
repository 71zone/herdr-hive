package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// runHive runs the hive CLI (main) in a child process that has only env, a
// PATH without herdr, and the test's git config.
func runHive(t *testing.T, dir string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append([]string{
		"HIVE_TEST_RUN_MAIN=1", "HIVE_NO_UPDATE_CHECK=1", "PATH=/usr/bin:/bin", "HOME=" + dir,
		"HERDR_BIN_PATH=" + filepath.Join(dir, "no-herdr"),
		"GIT_CONFIG_GLOBAL=" + os.Getenv("GIT_CONFIG_GLOBAL"), "GIT_CONFIG_NOSYSTEM=1",
	}, env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// guardHive writes a hive.yaml (guards.bee_commands: mode, unset when "") with
// an empty state and returns its path and the environment hive gives bee dev.
func guardHive(t *testing.T, mode string) (path string, env []string) {
	t.Helper()
	dir := t.TempDir()
	path = filepath.Join(dir, "hive.yaml")
	yaml := "version: 1\nproject: p\nrepo: " + dir + "\nqueen: {harness: omp}\nbees:\n  dev: {harness: omp}\n  other: {harness: omp}\n"
	if mode != "" {
		yaml += "guards: {bee_commands: " + mode + "}\n"
	}
	mustWriteFile(t, path, []byte(yaml), 0o644)
	t.Setenv("HIVE_STATE_DIR", filepath.Join(dir, "state"))
	if err := Mutate("p", path, true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, kv := range hiveEnv(path, hiveDirOf(dir), "dev") {
		if !strings.HasPrefix(kv, "PATH=") {
			env = append(env, kv)
		}
	}
	return path, env
}

func cellCount(t *testing.T) int {
	t.Helper()
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	return len(st.Cells)
}

var addArgs = []string{"cell", "add", "x", "--to", "other", "--text", "y"}

func TestBeeSessionRefusesCellAdd(t *testing.T) {
	path, env := guardHive(t, "")
	out, errOut, code := runHive(t, filepath.Dir(path), env, addArgs...)
	want := `hive cell add: this command is for the queen (you are bee dev); send the queen a note with: hive signal send "text"` + "\n"
	if code != 1 || errOut != want || out != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit 1 and %q", code, out, errOut, want)
	}
	if n := cellCount(t); n != 0 {
		t.Fatalf("the refused command added %d cells", n)
	}
}

func TestBeeCommandsAllowAndQueenAreNotRefused(t *testing.T) {
	path, env := guardHive(t, "allow")
	if _, errOut, code := runHive(t, filepath.Dir(path), env, addArgs...); code != 0 || cellCount(t) != 1 {
		t.Fatalf("allow mode: exit %d, %d cells: %s", code, cellCount(t), errOut)
	}
	path, env = guardHive(t, "deny")
	env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "HIVE_ROLE=") })
	if _, errOut, code := runHive(t, filepath.Dir(path), env, addArgs...); code != 0 || cellCount(t) != 1 {
		t.Fatalf("queen: exit %d, %d cells: %s", code, cellCount(t), errOut)
	}
}

func TestBeeSessionSendsSignalAndLog(t *testing.T) {
	path, env := guardHive(t, "")
	dir := filepath.Dir(path)
	for _, args := range [][]string{{"signal", "send", "need", "help"}, {"log", "add", "--", "--fix", "done"}, {"cell", "list"}} {
		if _, errOut, code := runHive(t, dir, env, args...); code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errOut)
		}
	}
	if got, _ := filepath.Glob(filepath.Join(dir, ".hive", "signals", "*-dev.md")); len(got) != 1 {
		t.Fatalf("signals of dev: %v", got)
	}
}

// The incident of issue 71: a bee's commands pointed at another project. Only
// the hive that started the bee can allow them.
func TestBeeGuardIgnoresTheConfigTheCommandNames(t *testing.T) {
	other, _ := guardHive(t, "allow")
	path, env := guardHive(t, "")
	dir := filepath.Dir(path)
	for name, c := range map[string]struct{ env, args []string }{
		"HIVE_CONFIG": {append(slices.Clone(env), "HIVE_CONFIG="+other), addArgs},
		"--config":    {env, append(slices.Clone(addArgs), "-c", other)},
	} {
		if _, errOut, code := runHive(t, dir, c.env, c.args...); code != 1 || !strings.Contains(errOut, "this command is for the queen") {
			t.Errorf("%s: exit %d: %s", name, code, errOut)
		}
	}
	allow, env := guardHive(t, "allow")
	mustWriteFile(t, allow, []byte("guards: {bee_commands: allow\n"), 0o644)
	if _, errOut, code := runHive(t, dir, env, addArgs...); code != 1 || !strings.Contains(errOut, "this command is for the queen") {
		t.Errorf("broken hive.yaml: exit %d: %s", code, errOut)
	}
}

func TestBeeSessionHelpAndDryRunOnlyPrint(t *testing.T) {
	path, env := guardHive(t, "")
	dir, before := filepath.Dir(path), readFile(t, path)
	out, errOut, code := runHive(t, dir, env, "cell", "add", "x", "--to", "other", "--help")
	if code != 0 || !strings.HasPrefix(out, "Usage: hive cell") {
		t.Fatalf("--help: exit %d, %q, %q", code, out, errOut)
	}
	out, errOut, code = runHive(t, dir, env, "config", "set", "guards.stall_min", "3", "--dry-run")
	if code != 0 || !strings.Contains(out, "stall_min: 3") {
		t.Fatalf("--dry-run: exit %d, %q, %q", code, out, errOut)
	}
	if after := readFile(t, path); after != before {
		t.Fatalf("hive.yaml changed:\n%s", after)
	}
}

func TestRefuseBeeCommandLines(t *testing.T) {
	t.Setenv("HIVE_ROLE", "bee")
	t.Setenv("HIVE_BEE", "dev")
	for line, refused := range map[string]bool{
		"up": true, "keeper": true, "comb gc": true, "comb list": false,
		"bee rename a b": true, "bee rename a b --dry-run": false,
		"bee list": false, "config get guards.stall_min": false,
		"config answer rm a": true, "config answer list": false,
		"forage on": true, "forage status": false, "forage -c f status": true,
		"doctor": false, "doctor --json": false, "doctor --fix": true, "doctor --fix=true": true,
		"harvest": true, "harvest --since all --peek": false, "update": true, "update --check": false,
		"eval": false, "eval --case done": false, "eval grade --self-check": false,
		"eval real --bee-harness omp --yes": true, "eval real --bee-harness omp --dry-run": false,
		"tell --queens --dry-run hi": false, "tell --queens hi": true,
		// --dry-run that the command would not read as its flag
		"tell dev -- --dry-run":                        true,
		"bee add a --harness omp --model --dry-run":    true,
		"bee add a --harness omp --comb --dry-run":     false,
		"bee rm a --dry-run --dry-run=false":           true,
		"config answer add --match x --text --dry-run": true,
		"bee add a --harness omp --model=m -dry-run":   false,
		"nosuch": false, "cell nosuch": false, "cell": false, // dispatch reports these
	} {
		if got := refuseBee(strings.Fields(line)); (got != "") != refused {
			t.Errorf("hive %s: refused = %v (%q), want %v", line, got != "", got, refused)
		}
	}
	t.Setenv("HIVE_ROLE", "")
	if got := refuseBee([]string{"up"}); got != "" {
		t.Errorf("queen refused: %s", got)
	}
}

// A command without a decision would be open to bees by accident.
func TestEveryCommandHasABeeDecision(t *testing.T) {
	body, _, _ := strings.Cut(usage, "\nFlags:\n")
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if !strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "   ") {
			continue
		}
		n++
		if _, _, _, ok := beeCommand(strings.Fields(l)); !ok {
			t.Errorf("no entry in beeCommands for %q", l)
		}
	}
	if n < 50 {
		t.Fatalf("only %d commands found in the usage text", n)
	}
}

func TestBeeTabsCarryTheRoleAndTheQueenTabDoesNot(t *testing.T) {
	startRetryDelay = 0
	cfg := testCfg(t)
	agyEnv(t, `{}`)
	st := newState("p")
	st.ConfigPath = "/x/hive.yaml"
	f := newFake()
	role := func() bool {
		return slices.Contains(f.tabEnv, "HIVE_ROLE=bee") && slices.Contains(f.tabEnv, "HIVE_BEE_CONFIG=/x/hive.yaml")
	}
	for _, bee := range []string{"dev", "rev"} { // dev has a comb
		if _, _, err := Spawn(f, cfg, st, bee); err != nil {
			t.Fatal(err)
		}
		if !role() || !slices.Contains(f.tabEnv, "HIVE_BEE="+bee) {
			t.Fatalf("%s: %v", bee, f.tabEnv)
		}
	}
	f.tabEnv = nil
	if err := restartBee(f, cfg, st, st.Bees["rev"]); err != nil || !role() {
		t.Fatalf("after a restart: %v, %v", err, f.tabEnv)
	}
	if _, _, err := Spawn(f, cfg, st, "queen"); err != nil {
		t.Fatal(err)
	}
	for _, kv := range f.tabEnv {
		if strings.HasPrefix(kv, "HIVE_ROLE=") || strings.HasPrefix(kv, "HIVE_BEE_CONFIG=") {
			t.Fatalf("queen tab has %s", kv)
		}
	}
}

func TestDaemonDropsTheBeeIdentity(t *testing.T) {
	t.Setenv("HIVE_ROLE", "bee")
	t.Setenv("HIVE_BEE", "dev")
	t.Setenv("HIVE_BEE_CONFIG", "/x/hive.yaml")
	dir := t.TempDir()
	fifo := filepath.Join(dir, "out")
	if err := exec.Command("mkfifo", fifo).Run(); err != nil {
		t.Fatal(err)
	}
	if err := (realHost{}).Daemon([]string{"/bin/sh", "-c", `env > "$OUT"`}, []string{"OUT=" + fifo}, filepath.Join(dir, "log")); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, fifo) // blocks until the daemon has written and closed it
	if !strings.Contains(got, "OUT="+fifo) {
		t.Fatalf("daemon environment not read: %q", got)
	}
	for _, name := range []string{"HIVE_ROLE=", "HIVE_BEE=", "HIVE_BEE_CONFIG="} {
		if strings.Contains(got, name) {
			t.Errorf("the keeper inherits %s", name)
		}
	}
}
