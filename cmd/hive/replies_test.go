package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestBroadcastReplies(t *testing.T) {
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	f := &fakeHost{infos: map[string]*agentInfo{
		"a": {Name: "alpha-queen", PaneID: "w2:p1"},
		"b": {Name: "beta-queen", PaneID: "w3:p1"},
	}}
	cfg := queensCfg()
	var out bytes.Buffer
	if err := tellQueens(f, cfg, "", "release at noon?", false, &out); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`^release at noon\?\nreply: hive reply (\S+) TEXT$`).FindStringSubmatch(f.prompts[0].text)
	if m == nil {
		t.Fatalf("prompt = %q", f.prompts[0].text)
	}
	id := m[1]
	if !strings.Contains(out.String(), "hive tell --queens --collect "+id) {
		t.Fatalf("sender is not told how to collect:\n%s", out.String())
	}

	if err := storeReply("alpha", id, "old"); err != nil {
		t.Fatal(err)
	}
	if err := storeReply("alpha", id, "yes\nafter lunch"); err != nil {
		t.Fatal(err)
	}
	// Ids that were never sent, also path tricks, are refused.
	for _, bad := range []string{"000000000000000", "../" + id, ""} {
		if err := storeReply("alpha", bad, "x"); err == nil {
			t.Errorf("reply to %q stored", bad)
		}
	}

	want := "broadcast " + id + "\nalpha-queen:\n  yes\n  after lunch\nbeta-queen: no reply\n"
	for _, ask := range []string{id, ""} {
		out.Reset()
		if err := collectReplies(cfg.Project, ask, &out); err != nil || out.String() != want {
			t.Fatalf("collect %q = %q (err %v)", ask, out.String(), err)
		}
	}
	// Another hive cannot read them, and has no latest broadcast of its own.
	for _, ask := range []string{id, ""} {
		if err := collectReplies("alpha", ask, &out); err == nil {
			t.Errorf("another hive collected %q", ask)
		}
	}

	// The latest broadcast wins without an id.
	next, err := newBroadcast(cfg.Project, nil, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := collectReplies(cfg.Project, "", &out); err != nil || out.String() != "broadcast "+next+"\n" {
		t.Fatalf("latest = %q (err %v)", out.String(), err)
	}
}
