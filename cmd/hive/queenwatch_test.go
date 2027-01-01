package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Transcript fixtures in the shape of an omp session file: assistant
// messages with toolCall items (name, arguments), toolResult and user
// messages, and other line types the watch skips.

func tcall(name string, args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	return map[string]any{"type": "toolCall", "id": "c", "name": name, "arguments": args}
}

func bashCall(cmd string) map[string]any { return tcall("bash", map[string]any{"command": cmd}) }

func assistantLine(calls ...map[string]any) string {
	content := []any{map[string]any{"type": "thinking", "thinking": "hmm"}}
	for _, c := range calls {
		content = append(content, c)
	}
	return jsonLine(map[string]any{"type": "message", "message": map[string]any{"role": "assistant", "content": content}})
}

func userLine(text string) string {
	return jsonLine(map[string]any{"type": "message", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": text}}}})
}

func toolResultLine(text string) string {
	return jsonLine(map[string]any{"type": "message", "message": map[string]any{"role": "toolResult", "toolCallId": "c", "content": []any{map[string]any{"type": "text", "text": text}}}})
}

func jsonLine(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}

func reads(n int) string {
	var calls []map[string]any
	for range n {
		calls = append(calls, tcall("read", map[string]any{"path": "x.go"}))
	}
	return assistantLine(calls...)
}

type watchHive struct {
	f    *fakeHost
	cfg  *Config
	st   *State
	path string
	now  time.Time
}

func newWatchHive(t *testing.T, qw *QueenWatchConfig) *watchHive {
	t.Helper()
	path := filepath.Join(t.TempDir(), "queen.jsonl")
	mustWriteFile(t, path, []byte(jsonLine(map[string]any{"type": "session", "version": 3})), 0o644)
	f := newFake()
	f.status["p-queen"] = "working"
	f.status["p-dev"] = "idle"
	f.status["p-ops"] = "working"
	info := &agentInfo{Agent: "omp", Name: "p-queen"}
	info.AgentSession.Agent, info.AgentSession.Kind, info.AgentSession.Value = "omp", "path", path
	f.infos = map[string]*agentInfo{"p-queen": info}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp"}
	st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp"}
	st.Bees["ops"] = &Bee{Bee: "ops", Agent: "p-ops", Harness: "omp"}
	cfg := &Config{Project: "p", Guards: Guards{QueenWatch: qw}}
	w := &watchHive{f: f, cfg: cfg, st: st, path: path, now: t0}
	w.pass(t) // primes the cursor at the end of the file
	return w
}

func (w *watchHive) add(t *testing.T, lines ...string) {
	t.Helper()
	fh, err := os.OpenFile(w.path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		if _, err := fh.WriteString(l); err != nil {
			t.Fatal(err)
		}
	}
	if err := fh.Close(); err != nil {
		t.Fatal(err)
	}
}

// pass runs one keeper pass of the watch, a few seconds after the last.
func (w *watchHive) pass(t *testing.T) []Event {
	t.Helper()
	w.now = w.now.Add(3 * time.Second)
	k := &tick{h: w.f, cfg: w.cfg, st: w.st, now: w.now}
	k.checkQueenWatch()
	return k.evs
}

func (w *watchHive) streak() int { return w.st.QueenWatch.Streak }

func TestQueenWatchCountsAndResets(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  int
	}{
		{"non-cell calls count", []string{reads(2), toolResultLine("ok"), assistantLine(bashCall("go test ./..."), tcall("edit", nil))}, 4},
		{"neutral calls neither count nor reset", []string{reads(2), assistantLine(tcall("wait", nil), tcall("todo", nil), tcall("retain", nil), tcall("recall", nil), tcall("reflect", nil)), reads(1)}, 3},
		{"cell protocol call resets", []string{reads(4), assistantLine(bashCall("cd /work/repo && hive cell add fix --to dev --text do-it")), reads(1)}, 1},
		{"every protocol verb resets", []string{reads(3), assistantLine(bashCall("hive tell dev hi")), reads(1), assistantLine(bashCall("x; hive keep dev")), reads(2), assistantLine(bashCall("echo ok && hive  release --dry-run"))}, 0},
		{"other hive commands count", []string{assistantLine(bashCall("hive status"), bashCall("hive read dev --plain"), bashCall("herdr-hive cell add x"))}, 3},
		{"real user turn resets", []string{reads(7), userLine("please look at the login page"), reads(1)}, 1},
		{"automation messages do not reset", []string{reads(2), userLine("[hive] cell #3 done (dev): abc"), userLine("[issue-ping] new issue"), userLine("  [sched] tick"), reads(1)}, 3},
		{"other line types are skipped", []string{jsonLine(map[string]any{"type": "custom", "customType": "x"}), jsonLine(map[string]any{"type": "model_usage"}), reads(1), "\n"}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWatchHive(t, &QueenWatchConfig{Mode: "log"})
			w.add(t, c.lines...)
			w.pass(t)
			if w.st.QueenWatch.Off != "" || w.streak() != c.want {
				t.Fatalf("streak %d off %q, want %d", w.streak(), w.st.QueenWatch.Off, c.want)
			}
		})
	}
}

