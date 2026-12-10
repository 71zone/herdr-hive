package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "README")
	runGit(t, dir, "commit", "-m", "init")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = cleanGitEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestDetectHookFramework(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}

	for _, name := range []string{"lefthook.yml", "lefthook.yaml", "lefthook.json", ".lefthook.yml", "lefthook-local.yml"} {
		repo := initTempGitRepo(t)
		if err := os.WriteFile(filepath.Join(repo, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := detectHookFramework(h, repo); got != hookLefthook {
			t.Fatalf("%s: got %s, want lefthook", name, got)
		}
	}

	huskyDirRepo := initTempGitRepo(t)
	if err := os.MkdirAll(filepath.Join(huskyDirRepo, ".husky"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectHookFramework(h, huskyDirRepo); got != hookHusky {
		t.Fatalf(".husky dir: got %s, want husky", got)
	}

	huskyCfgRepo := initTempGitRepo(t)
	runGit(t, huskyCfgRepo, "config", "core.hooksPath", ".husky")
	if got := detectHookFramework(h, huskyCfgRepo); got != hookHusky {
		t.Fatalf("core.hooksPath=.husky: got %s, want husky", got)
	}

	plainHookRepo := initTempGitRepo(t)
	if err := os.WriteFile(filepath.Join(plainHookRepo, ".git", "hooks", "pre-push"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectHookFramework(h, plainHookRepo); got != hookPlain {
		t.Fatalf(".git/hooks/pre-push: got %s, want plain", got)
	}

	plainCfgRepo := initTempGitRepo(t)
	runGit(t, plainCfgRepo, "config", "core.hooksPath", ".githooks")
	if got := detectHookFramework(h, plainCfgRepo); got != hookPlain {
		t.Fatalf("core.hooksPath=.githooks: got %s, want plain", got)
	}

	noneRepo := initTempGitRepo(t)
	if got := detectHookFramework(h, noneRepo); got != hookNone {
		t.Fatalf("empty repo: got %s, want none", got)
	}
}

func TestLefthookInstallIdempotentAndUninstall(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("pre-push:\n  commands:\n    test:\n      run: go test ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "lefthook.yml")
	runGit(t, repo, "commit", "-m", "add lefthook")

	if _, _, err := installRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	if st := inspectRepoGuard(h, ".", repo); !st.Installed || st.Framework != hookLefthook || st.File != "lefthook-local.yml" {
		t.Fatalf("status after install: %+v", st)
	}
	if out := runGit(t, repo, "status", "--porcelain"); out != "" {
		t.Fatalf("lefthook-local.yml leaked into git status: %q", out)
	}

	first, err := os.ReadFile(filepath.Join(repo, "lefthook-local.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "hive-push-guard") || !strings.Contains(string(first), "priority: 1") {
		t.Fatalf("unexpected lefthook-local.yml:\n%s", first)
	}

	// Idempotent on second install.
	if _, _, err := installRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(repo, "lefthook-local.yml"))
	if string(second) != string(first) {
		t.Fatalf("not idempotent:\n%s\nvs\n%s", first, second)
	}

	// Uninstall removes lefthook-local.yml when empty and cleans exclude.
	if _, err := uninstallRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, "lefthook-local.yml")); !os.IsNotExist(err) {
		t.Fatalf("lefthook-local.yml still exists")
	}
	if isExcludedInGitInfo(h, repo, "lefthook-local.yml") {
		t.Fatalf("exclude entry not removed")
	}
}

func TestLefthookPreservesExistingLocalConfigAndExcludes(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	os.WriteFile(filepath.Join(repo, "lefthook-local.yml"), []byte("pre-commit:\n  commands:\n    lint:\n      run: echo lint\npre-push:\n  commands:\n    extra:\n      run: echo extra\n"), 0o644)
	excl := filepath.Join(repo, ".git", "info", "exclude")
	os.MkdirAll(filepath.Dir(excl), 0o755)
	os.WriteFile(excl, []byte(".envrc\n"), 0o644)

	if _, _, err := installRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := uninstallRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filepath.Join(repo, "lefthook-local.yml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "hive-push-guard") || !strings.Contains(s, "lint") || !strings.Contains(s, "extra") {
		t.Fatalf("uninstall corrupted lefthook-local.yml:\n%s", s)
	}
	exB, _ := os.ReadFile(excl)
	if strings.Contains(string(exB), "lefthook-local.yml") || !strings.Contains(string(exB), ".envrc") {
		t.Fatalf("exclude corrupted:\n%s", exB)
	}
}

func TestHuskyUsesCoreHooksPathEnvAndUninstallCleansLegacy(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.MkdirAll(filepath.Join(repo, ".husky"), 0o755)

	// Status reports core.hooksPath (env) and is installed by default.
	st := inspectRepoGuard(h, ".", repo)
	if st.Framework != hookHusky || !st.Installed || st.File != "core.hooksPath (env)" {
		t.Fatalf("unexpected husky status: %+v", st)
	}

	// Install writes state hooks dir without touching the repo.
	if _, msg, err := installRepoGuard(h, repo); err != nil || !strings.Contains(msg, "core.hooksPath") {
		t.Fatalf("installRepoGuard: msg=%q err=%v", msg, err)
	}
	if out := runGit(t, repo, "status", "--porcelain", "-uall"); out != "" {
		t.Fatalf("expected clean repo after husky guard install, got %q", out)
	}

	// Uninstall cleans up legacy # hive-push-guard:start..end block if present.
	pp := filepath.Join(repo, ".husky", "pre-push")
	os.WriteFile(pp, []byte("#!/bin/sh\n"+huskyGuardStart+"\necho blocked\n"+huskyGuardEnd+"\nnpm test\n"), 0o755)
	if _, err := uninstallRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(pp)
	if strings.Contains(string(after), huskyGuardStart) || !strings.Contains(string(after), "npm test") {
		t.Fatalf("uninstall corrupted .husky/pre-push:\n%s", after)
	}
}

func TestPlainPrePushHookBlocksBeeAndChainsForHumanAndQueen(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	repo := initTempGitRepo(t)
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare")
	runGit(t, repo, "remote", "add", "origin", remote)
	runGit(t, repo, "push", "-u", "origin", "main")

	marker := filepath.Join(t.TempDir(), "project-hook-ran")
	projHook := filepath.Join(repo, ".git", "hooks", "pre-push")
	if err := os.WriteFile(projHook, []byte("#!/bin/sh\ntouch "+marker+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	hooksDir, err := ensurePlainPrePushHook()
	if err != nil {
		t.Fatal(err)
	}

	// Make a new commit to push.
	os.WriteFile(filepath.Join(repo, "f.txt"), []byte("v2\n"), 0o644)
	runGit(t, repo, "add", "f.txt")
	runGit(t, repo, "commit", "-m", "v2")

	// Bee (HIVE_PUSH_GUARD=1 + GIT_CONFIG core.hooksPath) is blocked and does NOT run project hook.
	beeCmd := exec.Command("git", "-C", repo, "push", "origin", "main")
	beeCmd.Env = append(cleanGitEnv(os.Environ()),
		"HIVE_PUSH_GUARD=1",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.hooksPath",
		"GIT_CONFIG_VALUE_0="+hooksDir,
	)
	out, err := beeCmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected bee push to fail, output:\n%s", out)
	}
	if !strings.Contains(string(out), "hive: git push is blocked for agents") {
		t.Fatalf("missing block message in:\n%s", out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("project pre-push hook ran when bee was blocked")
	}

	// Queen (HIVE_PUSH_GUARD unset + GIT_CONFIG core.hooksPath) is NOT blocked and runs project hook.
	queenCmd := exec.Command("git", "-C", repo, "push", "origin", "main")
	queenCmd.Env = append(cleanGitEnv(os.Environ()),
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.hooksPath",
		"GIT_CONFIG_VALUE_0="+hooksDir,
	)
	if out, err := queenCmd.CombinedOutput(); err != nil {
		t.Fatalf("queen push failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("project pre-push hook did not run for queen: %v", err)
	}

	// Human (env unset) is NOT blocked.
	os.Remove(marker)
	os.WriteFile(filepath.Join(repo, "f.txt"), []byte("v3\n"), 0o644)
	runGit(t, repo, "add", "f.txt")
	runGit(t, repo, "commit", "-m", "v3")
	humanCmd := exec.Command("git", "-C", repo, "push", "origin", "main")
	humanCmd.Env = cleanGitEnv(os.Environ())
	if out, err := humanCmd.CombinedOutput(); err != nil {
		t.Fatalf("human push failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("project pre-push hook did not run for human: %v", err)
	}
}

func TestSpawnSkipsCoreHooksPathForLefthookAndSetsCoreHooksPathForHusky(t *testing.T) {
	startRetryDelay = 0
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	agyEnv(t, `{}`)

	// Case 1: lefthook repo -> no GIT_CONFIG_KEY_0=core.hooksPath, HIVE_PUSH_GUARD=1 for bee, unset for queen.
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	cfg := &Config{
		Version: 1, Project: "p", Repo: repo, Workspace: "w1",
		Combs: Combs{Root: filepath.Join(t.TempDir(), "wt"), Base: "HEAD"},
		Queen: BeeSpec{Harness: "omp"},
		Bees:  map[string]BeeSpec{"dev": {Harness: "omp"}},
	}
	f := newFake()
	if _, _, err := Spawn(f, cfg, newState("p"), "dev"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(f.tabEnv, "GIT_CONFIG_KEY_0=core.hooksPath") {
		t.Fatalf("core.hooksPath must not be set for lefthook repo: %v", f.tabEnv)
	}
	if !slices.Contains(f.tabEnv, "HIVE_PUSH_GUARD=1") || !slices.Contains(f.tabEnv, "HIVE_BEE=dev") {
		t.Fatalf("missing bee guard env: %v", f.tabEnv)
	}

	fq := newFake()
	if _, _, err := Spawn(fq, cfg, newState("p"), "queen"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(fq.tabEnv, "HIVE_PUSH_GUARD=1") {
		t.Fatalf("queen must not get HIVE_PUSH_GUARD=1: %v", fq.tabEnv)
	}

	// Case 2: meta-workspace where parent is none and child is husky -> core.hooksPath IS set.
	parent := initTempGitRepo(t)
	child := filepath.Join(parent, "api")
	os.MkdirAll(filepath.Join(child, ".git"), 0o755)
	os.MkdirAll(filepath.Join(child, ".husky"), 0o755)
	metaCfg := &Config{
		Version: 1, Project: "pm", Repo: parent, Repos: []string{"auto"}, Workspace: "w1",
		Combs: Combs{Root: filepath.Join(t.TempDir(), "wt"), Base: "HEAD"},
		Queen: BeeSpec{Harness: "omp"},
		Bees:  map[string]BeeSpec{"dev": {Harness: "omp"}},
	}
	fm := newFake()
	if _, _, err := Spawn(fm, metaCfg, newState("pm"), "dev"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fm.tabEnv, "GIT_CONFIG_KEY_0=core.hooksPath") {
		t.Fatalf("core.hooksPath must be set for husky workspace: %v", fm.tabEnv)
	}
}

func TestCombCopiesLefthookLocal(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	runGit(t, repo, "add", "lefthook.yml")
	runGit(t, repo, "commit", "-m", "lefthook")
	// Even without installing on main first, createComb writes lefthook-local.yml in the comb.
	cfg := &Config{
		Version: 1, Project: "p", Repo: repo,
		Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
	}
	wt, _, _, _, err := createComb(h, cfg, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	defer removeComb(h, repo, wt, nil, nil, true)
	if !hasLefthookGuard(wt) {
		t.Fatalf("lefthook-local.yml guard missing in comb")
	}
	if out := runGit(t, wt, "status", "--porcelain"); out != "" {
		t.Fatalf("comb git status not clean: %q", out)
	}
}

func TestWorkspaceTargetsIncludesCombs(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	runGit(t, repo, "add", "lefthook.yml")
	runGit(t, repo, "commit", "-m", "lefthook")

	wt := filepath.Join(t.TempDir(), "wt1")
	runGit(t, repo, "worktree", "add", "-b", "hive/dev-1", wt, "HEAD")
	defer runGit(t, repo, "worktree", "remove", "--force", wt)

	cfg := &Config{Version: 1, Project: "p", Repo: repo}
	targets, err := workspaceTargets(h, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets (main + comb), got %d: %+v", len(targets), targets)
	}

	// Install for all targets, verify both main and comb are protected and clean.
	for _, tgt := range targets {
		if _, _, err := installRepoGuard(h, tgt.path); err != nil {
			t.Fatal(err)
		}
		if st := inspectRepoGuard(h, tgt.label, tgt.path); !st.Installed {
			t.Fatalf("target %s not installed after install: %+v", tgt.label, st)
		}
		if out := runGit(t, tgt.path, "status", "--porcelain"); out != "" {
			t.Fatalf("target %s not clean: %q", tgt.label, out)
		}
	}
}

func TestGuardWarnings(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	cfg := &Config{Version: 1, Project: "p", Repo: repo}
	warns, err := guardWarnings(h, cfg)
	if err != nil || len(warns) != 1 || !strings.Contains(warns[0], "lefthook") {
		t.Fatalf("warns=%v err=%v", warns, err)
	}
	if _, _, err := installRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	warns, err = guardWarnings(h, cfg)
	if err != nil || len(warns) != 0 {
		t.Fatalf("expected no warnings after install, got %v err=%v", warns, err)
	}
}

func cleanGitEnv(env []string) []string {
	var out []string
	for _, e := range env {
		if strings.HasPrefix(e, "HIVE_PUSH_GUARD=") || strings.HasPrefix(e, "GIT_CONFIG_") {
			continue
		}
		out = append(out, e)
	}
	return out
}

func filterEnv(env []string, drop string) []string {
	prefix := drop + "="
	var out []string
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return out
}

func runShellCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestFrameworkE2E(t *testing.T) {
	if os.Getenv("HIVE_FRAMEWORK_E2E") != "1" {
		t.Skip("set HIVE_FRAMEWORK_E2E=1 to run real npm lefthook/husky E2E tests")
	}
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	baseEnv := cleanGitEnv(os.Environ())
	h := realHost{}

	setupRemoteAndClone := func(t *testing.T) (remote, mainRepo string) {
		t.Helper()
		tmp := t.TempDir()
		remote = filepath.Join(tmp, "remote.git")
		mainRepo = filepath.Join(tmp, "main")
		if out, err := runShellCmd(t, tmp, baseEnv, "git", "init", "--bare", remote); err != nil {
			t.Fatalf("git init --bare: %v\n%s", err, out)
		}
		if out, err := runShellCmd(t, tmp, baseEnv, "git", "clone", remote, mainRepo); err != nil {
			t.Fatalf("git clone: %v\n%s", err, out)
		}
		runGit(t, mainRepo, "config", "user.email", "test@example.com")
		runGit(t, mainRepo, "config", "user.name", "Test")
		runGit(t, mainRepo, "checkout", "-b", "main")
		return remote, mainRepo
	}

	verifySixCases := func(t *testing.T, fw string, mainRepo string, cfg *Config, combDir string, checkCombHookOutput bool) {
		t.Helper()
		// 1. Clean git status in the comb.
		if st := runGit(t, combDir, "status", "--porcelain"); st != "" {
			t.Fatalf("%s: comb git status not clean: %q", fw, st)
		}

		beeExtraEnv, err := pushGuardEnv(h, cfg, "dev", nil, nil)
		if err != nil {
			t.Fatalf("%s: pushGuardEnv: %v", fw, err)
		}
		beeEnv := append(append([]string{}, baseEnv...), beeExtraEnv...)

		// 2. Bee push from main checkout is blocked.
		if err := os.WriteFile(filepath.Join(mainRepo, "m1.txt"), []byte("m1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, mainRepo, "add", "m1.txt")
		runGit(t, mainRepo, "commit", "-m", "m1")
		if out, err := runShellCmd(t, mainRepo, beeEnv, "git", "push", "origin", "main"); err == nil {
			t.Fatalf("%s: bee push from main succeeded, want blocked:\n%s", fw, out)
		} else if !strings.Contains(out, "hive: git push is blocked for agents") {
			t.Fatalf("%s: bee push from main missing guard msg:\n%s", fw, out)
		}

		// 3. Human push from main checkout passes and runs project hook.
		if out, err := runShellCmd(t, mainRepo, baseEnv, "git", "push", "origin", "main"); err != nil {
			t.Fatalf("%s: human push from main failed: %v\n%s", fw, err, out)
		} else if !strings.Contains(out, "PROJECT_HOOK_RAN") {
			t.Fatalf("%s: project hook output missing on human push from main:\n%s", fw, out)
		}

		// 4. Bee push from worktree (comb) is blocked.
		if err := os.WriteFile(filepath.Join(combDir, "w1.txt"), []byte("w1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, combDir, "add", "w1.txt")
		runGit(t, combDir, "commit", "-m", "w1")
		if out, err := runShellCmd(t, combDir, beeEnv, "git", "push", "origin", "HEAD"); err == nil {
			t.Fatalf("%s: bee push from comb succeeded, want blocked:\n%s", fw, out)
		} else if !strings.Contains(out, "hive: git push is blocked for agents") {
			t.Fatalf("%s: bee push from comb missing guard msg:\n%s", fw, out)
		}

		// 5. Human push from worktree (comb) passes.
		if out, err := runShellCmd(t, combDir, baseEnv, "git", "push", "origin", "HEAD"); err != nil {
			t.Fatalf("%s: human push from comb failed: %v\n%s", fw, err, out)
		} else if checkCombHookOutput && !strings.Contains(out, "PROJECT_HOOK_RAN") {
			t.Fatalf("%s: project hook output missing on human push from comb:\n%s", fw, out)
		}

		// 6. Clean git status in comb after pushes.
		if st := runGit(t, combDir, "status", "--porcelain"); st != "" {
			t.Fatalf("%s: comb git status not clean after pushes: %q", fw, st)
		}
	}

	t.Run("lefthook", func(t *testing.T) {
		_, mainRepo := setupRemoteAndClone(t)
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "init", "-y"); err != nil {
			t.Fatalf("npm init: %v\n%s", err, out)
		}
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "install", "-D", "lefthook"); err != nil {
			t.Fatalf("npm install lefthook: %v\n%s", err, out)
		}
		os.WriteFile(filepath.Join(mainRepo, ".gitignore"), []byte("node_modules\n"), 0o644)
		os.WriteFile(filepath.Join(mainRepo, "lefthook.yml"), []byte("pre-push:\n  commands:\n    proj:\n      run: echo PROJECT_HOOK_RAN\n"), 0o644)
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npx", "lefthook", "install"); err != nil {
			t.Fatalf("npx lefthook install: %v\n%s", err, out)
		}
		runGit(t, mainRepo, "add", ".")
		runGit(t, mainRepo, "commit", "-m", "init lefthook")
		runGit(t, mainRepo, "push", "-u", "origin", "main")

		if _, _, err := installRepoGuard(h, mainRepo); err != nil {
			t.Fatalf("installRepoGuard: %v", err)
		}
		cfg := &Config{
			Version: 1, Project: "e2e-lh", Repo: mainRepo,
			Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
		}
		combDir, _, _, _, err := createComb(h, cfg, "dev", "")
		if err != nil {
			t.Fatalf("createComb: %v", err)
		}
		defer removeComb(h, mainRepo, combDir, nil, nil, true)

		verifySixCases(t, "lefthook", mainRepo, cfg, combDir, true)
	})

	t.Run("husky", func(t *testing.T) {
		_, mainRepo := setupRemoteAndClone(t)
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "init", "-y"); err != nil {
			t.Fatalf("npm init: %v\n%s", err, out)
		}
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "install", "-D", "husky"); err != nil {
			t.Fatalf("npm install husky: %v\n%s", err, out)
		}
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npx", "husky", "init"); err != nil {
			t.Fatalf("npx husky init: %v\n%s", err, out)
		}
		os.WriteFile(filepath.Join(mainRepo, ".gitignore"), []byte("node_modules\n"), 0o644)
		os.WriteFile(filepath.Join(mainRepo, ".husky", "pre-commit"), []byte("exit 0\n"), 0o755)
		os.WriteFile(filepath.Join(mainRepo, ".husky", "pre-push"), []byte("echo PROJECT_HOOK_RAN\n"), 0o755)
		runGit(t, mainRepo, "add", ".")
		runGit(t, mainRepo, "commit", "-m", "init husky")
		runGit(t, mainRepo, "push", "-u", "origin", "main")

		if _, _, err := installRepoGuard(h, mainRepo); err != nil {
			t.Fatalf("installRepoGuard: %v", err)
		}
		cfg := &Config{
			Version: 1, Project: "e2e-husky", Repo: mainRepo,
			Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
		}
		combDir, _, _, _, err := createComb(h, cfg, "dev", "")
		if err != nil {
			t.Fatalf("createComb: %v", err)
		}
		defer removeComb(h, mainRepo, combDir, nil, nil, true)

		verifySixCases(t, "husky", mainRepo, cfg, combDir, false)
	})

	t.Run("lefthook_spawn_after_install", func(t *testing.T) {
		_, mainRepo := setupRemoteAndClone(t)
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "init", "-y"); err != nil {
			t.Fatalf("npm init: %v\n%s", err, out)
		}
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npm", "install", "-D", "lefthook"); err != nil {
			t.Fatalf("npm install lefthook: %v\n%s", err, out)
		}
		os.WriteFile(filepath.Join(mainRepo, ".gitignore"), []byte("node_modules\n"), 0o644)
		os.WriteFile(filepath.Join(mainRepo, "lefthook.yml"), []byte("pre-push:\n  commands:\n    proj:\n      run: echo PROJECT_HOOK_RAN\n"), 0o644)
		if out, err := runShellCmd(t, mainRepo, baseEnv, "npx", "lefthook", "install"); err != nil {
			t.Fatalf("npx lefthook install: %v\n%s", err, out)
		}
		runGit(t, mainRepo, "add", ".")
		runGit(t, mainRepo, "commit", "-m", "init lefthook")
		runGit(t, mainRepo, "push", "-u", "origin", "main")

		// Install guard on mainRepo BEFORE spawning a new bee comb.
		if _, _, err := installRepoGuard(h, mainRepo); err != nil {
			t.Fatalf("installRepoGuard: %v", err)
		}

		fh := newFakeHerdrRealGit()
		cfg := &Config{
			Version: 1, Project: "e2e-lh-spawn", Repo: mainRepo, Workspace: "w1",
			Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
			Queen: BeeSpec{Harness: "omp"},
			Bees:  map[string]BeeSpec{"dev2": {Harness: "omp", Comb: true}},
		}
		cfg.applyDefaults()
		w, started, err := Spawn(fh, cfg, newState("e2e-lh-spawn"), "dev2")
		if err != nil || !started {
			t.Fatalf("Spawn(dev2): started=%v err=%v", started, err)
		}
		defer removeComb(h, mainRepo, w.Comb, w.Subs, nil, true)

		if st := runGit(t, w.Comb, "status", "--porcelain"); st != "" {
			t.Fatalf("comb git status not clean: %q", st)
		}
		if err := os.WriteFile(filepath.Join(w.Comb, "newbee.txt"), []byte("nb\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, w.Comb, "add", "newbee.txt")
		runGit(t, w.Comb, "commit", "-m", "newbee")

		beeEnv := append(append([]string{}, baseEnv...), fh.tabEnv...)
		if out, err := runShellCmd(t, w.Comb, beeEnv, "git", "push", "origin", "HEAD"); err == nil {
			t.Fatalf("bee push from new comb succeeded, want blocked:\n%s", out)
		} else if !strings.Contains(out, "hive: git push is blocked for agents") {
			t.Fatalf("bee push from new comb missing guard msg:\n%s", out)
		}

		if out, err := runShellCmd(t, w.Comb, baseEnv, "git", "push", "origin", "HEAD"); err != nil {
			t.Fatalf("human push from new comb failed: %v\n%s", err, out)
		} else if !strings.Contains(out, "PROJECT_HOOK_RAN") {
			t.Fatalf("project hook output missing on human push from new comb:\n%s", out)
		}
	})
}

type fakeHerdrRealGit struct {
	realHost
	tabCreated bool
	tabEnv     []string
	agentAlive bool
}

func newFakeHerdrRealGit() *fakeHerdrRealGit {
	return &fakeHerdrRealGit{}
}

func (f *fakeHerdrRealGit) AgentStatus(name string) (string, error) {
	if f.agentAlive {
		return "idle", nil
	}
	return "", os.ErrNotExist
}

func (f *fakeHerdrRealGit) TabCreate(ws, cwd, title string, env []string) (string, string, error) {
	f.tabCreated = true
	f.tabEnv = append([]string(nil), env...)
	return "tab-1", "pane-1", nil
}

func (f *fakeHerdrRealGit) AgentStart(name, harness, pane string, args []string) error {
	f.agentAlive = true
	return nil
}

func TestSpawnLefthookCombGuardAndFailClosed(t *testing.T) {
	startRetryDelay = 0
	t.Setenv("HIVE_STATE_DIR", t.TempDir())

	t.Run("new_comb_and_reuse_after_install", func(t *testing.T) {
		repo := initTempGitRepo(t)
		os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
		runGit(t, repo, "add", "lefthook.yml")
		runGit(t, repo, "commit", "-m", "lefthook")
		if _, _, err := installRepoGuard(realHost{}, repo); err != nil {
			t.Fatal(err)
		}

		combsRoot := t.TempDir()
		cfg := &Config{
			Version: 1, Project: "p-lh-spawn", Repo: repo, Workspace: "w1",
			Combs: Combs{Root: combsRoot, Base: "HEAD"},
			Queen: BeeSpec{Harness: "omp"},
			Bees:  map[string]BeeSpec{"dev": {Harness: "omp", Comb: true}},
		}
		cfg.applyDefaults()
		fh := newFakeHerdrRealGit()
		st := newState("p-lh-spawn")

		w, started, err := Spawn(fh, cfg, st, "dev")
		if err != nil || !started {
			t.Fatalf("Spawn(dev): started=%v err=%v", started, err)
		}
		defer removeComb(realHost{}, repo, w.Comb, w.Subs, nil, true)

		if !hasLefthookGuard(w.Comb) {
			t.Fatalf("expected lefthook-local.yml guard in new comb %s", w.Comb)
		}
		if out := runGit(t, w.Comb, "status", "--porcelain"); out != "" {
			t.Fatalf("comb git status not clean: %q", out)
		}

		// Reuse path: remove guard file and respawn -> guard is reinstalled before tab start.
		if err := os.Remove(filepath.Join(w.Comb, lefthookLocalFile)); err != nil {
			t.Fatal(err)
		}
		fh.agentAlive = false
		fh.tabCreated = false
		w2, started2, err := Spawn(fh, cfg, st, "dev")
		if err != nil || !started2 {
			t.Fatalf("respawn(dev): started=%v err=%v", started2, err)
		}
		if !hasLefthookGuard(w2.Comb) {
			t.Fatalf("expected lefthook-local.yml guard reinstalled on comb reuse")
		}
	})

	t.Run("failing_install_aborts_spawn_and_removes_comb", func(t *testing.T) {
		repo := initTempGitRepo(t)
		os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
		// Corrupt lefthook-local.yml in repo so installRepoGuard fails in the new comb.
		os.WriteFile(filepath.Join(repo, lefthookLocalFile), []byte("[invalid yaml"), 0o644)
		runGit(t, repo, "add", "lefthook.yml")
		runGit(t, repo, "commit", "-m", "lefthook")

		combsRoot := t.TempDir()
		cfg := &Config{
			Version: 1, Project: "p-lh-fail", Repo: repo, Workspace: "w1",
			Combs: Combs{Root: combsRoot, Base: "HEAD"},
			Queen: BeeSpec{Harness: "omp"},
			Bees:  map[string]BeeSpec{"dev": {Harness: "omp", Comb: true}},
		}
		cfg.applyDefaults()
		fh := newFakeHerdrRealGit()
		st := newState("p-lh-fail")

		if _, _, err := Spawn(fh, cfg, st, "dev"); err == nil {
			t.Fatal("expected Spawn to fail when lefthook guard install fails")
		}
		if fh.tabCreated {
			t.Fatal("tab must not be created when lefthook guard install fails")
		}
		entries, err := os.ReadDir(combsRoot)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected failed comb to be removed from %s, found %v", combsRoot, entries)
		}
	})
}
