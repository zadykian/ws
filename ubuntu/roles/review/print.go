package review

import (
	"fmt"
	"strconv"
	"strings"
)

// print writes the round of m for [A]: its verdict at its head and its review's text. Each thread
// still open follows, with the id that a reply names.
func (r *round) print(p pull, m *mark) {
	if m == nil {
		return
	}
	verdict := "COMMENTED"
	if m.review.State == "APPROVED" {
		verdict = "APPROVED"
	}
	_, _ = fmt.Fprintf(r.out, "round %d of %d at %s: %s\n", m.round, r.rounds, short(m.head), verdict)
	if body := strings.TrimSpace(markForm.ReplaceAllString(m.review.Body, "")); body != "" {
		_, _ = fmt.Fprintln(r.out, body)
	}
	open := 0
	for _, t := range p.ReviewThreads.Nodes {
		cs := kept(t.Comments.Nodes)
		if t.IsResolved || len(cs) == 0 {
			continue
		}
		open++
		line := "-"
		if t.Line != nil {
			line = strconv.Itoa(*t.Line)
		}
		first, _, _ := strings.Cut(strings.TrimSpace(cs[0].Body), "\n")
		_, _ = fmt.Fprintf(r.out, "%s:%s  %s  %s\n", t.Path, line, t.ID, first)
	}
	_, _ = fmt.Fprintf(r.out, "open threads: %d\n", open)
}
