package main

// Queen watch: the keeper reads the queen's omp session transcript (the
// JSONL file herdr names in agent_session.value) a few bytes at a time and
// counts her tool calls since her last cell-protocol call or real user
// turn. Past guards.queen_watch.warm_after it sends her one reminder about
// the cell protocol, past burnt_after one warning (after an Escape with
// burnt_action: interrupt, unless a tool call of hers is still running).
// Only counters and bee names leave the keeper:
// nothing read from the transcript goes into a message, event or state
// field that others see.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	defaultQueenWarmAfter  = 5
	defaultQueenBurntAfter = 20
	// queenWatchGap is the least time between two warm (or two burnt)
	// messages, also across streaks.
	queenWatchGap = 5 * time.Minute
	// queenWatchRecheck is how often the keeper asks herdr for the queen's
	// transcript path, and retries a transcript it could not read.
	queenWatchRecheck = 30 * time.Second
	// queenWatchReadCap is the most transcript bytes one pass reads; the
	// rest waits for the next pass.
	queenWatchReadCap = 4 << 20
)

var (
	queenWatchModes        = []string{"warn", "log", "off"}
	queenWatchBurntActions = []string{"interrupt", "notify"}
	// defaultAutomationPrefixes start user messages that keeper notices and
	// other automation send the queen; such a message is not a user turn.
	defaultAutomationPrefixes = []string{"[hive", "[issue-ping]", "[sched"}
	// cellProtocolRe finds a hive command of the cell protocol anywhere in a
	// bash command (most start with `cd DIR &&`).
	cellProtocolRe = regexp.MustCompile(`(?:^|[^\w.-])hive\s+(?:cell|tell|answer|keep|compact|reset|comb|signal|every|at|schedule|release)\b`)
	// queenWatchNeutral tools neither count nor reset the streak.
	queenWatchNeutral = map[string]bool{"wait": true, "todo": true, "retain": true, "recall": true, "reflect": true}
)

// QueenWatchConfig is guards.queen_watch in hive.yaml.
type QueenWatchConfig struct {
	WarmAfter   *int   `yaml:"warm_after,omitempty"`
	BurntAfter  *int   `yaml:"burnt_after,omitempty"`
	Mode        string `yaml:"mode,omitempty"`         // warn | log | off
	BurntAction string `yaml:"burnt_action,omitempty"` // interrupt | notify
	// AutomationPrefixes are more prefixes (after the defaults) of user
	// messages that are automation, not a user turn.
	AutomationPrefixes []string `yaml:"automation_prefixes,omitempty"`
}

func (c *Config) queenWatchConfig() QueenWatchConfig {
	if c == nil || c.Guards.QueenWatch == nil {
		return QueenWatchConfig{}
	}
	return *c.Guards.QueenWatch
}

// QueenWatchMode is guards.queen_watch.mode, default warn.
func (c *Config) QueenWatchMode() string {
	if m := c.queenWatchConfig().Mode; m != "" {
		return m
	}
	return "warn"
}

// QueenWarmAfter is the streak after which the warm reminder goes (0 off).
func (c *Config) QueenWarmAfter() int {
	if v := c.queenWatchConfig().WarmAfter; v != nil {
		return *v
	}
	return defaultQueenWarmAfter
}

// QueenBurntAfter is the streak after which the burnt warning goes (0 off).
func (c *Config) QueenBurntAfter() int {
	if v := c.queenWatchConfig().BurntAfter; v != nil {
		return *v
	}
	return defaultQueenBurntAfter
}

// QueenBurntAction is guards.queen_watch.burnt_action, default interrupt.
func (c *Config) QueenBurntAction() string {
	if a := c.queenWatchConfig().BurntAction; a != "" {
		return a
	}
	return "interrupt"
}

// QueenAutomationPrefixes are the default prefixes plus the configured ones.
func (c *Config) QueenAutomationPrefixes() []string {
	extra := c.queenWatchConfig().AutomationPrefixes
	if len(extra) == 0 {
		return defaultAutomationPrefixes
	}
	return append(append([]string(nil), defaultAutomationPrefixes...), extra...)
}

