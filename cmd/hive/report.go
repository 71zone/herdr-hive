package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// reportWeek is the window of hive report --since last-week, its default.
const reportWeek = 7 * 24 * time.Hour

// ReportBee is one row of the report's bee table. The cell counts and the
// median come from computeStats, so they match hive stats for the same window.
type ReportBee struct {
	Bee       string   `json:"bee"`
	Done      int      `json:"done"`
	Blocked   int      `json:"blocked"`
	Cancelled int      `json:"cancelled"`
	MedianMin *float64 `json:"median_min"`
	Commits   int      `json:"commits"`
}

// ReportCommit is the commit of a cell that became done in the window.
type ReportCommit struct {
	Cell   int    `json:"cell"`
	Bee    string `json:"bee"`
	Commit string `json:"commit"`
	Title  string `json:"title"`
}

// ReportRelease is a git tag made in the window. Repo is "." for the
// project repo, else the name of a repo in repos: of hive.yaml.
type ReportRelease struct {
	Repo string    `json:"repo"`
	Tag  string    `json:"tag"`
	Date time.Time `json:"date"`
}

// ReportSignal is a file still in .hive/signals.
type ReportSignal struct {
	File string `json:"file"`
	Text string `json:"text"`
}

// ReportBlocked is a cell that is blocked now.
type ReportBlocked struct {
	Cell  int       `json:"cell"`
	Bee   string    `json:"bee"`
	Title string    `json:"title"`
	Note  string    `json:"note"`
	Since time.Time `json:"since,omitzero"`
}

// Report is what hive report prints. Paths in titles, notes and signals are
// made relative to the project (or cut to their base name), so the report
// can be posted as it is.
type Report struct {
	Since    string          `json:"since"`
	From     time.Time       `json:"from,omitzero"`
	To       time.Time       `json:"to"`
	Bees     []ReportBee     `json:"bees"`
	Overall  ReportBee       `json:"overall"`
	Commits  []ReportCommit  `json:"commits"`
	Releases []ReportRelease `json:"releases"`
	// TagsRead is false when no repo's tags could be read; the markdown
	// then leaves the releases section out.
	TagsRead bool            `json:"tags_read"`
	Signals  []ReportSignal  `json:"signals"`
	Blocked  []ReportBlocked `json:"blocked"`
}

// parseReportSince reads --since: last-week (the default, 7 days), all, Nd
// for N days, or a Go duration such as 36h.
func parseReportSince(s string) (time.Duration, string, error) {
	switch s {
	case "", "last-week":
		return reportWeek, "last-week", nil
	case "all":
		return 0, "all", nil
	}
	bad := fmt.Errorf("--since: want last-week, all, a number of days like 14d, or a duration like 36h")
	if n, ok := strings.CutSuffix(s, "d"); ok {
		days, err := strconv.Atoi(n)
		if err != nil || days < 0 {
			return 0, "", bad
		}
		return time.Duration(days) * 24 * time.Hour, s, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, "", bad
	}
	return d, s, nil
}

// reportRepo is a repo whose tags the report reads.
type reportRepo struct{ label, dir string }

// reportRepos are the project repo and the repos of repos: in hive.yaml.
func reportRepos(cfg *Config) []reportRepo {
	repos := []reportRepo{{".", cfg.Repo}}
	if subs, err := cfg.SubRepos(); err == nil {
		for _, s := range subs {
			repos = append(repos, reportRepo{s, filepath.Join(cfg.Repo, s)})
		}
	}
	if ext, err := cfg.ExtRepos(); err == nil {
		for _, name := range sortedKeys(ext) {
			repos = append(repos, reportRepo{name, ext[name].Repo})
		}
	}
	return repos
}

