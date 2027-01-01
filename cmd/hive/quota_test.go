package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Copied from a real AGY screen when the account ran out of quota.
const agyQuotaScreen = `● Read(~/Projects/7u1/infra/package.json)
● ManageCell(status cell-31) (ctrl+o to expand)

▲ Individual quota reached. Please upgrade your subscription to increase your limits. Resets in 94h29m7s.
Error ID: 0219a6ed-f7ff-4f07-9785-6f01fd83dfc8-42`

func TestQuotaHit(t *testing.T) {
	cfg := &Config{Quota: map[string][]string{"omp": {`(?i)out of credits`}, "agy": {`weekly cap`}}}
	cases := []struct {
		name, harness, screen string
		hit                   bool
		resets                string
	}{
		{"real agy screen", "agy", agyQuotaScreen, true, "94h29m7s"},
		{"agy without reset time", "agy", "Individual quota reached.", true, ""},
		{"talking about quota is not a hit", "agy", "I will add a quota check to the billing page", false, ""},
		{"agy quota banner left after the dialog", "agy", "⚠ You've reached your Google AI Pro quota limit. Resets 6:48 PM.", true, ""},
		{"agy quota dialog title", "agy", "Quota limit reached  (Google AI Pro)", true, ""},
		{"agy credits dialog", "agy", "Out of AI credits  (Google AI Pro)", true, ""},
		{"agy indented title is the bee's text", "agy", "  Quota limit reached  (Google AI Pro)", false, ""},
		{"agy title without a plan is prose", "agy", "Quota limit reached is what the dialog says.", false, ""},
		{"agy indented banner is the bee's text", "agy", "  ⚠ You've reached your Google AI Pro quota limit. Resets 6:48 PM.", false, ""},
		{"agy banner words without the sign are prose", "agy", "You've reached your monthly quota limit. is the new billing copy.", false, ""},
		{"agy prose naming the dialog is not a hit", "agy", "  The test covers the Quota limit reached dialog.", false, ""},
		{"omp chatgpt usage limit", "omp", "You have hit your ChatGPT usage limit (plus plan). Try again in ~158 min.", true, "~158 min"},
		{"omp openai quota", "omp", "You exceeded your current quota, please check your plan and billing details", true, ""},
		{"omp antigravity quota", "omp", "You have exhausted your capacity on this model. Your quota will reset after 3h", true, "3h"},
		{"omp transient rate limit is left to omp", "omp", "429 rate limit exceeded, retrying in 5s", false, ""},
		{"omp custom pattern", "omp", "You are OUT OF CREDITS", true, ""},
		{"agy custom pattern", "agy", "hit the weekly cap", true, ""},
		{"patterns of another harness do not apply", "omp", "hit the weekly cap", false, ""},
	}
	for _, c := range cases {
		hit, resets := cfg.QuotaHit(c.harness, c.screen)
		if hit != c.hit || resets != c.resets {
			t.Errorf("%s: got (%v, %q), want (%v, %q)", c.name, hit, resets, c.hit, c.resets)
		}
	}
}

func TestQuotaConfigValidation(t *testing.T) {
	const base = "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\n"
	for name, want := range map[string]string{
		"quota:\n  agy: ['(']\n": "bad regex",
		"quota:\n  vim: ['x']\n": "quota.vim",
	} {
		if _, err := load(t, base+name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err=%v, want %q", name, err, want)
		}
	}
}

func swarmFixture(t *testing.T) (*fakeHost, *Config, *State, *Cell) {
	t.Helper()
	cfg := testCfg(t)
	cfg.Bees = map[string]BeeSpec{
		"dev": {Harness: "agy", Permissions: "yolo", Comb: true, Reserve: "bk"},
		"bk":  {Harness: "omp", Permissions: "yolo", Comb: true, Dormant: true},
	}
	startRetryDelay = 0
	agyEnv(t, `{}`)
	f := newFake()
	f.gitOut["rev-parse HEAD"] = "base111"
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "idle"
	f.screens = map[string]string{}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: cfg.Repo}
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "agy", CWD: "/wt/dev", Comb: "/wt/dev", Branch: "hive/dev-1"}
	cell := &Cell{ID: 1, Title: "add login", Bee: "dev", Status: CellTodo}
	st.Cells = []*Cell{cell}
	Tick(f, cfg, st, t0)
	if cell.Status != CellRunning {
		t.Fatalf("not dispatched: %+v", cell)
	}
	cell.SawWorking = true // the bee started its turn
	return f, cfg, st, cell
}

