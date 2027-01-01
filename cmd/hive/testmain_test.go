package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hostEnvVars are read by hive at run time. A developer who runs the tests
// inside a herdr pane or a bee has them set; CI has none. Tests that need one
// set it themselves.
var hostEnvVars = []string{
	"HIVE_BEE", "HIVE_ROLE", "HIVE_BEE_CONFIG", "HIVE_CONFIG", "HIVE_DIR", "HIVE_STATE_DIR", "HIVE_PUSH_GUARD", "HIVE_COMMIT_LOG",
	"HIVE_DOWNLOAD_BASE", "HIVE_NO_UPDATE_CHECK",
}

// TestMain makes every test independent of the host: no herdr or hive
// environment, and a git config with an identity and init.defaultBranch=main
// instead of the user's global and system config.
func TestMain(m *testing.M) {
	if os.Getenv("HIVE_TEST_RUN_MAIN") == "1" { // runHive: this process is the hive CLI
		main()
		os.Exit(0)
	}
	os.Exit(runHermetic(m))
}

func runHermetic(m *testing.M) int {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "HERDR_") {
			_ = os.Unsetenv(name)
		}
	}
	for _, name := range hostEnvVars {
		_ = os.Unsetenv(name)
	}

	dir, err := os.MkdirTemp("", "hive-test-gitconfig-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	gitconfig := filepath.Join(dir, "gitconfig")
	const conf = "[user]\n\tname = Test Bee\n\temail = bee@example.com\n" +
		"[init]\n\tdefaultBranch = main\n" +
		"[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n"
	if err := os.WriteFile(gitconfig, []byte(conf), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = os.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return m.Run()
}
