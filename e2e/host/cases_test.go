package host

import (
	"flag"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// sealed is the file of the DNS token that the step program e2e/host/dnstoken sealed.
var sealed = flag.String("sealed", "", "the file of the DNS token that e2e/host/dnstoken sealed, for TestCases")

// alpine is the image of the containers that the cases run, by its tag and digest. e2e/guest's
// cases pin the same, and a bump by hand changes both.
const alpine = "alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a"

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
	r.caddyOff(t)
	secondSetup(t)
	priorities(t)
	hardware(t, r.log)
	base(t)
	firewall(t)
	containers(t)
	containersOTLP(t)
	r.pool(t)
	avahi(t)
	bridge(t)
	launched(t)
	slot(t)
	egress(t)
	reaches(t)
	signozTrim(t)
	signozVolume(t)
	redaction(t)
	collectorJournal(t)
	values(t)
	sockets(t)
	keys(t)
	disks(t)
	doctor(t)
	dockerRestart(t)
	ciServices(t)
}
