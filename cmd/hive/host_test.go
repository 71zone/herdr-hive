package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFakeHerdr(t *testing.T, script string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "herdr")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestRealHostAgentReadFallbackVisible(t *testing.T) {
	askFixture, err := os.ReadFile(filepath.Join("eval", "screens", "agy", "ask.txt"))
	if err != nil {
		t.Fatal(err)
	}
	visFile := filepath.Join(t.TempDir(), "visible.txt")
	if err := os.WriteFile(visFile, askFixture, 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("agent_not_idle_stderr_exit1", func(t *testing.T) {
		logFile := filepath.Join(t.TempDir(), "calls.log")
		bin := writeFakeHerdr(t, `
echo "$*" >> "`+logFile+`"
case "$*" in
  *"--source recent-unwrapped"*)
    echo '{"error":{"code":"agent_not_idle","message":"cannot read 160 lines while herdr-hive-filmmaker is blocked: its alternate-screen history can only be captured by scrolling while idle. Wait and retry, or use --source visible"}}' >&2
    exit 1
    ;;
  *"--source visible"*)
    cat "`+visFile+`"
    exit 0
    ;;
esac
exit 2
`)
		t.Setenv("HERDR_BIN_PATH", bin)
		got, err := (realHost{}).AgentRead("herdr-hive-filmmaker", 10)
		if err != nil {
			t.Fatalf("AgentRead failed: %v", err)
		}
		q, opts := parseAskScreen("agy", got)
		if q != "ping?" {
			t.Fatalf("question=%q, want ping? (got=%q)", q, got)
		}
		if len(opts) != 2 || opts[0] != "a" || opts[1] != "b" {
			t.Fatalf("options=%v, want [a b]", opts)
		}
		if w := findAgyWriteInOption(got); w != "3" {
			t.Fatalf("write-in=%q, want 3", w)
		}
		calls, _ := os.ReadFile(logFile)
		if !strings.Contains(string(calls), "--source recent-unwrapped") || !strings.Contains(string(calls), "--source visible") {
			t.Fatalf("expected both recent-unwrapped and visible calls, got:\n%s", calls)
		}
	})

	t.Run("agent_not_idle_json_stdout_exit0", func(t *testing.T) {
		bin := writeFakeHerdr(t, `
case "$*" in
  *"--source recent-unwrapped"*)
    echo '{"error":{"code":"agent_not_idle","message":"blocked"}}'
    exit 0
    ;;
  *"--source visible"*)
    printf "\n\nline1\n\nline2\nline3\n\n"
    exit 0
    ;;
esac
exit 2
`)
		t.Setenv("HERDR_BIN_PATH", bin)
		got, err := (realHost{}).AgentRead("p-dev", 2)
		if err != nil {
			t.Fatalf("AgentRead failed: %v", err)
		}
		if got != "line2\nline3" {
			t.Fatalf("got=%q, want %q", got, "line2\nline3")
		}
	})

	t.Run("blocked_status_fallback", func(t *testing.T) {
		bin := writeFakeHerdr(t, `
case "$*" in
  *"--source recent-unwrapped"*)
    echo "transient read error" >&2
    exit 1
    ;;
  "agent get p-dev")
    echo '{"result":{"agent":{"agent":"omp","name":"p-dev","agent_status":"blocked"}}}'
    exit 0
    ;;
  *"--source visible"*)
    printf "Question 1/1: ping?\n> 1. a\n  2. Write-in...\n"
    exit 0
    ;;
esac
exit 2
`)
		t.Setenv("HERDR_BIN_PATH", bin)
		got, err := (realHost{}).AgentRead("p-dev", 10)
		if err != nil {
			t.Fatalf("AgentRead failed: %v", err)
		}
		if !strings.Contains(got, "Question 1/1: ping?") {
			t.Fatalf("unexpected visible output: %q", got)
		}
	})

	t.Run("other_error_does_not_fallback", func(t *testing.T) {
		bin := writeFakeHerdr(t, `
case "$*" in
  *"--source recent-unwrapped"*)
    echo '{"error":{"code":"agent_not_found","message":"no such agent"}}' >&2
    exit 1
    ;;
  "agent get p-dev")
    echo '{"error":{"code":"agent_not_found","message":"no such agent"}}' >&2
    exit 1
    ;;
esac
exit 2
`)
		t.Setenv("HERDR_BIN_PATH", bin)
		if _, err := (realHost{}).AgentRead("p-dev", 10); err == nil || !strings.Contains(err.Error(), "agent_not_found") {
			t.Fatalf("expected agent_not_found error, got %v", err)
		}
	})
}

func TestPaneArgvIsTheForegroundGroupLeader(t *testing.T) {
	t.Setenv("HERDR_BIN_PATH", writeFakeHerdr(t, `echo '{"result":{"process_info":{"foreground_process_group_id":7,"foreground_processes":[{"pid":9,"argv":["sh","-c","x"]},{"pid":7,"argv":["agy","--conversation","c-1"]}]}}}'`))
	argv, err := (realHost{}).PaneArgv("p1")
	if err != nil || strings.Join(argv, " ") != "agy --conversation c-1" {
		t.Fatalf("argv %q err %v", argv, err)
	}
}
