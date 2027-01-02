package cli

import (
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

func TestHostValuesCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, stdout, stderr string
		status                     int
	}{
		{"a good file", "---\nWS_DOCKER_BRIDGE_IP: 172.18.0.1\n", valuesChecked + "\n", "", 0},
		{"an empty file", "", valuesChecked + "\n", "", 0},
		{"a fans' step of 0", "WS_FANS_STEP: {up: 0, down: 0}\n", "", "WS_FANS_STEP: step: up and down", 1},
		{"a guest's key", "WS_NVIDIA_GPU_ENABLED: true\n", "", "edit " + hostVars + " by hand", 1},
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
		"the host's file":   {map[string]string{hostVars: "WS_SIGNOZ_STORAGE_CAP_GIB: 0\n"}, "edit " + hostVars + " by hand"},
		"a guest's file":    {map[string]string{hostVars: guests, build: "WS_VPN_DNS: 10.20.0.53\n"}, "edit " + build + " by hand"},
		"a guest's WS_KEYS": {map[string]string{hostVars: guests, lab: "WS_KEYS:\n"}, "edit " + lab + " by hand"},
		"two reviewers":     {map[string]string{hostVars: guests, lab: "WS_REVIEW: {}\n", build: "WS_REVIEW: {}\n"}, "edit " + lab + " or " + build + " by hand"},
		"the VPN's file": {map[string]string{hostVars: "WS_VPN_ENABLED: true\n", values.VPNFile: "WS_VPN_DNS: 10.20.0.53\n"},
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

// The check reads alone, and passes a host with no file.
func TestHostValuesCheckReadsAlone(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("")
	delete(m.Files, hostVars)
	if status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check"); status != 0 || stdout != valuesChecked+"\n" || stderr != "" {
		t.Errorf("no file: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	m.Files[hostVars] = []byte("---\nWS_DOCKER_BRIDGE_IP: 172.18.0.1\nWS_SIGNOZ_STORAGE_CAP_GIB: 0\n")
	status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check")
	if status != 1 || stdout != "" || !strings.Contains(stderr, hostVars+": WS_SIGNOZ_STORAGE_CAP_GIB 0 is under 1") {
		t.Errorf("a bad value: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
	for _, call := range m.Calls {
		if !strings.HasPrefix(call, "read") {
			t.Errorf("a call besides a read: %s", call)
		}
	}
}

// Each guest's file that does not read fails the check, which names every one with its key. A setup
// stops later, at the first unit that reads one. A guest with no file passes.
func TestHostValuesCheckNamesEachGuestsBadFile(t *testing.T) {
	t.Parallel()
	p, m := valuesProcess("WS_INCUS_GUESTS: [{name: lab}, {name: bare}, {name: build}, {name: good}]\n")
	const lab, build, good = "/etc/ws/guests/lab/values.yml", "/etc/ws/guests/build/values.yml", "/etc/ws/guests/good/values.yml"
	m.Files[lab], m.Files[build] = []byte("WS_NO_SUCH_KEY: x\n"), []byte("WS_REVIEW: {parallel: 0}\n")
	m.Files[good] = []byte("WS_GIT_CLONES: []\n")
	status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check")
	if status != 1 || stdout != "" {
		t.Errorf("status = %d, stdout %q, want 1 and no pass", status, stdout)
	}
	for _, want := range []string{lab + ": ", "field WS_NO_SUCH_KEY not found", ": edit " + lab + " by hand\n",
		build + ": WS_REVIEW.parallel is 0", ": edit " + build + " by hand\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr %q lacks %q", stderr, want)
		}
	}
	for _, name := range []string{"bare", "good"} {
		if strings.Contains(stderr, "/guests/"+name+"/") {
			t.Errorf("stderr %q names the guest %s, whose values are good", stderr, name)
		}
	}
	m.Files[lab], m.Files[build] = []byte("---\n"), nil
	if status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check"); status != 0 || stdout != valuesChecked+"\n" {
		t.Errorf("with the files mended: status = %d, stdout %q, stderr %q", status, stdout, stderr)
	}
}

// A key that the host writes, which stops a setup too, and the VPN's bad file hide no other file's
// refusal: one run names each with its key.
func TestHostValuesCheckNamesEveryBadFileAtOnce(t *testing.T) {
	t.Parallel()
	const lab, build = "/etc/ws/guests/lab/values.yml", "/etc/ws/guests/build/values.yml"
	const guests = "WS_INCUS_GUESTS: [{name: lab, address: 10.99.0.10}, {name: build, address: 10.99.0.11}]\n"
	for name, tc := range map[string]struct {
		host  string
		files map[string]string
		want  []string
	}{
		"a host's key and a bad value": {guests, map[string]string{lab: "WS_KEYS:\n", build: "WS_REVIEW: {parallel: 0}\n"},
			[]string{lab + " holds WS_KEYS", build + ": WS_REVIEW.parallel is 0"}},
		"a host's key in two files": {guests, map[string]string{lab: "WS_KEYS:\n", build: "WS_KEYS:\n"},
			[]string{lab + " holds WS_KEYS", build + " holds WS_KEYS"}},
		"the VPN's keys in two files": {guests, map[string]string{lab: "WS_VPN_DNS:\n", build: "WS_VPN_DOMAINS: []\n"},
			[]string{lab + " holds WS_VPN_DNS", build + " holds WS_VPN_DNS"}},
		"the VPN's file and two guests'": {guests + "WS_VPN_ENABLED: true\n",
			map[string]string{values.VPNFile: "WS_VPN_DNS: 10.20.0.53\n", lab: "WS_KEYS:\n", build: "WS_REVIEW: {parallel: 0}\n"},
			[]string{values.VPNFile + ": ", "remove " + values.VPNFile, lab + " holds WS_KEYS", build + ": WS_REVIEW.parallel is 0"}},
	} {
		p, m := valuesProcess(tc.host)
		want := tc.want
		for file, text := range tc.files {
			m.Files[file] = []byte(text)
			if file != values.VPNFile {
				want = append(want, "edit "+file+" by hand\n")
			}
		}
		status, stdout, stderr := runWs(p, "", "ubuntu", "host", "values", "check")
		if status != 1 || stdout != "" {
			t.Errorf("%s: status = %d, stdout %q, want 1 and no pass", name, status, stdout)
		}
		for _, text := range want {
			if strings.Count(stderr, text) != 1 {
				t.Errorf("%s: stderr %q, want %q once", name, stderr, text)
			}
		}
	}
}
