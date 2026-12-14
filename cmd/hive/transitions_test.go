package main

import (
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var updateDocs = flag.Bool("update", false, "rewrite the generated transition tables in docs/tech/")

// cellStatusOrder is every cell status, "" (not in the state yet) first.
var cellStatusOrder = []string{"", CellTodo, CellRunning, CellBlocked, CellDone, CellCancelled}

// The documented edges, written out by hand so the table in state.go is
// checked against an independent list.
var wantCellEdges = []string{
	"->todo",
	"todo->todo", "todo->running", "todo->blocked", "todo->cancelled",
	"running->todo", "running->done", "running->blocked", "running->cancelled",
	"blocked->todo", "blocked->running", "blocked->done", "blocked->cancelled",
}

var wantGateEdges = []string{"->", "->pending", "pending->", "pending->pending"}

func TestCellTransitionTable(t *testing.T) {
	for _, from := range append(cellStatusOrder, "bogus") {
		for _, to := range append(cellStatusOrder, "bogus") {
			c := &Cell{ID: 7, Status: from}
			err := c.transition(to)
			want := slices.Contains(wantCellEdges, from+"->"+to)
			if want {
				if err != nil || c.Status != to {
					t.Errorf("%q -> %q: err=%v status=%q, want allowed", from, to, err, c.Status)
				}
				continue
			}
			var te *TransitionError
			if !errors.As(err, &te) {
				t.Errorf("%q -> %q: err=%v, want a TransitionError", from, to, err)
				continue
			}
			if c.Status != from {
				t.Errorf("%q -> %q refused but status changed to %q", from, to, c.Status)
			}
			if msg := err.Error(); !strings.Contains(msg, "cell #7") || !strings.Contains(msg, fmt.Sprintf("%q -> %q", from, to)) {
				t.Errorf("error %q must name the cell, from and to", msg)
			}
		}
	}
}

func TestGateTransitionTable(t *testing.T) {
	values := []string{"", gatePending, "bogus"}
	for _, from := range values {
		for _, to := range values {
			w := &Bee{Bee: "dev", ContextGate: from}
			err := w.gateTransition(to)
			if slices.Contains(wantGateEdges, from+"->"+to) {
				if err != nil || w.ContextGate != to {
					t.Errorf("%q -> %q: err=%v gate=%q, want allowed", from, to, err, w.ContextGate)
				}
				continue
			}
			var te *TransitionError
			if !errors.As(err, &te) || w.ContextGate != from || !strings.Contains(err.Error(), "bee dev") {
				t.Errorf("%q -> %q: err=%v gate=%q, want refused and unchanged", from, to, err, w.ContextGate)
			}
		}
	}
}

// TestCommandsUseDocumentedEdges runs each command and guard in the table
// and checks the edge it takes. Together the cases must cover every edge,
// so the table holds no edge that no code takes.
func TestCommandsUseDocumentedEdges(t *testing.T) {
	seen := map[string]bool{}
	gateSeen := map[string]bool{}
	edge := func(t *testing.T, c *Cell, from, to string) {
		t.Helper()
		if c.Status != to {
			t.Fatalf("cell #%d: %s, want %s -> %s (note %q)", c.ID, c.Status, from, to, c.Note)
		}
		if _, ok := cellTransitions[from][to]; !ok {
			t.Fatalf("cell #%d took %s -> %s, which is not in cellTransitions", c.ID, from, to)
		}
		seen[from+"->"+to] = true
	}
	gate := func(t *testing.T, w *Bee, from, to string) {
		t.Helper()
		if w.ContextGate != to {
			t.Fatalf("bee %s gate %q, want %q -> %q", w.Bee, w.ContextGate, from, to)
		}
		if _, ok := gateTransitions[from][to]; !ok {
			t.Fatalf("bee %s gate took %q -> %q, which is not in gateTransitions", w.Bee, from, to)
		}
		gateSeen[from+"->"+to] = true
	}

	t.Run("cell_add", func(t *testing.T) {
		st := newState("p")
		c := &Cell{Title: "x", Bee: "dev"}
		if err := st.addCell(c); err != nil {
			t.Fatal(err)
		}
		edge(t, c, "", CellTodo)
		if c.ID != 1 || st.NextCellID != 2 || len(st.Cells) != 1 {
			t.Fatalf("addCell: id=%d next=%d cells=%d", c.ID, st.NextCellID, len(st.Cells))
		}
	})
	t.Run("dispatch", func(t *testing.T) {
		f, st, c := fixture()
		Tick(f, nil, st, t0)
		edge(t, c, CellTodo, CellRunning)
	})
	t.Run("dispatch_cannot_read_head", func(t *testing.T) {
		f, st, c := fixture()
		delete(f.gitOut, "rev-parse HEAD")
		Tick(f, nil, st, t0)
		edge(t, c, CellTodo, CellBlocked)
	})
	t.Run("swarm_without_reserve_blocks_todo", func(t *testing.T) {
		f, st, c := fixture()
		st.Bees["implementer"].Exhausted = true
		Tick(f, nil, st, t0)
		edge(t, c, CellTodo, CellBlocked)
	})
	t.Run("swarm_to_reserve", func(t *testing.T) {
		f, cfg, st, c := swarmFixture(t)
		queued := &Cell{ID: 2, Title: "next", Bee: "dev", After: []int{1}, Status: CellTodo}
		st.Cells = append(st.Cells, queued)
		f.screens["p-dev"] = agyQuotaScreen
		Tick(f, cfg, st, t0.Add(time.Second))
		edge(t, c, CellRunning, CellTodo)
		edge(t, queued, CellTodo, CellTodo)
	})
	t.Run("keeper_finishes_verified_cell", func(t *testing.T) {
		f, st, c := contextGateFixture(t, "omp")
		Tick(f, nil, st, t0.Add(time.Second))
		edge(t, c, CellRunning, CellDone)
		gate(t, st.Bees["dev"], "", gatePending)
	})
	t.Run("keeper_finishes_no_commit_cell", func(t *testing.T) {
		f, st, c := contextGateFixture(t, "omp")
		c.NoCommit = true
		Tick(f, nil, st, t0.Add(time.Second))
		edge(t, c, CellRunning, CellDone)
	})
	t.Run("keeper_blocks_when_agent_gone", func(t *testing.T) {
		f, st, c := fixture()
		running(t, f, st, c)
		delete(f.status, "p-implementer")
		Tick(f, nil, st, t0.Add(time.Second))
		edge(t, c, CellRunning, CellBlocked)
	})
	for _, from := range []string{CellTodo, CellRunning, CellBlocked} {
		t.Run("cell_cancel_"+from, func(t *testing.T) {
			f, st, c := fixture()
			c.Status = from
			if _, _, err := cancelCell(f, st, 1, "", false); err != nil {
				t.Fatal(err)
			}
			edge(t, c, from, CellCancelled)
		})
	}
	for _, dispatched := range []bool{true, false} {
		t.Run(fmt.Sprintf("cell_resume_dispatched_%v", dispatched), func(t *testing.T) {
			f, _, st, t0 := resumeFixture()
			c := st.Cells[0]
			c.Status = CellBlocked
			want := CellRunning
			if !dispatched {
				c.Dispatched, want = time.Time{}, CellTodo
			}
			if _, _, err := resumeCell(f, st, 1, t0.Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			edge(t, c, CellBlocked, want)
		})
	}
	for _, from := range []string{CellRunning, CellBlocked} {
		t.Run("cell_done_"+from, func(t *testing.T) {
			f, _, st, t0 := resumeFixture()
			c := st.Cells[0]
			c.Status = from
			f.gitOut["rev-parse HEAD"] = "head222"
			if _, err := doneCell(f, st, 1, "abc1234", t0); err != nil {
				t.Fatal(err)
			}
			edge(t, c, from, CellDone)
		})
	}
	for _, from := range []string{"", gatePending} {
		t.Run("rogue_commit_gate_"+from, func(t *testing.T) {
			f := newFake()
			f.status["p-queen"] = "idle"
			f.status["p-dev"] = "idle"
			f.gitOut["rev-parse HEAD"] = "head222"
			cfg := &Config{Version: 1, Project: "p", Repo: "/repo"}
			cfg.applyDefaults()
			st := newState("p")
			st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
			w := &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", Comb: "/wt/dev", IdleHEAD: "base111", ContextGate: from}
			st.Bees["dev"] = w
			evs := Tick(f, cfg, st, t0)
			if len(evs) != 1 || evs[0].Type != "rogue_commit" {
				t.Fatalf("events %+v, want one rogue_commit", evs)
			}
			gate(t, w, from, gatePending)
		})
		t.Run("keep_gate_"+from, func(t *testing.T) {
			f := newFake()
			f.status["p-dev"] = "idle"
			st := newState("p")
			w := &Bee{Bee: "dev", Agent: "p-dev", Harness: "omp", CWD: "/wt/dev", ContextGate: from}
			st.Bees["dev"] = w
			if _, err := contextGateAct(f, nil, st, "dev", "keep"); err != nil {
				t.Fatal(err)
			}
			gate(t, w, from, "")
		})
	}

	for _, e := range wantCellEdges {
		if !seen[e] {
			t.Errorf("no command case takes cell edge %s", e)
		}
	}
	for _, e := range wantGateEdges {
		if !gateSeen[e] {
			t.Errorf("no command case takes context gate edge %s", e)
		}
	}
}

// TestRandomCommandSequencesStayLegal drives random sequences of keeper
// ticks and CLI commands. No step may attempt an illegal edge, and every
// status a CLI command leaves must be one edge away from the one before.
// Across all seeds the walks must reach every status, so the property is
// not met by walks that never leave todo.
func TestRandomCommandSequencesStayLegal(t *testing.T) {
	reached := map[string]bool{}
	for seed := range uint64(40) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			randomWalk(t, rand.New(rand.NewPCG(seed, 0)), 250, reached)
		})
	}
	for _, s := range cellStatusOrder[1:] {
		if !reached[s] {
			t.Errorf("no walk reached status %s", s)
		}
	}
}

