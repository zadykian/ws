package cli

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/engine/core/kind"
	"github.com/zadykian/ws/ubuntu/values"
)

// ikewardUnits are ikeward's six units, a host's alone.
var ikewardUnits = []string{"guard/ikeward", "binary/ikeward", "file/ikeward-journal", "file/ikeward-oom",
	"state/ikeward-install", "state/ikeward-wait"}

// The VPN is a host's: a guest loads none of its units.
func TestIkewardRunsOnTheHostAlone(t *testing.T) {
	for side, v := range sideValues(t) {
		names := specLines(t, side, v)
		for _, name := range ikewardUnits {
			if slices.Contains(names, name) != (side == "host") {
				t.Errorf("the %s's specs: %s is there %v", side, name, slices.Contains(names, name))
			}
		}
	}
}

func TestIkewardSpecOffWithoutProfile(t *testing.T) {
	m := effecttest.NewMachine()
	units, out := cableUnits(t, m, "---\n")
	for _, name := range ikewardUnits {
		if got := applyUnit(t, units, name); got != nil {
			t.Errorf("%s planned %q, want nothing", name, got)
		}
		if want := "say: " + name + ": off on this machine, as its when gives no set"; !slices.Contains(out.Lines, want) {
			t.Errorf("said %q, want %q", out.Lines, want)
		}
	}
	if len(m.Calls) != 0 {
		t.Errorf("calls %q, want none", m.Calls)
	}
}

func TestIkewardBinaryPins(t *testing.T) {
	for arch, sum := range map[string]string{
		"amd64": "b78ba9456f246ddaa5f08f34706cf96b975ad3717a69f142cbcbd893294b2d23",
		"arm64": "711b9a1c72b59ce7bc453d94c790855588b529803b8789abc72ed3b405e83e3b",
	} {
		url := "https://github.com/zadykian/ikeward/releases/download/v0.3.0/ikeward-linux-" + arch
		m := effecttest.NewMachine()
		m.Results["dpkg --print-architecture"] = effecttest.Result{Out: []byte(arch + "\n")}
		m.Pages[url] = []byte("not ikeward")
		units, _ := cableUnits(t, m, ikewardValues)
		i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "binary/ikeward" })
		p, err := units[i].Step.Plan(t.Context())
		if err == nil {
			err = units[i].Step.Apply(t.Context(), p)
		}
		if err == nil || !strings.Contains(err.Error(), "want "+sum) || !slices.Contains(m.Calls, "download "+url) {
			t.Errorf("%s: apply = %v, calls %q; want %s refused by its pin", arch, err, m.Calls, url)
		}
		if _, ok := m.Files["/usr/local/sbin/ikeward"]; ok {
			t.Errorf("%s: the binary was written", arch)
		}
	}
}

func TestIkewardGuardRunsTheCheck(t *testing.T) {
	m := effecttest.NewMachine()
	m.Results[selfPath+" ubuntu host ikeward check"] = effecttest.Result{Err: errors.New("WS_IKEWARD_P12 or WS_IKEWARD_SSWAN is empty")}
	units, _ := cableUnits(t, m, ikewardValues)
	i := slices.IndexFunc(units, func(u kind.Unit) bool { return u.Name == "guard/ikeward" })
	if _, err := units[i].Step.Plan(t.Context()); err == nil || !strings.Contains(err.Error(), "WS_IKEWARD_P12 or WS_IKEWARD_SSWAN is empty") {
		t.Errorf("plan = %v, want the check's failure", err)
	}
}

func TestIkewardOrder(t *testing.T) {
	units, _ := cableUnits(t, effecttest.NewMachine(), ikewardValues)
	names := kind.Names(units)
	at := func(name string) int { return slices.Index(names, name) }
	for _, pair := range [][2]string{
		{"service/incus-sources", "guard/ikeward"},
		{"guard/ikeward", "binary/ikeward"},
		{"binary/ikeward", "file/ikeward-journal"},
		{"file/ikeward-journal", "file/ikeward-oom"},
		{"file/ikeward-oom", "state/ikeward-install"},
		{"state/ikeward-install", "state/ikeward-wait"},
	} {
		if at(pair[0]) < 0 || at(pair[0]) > at(pair[1]) {
			t.Errorf("%s runs at %d, after %s at %d", pair[0], at(pair[0]), pair[1], at(pair[1]))
		}
	}
}

// journald drops a line of the VPN's daemon with a token's shape by the collector's patterns. The
// drop-in comes before the install, and systemd reads it at once.
func TestIkewardJournalFiltersTheDaemon(t *testing.T) {
	const dropIn = "/etc/systemd/system/strongswan.service.d/ws-tokens.conf"
	patterns := func(text []byte) []string {
		var got []string
		for line := range strings.Lines(string(text)) {
			if strings.HasPrefix(line, "LogFilterPatterns=") {
				got = append(got, line)
			}
		}
		return got
	}
	collector, err := os.ReadFile("../roles/otelcol/files/tokens.conf")
	if err != nil {
		t.Fatal(err)
	}
	m := effecttest.NewMachine()
	u := &effecttest.Units{}
	v, err := values.ParseHost([]byte(ikewardValues))
	if err != nil {
		t.Fatal(err)
	}
	units := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath})
	applyUnit(t, units, "file/ikeward-journal")
	if got, want := patterns(m.Files[dropIn]), patterns(collector); len(got) != 5 || !slices.Equal(got, want) {
		t.Errorf("%s denies %q, want the collector's %q", dropIn, got, want)
	}
	if !slices.Contains(u.Calls, "daemon-reload") {
		t.Errorf("calls %q, want a daemon-reload", u.Calls)
	}
	if got := applyUnit(t, units, "file/ikeward-journal"); got != nil {
		t.Errorf("second plan = %q, want none", got)
	}
}

// charon takes the score of the host's daemons by a drop-in that the install's first start reads,
// so the run restarts no VPN for it.
func TestIkewardScoresTheDaemon(t *testing.T) {
	const dropIn = "/etc/systemd/system/strongswan.service.d/ws-oom.conf"
	m := effecttest.NewMachine()
	u := &effecttest.Units{}
	v, err := values.ParseHost([]byte(ikewardValues))
	if err != nil {
		t.Fatal(err)
	}
	units := loadSpecs(t, kind.Env{M: m, U: u, Out: &effecttest.Out{}, Data: v, Side: "host", Self: selfPath})
	applyUnit(t, units, "file/ikeward-oom")
	if got := string(m.Files[dropIn]); !strings.HasSuffix(got, "[Service]\n"+hostScore+"\n") {
		t.Errorf("%s =\n%s\nwant it to end in [Service] and %s", dropIn, got, hostScore)
	}
	if !slices.Contains(u.Calls, "daemon-reload") || slices.ContainsFunc(u.Calls, func(c string) bool {
		return strings.HasPrefix(c, "restart ")
	}) {
		t.Errorf("calls %q, want a daemon-reload and no restart", u.Calls)
	}
}