// buildReport assembles the report from the existing pieces: computeStats
// over events.jsonl for the counts and medians, the cells in state for
// commits and blocked cells, .hive/signals for open signals, and git tags.
func buildReport(h Host, cfg *Config, st *State, evs []Event, hiveDir string, since time.Duration, label string, now time.Time) Report {
	now = now.UTC()
	rep := Report{Since: label, To: now}
	var cutoff time.Time
	if since > 0 {
		cutoff = now.Add(-since)
		rep.From = cutoff
	}
	clean := newPathCleaner(cfg, st)

	stats := computeStats(evs, since, "", now)
	rows := map[string]*ReportBee{}
	row := func(bee string) *ReportBee {
		r, ok := rows[bee]
		if !ok {
			r = &ReportBee{Bee: bee}
			rows[bee] = r
		}
		return r
	}
	for name := range cfg.Bees {
		row(name)
	}
	for _, b := range stats.Bees {
		r := row(b.Bee)
		r.Done, r.Blocked, r.Cancelled, r.MedianMin = b.CellsDone, b.Blocked, b.Cancelled, b.MedianMin
	}
	o := stats.Overall
	rep.Overall = ReportBee{Bee: "overall", Done: o.CellsDone, Blocked: o.Blocked, Cancelled: o.Cancelled, MedianMin: o.MedianMin}

	rep.Commits = []ReportCommit{}
	for _, e := range evs {
		if e.Type != "done" || (!cutoff.IsZero() && e.Time.Before(cutoff)) {
			continue
		}
		c := st.cell(e.CellID)
		if c == nil || c.Commit == "" {
			continue
		}
		rep.Commits = append(rep.Commits, ReportCommit{Cell: c.ID, Bee: e.Bee, Commit: shortCommit(c.Commit), Title: clean.text(c.Title)})
		if e.Bee != "" {
			row(e.Bee).Commits++
		}
		rep.Overall.Commits++
	}
	for _, name := range sortedKeys(rows) {
		rep.Bees = append(rep.Bees, *rows[name])
	}
	if rep.Bees == nil {
		rep.Bees = []ReportBee{}
	}

	rep.Releases = []ReportRelease{}
	for _, r := range reportRepos(cfg) {
		out, err := h.Git(r.dir, "for-each-ref", "--format=%(refname:short)%09%(creatordate:unix)", "refs/tags")
		if err != nil {
			continue
		}
		rep.TagsRead = true
		for _, l := range strings.Split(out, "\n") {
			tag, unix, ok := strings.Cut(strings.TrimSpace(l), "\t")
			if !ok {
				continue
			}
			sec, err := strconv.ParseInt(unix, 10, 64)
			if err != nil {
				continue
			}
			at := time.Unix(sec, 0).UTC()
			if !cutoff.IsZero() && at.Before(cutoff) {
				continue
			}
			rep.Releases = append(rep.Releases, ReportRelease{Repo: r.label, Tag: tag, Date: at})
		}
	}
	sort.SliceStable(rep.Releases, func(i, j int) bool {
		a, b := rep.Releases[i], rep.Releases[j]
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		if a.Repo != b.Repo {
			return a.Repo < b.Repo
		}
		return a.Tag < b.Tag
	})

	rep.Signals = []ReportSignal{}
	sd := filepath.Join(hiveDir, "signals")
	if entries, err := os.ReadDir(sd); err == nil {
		for _, e := range entries {
			if signalFile(e) {
				rep.Signals = append(rep.Signals, ReportSignal{File: e.Name(), Text: clean.text(signalFirstLine(filepath.Join(sd, e.Name())))})
			}
		}
	}

	rep.Blocked = []ReportBlocked{}
	for _, t := range blockedCells(st) {
		rep.Blocked = append(rep.Blocked, ReportBlocked{Cell: t.ID, Bee: t.Bee, Title: clean.text(t.Title), Note: clean.text(t.Note), Since: t.BlockedSince})
	}
	return rep
}

// shortCommit cuts a commit (SHA or REPO:SHA) to a 12-character SHA.
func shortCommit(c string) string {
	repo, sha, ok := strings.Cut(c, ":")
	if !ok {
		repo, sha = "", c
	}
	if len(sha) > 12 {
		sha = sha[:12]
	}
	if repo == "" {
		return sha
	}
	return repo + ":" + sha
}

// pathCleaner keeps paths outside the project out of report text: the
// project repo becomes ".", a comb becomes comb:BEE, an external repo its
// name, and any other absolute or ~/ path is cut to …/<base name>.
type pathCleaner struct {
	roots  []string
	labels map[string]string
}

var reportAbsPath = regexp.MustCompile("(^|[\\s(`'\"=])((?:~/|/)[^\\s`'\"()<>,;]+)")

