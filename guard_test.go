package main

import (
	"bytes"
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

	if _, _, err := installRepoGuard(h, repo, false); err != nil {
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
	if _, _, err := installRepoGuard(h, repo, false); err != nil {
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

	if _, _, err := installRepoGuard(h, repo, false); err != nil {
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

func TestHuskyRequiresTrackedAndPreservesOtherContent(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.MkdirAll(filepath.Join(repo, ".husky"), 0o755)

	// Without --tracked, install must refuse.
	if _, _, err := installRepoGuard(h, repo, false); err == nil || !strings.Contains(err.Error(), "--tracked") {
		t.Fatalf("expected --tracked error, got %v", err)
	}

	// Existing .husky/pre-push content is preserved.
	pp := filepath.Join(repo, ".husky", "pre-push")
	os.WriteFile(pp, []byte("#!/bin/sh\nnpm test\n"), 0o755)

	if _, _, err := installRepoGuard(h, repo, true); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(pp)
	if !strings.Contains(string(first), huskyGuardStart) || !strings.Contains(string(first), "npm test") {
		t.Fatalf("unexpected .husky/pre-push:\n%s", first)
	}
	if out := runGit(t, repo, "status", "--porcelain", "-uall"); !strings.Contains(out, ".husky/pre-push") {
		t.Fatalf("expected uncommitted .husky/pre-push in git status, got %q", out)
	}

	// Idempotent on second install.
	if _, _, err := installRepoGuard(h, repo, true); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(pp)
	if string(second) != string(first) {
		t.Fatalf("not idempotent:\n%s\nvs\n%s", first, second)
	}

	// Execution: bee (HIVE_PUSH_GUARD=1) is blocked; human (unset) runs npm test.
	marker := filepath.Join(t.TempDir(), "ran")
	os.WriteFile(pp, []byte(strings.ReplaceAll(string(first), "npm test", "touch "+marker)), 0o755)

	cmdBee := exec.Command("sh", pp)
	cmdBee.Env = append(os.Environ(), "HIVE_PUSH_GUARD=1")
	var stderr bytes.Buffer
	cmdBee.Stderr = &stderr
	if err := cmdBee.Run(); err == nil {
		t.Fatal("bee was not blocked by husky hook")
	}
	if !strings.Contains(stderr.String(), "hive: git push is blocked for agents") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("existing husky command ran despite bee block")
	}

	cmdHuman := exec.Command("sh", pp)
	cmdHuman.Env = filterEnv(os.Environ(), "HIVE_PUSH_GUARD")
	if err := cmdHuman.Run(); err != nil {
		t.Fatalf("human blocked by husky hook: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("existing husky command did not run for human: %v", err)
	}

	// Uninstall removes only hive block and keeps remaining content.
	if _, err := uninstallRepoGuard(h, repo); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(pp)
	if strings.Contains(string(after), huskyGuardStart) || !strings.Contains(string(after), "touch "+marker) {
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

func TestSpawnSkipsCoreHooksPathForFrameworkAndSetsPushGuardForBees(t *testing.T) {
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

	// Case 2: meta-workspace where parent is none and child is husky -> no core.hooksPath.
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
	if slices.Contains(fm.tabEnv, "GIT_CONFIG_KEY_0=core.hooksPath") {
		t.Fatalf("core.hooksPath must not be set when child repo uses husky: %v", fm.tabEnv)
	}
}

func TestCombCopiesLefthookLocal(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	h := realHost{}
	repo := initTempGitRepo(t)
	os.WriteFile(filepath.Join(repo, "lefthook.yml"), []byte("{}"), 0o644)
	runGit(t, repo, "add", "lefthook.yml")
	runGit(t, repo, "commit", "-m", "lefthook")
	if _, _, err := installRepoGuard(h, repo, false); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{
		Version: 1, Project: "p", Repo: repo,
		Combs: Combs{Root: t.TempDir(), Base: "HEAD"},
	}
	wt, _, _, err := createComb(h, cfg, "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	defer removeComb(h, repo, wt, nil, true)
	if _, err := os.Stat(filepath.Join(wt, "lefthook-local.yml")); err != nil {
		t.Fatalf("lefthook-local.yml missing in comb: %v", err)
	}
	if out := runGit(t, wt, "status", "--porcelain"); out != "" {
		t.Fatalf("comb git status not clean: %q", out)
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
	if _, _, err := installRepoGuard(h, repo, false); err != nil {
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
