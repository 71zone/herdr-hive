package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, body string) (*Config, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hive.yaml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return LoadConfig(p)
}

func TestConfig(t *testing.T) {
	const base = "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\n"
	cases := []struct{ name, body, want string }{
		{"ok", base + "bees:\n  a: {harness: agy, reserve: b}\n  b: {harness: omp}\n", ""},
		{"unknown key", base + "typo: 1\n", "field typo not found"},
		{"bad harness", base + "bees:\n  a: {harness: vim}\n", "bees.a.harness"},
		{"unknown reserve", base + "bees:\n  a: {harness: agy, reserve: zz}\n", "unknown bee"},
		{"self reserve", base + "bees:\n  a: {harness: agy, reserve: a}\n", "itself"},
		{"reserved name", base + "bees:\n  queen: {harness: agy}\n", "reserved"},
		{"queen comb", "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp, comb: true}\n", "not allowed"},
		{"relative repo", "version: 1\nproject: p\nrepo: rel\nqueen: {harness: omp}\n", "absolute"},
		{"bad permissions", base + "bees:\n  a: {harness: agy, permissions: yes}\n", "permissions"},
	}
	for _, c := range cases {
		_, err := load(t, c.body)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error %v, want containing %q", c.name, err, c.want)
		}
	}
}

func TestDefaults(t *testing.T) {
	c, err := load(t, "version: 1\nproject: p\nrepo: /r\nqueen: {harness: omp}\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.Queen.Permissions != "yolo" || c.Combs.Base != "HEAD" {
		t.Errorf("defaults not applied: %+v", c)
	}
}

// The auto_answers example in `hive config schema` must be a valid rule.
func TestSchemaAutoAnswersExampleIsValid(t *testing.T) {
	var schema struct {
		Properties struct {
			Guards struct {
				Properties struct {
					AutoAnswers struct {
						Examples [][]AutoAnswerRule `json:"examples"`
					} `json:"auto_answers"`
				} `json:"properties"`
			} `json:"guards"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(schemaJSON), &schema); err != nil {
		t.Fatal(err)
	}
	ex := schema.Properties.Guards.Properties.AutoAnswers.Examples
	if len(ex) == 0 || len(ex[0]) == 0 || ex[0][0].Text == "" {
		t.Fatalf("no auto_answers example in the schema: %+v", ex)
	}
	cfg := &Config{Version: 1, Project: "p", Repo: "/r", Queen: BeeSpec{Harness: "omp"}}
	cfg.Guards.AutoAnswers = ex[0]
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("schema example rejected: %v", err)
	}
}
