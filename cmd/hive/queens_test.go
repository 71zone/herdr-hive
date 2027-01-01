package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHerdrQueens writes a fake herdr whose agent list holds this hive's
// queen (proj-queen), three other queens, a named bee and an unnamed agent,
// in the real shape: the harness in agent, the agent name in name.
// alpha-queen takes prompts, gone-queen left herdr and stuck-queen fails.
// Each prompt is logged to the returned file.
func fakeHerdrQueens(t *testing.T) (logFile string) {
	t.Helper()
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	logFile = filepath.Join(t.TempDir(), "prompts.log")
	list := `{"result":{"type":"agent_list","agents":[
{"agent":"omp","name":"proj-queen","agent_status":"idle","pane_id":"w1:p1","cwd":"/work/proj"},
{"agent":"omp","name":"stuck-queen","agent_status":"blocked","pane_id":"w3:p2","cwd":"/work/team/stuck"},
{"agent":"omp","name":"alpha-queen","agent_status":"working","pane_id":"w2:p5","cwd":"/work/team/alpha"},
{"agent":"omp","name":"gone-queen","agent_status":"idle","pane_id":"w4:p1","foreground_cwd":"/work/gone"},
{"agent":"omp","name":"proj-dev","agent_status":"idle","pane_id":"w1:p2","cwd":"/work/proj"},
{"agent":"omp","agent_status":"idle","pane_id":"w5:p1","cwd":"/work/other"}]}}`
	bin := writeFakeHerdr(t, `
case "$1 $2" in
  "agent list")
    cat <<'EOF'
`+list+`
EOF
    exit 0 ;;
  "agent prompt")
    echo "$3|$4" >> "`+logFile+`"
    case "$3" in
      gone-queen) echo '{"error":{"code":"agent_not_found","message":"no agent named gone-queen"}}' >&2; exit 1 ;;
      stuck-queen) echo 'socket closed' >&2; exit 1 ;;
    esac
    exit 0 ;;
esac
exit 2
`)
	t.Setenv("HERDR_BIN_PATH", bin)
	return logFile
}

func queensCfg(ignore ...string) *Config {
	return &Config{Project: "proj", Queens: Queens{Ignore: ignore}}
}

func TestOtherQueensFromHerdr(t *testing.T) {
	fakeHerdrQueens(t)
	qs, err := otherQueens(realHost{}, queensCfg("stuck-queen"), "")
	if err != nil {
		t.Fatal(err)
	}
	want := []otherQueen{
		{Name: "alpha-queen", Pane: "w2:p5", State: "working", Dir: "alpha"},
		{Name: "gone-queen", Pane: "w4:p1", State: "idle", Dir: "gone"},
	}
	if len(qs) != len(want) {
		t.Fatalf("queens = %+v, want %+v", qs, want)
	}
	for i := range want {
		if qs[i] != want[i] {
			t.Fatalf("queen %d = %+v, want %+v", i, qs[i], want[i])
		}
	}

	// The caller's own pane is skipped even under another name.
	qs, err = otherQueens(realHost{}, queensCfg(), "w2:p5")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range qs {
		if q.Name == "alpha-queen" {
			t.Fatalf("own pane listed: %+v", qs)
		}
	}

	var out bytes.Buffer
	if err := printQueens(&out, want, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "/work") {
		t.Fatalf("json shows a full path:\n%s", out.String())
	}
	var back []map[string]string
	if err := json.Unmarshal(out.Bytes(), &back); err != nil || len(back) != 2 || back[0]["cwd"] != "alpha" || back[0]["pane"] != "w2:p5" {
		t.Fatalf("json = %s (err %v)", out.String(), err)
	}
	out.Reset()
	if err := printQueens(&out, nil, true); err != nil || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("empty json = %q (err %v)", out.String(), err)
	}
}

