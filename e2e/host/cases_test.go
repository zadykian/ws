package host

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

var (
	// sealed is the file of the DNS token that the step program e2e/host/dnstoken sealed.
	sealed = flag.String("sealed", "", "the file of the DNS token that e2e/host/dnstoken sealed, for the part second of TestCases")
	// only names the parts of TestCases that a job runs.
	only = flag.String("cases", "", "the parts of TestCases to run, by commas: second, os, services, and the fork groups by "+
		"name, as 10-list. None runs every part")
)

// partNames are the parts of TestCases besides the fork groups, in their order. os and services
// read the state that second leaves, and the fork groups need none of it.
var partNames = []string{"second", "os", "services"}

// picked are the parts of TestCases that -cases names. An empty set runs every part.
type picked map[string]bool

// pick reads -cases: names of parts, split by commas. It refuses a name of no part, so that a
// job's typo runs no fewer cases than it names.
func pick(text string) (picked, error) {
	p := picked{}
	if text == "" {
		return p, nil
	}
	for name := range strings.SplitSeq(text, ",") {
		if !slices.Contains(partNames, name) && !slices.ContainsFunc(forkGroups, func(g forkGroup) bool { return g.name == name }) {
			return nil, fmt.Errorf("-cases names %q, which is no part of TestCases: name second, os, services or a fork group", name)
		}
		p[name] = true
	}
	return p, nil
}

// runs reports whether the part name runs.
func (p picked) runs(name string) bool { return len(p) == 0 || p[name] }

// alpine is the image of the containers that the cases run, by its tag and digest. e2e/guest's
// cases pin the same, and a bump by hand changes both.
const alpine = "alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a"

// TestCases sets the runner up as a host, as on a new machine, by ws's setup run twice, and checks
// the host and main after it. Each case takes the host as the one before left it. Its tree is
// /opt/ws, and its ws /usr/local/bin/ws, .tools/install-build's. The first setup always runs, and
// -cases picks the parts after it, each in its place.
//
//nolint:paralleltest // the cases share one machine
func TestCases(t *testing.T) {
	e2e.Gate(t)
	p, err := pick(*only)
	e2e.Fatal(t, err)
	if p.runs("second") && *sealed == "" {
		e2e.Fatal(t, errors.New("-sealed names no file of the DNS token, which the part second installs"))
	}
	r := prepare(t)
	r.firstSetup(t)
	if p.runs("second") {
		r.caddyOff(t)
		secondSetup(t)
	}
	if p.runs("os") {
		r.osCases(t)
	}
	ciServices(t, p)
}

// osCases checks the host's own services, its shell, its network and its disks, after the second
// setup.
func (r *runner) osCases(t *testing.T) {
	t.Helper()
	rootKeys(t)
	priorities(t)
	hardware(t)
	base(t)
	zsh(t)
	firewall(t)
	containers(t)
	containersOTLP(t)
	nodeExporter(t)
	r.pool(t)
	avahi(t)
	bridge(t)
	launched(t)
	slot(t)
	egress(t)
	reaches(t)
	signozIngester(t)
	signozTrim(t)
	signozVolume(t)
	redaction(t)
	collectorMemory(t)
	collectorJournal(t)
	values(t)
	sockets(t)
	keys(t)
	disks(t)
	signozStopped(t)
	doctor(t)
	dockerRestart(t)
}

// TestPickReadsTheParts holds a job's choice of parts against -cases' text.
func TestPickReadsTheParts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text    string
		on, off []string
		refused bool
	}{
		{text: "", on: []string{"second", "os", "services", "10-list", "95-review"}},
		{text: "second,os,services", on: []string{"second", "os", "services"}, off: []string{"10-list", "80-idle"}},
		{text: "10-list,80-idle,81-pool", on: []string{"10-list", "80-idle", "81-pool"}, off: []string{"second", "95-review"}},
		{text: "10-list,95-review,96-night", on: []string{"10-list", "95-review", "96-night"}, off: []string{"80-idle", "20-create"}},
		{text: "10-list,81-idle-session", refused: true},
		{text: "second,oss", refused: true},
		{text: "os,", refused: true},
		{text: "os, services", refused: true},
	} {
		p, err := pick(c.text)
		if c.refused {
			if err == nil {
				t.Errorf("%q: got the parts %v, want a refusal", c.text, p)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: got %v, want no error", c.text, err)
			continue
		}
		for _, name := range c.on {
			if !p.runs(name) {
				t.Errorf("%q: the part %s does not run, want it run", c.text, name)
			}
		}
		for _, name := range c.off {
			if p.runs(name) {
				t.Errorf("%q: the part %s runs, want it left out", c.text, name)
			}
		}
	}
}
