package main

// hive bee add|rm|rename|list|set and hive config get|list|set|unset|add|remove|
// path|answer: every change to hive.yaml goes through prepareConfigEdit.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"gopkg.in/yaml.v3"
)

// cio carries the host and streams of the hive.yaml commands and hive cell
// add, so tests and the eval harness can run them on a fake host.
type cio struct {
	h        Host
	in       io.Reader
	out, err io.Writer
}

func realIO() cio { return cio{h: realHost{}, in: os.Stdin, out: os.Stdout, err: os.Stderr} }

const beeUsage = "usage: hive bee add|rm|rename|list|set|sync (hive help bee)"

func cmdBee(args []string) error    { return realIO().bee(args) }
func cmdConfig(args []string) error { return realIO().config(args) }

func (x cio) bee(args []string) error {
	if len(args) == 0 {
		return errors.New(beeUsage)
	}
	switch args[0] {
	case "add":
		return x.beeAdd(args[1:])
	case "rm":
		return x.beeRm(args[1:])
	case "rename":
		return x.beeRename(args[1:])
	case "list":
		return x.beeList(args[1:])
	case "set":
		return x.beeSet(args[1:])
	case "sync":
		return x.beeSync(args[1:])
	}
	return fmt.Errorf("unknown bee subcommand %q; %s", args[0], beeUsage)
}

// editLocked stages edit under the project lock, prints the diff and replaces
// hive.yaml unless dry. It reports whether hive.yaml was written.
func (x cio) editLocked(path string, dry bool, edit func(root *yaml.Node) error) (bool, error) {
	project := ""
	if raw, err := readRawConfig(path); err == nil && nameRe.MatchString(raw.Project) {
		project = raw.Project
		unlock, err := lockProject(project)
		if err != nil {
			return false, err
		}
		defer unlock()
	}
	ch, err := prepareConfigEdit(path, edit)
	if err != nil {
		return false, err
	}
	defer ch.discard()
	if project != "" && ch.changed() {
		if err := refuseRenameOfRunningHive(project, path, ch.new); err != nil {
			return false, err
		}
	}
	printChange(x.out, ch, dry)
	if dry || !ch.changed() {
		return false, nil
	}
	return true, ch.commit()
}

// refuseRenameOfRunningHive refuses data, the next content of the hive.yaml at
// path, when it renames project while that hive has bees or a keeper: state is
// kept by project name, so they would be left behind. The caller holds the
// project lock.
func refuseRenameOfRunningHive(project, path string, data []byte) error {
	var next Config
	if err := yaml.Unmarshal(data, &next); err != nil || next.Project == project {
		return err
	}
	st, err := loadState(project)
	if errors.Is(err, errNotUp) {
		st, err = newState(project), nil
	}
	if err != nil {
		return err
	}
	// The state of another hive with this name is not this file's to keep.
	if ownState(st, path) != nil || len(st.Bees) == 0 && keeperPID(project) == 0 {
		return nil
	}
	return fmt.Errorf("%s not changed: hive %q is up, and its cells and bees are kept under that name; run `hive down` first, then rename", path, project)
}