func TestQueenWatchConfiguredAutomationPrefix(t *testing.T) {
	w := newWatchHive(t, &QueenWatchConfig{Mode: "log", AutomationPrefixes: []string{"[ci-bot]"}})
	w.add(t, reads(3), userLine("[ci-bot] build green"), reads(1))
	w.pass(t)
	if w.streak() != 4 {
		t.Fatalf("a configured automation prefix reset the streak: %d", w.streak())
	}
}

// History before the watch started never counts; the cursor reads only new
// lines, keeps a half-written line for the next pass and restarts at the
// top of a truncated file.
func TestQueenWatchIncrementalCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queen.jsonl")
	mustWriteFile(t, path, []byte(reads(30)+reads(2)[:20]), 0o644) // ends mid-line
	w := newWatchHive(t, &QueenWatchConfig{Mode: "log"})
	w.path = path
	w.f.infos["p-queen"].AgentSession.Value = path
	w.now = w.now.Add(queenWatchRecheck) // the keeper asks herdr again
	w.pass(t)
	if !w.st.QueenWatch.Primed || w.streak() != 0 {
		t.Fatalf("history counted: %+v", w.st.QueenWatch)
	}
	full := reads(2)
	w.add(t, full[20:]) // the rest of the half-written line: skipped
	w.add(t, reads(3))
	w.pass(t)
	if w.streak() != 3 {
		t.Fatalf("streak %d, want 3", w.streak())
	}
	half := reads(2)
	w.add(t, half[:15])
	w.pass(t)
	if w.streak() != 3 {
		t.Fatalf("a half-written line counted: %d", w.streak())
	}
	w.add(t, half[15:])
	w.pass(t)
	if w.streak() != 5 {
		t.Fatalf("streak %d after the line completed, want 5", w.streak())
	}
	before := w.st.QueenWatch.Offset
	w.pass(t)
	if w.st.QueenWatch.Offset != before || w.streak() != 5 {
		t.Fatalf("an unchanged file moved the cursor: %+v", w.st.QueenWatch)
	}
	mustWriteFile(t, path, []byte(reads(1)), 0o644) // truncated and rewritten
	w.pass(t)
	if w.streak() != 1 || w.st.QueenWatch.Offset != int64(len(reads(1))) {
		t.Fatalf("truncation did not reset the cursor: %+v", w.st.QueenWatch)
	}
}

// A long transcript is read at most queenWatchReadCap bytes per pass.
func TestQueenWatchReadCap(t *testing.T) {
	w := newWatchHive(t, &QueenWatchConfig{Mode: "log", WarmAfter: new(0), BurntAfter: new(0)})
	big := assistantLine(tcall("read", map[string]any{"path": strings.Repeat("p", 200<<10)}))
	n := queenWatchReadCap/len(big) + 3
	for range n {
		w.add(t, big)
	}
	w.pass(t)
	if got := w.streak(); got == 0 || got >= n {
		t.Fatalf("first pass read %d of %d lines", got, n)
	}
	w.pass(t)
	if w.streak() != n {
		t.Fatalf("second pass: streak %d, want %d", w.streak(), n)
	}
}

