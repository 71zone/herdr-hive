package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initTempRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "user.name", "Test Bee")
	run("config", "user.email", "bee@example.com")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "chore: initial commit")
	return dir
}

func gitCommitFile(t *testing.T, dir, relPath string, content []byte, msg string) string {
	t.Helper()
	full := filepath.Join(dir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, content, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("add", relPath)
	run("commit", "-m", msg)
	return run("rev-parse", "HEAD")
}

func gitBase(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").CombinedOutput()
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

// hybridHost delegates Git and Verify* to realHost while mocking Herdr agent calls.
type hybridHost struct {
	*fakeHost
	real realHost
}

func (h *hybridHost) Git(dir string, args ...string) (string, error) {
	return h.real.Git(dir, args...)
}

func (h *hybridHost) VerifyStart(key, dir, cmd string, timeout time.Duration) error {
	return h.real.VerifyStart(key, dir, cmd, timeout)
}

func (h *hybridHost) VerifyCheck(key string) (bool, int, string, error) {
	return h.real.VerifyCheck(key)
}

func defaultTestConfig(dir string) *Config {
	c := &Config{
		Version: 1,
		Project: "testproj",
		Repo:    dir,
		Queen:   BeeSpec{Harness: "omp"},
		Bees:    map[string]BeeSpec{"dev": {Harness: "omp"}},
	}
	c.applyDefaults()
	return c
}

func waitVerifyTick(t *testing.T, h Host, cfg *Config, st *State, now time.Time) []Event {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		evs := Tick(h, cfg, st, now)
		if st.Cells[0].VerifyStatus != "running" {
			return evs
		}
		time.Sleep(15 * time.Millisecond)
		now = now.Add(time.Second)
	}
	t.Fatal("timed out waiting for async verify to finish")
	return nil
}

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pat, path string
		want      bool
	}{
		{"hive.yaml", "hive.yaml", true},
		{"hive.yaml", "sub/hive.yaml", false},
		{"lefthook-local.*", "lefthook-local.yml", true},
		{".husky/**", ".husky/pre-push", true},
		{".husky/**", ".husky/a/b", true},
		{"**/*.go", "main.go", true},
		{"**/*.go", "pkg/a/b.go", true},
		{"src/**/*.ts", "src/index.ts", true},
		{"src/**/*.ts", "other/index.ts", false},
	}
	for _, tc := range cases {
		if got := matchGlob(tc.pat, tc.path); got != tc.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", tc.pat, tc.path, got, tc.want)
		}
	}
}

