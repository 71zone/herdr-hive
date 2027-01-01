package main

// hive doctor: one pass over the hive that reports what is wrong, one line
// per finding with its severity and the command that fixes it. It reuses the
// checks of hive status, comb list, guard status and config check. --fix
// applies only safe fixes: start the keeper, reinstall a stale skill, comb
// gc of orphan combs that are clean and fully merged, and restart an idle
// bee whose pane runs another model than hive.yaml (as hive bee sync).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	sevError = "error"
	sevWarn  = "warn"
	sevInfo  = "info"
)

// finding is one problem doctor found. Fix is the command that fixes it;
// Safe marks the fixes --fix applies. Fixed is what --fix did ("" = nothing).
type finding struct {
	Severity string `json:"severity"`
	Check    string `json:"check"`
	Message  string `json:"message"`
	Fix      string `json:"fix,omitempty"`
	Safe     bool   `json:"safe,omitempty"`
	Fixed    string `json:"fixed,omitempty"`

	apply func() (string, error) // the safe fix; nil for a hint
}

// skillTarget is one skills directory doctor compares with the embedded skill.
type skillTarget struct{ To, Dir string }

// doctorEnv is what one doctor run reads and changes, so tests can use a fake
// host, temp dirs and no network.
type doctorEnv struct {
	h            Host
	configPath   string
	configErr    error                              // resolving hive.yaml failed
	loadConfig   func(path string) (*Config, error) // LoadConfig; tests may hand a config in
	skills       []skillTarget
	updateNotice func() string
	ensureKeeper func(cfg *Config, path string, out io.Writer) error
}

func cmdDoctor(args []string) error {
	c := newCommon("doctor")
	fix := c.fs.Bool("fix", false, "")
	asJSON := c.fs.Bool("json", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return flagError{fmt.Errorf("unexpected argument %q", pos[0])}
	}
	env := doctorEnv{h: realHost{}, loadConfig: LoadConfig, updateNotice: func() string { return updateNotice(time.Now()) }}
	env.configPath, env.configErr = c.configPath()
	for _, to := range []string{"omp", "claude"} {
		env.skills = append(env.skills, skillTarget{To: to, Dir: expandHome(skillDirs[to])})
	}
	env.ensureKeeper = func(cfg *Config, path string, out io.Writer) error {
		return ensureKeeper(realHost{}, cfg, path, out)
	}
	return runDoctor(env, *fix, *asJSON, os.Stdout)
}

// runDoctor runs every check, applies the safe fixes with fix, prints the
// findings and returns an error when an error-level finding is left.
func runDoctor(env doctorEnv, fix, asJSON bool, out io.Writer) error {
	fs := doctorChecks(env)
	if fix {
		for _, f := range fs {
			if f.apply == nil {
				continue
			}
			did, err := f.apply()
			if err != nil {
				f.Message += fmt.Sprintf(" (--fix failed: %v)", err)
				continue
			}
			f.Fixed = did
		}
	}
	errs, warns, infos, fixed := 0, 0, 0, 0
	for _, f := range fs {
		switch {
		case f.Fixed != "":
			fixed++
		case f.Severity == sevError:
			errs++
		case f.Severity == sevWarn:
			warns++
		default:
			infos++
		}
	}
	if asJSON {
		list := make([]finding, len(fs))
		for i, f := range fs {
			list[i] = *f
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Findings []finding `json:"findings"`
			Errors   int       `json:"errors"`
			Warnings int       `json:"warnings"`
			Info     int       `json:"info"`
			Fixed    int       `json:"fixed"`
		}{list, errs, warns, infos, fixed}); err != nil {
			return err
		}
	} else {
		for _, f := range fs {
			fmt.Fprintln(out, f.line())
		}
		if len(fs) == 0 {
			fmt.Fprintln(out, "doctor: no problems found")
		} else {
			fmt.Fprintf(out, "doctor: %d %s, %d %s, %d info, %d fixed\n", errs, plural(errs, "error", "errors"), warns, plural(warns, "warning", "warnings"), infos, fixed)
		}
	}
	if errs > 0 {
		return fmt.Errorf("doctor: %d %s left", errs, plural(errs, "error-level finding", "error-level findings"))
	}
	return nil
}

// line is the text form of a finding: severity, check, message and the fix
// command, or what --fix did.
func (f *finding) line() string {
	if f.Fixed != "" {
		return fmt.Sprintf("fixed %s: %s; did: %s", f.Check, f.Message, f.Fixed)
	}
	s := fmt.Sprintf("%-5s %s: %s", f.Severity, f.Check, f.Message)
	if f.Fix != "" {
		s += "; fix: " + f.Fix
		if f.Safe {
			s += " (hive doctor --fix does it)"
		}
	}
	return s
}

