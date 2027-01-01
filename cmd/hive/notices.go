package main

// The notice queue (issue 93). Notices for an omp queen are files in
// <state>/<project>/notices/, not prompts typed into her chat. The hive omp
// extension (extension/hive-notices.ts) delivers them by level and removes a
// file once the queen's model has answered with it in context. Three more
// files there tie the two sides together: "queen" (the keeper writes the
// queen pane and the quiet time), "consumer" (the extension's heartbeat) and
// the *.typing claims of notices the keeper types itself when the extension
// does not read.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"text/tabwriter"
	"time"
)

//go:embed extension/hive-notices.ts
var noticeExtension string

// Delivery levels of a notice.
const (
	levelRoutine = "routine" // waits for the queen's next turn and starts none
	levelAction  = "action"  // starts one merged turn once the human is quiet
	levelUrgent  = "urgent"  // queued behind the current run
)

// noticeLevels maps every notice kind to its level; a kind not listed is
// action, so a new one is never left waiting.
var noticeLevels = map[string]string{
	"done":             levelRoutine, // another cell waits for it: the chain goes on by itself
	"comb_behind":      levelRoutine,
	"queen_warm":       levelRoutine,
	"model":            levelRoutine,
	"restored":         levelRoutine,
	"guard_warning":    levelRoutine,
	"guard_missing":    levelRoutine,
	"tree_shared":      levelRoutine,
	"shared_tree":      levelRoutine,
	"ask_auto":         levelRoutine,
	"slow":             levelRoutine,
	"stall":            levelRoutine,
	"timeout_warning":  levelRoutine,
	"budget":           levelRoutine,
	"late_commit":      levelRoutine,
	"cancelled_commit": levelRoutine,
	"push_unclear":     levelRoutine,

	"review":   levelAction, // a done cell nothing else waits for
	"signal":   levelAction,
	"gate":     levelAction,
	"schedule": levelAction,
	"tell":     levelAction, // hive tell --queens of another hive
	"forage":   levelAction,
	// A planned restart removes it before the queen is quiet.
	keeperStoppedKind: levelAction,

	"ask":          levelUrgent,
	"asking":       levelUrgent,
	"blocked":      levelUrgent,
	"exhausted":    levelUrgent,
	"swarm":        levelUrgent,
	"rogue_commit": levelUrgent,
	"queen_watch":  levelUrgent,
}

func noticeLevel(kind string) string {
	if l := noticeLevels[kind]; l != "" {
		return l
	}
	return levelAction
}

// Notice is one queued message for the queen.
type Notice struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Level   string    `json:"level"`
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
	Jobs    []int     `json:"jobs,omitempty"` // schedule jobs it carries
}

const (
	// noticeStale is how old the extension's heartbeat may be while it still
	// counts as reading.
	noticeStale = 30 * time.Second
	// noticeGrace keeps a channel that just went stale for a moment more, so
	// that a machine waking from sleep does not fall back to typing.
	noticeGrace = 10 * time.Second

	noticeMarkerFile   = "queen"    // keeper -> extension
	noticeConsumerFile = "consumer" // extension -> keeper
)

func noticesDir(project string) string { return filepath.Join(projectDir(project), "notices") }

var noticeSeq atomic.Uint64

// writeFileAtomic writes b to path through a temp file and a rename, so a
// reader never sees half a file.
func writeFileAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// enqueueNotice adds one notice to the project's queue. IDs sort by time.
func enqueueNotice(project, kind, text string, now time.Time, jobs ...int) error {
	dir := noticesDir(project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	n := Notice{
		ID:      fmt.Sprintf("%020d-%d-%06d", now.UnixNano(), os.Getpid(), noticeSeq.Add(1)),
		Kind:    kind,
		Level:   noticeLevel(kind),
		Text:    text,
		Created: now.UTC(),
		Jobs:    jobs,
	}
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, n.ID+".json"), b)
}

// noticeFiles are the queued notice files, oldest first; with typing also the
// claims a keeper left when it stopped while it typed them.
func noticeFiles(project string, typing bool) []string {
	entries, err := os.ReadDir(noticesDir(project))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".json") || (typing && strings.HasSuffix(name, ".typing")) {
			out = append(out, filepath.Join(noticesDir(project), name))
		}
	}
	sort.Strings(out)
	return out
}

func readNotice(path string) (Notice, bool) {
	var n Notice
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &n) != nil {
		return n, false
	}
	return n, true
}

func pendingNotices(project string) []Notice {
	var out []Notice
	for _, p := range noticeFiles(project, true) {
		if n, ok := readNotice(p); ok {
			out = append(out, n)
		}
	}
	return out
}