func validateQueenWatch(c *Config, add func(string, ...any)) {
	qw := c.Guards.QueenWatch
	if qw == nil {
		return
	}
	if qw.WarmAfter != nil && *qw.WarmAfter < 0 {
		add("guards.queen_watch.warm_after: must be >= 0, got %d", *qw.WarmAfter)
	}
	if qw.BurntAfter != nil && *qw.BurntAfter < 0 {
		add("guards.queen_watch.burnt_after: must be >= 0, got %d", *qw.BurntAfter)
	}
	if qw.Mode != "" && !contains(queenWatchModes, qw.Mode) {
		add("guards.queen_watch.mode: must be one of %v, got %q", queenWatchModes, qw.Mode)
	}
	if qw.BurntAction != "" && !contains(queenWatchBurntActions, qw.BurntAction) {
		add("guards.queen_watch.burnt_action: must be one of %v, got %q", queenWatchBurntActions, qw.BurntAction)
	}
	for i, p := range qw.AutomationPrefixes {
		if strings.TrimSpace(p) == "" {
			add("guards.queen_watch.automation_prefixes[%d]: must not be empty", i)
		}
	}
}

// Reasons the watch is off; doctor prints them. None names a path.
const (
	queenWatchOffNoRecord   = "herdr has no session record for the queen"
	queenWatchOffNoPath     = "herdr reports no transcript file for the queen"
	queenWatchOffUnreadable = "the queen transcript is missing or unreadable"
	queenWatchOffShape      = "the queen transcript has a line of unknown shape"
)

// QueenWatch is the keeper's cursor and streak in the queen's transcript.
type QueenWatch struct {
	Path   string `json:"path,omitempty"`
	Ino    uint64 `json:"ino,omitempty"`
	Offset int64  `json:"offset"`
	// Primed is set once the cursor was put at the end of the transcript:
	// calls made before the watch started never count.
	Primed bool `json:"primed,omitempty"`
	// SkipPartial drops the rest of a line that was half written when the
	// cursor was primed.
	SkipPartial bool `json:"skip_partial,omitempty"`
	// Running are the tool calls of her last assistant message that have no
	// result line yet.
	Running   []string  `json:"running,omitempty"`
	Streak    int       `json:"streak"`
	WarmSent  bool      `json:"warm_sent,omitempty"`
	BurntSent bool      `json:"burnt_sent,omitempty"`
	WarmAt    time.Time `json:"warm_at,omitempty"`
	BurntAt   time.Time `json:"burnt_at,omitempty"`
	CheckedAt time.Time `json:"checked_at,omitempty"`
	// Off is why the watch is off ("" = on). An unknown line shape keeps it
	// off until the queen's transcript path changes; the other reasons are
	// retried every queenWatchRecheck.
	Off string `json:"off,omitempty"`
}

// resetStreak starts a new streak, which re-arms both levels.
func (w *QueenWatch) resetStreak() {
	w.Streak, w.WarmSent, w.BurntSent = 0, false, false
}

// checkQueenWatch reads the queen's new transcript lines and sends the warm
// or burnt message when her streak of non-cell calls passed a level. It
// runs after the digest flush and bypasses both the digest and the idle
// hold of scheduled messages: it must reach a working queen.
func (k *tick) checkQueenWatch() {
	if k.cfg.QueenWatchMode() == "off" || k.queenIssue != "" {
		return
	}
	q := k.st.Bees["queen"]
	if q == nil || (q.Harness != "" && q.Harness != "omp") {
		return
	}
	w := k.st.QueenWatch
	if w == nil {
		w = &QueenWatch{}
		k.st.QueenWatch = w
	}
	if w.CheckedAt.IsZero() || k.now.Sub(w.CheckedAt) >= queenWatchRecheck || k.now.Before(w.CheckedAt) {
		w.CheckedAt = k.now
		path, why := k.queenTranscriptPath(q)
		switch {
		case why != "":
			w.Off = why
		case path != w.Path:
			*w = QueenWatch{Path: path, CheckedAt: k.now, WarmAt: w.WarmAt, BurntAt: w.BurntAt}
		case w.Off != queenWatchOffShape:
			w.Off = ""
		}
	}
	if w.Off != "" {
		return
	}
	readQueenTranscript(w, k.cfg.QueenAutomationPrefixes())
	if w.Off == "" {
		k.queenWatchLevels(w)
	}
}

// queenTranscriptPath is the queen's omp transcript from herdr's session
// record, or why there is none.
func (k *tick) queenTranscriptPath(q *Bee) (path, why string) {
	info, err := k.h.AgentInfo(q.Agent)
	if err != nil || info == nil {
		return "", queenWatchOffNoRecord
	}
	if kind := info.Kind(); kind != "" && kind != "omp" {
		return "", fmt.Sprintf("queen harness is %s; the watch reads omp transcripts only", kind)
	}
	s := info.AgentSession
	if s.Value == "" || (s.Kind != "" && s.Kind != "path") {
		return "", queenWatchOffNoPath
	}
	return s.Value, ""
}

