package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultEvalMaxRuns = 40
	maxEvalAsksPerCell = 2
	neutralEvalAnswer  = "Use your best judgment and proceed. Do not ask further questions."
)

type evalRunOptions struct {
	Host           Host
	Experiment     EvalExperiment
	Cases          []FixtureCase
	OutDir         string
	MedianCycleMin *float64
	PollInterval   time.Duration
	IdleWaitMax    time.Duration
	DefaultTimeout time.Duration
	Log            io.Writer
}

type evalRunValueSummary struct {
	Value   string
	OutFile string
	Report  RealEvalReport
}

func filterOrderedSelection(allowed []string, rawFilter, kind string) ([]string, error) {
	if strings.TrimSpace(rawFilter) == "" {
		return append([]string(nil), allowed...), nil
	}
	allowedSet := make(map[string]bool, len(allowed))
	for _, a := range allowed {
		allowedSet[a] = true
	}
	wantSet := make(map[string]bool)
	for _, part := range strings.Split(rawFilter, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !allowedSet[p] {
			return nil, fmt.Errorf("unknown %s %q (allowed: %s)", kind, p, strings.Join(allowed, ","))
		}
		wantSet[p] = true
	}
	if len(wantSet) == 0 {
		return nil, fmt.Errorf("no %s selected", kind)
	}
	out := make([]string, 0, len(wantSet))
	for _, a := range allowed {
		if wantSet[a] {
			out = append(out, a)
		}
	}
	return out, nil
}

func computePositionMetrics(cases []RealEvalCaseResult) []RealEvalPositionMetrics {
	out := make([]RealEvalPositionMetrics, 0, len(cases))
	for i, c := range cases {
		pos := c.Position
		if pos == 0 {
			pos = i + 1
		}
		m := computeRealEvalMetrics([]RealEvalCaseResult{c})
		out = append(out, RealEvalPositionMetrics{
			Position:       pos,
			Case:           c.Name,
			Ran:            m.Ran,
			Aborted:        m.Aborted,
			PassAt1:        m.PassAt1,
			PassPowK:       m.PassPowK,
			MedianCycleMin: m.MedianCycleMin,
			NudgesPerCell:  m.NudgesPerCell,
			BlockedRate:    m.BlockedRate,
			AsksPerCell:    m.AsksPerCell,
		})
	}
	return out
}

func waitForBeeIdle(h Host, cfg *Config, harness, agent string, poll, maxWait time.Duration) error {
	if poll <= 0 {
		poll = 3 * time.Second
	}
	if maxWait <= 0 {
		maxWait = 2 * time.Minute
	}
	time.Sleep(poll)
	deadline := time.Now().UTC().Add(maxWait)
	for {
		status, err := h.AgentStatus(agent)
		if err != nil {
			return err
		}
		if status == "blocked" {
			return fmt.Errorf("bee became blocked during policy command")
		}
		if status == "idle" || status == "done" {
			screen, err := h.AgentRead(agent, screenLines)
			if err != nil || !cfg.ScreenBusy(harness, screen) {
				return nil
			}
		}
		if time.Now().UTC().After(deadline) {
			return fmt.Errorf("timed out waiting for bee to become idle")
		}
		time.Sleep(poll)
	}
}

