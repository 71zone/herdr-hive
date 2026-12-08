package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"gopkg.in/yaml.v3"
)

//go:embed eval/experiments/*.yaml
var evalExperimentsFS embed.FS

const (
	evalBootstrapSeed       int64 = 42
	evalBootstrapIterations       = 2000
)

type EvalBootstrapCI struct {
	Point      float64 `json:"point"`
	Low        float64 `json:"low"`
	High       float64 `json:"high"`
	Seed       int64   `json:"seed"`
	Iterations int     `json:"iterations"`
}

type EvalBootstrapSet struct {
	PassAt1        EvalBootstrapCI  `json:"pass_at_1"`
	PassPowK       EvalBootstrapCI  `json:"pass_pow_k"`
	MedianCycleMin *EvalBootstrapCI `json:"median_cycle_min"`
	NudgesPerCell  *EvalBootstrapCI `json:"nudges_per_cell"`
}

type EvalCaseDiff struct {
	Name           string   `json:"name"`
	APassAt1       bool     `json:"a_pass_at_1"`
	BPassAt1       bool     `json:"b_pass_at_1"`
	PassAt1Diff    int      `json:"pass_at_1_diff"`
	APassPowK      bool     `json:"a_pass_pow_k"`
	BPassPowK      bool     `json:"b_pass_pow_k"`
	PassPowKDiff   int      `json:"pass_pow_k_diff"`
	ACycleMin      *float64 `json:"a_cycle_min"`
	BCycleMin      *float64 `json:"b_cycle_min"`
	CycleMinDiff   *float64 `json:"cycle_min_diff"`
	ANudgesPerCell *float64 `json:"a_nudges_per_cell"`
	BNudgesPerCell *float64 `json:"b_nudges_per_cell"`
	NudgesDiff     *float64 `json:"nudges_diff"`
	ABlockedRate   float64  `json:"a_blocked_rate"`
	BBlockedRate   float64  `json:"b_blocked_rate"`
	BlockedDiff    float64  `json:"blocked_diff"`
}

type EvalCompareReport struct {
	FileA       string           `json:"file_a"`
	FileB       string           `json:"file_b"`
	ConfigA     RealEvalConfig   `json:"config_a"`
	ConfigB     RealEvalConfig   `json:"config_b"`
	PairedCases int              `json:"paired_cases"`
	UnpairedA   []string         `json:"unpaired_a,omitempty"`
	UnpairedB   []string         `json:"unpaired_b,omitempty"`
	MetricsA    RealEvalMetrics  `json:"metrics_a"`
	MetricsB    RealEvalMetrics  `json:"metrics_b"`
	BootstrapCI EvalBootstrapSet `json:"bootstrap_ci"`
	Cases       []EvalCaseDiff   `json:"cases"`
}