// readQueenTranscript applies the complete lines after the cursor, at most
// queenWatchReadCap bytes of them. A shrunk or replaced file resets the
// cursor to its start; a half-written last line waits for the next pass.
func readQueenTranscript(w *QueenWatch, prefixes []string) {
	f, err := os.Open(w.Path)
	if err != nil {
		w.Off = queenWatchOffUnreadable
		return
	}
	defer func() { _ = f.Close() }() // read only: nothing to lose on close
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		w.Off = queenWatchOffUnreadable
		return
	}
	size, ino := fi.Size(), fileIno(fi)
	if !w.Primed {
		w.Primed, w.Ino, w.Offset = true, ino, size
		w.SkipPartial = size > 0 && !endsWithNewline(f, size)
		return
	}
	if ino != w.Ino || size < w.Offset {
		w.Ino, w.Offset, w.SkipPartial, w.Running = ino, 0, false, nil
		w.resetStreak()
	}
	if size == w.Offset {
		return
	}
	r := bufio.NewReaderSize(io.NewSectionReader(f, w.Offset, size-w.Offset), 64<<10)
	var long []byte
	var read int64
	for read < queenWatchReadCap {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, line...)
			continue
		}
		if err != nil {
			if err != io.EOF {
				w.Off = queenWatchOffUnreadable
			}
			break // EOF: a half-written line waits for the next pass
		}
		if long != nil {
			line, long = append(long, line...), nil
		}
		read += int64(len(line))
		if w.SkipPartial {
			w.SkipPartial = false
			continue
		}
		if !w.apply(line, prefixes) {
			w.Off = queenWatchOffShape
			break
		}
	}
	w.Offset += read
}

func endsWithNewline(f *os.File, size int64) bool {
	b := make([]byte, 1)
	_, err := f.ReadAt(b, size-1)
	return err == nil && b[0] == '\n'
}

func fileIno(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino)
	}
	return 0
}

// transcriptLine is the part of an omp session line the watch reads.
type transcriptLine struct {
	Type    string `json:"type"`
	Message *struct {
		Role       string          `json:"role"`
		Content    json.RawMessage `json:"content"`
		ToolCallID string          `json:"toolCallId"` // of a toolResult
	} `json:"message"`
}

type transcriptItem struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Text      string          `json:"text"`
	Arguments json.RawMessage `json:"arguments"`
}

// apply counts one transcript line into the streak. It returns false for a
// line whose shape it does not know.
func (w *QueenWatch) apply(line []byte, prefixes []string) bool {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return true
	}
	var l transcriptLine
	if json.Unmarshal(line, &l) != nil || l.Type == "" {
		return false
	}
	if l.Type != "message" {
		return true
	}
	if l.Message == nil || l.Message.Role == "" {
		return false
	}
	switch l.Message.Role {
	case "assistant":
		w.Running = nil
		return w.applyAssistant(l.Message.Content)
	case "toolResult":
		w.Running = slices.DeleteFunc(w.Running, func(id string) bool { return id == l.Message.ToolCallID })
	case "user":
		text, ok := userText(l.Message.Content)
		if !ok {
			return false
		}
		if !hasAnyPrefix(strings.TrimSpace(text), prefixes) {
			w.resetStreak()
		}
	}
	return true
}

func (w *QueenWatch) applyAssistant(content json.RawMessage) bool {
	if len(content) == 0 || content[0] == '"' {
		return true // text only
	}
	var items []transcriptItem
	if json.Unmarshal(content, &items) != nil {
		return false
	}
	for _, it := range items {
		if it.Type != "toolCall" {
			continue
		}
		if it.Name == "" {
			return false
		}
		if it.ID != "" {
			w.Running = append(w.Running, it.ID)
		}
		switch {
		case queenWatchNeutral[it.Name]:
		case it.Name == "bash":
			var args struct {
				Command string `json:"command"`
			}
			if json.Unmarshal(it.Arguments, &args) != nil {
				return false
			}
			if cellProtocolRe.MatchString(args.Command) {
				w.resetStreak()
			} else {
				w.Streak++
			}
		default:
			w.Streak++
		}
	}
	return true
}