func doctorChecks(env doctorEnv) []*finding {
	var fs []*finding
	add := func(sev, check, msg, fix string) *finding {
		f := &finding{Severity: sev, Check: check, Message: msg, Fix: fix}
		fs = append(fs, f)
		return f
	}
	cfg, st := doctorConfig(env, add)
	if cfg != nil {
		// hive down closes every bee and keeps the state: such a hive is not up.
		if st != nil && len(st.Bees) > 0 {
			doctorKeeper(env, cfg, st, add)
			doctorBees(env.h, cfg, st, add)
			add(sevInfo, "queen_watch", queenWatchStatus(cfg, st), "")
			if status, ok := noticeStatus(cfg, st, time.Now()); ok {
				add(sevInfo, "notices", status, "")
			} else {
				add(sevWarn, "notices", status, "restart the queen session")
			}
		} else if st != nil {
			add(sevInfo, "state", fmt.Sprintf("project %s is not up (no bee is open)", cfg.Project), "hive up")
		}
		if st != nil {
			doctorCells(cfg, st, add)
		}
		doctorCombs(env.h, cfg, st, add)
		if warns, err := guardWarnings(env.h, cfg); err == nil {
			for _, w := range warns {
				add(sevWarn, "guard", strings.TrimSuffix(strings.TrimPrefix(w, "hive: warning: "), "; run `hive guard install`"), "hive guard install")
			}
		}
	}
	doctorSkills(env.skills, add)
	if env.updateNotice != nil {
		if n := env.updateNotice(); n != "" {
			add(sevInfo, "update", strings.TrimSuffix(n, ": run `hive update`"), "hive update")
		}
	}
	return fs
}

type addFinding func(sev, check, msg, fix string) *finding

// doctorConfig loads hive.yaml (config check) and the state. A nil config
// stops the checks that need it; a nil state means the hive is not up.
func doctorConfig(env doctorEnv, add addFinding) (*Config, *State) {
	if env.configErr != nil {
		add(sevError, "config", env.configErr.Error(), "hive adopt")
		return nil, nil
	}
	cfg, err := env.loadConfig(env.configPath)
	if err != nil {
		add(sevError, "config", fmt.Sprintf("hive.yaml is invalid: %v", err), "hive config check -c "+env.configPath)
		return nil, nil
	}
	st, err := View(cfg.Project)
	if errors.Is(err, errNotUp) {
		add(sevInfo, "state", fmt.Sprintf("project %s is not up (no state in %s)", cfg.Project, projectDir(cfg.Project)), "hive up")
		return cfg, nil
	}
	if err != nil {
		add(sevError, "state", fmt.Sprintf("cannot read the state: %v", err), "")
		return cfg, nil
	}
	if err := ownState(st, env.configPath); err != nil {
		add(sevError, "state", err.Error(), "") // a --fix would change the other hive
		return cfg, nil
	}
	return cfg, st
}

// doctorKeeper reports a hive that is up without a live keeper; the fix
// starts one as hive up --keeper-only does.
func doctorKeeper(env doctorEnv, cfg *Config, st *State, add addFinding) {
	if st == nil || keeperPID(cfg.Project) != 0 {
		return
	}
	msg := "keeper is not running, so no cell is dispatched or checked"
	if b, err := os.ReadFile(pidPath(cfg.Project)); err == nil {
		msg += fmt.Sprintf(" (stale pid %s in %s)", strings.TrimSpace(string(b)), pidPath(cfg.Project))
	}
	f := add(sevError, "keeper", msg, "hive up --keeper-only")
	if env.ensureKeeper == nil {
		return
	}
	f.Safe = true
	f.apply = func() (string, error) {
		var b bytes.Buffer
		if err := env.ensureKeeper(cfg, env.configPath, &b); err != nil {
			return "", err
		}
		return strings.Join(strings.Fields(b.String()), " "), nil
	}
}

