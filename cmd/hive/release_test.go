package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeResp struct {
	out string
	err error
}

// fakeRelease is a scripted git and gh: each key ("git ARGS", "gh ARGS")
// answers from its queue (the last answer repeats); an unknown key succeeds
// with no output. The clock moves only when Sleep is called.
type fakeRelease struct {
	t         time.Time
	calls     []string
	resp      map[string][]fakeResp
	runs      []string
	runErr    map[string]error
	restarted int
}

func (f *fakeRelease) on(key string, rs ...fakeResp) { f.resp[key] = rs }

func (f *fakeRelease) do(key string) (string, error) {
	f.calls = append(f.calls, key)
	q, ok := f.resp[key]
	if !ok || len(q) == 0 {
		return "", nil
	}
	if len(q) > 1 {
		f.resp[key] = q[1:]
	}
	return q[0].out, q[0].err
}

func (f *fakeRelease) Git(_ string, args ...string) (string, error) {
	return f.do("git " + strings.Join(args, " "))
}

func (f *fakeRelease) GH(_ string, args ...string) (string, error) {
	return f.do("gh " + strings.Join(args, " "))
}

func (f *fakeRelease) Run(_ string, out io.Writer, argv ...string) error {
	k := strings.Join(argv, " ")
	f.runs = append(f.runs, k)
	f.calls = append(f.calls, "run "+k)
	return f.runErr[k]
}

func (f *fakeRelease) RestartKeeper(io.Writer) error {
	f.restarted++
	f.calls = append(f.calls, "restart keeper")
	return nil
}

func (f *fakeRelease) Sleep(d time.Duration) { f.t = f.t.Add(d) }
func (f *fakeRelease) Now() time.Time        { return f.t }

const (
	shaA    = "aaaaaaa1111111111111111111111111111111111"
	shaB    = "bbbbbbb2222222222222222222222222222222222"
	shaHead = "ccccccc3333333333333333333333333333333333"
	shaMrg  = "ddddddd4444444444444444444444444444444444"
	runList = "--event push --json databaseId,workflowName,status,conclusion,url"
	prView  = "gh pr view 41 --json number,title,state,headRefName,url,mergeCommit"
)

// newReleaseFake scripts a clean main, two picks (B's subject is not
// conventional), green CI, a release PR #41 for 0.13.0 and its assets.
func newReleaseFake() *fakeRelease {
	f := &fakeRelease{t: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), resp: map[string][]fakeResp{}, runErr: map[string]error{}}
	f.on("git rev-parse --abbrev-ref HEAD", fakeResp{out: "main"})
	f.on("git log -1 --format=%h %s", fakeResp{out: "1234567 chore: base"})
	f.on("git rev-parse --verify --quiet aaaaaaa^{commit}", fakeResp{out: shaA})
	f.on("git rev-parse --verify --quiet bbbbbbb^{commit}", fakeResp{out: shaB})
	f.on("git log -1 --format=%s "+shaA, fakeResp{out: "feat: add widget"})
	f.on("git log -1 --format=%s "+shaB, fakeResp{out: "Fix the widget"})
	f.on("git cherry HEAD "+shaA+" "+shaA+"~1", fakeResp{out: "+ " + shaA})
	f.on("git cherry HEAD "+shaB+" "+shaB+"~1", fakeResp{out: "+ " + shaB})
	f.on("git log --format=%h %s origin/main..HEAD", fakeResp{out: "eeeeeee feat: add widget\nfffffff fix: widget"})
	f.on("git rev-parse HEAD", fakeResp{out: shaHead})
	f.on("git rev-parse --verify --quiet "+checkedRef, fakeResp{out: shaHead})
	f.on("git remote get-url origin", fakeResp{out: "git@github.com:71zone/herdr-hive.git"})
	f.on("gh run list --commit "+shaHead+" "+runList,
		fakeResp{out: `[]`},
		fakeResp{out: `[{"databaseId":1,"workflowName":"ci","status":"in_progress","conclusion":""}]`},
		fakeResp{out: `[{"databaseId":1,"workflowName":"ci","status":"completed","conclusion":"success"},{"databaseId":2,"workflowName":"release","status":"completed","conclusion":"success"}]`})
	f.on("gh pr list --state open --json number,title,headRefName,url --limit 100",
		fakeResp{out: `[{"number":7,"title":"feat: other","headRefName":"feature"}]`},
		fakeResp{out: `[{"number":41,"title":"chore(main): release 0.13.0","headRefName":"release-please--branches--main"}]`})
	open := `{"number":41,"title":"chore(main): release 0.13.0","state":"OPEN","headRefName":"release-please--branches--main","url":"https://example.com/pr/41"}`
	merged := `{"number":41,"title":"chore(main): release 0.13.0","state":"MERGED","headRefName":"release-please--branches--main","url":"https://example.com/pr/41","mergeCommit":{"oid":"` + shaMrg + `"}}`
	f.on(prView, fakeResp{out: open}, fakeResp{out: merged})
	f.on("gh run list --commit "+shaMrg+" "+runList,
		fakeResp{out: `[{"databaseId":3,"workflowName":"release","status":"completed","conclusion":"success"}]`})
	f.on("gh release view v0.13.0 --json assets,url",
		fakeResp{err: errors.New("release not found")},
		fakeResp{out: `{"assets":[{},{},{},{},{},{}],"url":"https://example.com/rel"}`})
	f.on("gh issue view 12 --json state", fakeResp{out: `{"state":"OPEN"}`})
	f.on("gh issue view 13 --json state", fakeResp{out: `{"state":"CLOSED"}`})
	return f
}

