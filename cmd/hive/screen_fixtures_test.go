package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScreenFixturesQuotaDetector(t *testing.T) {
	cfg := &Config{}
	cases := []struct {
		rel     string
		harness string
		hit     bool
		resets  string
	}{
		{"agy/idle.txt", "agy", false, ""},
		{"omp/idle.txt", "omp", false, ""},
		{"agy/quota.txt", "agy", true, "94h29m7s"},
		{"omp/quota.txt", "omp", true, "3h"},
	}
	for _, tc := range cases {
		b, err := os.ReadFile(filepath.Join("eval", "screens", tc.rel))
		if err != nil {
			t.Fatalf("read fixture %s: %v", tc.rel, err)
		}
		text := string(b)
		if strings.Contains(text, "/Users/") {
			t.Errorf("fixture %s contains unsanitized /Users/ path", tc.rel)
		}
		hit, resets := cfg.QuotaHit(tc.harness, text)
		if hit != tc.hit || resets != tc.resets {
			t.Errorf("%s (%s): QuotaHit = (%v, %q), want (%v, %q)", tc.rel, tc.harness, hit, resets, tc.hit, tc.resets)
		}
	}
}

func TestSanitizeScreen(t *testing.T) {
	in := "Read /Users/alice/Projects/app/main.go\nAlso /home/bob/work and /custom/home/dir/x\nContact: alice@example.com"
	got := sanitizeScreen(in, "/custom/home/dir")
	if strings.Contains(got, "/Users/") || strings.Contains(got, "alice") || strings.Contains(got, "/home/bob") || strings.Contains(got, "/custom/home/dir") || strings.Contains(got, "example.com") {
		t.Fatalf("sanitizeScreen left sensitive data: %q", got)
	}
	if !strings.Contains(got, "/home/user/Projects/app/main.go") {
		t.Fatalf("expected /home/user path, got %q", got)
	}
	if !strings.Contains(got, "<email>") {
		t.Fatalf("expected <email>, got %q", got)
	}
}

func TestCaptureScreenRefusesQueen(t *testing.T) {
	f := newFake()
	cfg := &Config{Project: "demo", Repo: t.TempDir()}
	st := &State{
		Project: "demo",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "demo-queen", Harness: "agy", Pane: "pane-q"},
			"dev":   {Bee: "dev", Agent: "demo-dev", Harness: "omp", Pane: "pane-q"},
			"bk":    {Bee: "bk", Agent: "demo-bk", Harness: "omp"},
		},
	}

	if _, err := captureScreen(f, cfg, st, "pane-q", "queen", "idle", 40); err == nil {
		t.Fatal("expected error when capturing queen by name")
	}
	if _, err := captureScreen(f, cfg, st, "pane-q", "dev", "idle", 40); err == nil {
		t.Fatal("expected error when bee pane matches HERDR_PANE_ID")
	}
	if _, err := captureScreen(f, cfg, st, "", "dev", "idle", 40); err == nil {
		t.Fatal("expected error when bee pane matches queen's pane in state")
	}
	f.infos = map[string]*agentInfo{"demo-bk": {PaneID: "pane-q"}}
	if _, err := captureScreen(f, cfg, st, "pane-q", "bk", "idle", 40); err == nil {
		t.Fatal("expected error when AgentInfo pane matches HERDR_PANE_ID")
	}
}

func TestCaptureScreenWritesSanitizedFixture(t *testing.T) {
	f := newFake()
	f.status["demo-dev"] = "idle"
	f.screens = map[string]string{"demo-dev": "Read /Users/alice/repo/a.go\nauthor: alice@example.com\n❯"}
	repo := t.TempDir()
	cfg := &Config{Project: "demo", Repo: repo}
	st := &State{
		Project: "demo",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "demo-queen", Harness: "agy", Pane: "pane-q"},
			"dev":   {Bee: "dev", Agent: "demo-dev", Harness: "omp", Pane: "pane-dev"},
		},
	}

	outPath, err := captureScreen(f, cfg, st, "pane-q", "dev", "", 40)
	if err != nil {
		t.Fatalf("captureScreen: %v", err)
	}
	wantPath := filepath.Join(repo, "cmd", "hive", "eval", "screens", "omp", "idle.txt")
	if outPath != wantPath {
		t.Fatalf("outPath = %q, want %q", outPath, wantPath)
	}
	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read captured file: %v", err)
	}
	got := string(b)
	if strings.Contains(got, "/Users/") || strings.Contains(got, "alice@example.com") {
		t.Fatalf("captured file not sanitized: %q", got)
	}
	if !strings.Contains(got, "/home/user/repo/a.go") || !strings.Contains(got, "<email>") {
		t.Fatalf("unexpected captured content: %q", got)
	}
}