// doctorBees reports bee panes that are gone, configured bees that are not
// running, state bees no longer in hive.yaml, model drift, missing, stale
// (behind main) and dirty idle combs.
func doctorBees(h Host, cfg *Config, st *State, add addFinding) {
	for _, name := range append([]string{"queen"}, sortedKeys(cfg.Bees)...) {
		spec, _ := cfg.BeeByName(name)
		if _, ok := st.Bees[name]; !ok && !spec.Dormant {
			add(sevWarn, "bee", fmt.Sprintf("%s is in hive.yaml but not running", name), "hive spawn "+name)
		}
	}
	for _, name := range sortedBees(st) {
		w := st.Bees[name]
		if _, ok := cfg.BeeByName(name); !ok {
			add(sevWarn, "bee", fmt.Sprintf("%s is in the state but no longer in hive.yaml", name), "hive rm "+name)
		}
		status, err := h.AgentStatus(w.Agent)
		if err != nil {
			add(sevError, "bee", fmt.Sprintf("the pane of %s (agent %s) is gone", name, w.Agent), "hive spawn "+name)
		}
		if w.Comb != "" && !isDir(w.Comb) {
			add(sevError, "comb", fmt.Sprintf("comb %s of %s is missing", w.Comb, name), fmt.Sprintf("hive rm %s && hive spawn %s", name, name))
			continue
		}
		if err != nil {
			continue
		}
		if restored(h, w) {
			msg := name + " " + restoredWhat
			switch {
			case name == "queen":
				add(sevWarn, "restored", msg, "restart her pane")
			case (status != "idle" && status != "done") || verifying(st, name):
				add(sevWarn, "restored", msg+"; it is working", "hive bee sync "+name)
			default:
				f := add(sevWarn, "restored", msg, "hive bee sync "+name)
				f.Safe, f.apply = true, func() (string, error) { return doctorSyncModel(h, cfg, name) }
			}
		} else if running, configured, drift := modelDrift(h, cfg, w); drift {
			msg := fmt.Sprintf("%s runs %s; hive.yaml: %s", name, modelName(running), modelName(configured))
			switch {
			case name == "queen":
				add(sevWarn, "model", msg, "hive reset "+name)
			case beeWorking(h, st, w):
				add(sevWarn, "model", msg+"; "+workingDrift(name), "hive bee sync "+name)
			default:
				f := add(sevWarn, "model", msg, "hive reset "+name)
				f.Safe, f.apply = true, func() (string, error) { return doctorSyncModel(h, cfg, name) }
			}
		}
		if n := combNote(cfg, st, w); n != "" {
			add(sevWarn, "comb", n, "hive reset "+name)
		}
		if w.Comb == "" {
			continue
		}
		if bs := combBehind(h, w); len(bs) > 0 {
			add(sevWarn, "comb", fmt.Sprintf("comb of %s is behind main: %s", name, behindText(bs)), "hive comb sync "+name)
		}
		if (status == "idle" || status == "done") && !beeBusy(st, name) {
			if _, dirty, _ := statusRepos(h, cfg, w); dirty != "0" && dirty != "?" {
				n, _ := strconv.Atoi(dirty)
				add(sevWarn, "comb", fmt.Sprintf("comb of %s has %s uncommitted while no cell runs", name, nFiles(n)), "hive read "+name)
			}
		}
	}
}

// doctorCells reports open cells whose bee is not in hive.yaml, and running
// cells whose bee is not in the state.
func doctorCells(cfg *Config, st *State, add addFinding) {
	for _, t := range st.Cells {
		if t.Status != CellTodo && t.Status != CellRunning && t.Status != CellBlocked {
			continue
		}
		if _, ok := cfg.BeeByName(t.Bee); !ok {
			add(sevError, "cell", fmt.Sprintf("%s cell #%d is for bee %s, which is not in hive.yaml", t.Status, t.ID, t.Bee), fmt.Sprintf("hive cell cancel %d", t.ID))
			continue
		}
		// A cell still running when hive down closed its bee waits for hive up.
		if _, ok := st.Bees[t.Bee]; !ok && t.Status == CellRunning && len(st.Bees) > 0 {
			add(sevError, "cell", fmt.Sprintf("running cell #%d is for bee %s, which is not in the state", t.ID, t.Bee), "hive spawn "+t.Bee)
		}
	}
}

