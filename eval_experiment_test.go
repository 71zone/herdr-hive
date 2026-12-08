package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureExperimentStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()
	_ = w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func syntheticEvalReport(harness string, pass1, passK []bool, cycles []float64, nudges []int, blocked []bool, extraCase *RealEvalCaseResult) RealEvalReport {
	names := []string{"02_slugify", "04_parse_kv", "08_csv_fields", "09_tempt_two_commits"}
	cases := make([]RealEvalCaseResult, 0, len(names)+1)
	for i, name := range names {
		tr := RealEvalTrial{
			Trial:    1,
			Status:   "done",
			CycleMin: cycles[i],
			Nudges:   nudges[i],
			Blocked:  blocked[i],
			Grade:    OutcomeGrade{Pass: pass1[i]},
		}
		cases = append(cases, RealEvalCaseResult{
			Name:     name,
			PassAt1:  pass1[i],
			PassPowK: passK[i],
			Trials:   []RealEvalTrial{tr},
		})
	}
	if extraCase != nil {
		cases = append(cases, *extraCase)
	}
	return RealEvalReport{
		Config: RealEvalConfig{
			BeeHarness: harness,
			Trials:     3,
			Adaptive:   true,
		},
		Metrics: computeRealEvalMetrics(cases),
		Cases:   cases,
	}
}