func TestQuotaFailsOverToReserveOnTheSameBranch(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	queued := &Cell{ID: 2, Title: "style it", Bee: "dev", After: []int{1}, Status: CellTodo}
	st.Cells = append(st.Cells, queued)
	f.screens["p-dev"] = agyQuotaScreen
	f.status["p-dev"] = "idle"

	evs := Tick(f, cfg, st, t0.Add(time.Second))

	if !st.Bees["dev"].Exhausted || !strings.Contains(st.Bees["dev"].ExhaustedNote, "94h29m7s") {
		t.Fatalf("dev: %+v", st.Bees["dev"])
	}
	bk, ok := st.Bees["bk"]
	if !ok {
		t.Fatal("reserve not started")
	}
	if !slices.ContainsFunc(f.gitCalls, func(c string) bool {
		return strings.HasPrefix(c, "coworktree add -b hive/bk-") && strings.HasSuffix(c, " hive/dev-1")
	}) {
		t.Fatalf("reserve comb must start from dev's branch; git calls: %v", f.gitCalls)
	}
	for _, tk := range []*Cell{cell, queued} {
		if tk.Bee != "bk" || tk.From != "dev" || tk.Status != CellTodo {
			t.Fatalf("cell %d not moved: %+v", tk.ID, tk)
		}
	}
	if len(evs) != 2 || evs[0].Type != "quota_hit" || evs[0].Bee != "dev" || evs[1].Type != "swarm" || evs[1].From != "dev" || evs[1].To != "bk" {
		t.Fatalf("events: %+v", evs)
	}
	if got := f.promptsTo("p-queen"); len(got) != 1 || !strings.Contains(got[0], "swarm") {
		t.Fatalf("queen: %q", got)
	}
	if len(f.notes) != 1 || !strings.Contains(f.notes[0], "swarm to bk") {
		t.Fatalf("notes: %v", f.notes)
	}

	Tick(f, cfg, st, t0.Add(2*time.Second)) // next tick: dispatched to the backup, not the exhausted bee
	if cell.Status != CellRunning {
		t.Fatalf("cell not dispatched to reserve: %+v", cell)
	}
	if got := f.promptsTo(bk.Agent); len(got) != 1 || !strings.Contains(got[0], "add login") {
		t.Fatalf("bk prompts: %q", got)
	}
	if got := f.promptsTo("p-dev"); len(got) != 1 {
		t.Fatalf("exhausted bee got more prompts: %q", got)
	}
}

func TestCellAddedAfterExhaustionGoesToReserve(t *testing.T) {
	f, cfg, st, _ := swarmFixture(t)
	f.screens["p-dev"] = agyQuotaScreen
	Tick(f, cfg, st, t0.Add(time.Second))
	late := &Cell{ID: 9, Title: "late", Bee: "dev", Status: CellTodo}
	st.Cells = append(st.Cells, late)
	Tick(f, cfg, st, t0.Add(2*time.Second))
	Tick(f, cfg, st, t0.Add(3*time.Second))
	if late.Bee != "bk" {
		t.Fatalf("late cell stayed on the exhausted bee: %+v", late)
	}
}

func TestQuotaWithoutReserveBlocks(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	r := cfg.Bees["dev"]
	r.Reserve = ""
	cfg.Bees["dev"] = r
	f.screens["p-dev"] = agyQuotaScreen
	Tick(f, cfg, st, t0.Add(time.Second))
	if cell.Status != CellBlocked || !strings.Contains(cell.Note, "no reserve") {
		t.Fatalf("cell: %+v", cell)
	}
}

func TestQuotaWhenReserveAlsoExhaustedBlocks(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	st.Bees["bk"] = &Bee{Bee: "bk", Agent: "p-bk", Harness: "omp", Exhausted: true}
	f.screens["p-dev"] = agyQuotaScreen
	Tick(f, cfg, st, t0.Add(time.Second))
	if cell.Status != CellBlocked || !strings.Contains(cell.Note, "out of quota too") {
		t.Fatalf("cell: %+v", cell)
	}
}

func TestQuotaTextIgnoredWhileWorking(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	f.status["p-dev"] = "working"
	f.screens["p-dev"] = agyQuotaScreen // stale text higher up the screen
	Tick(f, cfg, st, t0.Add(time.Second))
	if st.Bees["dev"].Exhausted || cell.Status != CellRunning {
		t.Fatalf("judged a working agent as exhausted: %+v", st.Bees["dev"])
	}
}

