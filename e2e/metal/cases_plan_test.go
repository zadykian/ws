package metal

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// The unit that changes stands above more unchanged lines than a failure's tail of the output shows.
func TestPlanLeftNamesEachUnitThatChanges(t *testing.T) {
	t.Parallel()
	const (
		change    = "update     package:ws:service/docker   note the owed restart of docker.service (+2 more)"
		unchanged = "unchanged  package:ws:service/doctor   installed (in-sync)\n"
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
