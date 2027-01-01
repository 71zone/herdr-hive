package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// Schedule job kinds: hive every, hive at WHEN and hive at --cron.
const (
	jobEvery = "every"
	jobAt    = "at"
	jobCron  = "cron"
)

const (
	// scheduleFloor is the shortest interval of a repeating job.
	scheduleFloor = time.Minute
	// scheduleMissGrace is how late a repeat may fire. A repeat later than
	// this (the keeper was down) skips to its next time instead: missed
	// repeats never backfill.
	scheduleMissGrace = 2 * time.Minute
)

// Job is one scheduled message or cell (hive every, hive at). It lives in
// state.json, so it survives a keeper restart.
type Job struct {
	ID      int       `json:"id"`
	Kind    string    `json:"kind"`              // every | at | cron
	EveryS  int64     `json:"every_s,omitempty"` // every: the interval in seconds
	Cron    string    `json:"cron,omitempty"`    // cron: "m h dom mon dow", local time
	When    string    `json:"when,omitempty"`    // --when: sh -c command run at each fire
	Dir     string    `json:"dir,omitempty"`     // where --when runs: the directory hive every/at ran in
	Tell    string    `json:"tell,omitempty"`    // --tell: queen or a bee
	Text    string    `json:"text,omitempty"`    // the message
	Cell    *JobCell  `json:"cell,omitempty"`    // --cell: add this cell instead of a message
	Next    time.Time `json:"next"`              // next fire
	Paused  bool      `json:"paused,omitempty"`
	Created time.Time `json:"created"`
	Fired   bool      `json:"fired,omitempty"` // a one-shot job that fired; dropped once nothing is left to deliver
	Runs    int       `json:"runs,omitempty"`  // fires so far
	// Checking is the host job key of a --when command still running.
	Checking string `json:"checking,omitempty"`
	// LastOutput is the --when output of the last message or cell sent; the
	// same output again sends nothing.
	LastOutput string `json:"last_output,omitempty"`
	// Sent are the deliveries of the last hour, for the rate cap.
	Sent []time.Time `json:"sent,omitempty"`
	// Pending is a message held until its target is idle; PendingN counts
	// the fires merged into it (the latest text wins).
	Pending  string    `json:"pending,omitempty"`
	PendingN int       `json:"pending_n,omitempty"`
	CappedAt time.Time `json:"capped_at,omitempty"` // last schedule_capped event
	LastCell int       `json:"last_cell,omitempty"` // last cell this job added
	Error    string    `json:"error,omitempty"`     // last failure (command start, cell add)
}

// JobCell is the cell a --cell job adds.
type JobCell struct {
	Title string `json:"title"`
	To    string `json:"to"`
	Spec  string `json:"spec,omitempty"`
}

// target is who a job's message goes to, or the bee of its cell.
func (j *Job) target() string {
	if j.Cell != nil {
		return j.Cell.To
	}
	return j.Tell
}

// schedule describes when the job fires.
func (j *Job) schedule() string {
	switch j.Kind {
	case jobEvery:
		return "every " + fmtDur(time.Duration(j.EveryS)*time.Second)
	case jobCron:
		return "cron " + j.Cron
	}
	return "at " + j.Next.UTC().Format(time.RFC3339)
}

// nextAfter is the first fire time of a repeating job after now.
func (j *Job) nextAfter(now time.Time) time.Time {
	switch j.Kind {
	case jobEvery:
		d := time.Duration(j.EveryS) * time.Second
		if d <= 0 {
			d = scheduleFloor
		}
		if j.Next.After(now) {
			return j.Next
		}
		return j.Next.Add((now.Sub(j.Next)/d + 1) * d)
	case jobCron:
		c, err := parseCron(j.Cron)
		if err != nil {
			return time.Time{}
		}
		return c.next(now, time.Local)
	}
	return j.Next
}