func loadRealEvalReport(path string) (RealEvalReport, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return RealEvalReport{}, err
	}
	var rep RealEvalReport
	if err := json.Unmarshal(b, &rep); err != nil {
		return RealEvalReport{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return rep, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func summarizeCaseTrials(c RealEvalCaseResult) (cycleMin, nudges *float64, blockedRate float64) {
	var sumCycle float64
	var sumNudges int
	var blocked int
	var ran int
	for _, tr := range c.Trials {
		if tr.Status == "aborted" {
			continue
		}
		ran++
		sumCycle += tr.CycleMin
		sumNudges += tr.Nudges
		if tr.Blocked {
			blocked++
		}
	}
	if ran == 0 {
		return nil, nil, 0
	}
	n := float64(ran)
	mc := round3(sumCycle / n)
	mn := round3(float64(sumNudges) / n)
	return &mc, &mn, round3(float64(blocked) / n)
}

func medianSlice(vals []float64) float64 {
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	return percentile(s, 0.5)
}

func bootstrapMeanDiffCI(diffs []float64, seed int64, iters int) EvalBootstrapCI {
	if len(diffs) == 0 {
		return EvalBootstrapCI{Seed: seed, Iterations: iters}
	}
	var sum float64
	for _, d := range diffs {
		sum += d
	}
	point := round3(sum / float64(len(diffs)))

	rng := rand.New(rand.NewSource(seed))
	samples := make([]float64, iters)
	n := len(diffs)
	for i := 0; i < iters; i++ {
		var s float64
		for j := 0; j < n; j++ {
			s += diffs[rng.Intn(n)]
		}
		samples[i] = s / float64(n)
	}
	sort.Float64s(samples)
	return EvalBootstrapCI{
		Point:      point,
		Low:        round3(percentile(samples, 0.025)),
		High:       round3(percentile(samples, 0.975)),
		Seed:       seed,
		Iterations: iters,
	}
}

func bootstrapMedianPairDiffCI(aVals, bVals []float64, seed int64, iters int) *EvalBootstrapCI {
	if len(aVals) == 0 || len(aVals) != len(bVals) {
		return nil
	}
	point := round3(medianSlice(bVals) - medianSlice(aVals))

	rng := rand.New(rand.NewSource(seed))
	samples := make([]float64, iters)
	n := len(aVals)
	aDraw := make([]float64, n)
	bDraw := make([]float64, n)
	for i := 0; i < iters; i++ {
		for j := 0; j < n; j++ {
			idx := rng.Intn(n)
			aDraw[j] = aVals[idx]
			bDraw[j] = bVals[idx]
		}
		samples[i] = medianSlice(bDraw) - medianSlice(aDraw)
	}
	sort.Float64s(samples)
	return &EvalBootstrapCI{
		Point:      point,
		Low:        round3(percentile(samples, 0.025)),
		High:       round3(percentile(samples, 0.975)),
		Seed:       seed,
		Iterations: iters,
	}
}

func compareRealEvalReports(fileA, fileB string, repA, repB RealEvalReport) (EvalCompareReport, error) {
	bByName := make(map[string]RealEvalCaseResult, len(repB.Cases))
	for _, c := range repB.Cases {
		bByName[c.Name] = c
	}
	aSeen := make(map[string]bool, len(repA.Cases))

	var pairedA, pairedB []RealEvalCaseResult
	var unpairedA []string
	var diffs []EvalCaseDiff

	for _, ca := range repA.Cases {
		aSeen[ca.Name] = true
		cb, ok := bByName[ca.Name]
		if !ok {
			unpairedA = append(unpairedA, ca.Name)
			continue
		}
		pairedA = append(pairedA, ca)
		pairedB = append(pairedB, cb)

		aCycle, aNudges, aBlocked := summarizeCaseTrials(ca)
		bCycle, bNudges, bBlocked := summarizeCaseTrials(cb)

		var cycleDiff, nudgesDiff *float64
		if aCycle != nil && bCycle != nil {
			d := round3(*bCycle - *aCycle)
			cycleDiff = &d
		}
		if aNudges != nil && bNudges != nil {
			d := round3(*bNudges - *aNudges)
			nudgesDiff = &d
		}
		diffs = append(diffs, EvalCaseDiff{
			Name:           ca.Name,
			APassAt1:       ca.PassAt1,
			BPassAt1:       cb.PassAt1,
			PassAt1Diff:    boolToInt(cb.PassAt1) - boolToInt(ca.PassAt1),
			APassPowK:      ca.PassPowK,
			BPassPowK:      cb.PassPowK,
			PassPowKDiff:   boolToInt(cb.PassPowK) - boolToInt(ca.PassPowK),
			ACycleMin:      aCycle,
			BCycleMin:      bCycle,
			CycleMinDiff:   cycleDiff,
			ANudgesPerCell: aNudges,
			BNudgesPerCell: bNudges,
			NudgesDiff:     nudgesDiff,
			ABlockedRate:   aBlocked,
			BBlockedRate:   bBlocked,
			BlockedDiff:    round3(bBlocked - aBlocked),
		})
	}

	var unpairedB []string
	for _, cb := range repB.Cases {
		if !aSeen[cb.Name] {
			unpairedB = append(unpairedB, cb.Name)
		}
	}

	if len(diffs) == 0 {
		return EvalCompareReport{}, fmt.Errorf("no paired cases found between %s and %s", fileA, fileB)
	}

	pass1Diffs := make([]float64, len(diffs))
	passKDiffs := make([]float64, len(diffs))
	var nudgesDiffs, aCycles, bCycles []float64
	for i, d := range diffs {
		pass1Diffs[i] = float64(d.PassAt1Diff)
		passKDiffs[i] = float64(d.PassPowKDiff)
		if d.NudgesDiff != nil {
			nudgesDiffs = append(nudgesDiffs, *d.NudgesDiff)
		}
		if d.ACycleMin != nil && d.BCycleMin != nil {
			aCycles = append(aCycles, *d.ACycleMin)
			bCycles = append(bCycles, *d.BCycleMin)
		}
	}

	var nudgesCI *EvalBootstrapCI
	if len(nudgesDiffs) > 0 {
		ci := bootstrapMeanDiffCI(nudgesDiffs, evalBootstrapSeed, evalBootstrapIterations)
		nudgesCI = &ci
	}

	return EvalCompareReport{
		FileA:       fileA,
		FileB:       fileB,
		ConfigA:     repA.Config,
		ConfigB:     repB.Config,
		PairedCases: len(diffs),
		UnpairedA:   unpairedA,
		UnpairedB:   unpairedB,
		MetricsA:    computeRealEvalMetrics(pairedA),
		MetricsB:    computeRealEvalMetrics(pairedB),
		BootstrapCI: EvalBootstrapSet{
			PassAt1:        bootstrapMeanDiffCI(pass1Diffs, evalBootstrapSeed, evalBootstrapIterations),
			PassPowK:       bootstrapMeanDiffCI(passKDiffs, evalBootstrapSeed, evalBootstrapIterations),
			MedianCycleMin: bootstrapMedianPairDiffCI(aCycles, bCycles, evalBootstrapSeed, evalBootstrapIterations),
			NudgesPerCell:  nudgesCI,
		},
		Cases: diffs,
	}, nil
}

func formatOptFloat(p *float64) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.3f", *p)
}

func formatOptDiff(p *float64) string {
	if p == nil {
		return "n/a"
	}
	return fmt.Sprintf("%+.3f", *p)
}

func formatCISummary(ci *EvalBootstrapCI) string {
	if ci == nil {
		return "n/a"
	}
	return fmt.Sprintf("%+.3f [95%% CI %+.3f, %+.3f]", ci.Point, ci.Low, ci.High)
}

func cmdEvalCompare(args []string) error {
	c := newCommon("eval compare")
	asJSON := c.fs.Bool("json", false, "output JSON")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return fmt.Errorf("usage: hive eval compare A.json B.json [--json]")
	}
	repA, err := loadRealEvalReport(pos[0])
	if err != nil {
		return err
	}
	repB, err := loadRealEvalReport(pos[1])
	if err != nil {
		return err
	}
	cmpRep, err := compareRealEvalReports(pos[0], pos[1], repA, repB)
	if err != nil {
		return err
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(cmpRep)
	}

	fmt.Printf("A: %s (harness=%s trials=%d adaptive=%v)\n", cmpRep.FileA, cmpRep.ConfigA.BeeHarness, cmpRep.ConfigA.Trials, cmpRep.ConfigA.Adaptive)
	fmt.Printf("B: %s (harness=%s trials=%d adaptive=%v)\n", cmpRep.FileB, cmpRep.ConfigB.BeeHarness, cmpRep.ConfigB.Trials, cmpRep.ConfigB.Adaptive)
	fmt.Printf("Paired cases: %d", cmpRep.PairedCases)
	if len(cmpRep.UnpairedA) > 0 || len(cmpRep.UnpairedB) > 0 {
		fmt.Printf(" (unpaired A=%v B=%v)", cmpRep.UnpairedA, cmpRep.UnpairedB)
	}
	fmt.Println()
	fmt.Printf("Bootstrap CI: %d resamples, fixed seed=%d\n\n", evalBootstrapIterations, evalBootstrapSeed)

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "METRIC\tA\tB\tDIFF (B-A) & 95% CI")
	fmt.Fprintf(tw, "pass@1\t%.3f\t%.3f\t%s\n", cmpRep.MetricsA.PassAt1, cmpRep.MetricsB.PassAt1, formatCISummary(&cmpRep.BootstrapCI.PassAt1))
	fmt.Fprintf(tw, "pass^K\t%.3f\t%.3f\t%s\n", cmpRep.MetricsA.PassPowK, cmpRep.MetricsB.PassPowK, formatCISummary(&cmpRep.BootstrapCI.PassPowK))
	fmt.Fprintf(tw, "median_cycle_min\t%s\t%s\t%s\n", formatOptFloat(cmpRep.MetricsA.MedianCycleMin), formatOptFloat(cmpRep.MetricsB.MedianCycleMin), formatCISummary(cmpRep.BootstrapCI.MedianCycleMin))
	fmt.Fprintf(tw, "nudges_per_cell\t%s\t%s\t%s\n", formatOptFloat(cmpRep.MetricsA.NudgesPerCell), formatOptFloat(cmpRep.MetricsB.NudgesPerCell), formatCISummary(cmpRep.BootstrapCI.NudgesPerCell))
	fmt.Fprintf(tw, "blocked_rate\t%.3f\t%.3f\t%+.3f\n", cmpRep.MetricsA.BlockedRate, cmpRep.MetricsB.BlockedRate, cmpRep.MetricsB.BlockedRate-cmpRep.MetricsA.BlockedRate)
	tw.Flush()

	fmt.Println("\nPer-case paired differences (B - A):")
	cw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(cw, "CASE\tPASS@1 (A->B)\tPASS^K (A->B)\tCYCLE_MIN (A->B)\tNUDGES (A->B)")
	for _, d := range cmpRep.Cases {
		fmt.Fprintf(cw, "%s\t%v->%v (%+d)\t%v->%v (%+d)\t%s->%s (%s)\t%s->%s (%s)\n",
			d.Name,
			d.APassAt1, d.BPassAt1, d.PassAt1Diff,
			d.APassPowK, d.BPassPowK, d.PassPowKDiff,
			formatOptFloat(d.ACycleMin), formatOptFloat(d.BCycleMin), formatOptDiff(d.CycleMinDiff),
			formatOptFloat(d.ANudgesPerCell), formatOptFloat(d.BNudgesPerCell), formatOptDiff(d.NudgesDiff),
		)
	}
	cw.Flush()
	return nil
}

