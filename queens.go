package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
)

// queenSuffix ends the Herdr agent name of every hive queen (<project>-queen).
const queenSuffix = "-queen"

// otherQueen is a queen of another hive, as hive queens prints it. Dir is the
// base name of its working directory, never the full path.
type otherQueen struct {
	Name  string `json:"name"`
	Pane  string `json:"pane"`
	State string `json:"state"`
	Dir   string `json:"cwd"`
}

// otherQueens lists the Herdr agents whose name ends in -queen, without this
// hive's queen (<project>-queen, or the agent in selfPane) and without the
// names in queens.ignore, sorted by name.
func otherQueens(h Host, cfg *Config, selfPane string) ([]otherQueen, error) {
	agents, err := h.AgentList()
	if err != nil {
		return nil, err
	}
	self := cfg.Project + queenSuffix
	var qs []otherQueen
	for _, a := range agents {
		if !strings.HasSuffix(a.Agent, queenSuffix) || a.Agent == self ||
			(selfPane != "" && a.PaneID == selfPane) || contains(cfg.Queens.Ignore, a.Agent) {
			continue
		}
		dir := a.CWD
		if dir == "" {
			dir = a.ForegroundCWD
		}
		if dir != "" {
			dir = filepath.Base(dir)
		}
		qs = append(qs, otherQueen{Name: a.Agent, Pane: a.PaneID, State: a.Status, Dir: dir})
	}
	sort.Slice(qs, func(i, j int) bool { return qs[i].Name < qs[j].Name })
	return qs, nil
}

func printQueens(w io.Writer, qs []otherQueen, asJSON bool) error {
	if asJSON {
		if qs == nil {
			qs = []otherQueen{}
		}
		b, err := json.MarshalIndent(qs, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, string(b))
		return err
	}
	if len(qs) == 0 {
		_, err := fmt.Fprintln(w, "no other queens in herdr")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "QUEEN\tPANE\tSTATE\tCWD")
	for _, q := range qs {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", q.Name, q.Pane, q.State, q.Dir)
	}
	return tw.Flush()
}

// tellQueens prompts every queen otherQueens finds with text and prints one
// line per queen: prompted, not found (it left between the list and the
// prompt) or error. With dryRun it prints the targets and sends nothing. It
// returns an error when a prompt failed for another reason than not found.
func tellQueens(h Host, cfg *Config, selfPane, text string, dryRun bool, w io.Writer) error {
	qs, err := otherQueens(h, cfg, selfPane)
	if err != nil {
		return err
	}
	if len(qs) == 0 {
		fmt.Fprintln(w, "no other queens in herdr")
		return nil
	}
	failed := 0
	for _, q := range qs {
		if dryRun {
			fmt.Fprintf(w, "%s: would prompt (pane %s, %s)\n", q.Name, q.Pane, q.State)
			continue
		}
		switch err := h.AgentPrompt(q.Name, text); {
		case err == nil:
			fmt.Fprintf(w, "%s: prompted\n", q.Name)
		case isNotFound(err):
			fmt.Fprintf(w, "%s: not found\n", q.Name)
		default:
			failed++
			fmt.Fprintf(w, "%s: error: %v\n", q.Name, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d queens not prompted", failed, len(qs))
	}
	return nil
}

func isNotFound(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "not_found") || strings.Contains(msg, "not found")
}

func cmdQueens(args []string) error {
	c := newCommon("queens")
	asJSON := c.fs.Bool("json", false, "")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return fmt.Errorf("usage: hive queens [--json]")
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	qs, err := otherQueens(realHost{}, cfg, os.Getenv("HERDR_PANE_ID"))
	if err != nil {
		return err
	}
	return printQueens(os.Stdout, qs, *asJSON)
}