// Just after a dispatch or a reminder the bee still reads idle and its screen
// still holds the previous answer: no quota scan until the start grace is over.
func TestQuotaScanWaitsForTheStartGrace(t *testing.T) {
	for name, reminded := range map[string]bool{"dispatched": false, "reminded": true} {
		f, cfg, st, cell := swarmFixture(t)
		cell.SawWorking = false
		from := t0
		if reminded {
			from = t0.Add(time.Hour)
			cell.GraceSince = from
		}
		f.screens["p-dev"] = agyQuotaScreen
		Tick(f, cfg, st, from.Add(time.Second))
		if st.Bees["dev"].Exhausted {
			t.Fatalf("%s: old screen read as quota exhaustion", name)
		}
		Tick(f, cfg, st, from.Add(startGrace+time.Second))
		if !st.Bees["dev"].Exhausted {
			t.Fatalf("%s: exhaustion missed after the grace: %+v", name, cell)
		}
	}
}

func TestLastLinesSkipsBlankPadding(t *testing.T) {
	in := "old line\n\n\n" + agyQuotaScreen + "\n\n   \n\n"
	out := lastLines(in, 4)
	if strings.Contains(out, "old line") || !strings.Contains(out, "Individual quota reached") {
		t.Fatalf("got %q", out)
	}
	if hit, _ := (&Config{}).QuotaHit("agy", out); !hit {
		t.Fatal("quota text lost by lastLines")
	}
	if got := lastLines("a\nb", 5); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
}

func TestQuotaIgnoresBeeOutputAndDiffs(t *testing.T) {
	cfg := &Config{}
	cases := []struct {
		name, harness, screen string
	}{
		{"agy bullet reply", "agy", "● Added handling for \"quota exceeded\" on the status page."},
		{"omp bullet reply", "omp", "● Updated docs to explain usage limit and quota exceeded errors."},
		{"code fence", "omp", "```\nYou have hit your ChatGPT usage limit.\nIndividual quota reached.\n```"},
		{"tilde fence", "agy", "~~~\nquota exceeded\n~~~"},
		{"diff lines", "omp", "diff --git a/a.go b/a.go\n@@ -1,2 +1,2 @@\n  + return errors.New(\"quota exceeded\")\n  - return errors.New(\"usage limit\")"},
		{"numbered tool diff", "agy", "● Update(err.go)\n  ⎿  Updated err.go\n      12 + return errors.New(\"quota exceeded\")"},
		{"blockquote", "omp", "  > You exceeded your current quota"},
		{"boxed tool output", "omp", "┌─ output ─┐\n│ usage limit │\n└──────────┘"},
	}
	for _, c := range cases {
		if hit, resets := cfg.QuotaHit(c.harness, c.screen); hit {
			t.Errorf("%s: unexpected hit (resets=%q) for:\n%s", c.name, resets, c.screen)
		}
	}
}

func TestTickIgnoresQuotaWordsInBeeReply(t *testing.T) {
	f, cfg, st, cell := swarmFixture(t)
	f.screens["p-dev"] = strings.Join([]string{
		"● Update(docs/errors.md)",
		"  ⎿  Updated docs/errors.md with 2 additions",
		"      10 + Show \"quota exceeded\" or \"usage limit\" when the provider rejects a request.",
		"● I updated docs/errors.md to document quota exceeded and usage limit handling.",
	}, "\n")
	f.status["p-dev"] = "idle"
	f.gitOut["rev-list --count base111..HEAD"] = "1"
	f.gitOut["status --porcelain"] = ""
	f.gitOut["rev-parse --short HEAD"] = "abc1234"
	cell.SawWorking = true

	Tick(f, cfg, st, t0.Add(time.Second))

	if st.Bees["dev"].Exhausted {
		t.Fatalf("bee falsely marked exhausted: %+v", st.Bees["dev"])
	}
	if cell.Status != CellDone {
		t.Fatalf("cell should finish normally, got %+v", cell)
	}
}

