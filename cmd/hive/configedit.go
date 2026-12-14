package main

// The one writer of hive.yaml. hive adopt, hive bee add|rm|set and
// hive config set|unset|add|remove|answer all go through stageConfig: the new
// file is written to a temp file next to hive.yaml, loaded and validated as
// hive loads it, and only then renamed over hive.yaml. A failure leaves
// hive.yaml byte-identical.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// configChange is a validated new hive.yaml waiting in a temp file.
type configChange struct {
	path     string
	old, new []byte
	tmp      string
}

// stageConfig writes data to a temp file next to path and validates it as
// hive would load it. verb names the failure ("not written", "not changed").
func stageConfig(path string, old, data []byte, verb string) (*configChange, error) {
	ch := &configChange{path: path, old: old, new: data}
	if old != nil && bytes.Equal(old, data) {
		return ch, nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".hive.yaml.*.tmp")
	if err != nil {
		return nil, err
	}
	ch.tmp = f.Name()
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(ch.tmp, mode)
	}
	if werr != nil {
		ch.discard()
		return nil, werr
	}
	if _, err := LoadConfig(ch.tmp); err != nil {
		tmp := ch.tmp
		ch.discard()
		msg := strings.TrimPrefix(err.Error(), tmp+": ")
		return nil, fmt.Errorf("%s %s: %s", path, verb, strings.ReplaceAll(msg, tmp, path))
	}
	return ch, nil
}

func (c *configChange) changed() bool { return c.old == nil || !bytes.Equal(c.old, c.new) }

// commit replaces hive.yaml with the staged file. It refuses when hive.yaml
// changed on disk since it was read (a hand edit in between).
func (c *configChange) commit() error {
	if c.tmp == "" {
		return nil
	}
	if c.old != nil {
		if cur, err := os.ReadFile(c.path); err != nil || !bytes.Equal(cur, c.old) {
			c.discard()
			return fmt.Errorf("%s changed on disk while hive edited it; nothing written, run the command again", c.path)
		}
	}
	err := os.Rename(c.tmp, c.path)
	if err != nil {
		c.discard()
	}
	c.tmp = ""
	return err
}

func (c *configChange) discard() {
	if c.tmp != "" {
		_ = os.Remove(c.tmp)
		c.tmp = ""
	}
}

// writeConfig validates raw (as hive would load it) and only then writes it
// to path. It is for a new hive.yaml; edits use prepareConfigEdit.
func writeConfig(path string, raw *Config) error {
	b, err := yaml.Marshal(raw)
	if err != nil {
		return err
	}
	b = append([]byte("# yaml-language-server: $schema=https://raw.githubusercontent.com/71zone/herdr-hive/main/cmd/hive/schema/hive.schema.json\n"), b...)
	ch, err := stageConfig(path, nil, b, "not written")
	if err != nil {
		return err
	}
	return ch.commit()
}

// prepareConfigEdit reads hive.yaml as a YAML tree, applies edit to its root
// mapping and stages the result. The tree is written back with the file's own
// indent; comments, key order and blank lines are kept when the rest of the
// file is laid out the way yaml.v3 writes it (block lists indented under
// their key, one space before a line comment). Otherwise the whole file is
// rewritten in that layout, comments kept, blank lines dropped.
func prepareConfigEdit(path string, edit func(root *yaml.Node) error) (*configChange, error) {
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseDoc(path, old)
	if err != nil {
		return nil, err
	}
	indent := detectIndent(old)
	before, err := encodeDoc(doc, indent)
	if err != nil {
		return nil, err
	}
	if err := edit(doc.Content[0]); err != nil {
		return nil, err
	}
	after, err := encodeDoc(doc, indent)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(before, after) {
		return &configChange{path: path, old: old, new: old}, nil
	}
	return stageConfig(path, old, keepLayout(old, before, after, indent), "not changed")
}

// detectIndent returns the smallest indent of a key line, 2 when none is
// indented. hive adopt writes 4 (yaml.v3's default), the example uses 2.
func detectIndent(b []byte) int {
	n := 0
	for _, l := range yamlLines(b) {
		t := strings.TrimLeft(l, " ")
		if d := len(l) - len(t); d > 0 && t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "- ") && (n == 0 || d < n) {
			n = d
		}
	}
	if n < 2 {
		return 2
	}
	return n
}