// noticeMarker tells the extension in Pane that this queue is its own.
type noticeMarker struct {
	Pane   string `json:"pane"`
	QuietS int    `json:"quiet_s"`
}

// noticeConsumer is the heartbeat the extension writes.
type noticeConsumer struct {
	Pane string `json:"pane"`
	At   int64  `json:"at"` // unix milliseconds
}

// consumerState reports whether the extension in pane ever wrote a heartbeat
// (seen) and whether it did so within noticeStale of now (fresh), with its age.
func consumerState(project, pane string, now time.Time) (seen, fresh bool, age time.Duration) {
	b, err := os.ReadFile(filepath.Join(noticesDir(project), noticeConsumerFile))
	var c noticeConsumer
	if err != nil || json.Unmarshal(b, &c) != nil || pane == "" || c.Pane != pane {
		return false, false, 0
	}
	age = now.Sub(time.UnixMilli(c.At))
	return true, age <= noticeStale, age
}

// ompQueen is the queen bee when notices for her can be queued.
func ompQueen(cfg *Config, st *State) *Bee {
	q := st.Bees["queen"]
	if cfg == nil || cfg.NoticeMode() != noticeQueue || q == nil || (q.Harness != "" && q.Harness != "omp") {
		return nil
	}
	return q
}

// checkNotices decides whether this pass queues the queen's notices. A queue
// the extension does not read is emptied into her chat, the way notices went
// before, so none piles up unseen.
func (k *tick) checkNotices() {
	project := k.st.Project
	if !isDir(projectDir(project)) {
		return // no state on disk: nothing to queue into
	}
	marker := filepath.Join(noticesDir(project), noticeMarkerFile)
	q := ompQueen(k.cfg, k.st)
	live := false
	if q == nil {
		_ = os.Remove(marker) // the extension stops reading
	} else {
		k.writeNoticeMarker(marker, q.Pane)
		seen, fresh, _ := consumerState(project, q.Pane, k.now)
		switch {
		case fresh:
			live, k.st.NoticeStaleSince = true, time.Time{}
		case seen && k.st.NoticeLive:
			if k.st.NoticeStaleSince.IsZero() {
				k.st.NoticeStaleSince = k.now
			}
			live = k.now.Sub(k.st.NoticeStaleSince) < noticeGrace
		}
	}
	lost := k.st.NoticeLive && !live
	if live && !k.st.NoticeLive {
		k.emit(nil, "notice_channel", "the queen's notice extension is reading: notices are queued, not typed into the chat")
	}
	if lost {
		k.emit(nil, "notice_fallback", "the queen's notice extension stopped reading (or guards.notices changed): notices are typed into the chat")
		k.st.NoticeStaleSince = time.Time{}
	}
	k.st.NoticeLive, k.channel = live, live
	if live {
		k.queueHeld()
		return
	}
	k.typeQueued(lost)
}

// claimNoticePane removes the markers of other projects that name the pane of
// project's queen, so that her extension reads this queue and no older one.
// A queen who is not there claims nothing.
func claimNoticePane(h Host, project string, q *Bee) {
	if q == nil || q.Pane == "" {
		return
	}
	if _, err := h.AgentStatus(q.Agent); err != nil {
		return
	}
	entries, err := os.ReadDir(stateRoot())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == project {
			continue
		}
		path := filepath.Join(noticesDir(e.Name()), noticeMarkerFile)
		var m noticeMarker
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &m) == nil && m.Pane == q.Pane {
			_ = os.Remove(path)
		}
	}
}

func (k *tick) writeNoticeMarker(path, pane string) {
	b, err := json.Marshal(noticeMarker{pane, k.cfg.NoticeQuietS()})
	if err != nil {
		return
	}
	if old, err := os.ReadFile(path); err == nil && string(old) == string(b) {
		return
	}
	// A queen who left her pane to another hive gets no new marker there.
	if _, err := k.h.AgentStatus(k.st.Bees["queen"].Agent); err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		_ = writeFileAtomic(path, b)
	}
}

// queueHeld moves what waits in state (digest lines, prompts that could not
// be sent) into the queue.
func (k *tick) queueHeld() {
	for len(k.st.QueenDigest) > 0 {
		l := k.st.QueenDigest[0]
		if enqueueNotice(k.st.Project, l.Kind, l.Text, k.now) != nil {
			return
		}
		k.st.QueenDigest = k.st.QueenDigest[1:]
	}
	k.st.QueenDigest, k.st.QueenDigestSince = nil, time.Time{}
	for len(k.st.QueenQueue) > 0 {
		if enqueueNotice(k.st.Project, "queued", k.st.QueenQueue[0], k.now) != nil {
			return
		}
		k.st.QueenQueue = k.st.QueenQueue[1:]
	}
	k.st.QueenQueue = nil
}