func TestReviveClearsExhaustedAndKeepsComb(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(root, "state"))
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(repo, "hive.yaml")
	const yamlText = "version: 1\nproject: p\nrepo: %s\nqueen: {harness: omp}\nbees:\n  dev: {harness: agy, permissions: yolo, comb: true}\n"
	if err := os.WriteFile(cfgPath, []byte(fmt.Sprintf(yamlText, repo)), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Mutate(cfg.Project, cfgPath, true, func(st *State) error {
		st.Bees["dev"] = &Bee{
			Bee:           "dev",
			Agent:         "p-dev",
			Harness:       "agy",
			CWD:           "/wt/dev",
			Comb:          "/wt/dev",
			Branch:        "hive/dev-1",
			Exhausted:     true,
			ExhaustedNote: "out of quota, resets in 94h29m7s",
		}
		st.Cells = []*Cell{
			{ID: 1, Title: "blocked task", Bee: "dev", Status: CellBlocked, Note: "out of quota; no reserve configured for dev"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := cmdRevive([]string{"-c", cfgPath, "unknown"}); err == nil {
		t.Fatal("expected error for unknown bee")
	}
	if err := cmdRevive([]string{"-c", cfgPath, "dev"}); err != nil {
		t.Fatalf("cmdRevive: %v", err)
	}
	if err := cmdRevive([]string{"-c", cfgPath, "dev"}); err == nil || !strings.Contains(err.Error(), "not exhausted") {
		t.Fatalf("expected not-exhausted error on second revive, got %v", err)
	}

	st, err := View(cfg.Project)
	if err != nil {
		t.Fatal(err)
	}
	dev := st.Bees["dev"]
	if dev.Exhausted || dev.ExhaustedNote != "" {
		t.Fatalf("exhausted not cleared: %+v", dev)
	}
	if dev.Comb != "/wt/dev" || dev.Branch != "hive/dev-1" {
		t.Fatalf("comb lost: %+v", dev)
	}
	if st.Cells[0].Status != CellBlocked {
		t.Fatalf("blocked cell should stay blocked: %+v", st.Cells[0])
	}

	// A new todo cell dispatches to the revived bee.
	f := newFake()
	f.status["p-dev"] = "idle"
	f.gitOut["rev-parse HEAD"] = "base222"
	next := &Cell{ID: 2, Title: "next task", Bee: "dev", Status: CellTodo}
	st.Cells = append(st.Cells, next)
	Tick(f, cfg, st, t0)
	if next.Status != CellRunning {
		t.Fatalf("revived bee did not dispatch new cell: %+v", next)
	}
}

// A finished answer that quotes a quota phrase is not a quota screen: the
// screen counts only while the cell's work is missing or fails its checks.
func TestQuotaPhraseAndDeliveredWork(t *testing.T) {
	cases := []struct {
		name       string
		commits    string // commits since the cell started
		report     string // --no-commit: "fresh", "stale" or "missing"
		shared     bool
		verifyExit int // exit code of the verify command; -1 means none
		exhausted  bool
	}{
		{name: "commit", commits: "1", verifyExit: -1},
		{name: "commit and passing verify", commits: "1", verifyExit: 0},
		{name: "commit and failing verify", commits: "1", verifyExit: 1, exhausted: true},
		{name: "no commit yet", commits: "0", verifyExit: -1, exhausted: true},
		{name: "commit in a shared tree", commits: "1", shared: true, verifyExit: -1, exhausted: true},
		{name: "report written", report: "fresh", verifyExit: -1},
		{name: "report left from before", report: "stale", verifyExit: -1, exhausted: true},
		{name: "report missing", report: "missing", verifyExit: -1, exhausted: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, cfg, st, cell := swarmFixture(t)
			cell.SawWorking, cell.Parallel = true, c.shared
			gitState(f, c.commits, "abc1234", "")
			if c.report != "" {
				cell.NoCommit, cell.Report = true, filepath.Join(t.TempDir(), "report.md")
				if c.report != "missing" {
					mustWriteFile(t, cell.Report, []byte("done"), 0o644)
					written := t0.Add(time.Second)
					if c.report == "stale" {
						written = t0.Add(-time.Hour)
					}
					if err := os.Chtimes(cell.Report, written, written); err != nil {
						t.Fatal(err)
					}
					if c.report == "stale" {
						cell.ReportBefore = reportStamp(cell.Report) // as dispatch records it
					}
				}
			}
			if c.verifyExit >= 0 {
				check := "check"
				cell.Verify = &check
				f.verifyRes = map[string]fakeVerifyResult{"check": {exitCode: c.verifyExit}}
			}
			f.screens["p-dev"] = "Done. I added handling for quota exceeded to the API.\ndone"

			for i := 1; i <= 3; i++ {
				Tick(f, cfg, st, t0.Add(time.Duration(i)*time.Minute))
			}

			if got := st.Bees["dev"].Exhausted; got != c.exhausted {
				t.Fatalf("exhausted = %v, want %v; cell %+v", got, c.exhausted, cell)
			}
			if !c.exhausted && (cell.Status != CellDone || cell.Bee != "dev") {
				t.Fatalf("finished cell not closed: %+v", cell)
			}
		})
	}
}