func parseDoc(path string, b []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: not a YAML mapping", path)
	}
	return &doc, nil
}

func encodeDoc(doc *yaml.Node, indent int) ([]byte, error) {
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(indent)
	if err := e.Encode(doc); err != nil {
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func yamlLines(b []byte) []string {
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

var commentGap = regexp.MustCompile(`\s+#`)

// layoutKey compares lines up to the space before a line comment.
func layoutKey(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = commentGap.ReplaceAllString(strings.TrimRight(l, " \t"), " #")
	}
	return out
}

// keepLayout applies the edit (before -> after, both as yaml.v3 writes the
// tree) to the original text, so the original lines stay as they were and
// lines yaml.v3 drops, blank lines, stay too. When the original differs from
// before in more than that it returns after.
func keepLayout(orig, before, after []byte, indent int) []byte {
	a, ap, bp := yamlLines(orig), yamlLines(before), yamlLines(after)
	at := make([]int, len(ap)) // index in a of each line of ap
	for i := range at {
		at[i] = -1
	}
	matched := make([]bool, len(a))
	for _, op := range lineDiff(layoutKey(a), layoutKey(ap)) {
		if op.kind == ' ' {
			at[op.j] = op.i
			matched[op.i] = true
		}
	}
	for _, i := range at {
		if i < 0 {
			return after
		}
	}
	for i, ok := range matched {
		if !ok && strings.TrimSpace(a[i]) != "" {
			return after
		}
	}
	var out []string
	next := 0 // next line of a not yet copied
	deleted := false
	emitBlanks := func(to int) {
		for ; next < to; next++ {
			if deleted && len(out) > 0 && out[len(out)-1] == "" {
				continue // a removed block leaves one blank line, not two
			}
			out = append(out, a[next])
		}
	}
	for _, op := range lineDiff(ap, bp) {
		switch op.kind {
		case ' ':
			emitBlanks(at[op.i])
			out = append(out, a[at[op.i]])
			next = at[op.i] + 1
			deleted = false
		case '-':
			emitBlanks(at[op.i])
			next = at[op.i] + 1
			deleted = true
		case '+':
			out = append(out, bp[op.j])
		}
	}
	emitBlanks(len(a))
	res := []byte(strings.Join(out, "\n") + "\n")
	// The merge must mean exactly what yaml.v3 wrote.
	if doc, err := parseDoc("", res); err != nil {
		return after
	} else if again, err := encodeDoc(doc, indent); err != nil || !bytes.Equal(again, after) {
		return after
	}
	return res
}

type diffOp struct {
	kind byte // ' ' same, '-' only in a, '+' only in b
	i, j int  // line index in a (' ', '-') and b (' ', '+')
}

// lineDiff is a longest-common-subsequence line diff; hive.yaml is small.
func lineDiff(a, b []string) []diffOp {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, diffOp{' ', i, j})
			i++
			j++
		case j >= m || (i < n && dp[i+1][j] >= dp[i][j+1]):
			ops = append(ops, diffOp{'-', i, j})
			i++
		default:
			ops = append(ops, diffOp{'+', i, j})
			j++
		}
	}
	return ops
}