func TestContractGuardsTempGitRepo(t *testing.T) {
	t.Run("scope_deny_default_and_turn_off", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "hive.yaml", []byte("version: 1\n"), "feat: edit hive config")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "edit", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" {
			t.Fatalf("expected nudged, got %+v", evs)
		}
		if !strings.Contains(st.Cells[0].Note, "hive.yaml") || !strings.Contains(st.Cells[0].Note, "amend") {
			t.Fatalf("unexpected nudge note: %q", st.Cells[0].Note)
		}

		// Turn off deny guard
		cfg.Guards.Deny = []string{}
		st.Cells[0].SawWorking = true
		evs = Tick(h, cfg, st, time.Now().Add(time.Second))
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done with deny off, got %+v (note=%q)", evs, st.Cells[0].Note)
		}
	})

	t.Run("scope_allow_pass_and_fail", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "docs/guide.md", []byte("hi\n"), "docs: add guide")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "code", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true, Allow: []string{"*.go", "src/**"}}},
		}

		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" || !strings.Contains(st.Cells[0].Note, "outside allow globs") {
			t.Fatalf("expected scope allow nudge, got %+v (%q)", evs, st.Cells[0].Note)
		}

		st.Cells[0].Allow = []string{"docs/**"}
		st.Cells[0].SawWorking = true
		evs = Tick(h, cfg, st, time.Now().Add(time.Second))
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done, got %+v (%q)", evs, st.Cells[0].Note)
		}
	})

	t.Run("commit_format_fail_and_off", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "a.txt", []byte("hello\n"), "Added a file")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "a", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" || !strings.Contains(st.Cells[0].Note, "does not match format") {
			t.Fatalf("expected commit_format nudge, got %+v (%q)", evs, st.Cells[0].Note)
		}

		// Turn off commit_format
		empty := ""
		cfg.Guards.CommitFormat = &empty
		st.Cells[0].SawWorking = true
		evs = Tick(h, cfg, st, time.Now().Add(time.Second))
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done when commit_format is empty, got %+v", evs)
		}
	})

	t.Run("commit_format_72_char_limit", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		longMsg := "feat: " + strings.Repeat("a", 70) // 76 chars
		gitCommitFile(t, dir, "a.txt", []byte("hello\n"), longMsg)

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "a", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" || !strings.Contains(st.Cells[0].Note, "max 72") {
			t.Fatalf("expected 72-char nudge, got %+v (%q)", evs, st.Cells[0].Note)
		}
	})

	t.Run("size_guard_fail_and_off", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		big := make([]byte, 2*1024*1024) // 2 MB
		gitCommitFile(t, dir, "blob.bin", big, "feat: add blob")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		limit := 1.0
		cfg.Guards.MaxFileMB = &limit
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "blob", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 1 || evs[0].Type != "nudged" || !strings.Contains(st.Cells[0].Note, "size guard") {
			t.Fatalf("expected size guard nudge, got %+v (%q)", evs, st.Cells[0].Note)
		}

		zero := 0.0
		cfg.Guards.MaxFileMB = &zero
		st.Cells[0].SawWorking = true
		evs = Tick(h, cfg, st, time.Now().Add(time.Second))
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done with max_file_mb=0, got %+v", evs)
		}
	})

	t.Run("secrets_guard_rules_allow_and_off", func(t *testing.T) {
		awsSecret := "AKIA" + "IOSFODNN7EXAMPLE"
		ghSecret := "ghp_" + "1234567890abcdefghij"
		slackSecret := "xoxb-" + "1234567890-abcdef"
		pemSecret := "-----BEGIN RSA " + "PRIVATE KEY-----"

		cases := []struct {
			name   string
			file   string
			body   string
			rule   string
			secret string
		}{
			{"aws", "cfg.go", "key := \"" + awsSecret + "\"\n", "aws-key-id", awsSecret},
			{"github", "cfg.go", "tok := \"" + ghSecret + "\"\n", "github-token", ghSecret},
			{"slack", "cfg.go", "tok := \"" + slackSecret + "\"\n", "slack-token", slackSecret},
			{"private_key", "key.pem", pemSecret + "\n", "private-key", pemSecret},
			{"env_file", ".env.local", "FOO=bar\n", "env-file", ".env.local"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := initTempRepo(t)
				base := gitBase(t, dir)
				gitCommitFile(t, dir, tc.file, []byte(tc.body), "feat: add config")

				fh := newFake()
				fh.status["testproj-dev"] = "idle"
				h := &hybridHost{fakeHost: fh}
				cfg := defaultTestConfig(dir)
				st := &State{
					Project: "testproj",
					Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
					Cells:   []*Cell{{ID: 1, Title: "cfg", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
				}

				evs := Tick(h, cfg, st, time.Now())
				if len(evs) != 1 || evs[0].Type != "nudged" {
					t.Fatalf("expected nudged, got %+v", evs)
				}
				note := st.Cells[0].Note
				if !strings.Contains(note, tc.file) || !strings.Contains(note, tc.rule) {
					t.Fatalf("nudge should name file %q and rule %q, got %q", tc.file, tc.rule, note)
				}
				if tc.name != "env_file" && strings.Contains(note, tc.secret) {
					t.Fatalf("nudge must NEVER include matched secret text, got %q", note)
				}

				// secret_allow skips the file
				cfg.Guards.SecretAllow = []string{tc.file}
				st.Cells[0].SawWorking = true
				evs = Tick(h, cfg, st, time.Now().Add(time.Second))
				if len(evs) == 0 || evs[0].Type != "done" {
					t.Fatalf("expected done with secret_allow, got %+v (%q)", evs, st.Cells[0].Note)
				}
			})
		}

		// Turn off secrets guard
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "cfg.go", []byte("key := \""+awsSecret+"\"\n"), "feat: add key")
		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		off := false
		cfg.Guards.Secrets = &off
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "cfg", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}
		evs := Tick(h, cfg, st, time.Now())
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done with secrets=false, got %+v", evs)
		}
	})

	t.Run("verify_pass_fail_last20_and_nonblocking", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "ok.txt", []byte("ok\n"), "feat: ok")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		cfg.Guards.Verify = "for i in $(seq 1 25); do echo line-$i; done; exit 2"
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "v", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		// First tick starts async verify without blocking
		evs := Tick(h, cfg, st, time.Now())
		if len(evs) != 0 || st.Cells[0].VerifyStatus != "running" {
			t.Fatalf("expected verify_status=running with 0 events, got %+v status=%q", evs, st.Cells[0].VerifyStatus)
		}

		evs = waitVerifyTick(t, h, cfg, st, time.Now().Add(time.Second))
		if len(evs) != 1 || evs[0].Type != "nudged" {
			t.Fatalf("expected nudged, got %+v", evs)
		}
		note := st.Cells[0].Note
		if !strings.Contains(note, "line-25") || strings.Contains(note, "line-1\n") {
			t.Fatalf("expected last 20 lines only, got %q", note)
		}
		c := st.Cells[0]
		if !strings.HasPrefix(c.VerifyResult, "failed (exit 2) at ") || !strings.Contains(c.VerifyOutput, "line-25") {
			t.Fatalf("verify result not recorded: %q %q", c.VerifyResult, c.VerifyOutput)
		}
		if d := cellDetails(c, nil); !strings.Contains(d, "verify-run: failed (exit 2) at ") || !strings.Contains(d, "verify output (last 20 lines):\nline-6\n") {
			t.Fatalf("cell show lacks the verify run:\n%s", d)
		}

		// Per-cell override to passing command
		passCmd := "true"
		st.Cells[0].Verify = &passCmd
		st.Cells[0].SawWorking = true
		Tick(h, cfg, st, time.Now().Add(2*time.Second))
		evs = waitVerifyTick(t, h, cfg, st, time.Now().Add(3*time.Second))
		if len(evs) == 0 || evs[0].Type != "done" {
			t.Fatalf("expected done, got %+v (%q)", evs, st.Cells[0].Note)
		}
	})

	t.Run("verify_fail_blocks_with_way_out", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "ok.txt", []byte("ok\n"), "feat: ok")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		cfg.Guards.Verify = "echo old test fails; exit 1"
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 4, Title: "v", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true, Nudges: maxNudges}},
		}
		Tick(h, cfg, st, time.Now())
		evs := waitVerifyTick(t, h, cfg, st, time.Now().Add(time.Second))
		c := st.Cells[0]
		if len(evs) != 1 || evs[0].Type != "blocked" || !strings.Contains(c.Note, "`hive cell done 4 --commit SHA`") || !strings.Contains(evs[0].Msg, "hive cell show 4") {
			t.Fatalf("want blocked with the way out, got %+v note=%q", evs, c.Note)
		}
		if !strings.HasPrefix(c.VerifyResult, "failed (exit 1)") || !strings.Contains(c.VerifyOutput, "old test fails") {
			t.Fatalf("verify result %q %q", c.VerifyResult, c.VerifyOutput)
		}
	})

	t.Run("two_nudges_then_blocked", func(t *testing.T) {
		dir := initTempRepo(t)
		base := gitBase(t, dir)
		gitCommitFile(t, dir, "a.txt", []byte("x\n"), "Bad subject")

		fh := newFake()
		fh.status["testproj-dev"] = "idle"
		h := &hybridHost{fakeHost: fh}
		cfg := defaultTestConfig(dir)
		st := &State{
			Project: "testproj",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "testproj-dev", CWD: dir}},
			Cells:   []*Cell{{ID: 1, Title: "a", Bee: "dev", Status: CellRunning, Base: base, SawWorking: true}},
		}

		now := time.Now()
		Tick(h, cfg, st, now)
		if st.Cells[0].Nudges != 1 || st.Cells[0].Status != CellRunning {
			t.Fatalf("expected 1 nudge, got %+v", st.Cells[0])
		}
		st.Cells[0].SawWorking = true
		Tick(h, cfg, st, now.Add(time.Second))
		if st.Cells[0].Nudges != 2 || st.Cells[0].Status != CellRunning {
			t.Fatalf("expected 2 nudges, got %+v", st.Cells[0])
		}
		st.Cells[0].SawWorking = true
		evs := Tick(h, cfg, st, now.Add(2*time.Second))
		if st.Cells[0].Status != CellBlocked || len(evs) != 1 || evs[0].Type != "blocked" {
			t.Fatalf("expected blocked on 3rd fail, got status=%s evs=%+v", st.Cells[0].Status, evs)
		}
		if !strings.Contains(st.Cells[0].Note, "after 2 reminders") {
			t.Fatalf("expected 'after 2 reminders' in note, got %q", st.Cells[0].Note)
		}
	})
}

