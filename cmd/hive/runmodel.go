package main

// The model an omp bee really runs. `--model` applies to the first session
// of an omp process only, so after /new (hive reset) a pane can run omp's
// default model while the launch record still names the configured one
// (issue 64). omp writes the model of each session to its transcript, the
// JSONL file herdr names in agent_session.value: a model_change entry
// ("model": "provider/id") when the session starts or switches, and the
// provider and model on every assistant message. The newest of these in the
// transcript's tail is the running model. Nothing else is guessed: no
// transcript, another harness or no model entry in the tail is "unknown". omp
// writes the file with the session's first assistant message, so the model of
// a session that had no turn yet is unknown (issue 77).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

// restoredModel reports whether the agy process in w's pane is one herdr
// resumed, not the one hive started, and its --model ("" = agy's default).
// After its server restarts (a machine reset) herdr resumes an agy pane with
// `agy --conversation ID` and drops every launch flag (issue 91). agy writes no
// transcript hive reads, so the process arguments are all there is to go by.
func restoredModel(h Host, w *Bee) (model string, ok bool) {
	if h == nil || w.Harness != "agy" || w.Launch == nil || flagged(w.Launch.Args, "conversation") {
		return "", false
	}
	info, err := h.AgentInfo(w.Agent)
	if err != nil || info == nil {
		return "", false
	}
	argv, err := h.PaneArgv(info.PaneID)
	if err != nil || len(argv) == 0 || filepath.Base(argv[0]) != "agy" || !flagged(argv, "conversation") {
		return "", false
	}
	model, _ = flagValue(argv, "model")
	return model, true
}

// flagValue is the value of the last --name in args, as "--name V" or
// "--name=V"; ok is false when args have no such flag.
func flagValue(args []string, name string) (value string, ok bool) {
	for i, a := range args {
		flag, v, joined := strings.Cut(a, "=")
		if !strings.HasPrefix(flag, "-") || strings.TrimLeft(flag, "-") != name {
			continue
		}
		if !joined && i+1 < len(args) {
			v = args[i+1]
		}
		value, ok = v, true
	}
	return value, ok
}

func flagged(args []string, name string) bool {
	_, ok := flagValue(args, name)
	return ok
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

// syncBee restarts idle w when its pane runs another model than hive.yaml's
// (running differs from configured) or hive.yaml gives it a comb it does not
// have. A busy or working bee and the queen are left as they are.
func syncBee(h Host, c *Config, st *State, w *Bee, running, configured string) (string, error) {
	drift := running != configured
	if w.Bee == "queen" {
		return fmt.Sprintf("the queen runs %s; hive.yaml: %s; restart her pane yourself (hive does not restart the queen)", modelName(running), modelName(configured)), nil
	}
	status, err := h.AgentStatus(w.Agent)
	if err != nil {
		return fmt.Sprintf("%s is gone; `hive spawn %s` starts it on %s", w.Bee, w.Bee, modelName(configured)), nil
	}
	if beeBusy(st, w.Bee) || (status != "idle" && status != "done") {
		why := w.Bee + ": hive.yaml gives it a comb"
		if drift {
			why = fmt.Sprintf("%s runs %s; hive.yaml: %s", w.Bee, modelName(running), modelName(configured))
		}
		return fmt.Sprintf("%s; not restarted: it is working (run `hive bee sync %s` once it is idle)", why, w.Bee), nil
	}
	if !drift && beeHasBlockedCell(st, w.Bee) {
		return combNote(c, st, w), nil
	}
	note, err := restartNote(h, c, st, w, running, configured)
	if n := combNote(c, st, w); err == nil && n != "" {
		note += "; " + n
	}
	return note, err
}
