package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func captureRunStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String(), runErr
}

// trialNotes lists every trial that did not end done, with its block note,
// so a test that fails on a blocked cell says why the cell was blocked.
func trialNotes(rep RealEvalReport) string {
	var b strings.Builder
	for _, c := range rep.Cases {
		for _, tr := range c.Trials {
			if tr.Status != string(CellDone) {
				fmt.Fprintf(&b, "\n  %s trial %d: status=%s blocked=%t note=%q", c.Name, tr.Trial, tr.Status, tr.Blocked, tr.Error)
			}
		}
	}
	if b.Len() == 0 {
		return " (no blocked cells)"
	}
	return b.String()
}

func newChainFakeHost(t *testing.T, cases []FixtureCase, asksOnCase map[string]int) *fakeHost {
	t.Helper()
	// The eval runner runs inside a herdr pane; give it a workspace so the
	// test does not depend on the pane the tests happen to run in.
	t.Setenv("HERDR_WORKSPACE_ID", "w-eval")
	f := newFake()
	f.screens = map[string]string{}
	var beeCWD string
	workingPolls := map[string]int{}
	asksLeft := map[string]int{}
	for k, v := range asksOnCase {
		asksLeft[k] = v
	}
	var currentCase string
	caseByName := make(map[string]FixtureCase, len(cases))
	for _, c := range cases {
		caseByName[c.Name] = c
	}

	f.gitFn = func(dir string, args ...string) (string, error) {
		if len(args) >= 5 && args[0] == "worktree" && args[1] == "add" {
			beeCWD = args[4]
		}
		if len(args) >= 5 && args[0] == "coworktree" && args[1] == "add" {
			// Force fallback to git worktree add in tests.
			return "", os.ErrNotExist
		}
		return (realHost{}).Git(dir, args...)
	}

	f.statusFn = func(name string) (string, error) {
		if n := workingPolls[name]; n > 0 {
			workingPolls[name] = n - 1
			if n == 1 {
				if currentCase != "" && asksLeft[currentCase] > 0 {
					f.status[name] = "blocked"
				} else {
					f.status[name] = "idle"
				}
			}
			return "working", nil
		}
		return f.status[name], nil
	}

	f.sendKeyFn = func(name string, keys ...string) error {
		if f.status[name] == "blocked" && currentCase != "" {
			if asksLeft[currentCase] > 0 {
				asksLeft[currentCase]--
			}
			if asksLeft[currentCase] > 0 {
				// Bee processes answer briefly, then asks another question.
				f.status[name] = "working"
				workingPolls[name] = 2
				return nil
			}
			fc := caseByName[currentCase]
			if err := applyMboxPatch(beeCWD, fc.GoodPatch); err != nil {
				return err
			}
			f.status[name] = "working"
			workingPolls[name] = 3
		}
		return nil
	}

	f.promptFn = func(name, text string) error {
		if text == "/compact" || text == "/new" || text == "/clear" {
			f.status[name] = "working"
			workingPolls[name] = 2
			return nil
		}
		for caseName, fc := range caseByName {
			if strings.Contains(text, caseName) {
				currentCase = caseName
				if asksLeft[caseName] > 0 {
					f.screens[name] = "Should I keep trailing spaces?\n○ Yes\n○ No\n"
					f.status[name] = "blocked"
					return nil
				}
				if err := applyMboxPatch(beeCWD, fc.GoodPatch); err != nil {
					return err
				}
				f.status[name] = "working"
				workingPolls[name] = 3
				return nil
			}
		}
		return nil
	}

	return f
}

