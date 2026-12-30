package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// doctorHive is combHive with its state on disk, as hive doctor reads it.
func doctorHive(t *testing.T) (*fakeHost, *Config, *State, doctorEnv) {
	t.Helper()
	prev := keeperStartWait
	t.Cleanup(func() { keeperStartWait = prev })
	keeperStartWait = 0
	f, cfg, st, _ := combHive(t)
	mustMkdirAll(t, projectDir(cfg.Project))
	env := doctorEnv{
		h:          f,
		configPath: filepath.Join(cfg.Repo, "hive.yaml"),
		loadConfig: func(string) (*Config, error) { return cfg, nil },
		ensureKeeper: func(c *Config, path string, out io.Writer) error {
			return ensureKeeper(f, c, path, out)
		},
	}
	return f, cfg, st, env
}

func runDoctorOut(t *testing.T, env doctorEnv, fix, asJSON bool) (string, error) {
	t.Helper()
	var b strings.Builder
	err := runDoctor(env, fix, asJSON, &b)
	return b.String(), err
}

func TestDoctorFindsProblemsAndFixesOnlySafeOnes(t *testing.T) {
	f, cfg, st, env := doctorHive(t)
	orphans := map[string]*Bee{}
	for _, b := range []string{"merged", "wip"} {
		cfg.Bees[b] = BeeSpec{Harness: "omp", Comb: true}
		w, _, err := Spawn(f, cfg, st, b)
		if err != nil {
			t.Fatal(err)
		}
		orphans[b] = w
	}
	commitFile(t, orphans["wip"].SubDir("beta"), "x.txt", "unmerged\n")
	for _, w := range orphans {
		if err := removeBee(f, cfg, st, w, false, false); err != nil {
			t.Fatal(err)
		}
		delete(cfg.Bees, w.Bee)
	}
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "model-a"}
	if _, _, err := Spawn(f, cfg, st, "rev"); err != nil {
		t.Fatal(err)
	}
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "model-b"}
	cfg.Bees["old"] = BeeSpec{Harness: "omp"}
	st.Bees["old"] = &Bee{Bee: "old", Agent: "p-old", Harness: "omp"} // its pane is gone
	cfg.Bees["later"] = BeeSpec{Harness: "omp"}
	cfg.Bees["sleepy"] = BeeSpec{Harness: "omp", Dormant: true}
	st.Cells = []*Cell{{ID: 7, Title: "lost", Bee: "ghost", Status: CellTodo}}
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, pidPath(cfg.Project), []byte("2147483646"), 0o644)
	skills := t.TempDir()
	mustMkdirAll(t, filepath.Join(skills, "herdr-hive"))
	mustWriteFile(t, filepath.Join(skills, "herdr-hive", "SKILL.md"), []byte("old skill\n"), 0o644)
	env.skills = []skillTarget{{To: skills, Dir: skills}}

	out, err := runDoctorOut(t, env, false, false)
	if err == nil || !strings.Contains(err.Error(), "3 error-level findings") {
		t.Fatalf("err %v\n%s", err, out)
	}
	for _, want := range []string{
		"error keeper: keeper is not running, so no cell is dispatched or checked (stale pid 2147483646",
		"; fix: hive up (hive doctor --fix does it)",
		"error bee: the pane of old (agent p-old) is gone; fix: hive spawn old",
		"warn  bee: later is in hive.yaml but not running; fix: hive spawn later",
		"warn  model: rev runs model-a; hive.yaml: model-b; fix: hive reset rev",
		"error cell: todo cell #7 is for bee ghost, which is not in hive.yaml; fix: hive cell cancel 7",
		"orphan comb " + orphans["merged"].Comb + " (bee merged) is fully merged; fix: hive comb gc (hive doctor --fix does it)",
		"orphan comb " + orphans["wip"].Comb + " (bee wip) holds 1 commit not on main",
		"warn  skill: installed skill " + filepath.Join(skills, "herdr-hive", "SKILL.md") + " differs",
		"info  queen_watch: on, mode warn, warm after 5, burnt after 20 (interrupt); the keeper has not read the queen transcript yet",
		"doctor: 3 errors, 5 warnings, 2 info, 0 fixed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sleepy") {
		t.Errorf("a dormant bee is reported:\n%s", out)
	}
	if len(f.daemons) != 0 || !isDir(orphans["merged"].Comb) {
		t.Fatalf("doctor without --fix changed something: daemons %v", f.daemons)
	}

	out, err = runDoctorOut(t, env, true, false)
	if err == nil || !strings.Contains(err.Error(), "2 error-level findings") {
		t.Fatalf("after --fix: err %v\n%s", err, out)
	}
	if len(f.daemons) != 1 || !strings.HasSuffix(f.daemons[0], "keeper -c "+env.configPath) {
		t.Fatalf("keeper not started: %v", f.daemons)
	}
	if b, _ := os.ReadFile(filepath.Join(skills, "herdr-hive", "SKILL.md")); string(b) != skillText {
		t.Fatalf("skill not reinstalled")
	}
	if isDir(orphans["merged"].Comb) || !isDir(orphans["wip"].Comb) {
		t.Fatalf("comb gc: merged exists %v, wip exists %v\n%s", isDir(orphans["merged"].Comb), isDir(orphans["wip"].Comb), out)
	}
	for _, want := range []string{
		"fixed keeper: keeper is not running",
		"; did: keeper started (log ",
		"fixed comb: orphan comb " + orphans["merged"].Comb + " (bee merged) is fully merged; did: hive comb gc: removed comb " + orphans["merged"].Comb,
		"fixed skill: installed skill",
		"error bee: the pane of old",
		"fixed model: rev runs model-a; hive.yaml: model-b; did: restarted rev on model model-b (was model-a)",
		"doctor: 2 errors, 2 warnings, 2 info, 4 fixed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("--fix output misses %q:\n%s", want, out)
		}
	}

	out, err = runDoctorOut(t, env, false, true)
	if err == nil {
		t.Fatalf("--json: no error\n%s", out)
	}
	var res struct {
		Findings []finding `json:"findings"`
		Errors   int       `json:"errors"`
		Warnings int       `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// The keeper is still not running (the fake host starts no process).
	if res.Errors != 3 || res.Warnings != 2 || res.Findings[0].Check != "keeper" || res.Findings[0].Fix != "hive up" || !res.Findings[0].Safe {
		t.Fatalf("json %+v", res)
	}
}

func TestDoctorHealthyHive(t *testing.T) {
	_, cfg, st, env := doctorHive(t)
	if err := st.save(); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, pidPath(cfg.Project), []byte(strconv.Itoa(os.Getpid())), 0o644)
	skills := filepath.Join(t.TempDir(), "skills")
	if _, err := installSkillFor("omp", skills); err != nil {
		t.Fatal(err)
	}
	env.skills = []skillTarget{{To: "omp", Dir: skills}}
	out, err := runDoctorOut(t, env, true, false)
	want := "info  queen_watch: on, mode warn, warm after 5, burnt after 20 (interrupt); the keeper has not read the queen transcript yet\n" +
		"info  notices: not loaded in the queen session: notices are typed into the queen chat (hive skill install --to omp, then restart the queen session)\n" +
		"doctor: 0 errors, 0 warnings, 2 info, 0 fixed\n"
	if err != nil || out != want {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestDoctorInvalidConfig(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte("version: 1\nproject: p\nbees: [\n"), 0o644)
	env := doctorEnv{h: newFake(), configPath: path, loadConfig: LoadConfig, skills: []skillTarget{{To: "omp", Dir: filepath.Join(dir, "none")}}}
	out, err := runDoctorOut(t, env, true, false)
	if err == nil {
		t.Fatalf("no error for an invalid hive.yaml:\n%s", out)
	}
	for _, want := range []string{
		"error config: hive.yaml is invalid: ",
		"; fix: hive config check -c " + path,
		"info  skill: the herdr-hive skill is not installed",
		"doctor: 1 error, 0 warnings, 1 info, 0 fixed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output misses %q:\n%s", want, out)
		}
	}
}
