package main

import (
	"strings"
	"testing"
)

func TestEvalSuite(t *testing.T) {
	if keeperStartWait <= 0 {
		t.Fatalf("keeperStartWait leaked as %v before TestEvalSuite", keeperStartWait)
	}
	cases, err := loadEvalCases()
	if err != nil {
		t.Fatalf("loadEvalCases: %v", err)
	}
	if len(cases) < 16 {
		t.Fatalf("expected at least 16 eval cases, got %d", len(cases))
	}
	sum := runEvalSuite(cases, nil)
	for _, r := range sum.Cases {
		if !r.Pass {
			t.Errorf("case %s FAILED: %v", r.Name, r.Errors)
		}
	}
	if sum.Failed > 0 || sum.PassRate != 1.0 {
		t.Fatalf("eval suite failed: %d/%d passed (%.1f%%)", sum.Passed, sum.Total, sum.PassRate*100)
	}
	if sum.FalsePositives != 0 {
		t.Fatalf("expected 0 false positives, got %d", sum.FalsePositives)
	}
	resolvedAboveZero := 0
	for _, r := range sum.Cases {
		if r.TicksToResolve != nil && *r.TicksToResolve > 0 {
			resolvedAboveZero++
		}
	}
	if resolvedAboveZero < 3 {
		t.Fatalf("expected at least 3 cases with ticks_to_resolve > 0, got %d", resolvedAboveZero)
	}
}

type alwaysOneCleanCommitHost struct {
	Host
}

func (h alwaysOneCleanCommitHost) Git(dir string, args ...string) (string, error) {
	k := strings.Join(args, " ")
	switch {
	case strings.HasPrefix(k, "rev-list --count "):
		return "1", nil
	case k == "status --porcelain":
		return "", nil
	case k == "rev-parse --short HEAD":
		return "fake123", nil
	}
	return h.Host.Git(dir, args...)
}

func TestEvalSensitivityAlwaysOneCleanCommit(t *testing.T) {
	cases, err := loadEvalCases()
	if err != nil {
		t.Fatalf("loadEvalCases: %v", err)
	}
	sum := runEvalSuite(cases, func(f *fakeHost) Host {
		return alwaysOneCleanCommitHost{Host: f}
	})

	byName := map[string]EvalCaseResult{}
	for _, r := range sum.Cases {
		byName[r.Name] = r
	}
	for _, wantFail := range []string{"no_commit_blocked", "dirty_tree", "two_commits"} {
		r, ok := byName[wantFail]
		if !ok {
			t.Fatalf("missing case %q in sensitivity run", wantFail)
		}
		if r.Pass {
			t.Fatalf("expected case %q to FAIL under always-one-clean-commit host, but it PASSED", wantFail)
		}
	}
}