// typeQueued prompts the queen with every queued notice as one message. Each
// file is renamed first, so an extension that wakes up cannot deliver it too.
func (k *tick) typeQueued(lost bool) {
	q := k.st.Bees["queen"]
	files := noticeFiles(k.st.Project, true)
	if q == nil || len(files) == 0 {
		return
	}
	if _, err := k.h.AgentStatus(q.Agent); err != nil {
		return
	}
	var lines []DigestLine
	var claimed []string
	for _, p := range files {
		c := strings.TrimSuffix(strings.TrimSuffix(p, ".json"), ".typing") + ".typing"
		if os.Rename(p, c) != nil {
			continue // the extension removed it
		}
		if n, ok := readNotice(c); ok {
			lines = append(lines, DigestLine{Kind: n.Kind, Text: n.Text})
			claimed = append(claimed, c)
		}
	}
	if len(lines) == 0 {
		return
	}
	why := "the notice extension is not reading"
	if lost {
		why = "the notice extension stopped reading"
	}
	msg := fmt.Sprintf("[hive] %s, so %d queued notice(s) are typed here (hive doctor tells why).\n%s", why, len(lines), digestMessage(lines))
	if err := k.h.AgentPrompt(q.Agent, msg); err != nil {
		for _, c := range claimed {
			_ = os.Rename(c, strings.TrimSuffix(c, ".typing")+".json")
		}
		return
	}
	k.toldQueen = true
	for _, c := range claimed {
		_ = os.Remove(c)
	}
}

// toQueen queues msg when the queen's extension reads, else prompts her.
func (k *tick) toQueen(kind, msg string) {
	if k.channel && enqueueNotice(k.st.Project, kind, msg, k.now) == nil {
		return
	}
	k.sendQueen(msg)
}

// notifyQueen is toQueen for a command outside the keeper.
func notifyQueen(h Host, cfg *Config, st *State, kind, msg string) error {
	q := st.Bees["queen"]
	if q == nil {
		return nil
	}
	if ompQueen(cfg, st) != nil {
		if _, fresh, _ := consumerState(st.Project, q.Pane, time.Now()); fresh {
			return enqueueNotice(st.Project, kind, msg, time.Now())
		}
	}
	return h.AgentPrompt(q.Agent, msg)
}

// jobQueued reports whether a notice that carries job id still waits.
func jobQueued(pending []Notice, id int) bool {
	return slices.ContainsFunc(pending, func(n Notice) bool { return slices.Contains(n.Jobs, id) })
}

// noticeStatus says in one line how notices reach the queen; ok is false when
// an extension that was reading stopped.
func noticeStatus(cfg *Config, st *State, now time.Time) (string, bool) {
	q := st.Bees["queen"]
	switch {
	case cfg.NoticeMode() != noticeQueue:
		return "off (guards.notices: prompt): notices are typed into the queen chat", true
	case q == nil:
		return "no queen in state", false
	case ompQueen(cfg, st) == nil:
		return fmt.Sprintf("queen harness is %s: notices are typed into the queen chat", q.Harness), true
	}
	seen, fresh, age := consumerState(st.Project, q.Pane, now)
	if fresh {
		return "queued: the queen's notice extension is reading", true
	}
	if seen {
		return fmt.Sprintf("NOT reading (last heartbeat %s ago): notices are typed into the queen chat", age.Round(time.Second)), false
	}
	return "not loaded in the queen session: notices are typed into the queen chat (hive skill install --to omp, then restart the queen session)", true
}

func writeInbox(w io.Writer, cfg *Config, st *State, now time.Time, asJSON bool) error {
	pending := pendingNotices(st.Project)
	if asJSON {
		if pending == nil {
			pending = []Notice{}
		}
		b, err := json.MarshalIndent(pending, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, string(b))
		return err
	}
	status, _ := noticeStatus(cfg, st, now)
	fmt.Fprintln(w, "channel:", status)
	if held := len(st.QueenDigest) + len(st.QueenQueue); held > 0 {
		fmt.Fprintf(w, "held by the keeper, not yet sent: %d\n", held)
	}
	if len(pending) == 0 {
		_, err := fmt.Fprintln(w, "no pending notices")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "AGE\tLEVEL\tKIND\tNOTICE")
	for _, n := range pending {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", now.Sub(n.Created).Round(time.Second), n.Level, n.Kind, oneLine(n.Text))
	}
	return tw.Flush()
}

func cmdInbox(args []string) error {
	c := newCommon("inbox")
	asJSON := c.fs.Bool("json", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return fmt.Errorf("usage: hive inbox [--json]")
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return err
	}
	return writeInbox(os.Stdout, cfg, st, time.Now(), *asJSON)
}