// userText is the first text of a user message; a message without text (an
// image only) is "" and counts as a user turn.
func userText(content json.RawMessage) (string, bool) {
	if len(content) > 0 && content[0] == '"' {
		var s string
		err := json.Unmarshal(content, &s)
		return s, err == nil
	}
	var items []transcriptItem
	if json.Unmarshal(content, &items) != nil {
		return "", false
	}
	for _, it := range items {
		if it.Type == "text" {
			return it.Text, true
		}
	}
	return "", true
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// queenWatchLevels sends the burnt or warm message once per streak, and no
// more than one of each per queenWatchGap.
func (k *tick) queenWatchLevels(w *QueenWatch) {
	warm, burnt := k.cfg.QueenWarmAfter(), k.cfg.QueenBurntAfter()
	switch {
	case burnt > 0 && w.Streak > burnt:
		if w.BurntSent || (!w.BurntAt.IsZero() && k.now.Sub(w.BurntAt) < queenWatchGap) {
			return
		}
		w.BurntSent, w.WarmSent, w.BurntAt = true, true, k.now
		k.queenWatchFire("burnt", w.Streak, len(w.Running) > 0)
	case warm > 0 && w.Streak > warm:
		if w.WarmSent || (!w.WarmAt.IsZero() && k.now.Sub(w.WarmAt) < queenWatchGap) {
			return
		}
		w.WarmSent, w.WarmAt = true, k.now
		k.queenWatchFire("warm", w.Streak, false)
	}
}

// queenWatchFire sends the level's message. A burnt queen gets Escape only
// while she is working, and not with a tool call running: Escape would kill
// her command. The warm reminder is a routine notice: queued, it starts no
// turn of its own.
func (k *tick) queenWatchFire(level string, n int, running bool) {
	what := fmt.Sprintf("%s: the queen made %d tool calls in a row without a cell", level, n)
	if k.cfg.QueenWatchMode() == "log" {
		k.emit(nil, "queen_watch", what+" (mode log: not sent)")
		return
	}
	q := k.st.Bees["queen"]
	interrupted, note := false, ""
	if level == "burnt" && k.cfg.QueenBurntAction() == "interrupt" {
		if running {
			note = "; not interrupted: a tool call is running"
		} else if err := interruptBee(k.h, q); err != nil {
			note = "; not interrupted: " + err.Error() // an idle queen gets no Escape
		} else {
			interrupted, note = true, "; interrupted with Escape"
		}
	}
	kind := "queen_watch"
	if level == "warm" {
		kind = "queen_warm"
	}
	k.toQueen(kind, queenWatchMessage(level, n, interrupted, running, k.idleBees()))
	k.emit(nil, "queen_watch", what+"; told the queen"+note)
}

// queenWatchMessage is the warm or burnt prompt: counters, bee names and
// fixed text only.
func queenWatchMessage(level string, n int, interrupted, running bool, idle []string) string {
	delegate := "`hive cell add \"TITLE\" --text \"WHAT TO DO\" --kind KIND` (or `--to BEE`)"
	bees := "Idle bees: none; a cell you add waits for the first free bee."
	if len(idle) > 0 {
		bees = "Idle bees: " + strings.Join(idle, ", ") + "."
	}
	if level == "warm" {
		return fmt.Sprintf("[hive] queen watch (warm): you made %d tool calls in a row without a cell. Keep to the cell protocol: delegate the work with %s, then wait for the done notice. %s", n, delegate, bees)
	}
	stop := "Stop now"
	switch {
	case interrupted:
		stop = "The keeper interrupted you: stop now"
	case running:
		stop = "Let your running command finish, then stop"
	}
	return fmt.Sprintf("[hive] queen watch (burnt): you made %d tool calls in a row without a cell, so you are overworking. %s and delegate the rest with %s. %s", n, stop, delegate, bees)
}

// idleBees are the worker bees with no running cell whose pane is idle.
func (k *tick) idleBees() []string {
	var out []string
	for _, name := range sortedBees(k.st) {
		w := k.st.Bees[name]
		if name == "queen" || w == nil || w.Exhausted || beeBusy(k.st, name) {
			continue
		}
		if s, err := k.h.AgentStatus(w.Agent); err == nil && (s == "idle" || s == "done") {
			out = append(out, name)
		}
	}
	return out
}

// queenWatchStatus is the doctor line about the watch.
func queenWatchStatus(cfg *Config, st *State) string {
	mode := cfg.QueenWatchMode()
	if mode == "off" {
		return "off (guards.queen_watch.mode is off)"
	}
	q := st.Bees["queen"]
	switch {
	case q == nil:
		return "off (no queen in state)"
	case q.Harness != "" && q.Harness != "omp":
		return fmt.Sprintf("off (queen harness is %s; the watch reads omp transcripts only)", q.Harness)
	}
	w := st.QueenWatch
	if w != nil && w.Off != "" {
		return "off (" + w.Off + ")"
	}
	levels := fmt.Sprintf("warm after %d, burnt after %d (%s)", cfg.QueenWarmAfter(), cfg.QueenBurntAfter(), cfg.QueenBurntAction())
	if w == nil || !w.Primed {
		return fmt.Sprintf("on, mode %s, %s; the keeper has not read the queen transcript yet", mode, levels)
	}
	return fmt.Sprintf("on, mode %s, %s: %d tool calls in a row without a cell", mode, levels, w.Streak)
}
