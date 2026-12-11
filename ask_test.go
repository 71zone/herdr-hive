package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseAskScreen(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("eval", "screens", "omp", "ask.txt"))
	if err != nil {
		t.Fatal(err)
	}
	q, opts := parseAskScreen("omp", string(b))
	if q != "ping?" {
		t.Fatalf("omp question=%q, want %q", q, "ping?")
	}
	if !slices.Equal(opts, []string{"a", "b"}) {
		t.Fatalf("omp options=%v, want [a b]", opts)
	}

	agyBytes, err := os.ReadFile(filepath.Join("eval", "screens", "agy", "ask.txt"))
	if err != nil {
		t.Fatal(err)
	}
	agyScreen := string(agyBytes)
	aq, aopts := parseAskScreen("agy", agyScreen)
	if aq != "ping?" {
		t.Fatalf("agy question=%q, want %q", aq, "ping?")
	}
	if !slices.Equal(aopts, []string{"a", "b"}) {
		t.Fatalf("agy options=%v, want [a b]", aopts)
	}
	if got := findAgyWriteInOption(agyScreen); got != "3" {
		t.Fatalf("findAgyWriteInOption=%q, want 3", got)
	}
}

func TestAskProxyDetectionAndReminder(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("eval", "screens", "omp", "ask.txt"))
	if err != nil {
		t.Fatal(err)
	}
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "blocked"
	f.screens = map[string]string{"p-dev": string(b)}

	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", Harness: "omp", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "ask test", Bee: "dev", Status: CellRunning, Base: "base", Dispatched: t0},
		},
		NextQuestionID: 1,
	}

	// Blocked 3s -> no event yet.
	evs1 := Tick(f, cfg, st, t0.Add(3*time.Second))
	if len(evs1) != 0 || st.questionForBee("dev") != nil {
		t.Fatalf("expected no ask_pending at 3s, got evs=%+v q=%+v", evs1, st.questionForBee("dev"))
	}

	// Blocked 10s (from first blocked tick at +3s -> +13s) -> ask_pending once, queen prompted once, state=asking.
	evs2 := Tick(f, cfg, st, t0.Add(13*time.Second))
	if len(evs2) != 1 || evs2[0].Type != "ask_pending" {
		t.Fatalf("expected ask_pending at 10s, got %+v", evs2)
	}
	if got := beeState(f, cfg, st, st.Bees["dev"]); got != "asking" {
		t.Fatalf("beeState=%q, want asking", got)
	}
	qp := f.promptsTo("p-queen")
	if len(qp) != 1 || !strings.Contains(qp[0], "ping?") || !strings.Contains(qp[0], "hive answer dev") {
		t.Fatalf("unexpected queen prompts: %v", qp)
	}

	// Repeated ticks -> no second queen message.
	evs3 := Tick(f, cfg, st, t0.Add(20*time.Second))
	if len(evs3) != 0 || len(f.promptsTo("p-queen")) != 1 {
		t.Fatalf("expected no repeat event or prompt, got evs=%+v prompts=%v", evs3, f.promptsTo("p-queen"))
	}

	// Reminder after 10 minutes -> one desktop notification.
	Tick(f, cfg, st, t0.Add(11*time.Minute))
	if len(f.notes) != 1 {
		t.Fatalf("expected 1 reminder notification, got %v", f.notes)
	}
	Tick(f, cfg, st, t0.Add(15*time.Minute))
	if len(f.notes) != 1 {
		t.Fatalf("expected no second reminder notification, got %v", f.notes)
	}
}

