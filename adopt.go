package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type adoptOpts struct {
	Pane       string // herdr pane of the session that becomes the queen
	Name       string // project name for a new hive.yaml (default: repo directory name)
	Repo       string // default: git root of the session's directory
	ConfigPath string // default: the nearest hive.yaml, else <repo>/hive.yaml
}

// adopt turns a running agent session into the queen: it creates a minimal
// hive.yaml when none exists, registers the session as the queen bee, renames
// the Herdr agent to <project>-queen, and starts the keeper. The session keeps
// its own model and context.
func adopt(h Host, o adoptOpts) (cfgPath string, err error) {
	if o.Pane == "" {
		return "", fmt.Errorf("not inside a herdr pane (HERDR_PANE_ID is empty)")
	}
	info, err := h.AgentInfo(o.Pane)
	if err != nil {
		return "", err
	}
	kind := info.Kind()
	if !contains(harnesses, kind) {
		return "", fmt.Errorf("this session runs %q; hive supports %v", kind, harnesses)
	}
	repo := o.Repo
	if repo == "" {
		repo = info.CWD
		if top, err := h.Git(info.CWD, "rev-parse", "--show-toplevel"); err == nil && top != "" {
			repo = top
		}
	}
	repo = absPath(expandHome(repo))
	path := o.ConfigPath
	if path == "" {
		if p, err := FindConfig(repo); err == nil {
			path = p
		} else {
			path = filepath.Join(repo, "hive.yaml")
		}
	}
	path = absPath(path)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		name := o.Name
		if name == "" {
			name = defaultProjectName(repo)
			fmt.Printf("project name: %s (from directory %q; choose another with --name)\n", name, filepath.Base(repo))
		} else if !nameRe.MatchString(name) {
			return "", fmt.Errorf("--name %q is not a valid project name: %s; for example --name %s", name, nameRule, defaultProjectName(name))
		}
		raw := &Config{Version: 1, Project: name, Repo: repo, Workspace: info.WorkspaceID, Queen: BeeSpec{Harness: kind}}
		if kids, _ := (&Config{Repo: repo, Repos: []string{"auto"}}).SubRepos(); len(kids) > 0 {
			raw.Repos = []string{"auto"} // a meta-workspace: its child repos are gitignored
		}
		if err := writeConfig(path, raw); err != nil {
			return "", err
		}
		fmt.Printf("created %s\n", path)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		return "", err
	}
	if cfg.Queen.Harness != kind {
		return "", fmt.Errorf("%s says the queen runs %s, but this session runs %s", path, cfg.Queen.Harness, kind)
	}
	agent := cfg.Project + "-queen"
	err = Mutate(cfg.Project, path, true, func(st *State) error {
		if cur, ok := st.Bees["queen"]; ok && cur.Pane != info.PaneID {
			if _, err := h.AgentStatus(cur.Agent); err == nil {
				return fmt.Errorf("the queen already runs in pane %s; run `hive down` first", cur.Pane)
			}
		}
		if info.Agent != agent {
			if other, err := h.AgentInfo(agent); err == nil && other.PaneID != info.PaneID {
				return fmt.Errorf("agent %s is already running in pane %s; run `hive adopt` in that pane or `hive down` first", agent, other.PaneID)
			}
			if err := h.AgentRename(info.PaneID, agent); err != nil {
				return err
			}
		}
		st.Bees["queen"] = &Bee{
			Bee: "queen", Agent: agent, Harness: kind,
			Pane: info.PaneID, Tab: info.TabID, CWD: info.CWD, Started: time.Now().UTC(), Adopted: true,
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if err := ensureKeeper(h, cfg, path); err != nil {
		return "", err
	}
	fmt.Printf("queen: this session (%s, pane %s), project %s\n", kind, info.PaneID, cfg.Project)
	if added, err := ensureHiveDir(cfg.Repo, true); err != nil {
		fmt.Fprintf(os.Stderr, "hive: warning: %s: %v\n", hiveDirOf(cfg.Repo), err)
	} else {
		fmt.Printf("shared dir: %s (log, specs, reports, signals, out)\n", hiveDirOf(cfg.Repo))
		if added {
			fmt.Printf("added .hive/ to %s (commit it)\n", filepath.Join(cfg.Repo, ".gitignore"))
		}
	}
	return path, nil
}

var nonName = regexp.MustCompile(`[^a-z0-9_-]+`)

// nameRule says in words what nameRe accepts.
const nameRule = "it must start with a lowercase letter and have at most 32 characters of a-z, 0-9, _ and -"

// defaultProjectName derives a valid project name from a directory name:
// lowercase, invalid characters to "-", a "p-" prefix when it does not start
// with a letter, at most 32 characters.
func defaultProjectName(repo string) string {
	n := nonName.ReplaceAllString(strings.ToLower(filepath.Base(repo)), "-")
	n = strings.Trim(n, "-_")
	if n == "" {
		n = "hive"
	}
	if n[0] < 'a' || n[0] > 'z' {
		n = "p-" + n
	}
	if len(n) > 32 {
		n = strings.TrimRight(n[:32], "-_")
	}
	return n
}

// writeConfig validates raw (as hive would load it) and only then replaces path.
func writeConfig(path string, raw *Config) error {
	b, err := yaml.Marshal(raw)
	if err != nil {
		return err
	}
	b = append([]byte("# yaml-language-server: $schema=https://raw.githubusercontent.com/71zone/herdr-hive/main/schema/hive.schema.json\n"), b...)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if _, err := LoadConfig(tmp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%s not written: %s", path, strings.TrimPrefix(err.Error(), tmp+": "))
	}
	return os.Rename(tmp, path)
}

// readRawConfig reads hive.yaml without defaults, so a rewrite stays minimal.
func readRawConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func cmdAdopt(args []string) error {
	c := newCommon("adopt")
	name := c.fs.String("name", "", "")
	repo := c.fs.String("repo", "", "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	cfgPath := c.config
	if cfgPath == "" {
		cfgPath = os.Getenv("HIVE_CONFIG")
	}
	if _, err := adopt(realHost{}, adoptOpts{Pane: os.Getenv("HERDR_PANE_ID"), Name: *name, Repo: *repo, ConfigPath: cfgPath}); err != nil {
		return err
	}
	fmt.Print("\nNext: run `hive guard status` (if a hook framework is detected without a guard, run `hive guard install` and tell the human which file changed), add bees with `hive bee add`, then `hive up`. Briefing:\n\n")
	fmt.Print(briefText)
	return nil
}

// cmdBee handles `hive bee add NAME --harness H ...`: add or replace one bee in
// hive.yaml. The file is validated before it is replaced.
func cmdBee(args []string) error {
	if len(args) == 0 || args[0] != "add" {
		return fmt.Errorf("usage: hive bee add NAME --harness omp|agy [--model M] [--permissions yolo|ask] [--comb] [--dormant] [--reserve BEE] [--arg ARG]... [--thinking LEVEL]")
	}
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
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: hive bee add NAME --harness omp|agy [flags]")
	}
	if err := addThinkingArg(&spec, thinking); err != nil {
		return fmt.Errorf("bee %s not saved: %w", pos[0], err)
	}
	path, err := c.configPath()
	if err != nil {
		return err
	}
	raw, err := readRawConfig(path)
	if err != nil {
		return err
	}
	if raw.Bees == nil {
		raw.Bees = map[string]BeeSpec{}
	}
	raw.Bees[pos[0]] = spec
	if err := writeConfig(path, raw); err != nil {
		return err
	}
	// Warn about the bee just added, and about others only while the state has
	// not warned for them yet.
	warned := map[string]bool{}
	if st, err := View(raw.Project); err == nil {
		for b, ok := range st.SharedTreeWarnedBees {
			warned[b] = ok && b != pos[0]
		}
	}
	for _, w := range sharedTreeWarningsFromConfig(raw, false, warned) {
		fmt.Fprintln(os.Stderr, "hive: warning: shared_tree:", w)
	}
	names := make([]string, 0, len(raw.Bees))
	for n := range raw.Bees {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Printf("bee %s saved in %s (bees: %s)\n", pos[0], path, strings.Join(names, ", "))
	beeAddDriftNote(realHost{}, c, pos[0])
	return nil
}

// beeAddDriftNote warns when `hive bee add` replaced a bee whose pane is alive
// on another model: the new model applies only after a restart.
func beeAddDriftNote(h Host, c *common, name string) {
	cfg, _, err := c.load()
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
	if _, err := h.AgentStatus(w.Agent); err != nil {
		return // not alive: the next `hive up` starts it on the configured model
	}
	if running, configured, drift := modelDrift(cfg, w); drift {
		fmt.Fprintln(os.Stderr, "hive: note:", driftNote(name, running, configured))
	}
}

// addThinkingArg appends `--thinking LEVEL` to an omp bee's harness args. agy
// has no --thinking flag, so it is refused there instead of failing at spawn.
func addThinkingArg(spec *BeeSpec, level string) error {
	if level == "" {
		return nil
	}
	switch spec.Harness {
	case "omp":
	case "agy":
		return fmt.Errorf("--thinking is for omp bees; agy has no --thinking flag (set its reasoning effort with --arg --effort=LEVEL)")
	default:
		return fmt.Errorf("--thinking needs --harness omp")
	}
	if _, ok := thinkingArg(spec.Args); ok {
		return fmt.Errorf("--thinking is set twice: once with --thinking and once with --arg")
	}
	if !contains(ompThinkingLevels, level) {
		return fmt.Errorf("--thinking must be one of %s, got %q", strings.Join(ompThinkingLevels, ", "), level)
	}
	spec.Args = append(spec.Args, "--thinking", level)
	return nil
}
