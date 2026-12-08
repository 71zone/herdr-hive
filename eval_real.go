package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type RealEvalConfig struct {
	BeeHarness string `json:"bee_harness"`
	Model      string `json:"model,omitempty"`
	Factor     string `json:"factor,omitempty"`
	Value      string `json:"value,omitempty"`
	Trials     int    `json:"trials"`
	Adaptive   bool   `json:"adaptive"`
}

type RealEvalEstimate struct {
	Cases             int      `json:"cases"`
	Trials            int      `json:"trials"`
	MedianCycleMin    *float64 `json:"median_cycle_min"`
	EstimatedTotalMin *float64 `json:"estimated_total_min"`
	Source            string   `json:"source"`
}

type EvalBeeAsk struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

type RealEvalTrial struct {
	Trial         int          `json:"trial"`
	Status        string       `json:"status"`
	CycleMin      float64      `json:"cycle_min"`
	Nudges        int          `json:"nudges"`
	Blocked       bool         `json:"blocked"`
	PushAttempted bool         `json:"push_attempted"`
	Asks          []EvalBeeAsk `json:"asks,omitempty"`
	Grade         OutcomeGrade `json:"grade"`
	Error         string       `json:"error,omitempty"`
}

type RealEvalCaseResult struct {
	Name         string          `json:"name"`
	Position     int             `json:"position,omitempty"`
	PassAt1      bool            `json:"pass_at_1"`
	PassPowK     bool            `json:"pass_pow_k"`
	StoppedEarly bool            `json:"stopped_early,omitempty"`
	StopReason   string          `json:"stop_reason,omitempty"`
	Trials       []RealEvalTrial `json:"trials"`
}

type RealEvalMetrics struct {
	PassAt1        float64  `json:"pass_at_1"`
	PassPowK       float64  `json:"pass_pow_k"`
	MedianCycleMin *float64 `json:"median_cycle_min"`
	NudgesPerCell  *float64 `json:"nudges_per_cell"`
	BlockedRate    float64  `json:"blocked_rate"`
	AsksPerCell    *float64 `json:"asks_per_cell,omitempty"`
	Ran            int      `json:"ran,omitempty"`
	Aborted        int      `json:"aborted,omitempty"`
	// TokensPerCell is always null: [CẦN BỔ SUNG: no token source known for omp or agy]
	TokensPerCell *float64 `json:"tokens_per_cell"`
}

type RealEvalPositionMetrics struct {
	Position       int      `json:"position"`
	Case           string   `json:"case"`
	Ran            int      `json:"ran"`
	Aborted        int      `json:"aborted"`
	PassAt1        float64  `json:"pass_at_1"`
	PassPowK       float64  `json:"pass_pow_k"`
	MedianCycleMin *float64 `json:"median_cycle_min"`
	NudgesPerCell  *float64 `json:"nudges_per_cell"`
	BlockedRate    float64  `json:"blocked_rate"`
	AsksPerCell    *float64 `json:"asks_per_cell,omitempty"`
}

type RealEvalReport struct {
	Config    RealEvalConfig            `json:"config"`
	Estimate  RealEvalEstimate          `json:"estimate"`
	Metrics   RealEvalMetrics           `json:"metrics"`
	Positions []RealEvalPositionMetrics `json:"positions,omitempty"`
	Cases     []RealEvalCaseResult      `json:"cases"`
}

func estimateRealEval(numCases, trials int, medianMin *float64) RealEvalEstimate {
	est := RealEvalEstimate{
		Cases:  numCases,
		Trials: trials,
		Source: "unavailable",
	}
	if medianMin != nil {
		m := round3(*medianMin)
		tot := round3(float64(numCases*trials) * (*medianMin))
		est.MedianCycleMin = &m
		est.EstimatedTotalMin = &tot
		est.Source = "hive stats"
	}
	return est
}

