package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Lines in the shape of an omp session transcript (session header,
// model_change, assistant message, model_usage of a side call), with neutral
// content.
const (
	tSession = `{"type":"session","version":3,"id":"s1","timestamp":"2026-01-01T00:00:00.000Z","cwd":"/tmp/comb"}`
	tTitle   = `{"type":"title","v":1,"title":"a cell","source":"auto","updatedAt":"2026-01-01T00:00:01.000Z","pad":"   "}`
)

func tModelChange(model string) string {
	return `{"type":"model_change","id":"m1","parentId":null,"timestamp":"2026-01-01T00:00:00.100Z","runtime":{"version":"1.0.0"},"model":"` + model + `","resolvedModelIsFallback":false}`
}

func tAssistant(provider, model string) string {
	return `{"type":"message","id":"a1","parentId":"m1","timestamp":"2026-01-01T00:00:02.000Z","message":{"role":"assistant","content":[{"type":"text","text":"ok"}],"api":"x-messages","provider":"` + provider + `","model":"` + model + `","stopReason":"stop"}}`
}

func tUsage(provider, model string) string {
	return `{"type":"model_usage","id":"u1","parentId":"a1","timestamp":"2026-01-01T00:00:03.000Z","api":"x-messages","provider":"` + provider + `","model":"` + model + `","purpose":"title","stopReason":"stop","usage":{}}`
}

func writeTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "session.jsonl")
	mustWriteFile(t, p, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	return p
}

// setSession makes herdr name path as w's omp session transcript.
func setSession(f *fakeHost, w *Bee, path string) {
	if f.infos == nil {
		f.infos = map[string]*agentInfo{}
	}
	a := &agentInfo{Agent: "omp", Name: w.Agent, TabID: w.Tab, PaneID: w.Pane}
	a.AgentSession.Agent, a.AgentSession.Kind, a.AgentSession.Value = "omp", "path", path
	f.infos[w.Agent] = a
}

