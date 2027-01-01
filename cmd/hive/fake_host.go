package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type prompt struct{ agent, text string }

type fakeHost struct {
	status      map[string]string // agent -> herdr status; absent = gone
	prompts     []prompt
	sentKeys    []string
	sendKeyFn   func(name string, keys ...string) error
	gitOut      map[string]string // joined args -> output
	gitCalls    []string
	dirOut      map[string]string // "dir|git args" -> output, wins over gitOut
	dirErr      map[string]string // "dir|git args" -> error text, wins over dirOut
	dirCalls    []string          // "dir: git args"
	startFail   int               // AgentStart fails this many times first
	startArgs   []string
	tabEnv      []string
	tabs        int
	closed      []string
	promptErr   error
	notes       []string
	ran         []string
	daemons     []string
	screens     map[string]string     // agent -> visible screen text
	readErrs    map[string][]error    // agent -> queued errors for next AgentRead calls
	infos       map[string]*agentInfo // pane id or name -> info
	paneArgv    map[string][]string   // pane -> foreground process arguments
	renames     []string
	renameFn    func(target, name string) error // runs before AgentRename; an error fails it
	tabLabels   map[string]string               // tab -> label TabRename gave it
	tabErr      error                           // TabRename fails with it
	verifyRes   map[string]fakeVerifyResult     // key: "dir|cmd" or cmd
	verifyRuns  map[string]*fakeVerifyRun
	verifyCalls []string
	statusFn    func(name string) (string, error)
	promptFn    func(name, text string) error
	gitFn       func(dir string, args ...string) (string, error)
}

type fakeVerifyResult struct {
	delayTicks int
	exitCode   int
	output     string
	timedOut   bool
}

type fakeVerifyRun struct {
	res       fakeVerifyResult
	pollsLeft int
}

func newFake() *fakeHost {
	return &fakeHost{status: map[string]string{}, gitOut: map[string]string{}, dirOut: map[string]string{}}
}

func (f *fakeHost) TabCreate(ws, cwd, label string, env []string) (string, string, error) {
	f.tabs++
	f.tabEnv = env
	return fmt.Sprintf("t%d", f.tabs), fmt.Sprintf("p%d", f.tabs), nil
}

// TabClose records the tab and, as herdr does, forgets the agents in it.
func (f *fakeHost) TabClose(tab string) error {
	f.closed = append(f.closed, tab)
	for k, a := range f.infos {
		if a.TabID != "" && a.TabID == tab {
			delete(f.infos, k)
		}
	}
	return nil
}

func (f *fakeHost) TabRename(tab, label string) error {
	if f.tabErr != nil {
		return f.tabErr
	}
	if f.tabLabels == nil {
		f.tabLabels = map[string]string{}
	}
	f.tabLabels[tab] = label
	return nil
}

func (f *fakeHost) AgentStart(name, kind, pane string, args []string) error {
	if existing, ok := f.infos[name]; ok {
		return fmt.Errorf("herdr agent start %s --kind %s --pane %s: agent_name_taken (pane_id=%s)", name, kind, pane, existing.PaneID)
	}
	if f.startFail > 0 {
		f.startFail--
		return fmt.Errorf("pane not at a prompt")
	}
	f.startArgs = append([]string{kind}, args...)
	f.status[name] = "idle"
	return nil
}

func (f *fakeHost) AgentStatus(name string) (string, error) {
	if f.statusFn != nil {
		return f.statusFn(name)
	}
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
	if f.promptFn != nil {
		return f.promptFn(name, text)
	}
	return nil
}

func (f *fakeHost) AgentSendKeys(name string, keys ...string) error {
	f.sentKeys = append(f.sentKeys, name+":"+strings.Join(keys, ","))
	if f.sendKeyFn != nil {
		return f.sendKeyFn(name, keys...)
	}
	if f.status[name] == "blocked" {
		f.status[name] = "idle"
	}
	return nil
}

