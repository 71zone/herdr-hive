package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Host is everything hive needs from the outside world: Herdr and git.
// Tests replace it with a fake.
type Host interface {
	TabCreate(workspace, cwd, label string, env []string) (tab, pane string, err error)
	TabClose(tab string) error
	AgentStart(name, kind, pane string, args []string) error
	// AgentStatus returns the Herdr agent_status, or an error when the agent is gone.
	AgentStatus(name string) (string, error)
	AgentPrompt(name, text string) error
	// AgentRead returns the agent's last n non-blank output lines.
	AgentRead(name string, lines int) (string, error)
	// AgentInfo looks an agent up by name or pane id.
	AgentInfo(target string) (*agentInfo, error)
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
	exec.Command("osascript", "-e", script).Run()
}

func (realHost) Daemon(argv, env []string, logPath string) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), env...)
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
	var out, errb bytes.Buffer
	// "visible" is the viewport, often mostly blank padding; "recent-unwrapped"
	// is the real text, so read more than needed and keep the last non-blank lines.
	cmd := exec.Command(bin, "agent", "read", name, "--source", "recent-unwrapped", "--lines", strconv.Itoa(lines*4))
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("herdr agent read %s: %v: %s", name, err, strings.TrimSpace(errb.String()))
	}
	return lastLines(out.String(), lines), nil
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

func (realHost) AgentRename(target, name string) error {
	return herdr(nil, "agent", "rename", target, name)
}
