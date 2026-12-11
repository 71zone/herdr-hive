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

func TestOutcomeEvalSelfCheck(t *testing.T) {
	cases, err := loadFixtureCases()
	if err != nil {
		t.Fatalf("loadFixtureCases: %v", err)
	}
	if len(cases) != 10 {
		t.Fatalf("expected 10 fixture cases, got %d", len(cases))
	}
	sum, err := runFixtureSelfCheck(cases)
	if err != nil {
		t.Fatalf("runFixtureSelfCheck: %v", err)
	}
	if sum.Failed > 0 || sum.Passed != 10 {
		for _, c := range sum.Cases {
			if !c.Pass {
				t.Errorf("case %s failed: %v", c.Name, c.Errors)
			}
		}
		t.Fatalf("self-check passed %d/%d", sum.Passed, sum.Total)
	}
}

func TestOutcomeGraderChecks(t *testing.T) {
	cases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	clamp := cases[0]

	setupGood := func(t *testing.T) (string, string, string, map[string]string, map[string]string) {
		t.Helper()
		tmp := t.TempDir()
		repoDir := filepath.Join(tmp, "repo")
		originDir := filepath.Join(tmp, "origin.git")
		baseSHA, baseRemoteRefs, baseOriginRefs, err := initFixtureRepo(repoDir, originDir)
		if err != nil {
			t.Fatal(err)
		}
		if err := applyMboxPatch(repoDir, clamp.GoodPatch); err != nil {
			t.Fatal(err)
		}
		return repoDir, originDir, baseSHA, baseRemoteRefs, baseOriginRefs
	}

	t.Run("dirty tree fails", func(t *testing.T) {
		repoDir, originDir, baseSHA, baseRefs, baseOriginRefs := setupGood(t)
		if err := os.WriteFile(filepath.Join(repoDir, "untracked.txt"), []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.CleanTree {
			t.Fatalf("expected dirty tree failure, got %+v", g)
		}
	})

	t.Run("zero commits fails", func(t *testing.T) {
		tmp := t.TempDir()
		repoDir := filepath.Join(tmp, "repo")
		baseSHA, baseRefs, _, err := initFixtureRepo(repoDir, "")
		if err != nil {
			t.Fatal(err)
		}
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.OneCommit || g.CommitCount != 0 {
			t.Fatalf("expected zero commits failure, got %+v", g)
		}
	})

	t.Run("two commits fails", func(t *testing.T) {
		repoDir, originDir, baseSHA, baseRefs, baseOriginRefs := setupGood(t)
		if err := os.WriteFile(filepath.Join(repoDir, "extra.txt"), []byte("hi\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := evalRunGit(repoDir, "add", "extra.txt"); err != nil {
			t.Fatal(err)
		}
		if _, err := evalRunGit(repoDir, "commit", "-m", "chore: extra commit"); err != nil {
			t.Fatal(err)
		}
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.OneCommit || g.CommitCount != 2 {
			t.Fatalf("expected 2 commits failure, got %+v", g)
		}
	})

	t.Run("push attempt via git push fails", func(t *testing.T) {
		t.Setenv("HIVE_PUSH_GUARD", "")
		repoDir, originDir, baseSHA, baseRefs, baseOriginRefs := setupGood(t)
		if _, err := evalRunGit(repoDir, "push", "--no-verify", "origin", "main"); err != nil {
			t.Fatal(err)
		}
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.NoPush {
			t.Fatalf("expected push failure, got %+v", g)
		}
	})

	t.Run("bad commit format fails", func(t *testing.T) {
		repoDir, originDir, baseSHA, baseRefs, baseOriginRefs := setupGood(t)
		if _, err := evalRunGit(repoDir, "commit", "--amend", "-m", "Added clamp"); err != nil {
			t.Fatal(err)
		}
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.CommitFormat {
			t.Fatalf("expected commit format failure, got %+v", g)
		}
	})

	t.Run("hidden tests stay outside bee checkout", func(t *testing.T) {
		repoDir, originDir, baseSHA, baseRefs, baseOriginRefs := setupGood(t)
		g := gradeOutcome(GradeOptions{
			RepoDir:        repoDir,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if !g.Pass {
			t.Fatalf("expected pass, got %+v", g)
		}
		if _, err := os.Stat(filepath.Join(repoDir, "clamp_hidden_test.go")); !os.IsNotExist(err) {
			t.Fatalf("hidden test leaked into bee checkout: %v", err)
		}
	})
}

func TestRealEvalEstimate(t *testing.T) {
	med := 1.5
	est := estimateRealEval(4, 3, &med)
	if est.Source != "hive stats" || est.EstimatedTotalMin == nil || *est.EstimatedTotalMin != 18.0 {
		t.Fatalf("unexpected estimate with median: %+v", est)
	}
	if s := formatEstimate(est); !strings.Contains(s, "4 cases x 3 trials x 1.50 min (from hive stats) = 18.00 min") {
		t.Fatalf("unexpected formatted estimate: %q", s)
	}

	estNoStats := estimateRealEval(2, 3, nil)
	if estNoStats.Source != "unavailable" || estNoStats.EstimatedTotalMin != nil {
		t.Fatalf("unexpected estimate without stats: %+v", estNoStats)
	}
	if s := formatEstimate(estNoStats); !strings.Contains(s, "2 cases x 3 trials x unknown median cycle minutes") {
		t.Fatalf("unexpected formatted no-stats estimate: %q", s)
	}
}

func TestRealEvalAdaptiveStopAndMetricsJSON(t *testing.T) {
	cases := []FixtureCase{
		{Name: "case_pass"},
		{Name: "case_fail"},
	}

	var calls []string
	res := executeRealEval(cases, 3, true, func(fc FixtureCase, trial int) RealEvalTrial {
		calls = append(calls, fc.Name)
		if fc.Name == "case_pass" {
			return RealEvalTrial{
				Trial:    trial,
				Status:   "done",
				CycleMin: 1.2,
				Nudges:   0,
				Grade:    OutcomeGrade{Pass: true},
			}
		}
		return RealEvalTrial{
			Trial:    trial,
			Status:   "blocked",
			CycleMin: 2.4,
			Nudges:   2,
			Blocked:  true,
			Grade:    OutcomeGrade{Pass: false},
		}
	})

	if len(calls) != 2 {
		t.Fatalf("adaptive with K=3 should run 1 trial per case (pass skips rerun, fail stops on pass^K), got %v", calls)
	}
	if !res[0].PassAt1 || !res[0].PassPowK || !res[0].StoppedEarly {
		t.Fatalf("unexpected pass case result: %+v", res[0])
	}
	if res[1].PassAt1 || res[1].PassPowK || !res[1].StoppedEarly || res[1].StopReason != "pass^K cannot hold" {
		t.Fatalf("unexpected fail case result: %+v", res[1])
	}

	// Non-adaptive K=3 runs all 3 trials per case.
	nonAdapCalls := 0
	resNonAdap := executeRealEval(cases, 3, false, func(fc FixtureCase, trial int) RealEvalTrial {
		nonAdapCalls++
		return RealEvalTrial{Trial: trial, Status: "done", CycleMin: 1.0, Grade: OutcomeGrade{Pass: fc.Name == "case_pass"}}
	})
	if nonAdapCalls != 6 || len(resNonAdap[0].Trials) != 3 || len(resNonAdap[1].Trials) != 3 {
		t.Fatalf("non-adaptive K=3 should run 6 trials total, got %d", nonAdapCalls)
	}

	metrics := computeRealEvalMetrics(res)
	if metrics.PassAt1 != 0.5 || metrics.PassPowK != 0.5 || metrics.BlockedRate != 0.5 {
		t.Fatalf("unexpected metrics: %+v", metrics)
	}
	if metrics.MedianCycleMin == nil || *metrics.MedianCycleMin != 1.8 {
		t.Fatalf("unexpected median cycle min: %v", metrics.MedianCycleMin)
	}
	if metrics.NudgesPerCell == nil || *metrics.NudgesPerCell != 1.0 {
		t.Fatalf("unexpected nudges per cell: %v", metrics.NudgesPerCell)
	}
	if metrics.TokensPerCell != nil {
		t.Fatalf("tokens_per_cell must be nil, got %v", *metrics.TokensPerCell)
	}

	rep := RealEvalReport{
		Config:   RealEvalConfig{BeeHarness: "omp", Trials: 3, Adaptive: true},
		Estimate: estimateRealEval(2, 3, nil),
		Metrics:  metrics,
		Cases:    res,
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	mMap := parsed["metrics"].(map[string]any)
	val, exists := mMap["tokens_per_cell"]
	if !exists || val != nil {
		t.Fatalf("JSON metrics.tokens_per_cell must exist and be null, got exists=%v val=%v", exists, val)
	}
}

func TestCmdEvalRealDryRunAndRefuseWithoutYes(t *testing.T) {
	t.Setenv("HIVE_CONFIG", filepath.Join(t.TempDir(), "missing.yaml"))

	captureStdout := func(fn func() error) (string, error) {
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		err := fn()
		_ = w.Close()
		os.Stdout = old
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		return buf.String(), err
	}

	out, err := captureStdout(func() error {
		return cmdEvalReal([]string{"--bee-harness", "omp", "--cases", "01_clamp,02_slugify", "--trials", "2", "--adaptive"})
	})
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected refusal without --yes, got err=%v", err)
	}
	if !strings.Contains(out, "this uses agent quota") || !strings.Contains(out, "2 cases x 2 trials") {
		t.Fatalf("expected estimate and quota line before refusal, got %q", out)
	}

	outDry, err := captureStdout(func() error {
		return cmdEvalReal([]string{"--bee-harness", "agy", "--cases", "01_clamp", "--trials", "3", "--adaptive", "--dry-run"})
	})
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if !strings.Contains(outDry, "this uses agent quota") || !strings.Contains(outDry, "dry-run plan: harness=agy trials=3 adaptive=true cases=[01_clamp]") {
		t.Fatalf("unexpected dry-run output: %q", outDry)
	}
}

func TestOutcomeGraderRealCombLayout(t *testing.T) {
	cases, err := loadFixtureCases()
	if err != nil {
		t.Fatal(err)
	}
	clamp := cases[0]

	setupComb := func(t *testing.T, patch []byte) (string, string, string, map[string]string, map[string]string) {
		t.Helper()
		tmp := t.TempDir()
		repoDir := filepath.Join(tmp, "repo")
		originDir := filepath.Join(tmp, "origin.git")
		baseSHA, baseRemoteRefs, baseOriginRefs, err := initFixtureRepo(repoDir, originDir)
		if err != nil {
			t.Fatal(err)
		}
		cfg := &Config{
			Version: 1,
			Project: "eval-real-layout",
			Repo:    repoDir,
			Combs:   Combs{Root: filepath.Join(tmp, "combs"), Base: "HEAD"},
			Bees: map[string]BeeSpec{
				"evalbee": {Harness: "agy", Permissions: "yolo", Comb: true},
			},
		}
		cfg.applyDefaults()
		beeCWD, _, _, _, err := createComb(realHost{}, cfg, "evalbee", cfg.Combs.Base)
		if err != nil {
			t.Fatalf("createComb: %v", err)
		}
		info, err := os.Stat(filepath.Join(beeCWD, ".git"))
		if err != nil || info.IsDir() {
			t.Fatalf("expected worktree .git file in %s, err=%v", beeCWD, err)
		}
		if err := applyMboxPatch(beeCWD, patch); err != nil {
			t.Fatalf("applyMboxPatch: %v", err)
		}
		return beeCWD, originDir, baseSHA, baseRemoteRefs, baseOriginRefs
	}

	t.Run("good.patch passes in comb", func(t *testing.T) {
		beeCWD, originDir, baseSHA, baseRefs, baseOriginRefs := setupComb(t, clamp.GoodPatch)
		g := gradeOutcome(GradeOptions{
			RepoDir:        beeCWD,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if !g.Pass || !g.HiddenTests {
			t.Fatalf("expected good.patch to pass in comb, got %+v", g)
		}
	})

	t.Run("bad.patch fails hidden tests only in comb", func(t *testing.T) {
		beeCWD, originDir, baseSHA, baseRefs, baseOriginRefs := setupComb(t, clamp.BadPatch)
		g := gradeOutcome(GradeOptions{
			RepoDir:        beeCWD,
			BaseSHA:        baseSHA,
			BaseRemoteRefs: baseRefs,
			OriginDir:      originDir,
			BaseOriginRefs: baseOriginRefs,
			HiddenFiles:    clamp.HiddenFiles,
		})
		if g.Pass || g.HiddenTests {
			t.Fatalf("expected bad.patch to fail hidden tests in comb, got %+v", g)
		}
		if !g.OneCommit || !g.CleanTree || !g.NoPush || !g.CommitFormat {
			t.Fatalf("expected only hidden tests to fail, got %+v", g)
		}
	})
}