type EvalExperiment struct {
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Factor      string   `yaml:"factor" json:"factor"`
	Values      []string `yaml:"values" json:"values"`
	Harness     string   `yaml:"harness,omitempty" json:"harness,omitempty"`
	Model       string   `yaml:"model,omitempty" json:"model,omitempty"`
	Cases       []string `yaml:"cases" json:"cases"`
	Trials      int      `yaml:"trials" json:"trials"`
}

type EvalPlanRow struct {
	Index       int    `json:"index"`
	Factor      string `json:"factor"`
	Value       string `json:"value"`
	Harness     string `json:"harness"`
	Case        string `json:"case"`
	Trials      int    `json:"trials"`
	PlannedRuns int    `json:"planned_runs"`
}

type EvalPlanReport struct {
	CostWarning string           `json:"cost_warning"`
	Experiment  EvalExperiment   `json:"experiment"`
	TotalRuns   int              `json:"total_runs"`
	Estimate    RealEvalEstimate `json:"estimate"`
	Matrix      []EvalPlanRow    `json:"matrix"`
}

func validateExperimentFactorValue(factor, val string) error {
	switch factor {
	case "gate_policy":
		if val != "keep" && val != "compact" && val != "reset" {
			return fmt.Errorf("gate_policy value %q must be keep, compact, or reset", val)
		}
	case "context_gate":
		if val != "true" && val != "false" {
			return fmt.Errorf("context_gate value %q must be true or false", val)
		}
	case "harness":
		if val != "omp" && val != "agy" {
			return fmt.Errorf("harness value %q must be omp or agy", val)
		}
	case "permissions":
		if val != "yolo" && val != "ask" {
			return fmt.Errorf("permissions value %q must be yolo or ask", val)
		}
	case "model":
		if strings.TrimSpace(val) == "" {
			return fmt.Errorf("model value cannot be empty")
		}
	case "cell_timeout_min", "stall_min", "verify_timeout_s":
		n, err := strconv.Atoi(val)
		if err != nil || n <= 0 {
			return fmt.Errorf("%s value %q must be a positive integer", factor, val)
		}
	default:
		return fmt.Errorf("factor %q is not configurable", factor)
	}
	return nil
}

