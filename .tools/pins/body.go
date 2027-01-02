package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// title is the title of the pull request of the moves, and its commit's header.
const title = "build(pins): bump the stale pins"

// outOfScope are the pins that make pins never reads, each bumped by hand or by its own tool.
var outOfScope = []string{
	"go.mod and go.sum, by `go get`",
	"the actions' SHAs in `.github/workflows/`, by hand, and the toolkit's, by its `tools/pin`",
	"devtools' `package-lock.json`, by npm",
	"the digests of CI's `ubuntu:26.04` and of Alpine in `e2e/host/cases_test.go` and `e2e/guest/docker_test.go`, by hand",
	"SigNoz's image, as its dashboards want a refresh by hand",
}

// steps are the tools whose move wants a step by hand, by mise's name, each with that step. The
// body names a step once where its tool moved, on any side.
var steps = map[string]string{
	"github:sinelaw/fresh": "Fresh moved: write its actions to `internal/fresh/actions.txt`, as its page's \"A new version\" tells, as a binding to a gone action loads with no error.",
}

// move is a pin that make pins moved.
type move struct{ id, old, new string }

// pinAt is a pin that make pins cannot bump, and where it sits.
type pinAt struct{ id, where string }

// report is what a run found: the moves, the pins it cannot bump, and notes for the body.
type report struct {
	moves     []move
	unchecked []pinAt
	notes     []string
	// unfit says that a pin stayed as its latest release does not fit it.
	unfit bool
}

// ahead reports whether latest is newer than pin, and notes a latest older than pin, which stays.
// GitHub's latest release is the newest by its commit's date, which a patch of an older line can be.
func (r *report) ahead(id, pin, latest string) bool {
	if newer(latest, pin) {
		return true
	}
	if latest != pin {
		r.notes = append(r.notes, fmt.Sprintf("%s: GitHub's latest release, %s, is older than the pin %s, which stays.", id, latest, pin))
	}
	return false
}

// keeps reports whether err is an unfitError, and notes it: the pin of id then stays whole, and the
// run goes on. Any other error, as the network's, is the caller's.
func (r *report) keeps(id, pin string, err error) bool {
	var unfit *unfitError
	if !errors.As(err, &unfit) {
		return false
	}
	r.unfit = true
	r.notes = append(r.notes, fmt.Sprintf("%s stays at %s: %s.", id, pin, unfit.why))
	return true
}

// body returns the pull request's description: the moves, the holds, the pins left to a hand, the
// steps a move wants, and the notes. The moves sit in a code block, as they are a list of IDs and versions.
func (r *report) body() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n## Problem\n\n", title)
	switch {
	case len(r.moves) == 0 && r.unfit:
		b.WriteString("`make pins` moved no pin. The notes below name each pin that stays as its latest release does not fit it.\n\n## Changes\n\n")
	case len(r.moves) == 0:
		b.WriteString("`make pins` found each pin it reads at its newest release.\n\n## Changes\n\n")
	default:
		b.WriteString("`make pins` found the pins below behind their newest releases. A pin that ages ")
		b.WriteString("until it breaks is a fix in a hurry.\n\n## Changes\n\n")
		b.WriteString("- Moves each pin below to its newest release, with its SHA-256 sums, and locks each side whose mise tools moved:\n\n  ```text\n")
		for _, m := range r.moves {
			fmt.Fprintf(&b, "  %s %s -> %s\n", m.id, m.old, m.new)
		}
		b.WriteString("  ```\n\n")
	}
	ids := make([]string, 0, len(holds))
	for id := range holds {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	held := make([]string, 0, len(ids))
	for _, id := range ids {
		held = append(held, fmt.Sprintf("`%s`, as %s", id, holds[id]))
	}
	if len(held) > 0 {
		fmt.Fprintf(&b, "- Holds, by `.tools/pins/holds.go`: %s.\n", strings.Join(held, "; "))
	}
	unchecked := make([]string, 0, len(r.unchecked))
	for _, p := range r.unchecked {
		unchecked = append(unchecked, fmt.Sprintf("`%s` (`%s`)", p.id, p.where))
	}
	if len(unchecked) > 0 {
		fmt.Fprintf(&b, "- Unchecked, bumped by hand: %s.\n", strings.Join(unchecked, ", "))
	}
	fmt.Fprintf(&b, "- Out of scope: %s.\n", strings.Join(outOfScope, "; "))
	named := map[string]bool{}
	for _, m := range r.moves {
		_, tool, _ := strings.Cut(m.id, ":")
		if step, ok := steps[tool]; ok && !named[tool] {
			named[tool] = true
			fmt.Fprintf(&b, "- %s\n", step)
		}
	}
	for _, n := range r.notes {
		fmt.Fprintf(&b, "- %s\n", n)
	}
	return b.String()
}
