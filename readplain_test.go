package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readScreenFixture(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("eval", "screens", rel))
	if err != nil {
		t.Fatalf("read fixture %s: %v", rel, err)
	}
	return string(b)
}

func TestPlainScreenFixtures(t *testing.T) {
	cases := []struct {
		rel        string
		want, gone []string
		empty      bool
	}{
		{rel: "omp/idle.txt", empty: true},
		{rel: "agy/idle.txt", empty: true},
		{
			rel:  "omp/ask.txt",
			want: []string{"Skipped. I made no further tool calls.", "ping?", "○ Other: type your own", "Submit"},
			gone: []string{"Sonnet", "Δ", "65K"},
		},
		{
			rel:  "agy/ask.txt",
			want: []string{"Question 1/1: ping?", "> 1. a", "3. Write-in..."},
			gone: []string{"esc to cancel", "Gemini"},
		},
		{
			rel:  "agy/working_bgtask.txt",
			want: []string{"Still waiting for go run", "go run . eval real ... running"},
			gone: []string{"? for shortcuts", "/tasks"},
		},
	}
	for _, tc := range cases {
		got := plainScreen(readScreenFixture(t, tc.rel))
		if tc.empty && got != "" {
			t.Errorf("%s: plain = %q, want nothing (prompt frame and status bar only)", tc.rel, got)
		}
		for _, r := range got {
			if isPrivateUse(r) || isBoxDrawing(r) {
				t.Errorf("%s: plain output keeps %U:\n%s", tc.rel, r, got)
				break
			}
		}
		for _, l := range strings.Split(got, "\n") {
			if s := strings.TrimSpace(l); s == "❯" || s == ">" {
				t.Errorf("%s: plain output keeps an empty prompt line:\n%s", tc.rel, got)
			}
		}
		if strings.Contains(got, "\n\n\n") || strings.HasPrefix(got, "\n") || strings.HasSuffix(got, "\n") {
			t.Errorf("%s: blank lines not collapsed or trimmed: %q", tc.rel, got)
		}
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: plain output lacks %q:\n%s", tc.rel, w, got)
			}
		}
		for _, g := range tc.gone {
			if strings.Contains(got, g) {
				t.Errorf("%s: plain output keeps %q:\n%s", tc.rel, g, got)
			}
		}
	}
}

// A ">" line with a rule above it in the middle of the conversation is a
// quote, not the prompt frame: only the bottom of the screen is cut.
func TestPlainScreenCutsOnlyTheBottomPromptFrame(t *testing.T) {
	rule := strings.Repeat("─", 40)
	screen := strings.Join([]string{
		"Here is the plan:", rule, "> quoted line", "step one", "step two", "step three", "step four",
		rule, "❯ draft reply", "", " \ue0a0 model · \uf126 branch",
	}, "\n")
	got := plainScreen(screen)
	want := "Here is the plan:\n> quoted line\nstep one\nstep two\nstep three\nstep four"
	if got != want {
		t.Fatalf("plain =\n%s\nwant\n%s", got, want)
	}
}

func TestLastMessageOmp(t *testing.T) {
	// The newest turn of the fixture is a bare ask tool call with no text, so
	// the last answer is the one before it, without the " skip" user prompt.
	got, ok := lastMessage(readScreenFixture(t, "omp/ask.txt"))
	want := "Skipped. I made no further tool calls.\nThe one ask call I made was interrupted before you answered, so there is no response to either option."
	if !ok || got != want {
		t.Fatalf("lastMessage = %q, %v; want %q", got, ok, want)
	}
	if got, ok := lastMessage(readScreenFixture(t, "omp/idle.txt")); ok {
		t.Fatalf("idle screen has no answer, got %q", got)
	}
}