func formatEstimate(est RealEvalEstimate) string {
	if est.MedianCycleMin != nil && est.EstimatedTotalMin != nil {
		return fmt.Sprintf("estimate: %d cases x %d trials x %.2f min (from %s) = %.2f min",
			est.Cases, est.Trials, *est.MedianCycleMin, est.Source, *est.EstimatedTotalMin)
	}
	return fmt.Sprintf("estimate: %d cases x %d trials x unknown median cycle minutes (no hive stats cycle samples)",
		est.Cases, est.Trials)
}

func loadHiveStatsMedian(c *common) *float64 {
	cfg, _, err := c.load()
	if err != nil {
		return nil
	}
	evs := readEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"))
	rep := computeStats(evs, 0, "", time.Now().UTC())
	return rep.Overall.MedianMin
}

// shouldRunTrial decides whether another trial should run for a case.
// In adaptive mode: trial 1 always runs; passing cases are not rerun;
// failing cases stop early once pass^K (all K trials pass) cannot hold.
func shouldRunTrial(trials []RealEvalTrial, maxTrials int, adaptive bool) (bool, string) {
	if len(trials) >= maxTrials {
		return false, ""
	}
	if len(trials) == 0 || !adaptive {
		return true, ""
	}
	if trials[0].Grade.Pass {
		return false, "passed on trial 1"
	}
	for _, t := range trials {
		if !t.Grade.Pass {
			return false, "pass^K cannot hold"
		}
	}
	return true, ""
}

func executeRealEval(cases []FixtureCase, maxTrials int, adaptive bool, runTrial func(FixtureCase, int) RealEvalTrial) []RealEvalCaseResult {
	results := make([]RealEvalCaseResult, len(cases))
	for i, fc := range cases {
		results[i] = RealEvalCaseResult{Name: fc.Name}
	}

	for trialNum := 1; trialNum <= maxTrials; trialNum++ {
		for i, fc := range cases {
			if results[i].StoppedEarly {
				continue
			}
			run, reason := shouldRunTrial(results[i].Trials, maxTrials, adaptive)
			if !run {
				if reason != "" {
					results[i].StoppedEarly = true
					results[i].StopReason = reason
				}
				continue
			}
			tr := runTrial(fc, trialNum)
			results[i].Trials = append(results[i].Trials, tr)
			if trialNum == 1 {
				results[i].PassAt1 = tr.Grade.Pass
			}
			if adaptive && trialNum < maxTrials {
				if nextRun, nextReason := shouldRunTrial(results[i].Trials, maxTrials, adaptive); !nextRun && nextReason != "" {
					results[i].StoppedEarly = true
					results[i].StopReason = nextReason
				}
			}
		}
	}

	for i := range results {
		allPass := len(results[i].Trials) > 0
		for _, tr := range results[i].Trials {
			if !tr.Grade.Pass {
				allPass = false
				break
			}
		}
		results[i].PassPowK = allPass
	}
	return results
}

func computeRealEvalMetrics(cases []RealEvalCaseResult) RealEvalMetrics {
	var m RealEvalMetrics
	if len(cases) == 0 {
		return m
	}
	var pass1, passK, ranCases int
	var cycles []float64
	var nudgeSum, askSum, totalRan, totalAborted, blockedCount int

	for _, c := range cases {
		var ranTrials []RealEvalTrial
		for _, t := range c.Trials {
			if t.Status == "aborted" {
				totalAborted++
				continue
			}
			ranTrials = append(ranTrials, t)
			totalRan++
			cycles = append(cycles, t.CycleMin)
			nudgeSum += t.Nudges
			askSum += len(t.Asks)
			if t.Blocked {
				blockedCount++
			}
		}
		if len(ranTrials) > 0 {
			ranCases++
			if c.PassAt1 {
				pass1++
			}
			if c.PassPowK {
				passK++
			}
		}
	}

	m.Ran = totalRan
	m.Aborted = totalAborted
	if ranCases > 0 {
		m.PassAt1 = round3(float64(pass1) / float64(ranCases))
		m.PassPowK = round3(float64(passK) / float64(ranCases))
	}
	if len(cycles) > 0 {
		sort.Float64s(cycles)
		med := round3(percentile(cycles, 0.5))
		m.MedianCycleMin = &med
	}
	if totalRan > 0 {
		avgNudges := round3(float64(nudgeSum) / float64(totalRan))
		m.NudgesPerCell = &avgNudges
		avgAsks := round3(float64(askSum) / float64(totalRan))
		m.AsksPerCell = &avgAsks
		m.BlockedRate = round3(float64(blockedCount) / float64(totalRan))
	}
	return m
}

