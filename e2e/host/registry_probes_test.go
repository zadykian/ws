package host

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// answers is a probe whose registry at the port answers.
func answers(port int) func(context.Context) error {
	return ran("curl", "--silent", "--fail", "--max-time", "2", "--output", "/dev/null", fmt.Sprintf("http://127.0.0.1:%d/v2/", port))
}

// hitCounter matches a counter of hits in a registry's /debug/vars, whatever its case.
var hitCounter = regexp.MustCompile(`(?i)"hits": *([0-9]+)`)

// hitsIn gives the sum of the hits that the counters of /debug/vars hold.
func hitsIn(vars string) int64 {
	var sum int64
	for _, counter := range hitCounter.FindAllStringSubmatch(vars, -1) {
		n, err := strconv.ParseInt(counter[1], 10, 64)
		if err == nil {
			sum += n
		}
	}
	return sum
}

// A mirror's counters hold the hits of the manifests and of the blobs.
func TestHitsIn(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, vars string
		want       int64
	}{
		{"the hits of a mirror's counters", `{"proxy":{"blobs":{"Requests":9,"Hits":3},"manifests":{"hits": 4}}}`, 7},
		{"counters of no hit", `{"proxy":{"blobs":{"Requests":9,"Hits":0}}}`, 0},
		{"no counters", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err := e2e.Equal(hitsIn(c.vars), c.want); err != nil {
				t.Error(err)
			}
		})
	}
}