func TestQueenWatchWarmOncePerStreak(t *testing.T) {
	w := newWatchHive(t, nil)
	w.add(t, reads(5))
	if evs := w.pass(t); len(evs) != 0 || len(w.f.prompts) != 0 {
		t.Fatalf("warm before the 6th call: %+v %+v", evs, w.f.prompts)
	}
	w.add(t, reads(1))
	evs := w.pass(t)
	got := w.f.promptsTo("p-queen")
	if len(got) != 1 || len(evs) != 1 || evs[0].Type != "queen_watch" {
		t.Fatalf("prompts %q events %+v", got, evs)
	}
	for _, want := range []string{"[hive] queen watch (warm): you made 6 tool calls in a row without a cell", "hive cell add", "--kind KIND", "--to BEE", "Idle bees: dev."} {
		if !strings.Contains(got[0], want) {
			t.Errorf("warm message misses %q: %s", want, got[0])
		}
	}
	if len(w.f.sentKeys) != 0 {
		t.Fatalf("warm interrupted the queen: %v", w.f.sentKeys)
	}
	w.add(t, reads(5))
	w.pass(t)
	if len(w.f.prompts) != 1 {
		t.Fatalf("second warm in one streak: %q", w.f.promptsTo("p-queen"))
	}
	// A cell call re-arms the level, but the next warm waits 5 minutes.
	w.add(t, assistantLine(bashCall("hive cell add a --to dev")), reads(6))
	w.pass(t)
	if len(w.f.prompts) != 1 {
		t.Fatalf("warm inside the 5 minute gap: %q", w.f.promptsTo("p-queen"))
	}
	w.now = w.now.Add(queenWatchGap)
	w.pass(t)
	if got := w.f.promptsTo("p-queen"); len(got) != 2 || !strings.Contains(got[1], "(warm): you made 6 tool calls") {
		t.Fatalf("no warm after the gap: %q", got)
	}
}

func TestQueenWatchBurntInterruptsThenPrompts(t *testing.T) {
	w := newWatchHive(t, nil)
	var order []string
	w.f.sendKeyFn = func(name string, keys ...string) error {
		order = append(order, "keys "+name+" "+strings.Join(keys, ","))
		return nil
	}
	w.f.promptFn = func(name, text string) error {
		order = append(order, "prompt "+name)
		return nil
	}
	w.add(t, reads(21), toolResultLine("ok"))
	evs := w.pass(t)
	if fmt.Sprint(order) != "[keys p-queen Escape prompt p-queen]" {
		t.Fatalf("order %v", order)
	}
	got := w.f.promptsTo("p-queen")
	if len(got) != 1 || !strings.Contains(got[0], "(burnt): you made 21 tool calls in a row without a cell, so you are overworking. The keeper interrupted you: stop now") {
		t.Fatalf("burnt message %q (a warm must not go with it)", got)
	}
	if len(evs) != 1 || !strings.Contains(evs[0].Msg, "interrupted with Escape") {
		t.Fatalf("events %+v", evs)
	}
	w.add(t, reads(30))
	w.pass(t)
	if len(w.f.prompts) != 1 || len(order) != 2 {
		t.Fatalf("second burnt in one streak: %v", order)
	}
	// A real user turn re-arms both levels.
	w.now = w.now.Add(queenWatchGap)
	w.add(t, userLine("ok, go on"), reads(6))
	w.pass(t)
	w.add(t, reads(15))
	w.pass(t)
	got = w.f.promptsTo("p-queen")
	if len(got) != 3 || !strings.Contains(got[1], "(warm)") || !strings.Contains(got[2], "(burnt)") {
		t.Fatalf("after a user turn: %q", got)
	}
}

func TestQueenWatchBurntNotifyAndLogModes(t *testing.T) {
	w := newWatchHive(t, &QueenWatchConfig{BurntAction: "notify"})
	w.add(t, reads(21), toolResultLine("ok"))
	w.pass(t)
	got := w.f.promptsTo("p-queen")
	if len(w.f.sentKeys) != 0 || len(got) != 1 || !strings.Contains(got[0], "overworking. Stop now") {
		t.Fatalf("notify: keys %v prompts %q", w.f.sentKeys, got)
	}

	w = newWatchHive(t, &QueenWatchConfig{Mode: "log"})
	w.add(t, reads(21))
	evs := w.pass(t)
	if len(w.f.sentKeys) != 0 || len(w.f.prompts) != 0 || len(evs) != 1 || !strings.Contains(evs[0].Msg, "burnt: the queen made 21 tool calls in a row without a cell (mode log: not sent)") {
		t.Fatalf("log: keys %v prompts %v events %+v", w.f.sentKeys, w.f.prompts, evs)
	}

	w = newWatchHive(t, &QueenWatchConfig{Mode: "off"})
	w.add(t, reads(21))
	if evs := w.pass(t); len(evs) != 0 || len(w.f.prompts) != 0 || w.st.QueenWatch != nil {
		t.Fatalf("off: events %+v state %+v", evs, w.st.QueenWatch)
	}
}

// Issue 88: Escape would kill a command the queen runs (a deploy), so a
// burnt queen with a tool call without a result is warned but not
// interrupted.
func TestQueenWatchBurntSparesRunningCommand(t *testing.T) {
	w := newWatchHive(t, nil)
	w.add(t, reads(20), toolResultLine("ok"), assistantLine(bashCall("./deploy.sh")))
	evs := w.pass(t)
	got := w.f.promptsTo("p-queen")
	if len(w.f.sentKeys) != 0 || len(got) != 1 || !strings.Contains(got[0], "overworking. Let your running command finish, then stop and delegate") {
		t.Fatalf("keys %v prompts %q", w.f.sentKeys, got)
	}
	if len(evs) != 1 || !strings.Contains(evs[0].Msg, "not interrupted: a tool call is running") {
		t.Fatalf("events %+v", evs)
	}
}