// unifiedDiff renders old -> new as a unified diff with 2 lines of context.
func unifiedDiff(name string, old, new []byte) string {
	a, b := yamlLines(old), yamlLines(new)
	ops := lineDiff(a, b)
	const ctx = 2
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", name, name)
	for k := 0; k < len(ops); {
		if ops[k].kind == ' ' {
			k++
			continue
		}
		start := max(k-ctx, 0)
		end := k // extend while changes are within 2*ctx of each other
		for e := k; e < len(ops); e++ {
			if ops[e].kind != ' ' {
				end = e
			} else if e-end > 2*ctx {
				break
			}
		}
		stop := min(end+ctx+1, len(ops))
		ai, bi, an, bn := -1, -1, 0, 0
		for _, op := range ops[start:stop] {
			if op.kind != '+' {
				if ai < 0 {
					ai = op.i
				}
				an++
			}
			if op.kind != '-' {
				if bi < 0 {
					bi = op.j
				}
				bn++
			}
		}
		if ai < 0 {
			ai = ops[start].i
		}
		if bi < 0 {
			bi = ops[start].j
		}
		fmt.Fprintf(&sb, "@@ -%s +%s @@\n", hunkRange(ai, an), hunkRange(bi, bn))
		for _, op := range ops[start:stop] {
			switch op.kind {
			case ' ':
				sb.WriteString(" " + a[op.i] + "\n")
			case '-':
				sb.WriteString("-" + a[op.i] + "\n")
			case '+':
				sb.WriteString("+" + b[op.j] + "\n")
			}
		}
		k = stop
	}
	return sb.String()
}

func hunkRange(start, n int) string {
	if n == 0 {
		return fmt.Sprintf("%d,0", start)
	}
	return fmt.Sprintf("%d,%d", start+1, n)
}

// ---- schema-driven keys ----

type schemaNode struct {
	Type        string                 `json:"type"`
	Ref         string                 `json:"$ref"`
	Enum        []any                  `json:"enum"`
	Const       any                    `json:"const"`
	Properties  map[string]*schemaNode `json:"properties"`
	AddProps    json.RawMessage        `json:"additionalProperties"`
	PropNames   *schemaNode            `json:"propertyNames"`
	Items       *schemaNode            `json:"items"`
	Minimum     *float64               `json:"minimum"`
	MinLength   *int                   `json:"minLength"`
	Pattern     string                 `json:"pattern"`
	Default     any                    `json:"default"`
	UniqueItems bool                   `json:"uniqueItems"`
	Defs        map[string]*schemaNode `json:"$defs"`
}

var hiveSchema = sync.OnceValue(func() *schemaNode {
	var s schemaNode
	if err := json.Unmarshal([]byte(schemaJSON), &s); err != nil {
		panic("schema/hive.schema.json: " + err.Error())
	}
	return &s
})

func (n *schemaNode) resolve() *schemaNode {
	for n != nil && n.Ref != "" {
		n = hiveSchema().Defs[strings.TrimPrefix(n.Ref, "#/$defs/")]
	}
	return n
}

// additional is the schema of map values (bees.<name>), nil when the object
// takes only its listed properties.
func (n *schemaNode) additional() *schemaNode {
	if len(n.AddProps) == 0 || n.AddProps[0] != '{' {
		return nil
	}
	var s schemaNode
	if json.Unmarshal(n.AddProps, &s) != nil {
		return nil
	}
	return s.resolve()
}

func (n *schemaNode) kind() string {
	switch {
	case n.Type != "":
		return n.Type
	case n.Enum != nil:
		return "enum"
	case n.Const != nil:
		return "const"
	}
	return "value"
}

// lookupKey checks a dotted hive.yaml key against the schema and returns its
// segments and the schema of its value. A list index is a number segment.
func lookupKey(key string) ([]string, *schemaNode, error) {
	if key == "" {
		return nil, nil, fmt.Errorf("empty key; keys are dotted, such as guards.stall_min (see: hive config list)")
	}
	segs := strings.Split(key, ".")
	cur := hiveSchema().resolve()
	for i, seg := range segs {
		where := strings.Join(segs[:i], ".")
		switch cur.kind() {
		case "object":
			if p, ok := cur.Properties[seg]; ok {
				cur = p.resolve()
				continue
			}
			if ap := cur.additional(); ap != nil {
				if pn := cur.PropNames.resolve(); pn != nil && pn.Pattern != "" && !regexp.MustCompile(pn.Pattern).MatchString(seg) {
					return nil, nil, fmt.Errorf("%s: %q is not a valid name: %s", where, seg, nameRule)
				}
				cur = ap
				continue
			}
			return nil, nil, unknownKeyError(segs, i, cur)
		case "array":
			if _, err := strconv.Atoi(seg); err != nil {
				return nil, nil, fmt.Errorf("%s is a list: give an index (%s.0) or use hive config add|remove %s VALUE", where, where, where)
			}
			cur = cur.Items.resolve()
		default:
			return nil, nil, fmt.Errorf("%s is a single %s value and has no key %q", where, cur.kind(), seg)
		}
	}
	return segs, cur, nil
}