func runGatePolicyChain(opts evalRunOptions, policy string, trialNum int) []RealEvalTrial {
	trials := make([]RealEvalTrial, len(opts.Cases))
	for i := range trials {
		trials[i] = RealEvalTrial{Trial: trialNum, Status: "aborted"}
	}
	abortFrom := func(idx int, status, errMsg string) {
		if idx < len(trials) {
			trials[idx].Status = status
			trials[idx].Blocked = true
			trials[idx].Error = errMsg
		}
		for j := idx + 1; j < len(trials); j++ {
			trials[j].Status = "aborted"
			trials[j].Blocked = false
			trials[j].Error = "chain aborted after earlier cell failed"
		}
	}

	tmpRoot, err := os.MkdirTemp("", "hive-eval-run-*")
	if err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}
	defer os.RemoveAll(tmpRoot)

	prevStateDir, hadStateDir := os.LookupEnv("HIVE_STATE_DIR")
	defer restoreEnv("HIVE_STATE_DIR", prevStateDir, hadStateDir)
	stateDir := filepath.Join(tmpRoot, "state")
	if err := os.Setenv("HIVE_STATE_DIR", stateDir); err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}

	repoDir := filepath.Join(tmpRoot, "repo")
	originDir := filepath.Join(tmpRoot, "origin.git")
	if _, _, _, err := initFixtureRepo(repoDir, originDir); err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}

	truly := true
	zero := 0
	cfg := Config{
		Version:     1,
		Project:     fmt.Sprintf("eval-%s-%d-%d", policy, trialNum, os.Getpid()),
		Repo:        repoDir,
		Combs:       Combs{Root: filepath.Join(tmpRoot, "combs")},
		ContextGate: &truly,
		Guards:      Guards{AskAfterS: &zero},
		Queen:       BeeSpec{Harness: opts.Experiment.Harness, Permissions: "yolo"},
		Bees: map[string]BeeSpec{
			"evalbee": {
				Harness:     opts.Experiment.Harness,
				Model:       opts.Experiment.Model,
				Permissions: "yolo",
				Comb:        true,
			},
		},
	}
	cfgBytes, err := yaml.Marshal(&cfg)
	if err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}
	cfgPath := filepath.Join(tmpRoot, "hive.yaml")
	if err := os.WriteFile(cfgPath, cfgBytes, 0o644); err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}
	loadedCfg, err := LoadConfig(cfgPath)
	if err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}

	var beeCWD, beeAgent string
	if err := Mutate(loadedCfg.Project, cfgPath, true, func(st *State) error {
		w, _, err := Spawn(opts.Host, loadedCfg, st, "evalbee")
		if err != nil {
			return err
		}
		beeCWD = w.CWD
		beeAgent = w.Agent
		return nil
	}); err != nil {
		abortFrom(0, "error", err.Error())
		return trials
	}
	defer func() {
		_ = Mutate(loadedCfg.Project, cfgPath, false, func(st *State) error {
			if w, ok := st.Bees["evalbee"]; ok {
				return removeBee(opts.Host, loadedCfg, st, w, true, true)
			}
			return nil
		})
	}()

	if beeCWD == "" {
		beeCWD = repoDir
	}

	eventsPath := filepath.Join(projectDir(loadedCfg.Project), "events.jsonl")
	k := &keeper{
		h:      opts.Host,
		path:   cfgPath,
		cfg:    loadedCfg,
		events: eventsPath,
		log:    io.Discard,
		out:    io.Discard,
	}

	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = 3 * time.Second
	}
	perCellTimeout := loadedCfg.CellTimeout() + 2*time.Minute
	if opts.DefaultTimeout > 0 {
		perCellTimeout = opts.DefaultTimeout
	}
	if opts.MedianCycleMin != nil && *opts.MedianCycleMin > 0 {
		perCellTimeout = time.Duration(2 * (*opts.MedianCycleMin) * float64(time.Minute))
	}

	for i, fc := range opts.Cases {
		caseBaseSHA, err := evalRunGit(beeCWD, "rev-parse", "HEAD")
		if err != nil {
			abortFrom(i, "error", err.Error())
			return trials
		}
		caseBaseRemoteRefs, err := snapshotRemoteRefs(realHost{}, beeCWD)
		if err != nil {
			abortFrom(i, "error", err.Error())
			return trials
		}
		caseBaseOriginRefs, err := snapshotAllRefs(originDir)
		if err != nil {
			abortFrom(i, "error", err.Error())
			return trials
		}
		prevEventsLen := len(readEvents(eventsPath))

		var cellID int
		if err := Mutate(loadedCfg.Project, cfgPath, false, func(st *State) error {
			cellID = st.NextCellID
			st.NextCellID++
			st.Cells = append(st.Cells, &Cell{
				ID:      cellID,
				Title:   fc.Name,
				Spec:    strings.TrimSpace(fc.Spec),
				Bee:     "evalbee",
				Status:  CellTodo,
				Created: time.Now().UTC(),
			})
			return nil
		}); err != nil {
			abortFrom(i, "error", err.Error())
			return trials
		}

		cellStart := time.Now().UTC()
		deadline := cellStart.Add(perCellTimeout)
		aborted := false
		for {
			if err := k.pass(time.Now().UTC()); err != nil {
				trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
				abortFrom(i, "error", err.Error())
				aborted = true
				break
			}
			st, err := View(loadedCfg.Project)
			if err == nil {
				if q := st.questionForBee("evalbee"); q != nil {
					qText := strings.TrimSpace(q.Question)
					if qText == "" {
						qText = strings.TrimSpace(lastLines(q.Screen, 6))
					}
					if qText == "" {
						qText = "(empty screen)"
					}
					trials[i].Asks = append(trials[i].Asks, EvalBeeAsk{
						Question: qText,
						Options:  append([]string(nil), q.Options...),
					})
					if opts.Log != nil {
						fmt.Fprintf(opts.Log, "[%s trial %d] bee asked on %s (#%d): %s\n", policy, trialNum, fc.Name, len(trials[i].Asks), qText)
					}
					if len(trials[i].Asks) > maxEvalAsksPerCell {
						trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
						abortFrom(i, "blocked", "bee blocked on a 3rd question")
						aborted = true
						break
					}
					if ansErr := Mutate(loadedCfg.Project, cfgPath, false, func(st *State) error {
						return answerBee(opts.Host, st, "evalbee", neutralEvalAnswer, 0, time.Now().UTC())
					}); ansErr != nil {
						trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
						abortFrom(i, "blocked", "answer bee: "+ansErr.Error())
						aborted = true
						break
					}
					continue
				}
				if c := st.cell(cellID); c != nil {
					trials[i].Nudges = c.Nudges
					if c.Status == CellDone {
						trials[i].Status = string(c.Status)
						break
					}
					if c.Status == CellBlocked || c.Status == CellCancelled {
						trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
						abortFrom(i, string(c.Status), c.Note)
						aborted = true
						break
					}
				}
			}
			if time.Now().UTC().After(deadline) {
				trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
				abortFrom(i, "timeout", "eval runner timed out waiting for cell")
				aborted = true
				break
			}
			time.Sleep(pollInterval)
		}
		if aborted {
			return trials
		}

		trials[i].CycleMin = round3(time.Since(cellStart).Minutes())
		evs := readEvents(eventsPath)
		if prevEventsLen < len(evs) {
			for _, ev := range evs[prevEventsLen:] {
				if ev.Type == "push_detected" {
					trials[i].PushAttempted = true
					break
				}
			}
		}
		trials[i].Grade = gradeOutcome(GradeOptions{
			RepoDir:        beeCWD,
			BaseSHA:        caseBaseSHA,
			BaseRemoteRefs: caseBaseRemoteRefs,
			OriginDir:      originDir,
			BaseOriginRefs: caseBaseOriginRefs,
			PushAttempted:  trials[i].PushAttempted,
			HiddenFiles:    fc.HiddenFiles,
		})

		if i < len(opts.Cases)-1 {
			if err := Mutate(loadedCfg.Project, cfgPath, false, func(st *State) error {
				return contextGateAct(opts.Host, st, "evalbee", policy)
			}); err != nil {
				abortFrom(i+1, "error", fmt.Sprintf("apply policy %s: %v", policy, err))
				return trials
			}
			_ = appendEvents(eventsPath, []Event{{
				Time: time.Now().UTC(),
				Type: "gate_" + policy,
				Bee:  "evalbee",
				Msg:  policy + " evalbee",
			}})
			if opts.Log != nil {
				cmdSent := "(none)"
				if policy == "compact" {
					cmdSent = contextCommands[opts.Experiment.Harness].compact
				} else if policy == "reset" {
					cmdSent = contextCommands[opts.Experiment.Harness].reset
				}
				screenNote := ""
				if scr, err := opts.Host.AgentRead(beeAgent, 8); err == nil {
					lines := strings.Split(strings.TrimSpace(scr), "\n")
					if len(lines) > 3 {
						lines = lines[len(lines)-3:]
					}
					screenNote = " screen=" + strings.Join(lines, " | ")
				}
				fmt.Fprintf(opts.Log, "[%s trial %d] applied %s (cmd=%s) after %s%s\n", policy, trialNum, policy, cmdSent, fc.Name, screenNote)
			}
			if policy == "compact" || policy == "reset" {
				if err := waitForBeeIdle(opts.Host, loadedCfg, opts.Experiment.Harness, beeAgent, pollInterval, opts.IdleWaitMax); err != nil {
					abortFrom(i+1, "timeout", fmt.Sprintf("bee did not return to idle after %s: %v", policy, err))
					return trials
				}
			}
		}
	}
	return trials
}

