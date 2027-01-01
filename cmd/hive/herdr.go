package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// herdr runs the herdr CLI and decodes its {"result": ...} envelope into out.
// out may be nil.
func herdr(out any, args ...string) error {
	bin := os.Getenv("HERDR_BIN_PATH")
	if bin == "" {
		bin = "herdr"
	}
	cmd := exec.Command(bin, args...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(se.String())
		if msg == "" {
			msg = strings.TrimSpace(so.String())
		}
		return fmt.Errorf("herdr %s: %v: %s", strings.Join(args, " "), err, msg)
	}
	if out == nil || so.Len() == 0 {
		return nil
	}
	var env struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(so.Bytes(), &env); err != nil {
		return fmt.Errorf("herdr %s: bad json: %w", strings.Join(args, " "), err)
	}
	if env.Error != nil {
		return fmt.Errorf("herdr %s: %s: %s", strings.Join(args, " "), env.Error.Code, env.Error.Message)
	}
	return json.Unmarshal(env.Result, out)
}

type tabCreated struct {
	RootPane struct {
		PaneID string `json:"pane_id"`
	} `json:"root_pane"`
	Tab struct {
		TabID string `json:"tab_id"`
	} `json:"tab"`
}

type agentInfo struct {
	// Agent is the harness type (omp, agy), never the agent name.
	Agent string `json:"agent"`
	// Name is the agent name (<project>-queen, <project>-<bee>); empty until
	// the agent is named.
	Name   string `json:"name"`
	Status string `json:"agent_status"`
	PaneID string `json:"pane_id"`
	TabID  string `json:"tab_id"`
	CWD    string `json:"cwd"`
	// ForegroundCWD is the directory of the pane's foreground process.
	ForegroundCWD string `json:"foreground_cwd"`

	WorkspaceID  string `json:"workspace_id"`
	AgentSession struct {
		Agent string `json:"agent"`
		// Kind is "path" when Value is the session transcript file.
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"agent_session"`
}

// Kind is the harness (omp, agy) behind the agent. The session record wins
// over the agent field when both are set.
func (a *agentInfo) Kind() string {
	if a.AgentSession.Agent != "" {
		return a.AgentSession.Agent
	}
	return a.Agent
}

func herdrAgentGet(name string) (*agentInfo, error) {
	var r struct {
		Agent agentInfo `json:"agent"`
	}
	if err := herdr(&r, "agent", "get", name); err != nil {
		return nil, err
	}
	return &r.Agent, nil
}

// herdrPaneArgv is the arguments of the process that leads the foreground
// process group of pane: the command the shell started there.
func herdrPaneArgv(pane string) ([]string, error) {
	var r struct {
		Info struct {
			Group     int `json:"foreground_process_group_id"`
			Processes []struct {
				PID  int      `json:"pid"`
				Argv []string `json:"argv"`
			} `json:"foreground_processes"`
		} `json:"process_info"`
	}
	if err := herdr(&r, "pane", "process-info", "--pane", pane); err != nil {
		return nil, err
	}
	for _, p := range r.Info.Processes {
		if p.PID == r.Info.Group {
			return p.Argv, nil
		}
	}
	return nil, fmt.Errorf("pane %s: no foreground process", pane)
}

func herdrAgentList() ([]agentInfo, error) {
	var r struct {
		Agents []agentInfo `json:"agents"`
	}
	if err := herdr(&r, "agent", "list"); err != nil {
		return nil, err
	}
	return r.Agents, nil
}
