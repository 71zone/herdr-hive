package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// guards.context_default: auto (or --context auto) picks keep, compact or
// reset from the bee's next queued cell once the bee is idle, records the
// reason on the finished cell for cell show, and sends no gate prompt.
func TestContextAutoBranches(t *testing.T) {
	cases := []struct {
		name       string
		cell       string // --context of cell #1; "" = guards.context_default
		prev       bool   // cell #1 follows an earlier cell #9 of the same bee
		done1      Cell   // overrides title/spec dir of cell #1
		next       *Cell
		wantMode   string
		wantReason string
	}{
		{
			name:       "next depends on it compacts",
			next:       &Cell{ID: 2, Title: "follow up", Bee: "dev", After: []int{1}, Status: CellTodo},
			wantMode:   "compact",
			wantReason: "next cell #2 depends on it",
		},
		{
			name:       "mid-chain keeps",
			prev:       true,
			next:       &Cell{ID: 2, Title: "follow up", Bee: "dev", After: []int{1}, Status: CellTodo},
			wantMode:   "keep",
			wantReason: "bee dev is mid-chain: cell #1 follows #9 and next cell #2 depends on it",
		},
		{
			name:       "shared title topic compacts",
			done1:      Cell{Title: "auth: add login"},
			next:       &Cell{ID: 2, Title: "Auth: add logout", Bee: "dev", Status: CellTodo},
			wantMode:   "compact",
			wantReason: `next cell #2 shares title topic "auth"`,
		},
		{
			name:       "shared spec directory compacts",
			done1:      Cell{Title: "login", SpecDir: "auth"},
			next:       &Cell{ID: 2, Title: "logout", Bee: "dev", SpecDir: "auth", Status: CellTodo},
			wantMode:   "compact",
			wantReason: "next cell #2 shares spec directory auth",
		},
		{
			name:       "unrelated next resets",
			done1:      Cell{Title: "auth: add login", SpecDir: "auth"},
			next:       &Cell{ID: 2, Title: "docs: fix readme", Bee: "dev", SpecDir: "docs", Status: CellTodo},
			wantMode:   "reset",
			wantReason: "next cell #2 is unrelated (no --after #1, no shared title topic or spec directory)",
		},
		{
			name:       "no next cell resets",
			wantMode:   "reset",
			wantReason: "no next cell is queued for bee dev",
		},
		{
			name:       "cell --context auto without the guard",
			cell:       "auto",
			next:       &Cell{ID: 2, Title: "follow up", Bee: "dev", After: []int{1}, Status: CellTodo},
			wantMode:   "compact",
			wantReason: "next cell #2 depends on it",
		},
	}
	cmds := map[string]string{"compact": "/compact", "reset": "/new"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev:\n    harness: omp\n"
			if tc.cell == "" {
				body += "guards:\n  context_default: auto\n"
			}
			cfg, err := load(t, body)
			if err != nil {
				t.Fatal(err)
			}
			f, st, c1 := contextGateFixture(t, "omp")
			c1.Context = tc.cell
			if tc.done1.Title != "" {
				c1.Title, c1.SpecDir = tc.done1.Title, tc.done1.SpecDir
			}
			if tc.prev {
				st.Cells = append(st.Cells, &Cell{ID: 9, Title: "start", Bee: "dev", Status: CellDone})
				c1.After = []int{9}
			}
			if tc.next != nil {
				st.Cells = append(st.Cells, tc.next)
			}

			Tick(f, cfg, st, t0.Add(time.Second))
			w := st.Bees["dev"]
			if c1.Status != CellDone || w.ContextGate != gatePending || w.ContextPolicy != contextAuto || w.ContextGateCell != 1 {
				t.Fatalf("after done: cell=%s gate=%q policy=%q gate cell=%d", c1.Status, w.ContextGate, w.ContextPolicy, w.ContextGateCell)
			}
			if c1.Gate != "" {
				t.Fatalf("auto decided before the bee was idle: %q", c1.Gate)
			}

			evs := Tick(f, cfg, st, t0.Add(2*time.Second))
			wantGate := "auto -> " + tc.wantMode + " because " + tc.wantReason
			if c1.Gate != wantGate {
				t.Fatalf("gate=%q, want %q", c1.Gate, wantGate)
			}
			if show := cellDetails(c1, w); !strings.Contains(show, "gate:       "+wantGate+"\n") {
				t.Fatalf("cell show lacks the gate line:\n%s", show)
			}
			if !slices.Contains(eventTypes(evs), "gate_"+tc.wantMode) {
				t.Fatalf("events %v lack gate_%s", eventTypes(evs), tc.wantMode)
			}
			for _, e := range evs {
				if e.Type == "gate_"+tc.wantMode && !strings.Contains(e.Msg, "context policy auto: "+tc.wantReason) {
					t.Fatalf("gate event %q lacks the reason", e.Msg)
				}
			}
			if w.ContextGate != "" || w.ContextPolicy != "" || w.ContextGateCell != 0 {
				t.Fatalf("gate not cleared: gate=%q policy=%q cell=%d", w.ContextGate, w.ContextPolicy, w.ContextGateCell)
			}
			bp := f.promptsTo("p-dev")
			if want := cmds[tc.wantMode]; want != "" {
				if len(bp) == 0 || bp[0] != want {
					t.Fatalf("bee prompts %v, want %s first", bp, want)
				}
			} else if len(bp) > 0 && (bp[0] == "/compact" || bp[0] == "/new") {
				t.Fatalf("keep sent %q", bp[0])
			}
			if tc.next != nil && tc.next.Status != CellRunning {
				t.Fatalf("next cell not dispatched after the gate: %s", tc.next.Status)
			}
			Tick(f, cfg, st, t0.Add(30*time.Second))
			for _, p := range f.promptsTo("p-queen") {
				if strings.Contains(p, "Decide before its next cell") {
					t.Fatalf("queen got a gate prompt: %q", p)
				}
			}
		})
	}
}