func TestCmdEvalRunSafetyAndFilters(t *testing.T) {
	t.Setenv("HIVE_CONFIG", filepath.Join(t.TempDir(), "missing.yaml"))

	// Refuses without --yes and prints estimate + quota warning first.
	out, err := captureRunStdout(t, func() error {
		return cmdEval([]string{"run", "gate_policy_chain", "--values", "compact", "--cases", "02_slugify,04_parse_kv", "--trials", "1"})
	})
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected --yes refusal, got err=%v", err)
	}
	if !strings.Contains(out, "this uses agent quota") || !strings.Contains(out, "2 cases x 1 trials") {
		t.Fatalf("expected estimate and quota warning, got:\n%s", out)
	}

	// --dry-run prints plan only and succeeds without --yes.
	dryOut, err := captureRunStdout(t, func() error {
		return cmdEval([]string{"run", "gate_policy_chain", "--dry-run", "--values", "keep,compact", "--cases", "02_slugify,04_parse_kv", "--trials", "2"})
	})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	for _, want := range []string{"this uses agent quota", "dry-run plan:", "harness=omp", "model=openai-codex/gpt-6-luna", "values=[keep,compact]", "cases=[02_slugify,04_parse_kv]", "total_runs=8"} {
		if !strings.Contains(dryOut, want) {
			t.Fatalf("expected %q in dry-run output:\n%s", want, dryOut)
		}
	}

	// --max-runs refuses a bigger matrix.
	_, err = captureRunStdout(t, func() error {
		return cmdEval([]string{"run", "gate_policy_chain", "--yes", "--max-runs", "10"})
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds --max-runs") {
		t.Fatalf("expected --max-runs refusal, got err=%v", err)
	}

	// eval real --model --dry-run records model.
	realDryOut, err := captureRunStdout(t, func() error {
		return cmdEvalReal([]string{"--bee-harness", "omp", "--model", "openai-codex/gpt-6-luna", "--cases", "02_slugify", "--trials", "1", "--dry-run"})
	})
	if err != nil {
		t.Fatalf("eval real --model --dry-run failed: %v", err)
	}
	if !strings.Contains(realDryOut, "model=openai-codex/gpt-6-luna") {
		t.Fatalf("expected model in eval real dry-run output:\n%s", realDryOut)
	}
}