func unknownKeyError(segs []string, i int, cur *schemaNode) error {
	where := strings.Join(segs[:i], ".")
	full := strings.Join(segs, ".")
	keys := sortedKeys(cur.Properties)
	if s := closestKey(segs[i], keys); s != "" {
		return fmt.Errorf("unknown key %q; did you mean %q?", full, joinKey(where, s))
	}
	// A key given without its section, such as stall_min for guards.stall_min.
	var leaves []string
	schemaLeaves("", hiveSchema().resolve(), &leaves)
	last := make([]string, len(leaves))
	for k, l := range leaves {
		last[k] = l[strings.LastIndex(l, ".")+1:]
	}
	if s := closestKey(segs[len(segs)-1], last); s != "" {
		for k, l := range last {
			if l == s {
				return fmt.Errorf("unknown key %q; did you mean %q?", full, leaves[k])
			}
		}
	}
	if where == "" {
		return fmt.Errorf("unknown key %q; top-level keys: %s", full, strings.Join(keys, ", "))
	}
	return fmt.Errorf("unknown key %q; keys under %s: %s", full, where, strings.Join(keys, ", "))
}

func joinKey(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// schemaLeaves lists every settable dotted key; map values read <bee>
// (<kind> under routes).
func schemaLeaves(prefix string, n *schemaNode, out *[]string) {
	n = n.resolve()
	if n.kind() != "object" {
		*out = append(*out, prefix)
		return
	}
	for _, k := range sortedKeys(n.Properties) {
		schemaLeaves(joinKey(prefix, k), n.Properties[k], out)
	}
	if ap := n.additional(); ap != nil {
		name := "<bee>"
		if prefix == "routes" {
			name = "<kind>"
		}
		schemaLeaves(joinKey(prefix, name), ap, out)
	}
}

// closestKey returns the candidate nearest to s by edit distance, or the one
// s is a prefix of, or "" when none is close.
func closestKey(s string, cands []string) string {
	best, bestD := "", 1<<30
	for _, c := range cands {
		d := editDistance(s, c)
		if strings.HasPrefix(c, s) && len(s) >= 3 {
			d = min(d, 1)
		}
		if d < bestD || (d == bestD && c < best) {
			best, bestD = c, d
		}
	}
	if bestD <= max(2, len(s)/3) && bestD < len(s) {
		return best
	}
	return ""
}

// editDistance is the optimal string alignment distance (a swap of two
// neighbour letters counts as one edit).
func editDistance(a, b string) int {
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(a)][len(b)]
}