// auto decides when the bee is idle, so a cell queued after the finished cell
// but before that still counts.
func TestContextAutoSeesCellQueuedWhileWorking(t *testing.T) {
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev:\n    harness: omp\nguards:\n  context_default: auto\n")
	if err != nil {
		t.Fatal(err)
	}
	f, st, c1 := contextGateFixture(t, "omp")
	Tick(f, cfg, st, t0.Add(time.Second))
	f.status["p-dev"] = "working"
	Tick(f, cfg, st, t0.Add(2*time.Second))
	st.Cells = append(st.Cells, &Cell{ID: 2, Title: "follow up", Bee: "dev", After: []int{1}, Status: CellTodo})
	f.status["p-dev"] = "idle"
	Tick(f, cfg, st, t0.Add(3*time.Second))
	if c1.Gate != "auto -> compact because next cell #2 depends on it" {
		t.Fatalf("gate=%q", c1.Gate)
	}
}

// Without guards.context_default the queen still decides, as before.
func TestContextDefaultUnsetStillAsksQueen(t *testing.T) {
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev:\n    harness: omp\n")
	if err != nil {
		t.Fatal(err)
	}
	f, st, c1 := contextGateFixture(t, "omp")
	Tick(f, cfg, st, t0.Add(time.Second))
	Tick(f, cfg, st, t0.Add(30*time.Second))
	w := st.Bees["dev"]
	if w.ContextGate != gatePending || w.ContextPolicy != "" || c1.Gate != "" {
		t.Fatalf("gate=%q policy=%q cell gate=%q", w.ContextGate, w.ContextPolicy, c1.Gate)
	}
	qp := f.promptsTo("p-queen")
	if len(qp) != 1 || !strings.Contains(qp[0], "Decide before its next cell") {
		t.Fatalf("queen prompts %v", qp)
	}
}

func TestContextDefaultValidation(t *testing.T) {
	for _, v := range []string{"keep", "compact", "reset", "auto"} {
		if _, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev:\n    harness: omp\nguards:\n  context_default: "+v+"\n"); err != nil {
			t.Fatalf("context_default %s: %v", v, err)
		}
	}
	_, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nbees:\n  dev:\n    harness: omp\nguards:\n  context_default: wipe\n")
	if err == nil || !strings.Contains(err.Error(), "guards.context_default: must be one of") {
		t.Fatalf("context_default wipe: err=%v", err)
	}
}

func TestTitleAndSpecTopic(t *testing.T) {
	for title, want := range map[string]string{
		"auth: add login":       "auth",
		"Auth:x":                "auth",
		"fix the bug: now":      "",
		"no topic here":         "",
		": empty":               "",
		"hive cell #74 context": "",
	} {
		if got := titleTopic(title); got != want {
			t.Errorf("titleTopic(%q)=%q, want %q", title, got, want)
		}
	}
	hive := filepath.Join(t.TempDir(), ".hive")
	for p, want := range map[string]string{
		filepath.Join(hive, "specs", "flat.md"):          "",
		filepath.Join(hive, "specs", "auth", "login.md"): "auth",
		filepath.Join(hive, "specs", "a", "b", "c.md"):   "a/b",
		filepath.Join(hive, "elsewhere", "x.md"):         filepath.Join(hive, "elsewhere"),
	} {
		if got := specTopic(p, hive); got != want {
			t.Errorf("specTopic(%q)=%q, want %q", p, got, want)
		}
	}
}
