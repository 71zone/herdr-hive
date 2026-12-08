package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const askScreenLines = 40

var (
	answerWaitTimeout  = 15 * time.Second
	answerPollInterval = 500 * time.Millisecond

	agyQuestionRe = regexp.MustCompile(`^Question(?:\s+\d+/\d+)?:\s*(.+)$`)
	agyOptionRe   = regexp.MustCompile(`^[>\s]*(\d+)\.\s+(.+)$`)
	ompOptionRe   = regexp.MustCompile(`^[○●•]\s+(.+)$`)
)

// Verified via real herdr probes:
// - omp: Escape moves focus to the bottom prompt ("answer the questions above..."), then typing text + Enter submits.
// - agy: pressing the "Write-in..." option number opens "Your answer:", then typing text + Enter submits.
var answerSequences = map[string]struct {
	preKeys  func(screen string) ([]string, error)
	postKeys []string
}{
	"omp": {
		preKeys:  func(string) ([]string, error) { return []string{"Escape"}, nil },
		postKeys: []string{"Enter"},
	},
	"agy": {
		preKeys: func(screen string) ([]string, error) {
			opt := findAgyWriteInOption(screen)
			if opt == "" {
				return nil, fmt.Errorf("could not locate agy Write-in option on screen")
			}
			return []string{opt}, nil
		},
		postKeys: []string{"Enter"},
	},
}

func findAgyWriteInOption(screen string) string {
	for _, line := range strings.Split(screen, "\n") {
		if m := agyOptionRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(m[2])), "write-in") {
				return m[1]
			}
		}
	}
	return ""
}

func textToSendKeys(text string) []string {
	var keys []string
	for _, r := range text {
		switch r {
		case ' ':
			keys = append(keys, "Space")
		case '\t':
			keys = append(keys, "Tab")
		case '\n', '\r':
			continue
		default:
			keys = append(keys, string(r))
		}
	}
	return keys
}

func cleanOmpAskLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "│")
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "❯")
	return strings.TrimSpace(s)
}

func parseAskScreen(harness, screen string) (question string, options []string) {
	lines := strings.Split(screen, "\n")
	switch harness {
	case "omp":
		for i, raw := range lines {
			trim := cleanOmpAskLine(raw)
			if m := ompOptionRe.FindStringSubmatch(trim); m != nil {
				opt := strings.TrimSpace(m[1])
				if !strings.HasPrefix(strings.ToLower(opt), "other:") && !strings.EqualFold(opt, "submit") {
					options = append(options, opt)
				}
				if question == "" {
					for j := i - 1; j >= 0; j-- {
						prev := cleanOmpAskLine(lines[j])
						if prev == "" || strings.HasPrefix(prev, "╭") || strings.HasPrefix(prev, "╰") || strings.HasPrefix(prev, "─") || strings.HasPrefix(prev, "?") {
							continue
						}
						question = strings.TrimLeft(prev, "? ")
						break
					}
				}
			}
		}
	case "agy":
		for _, raw := range lines {
			trim := strings.TrimSpace(raw)
			if m := agyQuestionRe.FindStringSubmatch(trim); m != nil {
				question = strings.TrimSpace(m[1])
			} else if m := agyOptionRe.FindStringSubmatch(trim); m != nil {
				opt := strings.TrimSpace(m[2])
				if !strings.HasPrefix(strings.ToLower(opt), "write-in") {
					options = append(options, opt)
				}
			}
		}
	}
	return strings.TrimSpace(question), options
}

func formatAskSummary(q *BeeQuestion) string {
	if q.Question != "" {
		if len(q.Options) > 0 {
			return fmt.Sprintf("%s (options: %s)", q.Question, strings.Join(q.Options, ", "))
		}
		return q.Question
	}
	return lastLines(q.Screen, 6)
}