// The warm reminder starts no turn of its own; the burnt warning does.
func TestQueenWatchNoticeLevels(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	w := newWatchHive(t, nil)
	for _, c := range []struct {
		calls int
		level string
	}{{6, levelRoutine}, {15, levelUrgent}} {
		w.add(t, reads(c.calls), toolResultLine("ok"))
		w.now = w.now.Add(time.Second)
		k := &tick{h: w.f, cfg: w.cfg, st: w.st, now: w.now, channel: true}
		k.checkQueenWatch()
		got := pendingNotices(w.st.Project)
		if len(got) == 0 || got[len(got)-1].Level != c.level {
			t.Fatalf("after %d more calls: %+v, want %s", c.calls, got, c.level)
		}
	}
}

// The warning goes in the pass the level is reached: no digest window, no
// idle hold for a working queen.
func TestQueenWatchBypassesDigest(t *testing.T) {
	w := newWatchHive(t, nil)
	w.cfg.Guards.DigestS = new(60)
	w.add(t, reads(6))
	k := &tick{h: w.f, cfg: w.cfg, st: w.st, now: w.now.Add(time.Second)}
	k.tellQueen("done", "[hive] cell #1 done (dev): abc")
	k.flushDigest()
	k.checkQueenWatch()
	if got := w.f.promptsTo("p-queen"); len(got) != 1 || !strings.Contains(got[0], "(warm)") || len(w.st.QueenDigest) != 1 {
		t.Fatalf("prompts %q digest %+v", got, w.st.QueenDigest)
	}
}

// Nothing the queen typed or ran leaves the keeper.
func TestQueenWatchLeaksNoTranscriptText(t *testing.T) {
	w := newWatchHive(t, nil)
	w.add(t, assistantLine(bashCall("cat /secret/path/LEAKME-cmd")), userLine("LEAKME-user"), reads(25))
	evs := w.pass(t)
	b, _ := json.Marshal(evs)
	all := string(b) + fmt.Sprint(w.f.prompts) + queenWatchStatus(w.cfg, w.st)
	if strings.Contains(all, "LEAKME") || strings.Contains(all, "secret") || strings.Contains(all, w.path) {
		t.Fatalf("transcript text left the keeper: %s", all)
	}
}

func TestQueenWatchDisablesSilently(t *testing.T) {
	w := newWatchHive(t, nil)
	w.add(t, reads(2), "not json\n", reads(10))
	if evs := w.pass(t); len(evs) != 0 || len(w.f.prompts) != 0 {
		t.Fatalf("events %+v prompts %v", evs, w.f.prompts)
	}
	if got := queenWatchStatus(w.cfg, w.st); got != "off (the queen transcript has a line of unknown shape)" {
		t.Fatalf("doctor status %q", got)
	}
	// The shape error holds for this transcript; a new session path re-arms.
	w.now = w.now.Add(queenWatchRecheck)
	w.add(t, reads(10))
	w.pass(t)
	if w.st.QueenWatch.Off != queenWatchOffShape || len(w.f.prompts) != 0 {
		t.Fatalf("watch came back on the same transcript: %+v", w.st.QueenWatch)
	}
	next := filepath.Join(filepath.Dir(w.path), "next.jsonl")
	mustWriteFile(t, next, nil, 0o644)
	w.f.infos["p-queen"].AgentSession.Value = next
	w.now = w.now.Add(queenWatchRecheck)
	w.pass(t)
	if w.st.QueenWatch.Off != "" || !w.st.QueenWatch.Primed {
		t.Fatalf("new transcript not watched: %+v", w.st.QueenWatch)
	}

	for _, c := range []struct{ name, line string }{
		{"no type", `{"message":{"role":"assistant"}}` + "\n"},
		{"no role", `{"type":"message","message":{}}` + "\n"},
		{"toolCall without name", `{"type":"message","message":{"role":"assistant","content":[{"type":"toolCall"}]}}` + "\n"},
		{"assistant content of an odd type", `{"type":"message","message":{"role":"assistant","content":7}}` + "\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWatchHive(t, nil)
			w.add(t, c.line)
			w.pass(t)
			if w.st.QueenWatch.Off != queenWatchOffShape {
				t.Fatalf("off %q", w.st.QueenWatch.Off)
			}
		})
	}

	w = newWatchHive(t, nil)
	if err := os.Remove(w.path); err != nil {
		t.Fatal(err)
	}
	w.pass(t)
	if got := queenWatchStatus(w.cfg, w.st); got != "off (the queen transcript is missing or unreadable)" || len(w.f.prompts) != 0 {
		t.Fatalf("missing file: %q", got)
	}
	mustWriteFile(t, w.path, nil, 0o644)
	w.now = w.now.Add(queenWatchRecheck)
	w.pass(t)
	if w.st.QueenWatch.Off != "" {
		t.Fatalf("watch not retried once the file is back: %+v", w.st.QueenWatch)
	}
}