func (f *fakeHost) Git(dir string, args ...string) (string, error) {
	k := strings.Join(args, " ")
	f.gitCalls = append(f.gitCalls, k)
	f.dirCalls = append(f.dirCalls, dir+": "+k)
	if f.gitFn != nil {
		return f.gitFn(dir, args...)
	}
	if msg, ok := f.dirErr[dir+"|"+k]; ok {
		return "", fmt.Errorf("fake git %s: %s", k, msg)
	}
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
	// --after dependency import: every commit is there and HEAD reaches it.
	if v, ok := strings.CutPrefix(k, "rev-parse --verify --quiet "); ok && strings.HasSuffix(v, "^{commit}") {
		return strings.TrimSuffix(v, "^{commit}"), nil
	}
	if strings.HasPrefix(k, "cherry ") {
		return "", nil
	}
	if k == "log -1 --format=%s HEAD" {
		return "feat: ok", nil
	}
	if strings.HasPrefix(k, "diff ") || strings.HasPrefix(k, "diff-tree ") || strings.HasPrefix(k, "ls-tree ") || strings.HasPrefix(k, "show ") || strings.HasPrefix(k, "for-each-ref ") || strings.HasPrefix(k, "ls-files ") {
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

func (f *fakeHost) AgentRead(name string, lines int) (string, error) {
	if errs := f.readErrs[name]; len(errs) > 0 {
		err := errs[0]
		f.readErrs[name] = errs[1:]
		return "", err
	}
	return f.screens[name], nil
}

func (f *fakeHost) AgentInfo(target string) (*agentInfo, error) {
	if a, ok := f.infos[target]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("agent %s not found", target)
}

func (f *fakeHost) PaneArgv(pane string) ([]string, error) {
	if argv, ok := f.paneArgv[pane]; ok {
		return argv, nil
	}
	return nil, fmt.Errorf("pane %s: no foreground process", pane)
}

// AgentList returns each distinct agent in infos once.
func (f *fakeHost) AgentList() ([]agentInfo, error) {
	seen := map[*agentInfo]bool{}
	var out []agentInfo
	for _, a := range f.infos {
		if !seen[a] {
			seen[a] = true
			out = append(out, *a)
		}
	}
	return out, nil
}

func (f *fakeHost) AgentRename(target, name string) error {
	if existing, ok := f.infos[name]; ok && existing.PaneID != target {
		return fmt.Errorf("herdr agent rename %s %s: agent_name_taken (pane_id=%s)", target, name, existing.PaneID)
	}
	if f.renameFn != nil {
		if err := f.renameFn(target, name); err != nil {
			return err
		}
	}
	f.renames = append(f.renames, target+"="+name)
	if s, ok := f.status[target]; ok { // target is an agent name: it keeps its status
		delete(f.status, target)
		f.status[name] = s
	} else {
		f.status[name] = "working"
	}
	if a, ok := f.infos[target]; ok {
		a.Name = name
		f.infos[name] = a
	}
	return nil
}

func (f *fakeHost) VerifyStart(key, dir, command string, timeout time.Duration) error {
	f.verifyCalls = append(f.verifyCalls, dir+": "+command)
	if f.verifyRuns == nil {
		f.verifyRuns = map[string]*fakeVerifyRun{}
	}
	var res fakeVerifyResult
	if f.verifyRes != nil {
		if r, ok := f.verifyRes[dir+"|"+command]; ok {
			res = r
		} else if r, ok := f.verifyRes[command]; ok {
			res = r
		}
	}
	f.verifyRuns[key] = &fakeVerifyRun{res: res, pollsLeft: res.delayTicks}
	return nil
}

func (f *fakeHost) VerifyCheck(key string) (done bool, exitCode int, output string, err error) {
	run, ok := f.verifyRuns[key]
	if !ok {
		return false, 0, "", errVerifyMissing
	}
	if run.pollsLeft > 0 {
		run.pollsLeft--
		return false, 0, "", nil
	}
	delete(f.verifyRuns, key)
	if run.res.timedOut {
		return true, -1, lastLines(run.res.output, 20), context.DeadlineExceeded
	}
	return true, run.res.exitCode, lastLines(run.res.output, 20), nil
}