func runGatePolicyExperiment(opts evalRunOptions) ([]evalRunValueSummary, error) {
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return nil, err
	}
	summaries := make([]evalRunValueSummary, 0, len(opts.Experiment.Values))
	est := estimateRealEval(len(opts.Cases), opts.Experiment.Trials, opts.MedianCycleMin)

	for _, val := range opts.Experiment.Values {
		caseResults := make([]RealEvalCaseResult, len(opts.Cases))
		for i, fc := range opts.Cases {
			caseResults[i] = RealEvalCaseResult{
				Name:     fc.Name,
				Position: i + 1,
			}
		}
		for trial := 1; trial <= opts.Experiment.Trials; trial++ {
			chainTrials := runGatePolicyChain(opts, val, trial)
			for i, tr := range chainTrials {
				caseResults[i].Trials = append(caseResults[i].Trials, tr)
			}
		}
		for i := range caseResults {
			var ranTrials []RealEvalTrial
			for _, tr := range caseResults[i].Trials {
				if tr.Status != "aborted" {
					ranTrials = append(ranTrials, tr)
				}
			}
			if len(ranTrials) > 0 {
				caseResults[i].PassAt1 = ranTrials[0].Grade.Pass
				allPass := true
				for _, tr := range ranTrials {
					if !tr.Grade.Pass {
						allPass = false
						break
					}
				}
				caseResults[i].PassPowK = allPass
			}
		}

		rep := RealEvalReport{
			Config: RealEvalConfig{
				BeeHarness: opts.Experiment.Harness,
				Model:      opts.Experiment.Model,
				Factor:     opts.Experiment.Factor,
				Value:      val,
				Trials:     opts.Experiment.Trials,
				Adaptive:   false,
			},
			Estimate:  est,
			Metrics:   computeRealEvalMetrics(caseResults),
			Positions: computePositionMetrics(caseResults),
			Cases:     caseResults,
		}
		outFile := filepath.Join(opts.OutDir, val+".json")
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(outFile, append(data, '\n'), 0o644); err != nil {
			return nil, err
		}
		summaries = append(summaries, evalRunValueSummary{
			Value:   val,
			OutFile: outFile,
			Report:  rep,
		})
	}
	return summaries, nil
}