func newTestReleaser(t *testing.T, f *fakeRelease, o releaseOpts) (*releaser, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	if o.from == 0 {
		o.from = 1
	}
	var out bytes.Buffer
	return &releaser{
		ops: f, cfg: &Config{Project: "demo", Repo: dir}, o: o, dir: dir, exe: "/bin/hive",
		skills: []skillTarget{{To: "omp", Dir: filepath.Join(dir, "skills-omp")}, {To: "claude", Dir: filepath.Join(dir, "skills-claude")}},
		poll:   15 * time.Second, out: &out,
	}, &out
}

func callIndex(t *testing.T, calls []string, want string) int {
	t.Helper()
	for i, c := range calls {
		if c == want {
			return i
		}
	}
	t.Fatalf("no call %q in:\n%s", want, strings.Join(calls, "\n"))
	return -1
}

func noUnsafeCalls(t *testing.T, calls []string) {
	t.Helper()
	for _, c := range calls {
		for _, bad := range []string{"--force", "-f ", "--no-verify", "--admin", "--force-with-lease"} {
			if strings.Contains(c+" ", bad) {
				t.Errorf("unsafe call %q", c)
			}
		}
	}
}

func TestReleaseRunsAllStepsInOrder(t *testing.T) {
	f := newReleaseFake()
	r, out := newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa", "bbbbbbb"}, subjects: []string{"bbbbbbb=fix: widget"}, close: []int{12, 13}, yes: true})
	if err := os.MkdirAll(filepath.Join(r.dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, "scripts", "check.sh"), []byte("exit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.cfg.Release.Eval = true
	if err := r.run(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	order := []string{
		"git fetch origin main",
		"git merge --ff-only origin/main",
		"git cherry-pick " + shaA,
		"git cherry-pick " + shaB,
		"git commit --amend -m fix: widget",
		"run /bin/sh scripts/check.sh",
		"run /bin/hive eval",
		"git push origin main",
		"gh pr merge 41 --squash",
		"gh release view v0.13.0 --json assets,url",
		"run /bin/hive update",
		"restart keeper",
		"run /bin/hive skill install --to omp",
		"gh issue comment 12 --body Released in hive v0.13.0",
		"gh issue close 12",
	}
	last := -1
	for _, w := range order {
		i := callIndex(t, f.calls, w)
		if i < last {
			t.Errorf("%q ran out of order", w)
		}
		last = i
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "gh issue comment 13") || strings.HasPrefix(c, "gh issue close 13") {
			t.Errorf("closed issue touched again: %q", c)
		}
	}
	noUnsafeCalls(t, f.calls)
	s := out.String()
	for _, want := range []string{"[1/8] sync main", "[8/8] close issues", "picked bbbbbbb fix: widget (was \"Fix the widget\")", "release PR #41: chore(main): release 0.13.0", "v0.13.0 has 6 assets", "#13 already closed", "released v0.13.0"} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
}

func TestReleaseStopsBeforePushWithoutYes(t *testing.T) {
	f := newReleaseFake()
	r, out := newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa"}, close: []int{12}})
	r.cfg.Release.Check = new(string) // empty: no check
	err := r.run()
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v", err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "git push") || strings.HasPrefix(c, "gh ") {
			t.Fatalf("remote touched without --yes: %q", c)
		}
	}
	s := out.String()
	if !strings.Contains(s, "skip check: release.check is empty") {
		t.Errorf("no skip line:\n%s", s)
	}
	if want := "next: hive release --close 12 --yes --from 4"; !strings.Contains(s, want) {
		t.Errorf("output lacks %q:\n%s", want, s)
	}

	// release.auto: true runs on without --yes.
	f = newReleaseFake()
	r, out = newTestReleaser(t, f, releaseOpts{})
	r.cfg.Release.Auto = true
	if err := r.run(); err != nil {
		t.Fatalf("auto: %v\n%s", err, out)
	}
	callIndex(t, f.calls, "git push origin main")
}

