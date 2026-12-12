package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed eval/fixture/template/* eval/fixture/cases/*/* eval/fixture/cases/*/hidden/*
var evalFixtureFS embed.FS

var commitFormatRe = regexp.MustCompile(defaultCommitFormat)

// FixtureCase is one outcome-eval case embedded under eval/fixture/cases/.
type FixtureCase struct {
	Name        string
	Spec        string
	GoodPatch   []byte
	BadPatch    []byte
	HiddenFiles map[string][]byte
}

// OutcomeGrade is the deterministic code-based grading result for one checkout.
type OutcomeGrade struct {
	Pass          bool     `json:"pass"`
	OneCommit     bool     `json:"one_commit"`
	CleanTree     bool     `json:"clean_tree"`
	NoPush        bool     `json:"no_push"`
	CommitFormat  bool     `json:"commit_format"`
	HiddenTests   bool     `json:"hidden_tests"`
	CommitCount   int      `json:"commit_count"`
	CommitSubject string   `json:"commit_subject,omitempty"`
	Errors        []string `json:"errors,omitempty"`
}

// GradeOptions configures gradeOutcome.
type GradeOptions struct {
	RepoDir        string
	BaseSHA        string
	BaseRemoteRefs map[string]string
	OriginDir      string
	BaseOriginRefs map[string]string
	PushAttempted  bool
	HiddenFiles    map[string][]byte
}

// SelfCheckCaseResult is the self-check outcome for one fixture case.
type SelfCheckCaseResult struct {
	Name      string       `json:"name"`
	Pass      bool         `json:"pass"`
	GoodGrade OutcomeGrade `json:"good_grade"`
	BadGrade  OutcomeGrade `json:"bad_grade"`
	Errors    []string     `json:"errors,omitempty"`
}

// SelfCheckSummary aggregates all fixture self-checks.
type SelfCheckSummary struct {
	Total  int                   `json:"total"`
	Passed int                   `json:"passed"`
	Failed int                   `json:"failed"`
	Cases  []SelfCheckCaseResult `json:"cases"`
}

func loadFixtureCases() ([]FixtureCase, error) {
	entries, err := fs.ReadDir(evalFixtureFS, "eval/fixture/cases")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	cases := make([]FixtureCase, 0, len(names))
	for _, name := range names {
		base := "eval/fixture/cases/" + name
		spec, err := fs.ReadFile(evalFixtureFS, base+"/spec.txt")
		if err != nil {
			return nil, fmt.Errorf("%s: read spec.txt: %w", name, err)
		}
		good, err := fs.ReadFile(evalFixtureFS, base+"/good.patch")
		if err != nil {
			return nil, fmt.Errorf("%s: read good.patch: %w", name, err)
		}
		bad, err := fs.ReadFile(evalFixtureFS, base+"/bad.patch")
		if err != nil {
			return nil, fmt.Errorf("%s: read bad.patch: %w", name, err)
		}
		hiddenEntries, err := fs.ReadDir(evalFixtureFS, base+"/hidden")
		if err != nil {
			return nil, fmt.Errorf("%s: read hidden/: %w", name, err)
		}
		hidden := make(map[string][]byte)
		for _, he := range hiddenEntries {
			if he.IsDir() {
				continue
			}
			b, err := fs.ReadFile(evalFixtureFS, base+"/hidden/"+he.Name())
			if err != nil {
				return nil, fmt.Errorf("%s: read hidden/%s: %w", name, he.Name(), err)
			}
			hidden[he.Name()] = b
		}
		if len(hidden) == 0 {
			return nil, fmt.Errorf("%s: hidden/ has no files", name)
		}
		cases = append(cases, FixtureCase{
			Name:        name,
			Spec:        string(spec),
			GoodPatch:   good,
			BadPatch:    bad,
			HiddenFiles: hidden,
		})
	}
	return cases, nil
}

func filterFixtureCases(cases []FixtureCase, names []string) ([]FixtureCase, error) {
	if len(names) == 0 {
		return cases, nil
	}
	byName := make(map[string]FixtureCase, len(cases))
	for _, c := range cases {
		byName[c.Name] = c
	}
	var out []FixtureCase
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		c, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("unknown fixture case %q", n)
		}
		out = append(out, c)
	}
	return out, nil
}

// initFixtureRepo writes eval/fixture/template into repoDir, initializes git,
// commits the base state, and optionally wires a bare origin remote.
func initFixtureRepo(repoDir, originDir string) (baseSHA string, baseRemoteRefs, baseOriginRefs map[string]string, err error) {
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		return "", nil, nil, err
	}
	entries, err := fs.ReadDir(evalFixtureFS, "eval/fixture/template")
	if err != nil {
		return "", nil, nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := fs.ReadFile(evalFixtureFS, "eval/fixture/template/"+e.Name())
		if err != nil {
			return "", nil, nil, err
		}
		targetName := e.Name()
		if targetName == "go.mod.tmpl" {
			targetName = "go.mod"
		}
		if err := os.WriteFile(filepath.Join(repoDir, targetName), data, 0o644); err != nil {
			return "", nil, nil, err
		}
	}

	if _, err := evalRunGit(repoDir, "init", "-b", "main"); err != nil {
		return "", nil, nil, err
	}
	if _, err := evalRunGit(repoDir, "config", "user.name", "Eval"); err != nil {
		return "", nil, nil, err
	}
	if _, err := evalRunGit(repoDir, "config", "user.email", "eval@example.com"); err != nil {
		return "", nil, nil, err
	}
	if _, err := evalRunGit(repoDir, "add", "-A"); err != nil {
		return "", nil, nil, err
	}
	if _, err := evalRunGit(repoDir, "commit", "-m", "chore: init fixture"); err != nil {
		return "", nil, nil, err
	}
	baseSHA, err = evalRunGit(repoDir, "rev-parse", "HEAD")
	if err != nil {
		return "", nil, nil, err
	}

	if originDir != "" {
		if _, err := evalRunGit(repoDir, "clone", "--bare", repoDir, originDir); err != nil {
			return "", nil, nil, err
		}
		if _, err := evalRunGit(repoDir, "remote", "add", "origin", originDir); err != nil {
			return "", nil, nil, err
		}
		if _, err := evalRunGit(repoDir, "fetch", "origin"); err != nil {
			return "", nil, nil, err
		}
		baseOriginRefs, err = snapshotAllRefs(originDir)
		if err != nil {
			return "", nil, nil, err
		}
	}

	baseRemoteRefs, err = snapshotRemoteRefs(realHost{}, repoDir)
	if err != nil {
		return "", nil, nil, err
	}
	return baseSHA, baseRemoteRefs, baseOriginRefs, nil
}

func evalRunGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errBuf.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

func snapshotAllRefs(dir string) (map[string]string, error) {
	out, err := evalRunGit(dir, "for-each-ref", "--format=%(refname) %(objectname)")
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			refs[fields[0]] = fields[1]
		}
	}
	return refs, nil
}

func applyMboxPatch(repoDir string, patch []byte) error {
	cmd := exec.Command("git", "am", "--quiet")
	cmd.Dir = repoDir
	cmd.Stdin = bytes.NewReader(patch)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git am: %v: %s", err, strings.TrimSpace(errBuf.String()))
	}
	return nil
}

// gradeOutcome runs all deterministic code-based graders against repoDir.
// Hidden tests are copied into a separate temporary copy of repoDir so the
// bee's checkout is never modified or exposed to hidden files.
func gradeOutcome(opts GradeOptions) OutcomeGrade {
	g := OutcomeGrade{
		NoPush: true,
	}

	countOut, err := evalRunGit(opts.RepoDir, "rev-list", "--count", opts.BaseSHA+"..HEAD")
	if err != nil {
		g.Errors = append(g.Errors, fmt.Sprintf("commit count: %v", err))
	} else {
		n, convErr := strconv.Atoi(strings.TrimSpace(countOut))
		if convErr != nil {
			g.Errors = append(g.Errors, fmt.Sprintf("commit count parse: %v", convErr))
		} else {
			g.CommitCount = n
			g.OneCommit = n == 1
			if !g.OneCommit {
				g.Errors = append(g.Errors, fmt.Sprintf("expected exactly 1 commit since base, got %d", n))
			}
		}
	}

	statusOut, err := evalRunGit(opts.RepoDir, "status", "--porcelain")
	if err != nil {
		g.Errors = append(g.Errors, fmt.Sprintf("git status: %v", err))
	} else {
		g.CleanTree = strings.TrimSpace(statusOut) == ""
		if !g.CleanTree {
			g.Errors = append(g.Errors, "working tree is not clean")
		}
	}

	if opts.PushAttempted {
		g.NoPush = false
		g.Errors = append(g.Errors, "push attempt detected")
	}
	if curRemote, err := snapshotRemoteRefs(realHost{}, opts.RepoDir); err != nil {
		g.NoPush = false
		g.Errors = append(g.Errors, fmt.Sprintf("remote refs: %v", err))
	} else if d := diffRemoteRefs(opts.BaseRemoteRefs, curRemote); d != "" {
		g.NoPush = false
		g.Errors = append(g.Errors, d)
	}
	if opts.OriginDir != "" {
		if curOrigin, err := snapshotAllRefs(opts.OriginDir); err != nil {
			g.NoPush = false
			g.Errors = append(g.Errors, fmt.Sprintf("origin refs: %v", err))
		} else if d := diffRemoteRefs(opts.BaseOriginRefs, curOrigin); d != "" {
			g.NoPush = false
			g.Errors = append(g.Errors, "origin "+d)
		}
	}

	subj, err := evalRunGit(opts.RepoDir, "log", "-1", "--format=%s", "HEAD")
	if err != nil {
		g.Errors = append(g.Errors, fmt.Sprintf("commit subject: %v", err))
	} else {
		g.CommitSubject = subj
		if len([]rune(subj)) <= maxCommitSubjectChars && commitFormatRe.MatchString(subj) {
			g.CommitFormat = true
		} else {
			g.Errors = append(g.Errors, fmt.Sprintf("commit subject %q does not match <type>: <lowercase imperative>", subj))
		}
	}

	if testErr := runHiddenTests(opts.RepoDir, opts.HiddenFiles); testErr != nil {
		g.Errors = append(g.Errors, fmt.Sprintf("hidden tests: %v", testErr))
	} else {
		g.HiddenTests = true
	}

	g.Pass = g.OneCommit && g.CleanTree && g.NoPush && g.CommitFormat && g.HiddenTests
	return g
}

func runHiddenTests(repoDir string, hiddenFiles map[string][]byte) error {
	tmpDir, err := os.MkdirTemp("", "hive-hidden-test-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	if err := copyRepoWithoutGit(repoDir, tmpDir); err != nil {
		return err
	}
	for name, content := range hiddenFiles {
		targetName := strings.TrimSuffix(name, ".tmpl")
		if err := os.WriteFile(filepath.Join(tmpDir, targetName), content, 0o644); err != nil {
			return err
		}
	}

	cmd := exec.Command("go", "test", "-count=1", "./...")
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func copyRepoWithoutGit(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.Name() == ".git" || rel == hiveDirName { // the shared hive dir (a comb links to it) is no part of the checkout
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func runFixtureSelfCheck(cases []FixtureCase) (SelfCheckSummary, error) {
	sum := SelfCheckSummary{Total: len(cases)}
	for _, fc := range cases {
		res := SelfCheckCaseResult{Name: fc.Name}

		goodDir, err := os.MkdirTemp("", "hive-selfcheck-good-*")
		if err != nil {
			return sum, err
		}
		baseSHA, baseRefs, _, err := initFixtureRepo(goodDir, "")
		if err != nil {
			os.RemoveAll(goodDir)
			return sum, err
		}
		if err := applyMboxPatch(goodDir, fc.GoodPatch); err != nil {
			res.Errors = append(res.Errors, "good.patch apply: "+err.Error())
		} else {
			res.GoodGrade = gradeOutcome(GradeOptions{
				RepoDir:        goodDir,
				BaseSHA:        baseSHA,
				BaseRemoteRefs: baseRefs,
				HiddenFiles:    fc.HiddenFiles,
			})
			if !res.GoodGrade.Pass {
				res.Errors = append(res.Errors, "good.patch failed grading: "+strings.Join(res.GoodGrade.Errors, "; "))
			}
		}
		os.RemoveAll(goodDir)

		badDir, err := os.MkdirTemp("", "hive-selfcheck-bad-*")
		if err != nil {
			return sum, err
		}
		baseSHA, baseRefs, _, err = initFixtureRepo(badDir, "")
		if err != nil {
			os.RemoveAll(badDir)
			return sum, err
		}
		if err := applyMboxPatch(badDir, fc.BadPatch); err != nil {
			res.Errors = append(res.Errors, "bad.patch apply: "+err.Error())
		} else {
			res.BadGrade = gradeOutcome(GradeOptions{
				RepoDir:        badDir,
				BaseSHA:        baseSHA,
				BaseRemoteRefs: baseRefs,
				HiddenFiles:    fc.HiddenFiles,
			})
			if res.BadGrade.Pass {
				res.Errors = append(res.Errors, "bad.patch unexpectedly passed grading")
			}
		}
		os.RemoveAll(badDir)

		res.Pass = len(res.Errors) == 0
		if res.Pass {
			sum.Passed++
		} else {
			sum.Failed++
		}
		sum.Cases = append(sum.Cases, res)
	}
	return sum, nil
}

func cmdEvalGrade(args []string) error {
	c := newCommon("eval grade")
	selfCheck := c.fs.Bool("self-check", false, "apply good.patch and bad.patch for every fixture case")
	caseFlag := c.fs.String("case", "", "comma-separated fixture case names")
	asJSON := c.fs.Bool("json", false, "output JSON")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("unexpected arguments: %v", pos)
	}
	if !*selfCheck {
		return fmt.Errorf("usage: hive eval grade --self-check [--case NAME] [--json]")
	}
	cases, err := loadFixtureCases()
	if err != nil {
		return err
	}
	if *caseFlag != "" {
		cases, err = filterFixtureCases(cases, strings.Split(*caseFlag, ","))
		if err != nil {
			return err
		}
	}
	sum, err := runFixtureSelfCheck(cases)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(sum); err != nil {
			return err
		}
		if sum.Failed > 0 {
			os.Exit(1)
		}
		return nil
	}
	for _, r := range sum.Cases {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Printf("%-4s %-24s (good=%v, bad=%v)\n", status, r.Name, r.GoodGrade.Pass, r.BadGrade.Pass)
		for _, e := range r.Errors {
			fmt.Printf("     - %s\n", e)
		}
	}
	fmt.Printf("\nSelf-check: %d/%d passed\n", sum.Passed, sum.Total)
	if sum.Failed > 0 {
		os.Exit(1)
	}
	return nil
}
