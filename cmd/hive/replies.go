package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A broadcast (hive tell --queens) is a directory under the state root:
// broadcast.json names the sender and the targets, and <project>.reply holds
// the answer text of one queen. Only hives that share the state root can
// answer. The leading dot keeps the directory apart from every project.
const (
	repliesDirName = ".replies"
	broadcastFile  = "broadcast.json"
	replyExt       = ".reply"
)

// broadcastIDRe matches the ids newBroadcast makes; no other id names a path.
var broadcastIDRe = regexp.MustCompile(`^[0-9a-f]{15}$`)

type broadcast struct {
	From string   `json:"from"` // project of the sender
	To   []string `json:"to"`   // queen names
}

func broadcastDir(id string) string { return filepath.Join(stateRoot(), repliesDirName, id) }

// newBroadcast records a broadcast of project to qs and returns its id. IDs
// sort by time.
func newBroadcast(project string, qs []otherQueen, now time.Time) (string, error) {
	var r [2]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	id := fmt.Sprintf("%011x%x", now.UnixMilli(), r)
	b := broadcast{From: project}
	for _, q := range qs {
		b.To = append(b.To, q.Name)
	}
	data, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(broadcastDir(id), 0o700); err != nil {
		return "", err
	}
	return id, writeFileAtomic(filepath.Join(broadcastDir(id), broadcastFile), data)
}

func loadBroadcast(id string) (broadcast, error) {
	var b broadcast
	unknown := fmt.Errorf("unknown broadcast %q", id)
	if !broadcastIDRe.MatchString(id) {
		return b, unknown
	}
	data, err := os.ReadFile(filepath.Join(broadcastDir(id), broadcastFile))
	if errors.Is(err, os.ErrNotExist) {
		return b, unknown
	}
	if err != nil {
		return b, err
	}
	return b, json.Unmarshal(data, &b)
}

// storeReply keeps text as the answer of project's queen to broadcast id; a
// later answer replaces it.
func storeReply(project, id, text string) error {
	if _, err := loadBroadcast(id); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(broadcastDir(id), project+replyExt), []byte(text))
}

// collectReplies prints the answers to project's broadcast id, or to its
// latest one when id is empty, one block per queen.
func collectReplies(project, id string, w io.Writer) error {
	if id == "" {
		entries, err := os.ReadDir(filepath.Join(stateRoot(), repliesDirName))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, e := range slices.Backward(entries) {
			if b, err := loadBroadcast(e.Name()); err == nil && b.From == project {
				id = e.Name()
				break
			}
		}
		if id == "" {
			return errors.New("no broadcast yet")
		}
	}
	b, err := loadBroadcast(id)
	if err != nil {
		return err
	}
	if b.From != project {
		return fmt.Errorf("unknown broadcast %q", id)
	}
	entries, err := os.ReadDir(broadcastDir(id))
	if err != nil {
		return err
	}
	queens := b.To
	for _, e := range entries {
		if p, ok := strings.CutSuffix(e.Name(), replyExt); ok && !slices.Contains(queens, p+queenSuffix) {
			queens = append(queens, p+queenSuffix)
		}
	}
	slices.Sort(queens)
	fmt.Fprintf(w, "broadcast %s\n", id)
	for _, q := range queens {
		data, err := os.ReadFile(filepath.Join(broadcastDir(id), strings.TrimSuffix(q, queenSuffix)+replyExt))
		switch {
		case errors.Is(err, os.ErrNotExist):
			fmt.Fprintf(w, "%s: no reply\n", q)
		case err != nil:
			return err
		default:
			fmt.Fprintf(w, "%s:\n  %s\n", q, strings.ReplaceAll(string(data), "\n", "\n  "))
		}
	}
	return nil
}

func cmdReply(args []string) error {
	c := newCommon("reply")
	pos, err := c.parse(args)
	if err != nil {
		return err
	}
	if len(pos) < 2 || strings.TrimSpace(strings.Join(pos[1:], " ")) == "" {
		return fmt.Errorf("usage: hive reply ID TEXT [TEXT ...]")
	}
	cfg, _, err := c.load()
	if err != nil {
		return err
	}
	if err := storeReply(cfg.Project, pos[0], strings.Join(pos[1:], " ")); err != nil {
		return err
	}
	fmt.Println("reply stored")
	return nil
}
