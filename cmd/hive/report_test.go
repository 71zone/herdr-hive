package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const reportTagArgs = "for-each-ref --format=%(refname:short)%09%(creatordate:unix) refs/tags"

func dur(m float64) *float64 { s := m * 60; return &s }

// reportFixture is a project with two bees, a child repo, a comb outside the
// project and events inside and outside the last week.
func reportFixture(t *testing.T) (*fakeHost, *Config, *State, []Event, string, time.Time) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	comb := filepath.Join(root, ".combs", "proj--dev")
	if err := os.MkdirAll(filepath.Join(repo, "app", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	hiveDir := hiveDirOf(repo)
	if _, err := signalSend(hiveDir, "dev", "need a key for the staging api\nmore", time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	cfg := &Config{Project: "p", Repo: repo, Repos: []string{"auto"}, Bees: map[string]BeeSpec{"dev": {}, "docs": {}, "idle": {}}}
	st := newState("p")
	st.Bees["dev"] = &Bee{Bee: "dev", Comb: comb, CWD: comb}
	st.Cells = []*Cell{
		{ID: 1, Bee: "dev", Title: "old cell", Status: CellDone, Commit: "1111111111111111"},
		{ID: 2, Bee: "dev", Title: "add login", Status: CellDone, Commit: "aaaaaaaaaaaaaaaaaaaa"},
		{ID: 3, Bee: "dev", Title: "add logout", Status: CellDone, Commit: "app:bbbbbbbbbbbbbbbbbbbb"},
		{ID: 4, Bee: "docs", Title: "write guide", Status: CellDone, NoCommit: true},
		{ID: 5, Bee: "docs", Title: "drop page", Status: CellCancelled},
		{ID: 6, Bee: "dev", Title: "fix " + repo + "/app/main.go", Status: CellBlocked, BlockedSince: now.Add(-time.Hour),
			Note: "dirty tree in " + comb + "/app: run make in /home/someone/tools/bin/x; see https://example.com/a/b"},
	}
	evs := []Event{
		{Time: now.Add(-10 * 24 * time.Hour), Type: "done", CellID: 1, Bee: "dev", DurationS: dur(99)},
		{Time: now.Add(-3 * 24 * time.Hour), Type: "done", CellID: 2, Bee: "dev", DurationS: dur(10)},
		{Time: now.Add(-2 * 24 * time.Hour), Type: "done", CellID: 3, Bee: "dev", DurationS: dur(30)},
		{Time: now.Add(-2 * 24 * time.Hour), Type: "done", CellID: 4, Bee: "docs", DurationS: dur(5)},
		{Time: now.Add(-24 * time.Hour), Type: "cancelled", CellID: 5, Bee: "docs"},
		{Time: now.Add(-time.Hour), Type: "blocked", CellID: 6, Bee: "dev"},
	}
	f := newFake()
	unix := func(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }
	f.dirOut[repo+"|"+reportTagArgs] = "v0.1.0\t" + unix(now.Add(-30*24*time.Hour)) + "\nv0.2.0\t" + unix(now.Add(-24*time.Hour))
	f.dirOut[filepath.Join(repo, "app")+"|"+reportTagArgs] = "app-v1.0.0\t" + unix(now.Add(-2*24*time.Hour))
	return f, cfg, st, evs, hiveDir, now
}

func TestReportCountsCommitsReleasesSignalsBlocked(t *testing.T) {
	f, cfg, st, evs, hiveDir, now := reportFixture(t)
	rep := buildReport(f, cfg, st, evs, hiveDir, reportWeek, "last-week", now)

	want := map[string]ReportBee{
		"dev":  {Bee: "dev", Done: 2, Blocked: 1, Commits: 2},
		"docs": {Bee: "docs", Done: 1, Cancelled: 1},
		"idle": {Bee: "idle"},
	}
	if len(rep.Bees) != 3 {
		t.Fatalf("bees = %+v, want dev, docs, idle", rep.Bees)
	}
	for _, b := range rep.Bees {
		w := want[b.Bee]
		if b.Done != w.Done || b.Blocked != w.Blocked || b.Cancelled != w.Cancelled || b.Commits != w.Commits {
			t.Errorf("bee %s = %+v, want %+v", b.Bee, b, w)
		}
	}
	if m := rep.Bees[0].MedianMin; m == nil || *m != 20 {
		t.Errorf("dev median = %v, want 20 (the 99 min cell is outside the week)", m)
	}
	if rep.Bees[2].MedianMin != nil {
		t.Errorf("idle median = %v, want none", *rep.Bees[2].MedianMin)
	}
	if o := rep.Overall; o.Done != 3 || o.Blocked != 1 || o.Cancelled != 1 || o.Commits != 2 {
		t.Errorf("overall = %+v", o)
	}
	if len(rep.Commits) != 2 || rep.Commits[0].Commit != "aaaaaaaaaaaa" || rep.Commits[1].Commit != "app:bbbbbbbbbbbb" {
		t.Errorf("commits = %+v", rep.Commits)
	}
	if !rep.TagsRead || len(rep.Releases) != 2 || rep.Releases[0].Tag != "app-v1.0.0" || rep.Releases[0].Repo != "app" || rep.Releases[1].Tag != "v0.2.0" || rep.Releases[1].Repo != "." {
		t.Errorf("releases = %+v (tags read %v)", rep.Releases, rep.TagsRead)
	}
	if len(rep.Signals) != 1 || rep.Signals[0].File != "20261213T080000Z-dev.md" || rep.Signals[0].Text != "need a key for the staging api" {
		t.Errorf("signals = %+v", rep.Signals)
	}
	if len(rep.Blocked) != 1 {
		t.Fatalf("blocked = %+v", rep.Blocked)
	}
	b := rep.Blocked[0]
	if b.Title != "fix app/main.go" {
		t.Errorf("blocked title = %q, want the repo path made relative", b.Title)
	}
	if want := "dirty tree in comb:dev/app: run make in …/x; see https://example.com/a/b"; b.Note != want {
		t.Errorf("blocked note = %q, want %q", b.Note, want)
	}

	var buf bytes.Buffer
	writeReportMarkdown(&buf, rep)
	out := buf.String()
	for _, s := range []string{
		"From 2026-12-07 12:00 UTC to 2026-12-14 12:00 UTC (last-week).",
		"| dev | 2 | 1 | 0 | 20.00 | 2 |",
		"| idle | 0 | 0 | 0 | - | 0 |",
		"| overall | 3 | 1 | 1 | 10.00 | 2 |",
		"## Commits (2)",
		"- #3 dev `app:bbbbbbbbbbbb` add logout",
		"## Releases (2)",
		"- . `v0.2.0` 2026-12-13",
		"## Open signals (1)",
		"## Blocked cells (1)",
		"  - note: dirty tree in comb:dev/app",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("markdown lacks %q:\n%s", s, out)
		}
	}
	for _, s := range []string{cfg.Repo, filepath.Dir(cfg.Repo), "/home/", "old cell", "v0.1.0"} {
		if strings.Contains(out, s) {
			t.Errorf("markdown holds %q:\n%s", s, out)
		}
	}
}

func TestReportAllHistoryAndUnreadableTags(t *testing.T) {
	f, cfg, st, evs, hiveDir, now := reportFixture(t)
	f.dirOut = map[string]string{}
	f.dirErr = map[string]string{
		cfg.Repo + "|" + reportTagArgs:                       "not a git repository",
		filepath.Join(cfg.Repo, "app") + "|" + reportTagArgs: "not a git repository",
	}
	rep := buildReport(f, cfg, st, evs, hiveDir, 0, "all", now)
	if rep.Overall.Done != 4 || rep.Overall.Commits != 3 || !rep.From.IsZero() {
		t.Errorf("all history: overall %+v, from %v", rep.Overall, rep.From)
	}
	if rep.TagsRead || len(rep.Releases) != 0 {
		t.Errorf("tags read %v, releases %+v; want none", rep.TagsRead, rep.Releases)
	}
	var buf bytes.Buffer
	writeReportMarkdown(&buf, rep)
	out := buf.String()
	if strings.Contains(out, "Releases") || !strings.Contains(out, "All history to 2026-12-14 12:00 UTC.") {
		t.Errorf("markdown:\n%s", out)
	}
}

func TestParseReportSince(t *testing.T) {
	for _, c := range []struct {
		in    string
		d     time.Duration
		label string
	}{
		{"", reportWeek, "last-week"},
		{"last-week", reportWeek, "last-week"},
		{"all", 0, "all"},
		{"14d", 14 * 24 * time.Hour, "14d"},
		{"36h", 36 * time.Hour, "36h"},
	} {
		d, label, err := parseReportSince(c.in)
		if err != nil || d != c.d || label != c.label {
			t.Errorf("parseReportSince(%q) = %v, %q, %v; want %v, %q", c.in, d, label, err, c.d, c.label)
		}
	}
	for _, in := range []string{"week", "-1h", "-2d", "xd", "last"} {
		if _, _, err := parseReportSince(in); err == nil {
			t.Errorf("parseReportSince(%q): want an error", in)
		}
	}
}
