package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

func runNames(m *effecttest.Machine, args ...string) (int, string, string) {
	p := fakeProcess()
	p.Machine, p.Euid = m, 0
	return runWs(p, "", append([]string{"ubuntu", "host", "names"}, args...)...)
}

// The check names the zone by the host's name, so an empty one stops it before any query.
func TestNamesCheckRefusesAnEmptyHostsName(t *testing.T) {
	t.Parallel()
	for name, file := range map[string][]byte{"empty": []byte("\n"), "missing": nil} {
		m := effecttest.NewMachine()
		if file != nil {
			m.Files["/etc/hostname"] = file
		}
		status, stdout, stderr := runNames(m, "check")
		if status != 1 || stdout != "" || !strings.Contains(stderr, "/etc/hostname") {
			t.Errorf("%s: status = %d, stdout %q, stderr %q; want /etc/hostname named", name, status, stdout, stderr)
		}
	}
}

func TestNamesCheckSaysWhatItAsks(t *testing.T) {
	t.Parallel()
	status, stdout, _ := runNames(effecttest.NewMachine(), "check", "--help")
	if status != 0 || !strings.Contains(stdout, "HOST.internal") || !strings.Contains(stdout, "exits 1") {
		t.Errorf("status = %d, help %q", status, stdout)
	}
}