// beeAdd handles `hive bee add NAME --harness H ...`: add or replace one bee.
func (x cio) beeAdd(args []string) error {
	c := newCommon("bee add")
	spec := BeeSpec{}
	var thinking string
	c.fs.StringVar(&spec.Harness, "harness", "", "")
	c.fs.StringVar(&spec.Model, "model", "", "")
	c.fs.StringVar(&spec.Permissions, "permissions", "", "")
	c.fs.BoolVar(&spec.Comb, "comb", false, "")
	c.fs.BoolVar(&spec.Dormant, "dormant", false, "")
	c.fs.StringVar(&spec.Reserve, "reserve", "", "")
	c.fs.Func("arg", "", func(v string) error {
		spec.Args = append(spec.Args, v)
		return nil
	})
	c.fs.StringVar(&thinking, "thinking", "", "")
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive bee add NAME --harness omp|agy [flags]")
	}
	name := pos[0]
	if err := addThinkingArg(&spec, thinking); err != nil {
		return fmt.Errorf("bee %s not saved: %w", name, err)
	}
	path, err := c.configPath()
	if err != nil {
		return err
	}
	val, err := valueNode(spec)
	if err != nil {
		return err
	}
	wrote, err := x.editLocked(path, *dry, func(root *yaml.Node) error {
		return nodeSet(root, []string{"bees", name}, val)
	})
	if err != nil || !wrote {
		return err
	}
	raw, err := readRawConfig(path)
	if err != nil {
		return err
	}
	// Warn about the bee just added, and about others only while the state has
	// not warned for them yet.
	warned := map[string]bool{}
	if st, err := View(raw.Project); err == nil {
		for b, ok := range st.SharedTreeWarnedBees {
			warned[b] = ok && b != name
		}
	}
	for _, w := range sharedTreeWarningsFromConfig(raw, false, warned) {
		fmt.Fprintln(x.err, "hive: warning: shared_tree:", w)
	}
	fmt.Fprintf(x.out, "bee %s saved in %s (bees: %s)\n", name, path, strings.Join(sortedKeys(raw.Bees), ", "))
	x.driftNote(path, name)
	return nil
}

// driftNote warns when hive.yaml now names another model than the one a live
// bee's pane runs, or gives it a comb it does not have: both apply only after
// `hive reset BEE`.
func (x cio) driftNote(path, name string) {
	cfg, err := LoadConfig(path)
	if err != nil {
		return
	}
	st, err := View(cfg.Project)
	if err != nil {
		return
	}
	w, ok := st.Bees[name]
	if !ok {
		return
	}
	if _, err := x.h.AgentStatus(w.Agent); err != nil {
		return // not alive: the next `hive up` starts it on the configured model
	}
	if running, configured, drift := modelDrift(x.h, cfg, w); drift {
		fmt.Fprintln(x.err, "hive: note:", driftNote(name, running, configured))
	}
	if n := combNote(cfg, st, w); n != "" {
		fmt.Fprintln(x.err, "hive: note:", n)
	}
}

// withState runs fn under the project lock with the state, or with nil when
// the project is not up, and saves the state fn changed.
func withState(project, configPath string, fn func(st *State) error) error {
	err := Mutate(project, configPath, false, fn)
	if !errors.Is(err, errNotUp) {
		return err
	}
	unlock, err := lockProject(project)
	if err != nil {
		return err
	}
	defer unlock()
	return fn(nil)
}