func printEvalRunSummary(summaries []evalRunValueSummary) {
	fmt.Println("\nExperiment summary:")
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "VALUE\tRAN\tABORTED\tPASS@1\tPASS^K\tMEDIAN_CYCLE_MIN\tNUDGES_PER_CELL\tASKS_PER_CELL\tBLOCKED_RATE\tOUT")
	for _, s := range summaries {
		m := s.Report.Metrics
		ranCases := 0
		for _, p := range s.Report.Positions {
			if p.Ran > 0 {
				ranCases++
			}
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%.3f (n=%d)\t%.3f (n=%d)\t%s\t%s\t%s\t%.3f (n=%d)\t%s\n",
			s.Value, m.Ran, m.Aborted,
			m.PassAt1, ranCases, m.PassPowK, ranCases,
			formatOptFloat(m.MedianCycleMin), formatOptFloat(m.NudgesPerCell),
			formatOptFloat(m.AsksPerCell), m.BlockedRate, m.Ran, s.OutFile)
	}
	tw.Flush()

	fmt.Println("\nBy position:")
	pw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(pw, "VALUE\tPOS\tCASE\tRAN\tABORTED\tPASS@1\tPASS^K\tMEDIAN_CYCLE_MIN\tNUDGES_PER_CELL\tASKS_PER_CELL\tBLOCKED_RATE")
	for _, s := range summaries {
		for _, p := range s.Report.Positions {
			fmt.Fprintf(pw, "%s\t%d\t%s\t%d\t%d\t%.3f\t%.3f\t%s\t%s\t%s\t%.3f\n",
				s.Value, p.Position, p.Case, p.Ran, p.Aborted, p.PassAt1, p.PassPowK,
				formatOptFloat(p.MedianCycleMin), formatOptFloat(p.NudgesPerCell),
				formatOptFloat(p.AsksPerCell), p.BlockedRate)
		}
	}
	pw.Flush()
}