func randomWalk(t *testing.T, r *rand.Rand, steps int, reached map[string]bool) {
	bees := []string{"dev", "rev"}
	head, commits, porcelain := "base111", "0", ""
	f := newFake()
	f.status["p-queen"] = "idle"
	f.gitFn = func(dir string, args ...string) (string, error) {
		switch k := strings.Join(args, " "); {
		case k == "rev-parse HEAD":
			return head, nil
		case strings.HasPrefix(k, "rev-list --count"):
			return commits, nil
		case k == "status --porcelain":
			return porcelain, nil
		case k == "rev-parse --short HEAD":
			return "abc1234", nil
		case k == "log -1 --format=%s HEAD":
			return "feat: ok", nil
		case strings.HasPrefix(k, "reflog"):
			return "", errors.New("no reflog")
		}
		return "", nil
	}
	cfg := &Config{Version: 1, Project: "p", Repo: "/repo", Bees: map[string]BeeSpec{}}
	st := newState("p")
	st.Bees["queen"] = &Bee{Bee: "queen", Agent: "p-queen", CWD: "/repo"}
	for _, b := range bees {
		cfg.Bees[b] = BeeSpec{Harness: "omp"}
		f.status["p-"+b] = "idle"
		st.Bees[b] = &Bee{Bee: b, Agent: "p-" + b, Harness: "omp", CWD: "/wt/" + b, Comb: "/wt/" + b}
	}
	cfg.applyDefaults()
	now := t0

	noIllegal := func(step int, op string, err error) {
		t.Helper()
		var te *TransitionError
		if errors.As(err, &te) {
			t.Fatalf("step %d %s: %v", step, op, err)
		}
	}
	randomCell := func() *Cell {
		if len(st.Cells) == 0 {
			return nil
		}
		return st.Cells[r.IntN(len(st.Cells))]
	}

	for step := range steps {
		before := map[int]string{}
		for _, c := range st.Cells {
			before[c.ID] = c.Status
		}
		var op string
		var target *Cell
		switch n := r.IntN(10); {
		case n == 0:
			op = "add"
			c := &Cell{Title: "c", Bee: bees[r.IntN(len(bees))], NoCommit: r.IntN(4) == 0}
			if len(st.Cells) > 0 && r.IntN(3) == 0 {
				c.After = []int{randomCell().ID}
			}
			noIllegal(step, op, st.addCell(c))
		case n == 1 && len(st.Cells) > 0:
			op, target = "cancel", randomCell()
			_, _, err := cancelCell(f, st, target.ID, "", false)
			noIllegal(step, op, err)
		case n == 2 && len(st.Cells) > 0:
			op, target = "resume", randomCell()
			_, _, err := resumeCell(f, st, target.ID, now)
			noIllegal(step, op, err)
		case n == 3 && len(st.Cells) > 0:
			op, target = "done", randomCell()
			_, err := doneCell(f, st, target.ID, "", now)
			noIllegal(step, op, err)
		case n == 4:
			op = "keep"
			_, err := contextGateAct(f, nil, st, bees[r.IntN(len(bees))], "keep")
			noIllegal(step, op, err)
		case n == 5:
			op = "exhaust"
			st.Bees[bees[r.IntN(len(bees))]].Exhausted = true
		case n == 6:
			op = "revive"
			noIllegal(step, op, reviveBee(st, bees[r.IntN(len(bees))]))
		default:
			op = "tick"
			for _, b := range bees {
				switch r.IntN(6) {
				case 0:
					delete(f.status, "p-"+b)
				case 1, 2:
					f.status["p-"+b] = "working"
				default:
					f.status["p-"+b] = "idle"
				}
			}
			head = []string{"base111", "head222"}[r.IntN(2)]
			commits = []string{"0", "1", "1", "2"}[r.IntN(4)]
			porcelain = []string{"", "", " M x.go"}[r.IntN(3)]
			now = now.Add(time.Duration(1+r.IntN(20*60)) * time.Second)
			for _, e := range Tick(f, cfg, st, now) {
				if e.Type == "illegal_transition" {
					t.Fatalf("step %d tick: %s", step, e.Msg)
				}
			}
		}

		for _, c := range st.Cells {
			if !slices.Contains(cellStatusOrder[1:], c.Status) {
				t.Fatalf("step %d %s: cell #%d has unknown status %q", step, op, c.ID, c.Status)
			}
			reached[c.Status] = true
			from := before[c.ID]
			if from == c.Status && op == "tick" {
				continue
			}
			if op != "tick" && c != target && (op != "add" || from != "") {
				if from != c.Status {
					t.Fatalf("step %d %s changed cell #%d it did not target: %s -> %s", step, op, c.ID, from, c.Status)
				}
				continue
			}
			if from == c.Status {
				continue // a refused command leaves the cell as it was
			}
			if !reachable(from, c.Status, 2) {
				t.Fatalf("step %d %s: cell #%d went %q -> %q", step, op, c.ID, from, c.Status)
			}
			if op != "tick" {
				if _, ok := cellTransitions[from][c.Status]; !ok {
					t.Fatalf("step %d %s: cell #%d went %q -> %q in one command", step, op, c.ID, from, c.Status)
				}
			}
		}
		for _, b := range bees {
			if g := st.Bees[b].ContextGate; g != "" && g != gatePending {
				t.Fatalf("step %d %s: bee %s has context gate %q", step, op, b, g)
			}
		}
	}
}