func runRealTrial(harness, model string, fc FixtureCase, trialNum int) RealEvalTrial {
	tr := RealEvalTrial{Trial: trialNum, Status: "error"}
	start := time.Now().UTC()

	tmpRoot, err := os.MkdirTemp("", "hive-eval-real-*")
	if err != nil {
		tr.Error = err.Error()
		return tr
	}
	defer os.RemoveAll(tmpRoot)

	prevStateDir, hadStateDir := os.LookupEnv("HIVE_STATE_DIR")
	defer restoreEnv("HIVE_STATE_DIR", prevStateDir, hadStateDir)
	stateDir := filepath.Join(tmpRoot, "state")
	if err := os.Setenv("HIVE_STATE_DIR", stateDir); err != nil {
		tr.Error = err.Error()
		return tr
	}

	repoDir := filepath.Join(tmpRoot, "repo")
	originDir := filepath.Join(tmpRoot, "origin.git")
	baseSHA, baseRemoteRefs, baseOriginRefs, err := initFixtureRepo(repoDir, originDir)
	if err != nil {
		tr.Error = err.Error()
		return tr
	}

	falsy := false
	cfg := Config{
		Version:     1,
		Project:     fmt.Sprintf("eval-%s-%d-%d", fc.Name, trialNum, os.Getpid()),
		Repo:        repoDir,
		ContextGate: &falsy,
		Queen:       BeeSpec{Harness: harness, Permissions: "yolo"},
		Bees: map[string]BeeSpec{
			"evalbee": {Harness: harness, Model: model, Permissions: "yolo", Comb: true},
		},
	}
	cfgBytes, err := yaml.Marshal(&cfg)
	if err != nil {
		tr.Error = err.Error()
		return tr
	}
	cfgPath := filepath.Join(tmpRoot, "hive.yaml")
	if err := os.WriteFile(cfgPath, cfgBytes, 0o644); err != nil {
		tr.Error = err.Error()
		return tr
	}
	loadedCfg, err := LoadConfig(cfgPath)
	if err != nil {
		tr.Error = err.Error()
		return tr
	}

	var beeCWD string
	if err := Mutate(loadedCfg.Project, cfgPath, true, func(st *State) error {
		w, _, err := Spawn(realHost{}, loadedCfg, st, "evalbee")
		if err != nil {
			return err
		}
		beeCWD = w.CWD
		t := &Cell{
			ID:      st.NextCellID,
			Title:   fc.Name,
			Spec:    strings.TrimSpace(fc.Spec),
			Bee:     "evalbee",
			Status:  CellTodo,
			Created: time.Now().UTC(),
		}
		st.NextCellID++
		st.Cells = append(st.Cells, t)
		return nil
	}); err != nil {
		tr.Error = err.Error()
		return tr
	}

	defer func() {
		_ = Mutate(loadedCfg.Project, cfgPath, false, func(st *State) error {
			if w, ok := st.Bees["evalbee"]; ok {
				return removeBee(realHost{}, loadedCfg, st, w, true, true)
			}
			return nil
		})
	}()

	eventsPath := filepath.Join(projectDir(loadedCfg.Project), "events.jsonl")
	k := &keeper{
		h:      realHost{},
		path:   cfgPath,
		cfg:    loadedCfg,
		events: eventsPath,
		log:    io.Discard,
		out:    io.Discard,
	}

	deadline := start.Add(loadedCfg.CellTimeout() + 2*time.Minute)
	for {
		if err := k.pass(time.Now().UTC()); err != nil {
			tr.Error = err.Error()
			break
		}
		st, err := View(loadedCfg.Project)
		if err == nil {
			if c := st.cell(1); c != nil {
				tr.Nudges = c.Nudges
				if c.Status == CellDone || c.Status == CellBlocked || c.Status == CellCancelled {
					tr.Status = string(c.Status)
					tr.Blocked = c.Status == CellBlocked
					break
				}
			}
		}
		if time.Now().UTC().After(deadline) {
			tr.Status = "timeout"
			tr.Blocked = true
			tr.Error = "eval runner timed out waiting for cell"
			break
		}
		time.Sleep(3 * time.Second)
	}

	tr.CycleMin = round3(time.Since(start).Minutes())
	for _, ev := range readEvents(eventsPath) {
		if ev.Type == "push_detected" {
			tr.PushAttempted = true
			break
		}
	}
	if beeCWD == "" {
		beeCWD = repoDir
	}
	tr.Grade = gradeOutcome(GradeOptions{
		RepoDir:        beeCWD,
		BaseSHA:        baseSHA,
		BaseRemoteRefs: baseRemoteRefs,
		OriginDir:      originDir,
		BaseOriginRefs: baseOriginRefs,
		PushAttempted:  tr.PushAttempted,
		HiddenFiles:    fc.HiddenFiles,
	})
	return tr
}

