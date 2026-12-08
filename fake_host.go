package main

import (
	"fmt"
	"strings"
)

type prompt struct{ agent, text string }

type fakeHost struct {
	status    map[string]string // agent -> herdr status; absent = gone
	prompts   []prompt
	gitOut    map[string]string // joined args -> output
	gitCalls  []string
	dirOut    map[string]string // "dir|git args" -> output, wins over gitOut
	dirCalls  []string          // "dir: git args"
	startFail int               // AgentStart fails this many times first
	startArgs []string
	tabEnv    []string
	tabs      int
	closed    []string
	promptErr error
	notes     []string
	ran       []string
	daemons   []string
	screens   map[string]string     // agent -> visible screen text
	infos     map[string]*agentInfo // pane id or name -> info
	renames   []string
}

func newFake() *fakeHost {
	return &fakeHost{status: map[string]string{}, gitOut: map[string]string{}, dirOut: map[string]string{}}
}

func (f *fakeHost) TabCreate(ws, cwd, label string, env []string) (string, string, error) {
	f.tabs++
	f.tabEnv = env
	return fmt.Sprintf("t%d", f.tabs), fmt.Sprintf("p%d", f.tabs), nil
}

func (f *fakeHost) TabClose(tab string) error { f.closed = append(f.closed, tab); return nil }

func (f *fakeHost) AgentStart(name, kind, pane string, args []string) error {
	if f.startFail > 0 {
		f.startFail--
		return fmt.Errorf("pane not at a prompt")
	}
	f.startArgs = append([]string{kind}, args...)
	f.status[name] = "idle"
	return nil
}

func (f *fakeHost) AgentStatus(name string) (string, error) {
	s, ok := f.status[name]
	if !ok {
		return "", fmt.Errorf("agent %s not found", name)
	}
	return s, nil
}

func (f *fakeHost) AgentPrompt(name, text string) error {
	if f.promptErr != nil {
		return f.promptErr
	}
	f.prompts = append(f.prompts, prompt{name, text})
	return nil
}

func (f *fakeHost) Git(dir string, args ...string) (string, error) {
	k := strings.Join(args, " ")
	f.gitCalls = append(f.gitCalls, k)
	f.dirCalls = append(f.dirCalls, dir+": "+k)
	if out, ok := f.dirOut[dir+"|"+k]; ok {
		return out, nil
	}
	if out, ok := f.gitOut[k]; ok {
		return out, nil
	}
	if k == "rev-parse --verify HEAD" {
		return "deadbeef", nil
	}
	if strings.HasPrefix(k, "coworktree add") || strings.HasPrefix(k, "worktree ") {
		return "", nil
	}
	return "", fmt.Errorf("fake git: unexpected %q", k)
}

func (f *fakeHost) promptsTo(agent string) []string {
	var out []string
	for _, p := range f.prompts {
		if p.agent == agent {
			out = append(out, p.text)
		}
	}
	return out
}

func (f *fakeHost) called(prefix string) bool {
	for _, c := range f.gitCalls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeHost) Notify(title, msg string) { f.notes = append(f.notes, title+": "+msg) }

func (f *fakeHost) Daemon(argv, env []string, logPath string) error {
	f.daemons = append(f.daemons, strings.Join(argv, " "))
	return nil
}

func (f *fakeHost) PaneRun(pane, command string) error {
	f.ran = append(f.ran, pane+": "+command)
	return nil
}

func (f *fakeHost) AgentRead(name string, lines int) (string, error) { return f.screens[name], nil }

func (f *fakeHost) AgentInfo(target string) (*agentInfo, error) {
	if a, ok := f.infos[target]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("agent %s not found", target)
}

func (f *fakeHost) AgentRename(target, name string) error {
	f.renames = append(f.renames, target+"="+name)
	f.status[name] = "working"
	return nil
}
