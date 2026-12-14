package main

// The model an omp bee really runs. `--model` applies to the first session
// of an omp process only, so after /new (hive reset) a pane can run omp's
// default model while the launch record still names the configured one
// (issue 64). omp writes the model of each session to its transcript, the
// JSONL file herdr names in agent_session.value: a model_change entry
// ("model": "provider/id") when the session starts or switches, and the
// provider and model on every assistant message. The newest of these in the
// transcript's tail is the running model. Nothing else is guessed: no
// transcript, another harness or no model entry in the tail is "unknown".

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// runningModelReadCap is how much of a transcript's tail runningModel reads.
const runningModelReadCap = 256 << 10

// transcriptPath is the omp session transcript herdr records for agent, or
// "" when herdr has none or the agent runs another harness.
func transcriptPath(h Host, agent string) string {
	info, err := h.AgentInfo(agent)
	if err != nil || info == nil {
		return ""
	}
	if k := info.Kind(); k != "" && k != "omp" {
		return ""
	}
	s := info.AgentSession
	if s.Value == "" || (s.Kind != "" && s.Kind != "path") {
		return ""
	}
	return s.Value
}

// runningModel is the model w's omp session runs ("provider/id" as omp
// writes it), or "" when hive cannot read it.
func runningModel(h Host, w *Bee) string {
	if h == nil || (w.Harness != "" && w.Harness != "omp") {
		return ""
	}
	return transcriptModel(transcriptPath(h, w.Agent))
}

// transcriptModel is the newest model entry in the last
// runningModelReadCap bytes of the transcript at path, or "".
func transcriptModel(path string) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }() // read only
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	off := max(fi.Size()-runningModelReadCap, 0)
	buf := make([]byte, fi.Size()-off)
	if _, err := io.ReadFull(io.NewSectionReader(f, off, int64(len(buf))), buf); err != nil {
		return ""
	}
	if off > 0 { // the first line is cut
		_, buf, _ = bytes.Cut(buf, []byte{'\n'})
	}
	lines := bytes.Split(buf, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		if m := lineModel(lines[i]); m != "" {
			return m
		}
	}
	return ""
}

// modelLine is the part of an omp transcript line that names a model.
type modelLine struct {
	Type    string `json:"type"`
	Model   string `json:"model"`
	Message *struct {
		Role     string `json:"role"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	} `json:"message"`
}

// lineModel is the model one transcript line names: a model_change entry or
// an assistant message. Other lines, model_usage included (side calls such
// as titles run on other roles), and lines hive cannot parse are "".
func lineModel(line []byte) string {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return ""
	}
	var l modelLine
	if json.Unmarshal(line, &l) != nil {
		return ""
	}
	switch {
	case l.Type == "model_change":
		return strings.TrimSpace(l.Model)
	case l.Type == "message" && l.Message != nil && l.Message.Role == "assistant" && l.Message.Model != "":
		if l.Message.Provider != "" && !strings.Contains(l.Message.Model, "/") {
			return l.Message.Provider + "/" + l.Message.Model
		}
		return l.Message.Model
	}
	return ""
}

// modelKey is a model selector without provider prefix, ":thinking" or
// ":speed" suffix, case, "claude-" prefix, and with "." and "_" as "-".
func modelKey(m string) string {
	m = strings.ToLower(strings.TrimSpace(m))
	if i := strings.LastIndexByte(m, '/'); i >= 0 {
		m = m[i+1:]
	}
	m, _, _ = strings.Cut(m, ":")
	m = strings.NewReplacer(".", "-", "_", "-").Replace(m)
	return strings.TrimPrefix(m, "claude-")
}

// modelMatches reports whether two model selectors name the same model:
// equal keys, or one key is the other's family (opus vs opus-5-5,
// sonnet-5-5 vs sonnet-5-5-20261001). anthropic/claude-opus-5-5 matches
// claude-opus-5-5, and sonnet-5.5 matches sonnet-5-5.
func modelMatches(a, b string) bool {
	x, y := modelKey(a), modelKey(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	return x == y || (x != "" && strings.HasPrefix(y, x+"-"))
}

// waitNewSession waits up to timeout for herdr to name a transcript other
// than prev for agent (the session /new starts) that holds a model entry,
// and returns that model, or "" when none showed in time.
func waitNewSession(h Host, agent, prev string, timeout, interval time.Duration) string {
	deadline := time.Now().Add(timeout)
	for {
		if p := transcriptPath(h, agent); p != "" && p != prev {
			if m := transcriptModel(p); m != "" {
				return m
			}
		}
		if !time.Now().Before(deadline) {
			return ""
		}
		time.Sleep(interval)
	}
}

// After hive reset sends /new to an omp bee, it waits this long for the new
// session's model.
var (
	resetModelWait     = 10 * time.Second
	resetModelInterval = 500 * time.Millisecond
)

// afterReset checks the model of the session /new started on an omp bee
// (model, "" when unknown) and restarts the pane on the hive.yaml model
// when they differ. It returns one line for the user.
func afterReset(h Host, c *Config, st *State, name, model string) (string, error) {
	w, err := beeOf(st, name)
	if err != nil {
		return "", err
	}
	r, ok := c.BeeByName(name)
	if !ok || r.Model == "" {
		return "", nil
	}
	if model == "" {
		return fmt.Sprintf("hive could not read the model of the new session of %s (no new transcript within %s); check its status bar, or run `hive bee sync %s` later", name, resetModelWait, name), nil
	}
	if modelMatches(model, r.Model) {
		return fmt.Sprintf("the new session of %s runs %s, as hive.yaml sets", name, model), nil
	}
	return syncBee(h, c, st, w, model, r.Model)
}

// syncBee restarts idle w on the hive.yaml model when its pane runs another
// one (running). A busy or working bee and the queen are left as they are.
func syncBee(h Host, c *Config, st *State, w *Bee, running, configured string) (string, error) {
	if w.Bee == "queen" {
		return fmt.Sprintf("the queen runs %s; hive.yaml: %s; restart her pane yourself (hive does not restart the queen)", modelName(running), modelName(configured)), nil
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return fmt.Sprintf("%s is gone; `hive spawn %s` starts it on %s", w.Bee, w.Bee, modelName(configured)), nil
	}
	if beeBusy(st, w.Bee) || (status != "idle" && status != "done") {
		return fmt.Sprintf("%s runs %s; hive.yaml: %s; not restarted: it is working (run `hive bee sync %s` once it is idle)", w.Bee, modelName(running), modelName(configured), w.Bee), nil
	}
	if err := restartBee(h, c, st, w); err != nil {
		return "", fmt.Errorf("restart %s on model %s: %w", w.Bee, modelName(configured), err)
	}
	return fmt.Sprintf("restarted %s on model %s (was %s)", w.Bee, modelName(configured), modelName(running)), nil
}
