package daemon

import (
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// unitTimeout reads a systemd time of the unit file, in minutes or hours.
func unitTimeout(t *testing.T, key string) time.Duration {
	b, err := os.ReadFile("../files/ws-forks.service")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + key + `=(\d+)(min|h)$`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("the unit sets no %s in minutes or hours", key)
	}
	n, _ := strconv.Atoi(string(m[1]))
	if string(m[2]) == "h" {
		return time.Duration(n) * time.Hour
	}
	return time.Duration(n) * time.Minute
}

func TestTheUnitWaitsForTheLongestDetachedWork(t *testing.T) {
	t.Parallel()
	longest := max(removeOpBound, pruneBound, createBound, startOpBound, stopOpBound, idleActBound, removeBound)
	if got := unitTimeout(t, "TimeoutStopSec"); got <= longest {
		t.Errorf("TimeoutStopSec %v must exceed the longest detached bound %v", got, longest)
	}
	if got := unitTimeout(t, "TimeoutStartSec"); got <= undoLimit {
		t.Errorf("TimeoutStartSec %v must exceed the undo of one fork, %v", got, undoLimit)
	}
}
