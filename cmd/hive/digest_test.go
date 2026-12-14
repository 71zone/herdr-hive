package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func digestFixture(digestS *int) (*fakeHost, *Config, *State) {
	f := newFake()
	f.status["p-queen"] = "idle"
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
	return f, &Config{Project: "p", Guards: Guards{DigestS: digestS}}, st
}

// pass runs what one keeper pass does with queen notices: the notices of
// the pass, then the digest flush at its end.
func digestPass(f *fakeHost, cfg *Config, st *State, now time.Time, notes ...[2]string) {
	k := &tick{h: f, cfg: cfg, st: st, now: now}
	for _, n := range notes {
		k.tellQueen(n[0], n[1])
	}
	k.flushDigest()
}

// Notices in the window wait and go as one message, grouped by kind with
// counts, once the oldest is digest_s old; one second earlier nothing goes.
func TestDigestMergesNoticesUntilWindowEnds(t *testing.T) {
	f, cfg, st := digestFixture(nil) // default window: 20s
	digestPass(f, cfg, st, t0, [2]string{"done", "[hive] cell #1 done (a): abc1 first"})
	digestPass(f, cfg, st, t0.Add(5*time.Second),
		[2]string{"signal", "[hive] signal: s.md: need a call\nsecond line"},
		[2]string{"done", "[hive] cell #2 done (b): abc2 second"})
	digestPass(f, cfg, st, t0.Add(19*time.Second))
	if got := f.promptsTo("p-queen"); len(got) != 0 {
		t.Fatalf("queen woken inside the window: %q", got)
	}
	digestPass(f, cfg, st, t0.Add(20*time.Second))
	want := "[hive] digest: 3 notices (2 done, 1 signal)\n" +
		"done (2):\n- [hive] cell #1 done (a): abc1 first\n- [hive] cell #2 done (b): abc2 second\n" +
		"signal (1):\n- [hive] signal: s.md: need a call second line"
	if got := f.promptsTo("p-queen"); !slices.Equal(got, []string{want}) {
		t.Fatalf("queen got %q, want %q", got, want)
	}
	if len(st.QueenDigest) != 0 || !st.QueenDigestSince.IsZero() {
		t.Fatalf("digest not cleared: %+v %v", st.QueenDigest, st.QueenDigestSince)
	}
	// The next notice opens a new window from its own time.
	digestPass(f, cfg, st, t0.Add(30*time.Second), [2]string{"comb_behind", "[hive] comb_behind (a): behind"})
	digestPass(f, cfg, st, t0.Add(49*time.Second))
	if got := f.promptsTo("p-queen"); len(got) != 1 {
		t.Fatalf("new window flushed early: %q", got)
	}
	digestPass(f, cfg, st, t0.Add(50*time.Second))
	if got := f.promptsTo("p-queen"); len(got) != 2 || got[1] != "[hive] comb_behind (a): behind" {
		t.Fatalf("a lone notice must go as it is: %q", got)
	}
}

// An urgent notice flushes at once, with the lines already held; its group
// comes first.
func TestDigestUrgentFlushesWithPending(t *testing.T) {
	for _, kind := range []string{"ask", "asking", "blocked", "exhausted", "rogue_commit"} {
		t.Run(kind, func(t *testing.T) {
			f, cfg, st := digestFixture(nil)
			digestPass(f, cfg, st, t0, [2]string{"done", "[hive] cell #1 done (a): abc1 first"})
			digestPass(f, cfg, st, t0.Add(3*time.Second), [2]string{kind, "[hive] urgent " + kind})
			got := f.promptsTo("p-queen")
			want := "[hive] digest: 2 notices (1 " + kind + ", 1 done)\n" +
				kind + " (1):\n- [hive] urgent " + kind + "\n" +
				"done (1):\n- [hive] cell #1 done (a): abc1 first"
			if !slices.Equal(got, []string{want}) {
				t.Fatalf("queen got %q, want %q", got, want)
			}
			if len(st.QueenDigest) != 0 {
				t.Fatalf("digest not cleared: %+v", st.QueenDigest)
			}
		})
	}
}

// digest_s: 0 sends each notice at once, as before; turning it off while
// lines are held sends them on the next pass.
func TestDigestOff(t *testing.T) {
	f, cfg, st := digestFixture(new(0))
	digestPass(f, cfg, st, t0, [2]string{"done", "[hive] one"}, [2]string{"signal", "[hive] two"})
	if got := f.promptsTo("p-queen"); !slices.Equal(got, []string{"[hive] one", "[hive] two"}) {
		t.Fatalf("queen got %q", got)
	}

	f, cfg, st = digestFixture(nil)
	digestPass(f, cfg, st, t0, [2]string{"done", "[hive] one"}, [2]string{"signal", "[hive] two"})
	cfg.Guards.DigestS = new(0) // a config reload turned it off
	digestPass(f, cfg, st, t0.Add(time.Second))
	if got := f.promptsTo("p-queen"); len(got) != 1 || !strings.HasPrefix(got[0], "[hive] digest: 2 notices") {
		t.Fatalf("held lines not sent after digest off: %q", got)
	}
}

// Through Tick: two cells of two bees finish in one pass and the queen
// wakes once, digest_s later; the keeper's own queue still holds a digest
// for a queen it cannot reach.
func TestDigestThroughTick(t *testing.T) {
	f, st, c1 := fixture()
	f.status["p-other"] = "idle"
	st.Bees["other"] = &Bee{Bee: "other", Agent: "p-other", CWD: "/wt2"}
	c2 := &Cell{ID: 2, Title: "add logout", Bee: "other", Status: CellTodo}
	st.Cells = append(st.Cells, c2)
	cfg := &Config{Project: "p", ContextGate: new(false)}
	Tick(f, cfg, st, t0)
	f.status["p-implementer"], f.status["p-other"] = "working", "working"
	Tick(f, cfg, st, t0.Add(time.Second))
	f.status["p-implementer"], f.status["p-other"] = "idle", "idle"
	gitState(f, "1", "abc1234", "")
	Tick(f, cfg, st, t0.Add(2*time.Second))
	if c1.Status != CellDone || c2.Status != CellDone {
		t.Fatalf("cells %s %s", c1.Status, c2.Status)
	}
	if got := f.promptsTo("p-queen"); len(got) != 0 {
		t.Fatalf("queen woken inside the window: %q", got)
	}
	f.promptErr = errors.New("pane closed") // unreachable: the digest waits in the queue
	Tick(f, cfg, st, t0.Add(22*time.Second))
	if len(st.QueenQueue) != 1 || !strings.HasPrefix(st.QueenQueue[0], "[hive] digest: 2 notices (2 done)") {
		t.Fatalf("queue %q", st.QueenQueue)
	}
	f.promptErr = nil
	Tick(f, cfg, st, t0.Add(23*time.Second))
	got := f.promptsTo("p-queen")
	if len(got) != 1 || !strings.Contains(got[0], "cell #1 done (implementer)") || !strings.Contains(got[0], "cell #2 done (other)") {
		t.Fatalf("queen got %q", got)
	}
}

func TestDigestConfigValidation(t *testing.T) {
	if _, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nguards: {digest_s: -1}\n"); err == nil || !strings.Contains(err.Error(), "guards.digest_s: must be >= 0") {
		t.Fatalf("err %v", err)
	}
	if got := (*Config)(nil).DigestWindow(); got != 20*time.Second {
		t.Fatalf("default window %v", got)
	}
}
