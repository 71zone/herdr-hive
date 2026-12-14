package main

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var schedT0 = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// schedFixture is an in-memory keeper world: a queen, one bee and no cells.
func schedFixture(t *testing.T) (*fakeHost, *Config, *State) {
	t.Helper()
	cfg := &Config{Project: "p", Repo: t.TempDir(), Bees: map[string]BeeSpec{"dev": {Harness: "omp"}}}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen"}
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", CWD: "/wt/dev"}
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	return f, cfg, st
}

func addJob(st *State, j *Job) *Job {
	st.NextJobID++
	j.ID = st.NextJobID
	st.Jobs = append(st.Jobs, j)
	return j
}

// A --when job sends only on exit 0 with new output, holds the message while
// the queen works, and delivers it once she is idle.
func TestScheduleWhenDedupeAndIdleHold(t *testing.T) {
	f, cfg, st := schedFixture(t)
	addJob(st, &Job{Kind: jobEvery, EveryS: 60, When: "check", Tell: "queen", Text: "ci changed", Next: schedT0.Add(time.Minute)})
	f.verifyRes = map[string]fakeVerifyResult{"check": {output: "red\n"}}
	f.status["p-queen"] = "working"
	now := schedT0.Add(time.Minute)
	Tick(f, cfg, st, now) // starts the check
	now = now.Add(time.Second)
	Tick(f, cfg, st, now) // red: held, the queen works
	if len(f.prompts) != 0 || st.Jobs[0].Pending == "" {
		t.Fatalf("message must be held while the queen works: prompts %v job %+v", f.prompts, st.Jobs[0])
	}
	f.status["p-queen"] = "idle"
	now = now.Add(time.Second)
	if evs := Tick(f, cfg, st, now); !slices.Equal(eventTypes(evs), []string{"schedule_sent"}) {
		t.Fatalf("events %v", evs)
	}
	// Same output again, then a failing check: nothing is sent.
	for _, res := range []fakeVerifyResult{{output: "red"}, {exitCode: 1, output: "green"}} {
		f.verifyRes["check"] = res
		now = now.Add(time.Minute)
		Tick(f, cfg, st, now)
		now = now.Add(time.Second)
		Tick(f, cfg, st, now)
	}
	f.verifyRes["check"] = fakeVerifyResult{output: "green"}
	now = now.Add(time.Minute)
	Tick(f, cfg, st, now)
	Tick(f, cfg, st, now.Add(time.Second))
	want := []string{"[hive] schedule #1: ci changed\nred", "[hive] schedule #1: ci changed\ngreen"}
	if got := f.promptsTo("p-queen"); !slices.Equal(got, want) {
		t.Fatalf("queen got %q, want %q", got, want)
	}
}

// Fires while the target is busy merge into one message per job, and the held
// messages of several jobs reach the queen in one prompt.
func TestScheduleHeldMessagesMerge(t *testing.T) {
	f, cfg, st := schedFixture(t)
	addJob(st, &Job{Kind: jobEvery, EveryS: 60, Tell: "queen", Text: "ping", Next: schedT0})
	addJob(st, &Job{Kind: jobAt, Tell: "queen", Text: "standup", Next: schedT0.Add(time.Minute)})
	f.status["p-queen"] = "working"
	Tick(f, cfg, st, schedT0)
	Tick(f, cfg, st, schedT0.Add(time.Minute))
	f.status["p-queen"] = "idle"
	Tick(f, cfg, st, schedT0.Add(time.Minute+time.Second))
	want := []string{"[hive] schedule:\n#1: (fired 2 times while you were busy; latest) ping\n#2: standup"}
	if got := f.promptsTo("p-queen"); !slices.Equal(got, want) {
		t.Fatalf("queen got %q, want %q", got, want)
	}
	if len(st.Jobs) != 1 || st.Jobs[0].ID != 1 {
		t.Fatalf("the fired one-shot job must be gone: %+v", st.Jobs)
	}
}

// A scheduled message waits while the queen got another prompt in the same
// pass, and a message for a bee waits while it runs a cell.
func TestScheduleHoldsForOtherPromptsAndBeeCells(t *testing.T) {
	f, cfg, st := schedFixture(t)
	addJob(st, &Job{Kind: jobAt, Tell: "queen", Text: "standup", Next: schedT0})
	addJob(st, &Job{Kind: jobAt, Tell: "dev", Text: "rebase", Next: schedT0})
	running := &Cell{ID: 1, Title: "work", Bee: "dev", Status: CellRunning}
	st.Cells = []*Cell{running}
	f.status["p-dev"] = "working"
	k := &tick{h: f, cfg: cfg, st: st, now: schedT0}
	k.sendQueen("[hive] other notice")
	k.checkSchedules()
	k.deliverSchedules()
	if got := f.promptsTo("p-queen"); !slices.Equal(got, []string{"[hive] other notice"}) {
		t.Fatalf("queen got %q", got)
	}
	f.status["p-dev"] = "idle" // idle, but its cell still runs
	k = &tick{h: f, cfg: cfg, st: st, now: schedT0.Add(time.Second)}
	k.checkSchedules()
	k.deliverSchedules()
	if got := f.promptsTo("p-queen"); len(got) != 2 || got[1] != "[hive] schedule #1: standup" {
		t.Fatalf("queen got %q", got)
	}
	if got := f.promptsTo("p-dev"); len(got) != 0 {
		t.Fatalf("dev got %q while its cell runs", got)
	}
	running.Status = CellDone
	Tick(f, cfg, st, schedT0.Add(2*time.Second))
	if got := f.promptsTo("p-dev"); !slices.Equal(got, []string{"[hive] schedule #2: rebase"}) {
		t.Fatalf("dev got %q", got)
	}
}