func TestQueenWatchOnlyOmpQueens(t *testing.T) {
	w := newWatchHive(t, nil)
	w.st.QueenWatch = nil
	w.st.Bees["queen"].Harness = "agy"
	w.add(t, reads(30))
	w.pass(t)
	if w.st.QueenWatch != nil || len(w.f.prompts) != 0 {
		t.Fatalf("agy queen watched: %+v", w.st.QueenWatch)
	}
	if got := queenWatchStatus(w.cfg, w.st); got != "off (queen harness is agy; the watch reads omp transcripts only)" {
		t.Fatalf("doctor status %q", got)
	}

	w = newWatchHive(t, nil)
	w.f.infos["p-queen"].AgentSession.Agent = "agy"
	w.now = w.now.Add(queenWatchRecheck)
	w.pass(t)
	if !strings.HasPrefix(w.st.QueenWatch.Off, "queen harness is agy") {
		t.Fatalf("herdr session of another harness: %+v", w.st.QueenWatch)
	}
	w = newWatchHive(t, nil)
	w.f.infos["p-queen"].AgentSession.Value = ""
	w.now = w.now.Add(queenWatchRecheck)
	w.pass(t)
	if w.st.QueenWatch.Off != queenWatchOffNoPath {
		t.Fatalf("no path: %+v", w.st.QueenWatch)
	}
}

func TestQueenWatchStatusOn(t *testing.T) {
	w := newWatchHive(t, nil)
	w.add(t, reads(3))
	w.pass(t)
	want := "on, mode warn, warm after 5, burnt after 20 (interrupt): 3 tool calls in a row without a cell"
	if got := queenWatchStatus(w.cfg, w.st); got != want {
		t.Fatalf("status %q, want %q", got, want)
	}
	w.cfg.Guards.QueenWatch = &QueenWatchConfig{Mode: "off"}
	if got := queenWatchStatus(w.cfg, w.st); got != "off (guards.queen_watch.mode is off)" {
		t.Fatalf("status %q", got)
	}
}

func TestQueenWatchConfigValidation(t *testing.T) {
	_, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nguards:\n  queen_watch: {warm_after: -1, burnt_after: -2, mode: loud, burnt_action: kill, automation_prefixes: [\" \"]}\n")
	for _, want := range []string{
		"guards.queen_watch.warm_after: must be >= 0",
		"guards.queen_watch.burnt_after: must be >= 0",
		"guards.queen_watch.mode: must be one of [warn log off]",
		"guards.queen_watch.burnt_action: must be one of [interrupt notify]",
		"guards.queen_watch.automation_prefixes[0]: must not be empty",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v misses %q", err, want)
		}
	}
	cfg, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\nguards:\n  queen_watch: {warm_after: 3, burnt_after: 9, mode: log, burnt_action: notify}\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QueenWarmAfter() != 3 || cfg.QueenBurntAfter() != 9 || cfg.QueenWatchMode() != "log" || cfg.QueenBurntAction() != "notify" {
		t.Fatalf("config %+v", cfg.Guards.QueenWatch)
	}
}

// Escape goes only to a working queen: one that ended her turn gets the
// warning, without it typing into her composer or claiming an interrupt.
func TestQueenWatchBurntLeavesIdleQueenAlone(t *testing.T) {
	w := newWatchHive(t, nil)
	w.f.status["p-queen"] = "idle"
	w.add(t, reads(21), toolResultLine("ok"))
	evs := w.pass(t)
	got := w.f.promptsTo("p-queen")
	if len(w.f.sentKeys) != 0 || len(got) != 1 || !strings.Contains(got[0], "overworking. Stop now") {
		t.Fatalf("keys %v prompts %q", w.f.sentKeys, got)
	}
	if len(evs) != 1 || !strings.Contains(evs[0].Msg, "not interrupted: bee queen is idle") {
		t.Fatalf("events %+v", evs)
	}
}
