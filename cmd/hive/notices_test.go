package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noticeFixture is a hive with an omp queen whose state dir exists.
func noticeFixture(t *testing.T) (*fakeHost, *Config, *State) {
	t.Helper()
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	if err := os.MkdirAll(projectDir("p"), 0o755); err != nil {
		t.Fatal(err)
	}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Pane: "w1:p1"}
	f := newFake()
	f.status["p-queen"] = "idle"
	return f, &Config{Project: "p"}, st
}

func heartbeat(t *testing.T, project, pane string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(noticesDir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(noticeConsumer{Pane: pane, At: at.UnixMilli()})
	if err := os.WriteFile(filepath.Join(noticesDir(project), noticeConsumerFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// pass runs one keeper pass that has the notices say to the queen.
func noticePass(f *fakeHost, cfg *Config, st *State, now time.Time, say ...[2]string) *tick {
	k := &tick{h: f, cfg: cfg, st: st, now: now}
	k.checkNotices()
	for _, s := range say {
		k.tellQueen(s[0], s[1])
	}
	k.flushDigest()
	return k
}

func queued(project string) []string {
	var out []string
	for _, n := range pendingNotices(project) {
		out = append(out, n.Level+" "+n.Text)
	}
	return out
}

func TestNoticesQueueByLevelWhileTheExtensionReads(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	heartbeat(t, "p", "w1:p1", now)
	noticePass(f, cfg, st, now, [2]string{"comb_behind", "a"}, [2]string{"signal", "b"}, [2]string{"blocked", "c"}, [2]string{"brand_new", "d"})
	want := []string{"routine a", "action b", "urgent c", "action d"}
	if got := queued("p"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("queue = %q, want %q", got, want)
	}
	// A restarted keeper (state reloaded, extension still reading) types nothing and repeats nothing.
	noticePass(f, cfg, st, now.Add(time.Second))
	if len(f.prompts) != 0 || len(queued("p")) != 4 {
		t.Fatalf("prompts %v, queue %v", f.prompts, queued("p"))
	}
}

func TestDoneCellIsRoutineOnlyWhileAnotherCellWaitsForIt(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	now := time.Now()
	heartbeat(t, "p", "w1:p1", now)
	st.Cells = []*Cell{
		{ID: 1, Title: "base", Bee: "dev", Status: CellDone},
		{ID: 2, Title: "next", Bee: "dev", Status: CellTodo, After: []int{1}},
	}
	k := noticePass(f, cfg, st, now)
	k.emitDone(st.Cells[0], "abc")
	k.emitDone(st.Cells[1], "def")
	got := queued("p")
	if len(got) != 2 || !strings.HasPrefix(got[0], "routine [hive] cell #1") || !strings.HasPrefix(got[1], "action [hive] cell #2") {
		t.Fatalf("queue = %q", got)
	}
}

func TestNoticesAreTypedWhenTheExtensionIsNotReading(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for name, beat := range map[string]func(t *testing.T){
		"never loaded": func(*testing.T) {},
		"another pane": func(t *testing.T) { heartbeat(t, "p", "w9:p9", now) },
	} {
		t.Run(name, func(t *testing.T) {
			f, cfg, st := noticeFixture(t)
			cfg.Guards.DigestS = new(int)
			beat(t)
			noticePass(f, cfg, st, now, [2]string{"signal", "[hive] look"})
			if len(f.prompts) != 1 || f.prompts[0].text != "[hive] look" || len(queued("p")) != 0 {
				t.Fatalf("prompts %v, queue %v", f.prompts, queued("p"))
			}
		})
	}
}

func TestStaleExtensionFallsBackAndTypesEveryPendingNoticeOnce(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	heartbeat(t, "p", "w1:p1", now)
	noticePass(f, cfg, st, now, [2]string{"signal", "[hive] one"}, [2]string{"done", "[hive] two"})

	// Just stale (a machine that woke up): still queued, nothing typed yet.
	later := now.Add(noticeStale + time.Second)
	noticePass(f, cfg, st, later)
	if len(f.prompts) != 0 {
		t.Fatalf("typed during the grace: %v", f.prompts)
	}
	// The prompt fails: the notices stay queued.
	f.promptErr = os.ErrDeadlineExceeded
	noticePass(f, cfg, st, later.Add(noticeGrace))
	if len(queued("p")) != 2 {
		t.Fatalf("lost after a failed prompt: %v", queued("p"))
	}
	f.promptErr = nil
	noticePass(f, cfg, st, later.Add(noticeGrace+time.Second))
	noticePass(f, cfg, st, later.Add(noticeGrace+2*time.Second))
	if len(f.prompts) != 1 || len(queued("p")) != 0 {
		t.Fatalf("prompts %v, queue %v", f.prompts, queued("p"))
	}
	for _, want := range []string{"not reading", "[hive] one", "[hive] two"} {
		if !strings.Contains(f.prompts[0].text, want) {
			t.Errorf("prompt misses %q: %s", want, f.prompts[0].text)
		}
	}
}

func TestGuardsNoticesPromptTurnsTheQueueOff(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	now := time.Now()
	cfg.Guards.Notices = noticePrompt
	cfg.Guards.DigestS = new(int)
	heartbeat(t, "p", "w1:p1", now)
	noticePass(f, cfg, st, now, [2]string{"signal", "[hive] x"})
	if len(f.prompts) != 1 || len(queued("p")) != 0 {
		t.Fatalf("prompts %v, queue %v", f.prompts, queued("p"))
	}
}

func TestScheduleForAQueuedQueenHoldsWhileItsLastNoticeWaits(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	now := time.Now()
	heartbeat(t, "p", "w1:p1", now)
	f.status["p-queen"] = "working" // the queue needs no idle queen
	st.Jobs = []*Job{{ID: 7, Tell: "queen", Pending: "check"}}
	k := noticePass(f, cfg, st, now)
	k.deliverSchedules()
	st.Jobs[0].Pending = "again"
	k.deliverSchedules()
	if got := queued("p"); len(got) != 1 || got[0] != "action [hive] schedule #7: check" || st.Jobs[0].Pending != "again" {
		t.Fatalf("queue %q, held %q", got, st.Jobs[0].Pending)
	}
}

func TestTellQueensUsesTheTargetsQueueOnlyWhenItReads(t *testing.T) {
	f, cfg, _ := noticeFixture(t)
	f.infos = map[string]*agentInfo{
		"a": {Name: "live-queen", PaneID: "w2:p1"},
		"b": {Name: "deaf-queen", PaneID: "w3:p1"},
	}
	heartbeat(t, "live", "w2:p1", time.Now())
	var out bytes.Buffer
	if err := tellQueens(f, cfg, "", "hello", false, &out); err != nil {
		t.Fatal(err)
	}
	if len(f.prompts) != 1 || f.prompts[0].agent != "deaf-queen" {
		t.Fatalf("prompts %v", f.prompts)
	}
	if got := queued("live"); len(got) != 1 || !strings.HasPrefix(got[0], "action [hive] message from p-queen: hello\nreply: hive reply ") {
		t.Fatalf("queue %q", got)
	}
}

// The extension removes a notice only after the model answered it, and hands
// it out once, also across /new and a reload. Needs bun.
func TestNoticeExtensionDeliversOnce(t *testing.T) {
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("bun is not installed")
	}
	f, cfg, st := noticeFixture(t)
	now := time.Now()
	heartbeat(t, "p", "w1:p1", now)
	k := &tick{h: f, cfg: cfg, st: st, now: now}
	k.writeNoticeMarker(filepath.Join(noticesDir("p"), noticeMarkerFile), "w1:p1")
	ext, err := filepath.Abs("extension/hive-notices.ts")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bun, "extension/hive-notices_test.ts", ext, noticesDir("p"))
	cmd.Env = append(os.Environ(), "HERDR_PANE_ID=w1:p1", "OMPCODE=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// A pane that moves to another hive must not keep reading the old queue.
func TestAnotherHivesMarkerForThePaneIsRemoved(t *testing.T) {
	f, cfg, st := noticeFixture(t)
	old := filepath.Join(noticesDir("old"), noticeMarkerFile)
	elsewhere := filepath.Join(noticesDir("other"), noticeMarkerFile)
	k := &tick{h: f, cfg: cfg, st: st, now: time.Now()}
	k.writeNoticeMarker(old, "w1:p1")
	k.writeNoticeMarker(elsewhere, "w2:p2")

	claimNoticePane(f, "p", &Bee{Agent: "gone-queen", Pane: "w1:p1"})
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("an absent queen claimed the pane: %v", err)
	}
	claimNoticePane(f, "p", st.Bees["queen"])
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old marker left: %v", err)
	}
	if _, err := os.Stat(elsewhere); err != nil {
		t.Fatalf("another pane's marker removed: %v", err)
	}
	// The old keeper still runs, but its queen's agent name is gone.
	gone := newState("old")
	gone.Bees["queen"] = &Bee{Bee: "queen", Agent: "old-queen", Harness: "omp", Pane: "w1:p1"}
	(&tick{h: f, cfg: &Config{Project: "old"}, st: gone, now: time.Now()}).checkNotices()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old keeper wrote its marker back: %v", err)
	}
}

func TestDownRemovesTheNoticeQueue(t *testing.T) {
	f, _, st := noticeFixture(t)
	repo := t.TempDir()
	path := filepath.Join(repo, "hive.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nproject: p\nrepo: "+repo+"\nqueen:\n  harness: omp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st.Bees["queen"].Adopted = true // released without closing a tab
	st.NoticeLive = true
	if err := Mutate("p", path, true, func(s *State) error { *s = *st; return nil }); err != nil {
		t.Fatal(err)
	}
	(&tick{h: f, cfg: &Config{Project: "p"}, st: st}).writeNoticeMarker(filepath.Join(noticesDir("p"), noticeMarkerFile), "w1:p1")
	if err := enqueueNotice("p", "signal", "old", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := cmdDown([]string{"-c", path}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(noticesDir("p")); !os.IsNotExist(err) {
		t.Fatalf("notice queue left: %v", err)
	}
	after, err := View("p")
	if err != nil || after.NoticeLive {
		t.Fatalf("state: live=%v, %v", after != nil && after.NoticeLive, err)
	}
}