// reachable reports whether to follows from from in at most n edges. A
// keeper tick may move one cell twice (dispatched, then blocked by a swarm
// raised by another cell's check).
func reachable(from, to string, n int) bool {
	if n == 0 {
		return false
	}
	for next := range cellTransitions[from] {
		if next == to || reachable(next, to, n-1) {
			return true
		}
	}
	return false
}

// TestTransitionDocs keeps the generated tables in docs/tech/ equal to the Go
// tables. Run `go test ./cmd/hive -run TestTransitionDocs -update` after a change.
func TestTransitionDocs(t *testing.T) {
	cellName := func(s string, mermaid bool) string {
		switch {
		case s == "" && mermaid:
			return "[*]"
		case s == "":
			return "(new)"
		case mermaid:
			return s
		}
		return "`" + s + "`"
	}
	gateName := func(s string, mermaid bool) string {
		switch {
		case s == "" && mermaid:
			return "none"
		case s == "":
			return "none (`\"\"`)"
		case mermaid:
			return s
		}
		return "`" + s + "`"
	}
	docs := []struct {
		path, id string
		body     string
	}{
		{"../../docs/tech/concepts/cell.md", "cell-transitions", renderTransitions(cellTransitions, cellStatusOrder, cellName)},
		{"../../docs/tech/concepts/bee.md", "context-gate-transitions", renderTransitions(gateTransitions, []string{"", gatePending}, gateName)},
	}
	for _, d := range docs {
		b, err := os.ReadFile(d.path)
		if err != nil {
			t.Fatal(err)
		}
		begin := "<!-- BEGIN GENERATED " + d.id + ": go test ./cmd/hive -run TestTransitionDocs -update -->\n"
		end := "<!-- END GENERATED " + d.id + " -->"
		doc := string(b)
		i, j := strings.Index(doc, begin), strings.Index(doc, end)
		if i < 0 || j < i {
			t.Fatalf("%s: markers for %s not found", d.path, d.id)
		}
		got := doc[:i+len(begin)] + d.body + doc[j:]
		if got == doc {
			continue
		}
		if *updateDocs {
			if err := os.WriteFile(d.path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("%s is out of date with the Go transition table: run go test ./cmd/hive -run TestTransitionDocs -update", d.path)
	}
}

// renderTransitions writes a mermaid state diagram and a table of every
// edge, in the given state order.
func renderTransitions(table map[string]map[string]string, order []string, name func(string, bool) string) string {
	var b strings.Builder
	b.WriteString("```mermaid\nstateDiagram-v2\n")
	for _, from := range order {
		for _, to := range order {
			if cause, ok := table[from][to]; ok {
				label := strings.NewReplacer("`", "", "|", "/").Replace(cause)
				fmt.Fprintf(&b, "  %s --> %s: %s\n", name(from, true), name(to, true), label)
			}
		}
	}
	b.WriteString("```\n\n| From | To | Caused by |\n|---|---|---|\n")
	for _, from := range order {
		for _, to := range order {
			if cause, ok := table[from][to]; ok {
				fmt.Fprintf(&b, "| %s | %s | %s |\n", name(from, false), name(to, false), strings.ReplaceAll(cause, "|", `\|`))
			}
		}
	}
	return b.String()
}
