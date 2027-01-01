package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the on-disk hive.yaml. Keep in sync with schema/hive.schema.json.
type Config struct {
	Version     int                 `yaml:"version"`
	Project     string              `yaml:"project"`
	Repo        string              `yaml:"repo"`
	Workspace   string              `yaml:"workspace,omitempty"`
	Repos       []string            `yaml:"repos,omitempty"` // child repos under repo (relative paths, or "auto"), also when gitignored; absolute or ~/ paths are external repos
	Combs       Combs               `yaml:"combs,omitempty"`
	Queen       BeeSpec             `yaml:"queen"`
	Bees        map[string]BeeSpec  `yaml:"bees,omitempty"`
	Quota       map[string][]string `yaml:"quota,omitempty"` // harness -> extra out-of-quota regexes
	ContextGate *bool               `yaml:"context_gate,omitempty"`
	Guards      Guards              `yaml:"guards,omitempty"`
	Queens      Queens              `yaml:"queens,omitempty"`
	Release     ReleaseConfig       `yaml:"release,omitempty"`
	Routes      map[string]string   `yaml:"routes,omitempty"` // cell kind -> bee; hive cell add --kind KIND picks the bee
	Cells       CellsConfig         `yaml:"cells,omitempty"`
}

// CellsConfig is the cells: section of hive.yaml.
type CellsConfig struct {
	// Preamble is a file whose text hive cell add puts before every cell's
	// spec. Unset: .hive/specs/_common.md when it exists.
	Preamble string `yaml:"preamble,omitempty"`
}

const (
	defaultVerifyTimeoutS       = 300
	defaultCommitFormat         = `^(feat|fix|docs|chore|refactor|test|perf|build|ci|style)(\([^)]+\))?!?: [a-z]`
	defaultMaxFileMB            = 5.0
	defaultCellTimeoutMin       = 30
	defaultStallMin             = 10
	defaultQuietS               = 30
	defaultAskAfterS            = 10
	defaultAskRemindMin         = 10
	defaultAutoAnswerMaxPerCell = 2
	defaultScheduleMaxPerHour   = 6
	defaultDigestS              = 20
	defaultNoticeQuietS         = 60
	defaultSlowFactor           = 3.0
)

type AutoAnswerRule struct {
	Name       string   `yaml:"name"`
	Harness    string   `yaml:"harness,omitempty"`
	Match      string   `yaml:"match"`
	Keys       []string `yaml:"keys,omitempty"`
	Text       string   `yaml:"text,omitempty"`
	MaxPerCell *int     `yaml:"max_per_cell,omitempty"`
}

func (r AutoAnswerRule) MaxPerCellOrDefault() int {
	if r.MaxPerCell != nil {
		return *r.MaxPerCell
	}
	return defaultAutoAnswerMaxPerCell
}

var defaultGuardDeny = []string{"hive.yaml", "lefthook-local.*", ".husky/**"}