func TestReleaseRejectsNonConventionalSubjectBeforePicking(t *testing.T) {
	f := newReleaseFake()
	r, out := newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa", "bbbbbbb"}, yes: true})
	err := r.run()
	if err == nil || !strings.Contains(err.Error(), `subject "Fix the widget" is not a conventional commit`) || !strings.Contains(err.Error(), `--subject bbbbbbb="type: text"`) {
		t.Fatalf("err = %v", err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "git cherry-pick") {
			t.Fatalf("picked before the subject check: %q", c)
		}
	}
	if want := "next: hive release --pick aaaaaaa bbbbbbb --yes --from 2"; !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

func TestReleasePickConflictAbortsAndResumeSkipsApplied(t *testing.T) {
	f := newReleaseFake()
	f.on("git cherry-pick "+shaB, fakeResp{out: "CONFLICT (content): Merge conflict in a.go\nerror: could not apply", err: errors.New("exit 1")})
	r, out := newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa", "bbbbbbb"}, subjects: []string{"bbbbbbb=fix: widget"}, from: 2})
	err := r.run()
	if err == nil || !strings.Contains(err.Error(), "cherry-pick bbbbbbb failed (aborted") {
		t.Fatalf("err = %v", err)
	}
	callIndex(t, f.calls, "git cherry-pick --abort")
	if want := "next: hive release --pick aaaaaaa bbbbbbb --subject 'bbbbbbb=fix: widget' --from 2"; !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}

	// On resume, A is already on main (git cherry marks it "-").
	f = newReleaseFake()
	f.on("git cherry HEAD "+shaA+" "+shaA+"~1", fakeResp{out: "- " + shaA})
	r, out = newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa", "bbbbbbb"}, subjects: []string{"bbbbbbb=fix: widget"}, from: 2})
	_ = r.run() // stops before push
	for _, c := range f.calls {
		if c == "git cherry-pick "+shaA {
			t.Fatal("re-picked a commit already on main")
		}
	}
	callIndex(t, f.calls, "git cherry-pick "+shaB)
	if !strings.Contains(out.String(), "already on main: aaaaaaa feat: add widget") {
		t.Errorf("no skip line:\n%s", out)
	}
}

func TestReleaseRedCIFailsWithRunURL(t *testing.T) {
	f := newReleaseFake()
	f.on("gh run list --commit "+shaHead+" "+runList,
		fakeResp{out: `[{"databaseId":1,"workflowName":"ci","status":"completed","conclusion":"failure","url":"https://example.com/run/1"}]`})
	r, out := newTestReleaser(t, f, releaseOpts{yes: true, from: 5})
	err := r.run()
	if err == nil || !strings.Contains(err.Error(), "workflow ci ended failure: https://example.com/run/1") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "next: hive release --yes --from 5") {
		t.Errorf("no next command:\n%s", out)
	}
	callIndex(t, f.calls, "git rev-parse HEAD")
	for _, c := range f.calls {
		if strings.HasPrefix(c, "git fetch") || strings.HasPrefix(c, "git push") || strings.HasPrefix(c, "gh pr") {
			t.Errorf("step outside --from 5..5 ran: %q", c)
		}
	}
}