func TestGuardsNonBlockingOtherBees(t *testing.T) {
	f := newFake()
	f.status["p-a"] = "idle"
	f.status["p-b"] = "idle"
	f.gitOut["rev-list --count base111..HEAD"] = "1"
	f.gitOut["rev-parse --short HEAD"] = "abc1234"
	f.gitOut["status --porcelain"] = ""
	f.verifyRes = map[string]fakeVerifyResult{
		"slow-cmd": {delayTicks: 3, exitCode: 0},
	}

	cfg := defaultTestConfig("/tmp/repo")
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"a": {Bee: "a", Agent: "p-a", CWD: "/tmp/a"},
			"b": {Bee: "b", Agent: "p-b", CWD: "/tmp/b"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "slow", Bee: "a", Status: CellRunning, Base: "base111", SawWorking: true, Verify: strPtr("slow-cmd")},
			{ID: 2, Title: "fast", Bee: "b", Status: CellRunning, Base: "base111", SawWorking: true},
		},
	}

	now := time.Now()
	evs := Tick(f, cfg, st, now)
	// Cell 1 started verify (still running), Cell 2 finished immediately on tick 1!
	if st.Cells[0].VerifyStatus != "running" || st.Cells[0].Status != CellRunning {
		t.Fatalf("cell 1 should be running verify, got status=%s verify=%s", st.Cells[0].Status, st.Cells[0].VerifyStatus)
	}
	if st.Cells[1].Status != CellDone {
		t.Fatalf("cell 2 should be done without stalling, got %s", st.Cells[1].Status)
	}
	if len(evs) == 0 || evs[0].Type != "done" || evs[0].CellID != 2 {
		t.Fatalf("expected done event for cell 2, got %+v", evs)
	}

	// Poll remaining ticks until cell 1 finishes
	for i := 0; i < 4 && st.Cells[0].Status != CellDone; i++ {
		now = now.Add(time.Second)
		Tick(f, cfg, st, now)
	}
	if st.Cells[0].Status != CellDone {
		t.Fatalf("expected cell 1 done after verify polls, got %s (%s)", st.Cells[0].Status, st.Cells[0].Note)
	}
}