// guards.schedule_max_per_hour drops fires beyond the cap, with one
// schedule_capped event, and sends again once the hour has passed.
func TestScheduleRateCap(t *testing.T) {
	f, cfg, st := schedFixture(t)
	two := 2
	cfg.Guards.ScheduleMaxPerHour = &two
	addJob(st, &Job{Kind: jobEvery, EveryS: 60, Tell: "queen", Text: "ping", Next: schedT0})
	var types []string
	for i := range 5 {
		types = append(types, eventTypes(Tick(f, cfg, st, schedT0.Add(time.Duration(i)*time.Minute)))...)
	}
	if want := []string{"schedule_sent", "schedule_sent", "schedule_capped"}; !slices.Equal(types, want) {
		t.Fatalf("events %v, want %v", types, want)
	}
	if n := len(f.promptsTo("p-queen")); n != 2 {
		t.Fatalf("queen got %d messages, want 2", n)
	}
	st.Jobs[0].Next = schedT0.Add(time.Hour) // on time, not a missed repeat
	Tick(f, cfg, st, schedT0.Add(time.Hour))
	if n := len(f.promptsTo("p-queen")); n != 3 {
		t.Fatalf("after the hour the queen got %d messages, want 3", n)
	}
}

// A --cell job adds its cell (with the check output in the spec), and no
// second one while the first is still open.
func TestScheduleCellJob(t *testing.T) {
	f, cfg, st := schedFixture(t)
	f.status["p-dev"] = "working"
	addJob(st, &Job{Kind: jobEvery, EveryS: 60, When: "outdated", Cell: &JobCell{Title: "bump deps", To: "dev", Spec: "Bump them."}, Next: schedT0})
	f.verifyRes = map[string]fakeVerifyResult{"outdated": {output: "libx 1.2"}}
	Tick(f, cfg, st, schedT0)
	evs := Tick(f, cfg, st, schedT0.Add(time.Second))
	if !slices.Contains(eventTypes(evs), "schedule_cell") || len(st.Cells) != 1 {
		t.Fatalf("events %v cells %d", evs, len(st.Cells))
	}
	c := st.Cells[0]
	if c.Bee != "dev" || c.Title != "bump deps" || c.Spec != "Bump them.\n\nOutput of `outdated`:\nlibx 1.2" {
		t.Fatalf("cell %+v", c)
	}
	f.verifyRes["outdated"] = fakeVerifyResult{output: "liby 2.0"}
	Tick(f, cfg, st, schedT0.Add(time.Minute))
	Tick(f, cfg, st, schedT0.Add(time.Minute+time.Second))
	if len(st.Cells) != 1 {
		t.Fatalf("a second cell while #%d is open: %d cells", c.ID, len(st.Cells))
	}
	c.Status = CellDone
	Tick(f, cfg, st, schedT0.Add(2*time.Minute))
	Tick(f, cfg, st, schedT0.Add(2*time.Minute+time.Second))
	if len(st.Cells) != 2 {
		t.Fatalf("no new cell after #%d is done: %d cells", c.ID, len(st.Cells))
	}
}

