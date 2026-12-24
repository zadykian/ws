package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

func TestHostValuesSetWritesOneKey(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("---\n# the machine\nWS_BASE_LOCALE: C\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "values", "set", "WS_BASE_SWAPPINESS", "20")
	if status != 0 || !strings.Contains(stderr, "wrote "+hostVars) {
		t.Fatalf("status = %d, stderr %q", status, stderr)
	}
	if got := string(m.Files[hostVars]); got != "---\n# the machine\nWS_BASE_LOCALE: C\nWS_BASE_SWAPPINESS: 20\n" {
		t.Errorf("file = %q", got)
	}
}

// The host reads the keys of its own roles: a guest's key is none of its.
func TestHostValuesSetRefusesAGuestsKey(t *testing.T) {
	t.Parallel()
	p, _ := valuesProcess("---\n")
	status, _, stderr := runWs(p, "", "ubuntu", "host", "values", "set", "WS_ZED_NOFILE", "1")
	if status == 0 || !strings.Contains(stderr, "no line holds WS_ZED_NOFILE") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
}

// A value that the fans' daemon would refuse never reaches the file.
func TestHostValuesSetRefusesAFansValue(t *testing.T) {
	t.Parallel()
	const file = "---\n# the machine\nWS_FANS_INTERVAL: 2\n"
	p, m := valuesProcess(file)
	status, _, stderr := runWs(p, "", "ubuntu", "host", "values", "set", "WS_FANS_INTERVAL", "0")
	if status != 1 || !strings.Contains(stderr, "WS_FANS_INTERVAL: interval 0: not above 0") {
		t.Errorf("status = %d, stderr %q", status, stderr)
	}
	if got := string(m.Files[hostVars]); got != file {
		t.Errorf("file = %q, want it kept", got)
	}
}

func TestHostValuesCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, stdout, stderr string
		status                     int
	}{
		{"a pass", "---\nWS_BASE_LOCALE: C\n", valuesChecked + "\n", "", 0},
		{"a bad value", "WS_BASE_SWAPPINESS: 400\n", "", "WS_BASE_SWAPPINESS is 400", 1},
		{"a fans' step of 0", "WS_FANS_STEP: {up: 0, down: 0}\n", "", "WS_FANS_STEP: step: up and down", 1},
		{"a guest's key", "WS_ZED_NOFILE: 1\n", "", "edit " + hostVars + " by hand", 1},
		{"the bot's API in the clear", "WS_NOTIFY_API: http://api.example\n", "", "WS_NOTIFY_API", 1},
	} {
		p, _ := valuesProcess(tc.file)
		status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check")
		if status != tc.status || stdout != tc.stdout || !strings.Contains(stderr, tc.stderr) {
			t.Errorf("%s: status %d, stdout %q, stderr %q", tc.name, status, stdout, stderr)
		}
	}
}

// The refusal ends with the mend of the file that holds the value. That is an edit of the host's
// file or of a guest's, and the VPN's goes, as the secrets task writes it again.
func TestHostValuesCheckNamesTheFileToMend(t *testing.T) {
	t.Parallel()
	const guests = "WS_INCUS_GUESTS: [{name: lab, address: 10.99.0.10}, {name: build, address: 10.99.0.11}]\n"
	const lab, build = "/etc/ws/guests/lab/values.yml", "/etc/ws/guests/build/values.yml"
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"the host's file":   {map[string]string{hostVars: "WS_BASE_SWAPPINESS: 400\n"}, "edit " + hostVars + " by hand"},
		"a guest's file":    {map[string]string{hostVars: guests, build: "WS_VPN_DNS: 10.20.0.53\n"}, "edit " + build + " by hand"},
		"a guest's WS_KEYS": {map[string]string{hostVars: guests, lab: "WS_KEYS:\n"}, "edit " + lab + " by hand"},
		"two reviewers":     {map[string]string{hostVars: guests, lab: "WS_REVIEW: {}\n", build: "WS_REVIEW: {}\n"}, "edit " + lab + " or " + build + " by hand"},
		"the VPN's file": {map[string]string{hostVars: "WS_VPN: true\n", values.VPNFile: "WS_VPN_DNS: 10.20.0.53\n"},
			"remove " + values.VPNFile + ", and run ws ubuntu host setup --secrets, which writes it again from the secrets"},
	} {
		p, m := valuesProcess("")
		for file, text := range tc.files {
			m.Files[file] = []byte(text)
		}
		status, _, stderr := runWs(p, "", "ubuntu", "host", "values", "check")
		if status != 1 || !strings.HasSuffix(stderr, ": "+tc.want+"\n") {
			t.Errorf("%s: status %d, stderr %q, want it to end with %q", name, status, stderr, tc.want)
		}
	}
}