// parseValue turns a command-line value into the Go value the schema asks
// for. Lists take [a, b] (YAML flow) or a,b.
func parseValue(sch *schemaNode, key, raw string) (any, error) {
	switch sch.kind() {
	case "const":
		if fmt.Sprint(sch.Const) != raw {
			return nil, fmt.Errorf("%s: must be %v, got %q", key, sch.Const, raw)
		}
		if f, ok := sch.Const.(float64); ok {
			return int(f), nil
		}
		return sch.Const, nil
	case "enum":
		for _, e := range sch.Enum {
			if fmt.Sprint(e) == raw {
				return raw, nil
			}
		}
		opts := make([]string, len(sch.Enum))
		for i, e := range sch.Enum {
			opts[i] = fmt.Sprint(e)
		}
		return nil, fmt.Errorf("%s: must be one of %s, got %q", key, strings.Join(opts, ", "), raw)
	case "boolean":
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("%s: must be true or false, got %q", key, raw)
	case "integer":
		v, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: must be a whole number, got %q", key, raw)
		}
		if sch.Minimum != nil && float64(v) < *sch.Minimum {
			return nil, fmt.Errorf("%s: must be >= %v, got %d", key, *sch.Minimum, v)
		}
		return v, nil
	case "number":
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: must be a number, got %q", key, raw)
		}
		if sch.Minimum != nil && v < *sch.Minimum {
			return nil, fmt.Errorf("%s: must be >= %v, got %v", key, *sch.Minimum, v)
		}
		return v, nil
	case "string":
		if sch.MinLength != nil && len(raw) < *sch.MinLength {
			return nil, fmt.Errorf("%s: must not be empty", key)
		}
		if sch.Pattern != "" && !regexp.MustCompile(sch.Pattern).MatchString(raw) {
			return nil, fmt.Errorf("%s: %q does not match %s", key, raw, sch.Pattern)
		}
		return raw, nil
	case "array":
		items := sch.Items.resolve()
		if items.kind() == "object" {
			if key == "guards.auto_answers" {
				return nil, fmt.Errorf("%s holds rules: use hive config answer add|list|rm", key)
			}
			return nil, fmt.Errorf("%s is a list of sections: set their keys one by one (%s.0.KEY)", key, key)
		}
		parts, err := splitList(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		out := make([]any, 0, len(parts))
		seen := map[string]bool{}
		for _, p := range parts {
			v, err := parseValue(items, key+" item", p)
			if err != nil {
				return nil, err
			}
			if sch.UniqueItems && seen[p] {
				return nil, fmt.Errorf("%s: %q is listed twice", key, p)
			}
			seen[p] = true
			out = append(out, v)
		}
		return out, nil
	case "object":
		if strings.HasPrefix(strings.TrimSpace(raw), "{") && sch.additional() == nil {
			return parseSection(sch, key, raw)
		}
		return nil, fmt.Errorf("%s is a section: set its keys one by one (keys: %s)", key, strings.Join(sortedKeys(sch.Properties), ", "))
	}
	return raw, nil
}

// parseSection reads a section given whole as a YAML flow map ({a: 1, b: 2}),
// checking every key and value against the section's schema.
func parseSection(sch *schemaNode, key, raw string) (any, error) {
	var m map[string]any
	if err := yaml.Unmarshal([]byte(raw), &m); err != nil {
		return nil, fmt.Errorf("%s: bad section %s: %v", key, raw, err)
	}
	out := make(map[string]any, len(m))
	for _, k := range sortedKeys(m) {
		p, ok := sch.Properties[k]
		if !ok {
			return nil, fmt.Errorf("%s: unknown key %q (keys: %s)", key, k, strings.Join(sortedKeys(sch.Properties), ", "))
		}
		v, err := parseValue(p.resolve(), key+"."+k, fmt.Sprint(m[k]))
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

func splitList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "[") {
		var v []any
		if err := yaml.Unmarshal([]byte(raw), &v); err != nil {
			return nil, fmt.Errorf("bad list %s: %v", raw, err)
		}
		out := make([]string, len(v))
		for i, x := range v {
			out[i] = fmt.Sprint(x)
		}
		return out, nil
	}
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts, nil
}

// ---- YAML tree edits ----

func valueNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

// mapIndex returns the index of key's key node in mapping m, or -1.
func mapIndex(m *yaml.Node, key string) int {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// nodeAt returns the node at segs, or nil when it is not in the file.
func nodeAt(root *yaml.Node, segs []string) *yaml.Node {
	n := root
	for _, s := range segs {
		switch n.Kind {
		case yaml.MappingNode:
			i := mapIndex(n, s)
			if i < 0 {
				return nil
			}
			n = n.Content[i+1]
		case yaml.SequenceNode:
			k, err := strconv.Atoi(s)
			if err != nil || k < 0 || k >= len(n.Content) {
				return nil
			}
			n = n.Content[k]
		default:
			return nil
		}
	}
	return n
}

// nodeSet puts val at segs, creating missing sections. A replaced value keeps
// its comments and its flow or block style.
func nodeSet(root *yaml.Node, segs []string, val *yaml.Node) error {
	n := root
	for d, s := range segs {
		last := d == len(segs)-1
		if n.Kind == yaml.SequenceNode {
			k, err := strconv.Atoi(s)
			if err != nil || k < 0 || k >= len(n.Content) {
				return fmt.Errorf("%s: no item %s (the list has %d)", strings.Join(segs[:d], "."), s, len(n.Content))
			}
			if last {
				n.Content[k] = keepComments(n.Content[k], val)
				return nil
			}
			n = n.Content[k]
			continue
		}
		if n.Kind != yaml.MappingNode { // an empty section (`guards:`) reads as null
			*n = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", HeadComment: n.HeadComment, LineComment: n.LineComment}
		}
		i := mapIndex(n, s)
		if last {
			if i >= 0 {
				n.Content[i+1] = keepComments(n.Content[i+1], val)
			} else {
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}, val)
			}
			return nil
		}
		if i < 0 {
			child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}, child)
			n = child
			continue
		}
		n = n.Content[i+1]
	}
	return nil
}

