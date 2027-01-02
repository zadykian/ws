package values

import (
	"strings"
	"testing"
	"time"
)

func TestForksDefaults(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Forks{Running: 32, Total: 1024, Depth: 3, Idle: "60m", Keep: "14d"}
	if h.Forks != want {
		t.Errorf("Forks = %+v, want %+v", h.Forks, want)
	}
	if h.Forks.Idle.Duration() != time.Hour || h.Forks.Keep.Duration() != 14*24*time.Hour {
		t.Errorf("idle %v, keep %v", h.Forks.Idle.Duration(), h.Forks.Keep.Duration())
	}
}

// A file names the bounds it changes, and the others keep their defaults.
func TestForksFromTheFile(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_FORKS:\n  running: 4\n  total: 6\n  idle: 1m\n  keep: 12h\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Forks{Running: 4, Total: 6, Depth: 3, Idle: "1m", Keep: "12h"}
	if h.Forks != want {
		t.Errorf("Forks = %+v, want %+v", h.Forks, want)
	}
}

// A span takes seconds, as a short idle sweeps within a minute.
func TestForksTakeSeconds(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_FORKS: {idle: 40s, keep: 3153600000s}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if h.Forks.Idle.Duration() != 40*time.Second || h.Forks.Keep.Duration() != maxSpan {
		t.Errorf("idle %v, keep %v, want 40s and %v", h.Forks.Idle.Duration(), h.Forks.Keep.Duration(), maxSpan)
	}
}

func TestForksRefuseBounds(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"{running: 1025}":                  "running takes 0 up to total",
		"{running: -1}":                    "running takes 0 up to total",
		"{depth: 0}":                       "depth is 0",
		"{depth: 9}":                       "depth is 9",
		"{idle: 60}":                       `idle is "60"`,
		"{idle: 0m}":                       `idle is "0m"`,
		"{idle: 0s}":                       `idle is "0s"`,
		"{keep: 3153600001s}":              `keep is "3153600001s"`,
		"{keep: 14 days}":                  `keep is "14 days"`,
		"{keep: 1w}":                       `keep is "1w"`,
		"{keep: 36501d}":                   `keep is "36501d"`,
		"{keep: 106752d}":                  `keep is "106752d"`,
		"{idle: 9223372036854775808m}":     `idle is "9223372036854775808m"`,
		"{idle: ''}":                       `idle is ""`,
		"{total: 2, depth: 3, running: 3}": "running takes 0 up to total",
	} {
		if _, err := ParseHost([]byte("WS_FORKS: " + in + "\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("WS_FORKS %s = %v, want it to say %q", in, err, want)
		}
	}
}

// Running 0 is the way off: the service refuses each new fork and answers the rest.
func TestForksRunningZeroPasses(t *testing.T) {
	t.Parallel()
	if _, err := ParseHost([]byte("WS_FORKS: {running: 0}\n")); err != nil {
		t.Error(err)
	}
}

func TestHostRefusesAnUnknownForksKey(t *testing.T) {
	t.Parallel()
	if _, err := ParseHost([]byte("WS_FORKS: {limit: 4}\n")); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("ParseHost = %v, want the key refused", err)
	}
}