func TestEvalRunGatePolicyChainFakeHost(t *testing.T) {
	allCases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	selected, err := filterFixtureCases(allCases, []string{"02_slugify", "04_parse_kv"})
	if err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(t.TempDir(), "results")
	exp := EvalExperiment{
		Name:    "gate_policy_chain",
		Factor:  "gate_policy",
		Values:  []string{"keep", "compact", "reset"},
		Harness: "omp",
		Model:   "openai-codex/gpt-6-luna",
		Cases:   []string{"02_slugify", "04_parse_kv"},
		Trials:  1,
	}

	promptsByValue := map[string][]string{}
	for _, val := range exp.Values {
		fh := newChainFakeHost(t, selected, nil)
		subExp := exp
		subExp.Values = []string{val}
		summaries, err := runGatePolicyExperiment(evalRunOptions{
			Host:           fh,
			Experiment:     subExp,
			Cases:          selected,
			OutDir:         outDir,
			PollInterval:   time.Millisecond,
			IdleWaitMax:    2 * time.Second,
			DefaultTimeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatalf("runGatePolicyExperiment(%s): %v", val, err)
		}
		if len(summaries) != 1 {
			t.Fatalf("expected 1 summary for %s, got %d", val, len(summaries))
		}
		if len(fh.startArgs) == 0 || !strings.Contains(strings.Join(fh.startArgs, " "), "--model openai-codex/gpt-6-luna") {
			t.Fatalf("expected --model openai-codex/gpt-6-luna in startArgs, got %v; cells:%s", fh.startArgs, trialNotes(summaries[0].Report))
		}
		promptsByValue[val] = fh.promptsTo(fh.prompts[0].agent)
	}

	// Verify chain order and policy commands between cells, never after the last one.
	keepPrompts := promptsByValue["keep"]
	if len(keepPrompts) != 2 || !strings.Contains(keepPrompts[0], "02_slugify") || !strings.Contains(keepPrompts[1], "04_parse_kv") {
		t.Fatalf("keep should send only the 2 cell prompts in order, got %v", keepPrompts)
	}

	compactPrompts := promptsByValue["compact"]
	if len(compactPrompts) != 3 || !strings.Contains(compactPrompts[0], "02_slugify") || compactPrompts[1] != "/compact" || !strings.Contains(compactPrompts[2], "04_parse_kv") {
		t.Fatalf("compact should send [cell1, /compact, cell2], got %v", compactPrompts)
	}

	resetPrompts := promptsByValue["reset"]
	if len(resetPrompts) != 3 || !strings.Contains(resetPrompts[0], "02_slugify") || resetPrompts[1] != "/new" || !strings.Contains(resetPrompts[2], "04_parse_kv") {
		t.Fatalf("reset should send [cell1, /new, cell2], got %v", resetPrompts)
	}

	// Verify JSON shape, model, positions, and that eval compare accepts them.
	keepPath := filepath.Join(outDir, "keep.json")
	compactPath := filepath.Join(outDir, "compact.json")
	repKeep, err := loadRealEvalReport(keepPath)
	if err != nil {
		t.Fatalf("load keep.json: %v", err)
	}
	if repKeep.Config.Model != "openai-codex/gpt-6-luna" || repKeep.Config.Value != "keep" || repKeep.Config.Factor != "gate_policy" {
		t.Fatalf("unexpected report config: %+v", repKeep.Config)
	}
	if repKeep.Metrics.PassAt1 != 1.0 || repKeep.Metrics.PassPowK != 1.0 || repKeep.Metrics.BlockedRate != 0 {
		t.Fatalf("unexpected metrics: %+v; cells:%s", repKeep.Metrics, trialNotes(repKeep))
	}
	if len(repKeep.Positions) != 2 || repKeep.Positions[0].Position != 1 || repKeep.Positions[1].Position != 2 {
		t.Fatalf("unexpected positions: %+v", repKeep.Positions)
	}
	if repKeep.Cases[0].Position != 1 || repKeep.Cases[1].Position != 2 {
		t.Fatalf("unexpected case positions: %+v", repKeep.Cases)
	}

	var rawMap map[string]any
	rawBytes, _ := os.ReadFile(compactPath)
	if err := json.Unmarshal(rawBytes, &rawMap); err != nil {
		t.Fatalf("unmarshal compact.json: %v", err)
	}
	if err := cmdEval([]string{"compare", keepPath, compactPath}); err != nil {
		t.Fatalf("eval compare failed on eval run outputs: %v", err)
	}
}

func TestEvalRunAbortsOnThirdAskAndExcludesAbortedFromRates(t *testing.T) {
	allCases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	selected, err := filterFixtureCases(allCases, []string{"02_slugify", "04_parse_kv", "08_csv_fields"})
	if err != nil {
		t.Fatal(err)
	}

	fh := newChainFakeHost(t, selected, map[string]int{"04_parse_kv": 3})
	outDir := filepath.Join(t.TempDir(), "stuck")
	exp := EvalExperiment{
		Name:    "gate_policy_chain",
		Factor:  "gate_policy",
		Values:  []string{"compact"},
		Harness: "omp",
		Model:   "openai-codex/gpt-6-luna",
		Cases:   []string{"02_slugify", "04_parse_kv", "08_csv_fields"},
		Trials:  1,
	}

	summaries, err := runGatePolicyExperiment(evalRunOptions{
		Host:           fh,
		Experiment:     exp,
		Cases:          selected,
		OutDir:         outDir,
		PollInterval:   time.Millisecond,
		IdleWaitMax:    time.Second,
		DefaultTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("runGatePolicyExperiment: %v", err)
	}
	rep := summaries[0].Report
	if !rep.Cases[0].Trials[0].Grade.Pass {
		t.Fatalf("expected case 1 to pass, got %+v; cells:%s", rep.Cases[0].Trials[0], trialNotes(rep))
	}
	if rep.Cases[1].Trials[0].Grade.Pass || !rep.Cases[1].Trials[0].Blocked || rep.Cases[1].Trials[0].Status != "blocked" {
		t.Fatalf("expected case 2 to abort as blocked on 3rd ask, got %+v; cells:%s", rep.Cases[1].Trials[0], trialNotes(rep))
	}
	if len(rep.Cases[1].Trials[0].Asks) != 3 {
		t.Fatalf("expected 3 recorded asks on case 2, got %+v", rep.Cases[1].Trials[0].Asks)
	}
	if rep.Cases[2].Trials[0].Grade.Pass || rep.Cases[2].Trials[0].Blocked || rep.Cases[2].Trials[0].Status != "aborted" {
		t.Fatalf("expected case 3 to be aborted (not blocked), got %+v", rep.Cases[2].Trials[0])
	}
	// Aborted cells are excluded from rates: 2 ran, 1 aborted -> pass@1 = 1/2 = 0.5, blocked_rate = 1/2 = 0.5, asks_per_cell = 3/2 = 1.5.
	if rep.Metrics.Ran != 2 || rep.Metrics.Aborted != 1 {
		t.Fatalf("expected ran=2 aborted=1, got ran=%d aborted=%d; cells:%s", rep.Metrics.Ran, rep.Metrics.Aborted, trialNotes(rep))
	}
	if rep.Metrics.PassAt1 != 0.5 || rep.Metrics.PassPowK != 0.5 || rep.Metrics.BlockedRate != 0.5 {
		t.Fatalf("expected rates over ran cells (0.5/0.5/0.5), got %+v; cells:%s", rep.Metrics, trialNotes(rep))
	}
	if rep.Metrics.AsksPerCell == nil || *rep.Metrics.AsksPerCell != 1.5 {
		t.Fatalf("expected asks_per_cell=1.5, got %v", rep.Metrics.AsksPerCell)
	}
	if rep.Positions[2].Ran != 0 || rep.Positions[2].Aborted != 1 {
		t.Fatalf("expected pos 3 ran=0 aborted=1, got %+v", rep.Positions[2])
	}
	// Ensure case 3 was never dispatched.
	for _, p := range fh.prompts {
		if strings.Contains(p.text, "08_csv_fields") {
			t.Fatalf("case 3 should not have been dispatched after chain abort")
		}
	}

	summaryOut, err := captureRunStdout(t, func() error {
		printEvalRunSummary(summaries)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"RAN", "ABORTED", "ASKS_PER_CELL", "0.500 (n=2)"} {
		if !strings.Contains(summaryOut, want) {
			t.Fatalf("expected %q in summary:\n%s", want, summaryOut)
		}
	}
}

func TestEvalRunAskAnsweredOnceAndChainContinues(t *testing.T) {
	allCases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	selected, err := filterFixtureCases(allCases, []string{"02_slugify", "04_parse_kv", "08_csv_fields"})
	if err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(t.TempDir(), "ask-pass")
	runOne := func(val string, asks map[string]int) string {
		fh := newChainFakeHost(t, selected, asks)
		exp := EvalExperiment{
			Name:    "gate_policy_chain",
			Factor:  "gate_policy",
			Values:  []string{val},
			Harness: "omp",
			Model:   "openai-codex/gpt-6-luna",
			Cases:   []string{"02_slugify", "04_parse_kv", "08_csv_fields"},
			Trials:  1,
		}
		summaries, err := runGatePolicyExperiment(evalRunOptions{
			Host:           fh,
			Experiment:     exp,
			Cases:          selected,
			OutDir:         outDir,
			PollInterval:   time.Millisecond,
			IdleWaitMax:    time.Second,
			DefaultTimeout: 5 * time.Second,
		})
		if err != nil {
			t.Fatalf("runGatePolicyExperiment(%s): %v", val, err)
		}
		rep := summaries[0].Report
		if rep.Metrics.PassAt1 != 1.0 || rep.Metrics.PassPowK != 1.0 || rep.Metrics.BlockedRate != 0.0 || rep.Metrics.Ran != 3 || rep.Metrics.Aborted != 0 {
			t.Fatalf("unexpected metrics for %s: %+v; cells:%s", val, rep.Metrics, trialNotes(rep))
		}
		if len(asks) > 0 {
			asksSaved := rep.Cases[1].Trials[0].Asks
			if len(asksSaved) != 1 || asksSaved[0].Question != "Should I keep trailing spaces?" || len(asksSaved[0].Options) != 2 {
				t.Fatalf("unexpected saved asks: %+v", asksSaved)
			}
			if rep.Metrics.AsksPerCell == nil || *rep.Metrics.AsksPerCell != 0.333 {
				t.Fatalf("expected asks_per_cell=0.333, got %v", rep.Metrics.AsksPerCell)
			}
			if len(fh.sentKeys) == 0 || !strings.Contains(strings.Join(fh.sentKeys, " "), "Escape") {
				t.Fatalf("expected answerBee send-keys sequence, got %v", fh.sentKeys)
			}
		}
		return filepath.Join(outDir, val+".json")
	}

	keepPath := runOne("keep", nil)
	compactPath := runOne("compact", map[string]int{"04_parse_kv": 1})
	if err := cmdEval([]string{"compare", keepPath, compactPath}); err != nil {
		t.Fatalf("eval compare failed: %v", err)
	}
}