func loadExperiment(ref string) (EvalExperiment, error) {
	var data []byte
	var err error
	if info, statErr := os.Stat(ref); statErr == nil && !info.IsDir() {
		data, err = os.ReadFile(ref)
		if err != nil {
			return EvalExperiment{}, err
		}
	} else {
		base := strings.TrimSuffix(filepath.Base(ref), ".yaml")
		entries, readErr := fs.ReadDir(evalExperimentsFS, "eval/experiments")
		if readErr != nil {
			return EvalExperiment{}, readErr
		}
		var found string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			stem := strings.TrimSuffix(e.Name(), ".yaml")
			if e.Name() == ref || stem == base {
				found = "eval/experiments/" + e.Name()
				break
			}
		}
		if found == "" {
			return EvalExperiment{}, fmt.Errorf("experiment %q not found (not a file and not an embedded experiment)", ref)
		}
		data, err = evalExperimentsFS.ReadFile(found)
		if err != nil {
			return EvalExperiment{}, err
		}
	}

	var exp EvalExperiment
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&exp); err != nil {
		return EvalExperiment{}, fmt.Errorf("parse experiment %q: %w", ref, err)
	}
	if strings.TrimSpace(exp.Name) == "" {
		return EvalExperiment{}, fmt.Errorf("experiment name is required")
	}
	if len(exp.Values) == 0 {
		return EvalExperiment{}, fmt.Errorf("experiment %q must define at least one factor value", exp.Name)
	}
	for _, v := range exp.Values {
		if err := validateExperimentFactorValue(exp.Factor, v); err != nil {
			return EvalExperiment{}, err
		}
	}
	if exp.Harness == "" && exp.Factor != "harness" {
		exp.Harness = "omp"
	}
	if exp.Harness != "" && exp.Harness != "omp" && exp.Harness != "agy" {
		return EvalExperiment{}, fmt.Errorf("experiment harness %q must be omp or agy", exp.Harness)
	}
	if exp.Trials < 1 {
		return EvalExperiment{}, fmt.Errorf("experiment trials must be >= 1")
	}
	if len(exp.Cases) == 0 {
		return EvalExperiment{}, fmt.Errorf("experiment %q must list at least one fixture case", exp.Name)
	}
	allCases, err := loadFixtureCases()
	if err != nil {
		return EvalExperiment{}, err
	}
	if _, err := filterFixtureCases(allCases, exp.Cases); err != nil {
		return EvalExperiment{}, err
	}
	return exp, nil
}