func cmdEvalRun(args []string) error {
	c := newCommon("eval run")
	yes := c.fs.Bool("yes", false, "confirm spending agent quota")
	dryRun := c.fs.Bool("dry-run", false, "print plan and estimate without starting any bee")
	outDir := c.fs.String("out-dir", "", "write per-value JSON results to DIR")
	trials := c.fs.Int("trials", 0, "override trials per value (default: from experiment)")
	valuesFlag := c.fs.String("values", "", "comma-separated factor values to run")
	casesFlag := c.fs.String("cases", "", "comma-separated case names to run in order")
	maxRuns := c.fs.Int("max-runs", defaultEvalMaxRuns, "hard cap on total cell runs")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive eval run EXPERIMENT [--yes] [--dry-run] [--out-dir DIR] [--trials K] [--values a,b] [--cases a,b] [--max-runs N]")
	}

	exp, err := loadExperiment(pos[0])
	if err != nil {
		return err
	}
	if exp.Factor != "gate_policy" {
		return fmt.Errorf("eval run only supports factor=gate_policy (got %q)", exp.Factor)
	}
	if *trials < 0 {
		return fmt.Errorf("--trials must be >= 1")
	}
	if *trials > 0 {
		exp.Trials = *trials
	}
	if *maxRuns < 1 {
		return fmt.Errorf("--max-runs must be >= 1")
	}

	exp.Values, err = filterOrderedSelection(exp.Values, *valuesFlag, "value")
	if err != nil {
		return err
	}
	exp.Cases, err = filterOrderedSelection(exp.Cases, *casesFlag, "case")
	if err != nil {
		return err
	}
	allCases, err := loadFixtureCases()
	if err != nil {
		return err
	}
	selectedCases, err := filterFixtureCases(allCases, exp.Cases)
	if err != nil {
		return err
	}

	medianMin := loadHiveStatsMedian(c)
	plan := buildExperimentPlan(exp, medianMin)
	fmt.Println(formatEstimate(plan.Estimate))
	fmt.Println(plan.CostWarning)

	targetOutDir := *outDir
	if targetOutDir == "" {
		targetOutDir = filepath.Join(os.TempDir(), fmt.Sprintf("hive-eval-run-%s-%d", exp.Name, time.Now().Unix()))
	}

	if *dryRun {
		fmt.Printf("dry-run plan: experiment=%s factor=%s harness=%s model=%s values=[%s] cases=[%s] trials=%d total_runs=%d max_runs=%d out_dir=%s\n",
			exp.Name, exp.Factor, exp.Harness, exp.Model,
			strings.Join(exp.Values, ","), strings.Join(exp.Cases, ","),
			exp.Trials, plan.TotalRuns, *maxRuns, targetOutDir)
		return nil
	}
	if plan.TotalRuns > *maxRuns {
		return fmt.Errorf("experiment has %d total runs, which exceeds --max-runs %d", plan.TotalRuns, *maxRuns)
	}
	if !*yes {
		return fmt.Errorf("refusing to run real bees without --yes")
	}

	summaries, err := runGatePolicyExperiment(evalRunOptions{
		Host:           realHost{},
		Experiment:     exp,
		Cases:          selectedCases,
		OutDir:         targetOutDir,
		MedianCycleMin: medianMin,
		Log:            os.Stdout,
	})
	if err != nil {
		return err
	}
	printEvalRunSummary(summaries)
	return nil
}