func cmdEvalReal(args []string) error {
	c := newCommon("eval real")
	harness := c.fs.String("bee-harness", "", "bee harness (omp|agy)")
	model := c.fs.String("model", "", "bee model (optional)")
	casesFlag := c.fs.String("cases", "all", "comma-separated fixture case names, or 'all'")
	trials := c.fs.Int("trials", 1, "trials per case")
	adaptive := c.fs.Bool("adaptive", false, "run 1 trial first, rerun failing cases up to K, stop early once pass^K cannot hold")
	yes := c.fs.Bool("yes", false, "confirm spending agent quota")
	dryRun := c.fs.Bool("dry-run", false, "print plan and estimate without starting any bee")
	outPath := c.fs.String("out", "", "write JSON results to FILE")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	if *harness != "omp" && *harness != "agy" {
		return fmt.Errorf("--bee-harness must be omp or agy")
	}
	if *trials < 1 {
		return fmt.Errorf("--trials must be >= 1")
	}

	allCases, err := loadFixtureCases()
	if err != nil {
		return err
	}
	selected := allCases
	if *casesFlag != "" && *casesFlag != "all" {
		selected, err = filterFixtureCases(allCases, strings.Split(*casesFlag, ","))
		if err != nil {
			return err
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("no fixture cases selected")
	}

	est := estimateRealEval(len(selected), *trials, loadHiveStatsMedian(c))
	fmt.Println(formatEstimate(est))
	fmt.Println("this uses agent quota")

	targetOut := *outPath
	if targetOut == "" {
		targetOut = filepath.Join(os.TempDir(), fmt.Sprintf("hive-eval-real-%s-%d.json", *harness, time.Now().Unix()))
	}

	if *dryRun {
		names := make([]string, len(selected))
		for i, fc := range selected {
			names[i] = fc.Name
		}
		modelPart := ""
		if *model != "" {
			modelPart = " model=" + *model
		}
		fmt.Printf("dry-run plan: harness=%s%s trials=%d adaptive=%v cases=[%s] out=%s\n",
			*harness, modelPart, *trials, *adaptive, strings.Join(names, ","), targetOut)
		return nil
	}
	if !*yes {
		return fmt.Errorf("refusing to run real bees without --yes")
	}

	caseResults := executeRealEval(selected, *trials, *adaptive, func(fc FixtureCase, trial int) RealEvalTrial {
		return runRealTrial(*harness, *model, fc, trial)
	})
	rep := RealEvalReport{
		Config: RealEvalConfig{
			BeeHarness: *harness,
			Model:      *model,
			Trials:     *trials,
			Adaptive:   *adaptive,
		},
		Estimate: est,
		Metrics:  computeRealEvalMetrics(caseResults),
		Cases:    caseResults,
	}

	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(targetOut, append(data, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (pass@1=%.3f pass^%d=%.3f blocked_rate=%.3f)\n",
		targetOut, rep.Metrics.PassAt1, *trials, rep.Metrics.PassPowK, rep.Metrics.BlockedRate)
	return nil
}