type Guards struct {
	Verify         string              `yaml:"verify,omitempty"`
	VerifyTimeoutS *int                `yaml:"verify_timeout_s,omitempty"`
	Allow          []string            `yaml:"allow,omitempty"`
	Deny           []string            `yaml:"deny,omitempty"`
	CommitFormat   *string             `yaml:"commit_format,omitempty"`
	MaxFileMB      *float64            `yaml:"max_file_mb,omitempty"`
	Secrets        *bool               `yaml:"secrets,omitempty"`
	SecretAllow    []string            `yaml:"secret_allow,omitempty"`
	CellTimeoutMin *int                `yaml:"cell_timeout_min,omitempty"`
	StallMin       *int                `yaml:"stall_min,omitempty"`
	Busy           map[string][]string `yaml:"busy,omitempty"`
	QuietS         *int                `yaml:"quiet_s,omitempty"`
	AskAfterS      *int                `yaml:"ask_after_s,omitempty"`
	AskRemindMin   *int                `yaml:"ask_remind_min,omitempty"`
	AutoAnswers    []AutoAnswerRule    `yaml:"auto_answers,omitempty"`
	SharedTree     *bool               `yaml:"shared_tree,omitempty"`
	LegacyDir      *bool               `yaml:"legacy_dir,omitempty"`
	// ScheduleMaxPerHour caps the messages (or cells) one hive every/at job
	// sends in any hour.
	ScheduleMaxPerHour *int `yaml:"schedule_max_per_hour,omitempty"`
	// DigestS is the window in seconds that merges keeper notices for the
	// queen into one message (0 turns merging off).
	DigestS *int `yaml:"digest_s,omitempty"`
	// Notices is how notices reach an omp queen: queue (the default, through
	// the hive omp extension) or prompt (typed into her chat).
	Notices string `yaml:"notices,omitempty"`
	// NoticeQuietS is how long the human must be quiet before a notice that
	// needs action starts a turn.
	NoticeQuietS *int `yaml:"notice_quiet_s,omitempty"`
	// ContextDefault is the context policy after a cell when neither the cell
	// (--context) nor the bee (bees.<bee>.context) sets one: keep, compact,
	// reset or auto. "" leaves the decision to the queen.
	ContextDefault string `yaml:"context_default,omitempty"`
	// SlowFactor tells the queen once when a running cell has run this many
	// times the median of the bee's last done cells (0 turns it off).
	SlowFactor *float64 `yaml:"slow_factor,omitempty"`
	// QueenWatch warns the queen when she makes too many tool calls in a
	// row without a cell (queenwatch.go).
	QueenWatch *QueenWatchConfig `yaml:"queen_watch,omitempty"`
	// BeeCommands is deny (the default) or allow: whether bee sessions may
	// run the queen's commands (beeguard.go).
	BeeCommands string `yaml:"bee_commands,omitempty"`
}

func (c *Config) CellTimeout() time.Duration {
	m := defaultCellTimeoutMin
	if c != nil && c.Guards.CellTimeoutMin != nil {
		m = *c.Guards.CellTimeoutMin
	}
	if m <= 0 {
		return 0
	}
	return time.Duration(m) * time.Minute
}

func (c *Config) StallTimeout() time.Duration {
	m := defaultStallMin
	if c != nil && c.Guards.StallMin != nil {
		m = *c.Guards.StallMin
	}
	if m <= 0 {
		return 0
	}
	return time.Duration(m) * time.Minute
}

func (c *Config) QuietTimeout() time.Duration {
	s := defaultQuietS
	if c != nil && c.Guards.QuietS != nil {
		s = *c.Guards.QuietS
	}
	if s <= 0 {
		return 0
	}
	return time.Duration(s) * time.Second
}

func (c *Config) AskAfter() time.Duration {
	s := defaultAskAfterS
	if c != nil && c.Guards.AskAfterS != nil {
		s = *c.Guards.AskAfterS
	}
	if s <= 0 {
		return 0
	}
	return time.Duration(s) * time.Second
}

func (c *Config) AskRemind() time.Duration {
	m := defaultAskRemindMin
	if c != nil && c.Guards.AskRemindMin != nil {
		m = *c.Guards.AskRemindMin
	}
	if m <= 0 {
		return 0
	}
	return time.Duration(m) * time.Minute
}

// DigestWindow is how long the keeper holds non-urgent notices for the
// queen before it sends them as one digest; zero sends each at once.
func (c *Config) DigestWindow() time.Duration {
	s := defaultDigestS
	if c != nil && c.Guards.DigestS != nil {
		s = *c.Guards.DigestS
	}
	if s <= 0 {
		return 0
	}
	return time.Duration(s) * time.Second
}

const (
	noticeQueue  = "queue"
	noticePrompt = "prompt"
)

var noticeModes = []string{noticeQueue, noticePrompt}

// NoticeMode is guards.notices, default queue.
func (c *Config) NoticeMode() string {
	if c != nil && c.Guards.Notices != "" {
		return c.Guards.Notices
	}
	return noticeQueue
}

// NoticeQuietS is guards.notice_quiet_s, default 60.
func (c *Config) NoticeQuietS() int {
	if c != nil && c.Guards.NoticeQuietS != nil {
		return *c.Guards.NoticeQuietS
	}
	return defaultNoticeQuietS
}