// doctorCombs reports orphan combs (comb list): fully merged and clean ones
// are removed by the safe fix (comb gc without --force).
func doctorCombs(h Host, cfg *Config, st *State, add addFinding) {
	combs, err := findCombs(h, cfg, st)
	if err != nil {
		add(sevWarn, "comb", fmt.Sprintf("cannot list combs: %v", err), "hive comb list")
		return
	}
	type gcFinding struct {
		f   *finding
		dir string
	}
	var gc []gcFinding
	for _, cb := range combs {
		if combOwner(st, cb.Dir) != "" {
			continue
		}
		var risk, dirty, broken int
		parts := combParts(h, cfg, cb.Dir, cb.Branch)
		for _, p := range parts {
			switch {
			case p.Err != "":
				broken++
			case len(p.Unmerged) > 0:
				risk += len(p.Unmerged)
			}
			if p.Dirty {
				dirty++
			}
		}
		what := fmt.Sprintf("orphan comb %s (bee %s)", cb.Dir, cb.Bee)
		var lost []string
		if broken+risk+dirty == 0 {
			if lost, err = lostOnRemove(h, combDirs(parts)); err != nil {
				broken++
			}
		}
		gcCmd := "hive comb gc"
		if st == nil {
			gcCmd = "hive up, then hive comb gc" // without a state comb gc refuses
		}
		switch {
		case broken > 0:
			add(sevWarn, "comb", what+" cannot be checked", "hive comb list")
		case risk > 0:
			add(sevWarn, "comb", fmt.Sprintf("%s holds %s not on main; merge or drop them, then gc removes it", what, nCommits(risk)), gcCmd)
		case dirty > 0:
			add(sevWarn, "comb", what+" is merged but has uncommitted changes", gcCmd+" --force")
		case len(lost) > 0:
			add(sevWarn, "comb", fmt.Sprintf("%s is merged but holds gitignored files that removal deletes: %s", what, strings.Join(lost, ", ")), gcCmd+" --force")
		default:
			gc = append(gc, gcFinding{add(sevWarn, "comb", what+" is fully merged", gcCmd), cb.Dir})
		}
	}
	if len(gc) == 0 || st == nil {
		return
	}
	// One comb gc removes every merged clean orphan; the first finding runs
	// it, the others read its result.
	var res string
	var resErr error
	ran := false
	run := func() {
		if ran {
			return
		}
		ran = true
		unlock, err := lockProject(cfg.Project)
		if err != nil {
			resErr = err
			return
		}
		defer unlock()
		cur, err := loadState(cfg.Project)
		if err != nil {
			resErr = err
			return
		}
		var b bytes.Buffer
		resErr = combGC(h, cfg, cur, false, &b)
		res = b.String()
	}
	for _, g := range gc {
		dir := g.dir
		g.f.Safe = true // only with an apply: never without a state
		g.f.apply = func() (string, error) {
			run()
			if isDir(dir) {
				if resErr != nil {
					return "", resErr
				}
				return "", fmt.Errorf("comb gc kept it")
			}
			for _, l := range nonEmptyLines(res) {
				if strings.HasPrefix(l, "removed comb "+dir+" ") {
					return "hive comb gc: " + l, nil
				}
			}
			return "hive comb gc removed it", nil
		}
	}
}

// doctorSkills compares each installed herdr-hive skill with the one this
// binary carries; the safe fix installs it again.
func doctorSkills(targets []skillTarget, add addFinding) {
	installed := 0
	for _, t := range targets {
		p := filepath.Join(t.Dir, "herdr-hive", "SKILL.md")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		installed++
		ext := noticeExtensionPath(t.To, t.Dir)
		e, extErr := os.ReadFile(ext)
		if string(b) == skillText && (ext == "" || (extErr == nil && string(e) == noticeExtension)) {
			continue
		}
		stale := "installed skill " + p + " differs from the skill"
		if string(b) == skillText {
			stale = "notice extension " + ext + " is missing or differs from the one"
		}
		f := add(sevWarn, "skill", fmt.Sprintf("%s of this hive binary (%s)", stale, version), "hive skill install --to "+t.To)
		f.Safe = true
		dir := t.Dir
		f.apply = func() (string, error) {
			p, err := installSkillFor(t.To, dir)
			if err != nil {
				return "", err
			}
			return "installed " + p, nil
		}
	}
	if installed == 0 && len(targets) > 0 {
		add(sevInfo, "skill", "the herdr-hive skill is not installed, so agents do not learn the hive flow", "hive skill install")
	}
}

// doctorSyncModel is the --fix of a model or restored finding: hive bee sync
// NAME. A bee that is working now is left as it is and the fix fails with why.
func doctorSyncModel(h Host, cfg *Config, name string) (string, error) {
	var line string
	err := Mutate(cfg.Project, "", false, func(st *State) error {
		w, err := beeOf(st, name)
		if err != nil {
			return err
		}
		if restored(h, w) {
			line, err = syncRestored(h, cfg, st, w)
			return err
		}
		running, configured, drift := modelDrift(h, cfg, w)
		if !drift {
			line = name + " runs the model hive.yaml sets now"
			return nil
		}
		line, err = syncBee(h, cfg, st, w, running, configured)
		return err
	})
	if err == nil && !strings.HasPrefix(line, "restarted ") && !strings.HasPrefix(line, name+" runs the model") {
		return "", errors.New(line)
	}
	return line, err
}
