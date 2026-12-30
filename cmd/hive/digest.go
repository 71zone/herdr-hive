package main

import (
	"fmt"
	"strings"
	"time"
)

// DigestLine is one keeper notice held for the queen's next digest.
type DigestLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// urgentKinds flush the queen digest in the pass they arrive, together with
// every line already held: the queen has to act on them.
var urgentKinds = map[string]bool{
	"ask":          true,
	"asking":       true,
	"blocked":      true,
	"exhausted":    true,
	"rogue_commit": true,
}

// tellQueen sends msg to the queen. When her notice extension reads, it is
// queued at the level of kind (notices.go). Else, with guards.digest_s on, it
// holds the line for the digest that flushDigest sends; kind groups it there
// and decides whether it is urgent.
func (k *tick) tellQueen(kind, msg string) {
	if k.channel || k.cfg.DigestWindow() <= 0 {
		k.toQueen(kind, msg)
		return
	}
	if len(k.st.QueenDigest) == 0 {
		k.st.QueenDigestSince = k.now
	}
	k.st.QueenDigest = append(k.st.QueenDigest, DigestLine{Kind: kind, Text: msg})
}

// flushDigest sends the held lines as one message once the oldest is
// guards.digest_s old, at once when one of them is urgent, and at once when
// the digest is off (a config reload turned it off while lines were held).
func (k *tick) flushDigest() {
	lines := k.st.QueenDigest
	if len(lines) == 0 {
		return
	}
	if win := k.cfg.DigestWindow(); win > 0 && k.now.Sub(k.st.QueenDigestSince) < win && !digestUrgent(lines) {
		return
	}
	k.st.QueenDigest, k.st.QueenDigestSince = nil, time.Time{}
	k.sendQueen(digestMessage(lines))
}

func digestUrgent(lines []DigestLine) bool {
	for _, l := range lines {
		if urgentKinds[l.Kind] {
			return true
		}
	}
	return false
}

// digestMessage is the one prompt for the held lines. A lone line goes as
// it is; more lines get a count header and one line each, grouped by kind:
// urgent kinds first, then the others in the order they first came.
func digestMessage(lines []DigestLine) string {
	if len(lines) == 1 {
		return lines[0].Text
	}
	var order []string
	groups := map[string][]string{}
	for _, l := range lines {
		if _, seen := groups[l.Kind]; !seen {
			order = append(order, l.Kind)
		}
		groups[l.Kind] = append(groups[l.Kind], oneLine(l.Text))
	}
	var urgent, rest []string
	for _, kind := range order {
		if urgentKinds[kind] {
			urgent = append(urgent, kind)
		} else {
			rest = append(rest, kind)
		}
	}
	order = append(urgent, rest...)
	counts := make([]string, len(order))
	for i, kind := range order {
		counts[i] = fmt.Sprintf("%d %s", len(groups[kind]), kind)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[hive] digest: %d notices (%s)", len(lines), strings.Join(counts, ", "))
	for _, kind := range order {
		fmt.Fprintf(&b, "\n%s (%d):", kind, len(groups[kind]))
		for _, text := range groups[kind] {
			b.WriteString("\n- " + text)
		}
	}
	return b.String()
}
