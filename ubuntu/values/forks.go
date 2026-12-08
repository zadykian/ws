package values

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Forks is the host's WS_FORKS: the bounds of the fork service (roles/fork). A fork is a
// copy-on-write clone of a guest that one agent session works in.
type Forks struct {
	// Running is the most forks that run at once, Total the most that exist, and Depth the most
	// levels of forks below a listed guest. A Running of 0 refuses each new fork.
	Running int `yaml:"running"`
	Total   int `yaml:"total"`
	Depth   int `yaml:"depth"`
	// Idle is how long a fork with no command may run, and Keep how long a stopped one stays.
	Idle Span `yaml:"idle"`
	Keep Span `yaml:"keep"`
}

// Span is a length of time in whole minutes, hours or days, as 60m, 12h or 14d.
type Span string

// spanFormat is a whole number above 0 and one unit.
var spanFormat = regexp.MustCompile(`^([1-9][0-9]*)(m|h|d)$`)

// maxDepth is the deepest chain of forks that WS_FORKS may allow.
const maxDepth = 8

// defaultForks is what a host runs with where its file names none.
func defaultForks() Forks {
	return Forks{Running: 32, Total: 256, Depth: 3, Idle: "60m", Keep: "14d"}
}

// maxSpan bounds idle and keep, so that a span's length holds in a time.Duration.
const maxSpan = 36500 * 24 * time.Hour

// Duration returns the span's length. A span that check refuses gives 0.
func (s Span) Duration() time.Duration {
	d, _ := s.length()
	return d
}

// length returns the span's length, and false where its format or maxSpan refuses it.
func (s Span) length() (time.Duration, bool) {
	m := spanFormat.FindStringSubmatch(string(s))
	if m == nil {
		return 0, false
	}
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n > int64(maxSpan/unit) {
		return 0, false
	}
	return time.Duration(n) * unit, true
}

// check refuses the bounds that the service could not hold.
func (f Forks) check() error {
	if f.Running < 0 || f.Running > f.Total {
		return fmt.Errorf("WS_FORKS running is %d and total %d: running takes 0 up to total", f.Running, f.Total)
	}
	if f.Depth < 1 || f.Depth > maxDepth {
		return fmt.Errorf("WS_FORKS depth is %d: it takes 1 up to %d", f.Depth, maxDepth)
	}
	for _, s := range [...][2]string{{"idle", string(f.Idle)}, {"keep", string(f.Keep)}} {
		if _, ok := Span(s[1]).length(); !ok {
			return fmt.Errorf("WS_FORKS %s is %q: it takes a whole number and a unit, as 60m, 12h or 14d, up to 36500d", s[0], s[1])
		}
	}
	return nil
}