func newPathCleaner(cfg *Config, st *State) pathCleaner {
	p := pathCleaner{labels: map[string]string{}}
	add := func(dir, label string) {
		dir = strings.TrimSuffix(filepath.Clean(dir), "/")
		if dir == "" || dir == "." || dir == "/" {
			return
		}
		if _, ok := p.labels[dir]; !ok {
			p.roots = append(p.roots, dir)
		}
		p.labels[dir] = label
	}
	if ext, err := cfg.ExtRepos(); err == nil {
		for name, e := range ext {
			add(e.Repo, name)
		}
	}
	for name, w := range st.Bees {
		if w.Comb != "" {
			add(w.Comb, "comb:"+name)
		}
	}
	add(cfg.Repo, ".")
	sort.Slice(p.roots, func(i, j int) bool { return len(p.roots[i]) > len(p.roots[j]) })
	return p
}

func (p pathCleaner) text(s string) string {
	s = oneLine(s)
	for _, r := range p.roots {
		l := p.labels[r]
		if l == "." {
			s = strings.ReplaceAll(s, r+"/", "")
		} else {
			s = strings.ReplaceAll(s, r+"/", l+"/")
		}
		s = strings.ReplaceAll(s, r, l)
	}
	return reportAbsPath.ReplaceAllStringFunc(s, func(m string) string {
		sub := reportAbsPath.FindStringSubmatch(m)
		return sub[1] + "…/" + filepath.Base(sub[2])
	})
}

// writeReportMarkdown prints the report as plain markdown.
func writeReportMarkdown(w io.Writer, rep Report) {
	fmt.Fprintln(w, "# Hive report")
	fmt.Fprintln(w)
	stamp := func(t time.Time) string { return t.UTC().Format("2006-01-02 15:04 UTC") }
	if rep.From.IsZero() {
		fmt.Fprintf(w, "All history to %s.\n", stamp(rep.To))
	} else {
		fmt.Fprintf(w, "From %s to %s (%s).\n", stamp(rep.From), stamp(rep.To), rep.Since)
	}

	fmt.Fprintln(w, "\n## Bees")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Bee | Done | Blocked | Cancelled | Median (min) | Commits |")
	fmt.Fprintln(w, "|---|---:|---:|---:|---:|---:|")
	for _, b := range append(append([]ReportBee(nil), rep.Bees...), rep.Overall) {
		fmt.Fprintf(w, "| %s | %d | %d | %d | %s | %d |\n", b.Bee, b.Done, b.Blocked, b.Cancelled, fmtOptFloat(b.MedianMin), b.Commits)
	}

	section := func(title string, n int) {
		fmt.Fprintf(w, "\n## %s (%d)\n\n", title, n)
		if n == 0 {
			fmt.Fprintln(w, "None.")
		}
	}
	section("Commits", len(rep.Commits))
	for _, c := range rep.Commits {
		fmt.Fprintf(w, "- #%d %s `%s` %s\n", c.Cell, c.Bee, c.Commit, c.Title)
	}
	if rep.TagsRead {
		section("Releases", len(rep.Releases))
		for _, r := range rep.Releases {
			fmt.Fprintf(w, "- %s `%s` %s\n", r.Repo, r.Tag, r.Date.Format("2006-01-02"))
		}
	}
	section("Open signals", len(rep.Signals))
	for _, s := range rep.Signals {
		fmt.Fprintf(w, "- `%s`: %s\n", s.File, s.Text)
	}
	section("Blocked cells", len(rep.Blocked))
	for _, b := range rep.Blocked {
		fmt.Fprintf(w, "- #%d %s: %s\n", b.Cell, b.Bee, b.Title)
		if b.Note != "" {
			fmt.Fprintf(w, "  - note: %s\n", b.Note)
		}
	}
}

// cmdReport handles `hive report [--since DUR|last-week|all] [--md|--json]`.
func cmdReport(args []string) error {
	c := newCommon("report")
	sinceFlag := c.fs.String("since", "last-week", "")
	md := c.fs.Bool("md", false, "")
	jsonOut := c.fs.Bool("json", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return fmt.Errorf("usage: hive report [--since DUR|last-week|all] [--md|--json]")
	}
	if *md && *jsonOut {
		return fmt.Errorf("--md and --json: pick one")
	}
	since, label, err := parseReportSince(*sinceFlag)
	if err != nil {
		return err
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil {
		return err
	}
	evs := readEvents(filepath.Join(projectDir(cfg.Project), "events.jsonl"))
	rep := buildReport(realHost{}, cfg, st, evs, hiveDirOf(cfg.Repo), since, label, time.Now())
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	writeReportMarkdown(os.Stdout, rep)
	return nil
}
