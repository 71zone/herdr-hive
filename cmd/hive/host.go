package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Host is everything hive needs from the outside world: Herdr and git.
// Tests replace it with a fake.
type Host interface {
	TabCreate(workspace, cwd, label string, env []string) (tab, pane string, err error)
	TabClose(tab string) error
	// TabRename gives a tab a new label.
	TabRename(tab, label string) error
	AgentStart(name, kind, pane string, args []string) error
	// AgentStatus returns the Herdr agent_status, or an error when the agent is gone.
	AgentStatus(name string) (string, error)
	AgentPrompt(name, text string) error
	AgentSendKeys(name string, keys ...string) error
	// AgentRead returns the agent's last n non-blank output lines.
	AgentRead(name string, lines int) (string, error)
	// PaneArgv returns the arguments of the foreground process of a pane.
	PaneArgv(pane string) ([]string, error)
	// AgentInfo looks an agent up by name or pane id.
	AgentInfo(target string) (*agentInfo, error)
	// AgentList returns every agent Herdr knows, in every workspace.
	AgentList() ([]agentInfo, error)
	// AgentRename gives the agent in target (name or pane id) a new name.
	AgentRename(target, name string) error
	Git(dir string, args ...string) (string, error)
	// PaneRun types a shell command into a pane and presses enter.
	PaneRun(pane, command string) error
	// Daemon starts argv as a detached background process (no terminal, own
	// session) that writes its output to logPath.
	Daemon(argv, env []string, logPath string) error
	// Notify shows a desktop notification. Best effort.
	Notify(title, msg string)
	// VerifyStart starts a verification command in dir asynchronously.
	VerifyStart(key, dir, command string, timeout time.Duration) error
	// VerifyCheck polls a running verification command without blocking.
	// Returns errVerifyMissing if key is not tracked (e.g., after restart).
	VerifyCheck(key string) (done bool, exitCode int, output string, err error)
}

type realHost struct{}

func (realHost) TabCreate(ws, cwd, label string, env []string) (string, string, error) {
	args := []string{"tab", "create", "--workspace", ws, "--cwd", cwd, "--label", label}
	for _, e := range env {
		args = append(args, "--env", e)
	}
	var tc tabCreated
	if err := herdr(&tc, args...); err != nil {
		return "", "", err
	}
	return tc.Tab.TabID, tc.RootPane.PaneID, nil
}

func (realHost) TabClose(tab string) error { return herdr(nil, "tab", "close", tab) }

func (realHost) TabRename(tab, label string) error { return herdr(nil, "tab", "rename", tab, label) }

func (realHost) AgentStart(name, kind, pane string, args []string) error {
	a := []string{"agent", "start", name, "--kind", kind, "--pane", pane}
	if len(args) > 0 {
		a = append(a, "--")
		a = append(a, args...)
	}
	return herdr(nil, a...)
}

func (realHost) AgentStatus(name string) (string, error) {
	a, err := herdrAgentGet(name)
	if err != nil {
		return "", err
	}
	return a.Status, nil
}

func (realHost) AgentPrompt(name, text string) error {
	return herdr(nil, "agent", "prompt", name, text)
}

func (realHost) AgentSendKeys(name string, keys ...string) error {
	return herdr(nil, append([]string{"agent", "send-keys", name}, keys...)...)
}

func (realHost) Git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return s, fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, s)
	}
	return s, nil
}

func (realHost) Notify(title, msg string) {
	script := "display notification " + strconv.Quote(msg) + " with title " + strconv.Quote(title)
	_ = exec.Command("osascript", "-e", script).Run() // best effort
}

