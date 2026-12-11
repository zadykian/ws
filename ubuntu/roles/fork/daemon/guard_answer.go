package daemon

import (
	"encoding/json"
	"time"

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
	return Guard{At: at, Unchecked: true, Fault: wire.Printable(why)}
}

// maxGuardJSONLen bounds the answer's JSON, which incus config set takes as one argument.
const maxGuardJSONLen = 32 << 10

// fitGuard drops the answer's paths, then its repositories, the last first, until its JSON fits in
// maxGuardJSONLen. What it drops leaves the answer unclean.
func fitGuard(g Guard) Guard {
	for guardJSONLen(g) > maxGuardJSONLen && len(g.Repos) > 0 {
		last := &g.Repos[len(g.Repos)-1]
		if len(last.Changed) > 0 {
			last.Changed = last.Changed[:len(last.Changed)-1]
			continue
		}
		g.Repos = g.Repos[:len(g.Repos)-1]
	}
	return g
}

func guardJSONLen(g Guard) int {
	text, _ := json.Marshal(g)
	return len(text)
}