func TestAnswerBeeAndForageIntegration(t *testing.T) {
	prevPoll, prevTimeout := answerPollInterval, answerWaitTimeout
	answerPollInterval = time.Millisecond
	answerWaitTimeout = 10 * time.Millisecond
	defer func() {
		answerPollInterval = prevPoll
		answerWaitTimeout = prevTimeout
	}()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	t.Run("omp_answer_and_forage_decision", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		st := newState("p")
		st.Forage = true
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp"}
		st.Cells = []*Cell{{ID: 1, Title: "c1", Bee: "dev", Status: CellRunning}}
		st.Questions = []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1, Question: "use a or b?", Options: []string{"a", "b"}}}

		// Reversible decision with forage on auto-decides with recommended option.
		dRev, err := Decide(st, DecideReq{
			Question: "use a or b?", Options: []string{"a", "b"}, Recommend: "a",
			Reason: "cleaner", Reversible: true, Undo: "switch to b",
		}, now)
		if err != nil || dRev.Status != DecisionDecided {
			t.Fatalf("Decide reversible: d=%+v err=%v", dRev, err)
		}
		if err := answerBee(f, st, "dev", "", dRev.ID, now); err != nil {
			t.Fatalf("answerBee(--decision): %v", err)
		}
		if st.questionForBee("dev") != nil {
			t.Fatal("expected question cleared after answer")
		}
		if len(f.sentKeys) != 2 || f.sentKeys[0] != "p-dev:Escape" || f.sentKeys[1] != "p-dev:a,Enter" {
			t.Fatalf("unexpected sentKeys: %v", f.sentKeys)
		}
	})

	t.Run("non_reversible_decision_waits_for_human", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		st := newState("p")
		st.Forage = true
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp"}
		st.Questions = []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1, Question: "drop table?"}}

		dIrrev, err := Decide(st, DecideReq{
			Question: "drop table?", Options: []string{"yes", "no"}, Recommend: "no",
			Reason: "safe", Reversible: false,
		}, now)
		if err != nil || dIrrev.Status != DecisionPending {
			t.Fatalf("Decide irreversible: d=%+v err=%v", dIrrev, err)
		}
		if err := answerBee(f, st, "dev", "", dIrrev.ID, now); err == nil || !strings.Contains(err.Error(), "pending") {
			t.Fatalf("expected pending decision refusal, got %v", err)
		}
		if _, err := Answer(st, dIrrev.ID, "no", "", now); err != nil {
			t.Fatal(err)
		}
		if err := answerBee(f, st, "dev", "", dIrrev.ID, now); err != nil {
			t.Fatalf("answerBee after human decision: %v", err)
		}
	})

	t.Run("stayed_blocked_leaves_question_pending", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		f.sendKeyFn = func(name string, keys ...string) error { return nil }
		st := newState("p")
		st.Bees["dev"] = &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp"}
		st.Questions = []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1, Question: "ping?"}}

		if err := answerBee(f, st, "dev", "skip", 0, now); err == nil || !strings.Contains(err.Error(), "stayed blocked") {
			t.Fatalf("expected stayed blocked error, got %v", err)
		}
		if st.questionForBee("dev") == nil {
			t.Fatal("question must remain pending when bee stays blocked")
		}
	})

	t.Run("agy_write_in_and_missing_screen", func(t *testing.T) {
		f := newFake()
		f.status["p-agy"] = "blocked"
		st := newState("p")
		st.Bees["agy"] = &Bee{Bee: "agy", Agent: "p-agy", Harness: "agy"}
		st.Questions = []*BeeQuestion{{ID: 1, Bee: "agy", CellID: 1, Screen: "no options here"}}
		if err := answerBee(f, st, "agy", "hi", 0, now); err == nil {
			t.Fatal("expected refusal when agy Write-in option is missing")
		}
		if len(f.sentKeys) != 0 {
			t.Fatalf("must not send keys when Write-in option missing: %v", f.sentKeys)
		}
		st.Questions[0].Screen = "Question 1/1: ping?\n> 1. a\n  2. b\n  3. Write-in..."
		if err := answerBee(f, st, "agy", "hi there", 0, now); err != nil {
			t.Fatalf("agy answer failed: %v", err)
		}
		if len(f.sentKeys) != 2 || f.sentKeys[0] != "p-agy:3" || f.sentKeys[1] != "p-agy:h,i,Space,t,h,e,r,e,Enter" {
			t.Fatalf("unexpected agy sentKeys: %v", f.sentKeys)
		}
	})
}

func TestAskTimeoutPausedAndNoNudgeStall(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-dev"] = "blocked"
	f.screens = map[string]string{"p-dev": "╭─ Ask ─╮\n│ ping? │\n│ ○ a   │"}

	ten := 10
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Guards: Guards{CellTimeoutMin: &ten}}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", Harness: "omp", CWD: "/repo"},
			"dev":   {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "blocked ask", Bee: "dev", Status: CellRunning, Base: "base", Dispatched: t0},
		},
		NextQuestionID: 1,
	}

	Tick(f, cfg, st, t0.Add(15*time.Second))
	evs := Tick(f, cfg, st, t0.Add(25*time.Minute))
	for _, ev := range evs {
		if ev.Type == "blocked" || ev.Type == "nudged" || ev.Type == "stall" || ev.Type == "timeout_warning" {
			t.Fatalf("unexpected event while asking: %+v", ev)
		}
	}
	if st.Cells[0].Status != CellRunning {
		t.Fatalf("cell must stay running while asking, got %s", st.Cells[0].Status)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	_ = w.Close()
	b, _ := io.ReadAll(r)
	_ = r.Close()
	return string(b)
}