func (realHost) Daemon(argv, env []string, logPath string) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = log.Close() }() // the daemon keeps its own descriptor
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(withoutBeeIdentity(os.Environ()), env...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (realHost) PaneRun(pane, command string) error {
	return herdr(nil, "pane", "run", pane, command)
}

func (realHost) AgentRead(name string, lines int) (string, error) {
	bin := os.Getenv("HERDR_BIN_PATH")
	if bin == "" {
		bin = "herdr"
	}
	// "visible" is the viewport, often mostly blank padding; "recent-unwrapped"
	// is the real text, so read more than needed and keep the last non-blank lines.
	out, err := runAgentRead(bin, name, "recent-unwrapped", lines*4)
	if err != nil {
		if isBlockedReadErr(err) || isAgentBlocked(name) {
			visOut, visErr := runAgentRead(bin, name, "visible", 0)
			if visErr != nil {
				return "", visErr
			}
			return lastLines(visOut, lines), nil
		}
		return "", err
	}
	return lastLines(out, lines), nil
}

func runAgentRead(bin, name, source string, lines int) (string, error) {
	args := []string{"agent", "read", name, "--source", source}
	if lines > 0 {
		args = append(args, "--lines", strconv.Itoa(lines))
	}
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		return "", fmt.Errorf("herdr agent read %s: %v: %s", name, err, msg)
	}
	s := out.String()
	if strings.HasPrefix(strings.TrimSpace(s), "{") {
		var env struct {
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(s), &env) == nil && env.Error != nil {
			return "", fmt.Errorf("herdr agent read %s: %s: %s", name, env.Error.Code, env.Error.Message)
		}
	}
	return s, nil
}

func isBlockedReadErr(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "agent_not_idle") || strings.Contains(s, "is blocked")
}

func isAgentBlocked(name string) bool {
	st, err := (realHost{}).AgentStatus(name)
	return err == nil && st == "blocked"
}

// lastLines keeps the last n non-blank lines.
func lastLines(s string, n int) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			keep = append(keep, l)
		}
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return strings.Join(keep, "\n")
}

func (realHost) AgentInfo(target string) (*agentInfo, error) { return herdrAgentGet(target) }

func (realHost) AgentList() ([]agentInfo, error) { return herdrAgentList() }

func (realHost) PaneArgv(pane string) ([]string, error) { return herdrPaneArgv(pane) }

func (realHost) AgentRename(target, name string) error {
	return herdr(nil, "agent", "rename", target, name)
}

var errVerifyMissing = errors.New("verify job not found")

type verifyJob struct {
	cancel   context.CancelFunc
	finished chan struct{} // closed once the fields below are set
	exitCode int
	output   string
	err      error
}

var (
	verifyMu   sync.Mutex
	verifyJobs = map[string]*verifyJob{}
)

// verifyWaitDelay is how long the output of an ended command is still read
// when a process it left behind keeps the pipe open.
const verifyWaitDelay = 2 * time.Second

func (realHost) VerifyStart(key, dir, command string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	job := &verifyJob{cancel: cancel, finished: make(chan struct{})}
	verifyMu.Lock()
	verifyJobs[key] = job
	verifyMu.Unlock()

	go func() {
		defer close(job.finished)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = dir
		// A process group of its own: the timeout ends every process the
		// command started, not only sh.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = verifyWaitDelay
		out, err := cmd.CombinedOutput()
		code := 0
		var runErr error
		// ErrWaitDelay: sh exited 0 and only a left-behind process held the pipe.
		if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			if ctx.Err() == context.DeadlineExceeded {
				code = -1
				runErr = context.DeadlineExceeded
			} else if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else {
				code = 1
				runErr = err
			}
		}
		job.exitCode = code
		job.output = lastLines(string(out), 20)
		job.err = runErr
	}()
	return nil
}

func (realHost) VerifyCheck(key string) (done bool, exitCode int, output string, err error) {
	verifyMu.Lock()
	defer verifyMu.Unlock()
	job, ok := verifyJobs[key]
	if !ok {
		return false, 0, "", errVerifyMissing
	}
	select {
	case <-job.finished:
		delete(verifyJobs, key)
		return true, job.exitCode, job.output, job.err
	default:
		return false, 0, "", nil
	}
}

// stopVerifies ends every verification command still running. Their process
// groups get no ctrl+c from the terminal, so a stopping keeper calls it.
func stopVerifies() {
	verifyMu.Lock()
	defer verifyMu.Unlock()
	for _, job := range verifyJobs {
		job.cancel()
		<-job.finished
	}
}