func TestReleaseCIWaitTimesOut(t *testing.T) {
	f := newReleaseFake()
	f.on("gh run list --commit "+shaHead+" "+runList,
		fakeResp{out: `[{"databaseId":1,"workflowName":"ci","status":"in_progress","conclusion":""}]`})
	r, _ := newTestReleaser(t, f, releaseOpts{yes: true, from: 5})
	two := 2
	r.cfg.Release.TimeoutMin = &two
	start := f.t
	err := r.run()
	if err == nil || !strings.Contains(err.Error(), "not finished after 2m0s") {
		t.Fatalf("err = %v", err)
	}
	if waited := f.t.Sub(start); waited < 2*time.Minute || waited > 2*time.Minute+r.poll {
		t.Errorf("waited %s, want the 2m timeout", waited)
	}
}

func TestReleaseResumeWithMergedPR(t *testing.T) {
	f := newReleaseFake()
	f.on(prView, fakeResp{out: `{"number":41,"title":"chore(main): release 0.13.0","state":"MERGED","headRefName":"release-please--branches--main","mergeCommit":{"oid":"` + shaMrg + `"}}`})
	r, out := newTestReleaser(t, f, releaseOpts{pr: 41, yes: true, from: 6, close: []int{12}})
	if err := r.run(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "gh pr merge") || strings.HasPrefix(c, "gh pr list") {
			t.Errorf("merged PR handled again: %q", c)
		}
	}
	callIndex(t, f.calls, "gh issue comment 12 --body Released in hive v0.13.0")
}

func TestReleaseOtherRepoSkipsHiveUpdate(t *testing.T) {
	f := newReleaseFake()
	f.on("git remote get-url origin", fakeResp{out: "https://github.com/example/widgets.git"})
	f.on("gh release view --json tagName", fakeResp{out: `{"tagName":"v2.1.0"}`})
	r, out := newTestReleaser(t, f, releaseOpts{yes: true, from: 7, close: []int{12}})
	if err := r.run(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(f.runs) != 0 || f.restarted != 0 {
		t.Errorf("hive update ran for another repo: %v, restarts %d", f.runs, f.restarted)
	}
	if !strings.Contains(out.String(), "skip: widgets is not 71zone/herdr-hive") {
		t.Errorf("no skip line:\n%s", out)
	}
	callIndex(t, f.calls, "gh issue comment 12 --body Released in widgets v2.1.0")
}

func TestReleaseReinstallsInstalledSkills(t *testing.T) {
	f := newReleaseFake()
	r, out := newTestReleaser(t, f, releaseOpts{yes: true, from: 7})
	if _, err := installSkill(r.skills[1].Dir); err != nil {
		t.Fatal(err)
	}
	if err := r.run(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"/bin/hive update", "/bin/hive skill install --to claude"}; !reflect.DeepEqual(f.runs, want) {
		t.Errorf("runs = %v, want %v", f.runs, want)
	}
}

func TestReleaseDryRunChangesNothing(t *testing.T) {
	f := newReleaseFake()
	r, out := newTestReleaser(t, f, releaseOpts{picks: []string{"aaaaaaa", "bbbbbbb"}, subjects: []string{"bbbbbbb=fix: widget"}, close: []int{12}, dryRun: true})
	if err := r.run(); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		ok := strings.HasPrefix(c, "git rev-parse") || strings.HasPrefix(c, "git log") || c == "git remote get-url origin"
		if !ok {
			t.Errorf("dry run made call %q", c)
		}
	}
	s := out.String()
	for _, want := range []string{"dry run: nothing changes", "git cherry-pick bbbbbbb  Fix the widget  -> fix: widget", "skip check: no release.check and no scripts/check.sh", "stops here without --yes", `comment "Released in hive <tag>" and close #12`} {
		if !strings.Contains(s, want) {
			t.Errorf("plan lacks %q:\n%s", want, s)
		}
	}
}

