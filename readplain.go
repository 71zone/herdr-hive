package main

import (
	"regexp"
	"strings"
	"unicode"
)

// hive read --plain and --last-message: turn a raw bee screen into the text
// of the conversation.

// screenLine is one line of a screen after plainScreenLines read it.
type screenLine struct {
	text    string
	turnEnd bool // an omp time/token line: it closes each answer of the bee
}

// ompTurnStat matches the line omp prints under each answer, e.g.
// "2026-12-08 15:41:16  Δ 1.4s  <glyph> 226 ...".
var ompTurnStat = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\s+Δ `)

func isPrivateUse(r rune) bool {
	return unicode.In(r, unicode.Co)
}

func isBoxDrawing(r rune) bool { return r >= 0x2500 && r <= 0x257F }

// isSeparator reports a line drawn mostly with box-drawing characters: a
// rule between screen regions or the top or bottom edge of a frame.
func isSeparator(s string) bool {
	box, other := 0, 0
	for _, r := range s {
		switch {
		case isBoxDrawing(r):
			box++
		case !unicode.IsSpace(r):
			other++
		}
	}
	return box >= 3 && box >= other
}

// isPromptLine reports the input line of a harness: "❯" (omp) or ">" (agy).
func isPromptLine(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "❯") || t == ">" || strings.HasPrefix(t, "> ")
}

// isStatusBar reports a status bar line: agy's hint bar, or a line of
// icon-labelled fields joined by " · " (omp).
func isStatusBar(raw, text string) bool {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "? for shortcuts") || strings.HasPrefix(t, "esc to cancel") {
		return true
	}
	glyphs := 0
	for _, r := range raw {
		if isPrivateUse(r) {
			glyphs++
		}
	}
	return glyphs >= 2 && strings.Contains(text, " · ")
}

// plainScreenLines strips a raw screen to its conversation lines: no
// private-use glyphs, no separator lines or frame borders, no prompt frame
// at the bottom and no status bar. Blank runs collapse to one blank line.
func plainScreenLines(screen string) []screenLine {
	raw := strings.Split(strings.ReplaceAll(screen, "\r\n", "\n"), "\n")
	texts := make([]string, len(raw))
	for i, l := range raw {
		texts[i] = strings.TrimRightFunc(strings.Map(func(r rune) rune {
			if isPrivateUse(r) {
				return -1
			}
			return r
		}, l), unicode.IsSpace)
	}
	cut := promptFrameStart(texts)
	raw, texts = raw[:cut], texts[:cut]

	var out []screenLine
	blank := true // drops leading blank lines
	for i, t := range texts {
		trimmed := strings.TrimSpace(t)
		switch {
		case ompTurnStat.MatchString(trimmed):
			out = append(out, screenLine{turnEnd: true})
			continue
		case isSeparator(t), isStatusBar(raw[i], t):
			continue
		case trimmed == "❯" || trimmed == ">":
			continue
		}
		if strings.HasPrefix(trimmed, "│") {
			t = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "│"), "│"))
		}
		if strings.TrimSpace(t) == "" {
			if !blank {
				out = append(out, screenLine{})
			}
			blank = true
			continue
		}
		out = append(out, screenLine{text: t})
		blank = false
	}
	for len(out) > 0 && out[len(out)-1].text == "" && !out[len(out)-1].turnEnd {
		out = out[:len(out)-1]
	}
	return out
}

// promptFrameStart returns where the prompt frame at the bottom of the screen
// begins (a separator above the input line, and the status bar under it), or
// len(lines) when there is none.
func promptFrameStart(lines []string) int {
	after := 0 // non-blank lines below i
	for i := len(lines) - 1; i >= 0 && after <= 3; i-- {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if isPromptLine(lines[i]) {
			for j := i - 1; j >= 0; j-- {
				if strings.TrimSpace(lines[j]) == "" {
					continue
				}
				if isSeparator(lines[j]) {
					return j
				}
				break
			}
		}
		after++
	}
	return len(lines)
}

// plainScreen is hive read --plain. An omp time/token line becomes a blank
// line between answers.
func plainScreen(screen string) string {
	var b strings.Builder
	blank := true
	for _, l := range plainScreenLines(screen) {
		if l.turnEnd || l.text == "" {
			if !blank {
				b.WriteString("\n")
			}
			blank = true
			continue
		}
		b.WriteString(l.text + "\n")
		blank = false
	}
	return strings.TrimRight(b.String(), "\n")
}

// lastMessage is hive read --last-message for an omp screen: the text of the
// newest finished answer, i.e. the lines above the newest omp time/token line
// that has answer text, without the user prompt (omp indents it by one space)
// that opens the turn. ok is false when the screen holds no finished answer.
func lastMessage(screen string) (msg string, ok bool) {
	lines := plainScreenLines(screen)
	var ends []int
	for i, l := range lines {
		if l.turnEnd {
			ends = append(ends, i)
		}
	}
	for k := len(ends) - 1; k >= 0; k-- {
		start := 0
		if k > 0 {
			start = ends[k-1] + 1
		}
		if m := answerText(lines[start:ends[k]]); m != "" {
			return m, true
		}
	}
	return "", false
}

// answerText drops the user prompt lines that open a turn and returns the
// rest, trimmed of blank lines.
func answerText(turn []screenLine) string {
	i := 0
	for i < len(turn) && (turn[i].text == "" || isUserPromptLine(turn[i].text)) {
		i++
	}
	var keep []string
	for _, l := range turn[i:] {
		keep = append(keep, l.text)
	}
	return strings.TrimSpace(strings.Join(keep, "\n"))
}

// isUserPromptLine reports a line of the user's message in omp, which shows it
// indented by exactly one space; answer text starts at the margin.
func isUserPromptLine(s string) bool {
	return len(s) > 1 && s[0] == ' ' && s[1] != ' '
}