func (c *Config) SharedTreeEnabled() bool {
	if c != nil && c.Guards.SharedTree != nil {
		return *c.Guards.SharedTree
	}
	return true
}

// ScheduleMaxPerHour is the per-job cap on scheduled messages and cells in
// any hour.
func (c *Config) ScheduleMaxPerHour() int {
	if c != nil && c.Guards.ScheduleMaxPerHour != nil {
		return *c.Guards.ScheduleMaxPerHour
	}
	return defaultScheduleMaxPerHour
}

// LegacyDirGuard reports whether the keeper rejects bee writes into .orca/:
// guards.legacy_dir when set, else on only once `hive migrate orca` ran in
// the project (it leaves .orca/MOVED.md).
func (c *Config) LegacyDirGuard() bool {
	if c == nil {
		return false
	}
	if c.Guards.LegacyDir != nil {
		return *c.Guards.LegacyDir
	}
	_, err := os.Stat(filepath.Join(c.Repo, legacyDirName, "MOVED.md"))
	return err == nil
}

// beeSharedTree reports whether shared_tree warnings apply to one bee: the
// global guards.shared_tree switch and the bee's own shared_tree must both
// not be false. A bee missing from hive.yaml follows the global switch.
func (c *Config) beeSharedTree(bee string) bool {
	if !c.SharedTreeEnabled() {
		return false
	}
	if c == nil {
		return true
	}
	if spec, ok := c.Bees[bee]; ok && spec.SharedTree != nil {
		return *spec.SharedTree
	}
	return true
}

func (c *Config) VerifyTimeout() time.Duration {
	if c != nil && c.Guards.VerifyTimeoutS != nil && *c.Guards.VerifyTimeoutS > 0 {
		return time.Duration(*c.Guards.VerifyTimeoutS) * time.Second
	}
	return defaultVerifyTimeoutS * time.Second
}

func (c *Config) GuardDeny() []string {
	if c == nil || c.Guards.Deny == nil {
		return append([]string(nil), defaultGuardDeny...)
	}
	return c.Guards.Deny
}

func (c *Config) CommitFormatPattern() string {
	if c == nil || c.Guards.CommitFormat == nil {
		return defaultCommitFormat
	}
	return *c.Guards.CommitFormat
}

func (c *Config) MaxFileBytes() int64 {
	mb := defaultMaxFileMB
	if c != nil && c.Guards.MaxFileMB != nil {
		mb = *c.Guards.MaxFileMB
	}
	if mb <= 0 {
		return 0
	}
	return int64(mb * 1024 * 1024)
}

func (c *Config) SecretsEnabled() bool {
	return c == nil || c.Guards.Secrets == nil || *c.Guards.Secrets
}

// ContextGateEnabled reports whether the post-cell context gate is active
// (default true when context_gate is omitted in hive.yaml).
func (c *Config) ContextGateEnabled() bool {
	return c == nil || c.ContextGate == nil || *c.ContextGate
}

type Combs struct {
	Root  string   `yaml:"root,omitempty"`
	Base  string   `yaml:"base,omitempty"`
	Setup Commands `yaml:"setup,omitempty"` // run once in each repo dir of a new comb
}

// Queens configures how this hive sees the queens of other hives in Herdr
// (hive queens, hive tell --queens).
type Queens struct {
	Ignore []string `yaml:"ignore,omitempty"` // agent names hive queens and tell --queens skip
}

// Commands is one shell command or a list of them in hive.yaml.
type Commands []string

func (c *Commands) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*c = nil
		if n.Tag != "!!null" {
			*c = Commands{n.Value}
		}
		return nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return fmt.Errorf("combs.setup (line %d): want a command or a list of commands", n.Line)
	}
	*c = list
	return nil
}

type BeeSpec struct {
	Harness     string   `yaml:"harness"`
	Model       string   `yaml:"model,omitempty"`
	Args        []string `yaml:"args,omitempty"`
	Permissions string   `yaml:"permissions,omitempty"` // yolo | ask
	Comb        bool     `yaml:"comb,omitempty"`
	Dormant     bool     `yaml:"dormant,omitempty"`
	Reserve     string   `yaml:"reserve,omitempty"`
	Verify      *string  `yaml:"verify,omitempty"`
	Context     string   `yaml:"context,omitempty"`     // keep | compact | reset after each cell, applied by the keeper; "" = ask the queen
	SharedTree  *bool    `yaml:"shared_tree,omitempty"` // false: no shared_tree warning for this bee (e.g. a read-only bee)
	Budget      *Budget  `yaml:"budget,omitempty"`      // daily cap on the bee's cells and cell minutes; nil = none
}