func TestReleaseSyncRefusesWrongBranchAndDirtyTree(t *testing.T) {
	f := newReleaseFake()
	f.on("git rev-parse --abbrev-ref HEAD", fakeResp{out: "feature"})
	r, _ := newTestReleaser(t, f, releaseOpts{})
	if err := r.run(); err == nil || !strings.Contains(err.Error(), `on branch "feature"`) {
		t.Fatalf("err = %v", err)
	}
	f = newReleaseFake()
	f.on("git status --porcelain --untracked-files=no", fakeResp{out: " M a.go"})
	r, _ = newTestReleaser(t, f, releaseOpts{})
	if err := r.run(); err == nil || !strings.Contains(err.Error(), "uncommitted changes") {
		t.Fatalf("err = %v", err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "git fetch") {
			t.Fatal("fetched with a dirty tree")
		}
	}
}

func TestSplitMultiFlags(t *testing.T) {
	rest, vals, err := splitMultiFlags([]string{"--pick", "a", "b,c", "--yes", "--close=1,2", "--cell", "3", "--subject", "x"}, "pick", "cell", "close")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"--yes", "--subject", "x"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("rest = %v", rest)
	}
	want := map[string][]string{"pick": {"a", "b", "c"}, "close": {"1", "2"}, "cell": {"3"}}
	if !reflect.DeepEqual(vals, want) {
		t.Errorf("vals = %v", vals)
	}
	if _, _, err := splitMultiFlags([]string{"--pick", "--yes"}, "pick"); err == nil {
		t.Error("an empty --pick passed")
	}
}