func TestTellQueens(t *testing.T) {
	logFile := fakeHerdrQueens(t)

	var out bytes.Buffer
	if err := tellQueens(realHost{}, queensCfg(), "", "release at noon", true, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(logFile); err == nil {
		t.Fatalf("--dry-run prompted:\n%s", readFile(t, logFile))
	}
	for _, q := range []string{"alpha-queen", "gone-queen", "stuck-queen"} {
		if !strings.Contains(out.String(), q+": would prompt") {
			t.Fatalf("dry run misses %s:\n%s", q, out.String())
		}
	}
	if strings.Contains(out.String(), "proj-queen") || strings.Contains(out.String(), "proj-dev") {
		t.Fatalf("dry run lists this hive's agents:\n%s", out.String())
	}

	out.Reset()
	err := tellQueens(realHost{}, queensCfg(), "", "release at noon", false, &out)
	if err == nil || !strings.Contains(err.Error(), "1 of 3 queens") {
		t.Fatalf("err = %v, want 1 of 3 queens not prompted", err)
	}
	got := out.String()
	for _, line := range []string{"alpha-queen: prompted\n", "gone-queen: not found\n", "stuck-queen: error: "} {
		if !strings.Contains(got, line) {
			t.Fatalf("output misses %q:\n%s", line, got)
		}
	}
	prompts := readFile(t, logFile)
	if !strings.Contains(prompts, "alpha-queen|release at noon") || strings.Contains(prompts, "proj-queen") {
		t.Fatalf("prompts:\n%s", prompts)
	}

	// Ignored queens get nothing; with every queen ignored nothing is sent.
	_ = os.Remove(logFile)
	out.Reset()
	if err := tellQueens(realHost{}, queensCfg("alpha-queen", "gone-queen", "stuck-queen"), "", "hi", false, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "no other queens in herdr" {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := os.Stat(logFile); err == nil {
		t.Fatalf("ignored queens prompted:\n%s", readFile(t, logFile))
	}
}

func TestQueensIgnoreConfig(t *testing.T) {
	const base = "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\n"
	cases := []struct{ name, body, want string }{
		{"ok", base + "queens:\n  ignore: [other-queen]\n", ""},
		{"not a queen", base + "queens:\n  ignore: [other-dev]\n", "not a queen name"},
		{"bare suffix", base + "queens:\n  ignore: [-queen]\n", "not a queen name"},
		{"twice", base + "queens:\n  ignore: [a-queen, a-queen]\n", "listed twice"},
		{"unknown key", base + "queens:\n  skip: [a-queen]\n", "not found"},
	}
	for _, c := range cases {
		_, err := load(t, c.body)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error %v, want containing %q", c.name, err, c.want)
		}
	}
}

// TestOtherQueensRealAgentListShape feeds otherQueens records with every key
// a real `herdr agent list` returns. agent holds the harness (omp) for every
// record, so only the name field can tell the queens apart.
func TestOtherQueensRealAgentListShape(t *testing.T) {
	rec := func(name, pane string) string {
		named := ""
		if name != "" {
			named = `"name":"` + name + `",`
		}
		return `{"agent":"omp",` +
			`"agent_session":{"agent":"omp","kind":"path","source":"herdr:omp","value":"/sessions/s.jsonl"},` +
			`"agent_status":"idle","completion_seq":12,"cwd":"/work/` + pane + `","focused":false,` +
			`"foreground_cwd":"/work/` + pane + `","interactive_ready":true,` + named +
			`"pane_id":"` + pane + `","revision":7,"screen_detection_skipped":true,"state_change_seq":12,` +
			`"tab_id":"t1","terminal_id":"term_1","terminal_title":"omp","terminal_title_stripped":"omp","workspace_id":"w1"}`
	}
	list := `{"result":{"type":"agent_list","agents":[` +
		rec("proj-queen", "w1:p1") + "," + rec("beta-queen", "w2:p1") + "," +
		rec("beta-dev", "w2:p2") + "," + rec("", "w3:p1") + `]}}`
	t.Setenv("HERDR_BIN_PATH", writeFakeHerdr(t, `
case "$1 $2" in
  "agent list")
    cat <<'EOF2'
`+list+`
EOF2
    exit 0 ;;
esac
exit 2
`))
	qs, err := otherQueens(realHost{}, queensCfg(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := []otherQueen{{Name: "beta-queen", Pane: "w2:p1", State: "idle", Dir: "w2:p1"}}
	if len(qs) != 1 || qs[0] != want[0] {
		t.Fatalf("queens = %+v, want %+v", qs, want)
	}
}
