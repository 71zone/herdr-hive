package main

import (
	"os"
	"strings"
	"testing"
)

// downHive closes every bee as hive down does and saves the state.
func downHive(t *testing.T, f *fakeHost, cfg *Config, st *State) {
	t.Helper()
	for _, name := range sortedBees(st) {
		if err := removeBee(f, cfg, st, st.Bees[name], false, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorTreatsAHiveAfterDownAsNotUp(t *testing.T) {
	f, cfg, st, env := doctorHive(t)
	cfg.Bees = map[string]BeeSpec{"rev": {Harness: "omp"}}
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
	st.Cells = []*Cell{{ID: 1, Title: "cut off", Bee: "rev", Status: CellRunning}}
	downHive(t, f, cfg, st)
	out, err := runDoctorOut(t, env, true, false)
	if err != nil || !strings.Contains(out, "not up") || !strings.Contains(out, "fix: hive up") {
		t.Fatalf("doctor after hive down: %v\n%s", err, out)
	}
	for _, bad := range []string{"keeper", "not running", "error"} {
		if strings.Contains(strings.ReplaceAll(out, "0 errors", ""), bad) {
			t.Errorf("doctor after hive down mentions %q:\n%s", bad, out)
		}
	}
	if len(f.daemons) != 0 {
		t.Fatalf("doctor --fix restarted the stopped keeper: %v", f.daemons)
	}

	var warn strings.Builder
	warnKeeperDown(&warn, st, "cell #2 stays todo")
	if got := warn.String(); !strings.Contains(got, "run `hive up`") || strings.Contains(got, "--keeper-only") {
		t.Fatalf("warning for a down hive: %q", got)
	}
}

func TestDoctorOffersNoCombFixItCannotApply(t *testing.T) {
	f, cfg, st, env := doctorHive(t)
	cfg.Bees = map[string]BeeSpec{"m": {Harness: "omp", Comb: true}}
	w, _, err := Spawn(f, cfg, st, "m")
	if err != nil {
		t.Fatal(err)
	}
	if err := removeBee(f, cfg, st, w, false, false); err != nil {
		t.Fatal(err)
	}
	// No state at all: comb gc refuses, so --fix has nothing to run.
	out, err := runDoctorOut(t, env, true, false)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "is fully merged; fix: hive up, then hive comb gc\n") || strings.Contains(out, "--fix does it") {
		t.Fatalf("comb finding without a state:\n%s", out)
	}
	if !isDir(w.Comb) {
		t.Fatalf("comb %s was removed", w.Comb)
	}
}

func TestConfigRefusesToRenameARunningProject(t *testing.T) {
	path, _, x, _, _ := configFixture(t)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	project := cfg.Project
	setBees := func(bees map[string]*Bee) {
		t.Helper()
		if err := Mutate(project, path, true, func(st *State) error { st.Bees = bees; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	rename := func(to string, extra ...string) error {
		return x.config(append([]string{"set", "project", to, "-c", path}, extra...))
	}
	refused := func(why string) {
		t.Helper()
		before := readFile(t, path)
		for _, args := range [][]string{nil, {"--dry-run"}} {
			if err := rename("other", args...); err == nil || !strings.Contains(err.Error(), "hive down") {
				t.Fatalf("rename with %s %v: %v", why, args, err)
			}
		}
		if readFile(t, path) != before {
			t.Fatalf("rename with %s changed hive.yaml", why)
		}
		noTempFiles(t, path)
	}

	setBees(map[string]*Bee{"queen": {Bee: "queen", Agent: project + "-queen"}})
	refused("open bees")
	if err := x.config([]string{"set", "guards.stall_min", "9", "-c", path}); err != nil {
		t.Fatalf("another edit of a running hive: %v", err)
	}

	setBees(map[string]*Bee{})
	release, err := claimKeeper(project, os.Getpid()) // a live keeper: this process holds its lock
	if err != nil {
		t.Fatal(err)
	}
	refused("a live keeper")
	release()

	if err := rename("other"); err != nil {
		t.Fatalf("rename after hive down: %v", err)
	}
}
