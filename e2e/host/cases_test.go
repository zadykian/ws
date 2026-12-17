package host

import (
	"flag"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// sealed is the file of the DNS token that the step dns-token.sh sealed.
var sealed = flag.String("sealed", "", "the file of the DNS token that dns-token.sh sealed, for TestCases")

// TestCases sets the runner up as a host, as on a new machine, by ws's setup run twice, and checks
// the host and main after it. Each case takes the host as the one before left it. Its tree is
// /opt/ws, and its ws /usr/local/bin/ws, .tools/install-build's.
//
//nolint:paralleltest // the cases share one machine
func TestCases(t *testing.T) {
	e2e.Gate(t)
	if *sealed == "" {
		t.Fatal("-sealed names no file of the DNS token")
	}
	r := prepare(t)
	r.firstSetup(t)
	secondSetup(t)
	priorities(t)
}