// beeRm handles `hive bee rm NAME [--comb] [--force] [--dry-run]`.
func (x cio) beeRm(args []string) error {
	c := newCommon("bee rm")
	comb := c.fs.Bool("comb", false, "")
	force := c.fs.Bool("force", false, "")
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive bee rm NAME [--comb] [--force] [--dry-run]")
	}
	name := pos[0]
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if name == "queen" {
		return errors.New("the queen is not in bees: and cannot be removed (hive down stops the hive)")
	}
	if _, ok := cfg.Bees[name]; !ok {
		return fmt.Errorf("no bee %q in %s (bees: %s)", name, path, strings.Join(sortedKeys(cfg.Bees), ", "))
	}
	var users []string
	for _, n := range sortedKeys(cfg.Bees) {
		if cfg.Bees[n].Reserve == name {
			users = append(users, n)
		}
	}
	if len(users) > 0 && !*force {
		return fmt.Errorf("bee %s is the reserve of %s; give %s another reserve first (hive bee set %s reserve=BEE), or pass --force to remove it and clear that reserve",
			name, strings.Join(users, ", "), plural(len(users), "it", "them"), users[0])
	}
	var kinds []string
	for _, k := range sortedKeys(cfg.Routes) {
		if cfg.Routes[k] == name {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) > 0 && !*force {
		return fmt.Errorf("bee %s is the route of %s %s; route %s to another bee first (hive config set routes.%s BEE), or pass --force to remove it and those routes",
			name, plural(len(kinds), "kind", "kinds"), strings.Join(kinds, ", "), plural(len(kinds), "it", "them"), kinds[0])
	}
	edit := func(root *yaml.Node) error {
		nodeUnset(root, []string{"bees", name})
		for _, u := range users {
			nodeUnset(root, []string{"bees", u, "reserve"})
		}
		for _, k := range kinds {
			nodeUnset(root, []string{"routes", k})
		}
		return nil
	}
	return withState(cfg.Project, path, func(st *State) error {
		var w *Bee
		var open []string
		if st != nil {
			w = st.Bees[name]
			if w != nil && beeState(x.h, cfg, st, w) == "working" {
				return fmt.Errorf("bee %s is working; wait until it is idle (hive status) or interrupt it (hive stop %s)", name, name)
			}
			var running []string
			for _, cell := range st.Cells {
				if cell.Bee != name {
					continue
				}
				switch cell.Status {
				case CellRunning:
					running = append(running, fmt.Sprintf("#%d", cell.ID))
				case CellTodo, CellBlocked:
					open = append(open, fmt.Sprintf("#%d (%s)", cell.ID, cell.Status))
				}
			}
			if len(running) > 0 {
				return fmt.Errorf("bee %s has running %s %s; close %s first (hive cell done ID, or hive cell cancel ID)",
					name, plural(len(running), "cell", "cells"), strings.Join(running, ", "), plural(len(running), "it", "them"))
			}
		}
		ch, err := prepareConfigEdit(path, edit)
		if err != nil {
			return err
		}
		defer ch.discard()
		printChange(x.out, ch, *dry)
		if *dry {
			if w != nil {
				fmt.Fprintf(x.out, "dry run: would also close %s\n", name)
			}
			return nil
		}
		if w != nil {
			if err := removeBee(x.h, cfg, st, w, *comb, *force); err != nil {
				return err
			}
		} else if *comb {
			fmt.Fprintf(x.out, "%s has no live pane, so no comb to remove here; hive comb gc removes orphan combs\n", name)
		}
		if err := ch.commit(); err != nil {
			return err
		}
		fmt.Fprintf(x.out, "bee %s removed from %s\n", name, path)
		if len(users) > 0 {
			fmt.Fprintf(x.out, "cleared reserve of %s\n", strings.Join(users, ", "))
		}
		if len(kinds) > 0 {
			fmt.Fprintf(x.out, "removed %s %s\n", plural(len(kinds), "route", "routes"), strings.Join(kinds, ", "))
		}
		if len(open) > 0 {
			fmt.Fprintf(x.err, "hive: warning: %s still %s to %s, which is gone: cancel %s (hive cell cancel ID)\n",
				strings.Join(open, ", "), plural(len(open), "goes", "go"), name, plural(len(open), "it", "them"))
		}
		return nil
	})
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

type beeRow struct {
	Name    string `json:"name"`
	Harness string `json:"harness"`
	Model   string `json:"model,omitempty"`
	// RunningModel is the model the bee's omp session runs, read from its
	// transcript; "" when unknown.
	RunningModel string `json:"running_model,omitempty"`
	Comb         bool   `json:"comb"`
	Reserve      string `json:"reserve,omitempty"`
	Dormant      bool   `json:"dormant"`
	Context      string `json:"context,omitempty"`
	State        string `json:"state"`
}

// beeList handles `hive bee list [--json]`: the queen, then every bee.
func (x cio) beeList(args []string) error {
	c := newCommon("bee list")
	asJSON := c.fs.Bool("json", false, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	st, err := View(cfg.Project)
	if err != nil && !errors.Is(err, errNotUp) {
		return err
	}
	rows := []beeRow{}
	var drifts []string
	for _, name := range append([]string{"queen"}, sortedKeys(cfg.Bees)...) {
		spec, _ := cfg.BeeByName(name)
		r := beeRow{Name: name, Harness: spec.Harness, Model: spec.Model, Comb: spec.Comb, Reserve: spec.Reserve, Dormant: spec.Dormant, Context: spec.Context, State: "down"}
		if st != nil {
			if w, ok := st.Bees[name]; ok {
				r.State = beeState(x.h, cfg, st, w)
				if r.State != "gone" {
					r.RunningModel = runningModel(x.h, w)
					if restored(x.h, w) {
						drifts = append(drifts, restoredNote(name))
					} else if running, configured, drift := modelDrift(x.h, cfg, w); drift {
						line := fmt.Sprintf("* %s runs %s; hive.yaml: %s", name, modelName(running), modelName(configured))
						if name != "queen" && beeWorking(x.h, st, w) {
							line += "; " + workingDrift(name)
						} else {
							line += fmt.Sprintf(" (`hive bee sync %s` applies it while it is idle)", name)
						}
						drifts = append(drifts, line)
					}
					if n := combNote(cfg, st, w); n != "" {
						drifts = append(drifts, "* "+n)
					}
				}
			}
		}
		rows = append(rows, r)
	}
	if *asJSON {
		enc := json.NewEncoder(x.out)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	tw := tabwriter.NewWriter(x.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tHARNESS\tMODEL\tCOMB\tRESERVE\tDORMANT\tCONTEXT\tSTATE")
	dash := func(s string) string {
		if s == "" {
			return "-"
		}
		return s
	}
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "-"
	}
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Name, r.Harness, dash(r.Model), yes(r.Comb), dash(r.Reserve), yes(r.Dormant), dash(r.Context), r.State)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for _, d := range drifts {
		fmt.Fprintln(x.out, d)
	}
	return nil
}

// beeSync handles `hive bee sync [BEE]`: for every bee in the state, or
// BEE, it compares the model its pane runs with hive.yaml and restarts an
// idle bee whose model differs. Working bees and the queen are reported,
// not touched. One line per bee.
func (x cio) beeSync(args []string) error {
	c := newCommon("bee sync")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: hive bee sync [BEE]")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	var errs []error
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		names := sortedBees(st)
		if len(pos) == 1 {
			if _, err := beeOf(st, pos[0]); err != nil {
				return err
			}
			names = pos
		}
		for _, name := range names {
			line, err := syncLine(x.h, cfg, st, st.Bees[name])
			if err != nil {
				errs = append(errs, err)
				continue
			}
			fmt.Fprintln(x.out, line)
		}
		return nil // save the bees that did restart
	}); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// syncLine reconciles one bee's model with hive.yaml (syncBee) and returns
// what it found or did.
func syncLine(h Host, c *Config, st *State, w *Bee) (string, error) {
	if _, err := h.AgentStatus(w.Agent); err != nil {
		return fmt.Sprintf("%s: its pane is gone; `hive spawn %s` starts it", w.Bee, w.Bee), nil
	}
	r, ok := c.BeeByName(w.Bee)
	if !ok {
		return fmt.Sprintf("%s is not in hive.yaml; nothing to compare (`hive rm %s` removes it)", w.Bee, w.Bee), nil
	}
	if restored(h, w) {
		return syncRestored(h, c, st, w)
	}
	running, configured, drift := modelDrift(h, c, w)
	if drift || combPending(c, w) {
		return syncBee(h, c, st, w, running, configured)
	}
	seen := runningModel(h, w)
	switch {
	case seen != "" && r.Model == "":
		return fmt.Sprintf("%s runs %s; hive.yaml sets no model", w.Bee, seen), nil
	case seen != "":
		return fmt.Sprintf("%s runs %s, as hive.yaml sets", w.Bee, seen), nil
	case w.Launch != nil:
		return fmt.Sprintf("%s was started on %s, as hive.yaml sets; the model its session runs now is unknown", w.Bee, modelName(w.Launch.Model)), nil
	}
	return fmt.Sprintf("%s: the model it runs is unknown (no launch record, no omp transcript)", w.Bee), nil
}

// beeKeys are the keys hive bee set takes: every bee spec key and thinking.
func beeKeys() []string {
	def := hiveSchema().Defs["bee"]
	return append(sortedKeys(def.Properties), "thinking")
}

// notKeyValue is the error for an argument of hive bee set without "=". For
// a bee key it shows the KEY=VALUE form, with the next argument as the
// value when it looks like one (`model X` -> `model=X`).
func notKeyValue(p string, rest []string) error {
	if !slices.Contains(beeKeys(), p) {
		return fmt.Errorf("%q is not KEY=VALUE (keys: %s)", p, strings.Join(beeKeys(), ", "))
	}
	v := "VALUE"
	if len(rest) > 0 && !strings.Contains(rest[0], "=") {
		v = rest[0]
	}
	return fmt.Errorf("%q is not KEY=VALUE; write it as %s=%s", p, p, v)
}

// beeSet handles `hive bee set NAME KEY=VALUE... [--dry-run]`. An empty VALUE
// removes the key; thinking=LEVEL sets omp's --thinking in args.
func (x cio) beeSet(args []string) error {
	c := newCommon("bee set")
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return fmt.Errorf("usage: hive bee set NAME KEY=VALUE... [--dry-run] (keys: %s)", strings.Join(beeKeys(), ", "))
	}
	name := pos[0]
	path, err := c.configPath()
	if err != nil {
		return err
	}
	raw, err := readRawConfig(path)
	if err != nil {
		return err
	}
	base := []string{"bees", name}
	if name == "queen" {
		base = []string{"queen"}
	} else if _, ok := raw.Bees[name]; !ok {
		return fmt.Errorf("no bee %q in %s (bees: %s); add it with hive bee add", name, path, strings.Join(sortedKeys(raw.Bees), ", "))
	}
	type kv struct{ k, v string }
	var sets []kv
	for i, p := range pos[1:] {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			return notKeyValue(p, pos[2+i:])
		}
		top, _, _ := strings.Cut(k, ".") // budget.cells_per_day sets one key of a section
		if !slices.Contains(beeKeys(), top) {
			if s := closestKey(top, beeKeys()); s != "" {
				return fmt.Errorf("unknown bee key %q; did you mean %q?", k, s)
			}
			return fmt.Errorf("unknown bee key %q (keys: %s)", k, strings.Join(beeKeys(), ", "))
		}
		sets = append(sets, kv{k, v})
	}
	restart := false // a key that applies to a live bee only by a restart
	wrote, err := x.editLocked(path, *dry, func(root *yaml.Node) error {
		for _, s := range sets {
			segs := append(append([]string{}, base...), strings.Split(s.k, ".")...)
			key := strings.Join(segs, ".")
			restart = restart || s.k == "model" || s.k == "comb"
			if s.k == "thinking" {
				if err := setThinking(root, base, s.v); err != nil {
					return fmt.Errorf("%s not changed: %w", path, err)
				}
				continue
			}
			if s.v == "" {
				nodeUnset(root, segs)
				continue
			}
			_, sch, err := lookupKey(key)
			if err != nil {
				return err
			}
			v, err := parseValue(sch, key, s.v)
			if err != nil {
				return err
			}
			n, err := valueNode(v)
			if err != nil {
				return err
			}
			if err := nodeSet(root, segs, n); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || !wrote {
		return err
	}
	fmt.Fprintf(x.out, "bee %s updated in %s\n", name, path)
	if restart {
		x.driftNote(path, name)
	}
	return nil
}

// setThinking replaces any --thinking in the bee's args with --thinking LEVEL,
// or removes it when level is empty.
func setThinking(root *yaml.Node, base []string, level string) error {
	argsKey := append(append([]string{}, base...), "args")
	var args []string
	old := scalarList(nodeAt(root, argsKey))
	for i := 0; i < len(old); i++ {
		switch {
		case old[i] == "--thinking":
			i++ // and its value
		case strings.HasPrefix(old[i], "--thinking="):
		default:
			args = append(args, old[i])
		}
	}
	spec := BeeSpec{Args: args}
	if h := nodeAt(root, append(append([]string{}, base...), "harness")); h != nil {
		spec.Harness = h.Value
	}
	if err := addThinkingArg(&spec, level); err != nil {
		return err
	}
	if len(spec.Args) == 0 {
		nodeUnset(root, argsKey)
		return nil
	}
	n, err := valueNode(spec.Args)
	if err != nil {
		return err
	}
	return nodeSet(root, argsKey, n)
}

const configUsage = "usage: hive config check|schema|path|get|list|set|unset|add|remove|answer (hive help config)"

func (x cio) config(args []string) error {
	if len(args) == 0 {
		return errors.New(configUsage)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "schema":
		fmt.Fprint(x.out, schemaJSON)
		return nil
	case "check":
		c := newCommon("config check")
		if _, err := c.parse(rest); err != nil {
			return err
		}
		cfg, path, err := c.load()
		if err != nil {
			return err
		}
		fmt.Fprintf(x.out, "ok: %s (project %s, %d bees)\n", path, cfg.Project, len(cfg.Bees))
		return nil
	case "path":
		c := newCommon("config path")
		if _, err := c.parse(rest); err != nil {
			return err
		}
		path, err := c.configPath()
		if err != nil {
			return err
		}
		fmt.Fprintln(x.out, path)
		return nil
	case "get":
		return x.configGet(rest)
	case "list":
		return x.configList(rest)
	case "set", "unset", "add", "remove":
		return x.configEdit(sub, rest)
	case "answer":
		return x.configAnswer(rest)
	}
	return fmt.Errorf("unknown config subcommand %q; %s", sub, configUsage)
}

func readDocFile(path string) (*yaml.Node, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseDoc(path, b)
}

// configGet prints the value of one key: from hive.yaml, else its default.
func (x cio) configGet(args []string) error {
	c := newCommon("config get")
	asJSON := c.fs.Bool("json", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return errors.New("usage: hive config get KEY [--json]")
	}
	segs, sch, err := lookupKey(pos[0])
	if err != nil {
		return err
	}
	path, err := c.configPath()
	if err != nil {
		return err
	}
	doc, err := readDocFile(path)
	if err != nil {
		return err
	}
	n := nodeAt(resolved(doc.Content[0]), segs)
	isDefault := false
	if n == nil {
		if sch.Default == nil {
			return fmt.Errorf("%s is not set in %s and has no default", pos[0], path)
		}
		if n, err = valueNode(sch.Default); err != nil {
			return err
		}
		isDefault = true
	}
	if *asJSON {
		var v any
		if err := n.Decode(&v); err != nil {
			return err
		}
		enc := json.NewEncoder(x.out)
		return enc.Encode(map[string]any{"key": pos[0], "value": v, "default": isDefault})
	}
	fmt.Fprintln(x.out, renderNode(n))
	if isDefault {
		fmt.Fprintf(x.err, "hive: %s is not set in %s; this is its default\n", pos[0], path)
	}
	return nil
}

// configList prints every key hive.yaml sets, one `key = value` per line.
func (x cio) configList(args []string) error {
	c := newCommon("config list")
	asJSON := c.fs.Bool("json", false, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	path, err := c.configPath()
	if err != nil {
		return err
	}
	doc, err := readDocFile(path)
	if err != nil {
		return err
	}
	root := resolved(doc.Content[0])
	if *asJSON {
		var v any
		if err := root.Decode(&v); err != nil {
			return err
		}
		enc := json.NewEncoder(x.out)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	flattenNode("", root, func(k, v string) { fmt.Fprintf(x.out, "%s = %s\n", k, v) })
	return nil
}

// configEdit handles set KEY VALUE, unset KEY, add KEY VALUE and remove KEY VALUE.
func (x cio) configEdit(sub string, args []string) error {
	c := newCommon("config " + sub)
	dry := c.fs.Bool("dry-run", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	want := 2
	if sub == "unset" {
		want = 1
	}
	if len(pos) != want {
		if sub == "unset" {
			return errors.New("usage: hive config unset KEY [--dry-run]")
		}
		return fmt.Errorf("usage: hive config %s KEY VALUE [--dry-run] (quote a VALUE with spaces)", sub)
	}
	key := pos[0]
	segs, sch, err := lookupKey(key)
	if err != nil {
		return err
	}
	path, err := c.configPath()
	if err != nil {
		return err
	}
	var edit func(root *yaml.Node) error
	switch sub {
	case "set":
		v, err := parseValue(sch, key, pos[1])
		if err != nil {
			return err
		}
		n, err := valueNode(v)
		if err != nil {
			return err
		}
		edit = func(root *yaml.Node) error { return nodeSet(root, segs, n) }
	case "unset":
		edit = func(root *yaml.Node) error {
			if !nodeUnset(root, segs) {
				fmt.Fprintf(x.out, "%s is not set in %s\n", key, path)
			}
			return nil
		}
	case "add", "remove":
		if sch.kind() != "array" || sch.Items.resolve().kind() == "object" {
			if key == "guards.auto_answers" {
				return fmt.Errorf("%s holds rules: use hive config answer add|list|rm", key)
			}
			return fmt.Errorf("%s is not a list of values; use hive config set %s VALUE", key, key)
		}
		item, err := parseValue(sch.Items.resolve(), key+" item", pos[1])
		if err != nil {
			return err
		}
		edit = func(root *yaml.Node) error { return listEdit(x.out, root, segs, sch, sub, pos[1], item) }
	}
	wrote, err := x.editLocked(path, *dry, edit)
	if err == nil && wrote {
		fmt.Fprintf(x.out, "updated %s\n", path)
	}
	return err
}

// listEdit adds item to or removes it from the list at segs. A list that is
// not in the file starts from its schema default (guards.deny).
func listEdit(w io.Writer, root *yaml.Node, segs []string, sch *schemaNode, sub, raw string, item any) error {
	key := strings.Join(segs, ".")
	list := nodeAt(root, segs)
	if list == nil || list.Kind != yaml.SequenceNode {
		var start []any
		if d, ok := sch.Default.([]any); ok {
			start = d
			fmt.Fprintf(w, "%s is not set; starting from its default %v\n", key, d)
		}
		n, err := valueNode(start)
		if err != nil {
			return err
		}
		n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		if err := nodeSet(root, segs, n); err != nil {
			return err
		}
	}
	list = editAt(root, segs) // an alias stays as it is; this place gets its own list
	have := scalarList(list)
	i := slices.Index(have, raw)
	if sub == "add" {
		if i >= 0 {
			return fmt.Errorf("%q is already in %s", raw, key)
		}
		n, err := valueNode(item)
		if err != nil {
			return err
		}
		list.Content = append(list.Content, n)
		return nil
	}
	if i < 0 {
		return fmt.Errorf("%q is not in %s (it holds: %s)", raw, key, strings.Join(have, ", "))
	}
	list.Content = append(list.Content[:i], list.Content[i+1:]...)
	if len(list.Content) == 0 {
		if sch.Default == nil {
			nodeUnset(root, segs) // no list and an empty one mean the same
		} else {
			list.Style = yaml.FlowStyle // [] is not the default
		}
	}
	return nil
}

var autoAnswersKey = []string{"guards", "auto_answers"}

// configAnswer handles hive config answer add|list|rm for guards.auto_answers.
func (x cio) configAnswer(args []string) error {
	usage := errors.New("usage: hive config answer add --match REGEX (--keys K,K | --text TEXT) [--name ID] [--harness omp|agy] [--max-per-cell N] [--dry-run] | list [--json] | rm ID [--dry-run]")
	if len(args) == 0 {
		return usage
	}
	switch args[0] {
	case "add":
		c := newCommon("config answer add")
		var r AutoAnswerRule
		var keys string
		maxPer := 0
		c.fs.StringVar(&r.Match, "match", "", "")
		c.fs.StringVar(&keys, "keys", "", "")
		c.fs.StringVar(&r.Text, "text", "", "")
		c.fs.StringVar(&r.Name, "name", "", "")
		c.fs.StringVar(&r.Harness, "harness", "", "")
		c.fs.IntVar(&maxPer, "max-per-cell", 0, "")
		dry := c.fs.Bool("dry-run", false, "")
		pos, err := c.parse(args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 0 || r.Match == "" || (keys == "") == (r.Text == "") {
			return usage
		}
		if keys != "" {
			if r.Keys, err = splitList(keys); err != nil {
				return err
			}
		}
		if maxPer != 0 {
			r.MaxPerCell = &maxPer
		}
		path, err := c.configPath()
		if err != nil {
			return err
		}
		wrote, err := x.editLocked(path, *dry, func(root *yaml.Node) error {
			var names []string
			if list := nodeAt(root, autoAnswersKey); list != nil && list.Kind == yaml.SequenceNode {
				for _, item := range list.Content {
					if n := nodeAt(item, []string{"name"}); n != nil {
						names = append(names, n.Value)
					}
				}
			}
			if r.Name == "" {
				for i := 1; r.Name == "" || slices.Contains(names, r.Name); i++ {
					r.Name = "answer-" + strconv.Itoa(i)
				}
			} else if slices.Contains(names, r.Name) {
				return fmt.Errorf("an auto-answer named %q already exists (hive config answer list)", r.Name)
			}
			n, err := valueNode(r)
			if err != nil {
				return err
			}
			list := editAt(root, autoAnswersKey)
			if list == nil || list.Kind != yaml.SequenceNode {
				return nodeSet(root, autoAnswersKey, &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{n}})
			}
			list.Content = append(list.Content, n)
			return nil
		})
		if err == nil && wrote {
			fmt.Fprintf(x.out, "added auto-answer %s in %s\n", r.Name, path)
		}
		return err
	case "list":
		c := newCommon("config answer list")
		asJSON := c.fs.Bool("json", false, "")
		if _, err := c.parse(args[1:]); err != nil {
			return err
		}
		path, err := c.configPath()
		if err != nil {
			return err
		}
		raw, err := readRawConfig(path)
		if err != nil {
			return err
		}
		rules := raw.Guards.AutoAnswers
		if *asJSON {
			if rules == nil {
				rules = []AutoAnswerRule{}
			}
			enc := json.NewEncoder(x.out)
			enc.SetIndent("", "  ")
			return enc.Encode(rules)
		}
		if len(rules) == 0 {
			fmt.Fprintln(x.out, "no auto-answers (add one: hive config answer add --match REGEX --keys KEYS)")
			return nil
		}
		tw := tabwriter.NewWriter(x.out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tHARNESS\tMAX/CELL\tMATCH\tANSWER")
		for _, r := range rules {
			ans := "text: " + r.Text
			if len(r.Keys) > 0 {
				ans = "keys: " + strings.Join(r.Keys, ",")
			}
			h := r.Harness
			if h == "" {
				h = "any"
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", r.Name, h, r.MaxPerCellOrDefault(), r.Match, ans)
		}
		return tw.Flush()
	case "rm":
		c := newCommon("config answer rm")
		dry := c.fs.Bool("dry-run", false, "")
		pos, err := c.parse(args[1:])
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return usage
		}
		path, err := c.configPath()
		if err != nil {
			return err
		}
		wrote, err := x.editLocked(path, *dry, func(root *yaml.Node) error {
			list := nodeAt(root, autoAnswersKey)
			var names []string
			if list != nil {
				for i, item := range list.Content {
					n := nodeAt(item, []string{"name"})
					if n == nil {
						continue
					}
					if n.Value == pos[0] {
						if len(list.Content) == 1 {
							nodeUnset(root, autoAnswersKey)
						} else {
							nodeUnset(root, append(append([]string{}, autoAnswersKey...), strconv.Itoa(i)))
						}
						return nil
					}
					names = append(names, n.Value)
				}
			}
			if len(names) == 0 {
				return fmt.Errorf("no auto-answer %q: hive.yaml has none", pos[0])
			}
			if s := closestKey(pos[0], names); s != "" {
				return fmt.Errorf("no auto-answer %q; did you mean %q?", pos[0], s)
			}
			return fmt.Errorf("no auto-answer %q (ids: %s)", pos[0], strings.Join(names, ", "))
		})
		if err == nil && wrote {
			fmt.Fprintf(x.out, "removed auto-answer %s from %s\n", pos[0], path)
		}
		return err
	}
	return usage
}