func TestAskReadErrorsLoggedAndSurfaced(t *testing.T) {
	f := newFake()
	f.status["p-queen"] = "idle"
	f.status["p-agy"] = "blocked"
	f.readErrs = map[string][]error{
		"p-agy": {
			fmt.Errorf("herdr agent read p-agy: exit status 1: socket closed"),
			fmt.Errorf("herdr agent read p-agy: exit status 1: pane gone"),
		},
	}

	cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
	cfg.applyDefaults()
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Bees: map[string]*Bee{
			"queen": {Bee: "queen", Agent: "p-queen", Harness: "omp", CWD: "/repo"},
			"agy":   {Bee: "agy", Agent: "p-agy", Harness: "agy", CWD: "/wt/agy", Comb: "/wt/agy"},
		},
		Cells: []*Cell{
			{ID: 1, Title: "read err test", Bee: "agy", Status: CellRunning, Base: "base", Dispatched: t0},
		},
		NextQuestionID: 1,
	}

	stderrTick := captureStderr(t, func() {
		Tick(f, cfg, st, t0.Add(3*time.Second))
		Tick(f, cfg, st, t0.Add(15*time.Second))
	})
	if !strings.Contains(stderrTick, "socket closed") {
		t.Fatalf("expected ask proxy read error logged to stderr, got %q", stderrTick)
	}
	qp := f.promptsTo("p-queen")
	if len(qp) != 1 || !strings.Contains(qp[0], "screen read failed: herdr agent read p-agy: exit status 1: socket closed") {
		t.Fatalf("expected read error surfaced to queen, got %v", qp)
	}

	var ansErr error
	stderrAns := captureStderr(t, func() {
		ansErr = answerBee(f, st, "agy", "a", 0, t0.Add(20*time.Second))
	})
	if !strings.Contains(stderrAns, "pane gone") {
		t.Fatalf("expected answer read error logged to stderr, got %q", stderrAns)
	}
	if ansErr == nil || !strings.Contains(ansErr.Error(), "pane gone") || !strings.Contains(ansErr.Error(), "could not locate agy Write-in option") {
		t.Fatalf("expected answerBee error to surface read error, got %v", ansErr)
	}
}

func TestAnswerBeeKeys(t *testing.T) {
	prevPoll, prevTimeout := answerPollInterval, answerWaitTimeout
	answerPollInterval = time.Millisecond
	answerWaitTimeout = 10 * time.Millisecond
	defer func() {
		answerPollInterval = prevPoll
		answerWaitTimeout = prevTimeout
	}()

	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	t.Run("sends raw keys without Escape or text and clears blocked", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		st := &State{
			Project: "p",
			Bees: map[string]*Bee{
				"dev": {Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev"},
			},
			Cells: []*Cell{
				{ID: 1, Title: "reserve prompt", Bee: "dev", Status: CellRunning, Dispatched: t0},
			},
			Questions: []*BeeQuestion{
				{ID: 1, Bee: "dev", CellID: 1, Asked: t0, Screen: "Quota near reserve. Continue?"},
			},
		}
		if err := answerBeeKeys(f, st, "dev", []string{"Down", "Enter"}, t0.Add(5*time.Second)); err != nil {
			t.Fatalf("answerBeeKeys: %v", err)
		}
		if !slices.Equal(f.sentKeys, []string{"p-dev:Down,Enter"}) {
			t.Fatalf("sentKeys=%v, want [p-dev:Down,Enter]", f.sentKeys)
		}
		q := st.Questions[0]
		if !q.Answered || q.Answer != "keys:Down Enter" || q.AnsweredBy != "queen" {
			t.Fatalf("unexpected question state: %+v", q)
		}
		if st.questionForBee("dev") != nil {
			t.Fatalf("expected no pending question after answerBeeKeys")
		}
	})

	t.Run("requires pending question", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		st := &State{
			Project: "p",
			Bees:    map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", Harness: "omp"}},
		}
		if err := answerBeeKeys(f, st, "dev", []string{"Enter"}, t0); err == nil || !strings.Contains(err.Error(), "no pending question") {
			t.Fatalf("expected no pending question error, got %v", err)
		}
	})

	t.Run("rejects empty key name", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		st := &State{
			Project:   "p",
			Bees:      map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", Harness: "omp"}},
			Questions: []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1}},
		}
		if err := answerBeeKeys(f, st, "dev", []string{"Enter", " "}, t0); err == nil || !strings.Contains(err.Error(), "empty") {
			t.Fatalf("expected empty key error, got %v", err)
		}
	})

	t.Run("stays pending when bee stays blocked", func(t *testing.T) {
		f := newFake()
		f.status["p-dev"] = "blocked"
		f.sendKeyFn = func(string, ...string) error { return nil }
		st := &State{
			Project:   "p",
			Bees:      map[string]*Bee{"dev": {Bee: "dev", Agent: "p-dev", Harness: "omp"}},
			Questions: []*BeeQuestion{{ID: 1, Bee: "dev", CellID: 1}},
		}
		err := answerBeeKeys(f, st, "dev", []string{"Enter"}, t0)
		if err == nil || !strings.Contains(err.Error(), "stayed blocked") {
			t.Fatalf("expected stayed blocked error, got %v", err)
		}
		if st.Questions[0].Answered {
			t.Fatalf("expected question to stay pending")
		}
	})
}