func TestCellCommits(t *testing.T) {
	st := &State{Cells: []*Cell{{ID: 1, Status: CellDone, Commit: shaA}, {ID: 2, Status: CellDone},
		{ID: 3, Status: CellRunning, Commit: shaA}, {ID: 4, Status: CellBlocked, Commit: shaA}, {ID: 5, Status: CellCancelled, Commit: shaA}}}
	f := newReleaseFake()
	f.on("git rev-parse --verify --quiet "+shaA+"^{commit}", fakeResp{out: shaA})
	r, _ := newTestReleaser(t, f, releaseOpts{})
	got, err := r.cellCommits(st, []string{"1"})
	if err != nil || !reflect.DeepEqual(got, []string{shaA}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := r.cellCommits(st, []string{"2"}); err == nil || !strings.Contains(err.Error(), "has no commit") {
		t.Errorf("cell without commit: %v", err)
	}
	// Only a done cell's commit passed its checks.
	for _, id := range []string{"3", "4", "5"} {
		if got, err := r.cellCommits(st, []string{id}); err == nil || !strings.Contains(err.Error(), "not done") {
			t.Errorf("cell %s: got %v, %v", id, got, err)
		}
	}
	if _, err := r.cellCommits(st, []string{"9"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("missing cell: %v", err)
	}
}

// Issue #76: a cell of a meta-workspace records REPO:SHA; --repo REPO takes
// that commit, and a release of the root takes only the root's.
func TestReleaseCellCommitInChildRepo(t *testing.T) {
	root := ownRepo(t)
	kid := filepath.Join(root, "kid")
	initCommitted(t, kid, map[string]string{"app.txt": "kid\n"})
	rootSHA := commitFile(t, root, "root.txt", "r\n")
	first := commitFile(t, kid, "a.txt", "a\n")
	second := commitFile(t, kid, "b.txt", "b\n")

	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	cfgPath := filepath.Join(t.TempDir(), "hive.yaml")
	mustWriteFile(t, cfgPath, []byte("version: 1\nproject: p\nrepo: "+root+"\nrepos: [kid]\nqueen: {harness: omp}\n"), 0o644)
	if err := Mutate("p", cfgPath, true, func(st *State) error {
		st.Cells = []*Cell{
			{ID: 1, Status: CellDone, Commit: rootSHA + " kid:" + first + " kid:" + second},
			{ID: 2, Status: CellDone, Commit: "kid:" + first},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	plan := func(args ...string) (string, error) {
		var err error
		out := captureStdout(t, func() { err = cmdRelease(append(args, "--dry-run", "-c", cfgPath)) })
		return out, err
	}

	out, err := plan("--repo", "kid", "--cell", "1")
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Index(out, "git cherry-pick "+first), strings.Index(out, "git cherry-pick "+second)
	if a < 0 || b < a || strings.Contains(out, "git cherry-pick "+rootSHA) || !strings.Contains(out, "left out "+rootSHA) {
		t.Fatalf("plan of the child repo:\n%s", out)
	}

	out, err = plan("--cell", "1")
	if err != nil || !strings.Contains(out, "git cherry-pick "+rootSHA) || strings.Contains(out, "git cherry-pick "+first) {
		t.Fatalf("plan of the root: %v\n%s", err, out)
	}

	if _, err = plan("--cell", "2"); err == nil || !strings.Contains(err.Error(), "kid:"+first) || !strings.Contains(err.Error(), "--repo") {
		t.Fatalf("a cell with no root commit: %v", err)
	}
}

func TestReleaseConfigValidation(t *testing.T) {
	zero := 0
	c := &Config{Version: 1, Project: "demo", Repo: "/tmp/demo", Queen: BeeSpec{Harness: "omp", Permissions: "yolo"}, Combs: Combs{Root: "/tmp/combs"}}
	c.Release.TimeoutMin = &zero
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "release.timeout_min: must be >= 1") {
		t.Fatalf("err = %v", err)
	}
	if got := (&Config{}).ReleaseTimeout(); got != 30*time.Minute {
		t.Errorf("default timeout = %s", got)
	}
}

func TestTagFromTitle(t *testing.T) {
	for title, want := range map[string]string{
		"chore(main): release 0.13.0":    "v0.13.0",
		"chore: release 1.2.3-rc.1":      "v1.2.3-rc.1",
		"chore(main): release v2.0.0":    "v2.0.0",
		"chore: release widgets 0.1 now": "",
	} {
		if got := tagFromTitle(title); got != want {
			t.Errorf("tagFromTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

// releaseOffline is the real git and shell with no gh: a release stops at
// step 5, after the push.
type releaseOffline struct{ realReleaseOps }

func (releaseOffline) GH(string, ...string) (string, error) { return "", errors.New("no gh") }

// releaseCheckout is a checkout of main with an origin, whose check passes
// while state.txt says good.
func releaseCheckout(t *testing.T) (dir, origin string) {
	t.Helper()
	base := t.TempDir()
	dir, origin = filepath.Join(base, "repo"), filepath.Join(base, "origin.git")
	initCommitted(t, dir, map[string]string{"state.txt": "good\n", "scripts/check.sh": "grep -q good state.txt\n"})
	gitIn(t, base, "clone", "-q", "--bare", dir, origin)
	gitIn(t, dir, "remote", "add", "origin", origin)
	gitIn(t, dir, "fetch", "-q", "origin")
	return dir, origin
}

func releaseIn(dir string, o releaseOpts) error {
	r := &releaser{ops: releaseOffline{}, cfg: &Config{Project: "p", Repo: dir}, o: o, dir: dir, out: io.Discard}
	return r.run()
}

// Issue #102: a resume must not push a tree or a commit that no check passed.
func TestReleaseResumePushesOnlyWhatWasChecked(t *testing.T) {
	dir, origin := releaseCheckout(t)
	pushed := gitOut(t, origin, "rev-parse", "main")
	commitFile(t, dir, "state.txt", "broken\n")
	want := func(o releaseOpts, msg string) {
		t.Helper()
		if err := releaseIn(dir, o); err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("--from %d: err = %v, want %q", o.from, err, msg)
		}
		if got := gitOut(t, origin, "rev-parse", "main"); got != pushed {
			t.Fatalf("--from %d pushed %s", o.from, got)
		}
	}
	want(releaseOpts{from: 3, yes: true}, "check failed")

	// A fix that is not committed does not get the broken commit through.
	mustWriteFile(t, filepath.Join(dir, "state.txt"), []byte("good\n"), 0o644)
	want(releaseOpts{from: 3, yes: true}, "uncommitted changes")
	want(releaseOpts{from: 4, yes: true}, "uncommitted changes")
	gitIn(t, dir, "restore", "state.txt")
	gitIn(t, dir, "switch", "-q", "-c", "other", "HEAD~1")
	want(releaseOpts{from: 3, yes: true}, `on branch "other"`)
	want(releaseOpts{from: 4, yes: true}, `on branch "other"`)
	gitIn(t, dir, "switch", "-q", "main")

	// --from 4 checks a HEAD that step 3 did not pass.
	commitFile(t, dir, "state.txt", "good again\n")
	want(releaseOpts{from: 3}, "--yes is required") // step 3 passes
	commitFile(t, dir, "state.txt", "broken\n")
	want(releaseOpts{from: 4, yes: true}, "check failed")
	commitFile(t, dir, "state.txt", "good\n")
	if err := releaseIn(dir, releaseOpts{from: 4, yes: true}); err == nil || !strings.Contains(err.Error(), "no gh") {
		t.Fatalf("a checked fix: %v", err)
	}
	if got, head := gitOut(t, origin, "rev-parse", "main"), gitOut(t, dir, "rev-parse", "HEAD"); got != head {
		t.Fatalf("origin main %s, want %s", got, head)
	}
}

// Issue #102: a check that rewrites tracked files did not pass on HEAD, so
// step 3 fails and records no checked commit.
func TestReleaseCheckThatRewritesFilesFails(t *testing.T) {
	dir, _ := releaseCheckout(t)
	commitFile(t, dir, "scripts/check.sh", "echo rewritten >state.txt\n")
	if err := releaseIn(dir, releaseOpts{from: 3}); err == nil || !strings.Contains(err.Error(), "after the check") {
		t.Fatalf("err = %v", err)
	}
	if refs := gitOut(t, dir, "for-each-ref", checkedRef); refs != "" {
		t.Fatalf("recorded as checked: %s", refs)
	}
}

// Issue #102: a pick whose subject rewrite failed must not reach origin with
// its old subject.
func TestReleaseFailedSubjectRewrite(t *testing.T) {
	dir, origin := releaseCheckout(t)
	gitIn(t, dir, "switch", "-q", "-c", "feature")
	commitFile(t, dir, "new.txt", "x\n")
	gitIn(t, dir, "commit", "-q", "--amend", "-m", "Fix the widget")
	sha := gitOut(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "switch", "-q", "main")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: diverge")
	gitIn(t, dir, "push", "-q", "origin", "main")
	before := gitOut(t, dir, "rev-parse", "HEAD")
	o := releaseOpts{from: 2, yes: true, picks: []string{sha}, subjects: []string{"fix: widget"}}

	// A hook refuses the amend: the pick is undone, and the resume redoes both.
	hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
	mustWriteFile(t, hook, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	if err := releaseIn(dir, o); err == nil || !strings.Contains(err.Error(), "pick undone") {
		t.Fatalf("err = %v", err)
	}
	if head := gitOut(t, dir, "rev-parse", "HEAD"); head != before {
		t.Fatalf("pick left on main: %s", head)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}

	// A run that stopped between the pick and the amend left the old subject.
	gitIn(t, dir, "cherry-pick", sha)
	if err := releaseIn(dir, o); err == nil || !strings.Contains(err.Error(), "no commit there has the subject") {
		t.Fatalf("err = %v", err)
	}
	if got := gitOut(t, origin, "rev-parse", "main"); got != before {
		t.Fatalf("pushed %s", got)
	}
	gitIn(t, dir, "commit", "-q", "--amend", "-m", "fix: widget")
	if err := releaseIn(dir, o); err == nil || !strings.Contains(err.Error(), "no gh") {
		t.Fatalf("err = %v", err)
	}
	if got := gitOut(t, origin, "log", "-1", "--format=%s", "main"); got != "fix: widget" {
		t.Fatalf("origin main subject %q", got)
	}
}