func keepComments(old, val *yaml.Node) *yaml.Node {
	if val.HeadComment == "" {
		val.HeadComment = old.HeadComment
	}
	if val.LineComment == "" {
		val.LineComment = old.LineComment
	}
	if val.FootComment == "" {
		val.FootComment = old.FootComment
	}
	if old.Kind == val.Kind && old.Kind != yaml.ScalarNode {
		val.Style = old.Style
	}
	return val
}

// nodeUnset removes the key or list item at segs and then every section the
// removal left empty. It reports whether anything was removed.
func nodeUnset(root *yaml.Node, segs []string) bool {
	if len(segs) == 0 {
		return false
	}
	parent := nodeAt(root, segs[:len(segs)-1])
	if parent == nil {
		return false
	}
	s := segs[len(segs)-1]
	switch parent.Kind {
	case yaml.MappingNode:
		i := mapIndex(parent, s)
		if i < 0 {
			return false
		}
		parent.Content = append(parent.Content[:i], parent.Content[i+2:]...)
	case yaml.SequenceNode:
		k, err := strconv.Atoi(s)
		if err != nil || k < 0 || k >= len(parent.Content) {
			return false
		}
		parent.Content = append(parent.Content[:k], parent.Content[k+1:]...)
		return true // an emptied list stays: [] can mean "none" (guards.deny)
	default:
		return false
	}
	if len(parent.Content) == 0 && len(segs) > 1 {
		nodeUnset(root, segs[:len(segs)-1])
	}
	return true
}

// scalarList reads a list of scalars; nil when n is not a list.
func scalarList(n *yaml.Node) []string {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for _, c := range n.Content {
		out = append(out, c.Value)
	}
	return out
}

// renderNode prints a scalar as its value and anything else as YAML.
func renderNode(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	_ = e.Encode(n)
	_ = e.Close()
	return strings.TrimSuffix(b.String(), "\n")
}

// flowNode prints n on one line: scalars plain, lists and maps in flow style.
func flowNode(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	c := *n
	c.Style = yaml.FlowStyle
	c.HeadComment, c.LineComment, c.FootComment = "", "", ""
	b, err := yaml.Marshal(&c)
	if err != nil {
		return renderNode(n)
	}
	return strings.TrimSpace(string(b))
}

// flattenNode lists every leaf of the tree as dotted key and one-line value;
// a list of scalars is one leaf.
func flattenNode(prefix string, n *yaml.Node, emit func(key, val string)) {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			flattenNode(joinKey(prefix, n.Content[i].Value), n.Content[i+1], emit)
		}
	case yaml.SequenceNode:
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				for k, c := range n.Content {
					flattenNode(joinKey(prefix, strconv.Itoa(k)), c, emit)
				}
				return
			}
		}
		emit(prefix, flowNode(n))
	default:
		emit(prefix, n.Value)
	}
}

// printChange prints the applied diff; the caller commits unless dry.
func printChange(w io.Writer, ch *configChange, dry bool) {
	if !ch.changed() {
		fmt.Fprintf(w, "no change: %s already says so\n", ch.path)
		return
	}
	fmt.Fprint(w, unifiedDiff(filepath.Base(ch.path), ch.old, ch.new))
	if dry {
		fmt.Fprintf(w, "dry run: %s not changed\n", ch.path)
	}
}