func TestWriteAskListAndShow(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &State{
		Project: "p",
		Questions: []*BeeQuestion{
			{
				ID:         1,
				Bee:        "dev",
				CellID:     2,
				Asked:      t0,
				Screen:     "Quota near usage reserve (10% left).\nPress Enter to continue.",
				Answered:   true,
				Answer:     "keys:Enter",
				AnsweredBy: "auto:reserve-fallback",
				AnsweredAt: t0.Add(time.Second),
			},
			{
				ID:       2,
				Bee:      "dev",
				CellID:   3,
				Asked:    t0.Add(time.Minute),
				Question: "Delete old migration?",
				Options:  []string{"yes", "no"},
				Screen:   "Delete old migration?\n○ yes\n○ no",
			},
		},
	}

	var listBuf bytes.Buffer
	writeAskList(&listBuf, st)
	listOut := listBuf.String()
	for _, want := range []string{"ID", "ANSWERED_BY", "auto:reserve-fallback", "Quota near usage reserve (10% left).", "pending", "Delete old migration?"} {
		if !strings.Contains(listOut, want) {
			t.Fatalf("ask list missing %q in:\n%s", want, listOut)
		}
	}

	var showBuf bytes.Buffer
	if err := writeAskShow(&showBuf, st, 1); err != nil {
		t.Fatalf("writeAskShow(1): %v", err)
	}
	showOut := showBuf.String()
	for _, want := range []string{"question #1", "answered_by: auto:reserve-fallback", "answer:      keys:Enter", "--- screen ---", "Press Enter to continue."} {
		if !strings.Contains(showOut, want) {
			t.Fatalf("ask show missing %q in:\n%s", want, showOut)
		}
	}
	if err := writeAskShow(&showBuf, st, 99); err == nil {
		t.Fatalf("expected error for missing question id")
	}
}

func TestAutoAnswersConfigValidation(t *testing.T) {
	base := func(rules []AutoAnswerRule) *Config {
		c := &Config{
			Version: 1,
			Project: "p",
			Repo:    "/repo",
			Queen:   BeeSpec{Harness: "omp"},
			Guards:  Guards{AutoAnswers: rules},
		}
		c.applyDefaults()
		return c
	}
	two := 2
	zero := 0

	if err := base([]AutoAnswerRule{
		{Name: "r1", Harness: "omp", Match: "reserve", Keys: []string{"Enter"}, MaxPerCell: &two},
		{Name: "r2", Match: "continue", Text: "yes"},
	}).Validate(); err != nil {
		t.Fatalf("expected valid auto_answers config, got %v", err)
	}

	bad := []struct {
		name  string
		rules []AutoAnswerRule
		want  string
	}{
		{"missing name", []AutoAnswerRule{{Match: "x", Keys: []string{"Enter"}}}, "name: is required"},
		{"duplicate name", []AutoAnswerRule{{Name: "a", Match: "x", Keys: []string{"Enter"}}, {Name: "a", Match: "y", Text: "ok"}}, "duplicate rule name"},
		{"bad harness", []AutoAnswerRule{{Name: "a", Harness: "vim", Match: "x", Keys: []string{"Enter"}}}, "harness: must be one of"},
		{"missing match", []AutoAnswerRule{{Name: "a", Keys: []string{"Enter"}}}, "match: is required"},
		{"bad regex", []AutoAnswerRule{{Name: "a", Match: "[", Keys: []string{"Enter"}}}, "bad regex"},
		{"both keys and text", []AutoAnswerRule{{Name: "a", Match: "x", Keys: []string{"Enter"}, Text: "y"}}, "cannot set both keys and text"},
		{"neither keys nor text", []AutoAnswerRule{{Name: "a", Match: "x"}}, "must set either keys or text"},
		{"empty key", []AutoAnswerRule{{Name: "a", Match: "x", Keys: []string{""}}}, "must not be empty"},
		{"max_per_cell < 1", []AutoAnswerRule{{Name: "a", Match: "x", Keys: []string{"Enter"}, MaxPerCell: &zero}}, "max_per_cell: must be >= 1"},
	}
	for _, tc := range bad {
		err := base(tc.rules).Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got err=%v, want substring %q", tc.name, err, tc.want)
		}
	}
}