// fmtDur prints d without trailing zero units: 5m, 1h30m, 90s.
func fmtDur(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

// checkSchedules fires every due job: a --when job starts its command (its
// result is read on a later pass), any other job sends at once. It runs
// before the cells, so a cell a job adds is dispatched in the same pass.
func (k *tick) checkSchedules() {
	for _, j := range k.st.Jobs {
		k.pollJobCheck(j)
		if j.Paused || j.Fired || k.now.Before(j.Next) {
			continue
		}
		if j.Checking != "" { // the last check still runs: skip this fire quietly
			if j.Kind != jobAt {
				j.Next = j.nextAfter(k.now)
			}
			continue
		}
		due := j.Next
		if j.Kind == jobAt {
			j.Fired = true // a one-shot fires once, however late
		} else {
			j.Next = j.nextAfter(k.now)
			if late := k.now.Sub(due); late > scheduleMissGrace {
				k.emit(nil, "schedule_missed", fmt.Sprintf("schedule #%d: missed %s (%s late); next %s", j.ID, due.UTC().Format(time.RFC3339), late.Round(time.Second), j.Next.UTC().Format(time.RFC3339)))
				continue
			}
		}
		j.Runs++
		if j.When == "" {
			k.jobResult(j, "")
			continue
		}
		key := fmt.Sprintf("schedule-%d-%d", j.ID, j.Runs)
		if err := k.h.VerifyStart(key, j.Dir, j.When, k.cfg.VerifyTimeout()); err != nil {
			j.Error = "--when start: " + err.Error()
			k.emit(nil, "schedule_error", fmt.Sprintf("schedule #%d: %s", j.ID, j.Error))
			continue
		}
		j.Checking = key
	}
}

// pollJobCheck reads the result of the job's --when command once it ended.
// It sends only on exit 0 and, when the command printed something, only when
// that output differs from the last one sent. A check a keeper restart lost,
// or that ends while the job is paused, is dropped: a repeat runs it again at
// its next fire, a one-shot (which has none) counts as not fired.
func (k *tick) pollJobCheck(j *Job) {
	if j.Checking == "" {
		return
	}
	done, code, out, err := k.h.VerifyCheck(j.Checking)
	lost := errors.Is(err, errVerifyMissing)
	if !lost && !done {
		return
	}
	j.Checking = ""
	if lost || j.Paused {
		j.Fired = false
		return
	}
	if code != 0 || err != nil {
		return
	}
	out = strings.TrimSpace(out)
	if out != "" && out == j.LastOutput {
		return
	}
	k.jobResult(j, out)
}

// jobResult sends what a fire produced: it adds the job's cell, or holds its
// message for deliverSchedules. The per-job cap (guards.schedule_max_per_hour)
// drops a fire beyond it, with one schedule_capped event per hour.
func (k *tick) jobResult(j *Job, out string) {
	j.Sent = slices.DeleteFunc(j.Sent, func(t time.Time) bool { return k.now.Sub(t) >= time.Hour })
	if j.Pending == "" && len(j.Sent) >= k.cfg.ScheduleMaxPerHour() {
		if j.CappedAt.IsZero() || k.now.Sub(j.CappedAt) >= time.Hour {
			j.CappedAt = k.now
			k.emit(nil, "schedule_capped", fmt.Sprintf("schedule #%d: %d messages in the last hour (guards.schedule_max_per_hour); dropping fires until the hour passes", j.ID, len(j.Sent)))
		}
		return
	}
	if j.Cell != nil {
		k.jobCell(j, out)
		return
	}
	if out != "" {
		j.LastOutput = out
	}
	msg := j.Text
	if out != "" {
		msg += "\n" + out
	}
	j.Pending = msg
	j.PendingN++
}

// jobCell adds the job's cell, unless the last cell it added is still open.
func (k *tick) jobCell(j *Job, out string) {
	if prev := k.st.cell(j.LastCell); prev != nil && prev.Status != CellDone && prev.Status != CellCancelled {
		return
	}
	spec := j.Cell.Spec
	if out != "" {
		spec = strings.TrimSpace(spec + "\n\nOutput of `" + j.When + "`:\n" + out)
	}
	c, err := k.addJobCell(j, spec)
	if err != nil {
		// A one-shot that fired would be dropped with its spec: keep it and try
		// again every pass. Its --when passed already, so it is not asked again.
		once := j.Kind == jobAt
		if once {
			j.Fired, j.When, j.Cell.Spec = false, "", spec
		}
		if !once || j.Error != err.Error() {
			k.emit(nil, "schedule_error", fmt.Sprintf("schedule #%d: %v", j.ID, err))
		}
		j.Error = err.Error()
		return
	}
	if out != "" {
		j.LastOutput = out
	}
	j.LastCell = c.ID
	j.Sent = append(j.Sent, k.now)
	j.Error = ""
	k.emit(c, "schedule_cell", fmt.Sprintf("schedule #%d added cell #%d: %s", j.ID, c.ID, c.Title))
}

// addJobCell queues the cell of a --cell job, with the shared preamble.
func (k *tick) addJobCell(j *Job, spec string) (*Cell, error) {
	if _, ok := k.cfg.Bees[j.Cell.To]; !ok {
		return nil, fmt.Errorf("--to %q: not a bee in hive.yaml", j.Cell.To)
	}
	pre, err := cellPreamble(k.cfg)
	if err != nil {
		return nil, fmt.Errorf("cell add: %w", err)
	}
	c := &Cell{Title: j.Cell.Title, Spec: withPreamble(pre, spec), Bee: j.Cell.To, Created: k.now}
	if err := k.st.addCell(c); err != nil {
		return nil, fmt.Errorf("cell add: %w", err)
	}
	return c, nil
}

// deliverSchedules sends the held messages, merged into one prompt per
// target, to each target that is idle: the queen only when she is idle and
// got no other prompt in this pass, a bee only when it is idle and runs no
// cell. Anything else, and the message of a paused job, stays held. It runs
// after the cells. Fired one-shot jobs with nothing left to send are dropped.
func (k *tick) deliverSchedules() {
	byTarget := map[string][]*Job{}
	for _, j := range k.st.Jobs {
		if j.Pending != "" && !j.Paused {
			byTarget[j.Tell] = append(byTarget[j.Tell], j)
		}
	}
	for _, to := range sortedKeys(byTarget) {
		jobs := byTarget[to]
		if to == "queen" && k.channel {
			k.queueSchedules(jobs)
			continue
		}
		w := k.st.Bees[to]
		switch {
		case w == nil:
			continue
		case to == "queen" && (k.toldQueen || k.queenIssue != "" || len(k.st.QueenQueue) > 0):
			continue
		case to != "queen" && beeBusy(k.st, to):
			continue
		}
		if status, err := k.h.AgentStatus(w.Agent); err != nil || (status != "idle" && status != "done") {
			continue
		}
		if err := k.h.AgentPrompt(w.Agent, scheduleMessage(jobs)); err != nil {
			continue
		}
		k.sentSchedules(to, jobs)
	}
	k.st.Jobs = slices.DeleteFunc(k.st.Jobs, func(j *Job) bool {
		return j.Fired && j.Checking == "" && j.Pending == ""
	})
}

func (k *tick) sentSchedules(to string, jobs []*Job) {
	for _, j := range jobs {
		k.emit(nil, "schedule_sent", fmt.Sprintf("schedule #%d to %s: %s", j.ID, to, oneLine(j.Pending)))
		j.Sent = append(j.Sent, k.now)
		j.Pending, j.PendingN = "", 0
	}
}

// queueSchedules queues the held messages of jobs for the queen. A job whose
// last message still waits in the queue keeps holding, so fires do not pile up.
func (k *tick) queueSchedules(jobs []*Job) {
	pending := pendingNotices(k.st.Project)
	var free []*Job
	var ids []int
	for _, j := range jobs {
		if !jobQueued(pending, j.ID) {
			free, ids = append(free, j), append(ids, j.ID)
		}
	}
	if len(free) == 0 || enqueueNotice(k.st.Project, "schedule", scheduleMessage(free), k.now, ids...) != nil {
		return
	}
	k.sentSchedules("queen", free)
}

// scheduleMessage is the one prompt that carries the held messages of jobs.
func scheduleMessage(jobs []*Job) string {
	line := func(j *Job) string {
		s := j.Pending
		if j.PendingN > 1 {
			s = fmt.Sprintf("(fired %d times while you were busy; latest) %s", j.PendingN, s)
		}
		return s
	}
	if len(jobs) == 1 {
		return fmt.Sprintf("[hive] schedule #%d: %s", jobs[0].ID, line(jobs[0]))
	}
	var b strings.Builder
	b.WriteString("[hive] schedule:")
	for _, j := range jobs {
		fmt.Fprintf(&b, "\n#%d: %s", j.ID, line(j))
	}
	return b.String()
}

// --- CLI ---

const (
	everyUsage    = "usage: hive every DUR [--when CMD] (--tell queen|BEE TEXT | --cell TITLE --to BEE [--spec FILE|NAME])"
	atUsage       = "usage: hive at (WHEN | --cron \"m h dom mon dow\") [--when CMD] (--tell queen|BEE TEXT | --cell TITLE --to BEE [--spec FILE|NAME])"
	scheduleUsage = "usage: hive schedule list [--json] | rm ID | pause ID | resume ID"
)

func cmdEvery(args []string) error { return realIO().scheduleAdd(jobEvery, args, time.Now().UTC()) }
func cmdAt(args []string) error    { return realIO().scheduleAdd(jobAt, args, time.Now().UTC()) }
func cmdSchedule(args []string) error {
	return realIO().schedule(args, time.Now().UTC())
}

// scheduleAdd handles hive every and hive at (cmd is jobEvery or jobAt).
func (x cio) scheduleAdd(cmd string, args []string, now time.Time) error {
	usage := everyUsage
	if cmd == jobAt {
		usage = atUsage
	}
	c := newCommon(cmd)
	when := c.fs.String("when", "", "")
	tell := c.fs.String("tell", "", "")
	cellTitle := c.fs.String("cell", "", "")
	to := c.fs.String("to", "", "")
	specFile := c.fs.String("spec", "", "")
	var cron *string
	if cmd == jobAt {
		cron = c.fs.String("cron", "", "")
	}
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	j := &Job{Kind: cmd, When: strings.TrimSpace(*when), Created: now}
	switch {
	case cron != nil && *cron != "":
		cs, err := parseCron(*cron)
		if err != nil {
			return fmt.Errorf("--cron %q: %v", *cron, err)
		}
		j.Kind, j.Cron = jobCron, strings.Join(strings.Fields(*cron), " ")
		if j.Next = cs.next(now, time.Local); j.Next.IsZero() {
			return fmt.Errorf("--cron %q: never fires", *cron)
		}
	case len(pos) == 0:
		return fmt.Errorf("%s", usage)
	case cmd == jobEvery:
		d, err := time.ParseDuration(pos[0])
		if err != nil {
			return fmt.Errorf("DUR %q: %v", pos[0], err)
		}
		if d < scheduleFloor {
			return fmt.Errorf("DUR %s: a repeating job runs at most once a minute (minimum 1m)", pos[0])
		}
		j.EveryS = int64(d / time.Second)
		j.Next = now.Add(time.Duration(j.EveryS) * time.Second)
		pos = pos[1:]
	default:
		at, err := parseWhen(pos[0], now)
		if err != nil {
			return err
		}
		j.Next = at
		pos = pos[1:]
	}
	if *when != "" && j.When == "" {
		return fmt.Errorf("--when: command is empty")
	}
	text := strings.TrimSpace(strings.Join(pos, " "))
	switch {
	case (*tell == "") == (*cellTitle == ""):
		return fmt.Errorf("give either --tell queen|BEE TEXT or --cell TITLE --to BEE\n%s", usage)
	case *tell != "" && text == "":
		return fmt.Errorf("--tell %s: the message TEXT is missing\n%s", *tell, usage)
	case *cellTitle != "" && text != "":
		return fmt.Errorf("--cell takes no TEXT (got %q): put the detail in --spec", text)
	case *cellTitle != "" && *to == "":
		return fmt.Errorf("--cell needs --to BEE")
	case *tell != "" && (*to != "" || *specFile != ""):
		return fmt.Errorf("--to and --spec go with --cell, not --tell")
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if *tell != "" {
		if _, ok := cfg.Bees[*tell]; !ok && *tell != "queen" {
			return fmt.Errorf("--tell %q: not queen or a bee in %s", *tell, path)
		}
		j.Tell, j.Text = *tell, text
	} else {
		if _, ok := cfg.Bees[*to]; !ok {
			return fmt.Errorf("--to %q: not a bee in %s", *to, path)
		}
		j.Cell = &JobCell{Title: *cellTitle, To: *to}
		if *specFile != "" {
			p, err := resolveSpec(*specFile, hiveDirOf(cfg.Repo))
			if err != nil {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			j.Cell.Spec = strings.TrimSpace(string(b))
		}
	}
	if j.When != "" {
		if j.Dir, err = os.Getwd(); err != nil {
			return err
		}
	}
	if err := Mutate(cfg.Project, path, false, func(st *State) error {
		if st.NextJobID == 0 {
			st.NextJobID = 1
		}
		j.ID = st.NextJobID
		st.NextJobID++
		st.Jobs = append(st.Jobs, j)
		return nil
	}); err != nil {
		return err
	}
	what := "tells " + j.Tell
	if j.Cell != nil {
		what = "adds a cell for " + j.Cell.To
	}
	if j.When != "" {
		what += " when `" + j.When + "` exits 0 with new output"
	}
	fmt.Fprintf(x.out, "schedule #%d added: %s, %s; next %s\n", j.ID, j.schedule(), what, j.Next.UTC().Format(time.RFC3339))
	return nil
}

// parseWhen reads the WHEN of hive at: +DUR from now, or an RFC 3339 time.
// It must lie in the future.
func parseWhen(s string, now time.Time) (time.Time, error) {
	if rest, ok := strings.CutPrefix(s, "+"); ok {
		d, err := time.ParseDuration(rest)
		if err != nil || d <= 0 {
			return time.Time{}, fmt.Errorf("WHEN %q: want +DUR (a positive duration such as +30m) or an RFC 3339 time", s)
		}
		return now.Add(d), nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("WHEN %q: want +DUR (such as +30m) or an RFC 3339 time (such as 2026-12-24T09:00:00Z)", s)
	}
	if !t.After(now) {
		return time.Time{}, fmt.Errorf("WHEN %q: is not in the future", s)
	}
	return t.UTC(), nil
}

// schedule handles hive schedule list|rm|pause|resume.
func (x cio) schedule(args []string, now time.Time) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", scheduleUsage)
	}
	sub := args[0]
	c := newCommon("schedule " + sub)
	asJSON := c.fs.Bool("json", false, "")
	pos, err := c.parse(args[1:])
	if err != nil {
		return err
	}
	cfg, path, err := c.load()
	if err != nil {
		return err
	}
	if sub == "list" {
		if len(pos) != 0 {
			return fmt.Errorf("%s", scheduleUsage)
		}
		st, err := View(cfg.Project)
		if err != nil {
			return err
		}
		return x.scheduleList(st.Jobs, *asJSON, now)
	}
	if !contains([]string{"rm", "pause", "resume"}, sub) || len(pos) != 1 {
		return fmt.Errorf("%s", scheduleUsage)
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return fmt.Errorf("ID %q: not a number", pos[0])
	}
	var msg string
	err = Mutate(cfg.Project, path, false, func(st *State) error {
		i := slices.IndexFunc(st.Jobs, func(j *Job) bool { return j.ID == id })
		if i < 0 {
			return fmt.Errorf("no schedule #%d (see: hive schedule list)", id)
		}
		j := st.Jobs[i]
		switch sub {
		case "rm":
			st.Jobs = slices.Delete(st.Jobs, i, i+1)
			msg = fmt.Sprintf("schedule #%d removed", id)
		case "pause":
			j.Paused = true
			msg = fmt.Sprintf("schedule #%d paused (hive schedule resume %d starts it again)", id, id)
		case "resume":
			j.Paused = false
			if j.Kind != jobAt {
				j.Next = j.nextAfter(now)
			}
			msg = fmt.Sprintf("schedule #%d resumed; next %s", id, j.Next.UTC().Format(time.RFC3339))
			if j.Fired && j.Pending != "" {
				msg = fmt.Sprintf("schedule #%d resumed; its held message goes out when %s is idle", id, j.Tell)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(x.out, msg)
	return nil
}

func (x cio) scheduleList(jobs []*Job, asJSON bool, now time.Time) error {
	if asJSON {
		if jobs == nil {
			jobs = []*Job{}
		}
		b, err := json.MarshalIndent(jobs, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(x.out, string(b))
		return nil
	}
	if len(jobs) == 0 {
		fmt.Fprintln(x.out, "no schedules (add one with hive every or hive at)")
		return nil
	}
	tw := tabwriter.NewWriter(x.out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSCHEDULE\tNEXT\tTO\tSTATE\tWHAT")
	for _, j := range jobs {
		var state []string
		switch {
		case j.Paused:
			state = append(state, "paused")
		case j.Checking != "":
			state = append(state, "checking")
		case j.Pending != "":
			state = append(state, "held")
		default:
			state = append(state, "waiting")
		}
		if n := len(slices.DeleteFunc(slices.Clone(j.Sent), func(t time.Time) bool { return now.Sub(t) >= time.Hour })); n > 0 {
			state = append(state, fmt.Sprintf("%d sent/h", n))
		}
		if j.Error != "" {
			state = append(state, "error: "+j.Error)
		}
		what := j.Text
		if j.Cell != nil {
			what = "cell: " + j.Cell.Title
		}
		if j.When != "" {
			what += " (when " + j.When + ")"
		}
		next := j.Next.UTC().Format(time.RFC3339)
		if j.Fired {
			next = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", j.ID, j.schedule(), next, j.target(), strings.Join(state, ", "), what)
	}
	return tw.Flush()
}

// --- cron ---

// cronSpec is a parsed 5-field cron expression. Fields take *, N, N-M, a
// step /S on * or a range, and comma lists; no names. Day of month and day
// of week match like Vixie cron: when both are restricted, either matches.
type cronSpec struct {
	min, hour, dom, mon, dow uint64
	domStar, dowStar         bool
}

func parseCron(expr string) (*cronSpec, error) {
	f := strings.Fields(expr)
	if len(f) != 5 {
		return nil, fmt.Errorf("want 5 fields \"minute hour day-of-month month day-of-week\", got %d", len(f))
	}
	var c cronSpec
	var err error
	if c.min, err = cronField(f[0], 0, 59, "minute"); err != nil {
		return nil, err
	}
	if c.hour, err = cronField(f[1], 0, 23, "hour"); err != nil {
		return nil, err
	}
	if c.dom, err = cronField(f[2], 1, 31, "day of month"); err != nil {
		return nil, err
	}
	if c.mon, err = cronField(f[3], 1, 12, "month"); err != nil {
		return nil, err
	}
	if c.dow, err = cronField(f[4], 0, 7, "day of week"); err != nil {
		return nil, err
	}
	if c.dow&(1<<7) != 0 { // 7 is Sunday, like 0
		c.dow |= 1
	}
	c.domStar, c.dowStar = f[2] == "*", f[4] == "*"
	return &c, nil
}

func cronField(s string, lo, hi int, name string) (uint64, error) {
	var bits uint64
	for _, item := range strings.Split(s, ",") {
		rng, stepS, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepS)
			if err != nil || n < 1 {
				return 0, fmt.Errorf("%s: bad step %q", name, item)
			}
			step = n
		}
		a, b := lo, hi
		switch {
		case rng == "*":
		case strings.Contains(rng, "-"):
			as, bs, _ := strings.Cut(rng, "-")
			var err1, err2 error
			a, err1 = strconv.Atoi(as)
			b, err2 = strconv.Atoi(bs)
			if err1 != nil || err2 != nil || a > b {
				return 0, fmt.Errorf("%s: bad range %q", name, item)
			}
		default:
			n, err := strconv.Atoi(rng)
			if err != nil {
				return 0, fmt.Errorf("%s: %q is not a number (names are not supported)", name, item)
			}
			a = n
			if !hasStep {
				b = n
			}
		}
		if a < lo || b > hi {
			return 0, fmt.Errorf("%s: %q is outside %d-%d", name, item, lo, hi)
		}
		for v := a; v <= b; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, nil
}

func (c *cronSpec) dayMatch(t time.Time) bool {
	dom := c.dom&(1<<uint(t.Day())) != 0
	dow := c.dow&(1<<uint(t.Weekday())) != 0
	if c.domStar || c.dowStar {
		return dom && dow
	}
	return dom || dow
}

// next is the first minute after after that c matches, in loc; zero when
// none comes within 5 years (such as 30 February).
func (c *cronSpec) next(after time.Time, loc *time.Location) time.Time {
	// Step in absolute time: time.Date would map a wall time of the hour a
	// DST change repeats to its first occurrence, which lies before after.
	t := after.Truncate(time.Minute).Add(time.Minute).In(loc)
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		switch {
		case c.mon&(1<<uint(t.Month())) == 0:
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
		case !c.dayMatch(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
		case c.hour&(1<<uint(t.Hour())) == 0:
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute) // the next wall hour
		case c.min&(1<<uint(t.Minute())) == 0:
			t = t.Add(time.Minute)
		default:
			return t.UTC()
		}
	}
	return time.Time{}
}
