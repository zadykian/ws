package daemon

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// Guard is the answer of a fork's guard: whether the fork holds work past what its birth gave it,
// in the repositories that its commands started in. An unchecked answer is not clean.
type Guard struct {
	At        time.Time   `json:"at"`
	Clean     bool        `json:"clean"`
	Unchecked bool        `json:"unchecked,omitempty"`
	Fault     string      `json:"fault,omitempty"`
	Repos     []wire.Repo `json:"repos,omitempty"`
}

// maxFault bounds the fault that an unchecked answer keeps.
const maxFault = 1024

// unchecked is the answer of a check that could not see the fork's work.
func unchecked(at time.Time, why string) Guard {
	if len(why) > maxFault {
		why = why[:maxFault]
	}
	return Guard{At: at, Unchecked: true, Fault: printable(why)}
}

// maxGuardText bounds the answer's JSON, which incus config set takes as one argument.
const maxGuardText = 32 << 10

// fitGuard drops the answer's paths, then its repositories, the last first, until its JSON fits in
// maxGuardText. What it drops leaves the answer unclean.
func fitGuard(g Guard) Guard {
	for guardText(g) > maxGuardText && len(g.Repos) > 0 {
		last := &g.Repos[len(g.Repos)-1]
		if len(last.Changed) > 0 {
			last.Changed = last.Changed[:len(last.Changed)-1]
			continue
		}
		g.Repos = g.Repos[:len(g.Repos)-1]
	}
	return g
}

// guardText is the length of the answer's JSON.
func guardText(g Guard) int {
	text, _ := json.Marshal(g)
	return len(text)
}

// printable replaces each control character of s with ?. A fork names its own paths, and the
// host's root reads them on a terminal, where an escape would forge a line.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}