// Jobs live in state.json: after a keeper restart a one-shot whose time
// passed fires once, and a repeat skips its missed times instead of
// backfilling them.
func TestSchedulePersistsAcrossKeeperRestart(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HIVE_CONFIG", "")
	repo := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	mustWriteFile(t, cfgPath, []byte("version: 1\nproject: sp\nrepo: "+repo+"\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"), 0o644)
	if err := Mutate("sp", cfgPath, true, func(st *State) error {
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "sp-queen"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	x := cio{h: newFake(), out: &out, err: &out}
	for _, args := range [][]string{
		{"5m", "--tell", "queen", "check", "the", "board"},
		{"+10m", "--tell", "queen", "standup"},
	} {
		cmd := jobEvery
		if strings.HasPrefix(args[0], "+") {
			cmd = jobAt
		}
		if err := x.scheduleAdd(cmd, append(args, "-c", cfgPath), schedT0); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(out.String(), "schedule #1 added: every 5m, tells queen; next 2026-12-05T10:05:00Z") {
		t.Fatalf("output %q", out.String())
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	f := newFake()
	f.status["sp-queen"] = "idle"
	newKeeper := func() *keeper {
		return &keeper{h: f, path: cfgPath, cfg: cfg, events: filepath.Join(t.TempDir(), "events.jsonl"), log: &bytes.Buffer{}, out: &bytes.Buffer{}}
	}
	if err := newKeeper().pass(schedT0.Add(5 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	// The keeper is down from 10:05 to 10:42: 10:10 to 10:40 and the
	// standup at 10:10 are missed.
	if err := newKeeper().pass(schedT0.Add(42 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	want := []string{"[hive] schedule #1: check the board", "[hive] schedule #2: standup"}
	if got := f.promptsTo("sp-queen"); !slices.Equal(got, want) {
		t.Fatalf("queen got %q, want %q", got, want)
	}
	st, err := View("sp")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Jobs) != 1 || !st.Jobs[0].Next.Equal(schedT0.Add(45*time.Minute)) {
		t.Fatalf("jobs after restart: %+v", st.Jobs)
	}
	out.Reset()
	if err := x.schedule([]string{"list", "-c", cfgPath}, schedT0.Add(42*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "every 5m") || !strings.Contains(out.String(), "1 sent/h") {
		t.Fatalf("list:\n%s", out.String())
	}
	for _, sub := range []string{"pause", "resume", "rm"} {
		if err := x.schedule([]string{sub, "1", "-c", cfgPath}, schedT0.Add(50*time.Minute)); err != nil {
			t.Fatalf("%s: %v", sub, err)
		}
		if st, _ = View("sp"); sub == "pause" && !st.Jobs[0].Paused {
			t.Fatal("pause did not pause")
		}
	}
	if st, _ = View("sp"); len(st.Jobs) != 0 {
		t.Fatalf("rm left %+v", st.Jobs)
	}
	if err := x.schedule([]string{"rm", "1", "-c", cfgPath}, schedT0); err == nil || !strings.Contains(err.Error(), "no schedule #1") {
		t.Fatalf("rm of a missing job: %v", err)
	}
}

func TestScheduleAddRejects(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HIVE_CONFIG", "")
	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	mustWriteFile(t, cfgPath, []byte("version: 1\nproject: sr\nrepo: "+t.TempDir()+"\nqueen:\n  harness: omp\nbees:\n  dev:\n    harness: omp\n"), 0o644)
	if err := Mutate("sr", cfgPath, true, func(*State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	x := cio{h: newFake(), out: &bytes.Buffer{}, err: &bytes.Buffer{}}
	for _, tc := range []struct {
		cmd  string
		args []string
		want string
	}{
		{jobEvery, []string{"30s", "--tell", "queen", "hi"}, "minimum 1m"},
		{jobEvery, []string{"5m", "--tell", "queen"}, "TEXT is missing"},
		{jobEvery, []string{"5m", "--tell", "queen", "--cell", "x", "--to", "dev"}, "either --tell"},
		{jobEvery, []string{"5m", "--tell", "ghost", "hi"}, `--tell "ghost"`},
		{jobEvery, []string{"5m", "--cell", "x"}, "--cell needs --to"},
		{jobAt, []string{"2020-01-01T00:00:00Z", "--tell", "queen", "hi"}, "not in the future"},
		{jobAt, []string{"tomorrow", "--tell", "queen", "hi"}, "want +DUR"},
		{jobAt, []string{"--cron", "* * *", "--tell", "queen", "hi"}, "want 5 fields"},
		{jobAt, []string{"--cron", "0 9 30 2 *", "--tell", "queen", "hi"}, "never fires"},
		{jobAt, []string{"--cron", "0 9 * * MON", "--tell", "queen", "hi"}, "names are not supported"},
	} {
		err := x.scheduleAdd(tc.cmd, append(tc.args, "-c", cfgPath), schedT0)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %v: err %v, want %q", tc.cmd, tc.args, err, tc.want)
		}
	}
	if st, _ := View("sr"); len(st.Jobs) != 0 {
		t.Fatalf("a rejected command added %+v", st.Jobs)
	}
}

func TestCronNext(t *testing.T) {
	from := time.Date(2026, 12, 5, 10, 7, 30, 0, time.UTC) // a Saturday
	for _, tc := range []struct{ expr, want string }{
		{"* * * * *", "2026-12-05T10:08:00Z"},
		{"*/15 * * * *", "2026-12-05T10:15:00Z"},
		{"0 9 * * *", "2026-12-06T09:00:00Z"},
		{"30 8 * * 1-5", "2026-12-07T08:30:00Z"},
		{"0 0 1 1 *", "2027-01-01T00:00:00Z"},
		{"0 12 * * 7", "2026-12-06T12:00:00Z"},
		{"0 12 15 * 1", "2026-12-07T12:00:00Z"}, // day of month or day of week
		{"5,10 10 * * *", "2026-12-05T10:10:00Z"},
	} {
		c, err := parseCron(tc.expr)
		if err != nil {
			t.Fatalf("%q: %v", tc.expr, err)
		}
		if got := c.next(from, time.UTC).Format(time.RFC3339); got != tc.want {
			t.Errorf("%q: next %s, want %s", tc.expr, got, tc.want)
		}
	}
}