var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	harnesses = []string{"agy", "omp"}
	// contextPolicies are the values of bees.<bee>.context, guards.context_default
	// and hive cell add --context.
	contextPolicies = []string{"keep", "compact", "reset", contextAuto}
)

// ompThinkingLevels are the values of omp --thinking (omp --help).
var ompThinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max", "auto"}

// thinkingArg returns the value of a --thinking or --thinking=V harness arg.
func thinkingArg(args []string) (value string, ok bool) {
	for i, a := range args {
		if a == "--thinking" {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", true
		}
		if v, found := strings.CutPrefix(a, "--thinking="); found {
			return v, true
		}
	}
	return "", false
}

// thinkingArgError checks a --thinking harness arg: omp takes one of
// ompThinkingLevels and agy has none (its reasoning flag is --effort).
func thinkingArgError(harness string, args []string) string {
	v, ok := thinkingArg(args)
	switch {
	case !ok:
		return ""
	case harness == "agy":
		return "agy has no --thinking flag (its reasoning flag is --effort=LEVEL)"
	case harness == "omp" && !contains(ompThinkingLevels, v):
		return fmt.Sprintf("--thinking must be one of %s, got %q", strings.Join(ompThinkingLevels, ", "), v)
	}
	return ""
}

func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var c Config
	if err := dec.Decode(&c); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: empty file", path)
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	c.Repo = expandHome(c.Repo)
	for i, r := range c.Repos {
		c.Repos[i] = expandHome(r)
	}
	if c.Combs.Root == "" {
		c.Combs.Root = "~/Projects/.combs"
	}
	c.Combs.Root = expandHome(c.Combs.Root)
	if c.Combs.Base == "" {
		c.Combs.Base = "HEAD"
	}
	apply := func(r *BeeSpec) {
		if r.Permissions == "" {
			r.Permissions = "yolo"
		}
	}
	apply(&c.Queen)
	for k, r := range c.Bees {
		apply(&r)
		c.Bees[k] = r
	}
	if c.Guards.VerifyTimeoutS == nil {
		v := defaultVerifyTimeoutS
		c.Guards.VerifyTimeoutS = &v
	}
	if c.Guards.Deny == nil {
		c.Guards.Deny = append([]string(nil), defaultGuardDeny...)
	}
	if c.Guards.CommitFormat == nil {
		f := defaultCommitFormat
		c.Guards.CommitFormat = &f
	}
	if c.Guards.MaxFileMB == nil {
		m := defaultMaxFileMB
		c.Guards.MaxFileMB = &m
	}
	if c.Guards.Secrets == nil {
		s := true
		c.Guards.Secrets = &s
	}
	if c.Guards.CellTimeoutMin == nil {
		v := defaultCellTimeoutMin
		c.Guards.CellTimeoutMin = &v
	}
	if c.Guards.StallMin == nil {
		v := defaultStallMin
		c.Guards.StallMin = &v
	}
}

