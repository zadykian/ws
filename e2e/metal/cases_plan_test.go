package metal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The one line of ws's units, which names each that is due, stands above more unchanged lines than a
// failure's tail of the output shows.
func TestPlanLeftNamesEachUnitThatIsDue(t *testing.T) {
	t.Parallel()
	const (
		change = "update     package:ws:units   2 due: service/docker note the owed restart of docker.service (+2 more); " +
			"state/docker-containers after service/docker"
		unchanged = "unchanged  package:apt:btop   installed (1.4.0)\n"
	)
	plan := change + "\n" + strings.Repeat(unchanged, 30)
	err := planLeft(e2e.Result{Args: []string{"plan"}, Code: 2, Stderr: plan})
	_, got, _ := strings.Cut(fmt.Sprint(err), "the plan less its unchanged lines:\n")
	if want := "> " + change; got != want {
		t.Errorf("got the lines %q, want %q", got, want)
	}
	if err := planLeft(e2e.Result{Args: []string{"plan"}, Stderr: unchanged}); err != nil {
		t.Errorf("a plan of no change: got %v, want nil", err)
	}
}