func (k *tick) checkAskProxy(w *Bee, t *Cell) {
	// Pause the cell timeout clock while blocked on a question.
	if !t.AskLastTick.IsZero() && !t.Dispatched.IsZero() {
		if delta := k.now.Sub(t.AskLastTick); delta > 0 {
			t.Dispatched = t.Dispatched.Add(delta)
		}
	}
	t.AskLastTick = k.now
	if t.BlockedSince.IsZero() {
		t.BlockedSince = k.now
	}
	q := k.st.questionForBee(w.Bee)
	if q == nil {
		if k.now.Sub(t.BlockedSince) < k.cfg.AskAfter() {
			return
		}
		raw, readErr := k.h.AgentRead(w.Agent, askScreenLines)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "hive: ask proxy: read %s: %v\n", w.Agent, readErr)
		}
		home, _ := os.UserHomeDir()
		sanitized := sanitizeScreen(raw, home)
		question, options := parseAskScreen(w.Harness, sanitized)
		if k.st.NextQuestionID == 0 {
			k.st.NextQuestionID = 1
		}
		q = &BeeQuestion{
			ID:       k.st.NextQuestionID,
			Bee:      w.Bee,
			CellID:   t.ID,
			Asked:    k.now,
			Question: question,
			Options:  options,
			Screen:   sanitized,
		}
		k.st.NextQuestionID++
		k.st.Questions = append(k.st.Questions, q)
		k.emit(t, "ask_pending", formatAskSummary(q))

		qText := q.Question
		if qText == "" {
			qText = lastLines(q.Screen, 6)
		}
		if qText == "" && readErr != nil {
			qText = fmt.Sprintf("(screen read failed: %v)", readErr)
		}
		optsText := "none"
		if len(q.Options) > 0 {
			optsText = strings.Join(q.Options, ", ")
		}
		k.tellQueen(fmt.Sprintf(
			`[hive] bee %s asks (cell #%d): %s. Options: %s. Answer with hive answer %s "<text>". If you cannot decide it yourself, call hive decide, ask the human, then answer.`,
			w.Bee, t.ID, qText, optsText, w.Bee,
		))
		return
	}
	if !q.Reminded {
		if remind := k.cfg.AskRemind(); remind > 0 && k.now.Sub(q.Asked) >= remind {
			q.Reminded = true
			k.h.Notify(fmt.Sprintf("hive: bee %s is waiting for an answer", w.Bee), formatAskSummary(q))
		}
	}
}

func clearAskState(st *State, bee string, t *Cell, now time.Time) {
	if t != nil {
		t.BlockedSince = time.Time{}
		t.AskLastTick = time.Time{}
	}
	if q := st.questionForBee(bee); q != nil {
		q.Answered = true
		q.AnsweredAt = now
	}
}

func answerBee(h Host, st *State, bee, text string, decisionID int, now time.Time) error {
	w, err := beeOf(st, bee)
	if err != nil {
		return err
	}
	q := st.questionForBee(bee)
	if q == nil {
		return fmt.Errorf("bee %q has no pending question", bee)
	}
	if decisionID > 0 {
		var d *Decision
		for _, x := range st.Decisions {
			if x != nil && x.ID == decisionID {
				d = x
				break
			}
		}
		if d == nil {
			return fmt.Errorf("decision #%d not found", decisionID)
		}
		if d.Status != DecisionDecided {
			return fmt.Errorf("decision #%d is still %s (waiting for human)", decisionID, d.Status)
		}
		text = d.Chosen
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("answer text is empty")
	}
	seq, ok := answerSequences[w.Harness]
	if !ok {
		if q.Screen != "" {
			fmt.Fprintln(os.Stderr, q.Screen)
		}
		return fmt.Errorf("no verified answer key sequence for harness %q", w.Harness)
	}
	screen := q.Screen
	live, readErr := h.AgentRead(w.Agent, askScreenLines)
	if readErr != nil {
		fmt.Fprintf(os.Stderr, "hive: answer: read %s: %v\n", w.Agent, readErr)
	} else if strings.TrimSpace(live) != "" {
		screen = live
	}
	preKeys, err := seq.preKeys(screen)
	if err != nil {
		if screen != "" {
			fmt.Fprintln(os.Stderr, screen)
		}
		if readErr != nil {
			return fmt.Errorf("%w (live screen read failed: %v)", err, readErr)
		}
		return err
	}
	if len(preKeys) > 0 {
		if err := h.AgentSendKeys(w.Agent, preKeys...); err != nil {
			return err
		}
	}
	keys := append(textToSendKeys(text), seq.postKeys...)
	if err := h.AgentSendKeys(w.Agent, keys...); err != nil {
		return err
	}

	deadline := time.Now().Add(answerWaitTimeout)
	for {
		status, err := h.AgentStatus(w.Agent)
		if err != nil {
			return fmt.Errorf("bee %s status check: %w", bee, err)
		}
		if status != "blocked" {
			q.Answered = true
			q.Answer = text
			q.AnsweredAt = now
			if t := st.cell(q.CellID); t != nil {
				t.BlockedSince = time.Time{}
				t.AskLastTick = time.Time{}
				t.GraceSince = now
			}
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("bee %s stayed blocked after sending answer; question #%d left pending", bee, q.ID)
		}
		time.Sleep(answerPollInterval)
	}
}