func (c *Config) Validate() error {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if c.Version != 1 {
		add("version: must be 1, got %d", c.Version)
	}
	if !nameRe.MatchString(c.Project) {
		add("project: %q is invalid: %s (%s)", c.Project, nameRule, nameRe)
	}
	if c.Repo == "" {
		add("repo: required")
	} else if !filepath.IsAbs(c.Repo) {
		add("repo: must be an absolute path (or start with ~/)")
	}
	for _, r := range c.Repos {
		switch {
		case r == "auto":
		case filepath.IsAbs(r):
			if c.Repo != "" && pathInside(c.Repo, r) {
				add("repos: %q is inside repo; write it as a relative path", r)
			}
		case r == "" || strings.HasPrefix(filepath.Clean(r), ".."):
			add("repos: %q must be \"auto\", a relative path inside repo, or an absolute path (or ~/...) of an external repo", r)
		}
	}
	if !filepath.IsAbs(c.Combs.Root) {
		add("combs.root: must be an absolute path (or start with ~/)")
	}
	for _, s := range c.Combs.Setup {
		if strings.TrimSpace(s) == "" {
			add("combs.setup: a command must not be empty")
		}
	}
	check := func(where string, r BeeSpec) {
		if !contains(harnesses, r.Harness) {
			add("%s.harness: must be one of %v, got %q", where, harnesses, r.Harness)
		}
		if r.Permissions != "yolo" && r.Permissions != "ask" {
			add("%s.permissions: must be yolo or ask, got %q", where, r.Permissions)
		}
		if r.Context != "" && !contains(contextPolicies, r.Context) {
			add("%s.context: must be one of %v, got %q", where, contextPolicies, r.Context)
		}
		if msg := thinkingArgError(r.Harness, r.Args); msg != "" {
			add("%s.args: %s", where, msg)
		}
		if b := r.Budget; b != nil {
			if b.CellsPerDay < 0 {
				add("%s.budget.cells_per_day: must be >= 0, got %d", where, b.CellsPerDay)
			}
			if b.MinutesPerDay < 0 {
				add("%s.budget.minutes_per_day: must be >= 0, got %d", where, b.MinutesPerDay)
			}
		}
	}
	check("queen", c.Queen)
	if c.Queen.Comb || c.Queen.Dormant || c.Queen.Reserve != "" || c.Queen.Context != "" || c.Queen.Budget != nil {
		add("queen: comb, dormant, reserve, context and budget are not allowed")
	}
	names := make([]string, 0, len(c.Bees))
	for n := range c.Bees {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := c.Bees[n]
		if !nameRe.MatchString(n) {
			add("bees.%s: name must match %s", n, nameRe)
		}
		if n == "queen" {
			add("bees.queen: reserved name")
		}
		check("bees."+n, r)
		if r.Reserve != "" {
			if _, ok := c.Bees[r.Reserve]; !ok {
				add("bees.%s.reserve: unknown bee %q", n, r.Reserve)
			}
			if r.Reserve == n {
				add("bees.%s.reserve: cannot point to itself", n)
			}
		}
	}
	for _, k := range sortedKeys(c.Routes) {
		if !nameRe.MatchString(k) {
			add("routes.%s: kind must match %s", k, nameRe)
		}
		if _, ok := c.Bees[c.Routes[k]]; !ok {
			add("routes.%s: unknown bee %q (bees: %s)", k, c.Routes[k], strings.Join(sortedKeys(c.Bees), ", "))
		}
	}
	if c.Cells.Preamble != "" && strings.TrimSpace(c.Cells.Preamble) == "" {
		add("cells.preamble: must not be blank")
	}
	seenIgnore := map[string]bool{}
	for _, n := range c.Queens.Ignore {
		switch {
		case !strings.HasSuffix(n, queenSuffix) || n == queenSuffix:
			add("queens.ignore: %q is not a queen name (<project>%s)", n, queenSuffix)
		case seenIgnore[n]:
			add("queens.ignore: %q is listed twice", n)
		}
		seenIgnore[n] = true
	}
	if c.Release.TimeoutMin != nil && *c.Release.TimeoutMin < 1 {
		add("release.timeout_min: must be >= 1, got %d", *c.Release.TimeoutMin)
	}
	for h, pats := range c.Quota {
		if !contains(harnesses, h) {
			add("quota.%s: must be one of %v", h, harnesses)
		}
		for _, p := range pats {
			if _, err := regexp.Compile(p); err != nil {
				add("quota.%s: bad regex %q: %v", h, p, err)
			}
		}
	}
	if c.Guards.VerifyTimeoutS != nil && *c.Guards.VerifyTimeoutS <= 0 {
		add("guards.verify_timeout_s: must be > 0, got %d", *c.Guards.VerifyTimeoutS)
	}
	if c.Guards.ScheduleMaxPerHour != nil && *c.Guards.ScheduleMaxPerHour < 1 {
		add("guards.schedule_max_per_hour: must be >= 1, got %d", *c.Guards.ScheduleMaxPerHour)
	}
	if c.Guards.CommitFormat != nil && *c.Guards.CommitFormat != "" {
		if _, err := regexp.Compile(*c.Guards.CommitFormat); err != nil {
			add("guards.commit_format: bad regex %q: %v", *c.Guards.CommitFormat, err)
		}
	}
	if c.Guards.MaxFileMB != nil && *c.Guards.MaxFileMB < 0 {
		add("guards.max_file_mb: must be >= 0, got %v", *c.Guards.MaxFileMB)
	}
	if c.Guards.CellTimeoutMin != nil && *c.Guards.CellTimeoutMin < 0 {
		add("guards.cell_timeout_min: must be >= 0, got %d", *c.Guards.CellTimeoutMin)
	}
	if c.Guards.StallMin != nil && *c.Guards.StallMin < 0 {
		add("guards.stall_min: must be >= 0, got %d", *c.Guards.StallMin)
	}
	if c.Guards.QuietS != nil && *c.Guards.QuietS < 0 {
		add("guards.quiet_s: must be >= 0, got %d", *c.Guards.QuietS)
	}
	if c.Guards.AskAfterS != nil && *c.Guards.AskAfterS < 0 {
		add("guards.ask_after_s: must be >= 0, got %d", *c.Guards.AskAfterS)
	}
	if n := c.Guards.Notices; n != "" && !contains(noticeModes, n) {
		add("guards.notices: must be one of %v, got %q", noticeModes, n)
	}
	if c.Guards.NoticeQuietS != nil && *c.Guards.NoticeQuietS < 0 {
		add("guards.notice_quiet_s: must be >= 0, got %d", *c.Guards.NoticeQuietS)
	}
	if c.Guards.DigestS != nil && *c.Guards.DigestS < 0 {
		add("guards.digest_s: must be >= 0, got %d", *c.Guards.DigestS)
	}
	if c.Guards.BeeCommands != "" && !contains(beeCommandModes, c.Guards.BeeCommands) {
		add("guards.bee_commands: must be one of %v, got %q", beeCommandModes, c.Guards.BeeCommands)
	}
	if c.Guards.ContextDefault != "" && !contains(contextPolicies, c.Guards.ContextDefault) {
		add("guards.context_default: must be one of %v, got %q", contextPolicies, c.Guards.ContextDefault)
	}
	if c.Guards.SlowFactor != nil && *c.Guards.SlowFactor < 0 {
		add("guards.slow_factor: must be >= 0, got %v", *c.Guards.SlowFactor)
	}
	if c.Guards.AskRemindMin != nil && *c.Guards.AskRemindMin < 0 {
		add("guards.ask_remind_min: must be >= 0, got %d", *c.Guards.AskRemindMin)
	}
	validateQueenWatch(c, add)
	for h, pats := range c.Guards.Busy {
		if !contains(harnesses, h) {
			add("guards.busy.%s: must be one of %v", h, harnesses)
		}
		for _, p := range pats {
			if _, err := regexp.Compile(p); err != nil {
				add("guards.busy.%s: bad regex %q: %v", h, p, err)
			}
		}
	}
	seenRuleNames := map[string]bool{}
	for i, r := range c.Guards.AutoAnswers {
		prefix := fmt.Sprintf("guards.auto_answers[%d]", i)
		if strings.TrimSpace(r.Name) == "" {
			add("%s.name: is required", prefix)
		} else if seenRuleNames[r.Name] {
			add("%s.name: duplicate rule name %q", prefix, r.Name)
		} else {
			seenRuleNames[r.Name] = true
		}
		if r.Harness != "" && !contains(harnesses, r.Harness) {
			add("%s.harness: must be one of %v", prefix, harnesses)
		}
		if strings.TrimSpace(r.Match) == "" {
			add("%s.match: is required", prefix)
		} else if _, err := regexp.Compile(r.Match); err != nil {
			add("%s.match: bad regex %q: %v", prefix, r.Match, err)
		}
		hasKeys := len(r.Keys) > 0
		hasText := r.Text != ""
		switch {
		case hasKeys && hasText:
			add("%s: cannot set both keys and text", prefix)
		case !hasKeys && strings.TrimSpace(r.Text) == "":
			add("%s: must set either keys or text", prefix)
		case hasKeys:
			for ki, k := range r.Keys {
				if strings.TrimSpace(k) == "" {
					add("%s.keys[%d]: must not be empty", prefix, ki)
				}
			}
		}
		if r.MaxPerCell != nil && *r.MaxPerCell < 1 {
			add("%s.max_per_cell: must be >= 1, got %d", prefix, *r.MaxPerCell)
		}
	}
	for _, g := range c.Guards.Allow {
		if err := validateGlob(g); err != nil {
			add("guards.allow: bad glob %q: %v", g, err)
		}
	}
	for _, g := range c.Guards.Deny {
		if err := validateGlob(g); err != nil {
			add("guards.deny: bad glob %q: %v", g, err)
		}
	}
	for _, g := range c.Guards.SecretAllow {
		if err := validateGlob(g); err != nil {
			add("guards.secret_allow: bad glob %q: %v", g, err)
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n"))
	}
	return nil
}

func (c *Config) BeeByName(name string) (BeeSpec, bool) {
	if name == "queen" {
		return c.Queen, true
	}
	r, ok := c.Bees[name]
	return r, ok
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// FindConfig walks up from dir looking for hive.yaml.
func FindConfig(dir string) (string, error) {
	for {
		p := filepath.Join(dir, "hive.yaml")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no hive.yaml found in this directory or any parent (use --config)")
		}
		dir = parent
	}
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// Default out-of-quota screen patterns. agy's are copied from real screens: the
// error line ("Individual quota reached. ... Resets in 94h29m7s."), the choice
// dialog titled "Quota limit reached" and the banner it leaves when closed
// ("You've reached your Google AI Pro quota limit."). herdr reads the dialog as
// idle. "Out of AI credits" is the title of agy's other such dialog, taken from
// its binary. A title counts only at column 0 with the plan in parentheses, the
// banner only at column 0 with its ⚠ sign: a bee's own words, which agy
// indents, must not swarm it. omp has no fixed text: its TUI shows the raw
// provider message, so the omp patterns mirror the usage-limit phrasings omp's
// own classifier (pi-ai error/rate-limit.ts) treats as an exhausted account.
// Plain "rate limit" is left out on purpose: that is transient and omp retries
// it by itself.
var defaultQuota = map[string][]string{
	"agy": {
		`(?i)quota (reached|exceeded)`,
		`(?im)^(quota limit reached|out of AI credits) +\([^)\n]+\)[ \t\r]*$`,
		`(?im)^⚠ You've reached your [^.\n]+ quota limit\.`,
	},
	"omp": {
		`(?i)usage limit`,
		`(?i)quota (reached|exceeded|will reset)`,
		`(?i)exceeded your current quota`,
		`(?i)insufficient[_ ]quota`,
		`(?i)exhausted your capacity`,
		`(?i)(run|ran) out of credits|out of credits`,
		`(?i)spending[- ]limit`,
	},
}

var (
	resetsRe       = regexp.MustCompile(`(?i)(?:resets? in|reset after|try again in)\s+(~?\w+(?: (?:min(?:ute)?s?|hours?|days?))?)`)
	numberedLineRe = regexp.MustCompile(`^\d+\s+[+|:-]\s`)
)

var defaultBusy = map[string][]string{
	"agy": {`(?i)\b\d+ task\(s\)`},
	// omp: [unverified: no omp busy indicator captured]
}

// ScreenBusy reports whether the filtered tail of the bee's screen matches a
// per-harness busy indicator (such as a running background task).
func (c *Config) ScreenBusy(harness, screen string) bool {
	filtered := filterQuotaLines(screen)
	if filtered == "" {
		return false
	}
	pats := append([]string{}, defaultBusy[harness]...)
	if c != nil {
		pats = append(pats, c.Guards.Busy[harness]...)
	}
	for _, p := range pats {
		if p == "" {
			continue
		}
		if re, err := regexp.Compile(p); err == nil && re.MatchString(filtered) {
			return true
		}
	}
	return false
}

// QuotaHit reports whether screen text shows the harness is out of quota, and
// how long until the quota resets when the screen says so.
func (c *Config) QuotaHit(harness, screen string) (hit bool, resets string) {
	filtered := filterQuotaLines(screen)
	if filtered == "" {
		return false, ""
	}
	for _, p := range append(append([]string{}, defaultQuota[harness]...), c.Quota[harness]...) {
		if regexp.MustCompile(p).MatchString(filtered) {
			if m := resetsRe.FindStringSubmatch(filtered); m != nil {
				resets = m[1]
			}
			return true, resets
		}
	}
	return false, ""
}

// filterQuotaLines drops code fences, diffs, quoted tool output, and bee
// reply/list lines so quota words in normal output do not trigger a false swarm.
func filterQuotaLines(screen string) string {
	var out []string
	inFence := false
	for _, line := range strings.Split(screen, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || trim == "" || isNonErrorLine(trim) {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func isNonErrorLine(trim string) bool {
	for _, p := range []string{"+", "-", ">", "●", "⎿", "│", "├", "└", "┌", "diff --git ", "@@ "} {
		if strings.HasPrefix(trim, p) {
			return true
		}
	}
	return numberedLineRe.MatchString(trim)
}

// SubRepos returns the child repositories under Repo that bees also work in,
// as sorted relative paths. "auto" means every direct subdirectory that has
// its own .git, even when the parent repo gitignores it. External repos
// (absolute entries) are listed by ExtRepos instead.
func (c *Config) SubRepos() ([]string, error) {
	seen := map[string]bool{}
	var out []string
	add := func(r string) {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, e := range c.Repos {
		if filepath.IsAbs(e) {
			continue
		}
		if e != "auto" {
			e = filepath.Clean(e)
			if !hasGit(filepath.Join(c.Repo, e)) {
				return nil, fmt.Errorf("repos: %s is not a git repository", filepath.Join(c.Repo, e))
			}
			add(e)
			continue
		}
		ents, err := os.ReadDir(c.Repo)
		if err != nil {
			return nil, err
		}
		for _, d := range ents {
			if d.IsDir() && !strings.HasPrefix(d.Name(), ".") && hasGit(filepath.Join(c.Repo, d.Name())) {
				add(d.Name())
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// ExtRepo is a repository outside Repo that a bee also works in. Repo is the
// owning checkout; Dir is where the bee works on it (its comb worktree, or
// Repo itself for a bee without a comb).
type ExtRepo struct {
	Repo string `json:"repo"`
	Dir  string `json:"dir"`
}

// ExtRepos returns the external repositories of repos: (absolute entries),
// keyed by their directory name, which must not clash with a child repo or
// another external repo. Dir is the repository itself.
func (c *Config) ExtRepos() (map[string]ExtRepo, error) {
	var out map[string]ExtRepo
	children, err := c.SubRepos()
	if err != nil {
		return nil, err
	}
	for _, e := range c.Repos {
		if !filepath.IsAbs(e) {
			continue
		}
		e = filepath.Clean(e)
		if !hasGit(e) {
			return nil, fmt.Errorf("repos: %s is not a git repository", e)
		}
		name := filepath.Base(e)
		if prev, ok := out[name]; ok && prev.Repo != e {
			return nil, fmt.Errorf("repos: external repos %s and %s share the name %q", prev.Repo, e, name)
		}
		if contains(children, name) {
			return nil, fmt.Errorf("repos: external repo %s has the same name as child repo %q", e, name)
		}
		if out == nil {
			out = map[string]ExtRepo{}
		}
		out[name] = ExtRepo{Repo: e, Dir: e}
	}
	return out, nil
}

// WorkRepos lists every repo besides the main one that a bee without a comb
// works in: child repos (relative names) then external repos (their names, in
// ext), each sorted.
func (c *Config) WorkRepos() (subs []string, ext map[string]ExtRepo, err error) {
	if subs, err = c.SubRepos(); err != nil {
		return nil, nil, err
	}
	if ext, err = c.ExtRepos(); err != nil {
		return nil, nil, err
	}
	return append(subs, sortedKeys(ext)...), ext, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// pathInside reports whether p is root or below it.
func pathInside(root, p string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}