func TestTranscriptModel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"model_change only", []string{tSession, tModelChange("anthropic/claude-opus-5-5"), tTitle}, "anthropic/claude-opus-5-5"},
		{"assistant after change wins", []string{tSession, tModelChange("openai-codex/gpt-6-luna"), tAssistant("anthropic", "claude-opus-5-5")}, "anthropic/claude-opus-5-5"},
		{"newer change wins", []string{tSession, tAssistant("anthropic", "claude-opus-5-5"), tModelChange("openai-codex/gpt-6-luna")}, "openai-codex/gpt-6-luna"},
		{"side calls ignored", []string{tSession, tModelChange("openai-codex/gpt-6-luna"), tUsage("other", "tiny-title")}, "openai-codex/gpt-6-luna"},
		{"half-written last line", []string{tSession, tModelChange("openai-codex/gpt-6-luna"), `{"type":"model_change","model":"anthr`}, "openai-codex/gpt-6-luna"},
		{"no model entry", []string{tSession, tTitle, tUsage("other", "tiny-title")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := transcriptModel(writeTranscript(t, tc.lines...)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := transcriptModel(filepath.Join(t.TempDir(), "missing.jsonl")); got != "" {
		t.Fatalf("missing file: %q", got)
	}
	// Only the tail is read: a model entry before it is not seen, the cut
	// first line of the tail is skipped, and the newest entry is found.
	pad := `{"type":"custom","data":"` + strings.Repeat("x", runningModelReadCap) + `"}`
	if got := transcriptModel(writeTranscript(t, tModelChange("old/model"), pad, tTitle)); got != "" {
		t.Fatalf("read past the cap: %q", got)
	}
	if got := transcriptModel(writeTranscript(t, pad, tModelChange("new/model"))); got != "new/model" {
		t.Fatalf("tail: %q", got)
	}
}

func TestModelMatches(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"anthropic/claude-opus-5-5", "claude-opus-5-5", true},
		{"anthropic/claude-opus-5-5", "opus-5-5", true},
		{"anthropic/claude-sonnet-5-5", "sonnet-5.5", true},
		{"anthropic/claude-opus-5-5", "opus", true},
		{"anthropic/claude-opus-5-5", "anthropic/claude-opus-5-5:high", true},
		{"anthropic/claude-sonnet-5-5-20261001", "sonnet-5-5", true},
		{"anthropic/claude-opus-5-5", "openai-codex/gpt-6-luna", false},
		{"anthropic/claude-opus-5-5", "sonnet-5-5", false},
		{"anthropic/claude-opus-5-5", "opus-5-6", false},
		{"openai-codex/gpt-6-luna", "gpt-6-lunar", false},
	} {
		if got := modelMatches(tc.a, tc.b); got != tc.want {
			t.Errorf("modelMatches(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

const lunaModel = "openai-codex/gpt-6-luna"

// spawnLuna starts bee rev with --model openai-codex/gpt-6-luna on a fake.
func spawnLuna(t *testing.T) (*fakeHost, *Config, *State, *Bee) {
	t.Helper()
	startRetryDelay = 0
	cfg := testCfg(t)
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: lunaModel}
	f, st := newFake(), newState("p")
	w, _, err := Spawn(f, cfg, st, "rev")
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(f.startArgs, "--model"); i < 0 || f.startArgs[i+1] != lunaModel {
		t.Fatalf("launch args %v", f.startArgs)
	}
	return f, cfg, st, w
}

// Issue 64: the pane was started with --model luna but its session runs
// opus. Drift comes from the transcript, not the launch flag; a tolerant
// match or an unknown model is no drift.
func TestDriftFromRunningModel(t *testing.T) {
	f, cfg, _, w := spawnLuna(t)
	if _, _, drift := modelDrift(f, cfg, w); drift {
		t.Fatal("drift with no transcript: the unknown model must stay silent")
	}
	setSession(f, w, writeTranscript(t, tSession, tModelChange(lunaModel), tAssistant("anthropic", "claude-opus-5-5")))
	running, configured, drift := modelDrift(f, cfg, w)
	if !drift || running != "anthropic/claude-opus-5-5" || configured != lunaModel {
		t.Fatalf("drift %v running %q configured %q", drift, running, configured)
	}
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: "claude-opus-5-5"}
	if _, _, drift := modelDrift(f, cfg, w); drift {
		t.Fatal("claude-opus-5-5 does not match anthropic/claude-opus-5-5")
	}
	cfg.Bees["rev"] = BeeSpec{Harness: "omp", Model: lunaModel}
	setSession(f, w, writeTranscript(t, tSession, tTitle))
	if _, _, drift := modelDrift(f, cfg, w); drift {
		t.Fatal("drift from a transcript without a model entry")
	}
	f.infos[w.Agent].AgentSession.Agent = "agy"
	if runningModel(f, w) != "" {
		t.Fatal("read a model from a non-omp session")
	}
}

// A reset of a bee whose session runs another model restarts the pane on
// the hive.yaml model instead of sending /new.
func TestResetRestartsWhenSessionRunsOtherModel(t *testing.T) {
	f, cfg, st, w := spawnLuna(t)
	setSession(f, w, writeTranscript(t, tSession, tAssistant("anthropic", "claude-opus-5-5")))
	oldTab := w.Tab
	f.startArgs = nil
	note, err := contextGateAct(f, cfg, st, "rev", "reset")
	if err != nil {
		t.Fatal(err)
	}
	if note != "restarted rev on model "+lunaModel+" (was anthropic/claude-opus-5-5)" {
		t.Fatalf("note %q", note)
	}
	if !slices.Contains(f.closed, oldTab) || len(f.promptsTo("p-rev")) != 0 {
		t.Fatalf("closed %v prompts %v", f.closed, f.promptsTo("p-rev"))
	}
	if i := slices.Index(f.startArgs, "--model"); i < 0 || f.startArgs[i+1] != lunaModel {
		t.Fatalf("restart args %v", f.startArgs)
	}
}

// After /new the new session's model decides: another model restarts the
// pane, the configured one or an unknown one leaves it.
func TestAfterResetAppliesModel(t *testing.T) {
	t.Run("other model", func(t *testing.T) {
		f, cfg, st, w := spawnLuna(t)
		prev := writeTranscript(t, tSession, tModelChange(lunaModel))
		setSession(f, w, prev)
		if _, err := contextGateAct(f, cfg, st, "rev", "reset"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.promptsTo("p-rev"), []string{"/new"}) {
			t.Fatalf("prompts %v", f.promptsTo("p-rev"))
		}
		setSession(f, w, writeTranscript(t, tSession, tModelChange("anthropic/claude-opus-5-5")))
		model := waitNewSession(f, w.Agent, prev, 0, 0)
		oldTab := w.Tab
		line, err := afterReset(f, cfg, st, "rev", model)
		if err != nil || line != "restarted rev on model "+lunaModel+" (was anthropic/claude-opus-5-5)" {
			t.Fatalf("line %q err %v", line, err)
		}
		if !slices.Contains(f.closed, oldTab) || st.Bees["rev"].Launch.Model != lunaModel {
			t.Fatalf("closed %v bee %+v", f.closed, st.Bees["rev"])
		}
	})
	t.Run("configured model", func(t *testing.T) {
		f, cfg, st, w := spawnLuna(t)
		prev := writeTranscript(t, tSession, tModelChange(lunaModel))
		setSession(f, w, writeTranscript(t, tSession, tAssistant("openai-codex", "gpt-6-luna")))
		line, err := afterReset(f, cfg, st, "rev", waitNewSession(f, w.Agent, prev, 0, 0))
		if err != nil || line != "the new session of rev runs "+lunaModel+", as hive.yaml sets" || len(f.closed) != 0 {
			t.Fatalf("line %q err %v closed %v", line, err, f.closed)
		}
	})
	t.Run("unknown model", func(t *testing.T) {
		f, cfg, st, w := spawnLuna(t)
		prev := writeTranscript(t, tSession, tModelChange(lunaModel))
		setSession(f, w, prev) // herdr still names the old transcript
		model := waitNewSession(f, w.Agent, prev, 0, 0)
		if model != "" {
			t.Fatalf("model %q from the old session", model)
		}
		line, err := afterReset(f, cfg, st, "rev", model)
		if err != nil || !strings.Contains(line, "could not read the model of the new session of rev") || len(f.closed) != 0 {
			t.Fatalf("line %q err %v closed %v", line, err, f.closed)
		}
	})
}

const syncFixture = `version: 1
project: p
workspace: w1
repo: REPO
queen:
  harness: omp
  model: ` + lunaModel + `
bees:
  idle:
    harness: omp
    model: ` + lunaModel + `
  busy:
    harness: omp
    model: ` + lunaModel + `
  quiet:
    harness: omp
    model: ` + lunaModel + `
`

// hive bee sync restarts the idle bee whose session runs another model,
// reports the working one and the queen, and stays silent about a bee whose
// model it cannot read. bee list shows the drift under its table.
func TestBeeSyncReconcilesModels(t *testing.T) {
	startRetryDelay = 0
	dir := t.TempDir()
	t.Setenv("HIVE_STATE_DIR", filepath.Join(dir, "state"))
	t.Setenv("HIVE_CONFIG", "")
	path := filepath.Join(dir, "hive.yaml")
	mustWriteFile(t, path, []byte(strings.ReplaceAll(syncFixture, "REPO", dir)), 0o644)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	f := newFake()
	opus := writeTranscript(t, tSession, tAssistant("anthropic", "claude-opus-5-5"))
	if err := Mutate("p", path, true, func(st *State) error {
		for _, name := range []string{"idle", "busy", "quiet"} {
			w, _, err := Spawn(f, cfg, st, name)
			if err != nil {
				return err
			}
			if name != "quiet" {
				setSession(f, w, opus)
			}
		}
		st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", Harness: "omp", Tab: "tq", Launch: &BeeLaunch{Model: lunaModel}}
		setSession(f, st.Bees["queen"], opus)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.status["p-queen"] = "idle"
	f.status["p-busy"] = "working"
	var out strings.Builder
	x := cio{h: f, out: &out, err: &out}

	if err := x.bee([]string{"list", "-c", path}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"* idle runs anthropic/claude-opus-5-5; hive.yaml: " + lunaModel + " (`hive bee sync idle` applies it while it is idle)",
		"* queen runs anthropic/claude-opus-5-5",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("bee list misses %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "* quiet") {
		t.Fatalf("bee list reports a bee with an unknown model:\n%s", out.String())
	}

	out.Reset()
	f.startArgs = nil
	if err := x.bee([]string{"sync", "-c", path}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"the queen runs anthropic/claude-opus-5-5; hive.yaml: " + lunaModel + "; restart her pane yourself",
		"busy runs anthropic/claude-opus-5-5; hive.yaml: " + lunaModel + "; not restarted: it is working",
		"restarted idle on model " + lunaModel + " (was anthropic/claude-opus-5-5)",
		"quiet was started on " + lunaModel + ", as hive.yaml sets; the model its session runs now is unknown",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("bee sync misses %q:\n%s", want, got)
		}
	}
	if i := slices.Index(f.startArgs, "--model"); i < 0 || f.startArgs[i+1] != lunaModel {
		t.Fatalf("restart args %v", f.startArgs)
	}
	st, err := View("p")
	if err != nil {
		t.Fatal(err)
	}
	if st.Bees["idle"].Tab == "t1" || len(f.closed) != 1 {
		t.Fatalf("restart not saved: tab %q closed %v", st.Bees["idle"].Tab, f.closed)
	}
}
