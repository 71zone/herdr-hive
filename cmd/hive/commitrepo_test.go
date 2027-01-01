package main

import (
	"strings"
	"testing"
)

// Issue #92: the --commit-repo counts like one more child repo of the cell.
func TestCommitRepoIsCheckedLikeAChildRepo(t *testing.T) {
	w := &Bee{Bee: "dev", CWD: "/work"}
	c := &Cell{ID: 1, Title: "x", CommitRepo: "/other"}
	got := withCommitRepo(w, c)
	if len(got.Subs) != 1 || got.SubDir(got.Subs[0]) != "/other" || len(w.Subs) != 0 || len(w.Ext) != 0 {
		t.Fatalf("checked %v, bee %v", got.Subs, w.Subs)
	}
	if p := cellPrompt(c, w, ""); !strings.Contains(p, "/other") || strings.Contains(p, "no commit") {
		t.Fatalf("prompt: %s", p)
	}
}