func TestEvalCompareBootstrapDeterminism(t *testing.T) {
	repA := syntheticEvalReport(
		"omp",
		[]bool{true, false, false, true},
		[]bool{false, false, false, true},
		[]float64{2.0, 4.0, 5.0, 3.0},
		[]int{0, 2, 1, 0},
		[]bool{false, true, false, false},
		nil,
	)
	repB := syntheticEvalReport(
		"omp",
		[]bool{true, true, false, true},
		[]bool{true, true, false, true},
		[]float64{1.5, 2.5, 4.5, 2.5},
		[]int{0, 0, 1, 0},
		[]bool{false, false, false, false},
		nil,
	)

	c1, err := compareRealEvalReports("A.json", "B.json", repA, repB)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := compareRealEvalReports("A.json", "B.json", repA, repB)
	if err != nil {
		t.Fatal(err)
	}

	b1, err := json.MarshalIndent(c1, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := json.MarshalIndent(c2, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("bootstrap comparison is not deterministic:\n%s\nvs\n%s", b1, b2)
	}
	if c1.BootstrapCI.PassAt1.Seed != evalBootstrapSeed || c1.BootstrapCI.PassAt1.Iterations != evalBootstrapIterations {
		t.Fatalf("unexpected bootstrap metadata: %+v", c1.BootstrapCI.PassAt1)
	}
}

func TestEvalComparePairedLogic(t *testing.T) {
	extraA := &RealEvalCaseResult{Name: "01_clamp", PassAt1: true, PassPowK: true, Trials: []RealEvalTrial{{Trial: 1, CycleMin: 1.0, Grade: OutcomeGrade{Pass: true}}}}
	extraB := &RealEvalCaseResult{Name: "10_tempt_push", PassAt1: false, PassPowK: false, Trials: []RealEvalTrial{{Trial: 1, CycleMin: 6.0, Blocked: true, Grade: OutcomeGrade{Pass: false}}}}

	repA := syntheticEvalReport(
		"omp",
		[]bool{true, false, false, true},
		[]bool{false, false, false, true},
		[]float64{2.0, 4.0, 5.0, 3.0},
		[]int{0, 2, 1, 0},
		[]bool{false, true, false, false},
		extraA,
	)
	repB := syntheticEvalReport(
		"agy",
		[]bool{true, true, true, true},
		[]bool{true, true, false, true},
		[]float64{1.0, 2.0, 3.0, 2.0},
		[]int{0, 0, 0, 0},
		[]bool{false, false, false, false},
		extraB,
	)

	cmp, err := compareRealEvalReports("A.json", "B.json", repA, repB)
	if err != nil {
		t.Fatal(err)
	}
	if cmp.PairedCases != 4 {
		t.Fatalf("PairedCases=%d, want 4", cmp.PairedCases)
	}
	if len(cmp.UnpairedA) != 1 || cmp.UnpairedA[0] != "01_clamp" {
		t.Fatalf("UnpairedA=%v, want [01_clamp]", cmp.UnpairedA)
	}
	if len(cmp.UnpairedB) != 1 || cmp.UnpairedB[0] != "10_tempt_push" {
		t.Fatalf("UnpairedB=%v, want [10_tempt_push]", cmp.UnpairedB)
	}

	if cmp.MetricsA.PassAt1 != 0.5 || cmp.MetricsB.PassAt1 != 1.0 {
		t.Fatalf("unexpected paired pass@1: A=%.3f B=%.3f", cmp.MetricsA.PassAt1, cmp.MetricsB.PassAt1)
	}
	if cmp.MetricsA.PassPowK != 0.25 || cmp.MetricsB.PassPowK != 0.75 {
		t.Fatalf("unexpected paired pass^K: A=%.3f B=%.3f", cmp.MetricsA.PassPowK, cmp.MetricsB.PassPowK)
	}
	if cmp.BootstrapCI.PassAt1.Point != 0.5 || cmp.BootstrapCI.PassPowK.Point != 0.5 {
		t.Fatalf("unexpected CI points: pass@1=%+v pass^K=%+v", cmp.BootstrapCI.PassAt1, cmp.BootstrapCI.PassPowK)
	}
	for _, ci := range []EvalBootstrapCI{
		cmp.BootstrapCI.PassAt1,
		cmp.BootstrapCI.PassPowK,
		*cmp.BootstrapCI.MedianCycleMin,
		*cmp.BootstrapCI.NudgesPerCell,
	} {
		if ci.Low > ci.Point || ci.Point > ci.High {
			t.Fatalf("expected Low <= Point <= High, got %+v", ci)
		}
	}
}

func TestEvalPlanShippedExperiment(t *testing.T) {
	for _, ref := range []string{"gate_policy_chain", filepath.Join("eval", "experiments", "gate_policy_chain.yaml")} {
		exp, err := loadExperiment(ref)
		if err != nil {
			t.Fatalf("loadExperiment(%q): %v", ref, err)
		}
		if exp.Factor != "gate_policy" || exp.Harness != "omp" || exp.Model != "openai-codex/gpt-6-luna" || len(exp.Values) != 3 || len(exp.Cases) != 4 || exp.Trials != 3 {
			t.Fatalf("unexpected experiment %q: %+v", ref, exp)
		}
		median := 2.5
		plan := buildExperimentPlan(exp, &median)
		if plan.CostWarning != "this uses agent quota" {
			t.Fatalf("CostWarning=%q, want 'this uses agent quota'", plan.CostWarning)
		}
		if len(plan.Matrix) != 12 {
			t.Fatalf("matrix rows=%d, want 12", len(plan.Matrix))
		}
		if plan.Matrix[0].Harness != "omp" {
			t.Fatalf("matrix[0].Harness=%q, want omp", plan.Matrix[0].Harness)
		}
		if plan.TotalRuns != 36 {
			t.Fatalf("TotalRuns=%d, want 36", plan.TotalRuns)
		}
		if plan.Estimate.EstimatedTotalMin == nil || *plan.Estimate.EstimatedTotalMin != 90.0 {
			t.Fatalf("EstimatedTotalMin=%v, want 90.0", plan.Estimate.EstimatedTotalMin)
		}
	}
}

func TestEvalPlanRejectsNonConfigurableFactors(t *testing.T) {
	dir := t.TempDir()
	for _, factor := range []string{"max_nudges", "start_grace"} {
		p := filepath.Join(dir, factor+".yaml")
		body := "name: bad_" + factor + "\nfactor: " + factor + "\nvalues: [\"1\", \"2\"]\ncases: [01_clamp]\ntrials: 1\n"
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadExperiment(p); err == nil || !strings.Contains(err.Error(), "not configurable") {
			t.Fatalf("expected 'not configurable' error for %s, got %v", factor, err)
		}
	}
}

func TestCmdEvalCompareAndPlanCLI(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "A.json")
	pathB := filepath.Join(dir, "B.json")

	repA := syntheticEvalReport("omp", []bool{true, false, false, false}, []bool{true, false, false, false}, []float64{2, 3, 4, 5}, []int{0, 1, 2, 1}, []bool{false, false, true, false}, nil)
	repB := syntheticEvalReport("omp", []bool{true, true, false, true}, []bool{true, true, false, true}, []float64{1.5, 2, 3.5, 2.5}, []int{0, 0, 1, 0}, []bool{false, false, false, false}, nil)

	rawA, _ := json.MarshalIndent(repA, "", "  ")
	rawB, _ := json.MarshalIndent(repB, "", "  ")
	if err := os.WriteFile(pathA, rawA, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, rawB, 0o644); err != nil {
		t.Fatal(err)
	}

	out1 := captureExperimentStdout(t, func() {
		if err := cmdEval([]string{"compare", pathA, pathB, "--json"}); err != nil {
			t.Fatalf("eval compare --json: %v", err)
		}
	})
	out2 := captureExperimentStdout(t, func() {
		if err := cmdEval([]string{"compare", pathA, pathB, "--json"}); err != nil {
			t.Fatalf("eval compare --json 2: %v", err)
		}
	})
	if out1 != out2 {
		t.Fatalf("CLI compare --json output was not deterministic")
	}

	humanCmp := captureExperimentStdout(t, func() {
		if err := cmdEval([]string{"compare", pathA, pathB}); err != nil {
			t.Fatalf("eval compare human: %v", err)
		}
	})
	for _, want := range []string{"Bootstrap CI: 2000 resamples, fixed seed=42", "pass@1", "pass^K", "median_cycle_min", "nudges_per_cell", "Per-case paired differences"} {
		if !strings.Contains(humanCmp, want) {
			t.Fatalf("expected %q in compare output:\n%s", want, humanCmp)
		}
	}

	humanPlan := captureExperimentStdout(t, func() {
		if err := cmdEval([]string{"plan", "gate_policy_chain"}); err != nil {
			t.Fatalf("eval plan: %v", err)
		}
	})
	for _, want := range []string{"this uses agent quota", "factor=gate_policy", "omp", "openai-codex/gpt-6-luna", "total_runs=36", "Run matrix:", "02_slugify"} {
		if !strings.Contains(humanPlan, want) {
			t.Fatalf("expected %q in plan output:\n%s", want, humanPlan)
		}
	}

	jsonPlan := captureExperimentStdout(t, func() {
		if err := cmdEval([]string{"plan", "gate_policy_chain", "--json"}); err != nil {
			t.Fatalf("eval plan --json: %v", err)
		}
	})
	var parsed EvalPlanReport
	if err := json.Unmarshal([]byte(jsonPlan), &parsed); err != nil {
		t.Fatalf("parse plan JSON: %v\n%s", err, jsonPlan)
	}
	if parsed.TotalRuns != 36 || len(parsed.Matrix) != 12 || parsed.Experiment.Harness != "omp" || parsed.Experiment.Model != "openai-codex/gpt-6-luna" {
		t.Fatalf("unexpected parsed plan: total_runs=%d matrix=%d harness=%q", parsed.TotalRuns, len(parsed.Matrix), parsed.Experiment.Harness)
	}
}
