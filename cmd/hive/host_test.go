package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// awaitVerify polls the verification job key until it ends or limit passes.
func awaitVerify(t *testing.T, key string, limit time.Duration) (code int, output string, err error) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if done, code, output, err := (realHost{}).VerifyCheck(key); done {
			return code, output, err
		}
	}
	t.Fatalf("%s: still running after %s", key, limit)
	return 0, "", nil
}

// The timeout (and a stopping keeper) ends the whole command, not only sh,
// whose child would else hold the output pipe until it ends by itself.
func TestRealHostVerifyEndsCompoundCommand(t *testing.T) {
	dir := t.TempDir()
	if err := (realHost{}).VerifyStart("timeout", dir, "sleep 5; true", 200*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if code, _, err := awaitVerify(t, "timeout", 1500*time.Millisecond); code != -1 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("code %d err %v, want a timeout", code, err)
	}
	if err := (realHost{}).VerifyStart("stop", dir, "sleep 5; true", time.Minute); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond) // sh has started its child
	start := time.Now()
	stopVerifies()
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("stopVerifies took %s", d)
	}
}

// A process the command leaves behind with the output open does not hold the
// result of a command that succeeded.
func TestRealHostVerifyIgnoresLeftBehindProcess(t *testing.T) {
	if err := (realHost{}).VerifyStart("behind", t.TempDir(), "sleep 5 & echo ok", time.Minute); err != nil {
		t.Fatal(err)
	}
	code, out, err := awaitVerify(t, "behind", 4*time.Second)
	if code != 0 || err != nil || strings.TrimSpace(out) != "ok" {
		t.Fatalf("code %d out %q err %v, want success with ok", code, out, err)
	}
}
