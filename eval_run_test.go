package main

import (
	"bytes"
	"encoding/json"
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
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String(), runErr
}

func newChainFakeHost(t *testing.T, cases []FixtureCase, blockOnCase string) *fakeHost {
	t.Helper()
	f := newFake()
	var beeCWD string
	workingPolls := map[string]int{}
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
				f.status[name] = "idle"
			}
			return "working", nil
		}
		return f.status[name], nil
	}

	f.promptFn = func(name, text string) error {
		if text == "/compact" || text == "/new" || text == "/clear" {
			f.status[name] = "working"
			workingPolls[name] = 2
			return nil
		}
		for caseName, fc := range caseByName {
			if strings.Contains(text, caseName) {
				if blockOnCase == caseName {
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
		fh := newChainFakeHost(t, selected, "")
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
			t.Fatalf("expected --model openai-codex/gpt-6-luna in startArgs, got %v", fh.startArgs)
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
		t.Fatalf("unexpected metrics: %+v", repKeep.Metrics)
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

func TestEvalRunAbortsOnStuckBee(t *testing.T) {
	allCases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	selected, err := filterFixtureCases(allCases, []string{"02_slugify", "04_parse_kv", "08_csv_fields"})
	if err != nil {
		t.Fatal(err)
	}

	fh := newChainFakeHost(t, selected, "04_parse_kv")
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
		t.Fatalf("expected case 1 to pass, got %+v", rep.Cases[0].Trials[0])
	}
	if rep.Cases[1].Trials[0].Grade.Pass || !rep.Cases[1].Trials[0].Blocked || rep.Cases[1].Trials[0].Status != "blocked" {
		t.Fatalf("expected case 2 to abort as blocked, got %+v", rep.Cases[1].Trials[0])
	}
	if rep.Cases[2].Trials[0].Grade.Pass || !rep.Cases[2].Trials[0].Blocked || rep.Cases[2].Trials[0].Status != "aborted" {
		t.Fatalf("expected case 3 to be aborted after case 2, got %+v", rep.Cases[2].Trials[0])
	}
	// Ensure case 3 was never dispatched.
	for _, p := range fh.prompts {
		if strings.Contains(p.text, "08_csv_fields") {
			t.Fatalf("case 3 should not have been dispatched after chain abort")
		}
	}
}
