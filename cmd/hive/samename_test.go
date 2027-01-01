package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secondRepo makes the session of fixture f sit in another repo with the same
// directory name as the first one.
func secondRepo(t *testing.T, first string) (*fakeHost, string, adoptOpts) {
	t.Helper()
	repo := filepath.Join(filepath.Dir(first), "other", filepath.Base(first))
	mustMkdirAll(t, repo)
	f := newFake()
	f.gitOut["rev-parse --show-toplevel"] = repo
	info := &agentInfo{Agent: "omp", PaneID: "w8:p1", TabID: "w8:t1", CWD: repo, WorkspaceID: "w8"}
	info.AgentSession.Agent = "omp"
	f.infos = map[string]*agentInfo{"w8:p1": info}
	return f, repo, adoptOpts{Pane: "w8:p1"}
}

func TestHiveNameOfAnotherRepoIsRefused(t *testing.T) {
	f, repoA, o := adoptFixture(t)
	pathA, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	f2, repoB, o2 := secondRepo(t, repoA)
	pathB := filepath.Join(repoB, "hive.yaml")
	owned := func() {
		t.Helper()
		st, err := View("my-repo")
		if err != nil {
			t.Fatal(err)
		}
		if st.ConfigPath != pathA || st.Bees["queen"] == nil || st.Bees["queen"].Pane != "w9:p2" {
			t.Fatalf("hive A's state changed: config %s, queen %+v", st.ConfigPath, st.Bees["queen"])
		}
	}

	if _, err := adopt(f2, o2); err == nil || !strings.Contains(err.Error(), "--name") {
		t.Fatalf("adopt with a taken default name: %v", err)
	}
	if _, err := os.Stat(pathB); !os.IsNotExist(err) {
		t.Fatalf("a refused adopt left a hive.yaml: %v", err)
	}
	owned()

	// A hand-written hive.yaml with the taken name: adopt, and every command
	// that writes state through Mutate (up, spawn, down), is refused.
	mustWriteFile(t, pathB, []byte("version: 1\nproject: my-repo\nrepo: "+repoB+"\nqueen: {harness: omp}\n"), 0o644)
	if _, err := adopt(f2, o2); err == nil || !strings.Contains(err.Error(), pathA) {
		t.Fatalf("adopt with a taken name in hive.yaml: %v", err)
	}
	if len(f2.renames) != 0 {
		t.Fatalf("refused adopt renamed the session: %v", f2.renames)
	}
	ran := false
	if err := Mutate("my-repo", pathB, false, func(*State) error { ran = true; return nil }); err == nil || ran {
		t.Fatalf("a command of hive B ran on hive A's state: ran=%v err=%v", ran, err)
	}
	owned()

	// A copy for the same repo (a worktree) is the same hive.
	copyDir := filepath.Join(filepath.Dir(repoA), "worktree")
	mustMkdirAll(t, copyDir)
	b, err := os.ReadFile(pathA)
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(copyDir, "hive.yaml"), b, 0o644)
	if err := Mutate("my-repo", filepath.Join(copyDir, "hive.yaml"), false, func(*State) error { return nil }); err != nil {
		t.Fatalf("a copy naming the same repo: %v", err)
	}

	// Once A's hive.yaml is gone, the name is free for B.
	if err := os.Remove(filepath.Join(copyDir, "hive.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := Mutate("my-repo", pathB, false, func(*State) error { return nil }); err != nil {
		t.Fatalf("the recorded hive.yaml is gone: %v", err)
	}
}

func TestAdoptRefusesFlagsThatHiveYAMLContradicts(t *testing.T) {
	f, repo, o := adoptFixture(t)
	path := filepath.Join(repo, "hive.yaml")
	other := t.TempDir()
	mustWriteFile(t, path, []byte("version: 1\nproject: tn\nrepo: "+other+"\nqueen: {harness: omp}\n"), 0o644)
	for _, tc := range []struct {
		flag string
		o    adoptOpts
	}{
		{"--name", adoptOpts{Pane: o.Pane, Name: "fresh"}},
		{"--repo", adoptOpts{Pane: o.Pane, Repo: repo}},
	} {
		if _, err := adopt(f, tc.o); err == nil || !strings.Contains(err.Error(), tc.flag) || !strings.Contains(err.Error(), path) {
			t.Fatalf("adopt %s: %v", tc.flag, err)
		}
	}
	if len(f.renames) != 0 {
		t.Fatalf("refused adopt renamed the session: %v", f.renames)
	}
	if _, err := adopt(f, adoptOpts{Pane: o.Pane, Name: "tn", Repo: other}); err != nil {
		t.Fatalf("flags that match hive.yaml: %v", err)
	}
}

func TestStopReadAndTellRefuseAnotherReposHive(t *testing.T) {
	f, repoA, o := adoptFixture(t)
	pathA, err := adopt(f, o)
	if err != nil {
		t.Fatal(err)
	}
	f2, repoB, _ := secondRepo(t, repoA)
	pathB := filepath.Join(repoB, "hive.yaml")
	mustWriteFile(t, pathB, []byte("version: 1\nproject: my-repo\nrepo: "+repoB+"\nqueen: {harness: omp}\n"), 0o644)
	f2.status = map[string]string{"my-repo-queen": "working"}

	// tell, stop and read all take the bee from this lookup.
	c := newCommon("read")
	c.config = pathB
	if w, err := c.bee("queen"); err == nil || !strings.Contains(err.Error(), pathA) {
		t.Fatalf("hive B got hive A's bee %+v: %v", w, err)
	}
	var out strings.Builder
	x := cio{h: f2, out: &out, err: &out}
	if err := x.stop([]string{"queen", "-c", pathB}); err == nil || len(f2.sentKeys) != 0 {
		t.Fatalf("hive B stopped hive A's queen: %v, keys %v", err, f2.sentKeys)
	}
	if err := x.stop([]string{"queen", "-c", pathA}); err != nil || len(f2.sentKeys) != 1 {
		t.Fatalf("hive A stops its own bee: %v, keys %v", err, f2.sentKeys)
	}
}