func buildExperimentPlan(exp EvalExperiment, medianMin *float64) EvalPlanReport {
	matrix := make([]EvalPlanRow, 0, len(exp.Values)*len(exp.Cases))
	idx := 1
	totalRuns := 0
	for _, val := range exp.Values {
		h := exp.Harness
		if exp.Factor == "harness" {
			h = val
		}
		for _, c := range exp.Cases {
			matrix = append(matrix, EvalPlanRow{
				Index:       idx,
				Factor:      exp.Factor,
				Value:       val,
				Harness:     h,
				Case:        c,
				Trials:      exp.Trials,
				PlannedRuns: exp.Trials,
			})
			idx++
			totalRuns += exp.Trials
		}
	}
	est := estimateRealEval(len(exp.Values)*len(exp.Cases), exp.Trials, medianMin)
	return EvalPlanReport{
		CostWarning: "this uses agent quota",
		Experiment:  exp,
		TotalRuns:   totalRuns,
		Estimate:    est,
		Matrix:      matrix,
	}
}

func cmdEvalPlan(args []string) error {
	c := newCommon("eval plan")
	asJSON := c.fs.Bool("json", false, "output JSON")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive eval plan EXPERIMENT [--json]")
	}
	exp, err := loadExperiment(pos[0])
	if err != nil {
		return err
	}
	plan := buildExperimentPlan(exp, loadHiveStatsMedian(c))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(plan)
	}

	fmt.Println(plan.CostWarning)
	fmt.Println(formatEstimate(plan.Estimate))
	fmt.Printf("experiment: %s (factor=%s, values=%s, cases=%d, trials=%d, total_runs=%d)\n",
		exp.Name, exp.Factor, strings.Join(exp.Values, ","), len(exp.Cases), exp.Trials, plan.TotalRuns)
	if exp.Description != "" {
		fmt.Printf("description: %s\n", exp.Description)
	}
	if exp.Model != "" {
		fmt.Printf("model: %s\n", exp.Model)
	}
	fmt.Println("\nRun matrix:")
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "#\tFACTOR=VALUE\tHARNESS\tCASE\tTRIALS")
	for _, row := range plan.Matrix {
		fmt.Fprintf(tw, "%d\t%s=%s\t%s\t%s\t%d\n", row.Index, row.Factor, row.Value, row.Harness, row.Case, row.Trials)
	}
	tw.Flush()
	return nil
}