func TestConfigGuardsValidation(t *testing.T) {
	badYAML := func(extra string) string {
		return fmt.Sprintf("version: 1\nproject: demo\nrepo: /tmp/demo\nqueen:\n  harness: omp\nguards:\n%s\n", extra)
	}
	for _, tc := range []struct {
		name string
		yaml string
	}{
		{"bad_timeout", badYAML("  verify_timeout_s: 0")},
		{"bad_regex", badYAML("  commit_format: \"[unclosed\"")},
		{"bad_max_mb", badYAML("  max_file_mb: -1")},
		{"bad_glob", badYAML("  deny: [\"[bad\"]")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "hive.yaml")
			if err := os.WriteFile(p, []byte(tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(p); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func strPtr(s string) *string { return &s }

func TestScopeErrorShowsChildRepoPathInGlobForm(t *testing.T) {
	h := newFake()
	h.dirOut["/meta/child-repo|diff --name-only b0..HEAD"] = "dir/other.txt\ndir/notes.md"
	cell := &Cell{Allow: []string{"child-repo/dir/*.md"}}
	cfg := &Config{}
	cfg.Guards.Deny = []string{}
	msg, err := checkScope(h, cfg, cell, "child-repo", "/meta/child-repo", "b0", "HEAD", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, `"child-repo/dir/other.txt" is outside allow globs (child-repo/dir/*.md)`) || strings.Contains(msg, "notes.md") {
		t.Fatalf("message %q", msg)
	}
	if !strings.Contains(msg, "relative to the workspace root") {
		t.Fatalf("message does not name the glob form: %q", msg)
	}
}
