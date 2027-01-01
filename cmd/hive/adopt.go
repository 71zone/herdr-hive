package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
		path = adoptConfig(repo, o)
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
		// Refuse a taken name before a hive.yaml with it is written.
		if st, err := loadState(name); err == nil {
			if err := otherHive(st, path, repo); err != nil {
				return "", err
			}
		} else if !errors.Is(err, errNotUp) {
			return "", err
		}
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
	if o.Name != "" && o.Name != cfg.Project {
		return "", fmt.Errorf("%s says project %s, not --name %s: change project: there, or drop --name", path, cfg.Project, o.Name)
	}
	if o.Repo != "" && !samePath(cfg.Repo, repo) {
		return "", fmt.Errorf("%s says repo %s, not --repo %s: change repo: there, or drop --repo", path, cfg.Repo, repo)
	}
	if cfg.Queen.Harness != kind {
		return "", fmt.Errorf("%s says the queen runs %s, but this session runs %s", path, cfg.Queen.Harness, kind)
	}
	agent := cfg.Project + "-queen"
	err = Mutate(cfg.Project, path, true, func(st *State) error {
		if info.Name != agent {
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
	if err := ensureKeeper(h, cfg, path, os.Stdout); err != nil {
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

// adoptConfig is the hive.yaml adopt uses for repo: the nearest one in repo or
// above it, else a new one in repo. One above repo is the hive of another
// folder (a meta-workspace, seen from its child repo), so a --name or --repo it
// does not match asks for a hive of repo itself.
func adoptConfig(repo string, o adoptOpts) string {
	own := filepath.Join(repo, "hive.yaml")
	found, err := FindConfig(repo)
	if err != nil {
		return own
	}
	if found == own {
		return found
	}
	above, err := readRawConfig(found)
	if err != nil {
		return found // LoadConfig reports it
	}
	if (o.Name != "" && o.Name != above.Project) || (o.Repo != "" && !samePath(expandHome(above.Repo), repo)) {
		return own
	}
	if o.Name == "" {
		fmt.Printf("using %s (project %s) from a parent folder; for a hive of %s only, run hive adopt --name NAME\n", found, above.Project, repo)
	}
	return found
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
